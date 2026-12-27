package startup

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"tpmsmartcard/desktop/internal/appservice"
)

const (
	runKey          = `Software\Microsoft\Windows\CurrentVersion\Run`
	appTaskName     = "TPMSmartCard"
	agentTaskName   = "WinCryptSSHAgent"
	fidoTaskName    = "TPMSmartCardFido"
	appMinimizedArg = "--minimized"
	sshAgentName    = "SSHCardAgent.exe"
	commandTimeout  = 60 * time.Second
)

var powershellArgs = []string{
	"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
}

type autoStartEntry struct {
	key      string
	command  string
	args     []string
	elevated bool
	service  bool
}

// Status 返回启动设置页的状态字段，字段与 Python DesktopSettings 的
// page == 'startup' 保持一致（布尔值使用 "True"/"False"）。
func Status(root string, appProgram ...string) map[string]string {
	if root != "" {
		root = absolutePath(root)
	}
	program := ""
	if len(appProgram) > 0 {
		program = appProgram[0]
	}
	entries, builtin := entriesFor(root, program, "")
	return buildState(root, entries, builtin)
}

// Action 执行启动设置页的操作（app / agent / install）。
// value == "1" 表示启用，其它值表示停用。安装成功时 message 为空，
// 失败时 message 为按当前界面语言生成的错误说明。
func Action(root, appProgram, agentPath, action, value string) (state map[string]string, message string, ok bool) {
	if root != "" {
		root = absolutePath(root)
	}
	entries, builtin := entriesFor(root, appProgram, agentPath)
	on := value == "1"
	ok = true
	if entry, exists := entries[action]; exists {
		var err error
		if on {
			err = entry.enable()
		} else {
			err = entry.disable()
		}
		if err != nil {
			ok = false
			message = startupFailText(root, action, err)
		} else {
			ok = entry.isEnabled() == on
			if !ok {
				message = startupFailText(root, action, nil)
			}
		}
	}
	if action == "install" {
		installed, code, logPath := installOpenSC(root, openscInstallTimeout)
		ok = installed
		if !installed {
			message = installFailText(root, code, logPath)
		}
	}
	state = buildState(root, entries, builtin)
	return state, message, ok
}

func entriesFor(root, appProgram, agentPath string) (map[string]autoStartEntry, bool) {
	builtin := builtinEnabled()
	entries := map[string]autoStartEntry{
		"app":  appEntry(root, appProgram),
		"fido": fidoEntry(root, appProgram),
	}
	if path := resolveAgentPath(root, agentPath); path != "" && !builtin {
		entries["agent"] = agentEntry(path)
	}
	return entries, builtin
}

func buildState(root string, entries map[string]autoStartEntry, builtin bool) map[string]string {
	state := make(map[string]string, len(entries)+2)
	for name, entry := range entries {
		state[name] = pyBool(entry.isEnabled())
	}
	state["builtin"] = pyBool(builtin)
	state["opensc"] = openscText(root)
	return state
}

func appEntry(root, appProgram string) autoStartEntry {
	program := appProgram
	if program == "" {
		program = filepath.Join(root, "SmartCardAPP.exe")
	}
	return autoStartEntry{
		key:      appTaskName,
		command:  absolutePath(program),
		args:     []string{appMinimizedArg},
		elevated: true,
		service:  true,
	}
}

func startupFailText(root, action string, err error) string {
	tr := newTranslator(root)
	if err != nil && action == "app" {
		key := "msg_set_startup_service_fail"
		if template := tr.t(key); template != key && template != "" {
			return tr.tp(key, err.Error())
		}
	}
	return tr.t("msg_set_startup_fail")
}

// fidoEntry 注册登录时的 FIDO2 服务自启。FIDO2 运行时内嵌在主程序进程中，
// 因此计划任务以最高权限（避免 UAC）启动主程序并最小化到托盘；主程序启动后
// 根据 Fido/settings.json 的 autostart 自动拉起 fido-go.exe 与虚拟总线设备。
func fidoEntry(root, appProgram string) autoStartEntry {
	program := appProgram
	if program == "" {
		program = filepath.Join(root, "SmartCardAPP.exe")
	}
	return autoStartEntry{
		key:      fidoTaskName,
		command:  absolutePath(program),
		args:     []string{appMinimizedArg},
		elevated: true,
	}
}

func agentEntry(path string) autoStartEntry {
	return autoStartEntry{
		key:     agentTaskName,
		command: absolutePath(path),
	}
}

func resolveAgentPath(root, agentPath string) string {
	path := agentPath
	if path == "" {
		path = filepath.Join(root, sshAgentName)
	}
	if path == "" {
		return ""
	}
	path = absolutePath(path)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}

func pyBool(value bool) string {
	if value {
		return "True"
	}
	return "False"
}

