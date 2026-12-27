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

func applyLanguageLabels(t *testing.T, a *App, code string) V {
	t.Helper()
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
	var labels V
	if err = json.Unmarshal(translated, &labels); err != nil {
		t.Fatal(err)
	}
	for k, v := range locales[code] {
		labels[k] = v
	}
	a.config.Labels = labels
	a.config.Locale = code
	return locales[code]
}

// blockStart 延迟 start 请求完成，用来观察未就绪的首帧整页载入状态。
func blockStart(a *App) (release func()) {
	gate := make(chan struct{})
	original := a.Call
	a.Call = func(m string, p V) (b.Result, error) {
		if m == "start" {
			<-gate
		}
		return original(m, p)
	}
	released := false
	return func() {
		if !released {
			released = true
			close(gate)
		}
	}
}

func checkLoadingBox(t *testing.T, app *nsgotest.App, width, height int) {
	t.Helper()
	app.Find("id:app-loading")
	app.Find("id:app-loading-spinner")
	root := app.Find("id:app-loading").Bounds()
	if root.Origin.X > 1 || root.Origin.Y > 1 || root.Size.Width < c.Points(width)-1 || root.Size.Height < c.Points(height)-1 {
		t.Fatalf("载入页未覆盖整个窗口: %v size=%dx%d", root, width, height)
	}
	for _, id := range []string{"app-loading", "app-loading-spinner", "app-loading-text"} {
		box := app.Find("id:" + id).Bounds()
		if box.Origin.X < -1 || box.Origin.Y < -1 ||
			box.Origin.X+box.Size.Width > c.Points(width)+1 || box.Origin.Y+box.Size.Height > c.Points(height)+1 {
			t.Fatalf("%s 超出窗口 %dx%d: %v", id, width, height, box)
		}
	}
}

func TestStartupLoadingFullPageThenReady(t *testing.T) {
	a := fixture(t, "light")
	release := blockStart(a)
	defer release()
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	checkLoadingBox(t, app, 1130, 720)
	if got, want := app.Find("id:app-loading-text").Text, a.t("loading"); got != want {
		t.Fatalf("载入文案 = %q，期望 %q", got, want)
	}
	for _, hidden := range []string{"id:app-logo", "id:nav-cards", "id:manage-0001", "id:card-list-pane", "id:msg_set_title"} {
		if app.Exists(hidden) {
			t.Fatalf("未就绪时不应渲染半成品页面元素 %s", hidden)
		}
	}
	// 加载动画运行一帧后仍保持整页载入状态。
	app.Advance(120 * time.Millisecond)
	app.Find("id:app-loading")

	release()
	app.WaitFor("id:manage-0001", 3*time.Second)
	if app.Exists("id:app-loading") || app.Exists("id:app-loading-text") {
		t.Fatal("数据就绪后仍显示载入页")
	}
	app.Find("id:app-logo")
	app.Find("id:certs-0001")
}

func TestStartupLoadingLocalizationThemeAndNarrowWidth(t *testing.T) {
	base := fixture(t, "light")
	for _, l := range base.config.Languages {
		for _, theme := range []string{"light", "dark"} {
			t.Run(l.Code+"/"+theme, func(t *testing.T) {
				a := fixture(t, theme)
				locales := applyLanguageLabels(t, a, l.Code)
				release := blockStart(a)
				defer release()
				const width, height = 550, 420
				app := nsgotest.Start(t, a.Render, nsgotest.Size(width, height))
				checkLoadingBox(t, app, width, height)
				want := locales["loading"]
				if want == "" {
					t.Fatalf("%s 缺少 loading 文案", l.Code)
				}
				if got := app.Find("id:app-loading-text").Text; got != want {
					t.Fatalf("载入文案 = %q，期望 %q", got, want)
				}
				app.Advance(80 * time.Millisecond)
				checkLoadingBox(t, app, width, height)
				release()
				app.WaitForGone("id:app-loading", 3*time.Second)
			})
		}
	}
}

func TestStartupLoadingPresetsAndTransparent(t *testing.T) {
	for i, preset := range presets {
		theme := []string{"light", "dark"}[i%2]
		t.Run(preset, func(t *testing.T) {
			a := fixture(t, theme)
			a.config.Prefs["preset"] = preset
			release := blockStart(a)
			defer release()
			app := nsgotest.Start(t, a.Render, nsgotest.Size(650, 560))
			checkLoadingBox(t, app, 650, 560)
			app.Find("id:app-loading-text")
			release()
			app.WaitForGone("id:app-loading", 3*time.Second)
		})
	}
	t.Run("transparent", func(t *testing.T) {
		a := fixture(t, "dark")
		a.config.Prefs["transparent"] = "on"
		release := blockStart(a)
		defer release()
		app := nsgotest.Start(t, a.Render, nsgotest.Size(650, 560))
		checkLoadingBox(t, app, 650, 560)
		app.Find("id:app-loading-text")
		release()
		app.WaitForGone("id:app-loading", 3*time.Second)
	})
}

func TestStartupLoadingFailureEntersPage(t *testing.T) {
	a := fixture(t, "light")
	original := a.Call
	a.Call = func(m string, p V) (b.Result, error) {
		if m == "scan" {
			return b.Result{Error: "scan failed"}, nil
		}
		return original(m, p)
	}
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("text:scan failed", 3*time.Second)
	if app.Exists("id:app-loading") {
		t.Fatal("加载失败后仍停在载入页")
	}
	app.Find("id:app-logo")
	app.Find("id:nav-cards")
}

func TestStartupLoadingTimeoutEntersPage(t *testing.T) {
	old := startupLoadTimeout
	startupLoadTimeout = 200 * time.Millisecond
	defer func() { startupLoadTimeout = old }()

	a := fixture(t, "light")
	gate := make(chan struct{})
	original := a.Call
	a.Call = func(m string, p V) (b.Result, error) {
		if m == "scan" {
			<-gate
		}
		return original(m, p)
	}
	released := false
	release := func() {
		if !released {
			released = true
			close(gate)
		}
	}
	defer release()
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.Find("id:app-loading")
	app.Advance(300 * time.Millisecond)
	if app.Exists("id:app-loading") {
		t.Fatal("载入超时后仍停在载入页")
	}
	app.Find("text:" + a.t("loadTimeout"))
	app.Find("id:app-logo")
	release()
	app.WaitFor("id:certs-0001", 3*time.Second)
}
