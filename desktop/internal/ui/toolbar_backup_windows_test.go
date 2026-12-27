package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	b "tpmsmartcard/desktop/internal/backend"
)

func applyTestLocale(t *testing.T, a *App, code string) {
	t.Helper()
	if code == "zh-Hans" {
		return
	}
	data, err := os.ReadFile(filepath.Join(a.Root, "Config", "desktop.json"))
	if err != nil {
		t.Fatal(err)
	}
	var locales map[string]V
	if err = json.Unmarshal(data, &locales); err != nil {
		t.Fatal(err)
	}
	translated, err := os.ReadFile(filepath.Join(a.Root, "Config", "locales", code+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(translated, &a.config.Labels); err != nil {
		t.Fatal(err)
	}
	for k, v := range locales[code] {
		a.config.Labels[k] = v
	}
	a.config.Locale = code
}

func TestToolbarListGapAcrossPages(t *testing.T) {
	for _, tc := range []struct {
		name        string
		theme       string
		width       int
		height      int
		transparent bool
	}{
		{"light-wide", "light", 1600, 960, false},
		{"dark-default", "dark", 1130, 720, false},
		{"transparent-narrow", "light", 650, 560, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := fixture(t, tc.theme)
			if tc.transparent {
				a.config.Prefs["transparent"] = "on"
			}
			app := nsgotest.Start(t, a.Render, nsgotest.Size(c.Points(tc.width), c.Points(tc.height)))
			app.WaitFor("id:manage-0001", 3*time.Second)

			checkGap := func(page string) {
				t.Helper()
				toolbar := app.Find("id:page-toolbar").Bounds()
				list := app.Find("id:page-list").Bounds()
				gap := list.Origin.Y - (toolbar.Origin.Y + toolbar.Size.Height)
				if gap < 12 || gap > 16 {
					t.Fatalf("%s 工具栏与列表间距异常: %.1f toolbar=%v list=%v", page, gap, toolbar, list)
				}
				if toolbar.Origin.X < 0 || toolbar.Origin.X+toolbar.Size.Width > c.Points(tc.width)+1 {
					t.Fatalf("%s 工具栏超出窗口: %v", page, toolbar)
				}
				if list.Origin.X < 0 || list.Origin.X+list.Size.Width > c.Points(tc.width)+1 || list.Origin.Y+list.Size.Height > c.Points(tc.height)+1 {
					t.Fatalf("%s 列表超出窗口: %v", page, list)
				}
			}

			// 卡片页：顶栏为独立面板，“还原”按钮替代旧的 TSB 详细信息入口。
			restore := app.Find("id:restore-card").Bounds()
			add := app.Find("id:b_add").Bounds()
			if boundsOverlap(restore, add) {
				t.Fatalf("卡片顶栏按钮重叠: %v %v", restore, add)
			}
			app.Find("text:还原")
			if app.Exists("text:TSB · 详细信息") || app.Exists("id:inspect-tsb") {
				t.Fatal("卡片页仍显示旧的 TSB · 详细信息按钮")
			}
			checkGap("cards")

			app.Press("id:certs-0001")
			app.WaitFor("id:item-0", 3*time.Second)
			csr := app.Find("id:b_csr").Bounds()
			imp := app.Find("id:msg_import").Bounds()
			if boundsOverlap(csr, imp) {
				t.Fatalf("证书顶栏按钮重叠: %v %v", csr, imp)
			}
			checkGap("certificates")

			app.Press("id:fido")
			app.WaitFor("id:item-0", 3*time.Second)
			app.WaitFor("text:"+a.t("fido_status_ready"), 3*time.Second)
			status := app.Find("id:fido-status").Bounds()
			manage := app.Find("id:msg_set_fido").Bounds()
			if boundsOverlap(status, manage) {
				t.Fatalf("FIDO 顶栏按钮重叠: %v %v", status, manage)
			}
			checkGap("fido")
		})
	}
}

func TestCardDetailBackupActionsAcrossLocales(t *testing.T) {
	base := fixture(t, "light")
	for _, l := range base.config.Languages {
		t.Run(l.Code, func(t *testing.T) {
			a := fixture(t, "light")
			a.NativeOnly = true
			applyTestLocale(t, a, l.Code)
			app := nsgotest.Start(t, a.Render, nsgotest.Size(650, 960))
			app.WaitFor("id:manage-0001", 3*time.Second)
			app.Press("id:manage-0001")
			app.WaitFor("id:right-card_info", 3*time.Second)
			panel := app.Find("id:right-card_info").Bounds()
			boxes := map[string]c.Bounds{}
			for _, id := range []string{"pin", "puk", "backup", "deleteCard"} {
				view := app.Find("id:" + id)
				box := view.Bounds()
				boxes[id] = box
				if box.Origin.X < panel.Origin.X-1 || box.Origin.Y < panel.Origin.Y-1 ||
					box.Origin.X+box.Size.Width > panel.Origin.X+panel.Size.Width+1 ||
					box.Origin.Y+box.Size.Height > panel.Origin.Y+panel.Size.Height+1 {
					t.Fatalf("%s 操作按钮溢出详情栏: %v panel=%v", id, box, panel)
				}
				if box.Size.Width < 60 || box.Size.Height < 24 {
					t.Fatalf("%s 操作按钮过小: %v", id, box)
				}
			}
			ids := []string{"pin", "puk", "backup", "deleteCard"}
			for i := range ids {
				for j := i + 1; j < len(ids); j++ {
					if boundsOverlap(boxes[ids[i]], boxes[ids[j]]) {
						t.Fatalf("%s 与 %s 重叠: %v %v", ids[i], ids[j], boxes[ids[i]], boxes[ids[j]])
					}
				}
			}
			if !sameRow(boxes["pin"], boxes["puk"]) || !sameRow(boxes["backup"], boxes["deleteCard"]) {
				t.Fatalf("操作按钮未按两列对齐: %v", boxes)
			}
			if boxes["backup"].Origin.Y <= boxes["pin"].Origin.Y || boxes["deleteCard"].Origin.Y <= boxes["puk"].Origin.Y {
				t.Fatalf("操作按钮未分为两行: %v", boxes)
			}
		})
	}
}

func TestCardDetailBackupFlowAndFileName(t *testing.T) {
	a := fixture(t, "light")
	a.NativeOnly = true
	if got := a.backupFileName(b.Item{Name: "a/b:c*d", Summary: "0002"}); got != "a_b_c_d-0002.tsb" {
		t.Fatalf("非法字符清理异常: %q", got)
	}
	if got := a.backupFileName(b.Item{}); got != "card.tsb" {
		t.Fatalf("空名称兜底异常: %q", got)
	}
	if got := a.backupFileName(b.Item{Name: "x"}); got != "x.tsb" {
		t.Fatalf("无编号文件名异常: %q", got)
	}
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	app.Press("id:manage-0001")
	app.WaitFor("id:right-card_info", 3*time.Second)
	if got := a.backupFileName(a.current()); got != "开发用智能卡-0001.tsb" {
		t.Fatalf("默认备份文件名异常: %q", got)
	}
	app.Press("id:backup")
	app.WaitFor("id:form-panel", 3*time.Second)
	app.Find("id:msg_dlg_save_as")
	app.Find("text:" + a.t("msg_bak_dir"))
	app.Press("id:back")
	app.WaitForGone("id:form-panel", 3*time.Second)
	app.Find("id:right-card_info")
}
