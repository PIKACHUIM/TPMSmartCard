package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	b "tpmsmartcard/desktop/internal/backend"
)

func TestSettingsRedesignedSSHAndFIDO(t *testing.T) {
	a := fixture(t, "light")
	orig := a.Call
	var actions []string
	a.Call = func(m string, p V) (b.Result, error) {
		r, err := orig(m, p)
		if err == nil && m == "settings.startup" && p["action"] != "" {
			actions = append(actions, p["action"]+"="+p["value"])
			if p["action"] == "fido" && r.State != nil {
				r.State["fido"] = p["value"]
			}
		}
		return r, err
	}
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1600, 960))
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.Press("id:msg_set_title")

	// 启动设置：新增 FIDO 服务开机自启开关，保留原有开关与 OpenSC 安装。
	app.Press("id:tab-startup")
	app.WaitFor("id:app", 3*time.Second)
	app.Find("id:startup-fido")
	app.Find("id:install")
	app.WaitFor("text:"+a.t("msg_set_startup_fido"), 3*time.Second)
	app.Press("id:startup-fido")
	app.WaitUntil(3*time.Second, func() bool {
		for _, action := range actions {
			if action == "fido=1" {
				return true
			}
		}
		return false
	})

	// SSH 登录设置：状态徽章、指标卡、可复制信息行、分组开关。
	app.Press("id:tab-ssh")
	app.WaitFor("id:builtin", 3*time.Second)
	for _, id := range []string{
		"ssh-status-badge", "ssh-metric-cert", "ssh-metric-keys", "ssh-copy-git",
		"ssh-copy-authorized-keys", "stop", "check", "open", "builtin", "register", "git",
	} {
		app.Find("id:" + id)
	}
	if app.Exists("id:ssh-copy-git") == false {
		t.Fatal("SSH 设置缺少 Git ssh 信息行")
	}
	app.Press("id:ssh-copy-authorized-keys")
	if app.Clipboard != `C:\Users\demo\.ssh\authorized_keys` {
		t.Fatalf("复制 authorized_keys 失败: %q", app.Clipboard)
	}
	app.Find("id:ssh-metric-keys-value")
	for _, raw := range []string{"代理运行中\n当前登记的证书", "当前登记的证书：Developer Certificate"} {
		if app.Exists("text:" + raw) {
			t.Fatalf("SSH 设置仍以长文本堆砌摘要: %q", raw)
		}
	}

	// FIDO 环境：状态徽章、四项指标、操作分组、折叠故障排查与启动设置跳转。
	app.Press("id:tab-fido")
	app.WaitFor("id:pin-mode", 3*time.Second)
	for _, id := range []string{
		"fido-env-status", "fido-metric-service", "fido-metric-driver", "fido-metric-runtime",
		"fido-metric-autostart", "fido-copy-log", "fido-refresh", "fido-startup-link",
		"check", "install", "stop", "auto", "pin-mode", "fido-card", "fido-help-toggle", "navPasskeys",
	} {
		app.Find("id:" + id)
	}
	if app.Exists("text:" + a.t("msg_fido_help_driver")) {
		t.Fatal("故障排查默认应折叠")
	}
	app.Press("id:fido-help-toggle")
	app.WaitFor("text:"+a.t("msg_fido_help_driver"), 3*time.Second)
	app.Find("text:" + a.t("msg_fido_help_sign"))
	app.Find("text:" + a.t("msg_fido_help_pin"))
	app.Press("id:fido-refresh")
	app.WaitForGone("text:"+"处理中", 3*time.Second)
	app.Find("id:fido-env-status")
	app.Press("id:fido-copy-log")
	if !strings.HasSuffix(app.Clipboard, `fido.log`) {
		t.Fatalf("复制 FIDO 日志路径失败: %q", app.Clipboard)
	}
	app.Press("id:fido-startup-link")
	app.WaitFor("id:startup-fido", 3*time.Second)
	if a.tab != "startup" {
		t.Fatalf("FIDO 页未跳转到启动设置: %q", a.tab)
	}
}

func TestSettingsRedesignedLayoutNarrowAndThemes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		theme  string
		width  int
		height int
	}{
		{"wide-light", "light", 1600, 960},
		{"narrow-dark", "dark", 650, 560},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := fixture(t, tc.theme)
			app := nsgotest.Start(t, a.Render, nsgotest.Size(c.Points(tc.width), c.Points(tc.height)))
			app.WaitFor("id:manage-0001", 3*time.Second)
			app.Press("id:msg_set_title")
			selectSettingsTab(app, "ssh")
			app.WaitFor("id:builtin", 3*time.Second)
			ids := []string{"ssh-status-badge", "ssh-metric-cert", "ssh-metric-keys", "ssh-copy-git", "ssh-copy-authorized-keys", "stop", "check", "open"}
			checkSettingsBounds(t, app, tc.width, tc.height, ids)
			selectSettingsTab(app, "fido")
			app.WaitFor("id:pin-mode", 3*time.Second)
			ids = []string{"fido-env-status", "fido-metric-service", "fido-metric-driver", "fido-metric-runtime", "fido-metric-autostart", "fido-copy-log", "check", "install", "stop", "fido-refresh", "fido-startup-link"}
			checkSettingsBounds(t, app, tc.width, tc.height, ids)
			selectSettingsTab(app, "startup")
			app.WaitFor("id:app", 3*time.Second)
			checkSettingsBounds(t, app, tc.width, tc.height, []string{"app", "startup-fido", "install"})
		})
	}
}

