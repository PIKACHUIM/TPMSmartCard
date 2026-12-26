package startup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCommandLine(t *testing.T) {
	cases := []struct {
		command string
		args    []string
		want    string
	}{
		{`C:\Program Files\TPM\SmartCardAPP.exe`, []string{"--minimized"}, `"C:\Program Files\TPM\SmartCardAPP.exe" --minimized`},
		{`C:\Apps\SSHCardAgent.exe`, nil, `"C:\Apps\SSHCardAgent.exe"`},
		{`C:\Program Files\TPM\SmartCardAPP.exe`, []string{"--minimized", "a b"}, `"C:\Program Files\TPM\SmartCardAPP.exe" --minimized "a b"`},
	}
	for _, tc := range cases {
		if got := runCommandLine(tc.command, tc.args); got != tc.want {
			t.Errorf("runCommandLine(%q, %v) = %q, want %q", tc.command, tc.args, got, tc.want)
		}
	}
}

func TestScheduledTaskScript(t *testing.T) {
	script := scheduledTaskScript("TPMSmartCard", `C:\Program Files\TPM\SmartCardAPP.exe`, []string{"--minimized"})
	wantParts := []string{
		"$ErrorActionPreference='Stop';",
		"$action=New-ScheduledTaskAction -Execute 'C:\\Program Files\\TPM\\SmartCardAPP.exe' -Argument '--minimized';",
		"$trigger=New-ScheduledTaskTrigger -AtLogOn -User $env:USERNAME;",
		"-AllowStartIfOnBatteries -DontStopIfGoingOnBatteries",
		"-ExecutionTimeLimit (New-TimeSpan -Seconds 0) -MultipleInstances IgnoreNew;",
		"$principal=New-ScheduledTaskPrincipal -UserId $env:USERNAME -LogonType Interactive -RunLevel Highest;",
		"Register-ScheduledTask -TaskName 'TPMSmartCard' -Action $action -Trigger $trigger -Settings $settings -Principal $principal -Force | Out-Null",
	}
	for _, part := range wantParts {
		if !strings.Contains(script, part) {
			t.Errorf("script missing %q:\n%s", part, script)
		}
	}
}

func TestScheduledTaskScriptWithoutArgsAndEscapesQuotes(t *testing.T) {
	script := scheduledTaskScript("WinCryptSSHAgent", `C:\O'Brien\SSHCardAgent.exe`, nil)
	if strings.Contains(script, "-Argument") {
		t.Errorf("unexpected -Argument in %s", script)
	}
	if !strings.Contains(script, `-Execute 'C:\O''Brien\SSHCardAgent.exe'`) {
		t.Errorf("single quote not escaped: %s", script)
	}
	withArg := scheduledTaskScript("TPMSmartCard", `C:\app.exe`, []string{"it's", "fine"})
	if !strings.Contains(withArg, `-Argument 'it''s fine'`) {
		t.Errorf("argument quote not escaped: %s", withArg)
	}
}

func TestMsiexecParameters(t *testing.T) {
	args := []string{"/i", `C:\Users\A B\AppData\Local\Temp\OpenSC.msi`, "/qb", "REMOVE=OpenSC_menu", "/l*v", `C:\Temp\install log.txt`}
	got := msiexecParameters(args)
	want := `/i "C:\Users\A B\AppData\Local\Temp\OpenSC.msi" /qb REMOVE=OpenSC_menu /l*v "C:\Temp\install log.txt"`
	if got != want {
		t.Errorf("msiexecParameters() = %q, want %q", got, want)
	}
}

