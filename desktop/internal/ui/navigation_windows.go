package ui

import (
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type symbol = func() *c.SVG

func glyph(pic symbol, size c.Points, ink c.Color) N {
	return ui.IconOf(pic, size, func() c.Color { return ink })
}
func (a *App) railWidth() c.Points {
	if a.config.Prefs["sidebar"] == "expanded" {
		if a.compact {
			return 156
		}
		return 200
	}
	return 72
}
func (a *App) toggleRail() {
	mode := "expanded"
	if a.config.Prefs["sidebar"] == "expanded" {
		mode = "folded"
	}
	a.preference("sidebar", mode)
}
func (a *App) rail() N {
	expanded := a.config.Prefs["sidebar"] == "expanded"
	entry := func(id, key, full string, pic symbol, on bool, fn func()) N {
		ink := a.navText
		s := S{MinHeight: c.Pt(52), Padding: c.Symmetric(5, 1), AlignItems: c.AlignCenter, Gap: 2, CornerRadius: min(a.radius, 8), JustifyContent: c.JustifyCenter}
		if on {
			s.Background = a.soft
			ink = a.active
			if a.name == "tech" {
				s.Background = a.accent
				ink = a.on
			}
		}
		title := a.t(full)
		children := []N{glyph(pic, 18, ink)}
		if expanded {
			s.Direction = c.Row
			s.JustifyContent = c.JustifyStart
			s.Gap = 11
			s.Padding = c.All(12)
			children = append(children, grow(a.text(title, 14, ink)))
		} else if key != "" {
			children = append(children, c.Text{Content: a.t(key), MaxLines: 1, Style: S{Color: ink, FontFamily: a.font, FontSize: 12}})
		}
		// 折叠侧栏直接显示图标与短标签，不再叠加悬浮详情，避免遮挡相邻菜单项。
		return ui.Press{TestID: id, Label: title, Selected: func() bool { return on }, Disabled: func() bool { return a.busy }, Style: s, OnPress: fn, Children: children}
	}
	logo := c.Image{TestID: "app-logo", Source: c.ImageSource{Data: a.logo}, Style: S{Width: c.Pt(42), Height: c.Pt(42)}}
	var brand N = box(S{AlignItems: c.AlignCenter}, logo)
	if expanded {
		brand = row(logo, a.text("TPM", 18, a.navText))
	}
	vp := a.viewPage()
	items := []N{
		entry("nav-cards", "navCards", "more", lucide.CreditCard, vp == "" || vp == "manage", func() { a.navigate("") }),
		entry("cert", "navCert", "navCerts", lucide.FileBadge, vp == "certificates" || vp == "certificate", func() { a.openList("certificates", "all") }),
	}
	items = append(items,
		entry("fido", "navKeys", "navPasskeys", lucide.KeyRound, vp == "fido", func() { a.openList("fido", "all") }),
		entry("nav-ssh", "navSSH", "navSSHFull", lucide.Terminal, vp == "ssh", a.openSSH),
		entry("msg_set_title", "navSettings", "msg_set_title", lucide.Settings, vp == "settings", func() { a.section("appearance") }),
	)
	toggle, key := lucide.PanelLeftOpen, "expand"
	if expanded {
		toggle, key = lucide.PanelLeftClose, "collapse"
	}
	return box(S{Width: c.Pt(a.railWidth()), Background: a.nav, Borders: c.Edges{Right: 1}, BorderColors: c.EdgeColors{Right: a.line}, Padding: c.Symmetric(15, 8), Gap: 16}, brand, c.Scroll{Style: S{FlexGrow: 1, FlexBasis: c.Pt(0)}, Children: []N{box(S{Gap: 4}, items...)}}, entry("sidebar", "", key, toggle, false, a.toggleRail))
}
func (a *App) languageOptions() []ui.Option[string] {
	opts := []ui.Option[string]{{Label: a.t("system"), Value: "system", TestID: "language-system"}}
	for _, l := range a.config.Languages {
		opts = append(opts, ui.Option[string]{Label: l.Name, Value: l.Code, TestID: "language-" + l.Code})
	}
	return opts
}
func (a *App) languageMenu() N {
	var items []N
	for _, opt := range a.languageOptions() {
		items = append(items, ui.MenuItem{TestID: "lang-menu-" + opt.Value, Text: opt.Label,
			Checked: func() bool { return a.config.Prefs["language"] == opt.Value }, Disabled: func() bool { return a.busy },
			OnSelect: func() { a.preference("language", opt.Value) }})
	}
	return ui.Menu{TestID: "btn-lang", Trigger: ui.Button{Variant: ui.ButtonGhost, Icon: lucide.Globe, LabelFunc: func() string { return a.t("msg_lang") }, Side: 30, IconSize: 17}, Align: c.AlignEnd, MaxHeight: 430, Children: items}
}
func (a *App) toolbar(title string) N {
	tool := func(id, label string, pic symbol, fn func()) N {
		return ui.Tooltip{Text: label, Trigger: ui.Press{TestID: id, Label: label, OnPress: fn, Disabled: func() bool { return a.busy }, Style: S{Padding: c.All(8)}, Children: []N{glyph(pic, 19, a.sub)}}}
	}
	mode := lucide.Sun
	if a.cx.Dark() {
		mode = lucide.Moon
	}
	controls := []N{grow(a.title(title)), tool("b_ing", a.t("b_ing"), lucide.RefreshCw, a.refresh), box(S{Width: c.Pt(1), Height: c.Pt(23), Background: a.line}), a.languageMenu(), tool("theme", a.t("msg_set_theme"), lucide.Palette, func() { a.section("appearance") }), tool("brightness", a.t("msg_set_theme"), mode, func() {
		next := "dark"
		if a.cx.Dark() {
			next = "light"
		}
		a.preference("appearance", next)
	})}
	return row(controls...)
}
