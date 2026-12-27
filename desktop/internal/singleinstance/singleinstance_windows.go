//go:build windows

// Package singleinstance 提供桌面 GUI 的跨会话单实例互斥锁，以及已有窗口的唤起。
package singleinstance

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DefaultMutexName 是 GUI 单实例互斥量名称；放在 Global 命名空间以覆盖所有会话。
const DefaultMutexName = `Global\TPMSmartCardSingleInstance`

// mutexSDDL 允许 SYSTEM、管理员组和已认证用户打开该互斥量，
// 使服务（SYSTEM）与用户会话中的提升/非提升进程都能正确判断已有实例。
const mutexSDDL = `D:(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;AU)`

// Lock 持有命名互斥量的句柄；进程退出或崩溃时由系统自动释放。
type Lock struct {
	name   string
	handle windows.Handle
}

// Name 返回锁使用的互斥量名称。
func (l *Lock) Name() string {
	if l == nil {
		return ""
	}
	return l.name
}

// Release 关闭互斥量句柄；重复调用安全。
func (l *Lock) Release() {
	if l == nil || l.handle == 0 {
		return
	}
	_ = windows.CloseHandle(l.handle)
	l.handle = 0
}

func mutexNamePtr(name string) (*uint16, string, error) {
	if strings.TrimSpace(name) == "" {
		name = DefaultMutexName
	}
	ptr, err := windows.UTF16PtrFromString(name)
	return ptr, name, err
}

func mutexSecurityAttributes() (*windows.SecurityAttributes, error) {
	sd, err := windows.SecurityDescriptorFromString(mutexSDDL)
	if err != nil {
		return nil, err
	}
	return &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
		InheritHandle:      0,
	}, nil
}

// Acquire 创建或打开命名互斥量。若已有实例持有该互斥量，返回 already=true
// 且 lock 为 nil；否则返回持有句柄的 Lock，调用方应在进程生命周期内保留它。
func Acquire(name string) (lock *Lock, already bool, err error) {
	namePtr, resolved, err := mutexNamePtr(name)
	if err != nil {
		return nil, false, err
	}
	sa, err := mutexSecurityAttributes()
	if err != nil {
		return nil, false, err
	}
	handle, err := windows.CreateMutex(sa, false, namePtr)
	if handle == 0 {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			// 同名互斥量已存在但 DACL 拒绝当前令牌，按已有实例处理。
			return nil, true, nil
		}
		if err == nil {
			err = errors.New("CreateMutex failed")
		}
		return nil, false, err
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		_ = windows.CloseHandle(handle)
		return nil, true, nil
	}
	if err != nil {
		_ = windows.CloseHandle(handle)
		return nil, false, err
	}
	return &Lock{name: resolved, handle: handle}, false, nil
}

