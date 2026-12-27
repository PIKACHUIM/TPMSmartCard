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
)

func TestDangerDialogsStructuredWarnings(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)

	// 删除智能卡：结构化警告卡片 + 风险要点 + 确认勾选 + 统一按钮。
	app.Press("id:manage-0001")
	app.WaitFor("id:right-card_info", 3*time.Second)
	app.Press("id:deleteCard")
	app.WaitFor("id:form-panel", 3*time.Second)
	for _, key := range []string{"delete_card_warning_title", "delete_card_warning_desc", "delete_risk_access", "delete_risk_irreversible", "delete_card_risk_key", "delete_card_risk_backup"} {
		app.Find("id:form-panel >> text:" + a.t(key) + " >> nth=0")
	}
	app.Find("id:form-panel >> text:开发用智能卡")
	app.Find("id:confirmed")
	app.Find("id:remove")
	app.Find("id:msg_cancel")
	if app.Exists("text:您可能会无法解密文件或丢失访问权限") || app.Exists("text:TPM上的私钥无法通过任何方式备份!!!") {
		t.Fatal("删除确认仍显示旧的堆砌文案")
	}
	app.Screenshot("delete-card-structured.png")
	app.Press("id:form-panel >> id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)
	app.Press("id:back")
	app.WaitFor("id:manage-0001", 3*time.Second)

	// 删除证书。
	app.Press("id:certs-0001")
	app.WaitFor("id:item-0", 3*time.Second)
	app.Press("id:item-0")
	app.WaitFor("id:right-cert_info", 3*time.Second)
	app.Press("id:deleteItem")
	app.WaitFor("id:form-panel", 3*time.Second)
	for _, key := range []string{"delete_cert_warning_title", "delete_cert_warning_desc", "delete_risk_access", "delete_risk_irreversible"} {
		app.Find("id:form-panel >> text:" + a.t(key) + " >> nth=0")
	}
	app.Find("id:form-panel >> text:Developer Certificate")
	app.Press("id:form-panel >> id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)

	// 删除 FIDO 凭据（FIDO 凭据页不再提供清空按钮）。
	app.Press("id:fido")
	app.WaitFor("id:item-0", 3*time.Second)
	app.Press("id:item-0")
	app.WaitFor("id:deleteItem", 3*time.Second)
	if app.Exists("id:clear") {
		t.Fatal("FIDO 凭据详情不应显示清空该卡凭据")
	}
	app.Press("id:deleteItem")
	app.WaitFor("id:form-panel", 3*time.Second)
	for _, key := range []string{"delete_fido_warning_title", "delete_fido_warning_desc"} {
		app.Find("id:form-panel >> text:" + a.t(key) + " >> nth=0")
	}
	app.Press("id:form-panel >> id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)

	// 卡片管理里的清空凭据使用同一套结构化确认。
	app.Press("id:nav-cards")
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.Press("id:manage-0001")
	app.WaitFor("id:right-card_info", 3*time.Second)
	app.Press("id:clearCard")
	app.WaitFor("id:form-panel", 3*time.Second)
	for _, key := range []string{"clear_fido_warning_title", "clear_fido_warning_desc", "clear_fido_checks"} {
		app.Find("id:form-panel >> text:" + a.t(key) + " >> nth=0")
	}
	app.Find("id:form-panel >> text:将删除该卡上的 1 条 FIDO 凭据。")
	app.Press("id:form-panel >> id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)
}

func TestDangerDialogsThemesAndNarrowWidth(t *testing.T) {
	for _, tc := range []struct {
		theme string
		width int
	}{
		{"light", 650}, {"dark", 1130}, {"light", 1130},
	} {
		a := fixture(t, tc.theme)
		app := nsgotest.Start(t, a.Render, nsgotest.Size(c.Points(tc.width), 720))
		app.WaitFor("id:manage-0001", 3*time.Second)
		app.Press("id:manage-0001")
		app.WaitFor("id:right-card_info", 3*time.Second)
		app.Press("id:deleteCard")
		app.WaitFor("id:form-panel", 3*time.Second)
		panel := app.Find("id:form-panel").Bounds()
		for _, id := range []string{"confirmed", "remove", "msg_cancel"} {
			box := app.Find("id:" + id).Bounds()
			if box.Origin.X < panel.Origin.X-1 || box.Origin.X+box.Size.Width > panel.Origin.X+panel.Size.Width+1 ||
				box.Origin.Y < panel.Origin.Y-1 || box.Origin.Y+box.Size.Height > panel.Origin.Y+panel.Size.Height+1 {
				t.Fatalf("%s/%d %s 超出确认面板: %v panel=%v", tc.theme, tc.width, id, box, panel)
			}
		}
		app.Find("id:form-panel >> text:" + a.t("delete_card_risk_backup") + " >> nth=0")
	}
}

func TestWarningLocaleTextsRedesignedComplete(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	codes := []string{"zh-Hans", "zh-Hant", "en", "ja", "ko", "de", "fr", "es", "it", "pt", "ru"}
	required := []string{
		"card_fido", "card_fido_count", "card_fido_empty", "msg_fido_clear_ok",
		"delete_card_warning_title", "delete_card_warning_desc", "delete_cert_warning_title", "delete_cert_warning_desc",
		"delete_risk_access", "delete_risk_irreversible", "delete_card_risk_key", "delete_card_risk_backup",
		"delete_fido_warning_title", "delete_fido_warning_desc", "clear_fido_warning_title", "clear_fido_warning_desc",
		"clear_fido_warning_count", "clear_fido_checks",
	}
	textKeys := []string{
		"delete_cert_titles", "delete_cert_detail", "delete_card_backup", "delete_cert_checks", "delete_cert_reboot",
		"msg_fido_confirm_delete", "msg_fido_confirm_clear", "msg_ban_puk_warn", "msg_new_card_txt_e",
		"msg_new_card_pin_e", "msg_new_card_puk_e", "msg_new_card_key_e", "msg_pass_length_l1", "msg_pass_length_l2",
		"msg_pass_not_same_", "msg_pass_next_same", "msg_new_card_dones", "msg_need_admin", "msg_remote_session",
		"msg_bak_admin", "msg_bak_select", "msg_bak_ok", "msg_rec_confirm", "msg_rec_exist", "msg_rec_tpm_diff",
		"msg_rec_ok", "msg_rec_stale", "msg_rec_bad", "ssh_cert_tip", "msg_set_ssh_tip", "msg_set_ssh_register_tip",
		"msg_set_ssh_no_keys", "msg_ssh_pub_copied", "msg_ssh_agent_off_hint", "msg_set_ssh_git",
		"pfx_text", "cer_text", "msg_import_results", "msg_import_exists", "msg_tips_cloud", "msg_tips_code",
		"csr_mode_tip", "msg_cert_out_ok_text", "msg_cert_out_ft_path", "msg_fido_driver_missing",
		"msg_fido_rewrap_fail", "msg_fido_unblock_lost",
	}
	ph := func(s string) (sCount, dCount int) {
		for i := 0; i < len(s); i++ {
			if s[i] != '%' || i+1 >= len(s) {
				continue
			}
			switch s[i+1] {
			case 's':
				sCount++
				i++
			case 'd':
				dCount++
				i++
			}
		}
		return
	}
	desktopData, err := os.ReadFile(filepath.Join(root, "resources", "Config", "desktop.json"))
	if err != nil {
		t.Fatal(err)
	}
	var desktop map[string]map[string]string
	if err = json.Unmarshal(desktopData, &desktop); err != nil {
		t.Fatal(err)
	}
	var zh map[string]string
	if err = json.Unmarshal([]byte(mustRead(t, filepath.Join(root, "resources", "Config", "locales", "zh-Hans.json"))), &zh); err != nil {
		t.Fatal(err)
	}
	for _, code := range codes {
		if len(desktop[code]) == 0 {
			t.Fatalf("desktop.json 缺少语言 %s", code)
		}
		var loc map[string]string
		if err = json.Unmarshal([]byte(mustRead(t, filepath.Join(root, "resources", "Config", "locales", code+".json"))), &loc); err != nil {
			t.Fatal(err)
		}
		for _, key := range required {
			if strings.TrimSpace(loc[key]) == "" || strings.TrimSpace(desktop[code][key]) == "" {
				t.Fatalf("%s 缺少新增文案 %s", code, key)
			}
		}
		for _, key := range textKeys {
			if strings.TrimSpace(loc[key]) == "" {
				t.Fatalf("%s 缺少重写文案 %s", code, key)
			}
			zs, zd := ph(zh[key])
			ls, ld := ph(loc[key])
			if zs != ls || zd != ld {
				t.Fatalf("%s 的 %s 占位符不一致: %q", code, key, loc[key])
			}
		}
		if code == "zh-Hans" {
			for _, key := range []string{"delete_card_backup", "delete_cert_detail", "delete_cert_reboot", "msg_rec_tpm_diff", "msg_fido_confirm_clear", "msg_ban_puk_warn"} {
				v := loc[key]
				if strings.Contains(v, "!!!") || strings.Contains(v, "您可能") || strings.Contains(v, "危险：此操作不可逆") {
					t.Fatalf("zh-Hans %s 仍包含旧的堆砌文案: %q", key, v)
				}
			}
			if strings.TrimSpace(desktop["zh-Hans"]["ssh_cert_tip"]) != strings.TrimSpace(loc["ssh_cert_tip"]) {
				t.Fatal("desktop.json 与 locales 的 ssh_cert_tip 未同步更新")
			}
		}
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
