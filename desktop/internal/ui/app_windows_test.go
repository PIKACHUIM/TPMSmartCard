package ui

import (
	"encoding/json"
	_ "github.com/nsgo-dev/nsgo"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	b "tpmsmartcard/desktop/internal/backend"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }
func fixture(t *testing.T, theme string) *App {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	if override := os.Getenv("TPMSC_TEST_ROOT"); override != "" {
		root = override
	}
	read := func(path string, into any) {
		data, err := os.ReadFile(filepath.Join(root, "Config", path))
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(data, into); err != nil {
			t.Fatal(err)
		}
	}
	var extra map[string]V
	read("desktop.json", &extra)
	var labels map[string]any
	read("locales/zh-Hans.json", &labels)
	r := b.Result{Version: "1.7.0", Labels: V{}, Locale: "zh-Hans", Prefs: V{"appearance": theme, "font": "system", "language": "system", "preset": "minimal", "sidebar": "folded", "transparent": "off"}}
	for k, v := range labels {
		if s, ok := v.(string); ok {
			r.Labels[k] = s
		}
	}
	for k, v := range extra["zh-Hans"] {
		r.Labels[k] = v
	}
	for _, code := range []string{"zh-Hans", "zh-Hant", "en", "ja", "ko", "fr", "de", "es", "it", "pt", "ru"} {
		var l map[string]any
		read("locales/"+code+".json", &l)
		r.Languages = append(r.Languages, struct{ Code, Name string }{code, l["_name"].(string)})
	}
	a := &App{Root: root, config: r}
	sshCert := b.Item{ID: "v:one", Name: "Developer Certificate", Kind: "ssh", Card: "lab", Summary: "RSA 2048", Fields: V{"source": "virtual", "fingerprint": "AABBCCDDEEFF00112233", "public_key": "ssh-rsa AAAAB3 demo"}}
	sshSystem := b.Item{ID: "s:sys", Name: "System Personal Certificate", Kind: "ssh", Summary: "Microsoft Software Key Storage Provider", Fields: V{"source": "system", "provider": "Microsoft Software Key Storage Provider", "fingerprint": "11223344556677889900", "public_key": "ssh-rsa BBBB system"}}
	a.Call = func(m string, p V) (b.Result, error) {
		switch m {
		case "ssh.catalog":
			items := []b.Item{sshCert}
			if p["system"] == "1" {
				items = append(items, sshSystem)
			}
			return b.Result{Items: items}, nil
		case "ssh.set":
			switch p["id"] {
			case sshCert.ID:
				sshCert.Registered = p["enable"] == "1"
			case sshSystem.ID:
				sshSystem.Registered = p["enable"] == "1"
			}
			return b.Result{Message: "SSH registration updated"}, nil
		case "scan":
			return b.Result{Cards: []b.Item{{ID: "lab", Name: "开发用智能卡", Summary: "0001", Fields: V{"sc_status": "[0x12], local, initialized", "card_uuid": "9338fb1ce9ff0d43aa736d7ddaea2654", "card_list": "0001", "card_path": `ROOT\SMARTCARDREADER\0001`, "sc_length": "min_len:4, max_len:15, stored_len:0"}}, {ID: "test", Name: "测试卡", Summary: "0002"}}, Items: []b.Item{{ID: "one", Name: "Developer Certificate", Kind: "cert", Card: "lab", Summary: "RSA 2048", Expiry: "2028-06-01", Fields: V{"cert_sign": "RSA 2048", "cert_stop": "2028-06-01", "user_name": "Demo", "last_name": "Example CA", "cert_open": "2025-06-01", "cert_uuid": "A2123C124B", "fingerprint_sha256": "AA:BB:CC:DD:EE:FF", "full_pem": "PEM Demo", "extensions": "X.509 Demo", "public_key": "Demo Key"}}, {ID: "two", Name: "Test Signing", Kind: "cert", Card: "lab", Summary: "RSA 2048"}, {ID: "fido:demo", Name: "example.org", Kind: "fido", Card: "lab", Summary: "Test"}}}, nil
		case "appearance":
			for k, v := range p {
				r.Prefs[k] = v
			}
			return r, nil
		case "settings.ssh":
			return b.Result{State: V{"summary": "代理运行中\n当前登记的证书：Developer Certificate\n代理可用的密钥：1 个\nGit 使用的 ssh：C:\\Windows\\System32\\OpenSSH\\ssh.exe（PATH）\nC:\\Users\\demo\\.ssh\\authorized_keys", "running": "True", "builtin": "True", "register": "True", "git": "True"}}, nil
		case "settings.startup":
			return b.Result{State: V{"app": "False", "builtin": "True", "opensc": "已检测到 OpenSC：OpenSC/bin"}}, nil
		case "settings.about_update":
			return b.Result{Version: "1.7.0", State: V{"summary": "TPM Virtual Smart Card Manager   v1.7.0\nPikachu Ren\nhttps://github.com/PIKACHUIM/TPMSmartCard"}}, nil
		case "settings.tpm":
			return b.Result{State: V{"manufacturer": "Demo", "version": "2.0", "present": "已启用", "ready": "已启用", "enabled": "已启用", "activated": "已启用", "owned": "已启用"}}, nil
		case "settings.fido":
			return b.Result{
				State:   V{"running": "True", "auto": "True", "mode": "clientpin", "card": "", "summary": "USB/IP 虚拟总线已就绪\n设备端程序：clientpin v2\n自检: OK"},
				Options: []string{"lab"},
				Items: []b.Item{{
					ID: "fido:demo", Kind: "fido", Card: "lab", Name: "example.org", Summary: "Test",
					Fields: V{"msg_fido_cred_rp": "example.org", "msg_fido_cred_user": "Test", "msg_fido_cred_card": "lab", "msg_fido_cred_uuid": "demo", "msg_fido_cred_counter": "0"},
				}},
			}, nil
		case "preview":
			return b.Result{Message: "Preview", Challenge: "Mismatch"}, nil
		default:
			return b.Result{State: V{}}, nil
		}
	}
	return a
}
func TestGoOnlyWindow(t *testing.T) {
	a := fixture(t, "light")
	a.NativeOnly = true
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.Find("id:b_add")
	app.Find("id:fido")
	app.Find("id:nav-ssh")
	app.Press("id:fido")
	app.WaitFor("id:item-0", 3*time.Second)
	if app.Exists("text:" + a.t("serviceUnavailable")) {
		t.Fatal("纯 Go 模式 FIDO 页面不应显示 serviceUnavailable")
	}
	app.Press("id:nav-ssh")
	app.WaitFor("id:ssh-cert-0", 3*time.Second)
	app.Press("id:nav-cards")
	app.Press("id:certs-0001")
	app.Press("id:item-0")
	app.Find("id:b_sys")
	app.Find("id:b_out")
	app.Find("id:deleteItem")
	app.Press("id:msg_import")
	app.Find("id:pfx")
	app.Find("id:password")
	app.Press("id:p7b")
	if app.Exists("id:password") {
		t.Fatal("P7B 不应显示密码框")
	}
	app.Press("id:back")
	app.Press("id:b_csr")
	app.Find("id:CN")
	app.Press("id:back")
	app.Press("id:msg_set_title")
	app.Find("id:tab-tpm")
	app.Find("id:tab-appearance")
	app.Find("id:tab-about_update")
	app.Find("id:tab-ssh")
	app.Find("id:tab-fido")
	app.Find("id:tab-startup")
	app.Press("id:tab-startup")
	app.WaitFor("id:app", 3*time.Second)
	app.Find("id:install")
	app.Press("id:tab-ssh")
	app.WaitFor("id:builtin", 3*time.Second)
	app.Press("id:tab-fido")
	app.WaitFor("id:pin-mode", 3*time.Second)
	if app.Exists("text:" + a.t("serviceUnavailable")) {
		t.Fatal("纯 Go 模式 FIDO 设置页不应显示 serviceUnavailable")
	}
	app.Find("id:auto")
	app.Find("id:fido-card")
	app.Find("id:check")
	app.Find("id:install")
	app.Find("id:stop")
}

