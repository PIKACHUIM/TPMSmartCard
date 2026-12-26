package backend

// FIDO2 运行环境：USB/IP 虚拟总线驱动 + 虚拟设备进程（Fido/fido-go.exe）。
//
// 与 Python Module/FidoRuntime.py 等价，但全部用 Go 实现：
//   - 运行文件/驱动/端口/进程探测；
//   - 启停 fido-go.exe（只匹配本程序 root 下的可执行路径）；
//   - 安装/卸载虚拟总线驱动（usbip install、pnputil、SetupAPI）；
//   - 签名诊断与日志轮转。
//
// 所有外部命令与系统调用都可以通过 fidoRuntime 的钩子注入，便于单测隔离。

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	fidoUSBIPPort    = 3240
	fidoPipeName     = `\\.\pipe\TPMFIDO`
	fidoDeviceBusID  = "2-2"
	fidoUSBIPKey     = `USB\VID_0000&PID_0000`
	fidoDeviceClass  = "{36FC9E60-C465-11CF-8056-444553540000}"
	fidoRuntimeLog   = "fido.log"
	fidoServiceLog   = "fido-service.log"
	fidoCreateNoWin  = 0x08000000
	fidoNewProcGroup = 0x00000200
	fidoLogMaxBytes  = 2 * 1024 * 1024
	fidoStartWait    = 8 * time.Second
)

type fidoDriverDef struct {
	Name     string
	Inf      string
	HWID     string
	Instance string
	Class    string
}

var fidoDrivers = []fidoDriverDef{
	{Name: "usbip_vhci_ude", Inf: "usbip_vhci_ude.inf", HWID: `ROOT\VHCI_ude`, Instance: `ROOT\VHCI_UDE\0000`, Class: fidoDeviceClass},
	{Name: "usbip_vhci", Inf: "usbip_vhci.inf", HWID: `USBIPWIN\vhci`, Instance: `USBIPWIN\VHCI\0000`, Class: fidoDeviceClass},
}

var fidoDriverErrorHints = map[uint32]string{
	0xE0000247: "驱动包签名不被系统接受。请在「系统设置 - FIDO2」里查看签名诊断，按提示安装发布者证书，或在测试机上临时开启测试签名后重试。",
	0xE000024B: "驱动包签名不被系统接受（同上）。",
	0xE0000235: "驱动包缺少有效的目录文件（.cat）。请确认 Fido/usbip 目录完整。",
	5:          "需要管理员权限：请以管理员身份运行本程序。",
	0x20:       "驱动文件被占用，请先停止 FIDO2 服务并重试。",
}

// fidoRunFunc 执行外部命令，返回退出码、合并输出（已解码）与启动/超时错误。
type fidoRunFunc func(timeout time.Duration, exe, dir, input string, args ...string) (int, string, error)

type fidoRuntime struct {
	root string

	runFn             fidoRunFunc
	isAdminFn         func() bool
	sleepFn           func(time.Duration)
	nowFn             func() time.Time
	portOpenFn        func(port int, timeout time.Duration) bool
	servicePIDFn      func() int
	killPIDFn         func(pid int) bool
	spawnFn           func(exe string, args []string, dir string) error
	driverStateFn     func() (string, string, *fidoDriverDef)
	devnodeStateFn    func(instanceID string) (string, string)
	driverInstancesFn func(driver *fidoDriverDef) []string
	runtimeReadyFn    func() (bool, string)
	deviceAttachedFn  func() bool
	featuresFn        func() (bool, string)

	startWait time.Duration

	featureMu     sync.Mutex
	featureStamp  [2]int64
	featureValid  bool
	featureResult [2]any
}

func newFidoRuntime(root string) *fidoRuntime {
	return &fidoRuntime{
		root:      root,
		runFn:     fidoExecCommand,
		isAdminFn: isAdmin,
		sleepFn:   time.Sleep,
		nowFn:     time.Now,
		startWait: fidoStartWait,
	}
}

func (r *fidoRuntime) runtimeDir() string { return filepath.Join(r.root, "Fido") }
func (r *fidoRuntime) fidoExe() string    { return filepath.Join(r.runtimeDir(), "fido-go.exe") }
func (r *fidoRuntime) usbipDir() string   { return filepath.Join(r.runtimeDir(), "usbip") }
func (r *fidoRuntime) usbipExe() string   { return filepath.Join(r.usbipDir(), "usbip.exe") }

// fidoAppDataRoot 返回 %APPDATA%\TPMSmartCard（与 FidoStore 路径基准一致）。
func fidoAppDataRoot() string {
	return filepath.Dir(fidoStoreRoot())
}

func (r *fidoRuntime) logDir() string {
	return filepath.Join(fidoAppDataRoot(), "logs")
}

