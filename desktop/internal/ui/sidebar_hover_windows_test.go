package ui

import (
	"testing"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSidebarHoverNoDetailOverlayButOtherTooltipsRemain(t *testing.T) {
	a := fixture(t, "light")
	app := nsgotest.Start(t, a.Render, nsgotest.Size(1130, 720), nsgotest.Idiom(c.IdiomDesktop))
	app.WaitFor("id:cert", 3*time.Second)

	// 折叠侧栏直接展示图标和短标签，悬停不再弹出覆盖菜单的详情浮层。
	for _, item := range []struct{ id, key string }{
		{"id:cert", "navCerts"},
		{"id:fido", "navPasskeys"},
		{"id:nav-ssh", "navSSHFull"},
		{"id:msg_set_title", "msg_set_title"},
	} {
		app.Hover(item.id)
		app.Advance(1200 * time.Millisecond)
		if app.Exists("text:" + a.t(item.key)) {
			t.Fatalf("侧栏 %s 悬停仍出现详情浮层: %s", item.id, a.t(item.key))
		}
	}
	// 侧栏点击导航与当前页高亮保持正常。
	app.Press("id:fido")
	app.WaitFor("id:item-0", 3*time.Second)
	app.Find("id:fido")
	app.HoverOut()

	// 工具栏/其它区域 tooltip 不受影响。
	app.Press("id:nav-cards")
	app.WaitFor("id:view-cards", 3*time.Second)
	app.Hover("id:view-cards")
	app.Advance(1200 * time.Millisecond)
	app.Find("text:" + a.t("view_cards"))
}
