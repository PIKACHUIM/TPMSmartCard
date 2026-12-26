package startup

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	openscDir            = "OpenSC"
	openscMsiPattern     = "OpenSC-0.25.1_win%s-Light.msi"
	openscLogName        = "TPMSmartCard-opensc-install.log"
	openscStageDir       = "TPMSmartCard-OpenSC"
	openscInstallTimeout = 1800 * time.Second

	msiCodeOK      = 0
	msiCodeRestart = 3010
	msiCodeReboot  = 1641
	msiCodePolicy  = 1625
	msiCodeBusy    = 1618
	msiNoPackage   = -1
	msiNoStart     = -2
	msiTimeout     = -3

	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	swShowNormal          = 1
	waitTimeout           = 0x00000102
)

var openscDefaultPaths = []string{
	`C:\Program Files\OpenSC Project\OpenSC`,
	`C:\Program Files (x86)\OpenSC Project\OpenSC`,
}

var openscRegKeys = []string{
	`SOFTWARE\OpenSC Project\OpenSC`,
	`SOFTWARE\WOW6432Node\OpenSC Project\OpenSC`,
}

var openscRegValues = []string{"ConfigFile", "SmDir", "ProfileDir"}

// installOpenSC 安装随程序分发的 OpenSC，返回 (是否成功, 退出码, 日志路径)。
func installOpenSC(root string, timeout time.Duration) (bool, int, string) {
	msi := msiPath(root)
	if msi == "" {
		return false, msiNoPackage, ""
	}
	logPath := filepath.Join(os.TempDir(), openscLogName)
	args := []string{
		"/i", stageMsi(msi), "/qb", "/norestart",
		"REMOVE=OpenSC_menu", "/l*v", logPath,
	}
	code := 0
	for attempt := 1; attempt <= 2; attempt++ {
		var started bool
		code, started = runMsiexec(args, timeout)
		if !started {
			return false, msiNoStart, logPath
		}
		if code != msiCodeBusy {
			break
		}
		if attempt == 1 {
			time.Sleep(3 * time.Second)
		}
	}
	if code == msiTimeout {
		return false, msiTimeout, logPath
	}
	ok := code == msiCodeOK || code == msiCodeRestart || code == msiCodeReboot
	return ok, code, logPath
}

func installFailText(root string, code int, logPath string) string {
	tr := newTranslator(root)
	if code == msiNoPackage {
		return tr.t("msg_osc_fail_missing")
	}
	var reason string
	switch code {
	case msiNoStart:
		reason = tr.t("msg_osc_reason_admin")
	case msiCodePolicy:
		reason = tr.t("msg_osc_reason_policy")
	default:
		reason = tr.t("msg_osc_reason_other")
	}
	msi := msiPath(root)
	staged := stagedMsiPath(msi)
	pkg := "-"
	if isFile(staged) {
		pkg = staged
	} else if msi != "" {
		pkg = msi
	}
	if logPath == "" {
		logPath = "-"
	}
	return tr.tp("msg_osc_fail", exitCodeText(code), reason, logPath, pkg)
}

func openscText(root string) string {
	tr := newTranslator(root)
	if path := openscPath(); path != "" {
		return tr.tp("msg_set_osc_on", path)
	}
	return tr.t("msg_set_osc_off")
}

func dirOf(value string) string {
	text := strings.TrimSpace(value)
	text = strings.Trim(text, `"`)
	if text == "" {
		return ""
	}
	if isDir(text) {
		return text
	}
	trimmed := strings.TrimRight(text, `\/`)
	if trimmed == "" {
		return ""
	}
	parent := filepath.Dir(trimmed)
	if parent == "." && !strings.ContainsAny(trimmed, `\/`) {
		parent = ""
	}
	if parent != "" && isDir(parent) {
		return parent
	}
	return ""
}

func openscRegPath() string {
	for _, keyName := range openscRegKeys {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, keyName, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		found := ""
		for _, valueName := range openscRegValues {
			value, _, err := key.GetStringValue(valueName)
			if err != nil {
				continue
			}
			if path := dirOf(value); path != "" {
				found = path
				break
			}
		}
		key.Close()
		if found != "" {
			return found
		}
	}
	return ""
}

func openscProgramFiles() string {
	for _, envName := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
		base := os.Getenv(envName)
		if base == "" {
			continue
		}
		path := filepath.Join(base, "OpenSC Project", "OpenSC")
		if isDir(path) {
			return path
		}
	}
	return ""
}