func (r *fidoRuntime) logPath() string {
	return filepath.Join(r.logDir(), fidoRuntimeLog)
}

func (r *fidoRuntime) clearOldLog() string {
	path := r.logPath()
	if info, err := os.Stat(path); err == nil && info.Size() > fidoLogMaxBytes {
		_ = os.Rename(path, path+".old")
	}
	return path
}

func (r *fidoRuntime) now() time.Time {
	if r.nowFn != nil {
		return r.nowFn()
	}
	return time.Now()
}

func (r *fidoRuntime) sleep(d time.Duration) {
	if r.sleepFn != nil {
		r.sleepFn(d)
		return
	}
	time.Sleep(d)
}

func (r *fidoRuntime) isAdmin() bool {
	if r.isAdminFn != nil {
		return r.isAdminFn()
	}
	return isAdmin()
}

func (r *fidoRuntime) run(timeout time.Duration, exe, dir, input string, args ...string) (int, string, error) {
	if r.runFn != nil {
		return r.runFn(timeout, exe, dir, input, args...)
	}
	return fidoExecCommand(timeout, exe, dir, input, args...)
}

// fidoExecCommand 默认命令执行：隐藏窗口、合并输出并按系统 ANSI/UTF-8 解码。
func fidoExecCommand(timeout time.Duration, exe, dir, input string, args ...string) (int, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	raw, err := cmd.CombinedOutput()
	text := systemOutput(raw)
	if ctx.Err() == context.DeadlineExceeded {
		return 1, text, context.DeadlineExceeded
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), text, nil
		}
		return 1, text, err
	}
	return 0, text, nil
}

func (r *fidoRuntime) fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// archSupported：FIDO2 只提供 x64 设备端程序与内核驱动。
func fidoArchSupported() (bool, string) {
	if strings.Contains(strings.ToLower(runtime.GOARCH), "arm") {
		return false, "FIDO2/通行密钥暂不支持 ARM64（虚拟总线驱动只有 x64 版）"
	}
	if unsafe.Sizeof(uintptr(0)) < 8 {
		return false, "FIDO2/通行密钥需要 64 位 Windows"
	}
	return true, ""
}

func (r *fidoRuntime) runtimeReady() (bool, string) {
	if r.runtimeReadyFn != nil {
		return r.runtimeReadyFn()
	}
	if ok, text := fidoArchSupported(); !ok {
		return false, text
	}
	missing := []string{}
	for _, item := range []struct{ path, label string }{
		{r.fidoExe(), "fido-go.exe"},
		{r.usbipExe(), filepath.Join("usbip", "usbip.exe")},
		{filepath.Join(r.usbipDir(), "attacher.exe"), filepath.Join("usbip", "attacher.exe")},
	} {
		if !r.fileExists(item.path) {
			missing = append(missing, item.label)
		}
	}
	if len(missing) > 0 {
		return false, "缺少运行文件: " + strings.Join(missing, "、") + "（请重新安装本程序）"
	}
	return true, "运行文件齐全"
}