func TestGoOnlyFidoPasskeysAndSettings(t *testing.T) {
	a := fixture(t, "light")
	a.NativeOnly = true
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:fido", 3*time.Second)
	app.Press("id:fido")
	app.WaitFor("id:item-0", 3*time.Second)
	if app.Exists("text:" + a.t("serviceUnavailable")) {
		t.Fatal("FIDO 凭据页不应降级为 serviceUnavailable")
	}
	app.Press("id:item-0")
	app.WaitFor("id:deleteItem", 3*time.Second)
	app.Find("id:clear")
	app.Press("id:deleteItem")
	app.WaitFor("id:confirmed", 3*time.Second)
	app.Find("id:remove")
	app.Press("id:form-panel >> id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)
	app.WaitFor("id:clear", 3*time.Second)
	app.Press("id:clear")
	app.WaitFor("id:confirmed", 3*time.Second)
	app.Press("id:form-panel >> id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)
	app.Press("id:msg_set_title")
	app.Press("id:tab-fido")
	app.WaitFor("id:pin-mode", 3*time.Second)
	if app.Exists("text:" + a.t("serviceUnavailable")) {
		t.Fatal("FIDO 设置页不应显示 serviceUnavailable")
	}
	app.Find("id:auto")
	app.Find("id:fido-card")
	app.Find("id:check")
	app.Find("id:install")
}
func TestCertificatePanelWidth(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:certs-0001", 3*time.Second)
	app.Press("id:certs-0001")
	app.Press("id:item-0")
	right := app.Find("id:right-cert_info").Bounds()
	if right.Size.Width < 480 {
		t.Fatalf("证书右栏仍然过窄: %v", right)
	}
	app.Advance(300 * time.Millisecond)
	app.Screenshot("certificate-wide.png")
}
func TestAboutAndLicenses(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:msg_set_title", 3*time.Second)
	app.Press("id:msg_set_title")
	app.Press("id:tab-about_update")
	app.WaitFor("id:about-logo", 3*time.Second)
	app.Find("text:v1.7.0 >> nth=0")
	app.Find("text:" + a.t("about_description"))
	app.Advance(250 * time.Millisecond)
	app.Screenshot("about.png")
	app.Press("id:open-licenses")
	app.WaitFor("id:license-dialog", 3*time.Second)
	if !a.licenseOpen || !strings.Contains(a.licenseText, "GNU GENERAL PUBLIC LICENSE") || !strings.Contains(a.licenseText, "SIL OPEN FONT LICENSE") {
		t.Fatalf("许可正文未加载完整")
	}
	app.Advance(300 * time.Millisecond)
	app.Screenshot("licenses.png")
	app.Press("id:license-close")
	app.WaitForGone("id:license-dialog", 3*time.Second)
}
func TestServicePages(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:fido", 3*time.Second)
	app.Find("id:fido >> text:FIDO")
	app.Find("id:nav-ssh >> text:SSH2")
	app.Press("id:fido")
	app.Find("id:item-0")
	app.Press("id:item-0")
	app.Find("id:deleteItem")
	app.Screenshot("fido-page.png")
	app.Press("id:nav-ssh")
	app.WaitFor("id:ssh-refresh", 3*time.Second)
	app.WaitFor("id:ssh-cert-0", 3*time.Second)
	app.Find("id:ssh-copy-0")
	if app.Exists("id:ssh-cert-1") {
		t.Fatal("系统证书默认不应显示")
	}
	if a.ssh.Items[0].Registered {
		t.Fatal("证书默认必须为未注册")
	}
	app.Advance(400 * time.Millisecond)
	app.Screenshot("ssh2-page.png")
	app.Press("id:ssh-show-system")
	app.WaitFor("id:ssh-cert-1", 3*time.Second)
	app.Find("id:ssh-copy-1")
	app.Find("text:System Personal Certificate")
	app.Press("id:ssh-cert-0")
	app.WaitForGone("text:处理中", 3*time.Second)
	if !a.ssh.Items[0].Registered {
		t.Fatal("打开证书开关后未刷新注册状态")
	}
	app.Advance(350 * time.Millisecond)
	app.Screenshot("ssh2-enabled.png")
	app.Press("id:ssh-cert-0")
	app.WaitForGone("text:处理中", 3*time.Second)
	if a.ssh.Items[0].Registered {
		t.Fatal("关闭证书开关后未取消注册")
	}
}
func TestCompactLanguages(t *testing.T) {
	base := fixture(t, "light")
	for _, l := range base.config.Languages {
		t.Run(l.Code, func(t *testing.T) {
			a := fixture(t, "light")
			data, err := os.ReadFile(filepath.Join(a.Root, "Config", "desktop.json"))
			if err != nil {
				t.Fatal(err)
			}
			var locales map[string]V
			if err = json.Unmarshal(data, &locales); err != nil {
				t.Fatal(err)
			}
			translated, err := os.ReadFile(filepath.Join(a.Root, "Config", "locales", l.Code+".json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(translated, &a.config.Labels); err != nil {
				t.Fatal(err)
			}
			for k, v := range locales[l.Code] {
				a.config.Labels[k] = v
			}
			a.config.Locale = l.Code
			app := nsgotest.Start(t, a.Render, nsgotest.Size(650, 560))
			app.WaitFor("id:manage-0001", 3*time.Second)
			app.Find("id:app-logo")
			for id, k := range map[string]string{"cert": "navCert", "nav-cards": "navCards", "fido": "navKeys", "nav-ssh": "navSSH", "msg_set_title": "navSettings"} {
				label := locales[l.Code][k]
				if label == "" || len([]rune(label)) > 6 {
					t.Fatalf("%s: %s", k, label)
				}
				app.Find("id:" + id + " >> text:" + label)
			}
			if l.Code == "en" || l.Code == "de" || l.Code == "ru" {
				app.Screenshot("rail-" + l.Code + ".png")
			}
		})
	}
}
func TestNativeBackupPreview(t *testing.T) {
	a := fixture(t, "light")
	a.NativeOnly = true
	a.Backup = "sample.tsb"
	app := nsgotest.Start(t, a.Render, nsgotest.Size(760, 560))
	app.WaitFor("id:tsb-preview", 3*time.Second)
	app.Advance(350 * time.Millisecond)
	if app.Exists("id:msg_confirm") {
		t.Fatal("无设备引擎时不能执行写入")
	}
	app.Press("id:msg_set_close")
	app.WaitFor("id:inspect-tsb", 3*time.Second)
}
func TestBackupConfirmation(t *testing.T) {
	a := fixture(t, "light")
	a.Backup = "sample.tsb"
	app := nsgotest.Start(t, a.Render, nsgotest.Size(760, 560))
	app.WaitFor("text:Preview", 3*time.Second)
	app.Advance(350 * time.Millisecond)
	app.Screenshot("restore-confirm.png")
	app.Press("id:msg_confirm")
	app.WaitFor("text:Mismatch", 3*time.Second)
	app.Advance(350 * time.Millisecond)
	app.Press("id:msg_cancel")
	app.WaitFor("id:certs-0001", 3*time.Second)
}
func TestCardPanelLayout(t *testing.T) {
	for _, tc := range []struct {
		name    string
		width   int
		rail    string
		overlay bool
	}{
		{"wide", 1300, "folded", false}, {"default", 1130, "folded", false}, {"expanded", 1130, "expanded", false}, {"compact", 650, "folded", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := fixture(t, "light")
			a.config.Prefs["font"] = "maple"
			a.config.Prefs["sidebar"] = tc.rail
			call := a.Call
			a.Call = func(m string, p V) (b.Result, error) {
				r, err := call(m, p)
				if m == "scan" {
					r.Cards[0].Name = "Microsoft Virtual Smart Card 0"
				}
				return r, err
			}
			app := nsgotest.Start(t, a.Render, nsgotest.Size(c.Points(tc.width), 720))
			app.WaitFor("id:manage-0001", 3*time.Second)
			before := app.Find("id:card-list-pane").Bounds()
			app.Press("id:manage-0001")
			left := app.Find("id:card-list-pane").Bounds()
			right := app.Find("id:right-card_info").Bounds()
			if right.Size.Width < c.Points(390) {
				t.Fatalf("详情栏宽度不足: %v", right)
			}
			overlay := right.Origin.X < left.Origin.X+left.Size.Width
			if overlay {
				if tc.width >= 650 && left.Size.Width != before.Size.Width {
					t.Fatalf("列表被挤压：%v -> %v", before, left)
				}
			} else if left.Size.Width < 420 || left.Origin.X+left.Size.Width > right.Origin.X {
				t.Fatalf("左右栏布局异常：%v %v", left, right)
			}
			minWidths := map[string]c.Points{"name": 300, "card_uuid": 215, "card_path": 175, "sc_status": 175, "sc_length": 215}
			for key, needed := range minWidths {
				text := app.Find("id:card-value-" + key).Bounds()
				minH, maxH := c.Points(15), c.Points(28)
				if key == "sc_length" {
					minH, maxH = 40, 65
				}
				if text.Size.Height < minH || text.Size.Height > maxH || text.Origin.X+text.Size.Width > right.Origin.X+right.Size.Width+1 || text.Size.Width < needed {
					t.Fatalf("%s 内容未按预期排版: %v, %v", key, text, right)
				}
			}
			t.Logf("左栏 %.0f，详情 %.0f", left.Size.Width, right.Size.Width)
			app.Screenshot("card-width-" + tc.name + ".png")
		})
	}
}
func TestRightPanels(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.Press("id:manage-0001")
	app.Find("id:right-card_info")
	app.Find("id:manage-0002")
	app.Screenshot("card-panel.png")
	for _, action := range []string{"pin", "puk", "backup", "deleteCard"} {
		app.Press("id:" + action)
		app.Press("id:back")
		app.Find("id:right-card_info")
	}
	app.Press("id:manage-0002")
	if a.card != "test" {
		t.Fatal("卡片详情没有切换")
	}
	app.Press("id:back")
	app.Press("id:certs-0001")
	app.Press("id:item-0")
	app.Find("id:right-cert_info")
	app.Find("id:copy-full_pem")
	app.Find("id:expand-extensions")
	app.Find("id:item-1")
	app.Press("id:item-1")
	if a.selected != "two" {
		t.Fatal("证书详情没有切换")
	}
	app.Press("id:cards")
	app.Press("id:card-0002")
	app.Find("text:暂无条目")
	if app.Exists("id:right-cert_info") {
		t.Fatal("切换筛选后仍显示旧证书")
	}
}
func TestSettingsNavigation(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.Press("id:btn-lang")
	app.Find("id:lang-menu-system")
	app.Screenshot("language-menu.png")
	app.Press("id:lang-menu-ja")
	app.WaitForGone("text:处理中", 3*time.Second)
	if a.config.Prefs["language"] != "ja" {
		t.Fatal("菜单选择语言失败")
	}
	app.Advance(300 * time.Millisecond)
	app.Press("id:msg_set_title")
	app.WaitFor("id:set-lang", 3*time.Second)
	app.Press("id:set-lang")
	app.WaitFor("id:language-system", 3*time.Second)
	app.Screenshot("language-select.png")
	app.Press("id:language-system")
	app.WaitForGone("text:处理中", 3*time.Second)
	if a.config.Prefs["language"] != "system" {
		t.Fatal("恢复跟随系统失败")
	}
	for _, label := range []string{"语言外观", "启动设置", "SSH 登录", "TPM 状态", "FIDO环境", "关于软件"} {
		app.Find("text:" + label)
	}
	if app.Exists("id:msg_set_tpm") || app.Exists("id:tab-osc") {
		t.Fatal("旧导航入口未移除")
	}
	app.Press("id:tab-startup")
	app.WaitFor("id:install", 3*time.Second)
	app.Find("id:app")
	app.Screenshot("settings-startup.png")
	app.Press("id:tab-tpm")
	app.WaitFor("id:msg_set_tpm_refresh", 3*time.Second)
	app.Find("text:制造商版本")
	app.Find("id:tab-startup")
	app.Screenshot("settings-tpm.png")
}
func TestCompact(t *testing.T) {
	a := fixture(t, "dark")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(650, 560))
	app.WaitFor("id:certs-0001", 3*time.Second)
	app.Press("id:manage-0001")
	app.Find("id:right-card_info")
	app.Screenshot("compact-panel.png")
	app.Press("id:back")
	app.Press("id:certs-0001")
	app.Press("id:item-0")
	app.Find("id:b_sys")
	app.Press("id:back")
	app.Press("id:cards")
	app.Press("id:card-0002")
	app.Find("text:暂无条目")
}
func TestTransparent(t *testing.T) {
	a := fixture(t, "light")
	a.config.Prefs["background"] = filepath.Join(a.Root, "docs", "public", "images", "favicon.png")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:certs-0001", 3*time.Second)
	app.Press("id:msg_set_title")
	app.Press("id:chk-transparent")
	app.WaitFor("id:app-bg-image", 3*time.Second)
	app.Press("id:clearImage")
	app.WaitForGone("id:app-bg-image", 3*time.Second)
	app.Screenshot("transparent.png")
	app.Press("id:chk-transparent")
}
func TestFonts(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:certs-0001", 3*time.Second)
	app.Press("id:msg_set_title")
	for _, font := range []string{"sarasa", "maple", "system"} {
		app.Press("id:set-font")
		app.Press("id:font-" + font)
		app.WaitForGone("text:处理中", 5*time.Second)
		if nsgotest.Target() == "windows" && app.Exists("text:字体加载失败") {
			t.Fatal(font)
		}
		app.Screenshot("font-" + font + ".png")
	}
	for _, tab := range sections[1:] {
		app.Press("id:tab-" + tab)
		app.WaitForGone("text:处理中", 3*time.Second)
	}
}
func TestPresets(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:certs-0001", 3*time.Second)
	app.Press("id:sidebar")
	app.WaitFor("text:折叠侧栏", 3*time.Second)
	app.Screenshot("expanded.png")
	app.Press("id:msg_set_title")
	for _, key := range presets {
		app.Press("id:preset-" + key)
		app.WaitForGone("text:处理中", 3*time.Second)
		if a.config.Prefs["preset"] != key {
			t.Fatal(key)
		}
		app.Screenshot("preset-" + key + ".png")
	}
	app.Press("id:sidebar")
	app.WaitForGone("text:折叠侧栏", 3*time.Second)
	app.Press("id:nav-cards")
	app.Press("id:brightness")
	app.WaitForGone("text:处理中", 3*time.Second)
	app.Find("id:certs-0001")
}
func TestFormPanelsKeepSourcePage(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	checkPanel := func() {
		panel := app.Find("id:form-panel").Bounds()
		if panel.Size.Width < 480 || panel.Size.Width > 560 {
			t.Fatalf("表单右栏宽度异常: %v", panel)
		}
	}
	checkCardBackground := func() {
		app.Find("id:card-list-pane")
		app.Find("id:msg_set_title")
	}
	checkCertBackground := func() {
		app.Find("id:item-0")
		app.Find("id:msg_set_title")
	}

	// 卡片页创建表单：底层列表与导航保持可见且宽度不被压缩。
	before := app.Find("id:card-list-pane").Bounds()
	app.Press("id:b_add")
	app.WaitFor("id:name", 3*time.Second)
	checkPanel()
	checkCardBackground()
	if width := app.Find("id:card-list-pane").Bounds().Size.Width; width != before.Size.Width {
		t.Fatalf("打开创建表单后列表被压缩: %v -> %v", before.Size.Width, width)
	}
	app.Press("id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)
	if a.page != "" {
		t.Fatalf("关闭创建表单后未回到来源页: %q", a.page)
	}
	checkCardBackground()

	// 卡片详情页 PIN 表单：来源卡片详情仍保留，关闭后回到卡片管理页。
	app.Press("id:manage-0001")
	app.WaitFor("id:right-card_info", 3*time.Second)
	app.Press("id:pin")
	app.WaitFor("id:old", 3*time.Second)
	checkPanel()
	checkCardBackground()
	app.Find("id:right-card_info")
	app.Press("id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)
	if a.page != "manage" || a.card != "lab" {
		t.Fatalf("关闭 PIN 表单后来源状态丢失: page=%q card=%q", a.page, a.card)
	}
	app.Find("id:right-card_info")

	// 证书列表页导入表单：背景证书列表与筛选状态保留。
	app.Press("id:certs-0001")
	app.WaitFor("id:item-0", 3*time.Second)
	if a.filter != "card:lab" {
		t.Fatalf("来源筛选异常: %q", a.filter)
	}
	app.Press("id:msg_import")
	app.WaitFor("id:pfx", 3*time.Second)
	checkPanel()
	checkCertBackground()
	for _, tab := range []string{"pfx", "p7b", "code", "exchange"} {
		app.Find("id:" + tab)
	}
	app.Press("id:code")
	app.Find("id:url")
	app.Find("id:password")
	app.Press("id:exchange")
	app.Find("id:url")
	app.Find("id:copy")
	app.Press("id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)
	if a.page != "certificates" || a.filter != "card:lab" {
		t.Fatalf("关闭导入表单后来源状态丢失: page=%q filter=%q", a.page, a.filter)
	}
	checkCertBackground()

	// CSR 表单：背景证书列表保留，且可明确切换 CSR / 自签名证书。
	app.Press("id:b_csr")
	app.WaitFor("id:CN", 3*time.Second)
	checkPanel()
	checkCertBackground()
	app.Find("id:modecsr")
	app.Press("id:modeself")
	if a.form["mode"] != "self" || a.form["self"] != "1" {
		t.Fatalf("自签名模式未生效: %v", a.form)
	}
	app.Type("id:CN", "Demo")
	app.Press("id:next")
	app.WaitFor("id:bits2048", 3*time.Second)
	app.Find("id:self")
	app.Find("id:ca")
	app.Find("id:start")
	app.Find("id:end")
	app.Press("id:csr-back")
	app.WaitFor("id:CN", 3*time.Second)
	app.Press("id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)
	if a.page != "certificates" || a.filter != "card:lab" {
		t.Fatalf("关闭 CSR 表单后来源状态丢失: page=%q filter=%q", a.page, a.filter)
	}

	// 证书详情页打开 CSR：来源详情面板保留，关闭后回到同一选中项。
	app.Press("id:item-0")
	app.WaitFor("id:right-cert_info", 3*time.Second)
	app.Press("id:b_csr")
	app.WaitFor("id:CN", 3*time.Second)
	checkPanel()
	checkCertBackground()
	app.Find("id:right-cert_info")
	app.Press("id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)
	if a.page != "certificate" || a.selected != "one" {
		t.Fatalf("关闭表单后证书详情状态丢失: page=%q selected=%q", a.page, a.selected)
	}
	app.Find("id:right-cert_info")
	app.Advance(300 * time.Millisecond)
	app.Screenshot("form-panel.png")
}
func TestCloudImportExchangeAndNativeError(t *testing.T) {
	a := fixture(t, "light")
	a.NativeOnly = true
	call := a.Call
	a.Call = func(m string, p V) (b.Result, error) {
		if m == "exchange" {
			return b.Result{Copy: "EXCHANGE-PUBLIC-KEY"}, nil
		}
		return call(m, p)
	}
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:certs-0001", 3*time.Second)
	app.Press("id:certs-0001")
	app.WaitFor("id:item-0", 3*time.Second)
	app.Press("id:msg_import")
	app.WaitFor("id:pfx", 3*time.Second)
	app.Press("id:exchange")
	app.WaitFor("text:EXCHANGE-PUBLIC-KEY", 3*time.Second)
	app.Find("text:" + a.t("msg_cloud_native"))
	if a.form["public"] != "EXCHANGE-PUBLIC-KEY" || a.message != a.t("copied") {
		t.Fatalf("交换密钥未展示或未复制: public=%q message=%q", a.form["public"], a.message)
	}
	app.Press("id:copy")
	if a.message != a.t("copied") {
		t.Fatalf("复制按钮未给出反馈: %q", a.message)
	}

	// 纯 Go 模式下后端错误必须显示出来，而不是静默失败。
	native := fixture(t, "light")
	native.NativeOnly = true
	original := native.Call
	native.Call = func(m string, p V) (b.Result, error) {
		if m == "exchange" {
			return b.Result{Error: "cloud backend unavailable"}, nil
		}
		return original(m, p)
	}
	app2 := nsgotest.Start(t, native.Render, nsgotest.Size(1130, 720))
	app2.WaitFor("id:certs-0001", 3*time.Second)
	app2.Press("id:certs-0001")
	app2.WaitFor("id:item-0", 3*time.Second)
	app2.Press("id:msg_import")
	app2.WaitFor("id:pfx", 3*time.Second)
	app2.Press("id:exchange")
	app2.WaitFor("text:cloud backend unavailable", 3*time.Second)
}
func TestDesktop(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			a := fixture(t, theme)
			app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
			app.WaitFor("id:certs-0001", 3*time.Second)
			app.Find("id:restore-card")
			if app.Exists("id:certificates") || app.Exists("id:item-0") {
				t.Fatal("卡片页不应显示证书列表")
			}
			app.Screenshot(theme + "-cards.png")
			app.Press("id:certs-0001")
			app.Find("id:item-1")
			app.Screenshot(theme + "-list.png")
			app.Press("id:certificates")
			app.Screenshot(theme + "-certificates.png")
			app.Press("id:credential-0")
			app.Find("id:b_out")
			app.Find("id:b_sys")
			app.Screenshot(theme + "-detail.png")
			app.Press("id:b_sys")
			app.WaitForGone("text:处理中", 3*time.Second)
			app.Press("id:back")
			app.Find("id:item-1")
			app.Press("id:fido")
			app.Press("id:item-0")
			if app.Exists("id:b_out") {
				t.Fatal("FIDO2")
			}
			app.Press("id:cert")
			app.Press("id:msg_import")
			app.Find("id:password")
			app.Screenshot(theme + "-import.png")
			app.Press("id:p7b")
			if app.Exists("id:password") {
				t.Fatal("P7B")
			}
			app.Press("id:back")
			app.Press("id:msg_set_title")
			app.Find("id:set-font")
			app.Screenshot(theme + "-settings.png")
			app.Press("id:nav-cards")
			app.Press("id:b_add")
			app.Type("id:name", "Demo")
			app.Press("id:back")
			app.Press("id:cert")
			app.Press("id:b_csr")
			app.Type("id:CN", "Demo")
			app.Press("id:next")
			app.Find("id:bits2048")
		})
	}
}
