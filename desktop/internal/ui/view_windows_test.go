package ui

import (
	"sync"
	"testing"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func waitCardsView(t *testing.T, a *App, app *nsgotest.App, mode string) {
	t.Helper()
	app.WaitUntil(3*time.Second, func() bool {
		return a.viewMode() == mode && !a.busy && len(app.Query("id:view-toggle")) == 1
	})
}

func TestViewToggleDefaultListAndCardsAcrossPages(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)
	if a.viewMode() != viewList {
		t.Fatalf("无保存偏好时默认应为列表视图: %q", a.viewMode())
	}

	// 卡片页：列表视图为全宽紧凑行，卡片视图为两列自适应网格。
	app.Find("id:view-list")
	app.Find("id:view-cards")
	pane := app.Find("id:card-list-pane").Bounds()
	first := app.Find("id:card-item-0001").Bounds()
	second := app.Find("id:card-item-0002").Bounds()
	if first.Size.Width < pane.Size.Width-40 {
		t.Fatalf("卡片列表行未占满宽度: %v pane=%v", first, pane)
	}
	if second.Origin.Y <= first.Origin.Y {
		t.Fatalf("列表视图卡片未纵向排列: %v %v", first, second)
	}
	app.Find("id:card-copy-0001-card_uuid")
	app.Find("id:certs-0001")
	app.Press("id:card-copy-0001-card_path")
	if app.Clipboard != `ROOT\SMARTCARDREADER\0001` {
		t.Fatalf("列表视图复制卡片路径失败: %q", app.Clipboard)
	}
	app.Press("id:view-cards")
	waitCardsView(t, a, app, viewCards)
	pane = app.Find("id:card-list-pane").Bounds()
	first = app.Find("id:card-item-0001").Bounds()
	second = app.Find("id:card-item-0002").Bounds()
	if first.Origin.Y != second.Origin.Y || first.Size.Width > pane.Size.Width*3/5 {
		t.Fatalf("卡片视图未形成两列网格: %v %v pane=%v", first, second, pane)
	}
	if first.Size.Width < 200 {
		t.Fatalf("卡片视图卡片宽度异常: %v", first)
	}
	for _, id := range []string{"card-copy-0001-card_uuid", "card-copy-0001-card_path", "card-copy-0001-sc_length", "certs-0001", "manage-0001"} {
		app.Find("id:" + id)
	}
	app.Press("id:card-copy-0001-sc_length")
	if app.Clipboard != "最小长度 4 · 最大长度 15 · 已存长度 0" {
		t.Fatalf("卡片视图复制密码规则失败: %q", app.Clipboard)
	}
	app.Press("id:view-list")
	waitCardsView(t, a, app, viewList)
	if got := app.Find("id:card-item-0001").Bounds(); got.Size.Width < pane.Size.Width-40 || got.Origin.Y != first.Origin.Y && got.Size.Width < pane.Size.Width-40 {
		t.Fatalf("切回列表视图未恢复全宽: %v pane=%v", got, pane)
	}

	// 证书页：列表行与卡片网格切换，同时保留筛选、创建 CSR/导入、勾选 SSH 与复制标签。
	app.Press("id:certs-0001")
	app.WaitFor("id:item-0", 3*time.Second)
	app.Find("id:view-list")
	app.Find("id:view-cards")
	if a.viewMode() != viewList {
		t.Fatal("证书页未跟随列表视图偏好")
	}
	pane = app.Find("id:page-list").Bounds()
	if got := app.Find("id:item-0").Bounds(); got.Size.Width < pane.Size.Width*4/5 {
		t.Fatalf("证书列表行未占满宽度: %v pane=%v", got, pane)
	}
	app.Press("id:view-cards")
	waitCardsView(t, a, app, viewCards)
	pane = app.Find("id:page-list").Bounds()
	c0 := app.Find("id:item-card-0").Bounds()
	c1 := app.Find("id:item-card-1").Bounds()
	if c0.Origin.Y != c1.Origin.Y || c0.Size.Width > pane.Size.Width*3/5 {
		t.Fatalf("证书卡片未形成网格: %v %v pane=%v", c0, c1, pane)
	}
	for _, id := range []string{"cards", "b_csr", "msg_import", "item-0", "cert-list-0-chip-sig", "mark-0", "view-toggle"} {
		app.Find("id:" + id)
	}
	app.Press("id:cert-list-0-chip-sig")
	if app.Clipboard != "SHA256withRSA" {
		t.Fatalf("证书卡片复制签名算法失败: %q", app.Clipboard)
	}
	app.Press("id:mark-0")
	app.Find("id:view-toggle")
	app.Press("id:mark-0")
	app.Press("id:view-list")
	waitCardsView(t, a, app, viewList)
	if got := app.Find("id:item-0").Bounds(); got.Size.Width < pane.Size.Width*4/5 {
		t.Fatalf("证书切回列表未占满宽度: %v pane=%v", got, pane)
	}

	// FIDO 页：保留卡片筛选、环境状态与管理按钮。
	app.Press("id:fido")
	app.WaitFor("id:item-0", 3*time.Second)
	app.WaitFor("text:"+a.t("fido_status_ready"), 3*time.Second)
	app.Find("id:view-list")
	app.Find("id:view-cards")
	app.Press("id:view-cards")
	waitCardsView(t, a, app, viewCards)
	for _, id := range []string{"cards", "fido-status", "msg_set_fido", "item-0", "view-toggle"} {
		app.Find("id:" + id)
	}
	app.Find("id:item-card-0")
	app.Press("id:view-list")
	waitCardsView(t, a, app, viewList)

	// SSH2 页：保留设置、重新加载、显示系统证书、注册开关与复制公钥。
	app.Press("id:nav-ssh")
	app.WaitFor("id:ssh-cert-0", 3*time.Second)
	app.Find("id:view-list")
	app.Find("id:view-cards")
	if a.viewMode() != viewList {
		t.Fatal("SSH2 页未跟随列表视图偏好")
	}
	pane = app.Find("id:page-list").Bounds()
	if got := app.Find("id:ssh-row-0").Bounds(); got.Size.Width < pane.Size.Width-2 {
		t.Fatalf("SSH2 列表行未占满宽度: %v pane=%v", got, pane)
	}
	app.Press("id:view-cards")
	waitCardsView(t, a, app, viewCards)
	pane = app.Find("id:page-list").Bounds()
	card := app.Find("id:ssh-card-0").Bounds()
	if card.Size.Width > pane.Size.Width-40 && pane.Size.Width > 800 {
		t.Fatalf("SSH2 卡片视图仍为单列满宽: %v pane=%v", card, pane)
	}
	for _, id := range []string{"cards", "ssh-settings", "ssh-refresh", "ssh-show-system", "ssh-cert-0", "ssh-copy-0", "view-toggle"} {
		app.Find("id:" + id)
	}
	app.Press("id:ssh-copy-0")
	if app.Clipboard != "ssh-rsa AAAAB3 demo" {
		t.Fatalf("SSH2 卡片复制公钥失败: %q", app.Clipboard)
	}
	app.Press("id:view-list")
	waitCardsView(t, a, app, viewList)
	app.WaitFor("id:ssh-row-0", 3*time.Second)
}