func (r *fidoRuntime) runtimeFeatures() (bool, string) {
	if r.featuresFn != nil {
		return r.featuresFn()
	}
	exe := r.fidoExe()
	if !r.fileExists(exe) {
		return false, "缺少 fido-go.exe"
	}
	stamp := [2]int64{}
	if info, err := os.Stat(exe); err == nil {
		stamp = [2]int64{info.ModTime().UnixNano(), info.Size()}
	}
	r.featureMu.Lock()
	if r.featureValid && r.featureStamp == stamp {
		ok, _ := r.featureResult[0].(bool)
		text, _ := r.featureResult[1].(string)
		r.featureMu.Unlock()
		return ok, text
	}
	r.featureMu.Unlock()
	code, output, err := r.run(10*time.Second, exe, r.runtimeDir(), "", "-version")
	var ok bool
	var text string
	if err != nil {
		ok, text = false, "无法运行 fido-go.exe: "+err.Error()
	} else if code == 0 && strings.Contains(strings.ToLower(output), "clientpin") {
		trimmed := strings.TrimSpace(output)
		first := "clientpin"
		if trimmed != "" {
			first = strings.TrimSpace(strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n")[0])
		}
		ok, text = true, first
	} else {
		ok, text = false, "设备端程序过旧（不支持 clientPIN）"
	}
	r.featureMu.Lock()
	r.featureStamp, r.featureValid, r.featureResult = stamp, true, [2]any{ok, text}
	r.featureMu.Unlock()
	return ok, text
}

// --------------------------------------------------------------------------- //
// 驱动 / 设备 / 端口 / 进程
// --------------------------------------------------------------------------- //

const (
	fidoDNStarted       = 0x00000008
	fidoProblemDisabled = 22 // CM_PROB_DISABLED
)

var (
	fidoCfgmgr32           = windows.NewLazySystemDLL("cfgmgr32.dll")
	fidoProcLocateDevNode  = fidoCfgmgr32.NewProc("CM_Locate_DevNodeW")
	fidoProcGetDevNodeStat = fidoCfgmgr32.NewProc("CM_Get_DevNode_Status")
)

// fidoClassifyDevnodeStatus 区分设备真正异常与 problem=0 的正常在场状态。
// 某些 root 枚举节点（例如 usbip 旧安装残留）没有置 DN_STARTED，但问题码为 0；
// 这类节点不能报“未启动”，真正的异常以问题码为准。
func fidoClassifyDevnodeStatus(status, problem uint32) (string, string) {
	if problem != 0 {
		if problem == fidoProblemDisabled {
			return "problem", "设备已禁用（问题码 22）"
		}
		return "problem", fmt.Sprintf("设备存在问题（问题码 %d）", problem)
	}
	if status&fidoDNStarted != 0 {
		return "started", "设备已启动"
	}
	return "present", "设备状态正常（问题码 0）"
}

// fidoDevnodeState 返回 started / present / problem / missing / unknown。
func fidoDevnodeState(instanceID string) (string, string) {
	ptr, err := windows.UTF16PtrFromString(instanceID)
	if err != nil {
		return "unknown", "cfgmgr32 不可用: " + err.Error()
	}
	var node uint32
	if r, _, _ := fidoProcLocateDevNode.Call(uintptr(unsafe.Pointer(&node)), uintptr(unsafe.Pointer(ptr)), 0); r != 0 {
		return "missing", "设备树里没有 " + instanceID
	}
	var status, problem uint32
	if r, _, _ := fidoProcGetDevNodeStat.Call(uintptr(unsafe.Pointer(&status)), uintptr(unsafe.Pointer(&problem)), uintptr(node), 0); r != 0 {
		return "unknown", "设备节点存在，状态查询失败"
	}
	return fidoClassifyDevnodeStatus(status, problem)
}

func (r *fidoRuntime) devnodeState(instanceID string) (string, string) {
	if r.devnodeStateFn != nil {
		return r.devnodeStateFn(instanceID)
	}
	return fidoDevnodeState(instanceID)
}

func (r *fidoRuntime) driverInstances(driver *fidoDriverDef) []string {
	if r.driverInstancesFn != nil {
		return r.driverInstancesFn(driver)
	}
	out := []string{}
	seen := map[string]bool{}
	add := func(id string) {
		if id == "" {
			return
		}
		key := strings.ToLower(id)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, id)
	}
	// usbip.exe install -u 创建的根枚举实例名可能是 ROOT\USB\000N，而不是
	// INF 推导出的 ROOT\VHCI_UDE\0000；按硬件 ID 枚举所有在场实例并兼容旧固定实例。
	for _, id := range fidoEnumerateClassInstances(driver.Class, driver.HWID) {
		add(id)
	}
	add(driver.Instance)
	return out
}

func (r *fidoRuntime) driverState() (string, string, *fidoDriverDef) {
	if r.driverStateFn != nil {
		return r.driverStateFn()
	}
	stoppedText := ""
	var stoppedDriver *fidoDriverDef
	for i := range fidoDrivers {
		driver := &fidoDrivers[i]
		for _, instanceID := range r.driverInstances(driver) {
			state, text := r.devnodeState(instanceID)
			switch state {
			case "started", "present":
				return "ok", "USB/IP 虚拟总线已就绪（" + driver.Name + "）", driver
			case "problem":
				if stoppedText == "" {
					stoppedText = "驱动已安装但设备异常：" + text
					stoppedDriver = driver
				}
			case "unknown":
				if stoppedText == "" {
					stoppedText = "驱动状态未知：" + text
					stoppedDriver = driver
				}
			}
		}
	}
	if stoppedText != "" {
		return "stopped", stoppedText, stoppedDriver
	}
	return "missing", "未安装 USB/IP 虚拟总线驱动（虚拟 FIDO 设备无法出现）", nil
}

func (r *fidoRuntime) deviceAttached() bool {
	if r.deviceAttachedFn != nil {
		return r.deviceAttachedFn()
	}
	exe := r.usbipExe()
	if !r.fileExists(exe) {
		return false
	}
	_, text, err := r.run(10*time.Second, exe, r.usbipDir(), "", "port")
	if err != nil {
		return false
	}
	return strings.Contains(text, fidoDeviceBusID)
}

