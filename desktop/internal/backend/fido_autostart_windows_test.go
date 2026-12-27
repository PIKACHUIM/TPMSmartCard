package backend

import (
	"strings"
	"testing"
)

func TestFidoAutoStartEnabled(t *testing.T) {
	cases := []struct {
		name     string
		settings fidoStoreSettings
		want     bool
	}{
		{"disabled", fidoStoreSettings{}, false},
		{"app start", fidoStoreSettings{Enabled: true}, true},
		{"boot start", fidoStoreSettings{Autostart: true}, true},
		{"both", fidoStoreSettings{Enabled: true, Autostart: true}, true},
	}
	for _, tc := range cases {
		if got := fidoAutoStartEnabled(tc.settings); got != tc.want {
			t.Errorf("%s: fidoAutoStartEnabled() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestApplyFidoAutostartPersistsAndStops(t *testing.T) {
	_, root := fidoTestEnv(t)
	svc := fidoIsolatedService(root, fidoTestLabels())
	if svc.settings().Autostart {
		t.Fatal("新增 FIDO 开机自启默认应关闭")
	}
	// 驱动未就绪时启动失败，但自启开关仍应持久化，供下次登录重试。
	ok, text := applyFidoAutostart(svc, true)
	if ok || !strings.Contains(text, "USB/IP 虚拟总线驱动未就绪") {
		t.Fatalf("驱动未就绪应返回可读错误: ok=%v text=%q", ok, text)
	}
	if !svc.settings().Autostart {
		t.Fatal("开启后 autostart 未写入 FIDO 设置")
	}
	ok, text = applyFidoAutostart(svc, false)
	if !ok || text != "" || svc.settings().Autostart || svc.running() {
		t.Fatalf("关闭后状态异常: ok=%v text=%q settings=%+v", ok, text, svc.settings())
	}
}

func TestFidoSettingsExposeStructuredState(t *testing.T) {
	_, root := fidoTestEnv(t)
	svc := fidoIsolatedService(root, fidoTestLabels())
	svc.runtime.driverStateFn = func() (string, string, *fidoDriverDef) {
		return "ok", "USB/IP 虚拟总线已就绪（usbip_vhci_ude）", &fidoDrivers[0]
	}
	svc.runtime.deviceAttachedFn = func() bool { return true }
	if _, err := svc.updateSettings(map[string]any{"autostart": true}); err != nil {
		t.Fatal(err)
	}
	c := &Client{root: root, labels: fidoTestLabels(), fidoSvc: svc}
	r, err := c.Call("settings.fido", Values{"action": "", "value": ""})
	if err != nil || r.Error != "" {
		t.Fatalf("settings.fido 读取失败: %v %+v", err, r)
	}
	for _, key := range []string{"driver", "driver_text", "runtime_ok", "runtime_text", "ready", "autostart", "log", "service", "process", "device", "error", "summary"} {
		if _, ok := r.State[key]; !ok {
			t.Fatalf("settings.fido State 缺少结构化字段 %q: %v", key, r.State)
		}
	}
	if r.State["driver"] != "ok" || r.State["runtime_text"] != "clientpin v2" || r.State["autostart"] != "True" {
		t.Fatalf("settings.fido 结构化状态不符: %v", r.State)
	}
	if r.State["ready"] != "True" && r.State["service"] == "True" {
		t.Fatalf("ready 字段与 service 状态矛盾: %v", r.State)
	}
}