// TestViewPreferenceConcurrentReloadStress 并发触发外观偏好读写与视图切换，防止假后端共享 map 或 UI 状态竞态回归。
func TestViewPreferenceConcurrentReloadStress(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
	app.WaitFor("id:manage-0001", 3*time.Second)

	var wg sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				mode := []string{viewCards, viewList}[(worker+i)%2]
				if _, err := a.Call("appearance", V{"view": mode}); err != nil {
					t.Errorf("appearance: %v", err)
					return
				}
			}
		}(worker)
	}
	for i := 0; i < 6; i++ {
		app.Press("id:view-cards")
		waitCardsView(t, a, app, viewCards)
		app.Press("id:view-list")
		waitCardsView(t, a, app, viewList)
	}
	wg.Wait()
}

func TestViewModeReadsSavedPreferenceAndNarrowSingleColumn(t *testing.T) {
	a := fixture(t, "light")
	a.config.Prefs["view"] = viewCards
	app := nsgotest.Start(t, a.Render, nsgotest.Size(650, 720))
	app.WaitFor("id:card-item-0001", 3*time.Second)
	app.Find("id:card-item-0002")
	pane := app.Find("id:card-list-pane").Bounds()
	first := app.Find("id:card-item-0001").Bounds()
	second := app.Find("id:card-item-0002").Bounds()
	if first.Size.Width < pane.Size.Width-40 {
		t.Fatalf("窄窗口卡片视图应自动单列: %v pane=%v", first, pane)
	}
	if second.Origin.Y <= first.Origin.Y {
		t.Fatalf("窄窗口卡片未纵向排列: %v %v", first, second)
	}
}