func (r *fidoRuntime) portOpen(port int, timeout time.Duration) bool {
	if r.portOpenFn != nil {
		return r.portOpenFn(port, timeout)
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// fidoListProcessPIDs 枚举同名进程，能读到映像路径时只返回路径匹配 target 的进程。
func fidoListProcessPIDs(target string) []int {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	if err := windows.Process32First(snapshot, &entry); err != nil {
		return nil
	}
	wantBase := strings.ToLower(filepath.Base(target))
	wantPath := strings.ToLower(filepath.Clean(target))
	pids := []int{}
	for {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if strings.ToLower(name) == wantBase {
			pid := int(entry.ProcessID)
			if pid > 0 {
				match := true
				if handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid)); err == nil {
					buf := make([]uint16, windows.MAX_PATH)
					size := uint32(len(buf))
					if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err == nil {
						got := strings.ToLower(filepath.Clean(windows.UTF16ToString(buf[:size])))
						match = got == wantPath
					}
					windows.CloseHandle(handle)
				}
				if match {
					pids = append(pids, pid)
				}
			}
		}
		if err := windows.Process32Next(snapshot, &entry); err != nil {
			break
		}
	}
	return pids
}

func (r *fidoRuntime) servicePID() int {
	if r.servicePIDFn != nil {
		return r.servicePIDFn()
	}
	if pids := fidoListProcessPIDs(r.fidoExe()); len(pids) > 0 {
		return pids[0]
	}
	return 0
}

func (r *fidoRuntime) serviceRunning() bool {
	return r.servicePID() != 0
}

func (r *fidoRuntime) killPID(pid int) bool {
	if r.killPIDFn != nil {
		return r.killPIDFn(pid)
	}
	if pid <= 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	return windows.TerminateProcess(handle, 1) == nil
}

func (r *fidoRuntime) spawn(exe string, args []string, dir string) error {
	if r.spawnFn != nil {
		return r.spawnFn(exe, args, dir)
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: fidoCreateNoWin | fidoNewProcGroup}
	if err := cmd.Start(); err != nil {
		return err
	}
	// 不等待子进程结束。
	go func() { _ = cmd.Wait() }()
	return nil
}

// --------------------------------------------------------------------------- //
// fido-go.exe 启停
// --------------------------------------------------------------------------- //

func (r *fidoRuntime) startService(pinStrings map[string]string, verbose bool, wait time.Duration) (bool, string) {
	if ok, text := r.runtimeReady(); !ok {
		return false, text
	}
	if wait <= 0 {
		wait = r.startWait
	}
	pid := r.servicePID()
	if pid != 0 && r.portOpen(fidoUSBIPPort, 400*time.Millisecond) {
		return true, fmt.Sprintf("FIDO2 设备服务已在运行（PID %d）", pid)
	}
	if pid != 0 {
		r.killPID(pid)
		for i := 0; i < 20; i++ {
			if r.servicePID() == 0 {
				break
			}
			r.sleep(100 * time.Millisecond)
		}
		r.detachDevice()
	}
	if r.portOpen(fidoUSBIPPort, 400*time.Millisecond) {
		return false, fmt.Sprintf("端口 %d 已被其它程序占用（不是本程序的设备服务），请先结束占用该端口的进程", fidoUSBIPPort)
	}
	get := func(key, fallback string) string {
		if pinStrings != nil {
			if v := pinStrings[key]; v != "" {
				return v
			}
		}
		return fallback
	}
	args := []string{
		"-pipe", fidoPipeName,
		"-log", r.logPath(),
		"-usbip-dir", r.usbipDir(),
		"-pin-title", get("title", "TPM 智能卡"),
		"-pin-card", get("card", "选择智能卡(&C):"),
		"-pin-label", get("pin", "PIN 码(&P):"),
		"-pin-ok", get("ok", "确定"),
		"-pin-cancel", get("cancel", "取消"),
		"-pin-wrong", get("wrong", "PIN 不正确，请重试"),
	}
	if verbose {
		args = append(args, "-v")
	}
	if err := r.spawn(r.fidoExe(), args, r.runtimeDir()); err != nil {
		return false, "启动设备服务失败: " + err.Error()
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		if r.portOpen(fidoUSBIPPort, 400*time.Millisecond) && r.servicePID() != 0 {
			for i := 0; i < 20; i++ {
				if r.deviceAttached() {
					return true, "FIDO2 设备已就绪"
				}
				r.sleep(250 * time.Millisecond)
			}
			return true, "FIDO2 设备服务已启动，但虚拟设备还没挂上（可稍后刷新状态）"
		}
		r.sleep(200 * time.Millisecond)
	}
	if r.servicePID() != 0 {
		return false, fmt.Sprintf("设备服务已启动但没有监听 %d 端口，请查看日志: %s", fidoUSBIPPort, r.logPath())
	}
	return false, "设备服务启动失败，请查看日志: " + r.logPath()
}

