package ui

import (
	"strings"
	"testing"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
)

func assertLicenseDialog(t *testing.T, a *App, width, height int) {
	t.Helper()
	app := openAboutPage(t, a, width, height)
	app.Press("id:open-licenses")
	app.WaitFor("id:license-dialog", 3*time.Second)
	app.WaitFor("id:license-heading-0", 3*time.Second)
	app.WaitFor("id:license-text", 3*time.Second)

	if !a.licenseOpen {
		t.Fatal("许可对话框未打开")
	}
	if strings.Contains(a.licenseText, "===== TPMSmartCard =====") {
		t.Fatalf("许可文本仍包含自定义标题: %q", a.licenseText[:min(len(a.licenseText), 80)])
	}
	for _, marker := range []string{"===== nsgo =====", "===== Lucide Icons =====", "===== Maple Mono CN =====", "===== Sarasa UI SC ====="} {
		if strings.Contains(a.licenseText, marker) {
			t.Fatalf("许可文本仍包含自定义标题 %q", marker)
		}
	}
	if matches := app.Query(`text:===== TPMSmartCard =====`); len(matches) != 0 {
		t.Fatalf("许可查看器仍渲染自定义标题，匹配 %d 处", len(matches))
	}
	for _, want := range []string{"GNU GENERAL PUBLIC LICENSE", "TERMS AND CONDITIONS", "SIL OPEN FONT LICENSE"} {
		if !strings.Contains(a.licenseText, want) {
			t.Fatalf("许可文本缺少正文 %q", want)
		}
	}

	heading := app.Find("id:license-heading-0")
	if !strings.Contains(heading.Text, "GNU GENERAL PUBLIC LICENSE") {
		t.Fatalf("居中标题应为 GPL 自身标题，实际 %q", heading.Text)
	}
	if heading.TextStyle.Align != c.TextAlignCenter {
		t.Fatalf("许可标题未设置居中样式: align=%v", heading.TextStyle.Align)
	}
	hb := heading.Bounds()
	view := app.Find("id:license-text").Bounds()
	if hb.Size.Width <= 0 || hb.Size.Height <= 0 {
		t.Fatalf("许可标题尺寸异常: %v", hb)
	}
	headingCenter := hb.Origin.X + hb.Size.Width/2
	viewCenter := view.Origin.X + view.Size.Width/2
	if diff := headingCenter - viewCenter; diff < -4 || diff > 4 {
		t.Fatalf("许可标题未水平居中: heading=%v view=%v 中心差=%v", hb, view, diff)
	}
	if hb.Origin.X < view.Origin.X-1 || hb.Origin.X+hb.Size.Width > view.Origin.X+view.Size.Width+1 {
		t.Fatalf("许可标题超出文本区域: heading=%v view=%v", hb, view)
	}

	body := app.Find("id:license-body-0")
	if body.TextStyle.Align == c.TextAlignCenter {
		t.Fatal("许可正文不应居中，需保持左对齐可读")
	}
	if !strings.Contains(body.Text, "TERMS AND CONDITIONS") || !strings.Contains(body.Text, "END OF TERMS AND CONDITIONS") {
		t.Fatalf("GPL 正文未完整渲染，长度 %d", len(body.Text))
	}
	if bb := body.Bounds(); hb.Origin.Y+hb.Size.Height > bb.Origin.Y+1 {
		t.Fatalf("许可标题应位于正文上方: heading=%v body=%v", hb, bb)
	}

	app.Press("id:license-close")
	app.WaitForGone("id:license-dialog", 3*time.Second)
}

func TestLicenseContentClean(t *testing.T) {
	a := fixture(t, "light")
	docs := a.licenseTexts()
	if len(docs) == 0 {
		t.Fatal("未加载到任何许可文本")
	}
	heading, body := splitLicenseHeading(docs[0])
	if heading != "GNU GENERAL PUBLIC LICENSE\nVersion 3, 29 June 2007" {
		t.Fatalf("GPL 标题解析异常: %q", heading)
	}
	if !strings.HasPrefix(body, "Copyright (C) 2007 Free Software Foundation, Inc.") {
		t.Fatalf("GPL 正文解析异常: %q", body[:min(len(body), 80)])
	}
	content := a.licenseContent()
	for _, marker := range []string{"===== TPMSmartCard =====", "===== nsgo =====", "===== Lucide Icons =====", "===== Maple Mono CN =====", "===== Sarasa UI SC ====="} {
		if strings.Contains(content, marker) {
			t.Fatalf("许可内容仍含自定义标题 %q", marker)
		}
	}
	for _, want := range []string{"GNU GENERAL PUBLIC LICENSE", "TERMS AND CONDITIONS", "SIL OPEN FONT LICENSE"} {
		if !strings.Contains(content, want) {
			t.Fatalf("许可内容缺少 %q", want)
		}
	}
}

func TestLicenseViewerCentered(t *testing.T) {
	assertLicenseDialog(t, aboutApp(t, "light", "zh-Hans"), 1130, 720)
}

func TestLicenseViewerThemesAndWidths(t *testing.T) {
	for _, tc := range []struct {
		name   string
		theme  string
		font   string
		trans  bool
		width  int
		height int
	}{
		{"light", "light", "system", false, 1130, 720},
		{"dark", "dark", "system", false, 1130, 720},
		{"transparent", "light", "system", true, 1130, 720},
		{"compact", "light", "system", false, 650, 560},
		{"narrow", "dark", "system", false, 550, 560},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := aboutApp(t, tc.theme, "zh-Hans")
			a.config.Prefs["font"] = tc.font
			if tc.trans {
				a.config.Prefs["transparent"] = "on"
			}
			assertLicenseDialog(t, a, tc.width, tc.height)
		})
	}
}

func TestLicenseViewerLocales(t *testing.T) {
	base := fixture(t, "light")
	for _, l := range base.config.Languages {
		t.Run(l.Code, func(t *testing.T) {
			a := aboutApp(t, "light", l.Code)
			assertLicenseDialog(t, a, 650, 560)
		})
	}
}
