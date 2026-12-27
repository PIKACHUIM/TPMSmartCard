package appservice

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"tpmsmartcard/desktop/internal/singleinstance"
)

const wtsActive = 0

var (
	wtsapi32                  = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSEnumerateSessionsW = wtsapi32.NewProc("WTSEnumerateSessionsW")
	procWTSFreeMemory         = wtsapi32.NewProc("WTSFreeMemory")
	procWTSQueryUserToken     = wtsapi32.NewProc("WTSQueryUserToken")
)

type wtsSessionInfo struct {
	SessionID      uint32
	WinStationName *uint16
	State          uint32
}

type sessionEntry struct {
	ID    uint32
	State uint32
}

func listSessions() ([]sessionEntry, error) {
	var ptr *wtsSessionInfo
	var count uint32
	r, _, callErr := procWTSEnumerateSessionsW.Call(0, 0, 1,
		uintptr(unsafe.Pointer(&ptr)), uintptr(unsafe.Pointer(&count)))
	if r == 0 {
		return nil, normalizeCallErr(callErr)
	}
	if ptr != nil {
		defer procWTSFreeMemory.Call(uintptr(unsafe.Pointer(ptr)))
	}
	entries := make([]sessionEntry, 0, count)
	size := unsafe.Sizeof(wtsSessionInfo{})
	for i := uint32(0); i < count; i++ {
		info := (*wtsSessionInfo)(unsafe.Pointer(uintptr(unsafe.Pointer(ptr)) + uintptr(i)*size))
		entries = append(entries, sessionEntry{ID: info.SessionID, State: info.State})
	}
	return entries, nil
}

func normalizeCallErr(err error) error {
	if err == nil {
		return errors.New("系统调用失败")
	}
	if errno, ok := err.(syscall.Errno); ok && errno == 0 {
		return errors.New("系统调用失败")
	}
	return err
}

func enablePrivilege(name string) {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return
	}
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, namePtr, &luid); err != nil {
		return
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0].Luid = luid
	tp.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	_ = windows.AdjustTokenPrivileges(windows.GetCurrentProcessToken(), false, &tp, 0, nil, nil)
}

func enableServicePrivileges() {
	for _, name := range []string{"SeTcbPrivilege", "SeAssignPrimaryTokenPrivilege", "SeIncreaseQuotaPrivilege"} {
		enablePrivilege(name)
	}
}

func processRunningInSession(sessionID uint32, exePath string) bool {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		var sid uint32
		if windows.ProcessIdToSessionId(entry.ProcessID, &sid) != nil || sid != sessionID {
			continue
		}
		h, openErr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if openErr != nil {
			continue
		}
		buf := make([]uint16, windows.MAX_PATH)
		size := uint32(len(buf))
		nameErr := windows.QueryFullProcessImageName(h, 0, &buf[0], &size)
		windows.CloseHandle(h)
		if nameErr != nil {
			continue
		}
		if strings.EqualFold(windows.UTF16ToString(buf[:size]), exePath) {
			return true
		}
	}
	return false
}