func (r *fidoRuntime) stopService() (bool, string) {
	pid := r.servicePID()
	detached := r.detachDevice()
	if pid == 0 {
		if detached {
			return true, "已断开虚拟设备"
		}
		return true, "设备服务未在运行"
	}
	r.killPID(pid)
	for i := 0; i < 20; i++ {
		if r.servicePID() == 0 {
			break
		}
		r.sleep(100 * time.Millisecond)
	}
	if r.servicePID() != 0 {
		return false, fmt.Sprintf("无法结束设备服务进程（PID %d），请手动结束", pid)
	}
	return true, "已停止设备服务"
}

func (r *fidoRuntime) detachDevice() bool {
	exe := r.usbipExe()
	if !r.fileExists(exe) {
		return false
	}
	_, _, err := r.run(10*time.Second, exe, r.usbipDir(), "", "detach", "-p", "0")
	return err == nil
}

func (r *fidoRuntime) attachDevice() (bool, string) {
	exe := r.usbipExe()
	if !r.fileExists(exe) {
		return false, "找不到 usbip.exe"
	}
	code, text, err := r.run(15*time.Second, exe, r.usbipDir(), "", "attach", "-r", "127.0.0.1", "-b", fidoDeviceBusID)
	if err != nil {
		return false, "挂载虚拟设备失败: " + err.Error()
	}
	if code != 0 {
		msg := strings.TrimSpace(text)
		if msg == "" {
			msg = fmt.Sprintf("%d", code)
		}
		return false, "挂载虚拟设备失败: " + msg
	}
	return true, "虚拟设备已挂载"
}

// --------------------------------------------------------------------------- //
// 驱动安装 / 卸载
// --------------------------------------------------------------------------- //

var (
	fidoSetupapi = windows.NewLazySystemDLL("setupapi.dll")
	fidoNewdev   = windows.NewLazySystemDLL("newdev.dll")

	fidoProcSetupDiCreateDeviceInfoList  = fidoSetupapi.NewProc("SetupDiCreateDeviceInfoList")
	fidoProcSetupDiCreateDeviceInfoW     = fidoSetupapi.NewProc("SetupDiCreateDeviceInfoW")
	fidoProcSetupDiSetDeviceRegPropertyW = fidoSetupapi.NewProc("SetupDiSetDeviceRegistryPropertyW")
	fidoProcSetupDiCallClassInstaller    = fidoSetupapi.NewProc("SetupDiCallClassInstaller")
	fidoProcSetupDiDestroyDeviceInfoList = fidoSetupapi.NewProc("SetupDiDestroyDeviceInfoList")
	fidoProcSetupDiGetClassDevsW         = fidoSetupapi.NewProc("SetupDiGetClassDevsW")
	fidoProcSetupDiEnumDeviceInfo        = fidoSetupapi.NewProc("SetupDiEnumDeviceInfo")
	fidoProcSetupDiGetDeviceInstanceIDW  = fidoSetupapi.NewProc("SetupDiGetDeviceInstanceIdW")
	fidoProcSetupDiGetDeviceRegPropW     = fidoSetupapi.NewProc("SetupDiGetDeviceRegistryPropertyW")
	fidoProcUpdateDriverForPnP           = fidoNewdev.NewProc("UpdateDriverForPlugAndPlayDevicesW")
)

func fidoUTF16MultiStrings(buf []byte) []string {
	units := make([]uint16, 0, len(buf)/2)
	for i := 0; i+1 < len(buf); i += 2 {
		units = append(units, uint16(buf[i])|uint16(buf[i+1])<<8)
	}
	out := []string{}
	start := 0
	for i, u := range units {
		if u != 0 {
			continue
		}
		if i > start {
			out = append(out, windows.UTF16ToString(units[start:i]))
		}
		start = i + 1
	}
	if start < len(units) {
		out = append(out, windows.UTF16ToString(units[start:]))
	}
	return out
}

