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

func aboutApp(t *testing.T, theme string, locale string) *App {
	t.Helper()
	a := fixture(t, theme)
	if locale != "" && locale != "zh-Hans" {
		data, err := os.ReadFile(filepath.Join(a.Root, "Config", "desktop.json"))
		if err != nil {
			t.Fatal(err)
		}
		var locales map[string]V
		if err = json.Unmarshal(data, &locales); err != nil {
			t.Fatal(err)
		}
		translated, err := os.ReadFile(filepath.Join(a.Root, "Config", "locales", locale+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(translated, &a.config.Labels); err != nil {
			t.Fatal(err)
		}
		for k, v := range locales[locale] {
			a.config.Labels[k] = v
		}
		a.config.Locale = locale
	}
	return a
}

func openAboutPage(t *testing.T, a *App, width, height int) *nsgotest.App {
	t.Helper()
	app := nsgotest.Start(t, a.Render, nsgotest.Size(c.Points(width), c.Points(height)))
	app.WaitFor("id:msg_set_title", 3*time.Second)
	app.Press("id:msg_set_title")
	app.WaitFor("id:set-lang", 3*time.Second)
	if app.Exists("id:tab-about_update") {
		app.Press("id:tab-about_update")
	} else {
		app.Press("id:category")
		app.WaitFor("id:tab-about_update", 3*time.Second)
		app.Press("id:tab-about_update")
	}
	app.WaitFor("id:about-logo", 3*time.Second)
	app.WaitFor("id:about-title", 3*time.Second)
	app.WaitFor("id:about-version", 3*time.Second)
	return app
}

func assertAboutHero(t *testing.T, a *App, app *nsgotest.App, width, height int) {
	t.Helper()
	version := strings.TrimSpace(a.config.Version)
	if version == "" {
		version = "1.7.0"
	}
	if got := len(app.Query("id:about-version")); got != 1 {
		t.Fatalf("版本徽章应只出现一次，实际 %d 次", got)
	}
	if got := len(app.Query(`text:"v` + version + `"`)); got != 1 {
		t.Fatalf("版本号文本应只出现一次，实际 %d 次", got)
	}
	logo := app.Find("id:about-logo").Bounds()
	title := app.Find("id:about-title").Bounds()
	badge := app.Find("id:about-version").Bounds()
	desc := app.Find("text:" + a.t("about_description")).Bounds()
	author := app.Find("id:about-badge-author").Bounds()
	license := app.Find("id:about-badge-license").Bounds()
	url := app.Find("id:about-badge-url").Bounds()
	home := app.Find("id:home").Bounds()
	openLicenses := app.Find("id:open-licenses").Bounds()

	if logo.Size.Width <= 0 || logo.Size.Height <= 0 {
		t.Fatalf("Logo 未正常渲染: %v", logo)
	}
	if title.Size.Width <= 0 || title.Size.Height < c.Points(18) {
		t.Fatalf("标题未正常渲染: %v", title)
	}
	if logo.Origin.X+logo.Size.Width > title.Origin.X+1 {
		t.Fatalf("Logo 未位于标题左侧: logo=%v title=%v", logo, title)
	}
	if diff := title.Origin.X - desc.Origin.X; diff < -2 || diff > 2 {
		t.Fatalf("标题与描述未位于同一文本列: title=%v desc=%v", title, desc)
	}
	if desc.Origin.X < logo.Origin.X+logo.Size.Width-1 {
		t.Fatalf("描述未位于 Logo 右侧: logo=%v desc=%v", logo, desc)
	}
	for name, b := range map[string]c.Bounds{"author": author, "license": license, "url": url} {
		if b.Origin.X < logo.Origin.X+logo.Size.Width-1 {
			t.Fatalf("%s 标签未位于 Logo 右侧: logo=%v tag=%v", name, logo, b)
		}
	}

	onTitleRow := sameRow(title, badge) && badge.Origin.X >= title.Origin.X+title.Size.Width-1
	belowTitle := badge.Origin.Y >= title.Origin.Y+title.Size.Height-1
	if !onTitleRow && !belowTitle {
		t.Fatalf("版本徽章既不在标题右侧也不在标题下方: title=%v badge=%v", title, badge)
	}
	if boundsOverlap(title, badge) || boundsOverlap(logo, badge) {
		t.Fatalf("版本徽章与标题或 Logo 重叠: logo=%v title=%v badge=%v", logo, title, badge)
	}

	boxes := []struct {
		name string
		b    c.Bounds
	}{
		{"logo", logo}, {"title", title}, {"version", badge}, {"desc", desc},
		{"author", author}, {"license", license}, {"url", url},
		{"home", home}, {"licenses", openLicenses},
	}
	ptsW, ptsH := c.Points(width), c.Points(height)
	for _, item := range boxes {
		b := item.b
		if b.Size.Width <= 0 || b.Size.Height <= 0 {
			t.Fatalf("%s 尺寸异常: %v", item.name, b)
		}
		if b.Origin.X < -1 || b.Origin.Y < -1 || b.Origin.X+b.Size.Width > ptsW+1 || b.Origin.Y+b.Size.Height > ptsH+1 {
			t.Fatalf("%s 超出窗口 %dx%d: %v", item.name, width, height, b)
		}
	}
	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			if boundsOverlap(boxes[i].b, boxes[j].b) {
				t.Fatalf("%s 与 %s 重叠: %v %v", boxes[i].name, boxes[j].name, boxes[i].b, boxes[j].b)
			}
		}
	}
}

func TestAboutHeroLayout(t *testing.T) {
	for _, tc := range []struct {
		name   string
		width  int
		height int
	}{
		{"wide", 1600, 960},
		{"default", 1130, 720},
		{"threshold", 760, 560},
		{"compact", 650, 560},
		{"narrow", 550, 560},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := aboutApp(t, "light", "zh-Hans")
			app := openAboutPage(t, a, tc.width, tc.height)
			assertAboutHero(t, a, app, tc.width, tc.height)
		})
	}
}

func TestAboutHeroLocales(t *testing.T) {
	base := fixture(t, "light")
	for _, l := range base.config.Languages {
		t.Run(l.Code, func(t *testing.T) {
			a := aboutApp(t, "light", l.Code)
			app := openAboutPage(t, a, 650, 560)
			assertAboutHero(t, a, app, 650, 560)
		})
	}
}

func TestAboutHeroThemesAndFonts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		theme string
		font  string
		trans bool
	}{
		{"light", "light", "system", false},
		{"dark", "dark", "system", false},
		{"transparent", "light", "system", true},
		{"maple", "light", "maple", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := aboutApp(t, tc.theme, "zh-Hans")
			a.config.Prefs["font"] = tc.font
			if tc.trans {
				a.config.Prefs["transparent"] = "on"
			}
			app := openAboutPage(t, a, 1130, 720)
			assertAboutHero(t, a, app, 1130, 720)
		})
	}
}

func TestAboutHeroLongText(t *testing.T) {
	a := aboutApp(t, "light", "zh-Hans")
	a.config.Labels["about_description"] = strings.Repeat("用于验证长描述在窄窗口下自动换行且不与徽章、Logo 或按钮重叠的文本。", 5)
	a.config.Labels["msg_set_author"] = "超长作者名称用于验证标签自动换行"
	app := openAboutPage(t, a, 550, 800)
	assertAboutHero(t, a, app, 550, 800)
	desc := app.Find("text:" + a.t("about_description")).Bounds()
	if desc.Size.Height < c.Points(30) {
		t.Fatalf("长描述未自动换行: %v", desc)
	}
}