// Running 报告命名互斥量当前是否被某个实例持有。
func Running(name string) bool {
	namePtr, _, err := mutexNamePtr(name)
	if err != nil {
		return false
	}
	handle, err := windows.OpenMutex(windows.SYNCHRONIZE, false, namePtr)
	if err != nil {
		// 能打开对象但无权限同样说明互斥量存在。
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	_ = windows.CloseHandle(handle)
	return true
}

const (
	swShow    = 5
	swRestore = 9

	gwOwner = 4

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
	swpShowWindow = 0x0040

	hwndTopmost    = ^uintptr(0)
	hwndNotTopmost = ^uintptr(1)
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	kernel = windows.NewLazySystemDLL("kernel32.dll")

	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procIsIconic                 = user32.NewProc("IsIconic")
	procShowWindow               = user32.NewProc("ShowWindow")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procGetWindow                = user32.NewProc("GetWindow")
	procSetWindowPos             = user32.NewProc("SetWindowPos")
	procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	procSwitchToThisWindow       = user32.NewProc("SwitchToThisWindow")
	procGetCurrentThreadId       = kernel.NewProc("GetCurrentThreadId")
)

type windowFinder struct {
	selfPID  uint32
	exePath  string
	exeBase  string
	bestHWND uintptr
	bestPID  uint32
	best     int
}

var (
	enumMu        sync.Mutex
	currentFinder *windowFinder
)

var enumWindowsCallback = syscall.NewCallback(func(hwnd, lparam uintptr) uintptr {
	finder := currentFinder
	if finder == nil {
		return 0
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || pid == finder.selfPID {
		return 1
	}
	rank := 0
	path := processImagePath(pid)
	if path != "" {
		switch {
		case strings.EqualFold(path, finder.exePath):
			rank = 6
		case finder.exeBase != "" && strings.EqualFold(filepath.Base(path), finder.exeBase):
			rank = 5
		}
	} else if windowClassName(hwnd) == "NsgoWindow" {
		// 无法读取进程路径时（例如权限不足），退回按 nsgo 顶层窗口类识别。
		rank = 2
	}
	if rank == 0 {
		return 1
	}
	score := rank * 10
	if owner, _, _ := procGetWindow.Call(hwnd, gwOwner); owner == 0 {
		score += 4
	}
	if visible, _, _ := procIsWindowVisible.Call(hwnd); visible != 0 {
		score += 2
	}
	if score > finder.best {
		finder.best = score
		finder.bestHWND = hwnd
		finder.bestPID = pid
	}
	return 1
})

func processImagePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

func windowClassName(hwnd uintptr) string {
	buf := make([]uint16, 128)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func findAppWindow(exePath string) (uintptr, uint32) {
	enumMu.Lock()
	defer enumMu.Unlock()
	finder := windowFinder{
		selfPID: uint32(os.Getpid()),
		exePath: exePath,
		exeBase: filepath.Base(exePath),
	}
	currentFinder = &finder
	defer func() { currentFinder = nil }()
	_ = windows.EnumWindows(enumWindowsCallback, nil)
	runtime.KeepAlive(&finder)
	return finder.bestHWND, finder.bestPID
}

func activateWindow(hwnd uintptr, pid uint32) {
	if hwnd == 0 {
		return
	}
	iconic, _, _ := procIsIconic.Call(hwnd)
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	if iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	} else if visible == 0 {
		procShowWindow.Call(hwnd, swShow)
	}
	if shown, _, _ := procIsWindowVisible.Call(hwnd); shown == 0 {
		procShowWindow.Call(hwnd, swRestore)
	}

	procAllowSetForegroundWindow.Call(uintptr(pid))
	currentThread, _, _ := procGetCurrentThreadId.Call()
	foreground, _, _ := procGetForegroundWindow.Call()
	var foregroundThread uint32
	attached := false
	if foreground != 0 {
		var foregroundPID uint32
		foregroundThread, _ = windows.GetWindowThreadProcessId(windows.HWND(foreground), &foregroundPID)
		if foregroundThread != 0 && uintptr(foregroundThread) != currentThread {
			if ok, _, _ := procAttachThreadInput.Call(currentThread, uintptr(foregroundThread), 1); ok != 0 {
				attached = true
			}
		}
	}
	procBringWindowToTop.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
	if attached {
		procAttachThreadInput.Call(currentThread, uintptr(foregroundThread), 0)
	}
	if top, _, _ := procGetForegroundWindow.Call(); top != hwnd {
		procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow)
		procSetWindowPos.Call(hwnd, hwndNotTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow)
		procSetForegroundWindow.Call(hwnd)
	}
	if top, _, _ := procGetForegroundWindow.Call(); top != hwnd {
		procSwitchToThisWindow.Call(hwnd, 1)
	}
}

// ActivateExistingWindow 查找另一个同程序实例的主窗口并还原/切换到前台。
// 若已有实例仍在创建首帧窗口，会在短时间内轮询等待；找不到窗口时返回 false。
func ActivateExistingWindow() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if abs, absErr := filepath.Abs(exe); absErr == nil {
		exe = abs
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		hwnd, pid := findAppWindow(exe)
		if hwnd != 0 {
			activateWindow(hwnd, pid)
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}