func TestFindMSI(t *testing.T) {
	dir := t.TempDir()
	if got := findMSI(dir, "64"); got != "" {
		t.Errorf("empty dir: got %q", got)
	}
	win32 := filepath.Join(dir, "OpenSC-0.25.1_win32-Light.msi")
	if err := os.WriteFile(win32, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := findMSI(dir, "64"); got != win32 {
		t.Errorf("fallback arch: got %q, want %q", got, win32)
	}
	win64 := filepath.Join(dir, "OpenSC-0.25.1_win64-Light.msi")
	if err := os.WriteFile(win64, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := findMSI(dir, "64"); got != win64 {
		t.Errorf("native arch: got %q, want %q", got, win64)
	}
	if got := findMSI(dir, "32"); got != win32 {
		t.Errorf("32-bit arch: got %q, want %q", got, win32)
	}
}

func TestFindMSIFallbackAnyMSI(t *testing.T) {
	dir := t.TempDir()
	custom := filepath.Join(dir, "custom.MSI")
	if err := os.WriteFile(custom, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := findMSI(dir, "64"); got != custom {
		t.Errorf("custom msi: got %q, want %q", got, custom)
	}
}

func TestDirOf(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "OpenSC Project", "OpenSC")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(sub, "opensc.conf")
	if err := os.WriteFile(conf, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := dirOf(`"` + sub + `"`); got != sub {
		t.Errorf("dirOf(dir) = %q, want %q", got, sub)
	}
	if got := dirOf(conf); got != sub {
		t.Errorf("dirOf(file) = %q, want %q", got, sub)
	}
	if got := dirOf(filepath.Join(root, "missing", "file.conf")); got != "" {
		t.Errorf("dirOf(missing) = %q, want empty", got)
	}
	if got := dirOf(""); got != "" {
		t.Errorf("dirOf(empty) = %q, want empty", got)
	}
}

func TestStagedMsiPath(t *testing.T) {
	if got := stagedMsiPath(""); got != "" {
		t.Errorf("stagedMsiPath(empty) = %q", got)
	}
	got := stagedMsiPath(`C:\Pkg\OpenSC-0.25.1_win64-Light.msi`)
	want := filepath.Join(os.TempDir(), "TPMSmartCard-OpenSC", "OpenSC-0.25.1_win64-Light.msi")
	if got != want {
		t.Errorf("stagedMsiPath() = %q, want %q", got, want)
	}
}

func TestFormatLabel(t *testing.T) {
	template := "OpenSC 安装失败（退出码 %s）。原因：%s；日志：%s；包：%s"
	got := formatLabel(template, []string{"1625", "策略", "-", `C:\a.msi`})
	want := `OpenSC 安装失败（退出码 1625）。原因：策略；日志：-；包：C:\a.msi`
	if got != want {
		t.Errorf("formatLabel() = %q, want %q", got, want)
	}
	if got := formatLabel("已检测到：%s", []string{"x"}); got != "已检测到：x" {
		t.Errorf("single arg = %q", got)
	}
	if got := formatLabel("a %% b %s", []string{"c"}); got != "a % b c" {
		t.Errorf("escaped percent = %q", got)
	}
	if got := formatLabel("no args %s", nil); got != "no args %s" {
		t.Errorf("no args = %q", got)
	}
	if got := formatLabel("too few %s %s", []string{"one"}); got != "too few %s %s" {
		t.Errorf("mismatch should return template, got %q", got)
	}
}

func TestNormalizeLanguage(t *testing.T) {
	cases := map[string]string{
		"zh-TW":   "zh-Hant",
		"zh_CN":   "zh-Hans",
		"zh-Hans": "zh-Hans",
		"en-US":   "en",
		"de":      "de",
		"ja-JP":   "ja",
		"pt-br":   "pt",
		"":        "",
	}
	for input, want := range cases {
		if got := normalizeLanguage(input); got != want {
			t.Errorf("normalizeLanguage(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestExitCodeText(t *testing.T) {
	if got := exitCodeText(1625); got != "1625" {
		t.Errorf("exitCodeText(1625) = %q", got)
	}
	if got := exitCodeText(-1); got != "-" {
		t.Errorf("exitCodeText(-1) = %q", got)
	}
}