// fidoEnumerateClassInstances 枚举指定设备类中硬件 ID 匹配的在场实例。
func fidoEnumerateClassInstances(classGUID, hwid string) []string {
	classID, ok := tsbParseGUID(classGUID)
	if !ok {
		return nil
	}
	r1, _, _ := fidoProcSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&classID)), 0, 0, 0x00000002) // DIGCF_PRESENT
	if r1 == 0 || r1 == ^uintptr(0) {
		return nil
	}
	info := r1
	defer fidoProcSetupDiDestroyDeviceInfoList.Call(info)
	found := []string{}
	for index := uint32(0); ; index++ {
		device := fidoSPDevInfoData{CbSize: uint32(unsafe.Sizeof(fidoSPDevInfoData{}))}
		r, _, _ := fidoProcSetupDiEnumDeviceInfo.Call(
			info, uintptr(index), uintptr(unsafe.Pointer(&device)))
		if r == 0 {
			break
		}
		var regType, required uint32
		var buf [1024]byte
		r, _, _ = fidoProcSetupDiGetDeviceRegPropW.Call(
			info, uintptr(unsafe.Pointer(&device)), 0x00000001, // SPDRP_HARDWAREID
			uintptr(unsafe.Pointer(&regType)), uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)), uintptr(unsafe.Pointer(&required)))
		if r == 0 {
			continue
		}
		used := int(required)
		if used > len(buf) {
			used = len(buf)
		}
		matched := false
		for _, id := range fidoUTF16MultiStrings(buf[:used]) {
			if strings.EqualFold(id, hwid) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		var instanceBuf [512]uint16
		var instanceRequired uint32
		r, _, _ = fidoProcSetupDiGetDeviceInstanceIDW.Call(
			info, uintptr(unsafe.Pointer(&device)),
			uintptr(unsafe.Pointer(&instanceBuf[0])), uintptr(len(instanceBuf)),
			uintptr(unsafe.Pointer(&instanceRequired)))
		if r != 0 {
			if id := windows.UTF16ToString(instanceBuf[:]); id != "" {
				found = append(found, id)
			}
		}
	}
	return found
}

type fidoSPDevInfoData struct {
	CbSize    uint32
	ClassGUID windows.GUID
	DevInst   uint32
	Reserved  uintptr
}

func fidoLastErrorNumber(err error) uint32 {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return uint32(errno)
	}
	return 0
}