func openscPath() string {
	for _, finder := range []func() string{openscRegPath, openscProgramFiles} {
		if path := finder(); path != "" {
			return path
		}
	}
	for _, path := range openscDefaultPaths {
		if isDir(path) {
			return path
		}
	}
	return ""
}

func currentArch() string {
	if runtime.GOARCH == "386" {
		return "32"
	}
	return "64"
}

func msiPath(root string) string {
	return findMSI(filepath.Join(root, openscDir), currentArch())
}

func findMSI(directory, arch string) string {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return ""
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	other := "32"
	if arch == "32" {
		other = "64"
	}
	wanted := []string{
		fmt.Sprintf(openscMsiPattern, arch),
		fmt.Sprintf(openscMsiPattern, other),
	}
	for _, name := range names {
		if strings.HasSuffix(strings.ToLower(name), ".msi") {
			wanted = append(wanted, name)
		}
	}
	for _, name := range wanted {
		path := filepath.Join(directory, name)
		if isFile(path) {
			return path
		}
	}
	return ""
}

func stagedMsiPath(msi string) string {
	if msi == "" {
		return ""
	}
	return filepath.Join(os.TempDir(), openscStageDir, filepath.Base(msi))
}

func stageMsi(msi string) string {
	target := stagedMsiPath(msi)
	if target == "" {
		return msi
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return msi
	}
	if err := copyFile(msi, target); err != nil {
		return msi
	}
	clearNetMark(target)
	return target
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func clearNetMark(path string) {
	for _, stream := range []string{":Zone.Identifier", ":Zone.Identifier:$DATA"} {
		_ = os.Remove(path + stream)
	}
}

func isDir(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

var (
	shell32DLL          = windows.NewLazySystemDLL("shell32.dll")
	procIsUserAnAdmin   = shell32DLL.NewProc("IsUserAnAdmin")
	procShellExecuteExW = shell32DLL.NewProc("ShellExecuteExW")
)

func isUserAdmin() bool {
	if err := procIsUserAnAdmin.Find(); err != nil {
		return true
	}
	result, _, _ := procIsUserAnAdmin.Call()
	return result != 0
}

func msiexecPath() string {
	return systemTool("msiexec.exe")
}

// msiexecParameters 把参数拼成 ShellExecuteEx 使用的命令行字符串。
func msiexecParameters(args []string) string {
	parts := make([]string, len(args))
	for i, item := range args {
		if strings.ContainsAny(item, " \t\"") {
			parts[i] = `"` + strings.ReplaceAll(item, `"`, `\"`) + `"`
		} else {
			parts[i] = item
		}
	}
	return strings.Join(parts, " ")
}

// runMsiexec 运行 msiexec，返回 (退出码, 是否成功启动/完成)。
// 启动失败（含取消 UAC）返回 started=false；超时返回 (msiTimeout, true)。
func runMsiexec(args []string, timeout time.Duration) (int, bool) {
	if isUserAdmin() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, msiexecPath(), args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
		err := cmd.Run()
		if ctx.Err() == context.DeadlineExceeded {
			return msiTimeout, true
		}
		if err == nil {
			return 0, true
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), true
		}
		return 0, false
	}
	return runMsiexecElevated(msiexecParameters(args), timeout)
}

type shellExecuteInfo struct {
	cbSize         uint32
	fMask          uint32
	hwnd           windows.HWND
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       windows.Handle
}

func runMsiexecElevated(parameters string, timeout time.Duration) (int, bool) {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return 0, false
	}
	file, err := windows.UTF16PtrFromString(msiexecPath())
	if err != nil {
		return 0, false
	}
	params, err := windows.UTF16PtrFromString(parameters)
	if err != nil {
		return 0, false
	}
	info := shellExecuteInfo{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfo{})),
		fMask:        seeMaskNoCloseProcess | seeMaskNoAsync,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: params,
		nShow:        swShowNormal,
	}
	if err := procShellExecuteExW.Find(); err != nil {
		return 0, false
	}
	ok, _, _ := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 || info.hProcess == 0 {
		return 0, false
	}
	defer windows.CloseHandle(info.hProcess)
	waitMillis := uint32((timeout / time.Millisecond) & 0x7FFFFFFF)
	event, err := windows.WaitForSingleObject(info.hProcess, waitMillis)
	if err != nil || event == waitTimeout {
		return 0, false
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.hProcess, &code); err != nil {
		return 0, false
	}
	return int(code), true
}