func selectSettingsTab(app *nsgotest.App, tab string) {
	if !app.Exists("id:tab-" + tab) {
		app.Press("id:category")
		app.WaitFor("id:tab-"+tab, 3*time.Second)
	}
	app.Press("id:tab-" + tab)
}

func checkSettingsBounds(t *testing.T, app *nsgotest.App, width, height int, ids []string) {
	t.Helper()
	boxes := make([]c.Bounds, 0, len(ids))
	for _, id := range ids {
		box := app.Find("id:" + id).Bounds()
		if box.Origin.X < -1 || box.Origin.X+box.Size.Width > c.Points(width)+1 {
			t.Fatalf("%s 水平超出窗口 %dx%d: %v", id, width, height, box)
		}
		if height > 0 && box.Origin.Y < -1 {
			t.Fatalf("%s 垂直位置异常: %v", id, box)
		}
		if box.Size.Width <= 0 || box.Size.Height <= 0 {
			t.Fatalf("%s 尺寸异常: %v", id, box)
		}
		boxes = append(boxes, box)
	}
	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			if boundsOverlap(boxes[i], boxes[j]) {
				t.Fatalf("%s 与其他控件重叠: %v %v", ids[i], boxes[i], boxes[j])
			}
		}
	}
}

func TestSettingsRedesignedLanguagesRender(t *testing.T) {
	base := fixture(t, "light")
	for _, l := range base.config.Languages {
		t.Run(l.Code, func(t *testing.T) {
			a := fixture(t, "light")
			translated, err := os.ReadFile(filepath.Join(a.Root, "Config", "locales", l.Code+".json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(translated, &a.config.Labels); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(a.Root, "Config", "desktop.json"))
			if err != nil {
				t.Fatal(err)
			}
			var locales map[string]V
			if err = json.Unmarshal(data, &locales); err != nil {
				t.Fatal(err)
			}
			for k, v := range locales[l.Code] {
				a.config.Labels[k] = v
			}
			a.config.Locale = l.Code
			app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
			app.WaitFor("id:manage-0001", 3*time.Second)
			app.Press("id:msg_set_title")
			app.Press("id:tab-ssh")
			app.WaitFor("id:builtin", 3*time.Second)
			app.Find("text:" + a.t("msg_set_ssh_sub"))
			app.Press("id:tab-fido")
			app.WaitFor("id:pin-mode", 3*time.Second)
			app.Find("text:" + a.t("msg_fido_sub"))
			app.Press("id:tab-startup")
			app.WaitFor("id:app", 3*time.Second)
			app.Find("text:" + a.t("msg_set_startup_fido"))
		})
	}
}

func TestSettingsRedesignedLocaleKeysComplete(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	codes := []string{"zh-Hans", "zh-Hant", "en", "ja", "ko", "de", "fr", "es", "it", "pt", "ru"}
	required := []string{
		"msg_set_startup_head", "msg_set_startup_app_tip", "msg_set_startup_fido", "msg_set_startup_fido_tip",
		"msg_set_startup_agent_tip", "msg_set_startup_tip", "msg_set_startup_agent_builtin",
		"msg_set_ssh_sub", "msg_set_ssh_tip", "msg_set_ssh_builtin", "msg_set_ssh_builtin_tip",
		"msg_set_ssh_register", "msg_set_ssh_register_tip", "msg_set_ssh_git", "msg_set_ssh_git_tip",
		"msg_set_ssh_git_native", "msg_set_ssh_metric_cert", "msg_set_ssh_metric_keys",
		"msg_set_ssh_git_ssh", "msg_set_ssh_authorized_keys", "msg_set_ssh_options",
		"msg_fido_sub", "msg_fido_tip", "msg_fido_auto", "msg_fido_auto_tip",
		"msg_fido_metric_service", "msg_fido_metric_driver", "msg_fido_metric_runtime", "msg_fido_metric_autostart",
		"msg_fido_state_running", "msg_fido_state_stopped", "msg_fido_driver_ok", "msg_fido_driver_error",
		"msg_fido_driver_missing_state", "msg_fido_options", "msg_fido_startup_hint", "msg_fido_log",
		"msg_fido_help", "msg_fido_help_driver", "msg_fido_help_sign", "msg_fido_help_pin",
		"msg_fido_pin_mode", "msg_fido_card_label", "msg_fido_clientpin_tip", "msg_fido_driver_missing",
	}
	desktopData, err := os.ReadFile(filepath.Join(root, "resources", "Config", "desktop.json"))
	if err != nil {
		t.Fatal(err)
	}
	var desktop map[string]map[string]string
	if err = json.Unmarshal(desktopData, &desktop); err != nil {
		t.Fatal(err)
	}
	for _, code := range codes {
		raw, err := os.ReadFile(filepath.Join(root, "resources", "Config", "locales", code+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var loc map[string]string
		if err = json.Unmarshal(raw, &loc); err != nil {
			t.Fatal(err)
		}
		for _, key := range required {
			if strings.TrimSpace(loc[key]) == "" {
				t.Fatalf("%s locale 缺少文案 %s", code, key)
			}
			if strings.TrimSpace(desktop[code][key]) == "" {
				t.Fatalf("%s desktop.json 缺少文案 %s", code, key)
			}
		}
		if code == "zh-Hans" {
			for _, key := range []string{"msg_set_ssh_tip", "msg_set_ssh_register_tip", "msg_fido_tip", "msg_set_startup_tip"} {
				if len([]rune(loc[key])) > 70 {
					t.Fatalf("zh-Hans %s 文案仍过长: %q", key, loc[key])
				}
			}
		}
	}
}