// fidoInstallDeviceNode 等价于 Python _install_device_node（SetupAPI/newdev）。
func fidoInstallDeviceNode(infPath, hwid, instanceID, classGUID string) (bool, string) {
	classID, ok := tsbParseGUID(classGUID)
	if !ok {
		return false, "设备类 GUID 无效: " + classGUID
	}
	r1, _, callErr := fidoProcSetupDiCreateDeviceInfoList.Call(uintptr(unsafe.Pointer(&classID)), 0)
	if r1 == 0 || r1 == ^uintptr(0) {
		return false, fmt.Sprintf("SetupDiCreateDeviceInfoList 失败（错误码 %d）", fidoLastErrorNumber(callErr))
	}
	info := r1
	defer fidoProcSetupDiDestroyDeviceInfoList.Call(info)

	instancePtr, err := windows.UTF16PtrFromString(instanceID)
	if err != nil {
		return false, err.Error()
	}
	device := fidoSPDevInfoData{CbSize: uint32(unsafe.Sizeof(fidoSPDevInfoData{}))}
	r1, _, callErr = fidoProcSetupDiCreateDeviceInfoW.Call(
		info, uintptr(unsafe.Pointer(instancePtr)), uintptr(unsafe.Pointer(&classID)),
		0, 0, 0, uintptr(unsafe.Pointer(&device)))
	if r1 == 0 {
		return false, fmt.Sprintf("创建设备信息失败（错误码 %d）", fidoLastErrorNumber(callErr))
	}
	units := utf16.Encode([]rune(hwid))
	units = append(units, 0, 0)
	buf := make([]byte, len(units)*2)
	for i, u := range units {
		buf[i*2] = byte(u)
		buf[i*2+1] = byte(u >> 8)
	}
	r1, _, callErr = fidoProcSetupDiSetDeviceRegPropertyW.Call(
		info, uintptr(unsafe.Pointer(&device)), 0x00000001,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r1 == 0 {
		return false, fmt.Sprintf("写 HardwareID 失败（错误码 %d）", fidoLastErrorNumber(callErr))
	}
	r1, _, callErr = fidoProcSetupDiCallClassInstaller.Call(0x00000019, info, uintptr(unsafe.Pointer(&device)))
	if r1 == 0 {
		return false, fmt.Sprintf("注册设备失败（错误码 %d）", fidoLastErrorNumber(callErr))
	}
	hwidPtr, _ := windows.UTF16PtrFromString(hwid)
	infPtr, _ := windows.UTF16PtrFromString(infPath)
	var reboot int32
	r1, _, callErr = fidoProcUpdateDriverForPnP.Call(
		0, uintptr(unsafe.Pointer(hwidPtr)), uintptr(unsafe.Pointer(infPtr)),
		0x00000001, uintptr(unsafe.Pointer(&reboot)))
	if r1 == 0 {
		code := fidoLastErrorNumber(callErr)
		hint := fidoDriverErrorHints[code]
		sep := ""
		if hint != "" {
			sep = "："
		}
		return false, fmt.Sprintf("安装驱动失败（错误码 %d / 0x%X）%s%s", code, code, sep, hint)
	}
	text := "设备节点已创建"
	if reboot != 0 {
		text += "（需要重启系统）"
	}
	return true, text
}

func (r *fidoRuntime) installDriver() (bool, []string) {
	log := []string{}
	if !r.isAdmin() {
		return false, []string{"需要管理员权限：请以管理员身份运行本程序后再安装驱动"}
	}
	if ok, text := r.runtimeReady(); !ok {
		return false, []string{text}
	}
	if state, text, _ := r.driverState(); state == "ok" {
		return true, []string{"驱动已安装，无需重复安装：" + text}
	}
	settled := func() bool {
		for i := 0; i < 15; i++ {
			state, text, _ := r.driverState()
			if state == "ok" {
				log = append(log, text)
				return true
			}
			r.sleep(400 * time.Millisecond)
		}
		return false
	}
	exe := r.usbipExe()
	if r.fileExists(exe) {
		for _, item := range []struct{ flag, label string }{{"-u", "ude"}, {"-w", "wdm"}} {
			log = append(log, fmt.Sprintf("调用 usbip install %s -f（%s 版虚拟总线）", item.flag, item.label))
			code, output, _ := r.run(300*time.Second, exe, r.usbipDir(), "", "install", item.flag, "-f")
			if output != "" {
				lines := strings.Split(strings.TrimSpace(output), "\n")
				log = append(log, lines[:min(len(lines), 8)]...)
			}
			log = append(log, fmt.Sprintf("usbip install 返回 %d", code))
			if settled() {
				return true, log
			}
		}
	}
	for _, candidate := range fidoDrivers {
		infPath := filepath.Join(r.usbipDir(), candidate.Inf)
		if !r.fileExists(infPath) {
			log = append(log, "缺少驱动包："+infPath)
			continue
		}
		log = append(log, "正在安装驱动包："+candidate.Name)
		code, output, _ := r.run(180*time.Second, "pnputil", "", "", "/add-driver", infPath, "/install")
		if output != "" {
			lines := strings.Split(strings.TrimSpace(output), "\n")
			log = append(log, lines[:min(len(lines), 6)]...)
		}
		if code != 0 && code != 3010 {
			log = append(log, fmt.Sprintf("pnputil 返回 %d（继续尝试直接创建/更新设备节点）", code))
		}
		if settled() {
			return true, log
		}
		ok, text := fidoInstallDeviceNode(infPath, candidate.HWID, candidate.Instance, candidate.Class)
		log = append(log, text)
		if !ok {
			continue
		}
		if settled() {
			return true, log
		}
		log = append(log, "设备节点已创建但未启动，尝试重启设备节点")
		_, _, _ = r.run(60*time.Second, "pnputil", "", "", "/restart-device", candidate.Instance)
		if settled() {
			return true, log
		}
	}
	log = append(log, "驱动安装未成功。请查看「签名诊断」结果，再决定是安装发布者证书还是临时开启测试签名。")
	return false, log
}

func (r *fidoRuntime) uninstallDriver() (bool, []string) {
	log := []string{}
	if !r.isAdmin() {
		return false, []string{"需要管理员权限"}
	}
	exe := r.usbipExe()
	if r.fileExists(exe) {
		code, output, _ := r.run(180*time.Second, exe, r.usbipDir(), "", "uninstall")
		log = append(log, fmt.Sprintf("usbip uninstall 返回 %d", code))
		if output != "" {
			lines := strings.Split(strings.TrimSpace(output), "\n")
			log = append(log, lines[:min(len(lines), 6)]...)
		}
	}
	for _, candidate := range fidoDrivers {
		instances := r.driverInstances(&candidate)
		for _, instance := range instances {
			if state, _ := r.devnodeState(instance); state == "missing" {
				continue
			}
			code, output, _ := r.run(120*time.Second, "pnputil", "", "", "/remove-device", instance)
			log = append(log, fmt.Sprintf("移除设备 %s（返回 %d）", instance, code))
			if output != "" {
				lines := strings.Split(strings.TrimSpace(output), "\n")
				log = append(log, lines[:min(len(lines), 4)]...)
			}
		}
	}
	for _, name := range []string{"usbip_vhci_ude.inf", "usbip_vhci.inf"} {
		code, _, _ := r.run(120*time.Second, "pnputil", "", "", "/delete-driver", name, "/uninstall", "/force")
		log = append(log, fmt.Sprintf("删除驱动包 %s（返回 %d）", name, code))
	}
	log = append(log, "如仍提示驱动被占用，重启后再试。")
	return true, log
}

// --------------------------------------------------------------------------- //
// 签名诊断
// --------------------------------------------------------------------------- //

type fidoSignatureFile struct {
	Name  string
	State string
}

type fidoSignatureReport struct {
	TestSigning string
	Files       []fidoSignatureFile
}

type fidoWinTrustFileInfo struct {
	CbStruct     uint32
	Path         *uint16
	File         uintptr
	KnownSubject uintptr
}

type fidoWinTrustData struct {
	CbStruct           uint32
	PolicyCallbackData uintptr
	SIPClientData      uintptr
	UIChoice           uint32
	RevocationChecks   uint32
	UnionChoice        uint32
	File               *fidoWinTrustFileInfo
	StateAction        uint32
	WVTStateData       uintptr
	URLReference       *uint16
	ProvFlags          uint32
	UIContext          uint32
}

var (
	fidoWintrust      = windows.NewLazySystemDLL("wintrust.dll")
	fidoProcWinVerify = fidoWintrust.NewProc("WinVerifyTrust")
)

var fidoTestsigningRe = regexp.MustCompile(`(?i)testsigning\s+(\w+)`)

func fidoTrustState(path string) string {
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return "文件缺失"
	}
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "无法检查（" + err.Error() + "）"
	}
	action := windows.GUID{Data1: 0x00AAC56B, Data2: 0xCD44, Data3: 0x11D0, Data4: [8]byte{0x8c, 0xc2, 0x00, 0xc0, 0x4f, 0xc2, 0x95, 0xee}}
	fileInfo := fidoWinTrustFileInfo{
		CbStruct: uint32(unsafe.Sizeof(fidoWinTrustFileInfo{})),
		Path:     pathPtr,
	}
	data := fidoWinTrustData{
		CbStruct:         uint32(unsafe.Sizeof(fidoWinTrustData{})),
		UIChoice:         2,
		RevocationChecks: 0,
		UnionChoice:      1,
		File:             &fileInfo,
		StateAction:      1,
		ProvFlags:        0x00001000,
	}
	r1, _, _ := fidoProcWinVerify.Call(^uintptr(0), uintptr(unsafe.Pointer(&action)), uintptr(unsafe.Pointer(&data)))
	code := uint32(int32(r1))
	data.StateAction = 2
	_, _, _ = fidoProcWinVerify.Call(^uintptr(0), uintptr(unsafe.Pointer(&action)), uintptr(unsafe.Pointer(&data)))
	if code == 0 {
		return "签名受信任"
	}
	hints := map[uint32]string{
		0x800B0100: "未签名（缺少签名或目录文件）",
		0x800B0109: "签名不受信任（根证书不在受信任列表）",
		0x800B010A: "证书链无法构建（缺少中间证书）",
		0x800B010C: "证书已被吊销",
		0x800B0110: "证书用途不匹配",
		0x80096010: "签名摘要不匹配（文件被修改）",
		0x800B0101: "证书已过期",
	}
	if text, ok := hints[code]; ok {
		return text
	}
	return fmt.Sprintf("签名校验失败（0x%08X）", code)
}