func absolutePath(path string) string {
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func systemDirectory() string {
	if dir, err := windows.GetSystemDirectory(); err == nil && dir != "" {
		return dir
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32")
}

func systemTool(name string) string {
	return filepath.Join(systemDirectory(), name)
}

func powershellPath() string {
	return filepath.Join(systemDirectory(), "WindowsPowerShell", "v1.0", "powershell.exe")
}

func runCommand(args []string, timeout time.Duration) (bool, string) {
	if len(args) == 0 {
		return false, "empty command"
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	output, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(output))
	if err == nil {
		return true, text
	}
	if ctx.Err() == context.DeadlineExceeded {
		if text == "" {
			text = "timeout"
		}
		return false, text
	}
	if _, isExit := err.(*exec.ExitError); isExit {
		return false, text
	}
	if text != "" {
		return false, text
	}
	return false, err.Error()
}

func (e autoStartEntry) commandLine() string {
	return runCommandLine(e.command, e.args)
}

func (e autoStartEntry) hasTask() bool {
	ok, _ := runCommand([]string{systemTool("schtasks.exe"), "/query", "/tn", e.key}, commandTimeout)
	return ok
}

func (e autoStartEntry) runValue() string {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, err := key.GetStringValue(e.key)
	if err != nil {
		return ""
	}
	return value
}

func (e autoStartEntry) isEnabled() bool {
	if e.service {
		return appservice.Enabled() || e.hasLegacy()
	}
	return e.hasLegacy()
}

func (e autoStartEntry) hasLegacy() bool {
	return e.hasTask() || e.runValue() != ""
}

func (e autoStartEntry) enable() error {
	if e.service {
		// 迁移旧的计划任务 / Run 键，避免与服务方式双重启动或登录弹 UAC。
		e.disableLegacy()
		return appservice.Ensure(e.command)
	}
	e.disableLegacy()
	if e.elevated && e.createTask() {
		return nil
	}
	e.writeRunValue()
	return nil
}

func (e autoStartEntry) disable() error {
	if e.service {
		err := appservice.Remove()
		e.disableLegacy()
		return err
	}
	e.disableLegacy()
	return nil
}

func (e autoStartEntry) disableLegacy() {
	if e.hasTask() {
		runCommand([]string{systemTool("schtasks.exe"), "/delete", "/tn", e.key, "/f"}, commandTimeout)
	}
	e.deleteRunValue()
}

func (e autoStartEntry) createTask() bool {
	if !e.elevated {
		return false
	}
	args := append(append([]string{}, powershellArgs...), "-Command", scheduledTaskScript(e.key, e.command, e.args))
	ok, _ := runCommand(append([]string{powershellPath()}, args...), commandTimeout)
	return ok
}

func (e autoStartEntry) writeRunValue() bool {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.WRITE)
	if err != nil {
		return false
	}
	defer key.Close()
	return key.SetStringValue(e.key, e.commandLine()) == nil
}

func (e autoStartEntry) deleteRunValue() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	return key.DeleteValue(e.key) == nil
}

// runCommandLine 构造注册表 Run 值内容，与 Python AutoStart.command_line 一致。
func runCommandLine(command string, args []string) string {
	text := `"` + command + `"`
	for _, arg := range args {
		if strings.Contains(arg, " ") {
			text += ` "` + arg + `"`
		} else {
			text += " " + arg
		}
	}
	return text
}

func quotePowerShell(text string) string {
	return "'" + strings.ReplaceAll(text, "'", "''") + "'"
}

// scheduledTaskScript 构造「登录触发 + 最高权限」计划任务的 PowerShell 脚本。
func scheduledTaskScript(name, command string, args []string) string {
	arguments := ""
	if len(args) > 0 {
		arguments = " -Argument " + quotePowerShell(strings.Join(args, " "))
	}
	return "$ErrorActionPreference='Stop';" +
		"$action=New-ScheduledTaskAction -Execute " + quotePowerShell(command) + arguments + ";" +
		"$trigger=New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME;" +
		"$settings=New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries" +
		" -DontStopIfGoingOnBatteries" +
		" -ExecutionTimeLimit (New-TimeSpan -Seconds 0)" +
		" -MultipleInstances IgnoreNew;" +
		"$principal=New-ScheduledTaskPrincipal -UserId $env:USERNAME" +
		" -LogonType Interactive -RunLevel Highest;" +
		"Register-ScheduledTask -TaskName " + quotePowerShell(name) + " -Action $action" +
		" -Trigger $trigger -Settings $settings -Principal $principal -Force" +
		" | Out-Null"
}

// 供测试和错误信息拼接使用。
func exitCodeText(code int) string {
	if code < 0 {
		return "-"
	}
	return strconv.Itoa(code)
}