// launchInSession 在指定用户会话的交互桌面上以该用户的提升令牌启动 GUI。
// 服务自身运行在 Session 0；通过 WTSQueryUserToken + TokenLinkedToken 拿到
// 用户的管理员令牌，再用 CreateProcessAsUser 直接启动，因此不会经过 AppInfo
// 弹出 UAC，也能绕过 requireAdministrator 清单对降权令牌的限制。
func launchInSession(sessionID uint32, exePath string) (uint32, error) {
	var userToken windows.Token
	r, _, callErr := procWTSQueryUserToken.Call(uintptr(sessionID), uintptr(unsafe.Pointer(&userToken)))
	if r == 0 {
		return 0, normalizeCallErr(callErr)
	}
	defer windows.CloseHandle(windows.Handle(userToken))

	var linked windows.Token
	hasLinked := false
	token := userToken
	if lt, err := userToken.GetLinkedToken(); err == nil {
		if lt.IsElevated() {
			linked = lt
			hasLinked = true
			token = lt
		} else {
			_ = windows.CloseHandle(windows.Handle(lt))
		}
	}
	if hasLinked {
		defer windows.CloseHandle(windows.Handle(linked))
	}

	var primary windows.Token
	if err := windows.DuplicateTokenEx(token, windows.MAXIMUM_ALLOWED, nil,
		windows.SecurityImpersonation, windows.TokenPrimary, &primary); err != nil {
		return 0, err
	}
	defer windows.CloseHandle(windows.Handle(primary))

	var env *uint16
	if err := windows.CreateEnvironmentBlock(&env, primary, false); err != nil {
		return 0, err
	}
	if env != nil {
		defer windows.DestroyEnvironmentBlock(env)
	}

	exePtr, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return 0, err
	}
	cmdLine, err := windows.UTF16FromString(`"` + exePath + `" ` + GUIMinimizedArg)
	if err != nil {
		return 0, err
	}
	dirPtr, err := windows.UTF16PtrFromString(filepath.Dir(exePath))
	if err != nil {
		return 0, err
	}
	desktopPtr, err := windows.UTF16PtrFromString(`winsta0\default`)
	if err != nil {
		return 0, err
	}
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Desktop = desktopPtr
	var pi windows.ProcessInformation
	if err := windows.CreateProcessAsUser(primary, exePtr, &cmdLine[0], nil, nil, false,
		windows.CREATE_UNICODE_ENVIRONMENT, env, dirPtr, &si, &pi); err != nil {
		return 0, err
	}
	_ = windows.CloseHandle(pi.Thread)
	_ = windows.CloseHandle(pi.Process)
	return pi.ProcessId, nil
}

func isElevationRequired(err error) bool {
	return errors.Is(err, windows.ERROR_ELEVATION_REQUIRED)
}

type launcher struct {
	exe       string
	launched  map[uint32]bool
	blocked   map[uint32]bool
	nextRetry map[uint32]time.Time
}

func newLauncher(exe string) *launcher {
	return &launcher{
		exe:       exe,
		launched:  map[uint32]bool{},
		blocked:   map[uint32]bool{},
		nextRetry: map[uint32]time.Time{},
	}
}

// tick 为每个活动用户会话启动一次 GUI（每个会话只启动一次，用户退出后不重启）。
func (l *launcher) tick() {
	sessions, err := listSessions()
	if err != nil {
		return
	}
	present := make(map[uint32]bool, len(sessions))
	for _, s := range sessions {
		present[s.ID] = true
	}
	for id := range l.launched {
		if !present[id] {
			delete(l.launched, id)
		}
	}
	for id := range l.blocked {
		if !present[id] {
			delete(l.blocked, id)
		}
	}
	for id := range l.nextRetry {
		if !present[id] {
			delete(l.nextRetry, id)
		}
	}
	for _, s := range sessions {
		if s.ID == 0 || s.State != wtsActive || l.launched[s.ID] || l.blocked[s.ID] {
			continue
		}
		if until, ok := l.nextRetry[s.ID]; ok && time.Now().Before(until) {
			continue
		}
		if processRunningInSession(s.ID, l.exe) || singleinstance.Running(singleinstance.DefaultMutexName) {
			l.launched[s.ID] = true
			delete(l.nextRetry, s.ID)
			continue
		}
		if _, err := launchInSession(s.ID, l.exe); err != nil {
			if isElevationRequired(err) {
				// 标准用户无法无提示提升到管理员，服务不反复重试。
				l.blocked[s.ID] = true
			} else {
				l.nextRetry[s.ID] = time.Now().Add(5 * time.Second)
			}
			continue
		}
		l.launched[s.ID] = true
		delete(l.nextRetry, s.ID)
	}
}

type serviceHandler struct {
	launcher *launcher
}

func (h *serviceHandler) Execute(args []string, r <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	enableServicePrivileges()
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	} else if abs, absErr := filepath.Abs(exe); absErr == nil {
		exe = abs
	}
	h.launcher = newLauncher(exe)
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown | svc.AcceptSessionChange}
	h.launcher.tick()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.SessionChange:
				h.launcher.tick()
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				return false, 0
			}
		case <-ticker.C:
			h.launcher.tick()
		}
	}
}

// Run 以 Windows 服务身份运行（SmartCardAPP.exe --service）。
func Run() error {
	return svc.Run(ServiceName, &serviceHandler{})
}

// LaunchCommandLine 返回服务启动 GUI 时使用的命令行，便于测试核对参数。
func LaunchCommandLine(exePath string) string {
	return fmt.Sprintf(`"%s" %s`, filepath.Clean(exePath), GUIMinimizedArg)
}
