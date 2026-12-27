package appservice

import (
	"strings"
	"testing"
)

func TestServiceBinaryPath(t *testing.T) {
	got := ServiceBinaryPath(`C:\Program Files\TPM VSC\SmartCardAPP.exe`)
	want := `"C:\Program Files\TPM VSC\SmartCardAPP.exe" --service`
	if got != want {
		t.Fatalf("ServiceBinaryPath() = %q，期望 %q", got, want)
	}
	if !strings.Contains(got, `"`) || !strings.HasSuffix(got, " "+ServiceArg) {
		t.Fatalf("服务命令行缺少引号或参数：%q", got)
	}
}

func TestLaunchCommandLine(t *testing.T) {
	got := LaunchCommandLine(`C:\Program Files\TPM VSC\SmartCardAPP.exe`)
	want := `"C:\Program Files\TPM VSC\SmartCardAPP.exe" --minimized`
	if got != want {
		t.Fatalf("LaunchCommandLine() = %q，期望 %q", got, want)
	}
}

func TestServiceConstants(t *testing.T) {
	if ServiceName != "TPMSmartCardAutoStart" {
		t.Fatalf("服务名变更需同步 install.iss：%q", ServiceName)
	}
	if ServiceArg != "--service" || GUIMinimizedArg != "--minimized" {
		t.Fatalf("服务参数常量异常：%q %q", ServiceArg, GUIMinimizedArg)
	}
}