func (r *fidoRuntime) signatureReport() fidoSignatureReport {
	report := fidoSignatureReport{TestSigning: "未知"}
	code, output, err := r.run(30*time.Second, "bcdedit", "", "", "/enum", "{current}")
	if err == nil && code == 0 {
		match := fidoTestsigningRe.FindStringSubmatch(output)
		if match != nil {
			value := strings.ToLower(match[1])
			if value != "" {
				value = strings.ToUpper(value[:1]) + value[1:]
			}
			report.TestSigning = value
		} else {
			report.TestSigning = "Off"
		}
	}
	for _, name := range []string{"usbip_vhci_ude.sys", "usbip_vhci_ude.cat", "usbip_vhci.sys", "usbip_vhci.cat"} {
		report.Files = append(report.Files, fidoSignatureFile{Name: name, State: fidoTrustState(filepath.Join(r.usbipDir(), name))})
	}
	return report
}

// --------------------------------------------------------------------------- //
// 汇总状态
// --------------------------------------------------------------------------- //

type fidoRuntimeStatus struct {
	Runtime     bool
	RuntimeText string
	Driver      string
	DriverText  string
	PID         int
	Process     bool
	Port        bool
	Device      bool
	Admin       bool
	Log         string
	RuntimeDir  string
}

func (r *fidoRuntime) status() fidoRuntimeStatus {
	ready, readyText := r.runtimeReady()
	state, stateText, _ := r.driverState()
	pid := r.servicePID()
	return fidoRuntimeStatus{
		Runtime:     ready,
		RuntimeText: readyText,
		Driver:      state,
		DriverText:  stateText,
		PID:         pid,
		Process:     pid != 0,
		Port:        r.portOpen(fidoUSBIPPort, 400*time.Millisecond),
		Device:      r.deviceAttached(),
		Admin:       r.isAdmin(),
		Log:         r.logPath(),
		RuntimeDir:  r.runtimeDir(),
	}
}