func TestViewToggleThemesFontsAndLocales(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		for _, font := range []string{"system", "sarasa", "maple"} {
			name := theme + "/" + font
			t.Run(name, func(t *testing.T) {
				a := fixture(t, theme)
				a.config.Prefs["font"] = font
				if font == "sarasa" {
					a.config.Prefs["transparent"] = "on"
				}
				a.config.Prefs["view"] = viewCards
				app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720))
				app.WaitFor("id:card-item-0001", 3*time.Second)
				app.Find("id:view-toggle")
				pane := app.Find("id:card-list-pane").Bounds()
				for _, id := range []string{"card-copy-0001-card_uuid", "card-copy-0001-card_path", "card-copy-0001-sc_length"} {
					chip := app.Find("id:" + id).Bounds()
					if chip.Origin.X < pane.Origin.X-1 || chip.Origin.X+chip.Size.Width > pane.Origin.X+pane.Size.Width+1 {
						t.Fatalf("%s 卡片信息标签溢出: %v pane=%v", id, chip, pane)
					}
				}
				app.Press("id:certs-0001")
				app.WaitFor("id:item-card-0", 3*time.Second)
				app.Find("id:view-toggle")
				app.Find("id:b_csr")
				app.Find("id:msg_import")
			})
		}
	}
	base := fixture(t, "light")
	for _, l := range base.config.Languages {
		a := fixture(t, "light")
		a.NativeOnly = true
		applyTestLocale(t, a, l.Code)
		for _, key := range []string{"view_list", "view_cards"} {
			if v := a.t(key); v == "" || v == key {
				t.Fatalf("%s 缺少视图切换文案 %s: %q", l.Code, key, v)
			}
		}
	}
}

func TestSSHLayoutMatchesOtherPages(t *testing.T) {
	for _, tc := range []struct {
		name  string
		theme string
		width int
		rail  string
	}{
		{"wide-light", "light", 1300, "folded"},
		{"default-dark", "dark", 1130, "folded"},
		{"expanded", "light", 1300, "expanded"},
		{"compact", "light", 650, "folded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := fixture(t, tc.theme)
			a.config.Prefs["sidebar"] = tc.rail
			app := nsgotest.Start(t, a.Render, nsgotest.Size(c.Points(tc.width), 720))
			app.WaitFor("id:manage-0001", 3*time.Second)
			checkPage := func(page string) (c.Bounds, c.Bounds) {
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
				if list.Origin.X < 0 || list.Origin.X+list.Size.Width > c.Points(tc.width)+1 || list.Origin.Y+list.Size.Height > 721 {
					t.Fatalf("%s 列表超出窗口: %v", page, list)
				}
				return toolbar, list
			}
			baseToolbar, baseList := checkPage("cards")
			if baseToolbar.Origin.X != baseList.Origin.X || baseToolbar.Size.Width != baseList.Size.Width {
				t.Fatalf("卡片页工具栏与列表左右边距不一致: %v %v", baseToolbar, baseList)
			}

			var refToolbar, refList c.Bounds
			app.Press("id:certs-0001")
			app.WaitFor("id:item-0", 3*time.Second)
			refToolbar, refList = checkPage("certificates")

			app.Press("id:fido")
			app.WaitFor("id:item-0", 3*time.Second)
			if toolbar, list := checkPage("fido"); toolbar != refToolbar || list != refList {
				t.Fatalf("FIDO 页与证书页边距不一致: %v/%v vs %v/%v", toolbar, list, refToolbar, refList)
			}

			app.Press("id:nav-ssh")
			app.WaitFor("id:ssh-cert-0", 3*time.Second)
			if toolbar, list := checkPage("ssh"); toolbar != refToolbar || list != refList {
				t.Fatalf("SSH2 页与证书页边距不一致: %v/%v vs %v/%v", toolbar, list, refToolbar, refList)
			}
		})
	}
}
