package ui

import (
	"path/filepath"
	"strings"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	b "tpmsmartcard/desktop/internal/backend"
)

var sections = []string{"appearance", "startup", "ssh", "tpm", "fido", "about_update"}
var sectionIcons = map[string]symbol{"appearance": lucide.Palette, "startup": lucide.Power, "ssh": lucide.Terminal, "tpm": lucide.Cpu, "fido": lucide.KeyRound, "about_update": lucide.Info}

func (a *App) section(tab string) {
	if a.busy {
		return
	}
	a.tab = tab
	a.settings = b.Result{}
	a.navigate("settings")
	if tab != "appearance" {
		a.setting("", "")
	}
}
func (a *App) setting(action, value string) {
	a.request("settings."+a.tab, V{"action": action, "value": value}, func(r b.Result) {
		a.settings = r
		a.message = r.Message
		a.detail = r.Detail
		if a.tab == "fido" {
			var items []b.Item
			for _, it := range a.data.Items {
				if it.Kind != "fido" {
					items = append(items, it)
				}
			}
			a.data.Items = append(items, r.Items...)
		}
	})
}
func (a *App) settingsPage() N {
	body := a.scroll(a.tab, a.settingsContent()...)
	tabs := sections
	if a.narrow {
		var options []ui.Option[string]
		for _, s := range tabs {
			options = append(options, ui.Option[string]{Value: s, Label: a.t("msg_set_" + s), TestID: "tab-" + s})
		}
		return a.workspace("msg_set_title", a.dropdown("category", "msg_set_title", options, a.tab, a.section), body)
	}
	var nav []N
	for i, s := range tabs {
		if i == 2 || i == 5 {
			nav = append(nav, box(S{Padding: c.Symmetric(8, 10)}, a.separator()))
		}
		label := a.t("msg_set_" + s)
		style := S{Direction: c.Row, Gap: 10, Padding: c.Symmetric(12, 10), AlignItems: c.AlignCenter, CornerRadius: min(a.radius, 10)}
		ink := a.sub
		if a.tab == s {
			style.Background = a.soft
			ink = a.active
		}
		nav = append(nav, ui.Press{TestID: "tab-" + s, Label: label, Style: style, Selected: func() bool { return a.tab == s }, Disabled: func() bool { return a.busy }, OnPress: func() { a.section(s) }, Children: []N{glyph(sectionIcons[s], 17, ink), grow(a.text(label, 14, ink))}})
	}
	menu := c.Scroll{Style: S{Width: c.Pt(176)}, Children: []N{box(S{Gap: 4, Padding: c.All(4)}, nav...)}}
	return a.workspace("msg_set_title", box(S{Direction: c.Row, FlexGrow: 1, FlexBasis: c.Pt(0), Gap: 14}, menu, body))
}
func (a *App) settingRow(label string, control N) N {
	if a.compact {
		return box(S{Gap: 6}, a.note(label), control)
	}
	return row(grow(a.text(a.t(label), 14, a.ink)), box(S{Width: c.Pct(55)}, control))
}
func (a *App) switchRow(id, label string, on bool, change func(bool)) N {
	return row(grow(a.text(a.t(label), 14, a.ink)), ui.Switch{TestID: id, Label: a.t(label), Checked: func() bool { return on }, Disabled: func() bool { return a.busy }, OnChange: change})
}
func (a *App) settingsContent() []N {
	if a.tab == "appearance" {
		return a.preferences()
	}
	st := a.settings.State
	if st == nil {
		if a.busy {
			return nil
		}
		return []N{a.btn("retry", a.refresh)}
	}
	if st["notice"] == "1" {
		return []N{a.serviceNotice()}
	}
	act := func(id, k string) N { return a.button(id, a.t(k), "", func() { a.setting(id, "") }) }
	toggle := func(id, k string) N {
		return a.switchRow(id, k, st[id] == "True", func(v bool) {
			value := "0"
			if v {
				value = "1"
			}
			a.setting(id, value)
		})
	}
	var list []N
	title := a.text(a.t("msg_set_"+a.tab), 17, a.ink)
	if st["summary"] != "" && a.tab != "about_update" {
		status := []N{title}
		for i, line := range strings.Split(st["summary"], "\n") {
			if line == "" {
				continue
			}
			if i == 0 {
				status = append(status, a.text(line, 15, a.active))
			} else {
				status = append(status, a.note(line))
			}
		}
		var actions []N
		switch a.tab {
		case "ssh", "fido":
			prefix := "msg_set_ssh_"
			if a.tab == "fido" {
				prefix = "msg_fido_"
			}
			cmd := "start"
			if st["running"] == "True" {
				cmd = "stop"
			}
			actions = []N{act(cmd, prefix+cmd), act("check", prefix+"check")}
			if a.tab == "ssh" {
				actions = append(actions, act("open", "msg_set_ssh_open"))
			} else {
				actions = append(actions, act("install", "msg_fido_install"))
			}
		}
		status = append(status, wrap(actions...))
		list = append(list, a.panel(status...))
	}
	switch a.tab {
	case "startup":
		rows := []N{title, toggle("app", "msg_set_startup_app"), a.note("msg_set_startup_tip")}
		if st["builtin"] == "True" {
			rows = append(rows, a.separator(), a.note("msg_set_startup_agent_builtin"))
		} else if st["agent"] != "" {
			rows = append(rows, a.separator(), toggle("agent", "msg_set_startup_agent"))
		}
		list = append(list, a.panel(rows...), a.panel(
			row(glyph(lucide.CreditCard, 18, a.active), grow(a.text(a.t("msg_set_osc"), 17, a.ink)), act("install", "msg_set_osc_install")),
			a.text(st["opensc"], 14, a.ink), a.note("msg_set_osc_tip")))
	case "ssh":
		list = append(list, a.panel(toggle("builtin", "msg_set_ssh_builtin"), a.separator(), toggle("register", "msg_set_ssh_register"), a.separator(), toggle("git", "msg_set_ssh_git")))
	case "fido":
		modes := []ui.Option[string]{{Label: a.t("msg_fido_pin_mode_platform"), Value: "clientpin"}, {Label: a.t("msg_fido_pin_mode_app"), Value: "builtin"}}
		cards := []ui.Option[string]{{Label: a.t("msg_fido_card_auto"), Value: "auto"}}
		for _, card := range a.settings.Options {
			cards = append(cards, ui.Option[string]{Label: card, Value: "card:" + card})
		}
		current := "auto"
		if st["card"] != "" {
			current = "card:" + st["card"]
		}
		list = append(list, a.panel(toggle("auto", "msg_fido_auto"), a.separator(),
			a.settingRow("msg_fido_pin_mode", a.dropdown("pin-mode", "msg_fido_pin_mode", modes, st["mode"], func(v string) { a.setting("mode", v) })),
			a.settingRow("msg_fido_card_label", a.dropdown("fido-card", "msg_fido_card_label", cards, current, func(v string) {
				card, _ := strings.CutPrefix(v, "card:")
				if v == "auto" {
					card = ""
				}
				a.setting("card", card)
			}))),
			a.note("msg_fido_tip"), wrap(a.btn("navPasskeys", func() { a.openList("fido", "all") })))
	case "about_update":
		list = append(list, a.aboutContent()...)
	case "tpm":
		rows := []N{row(grow(title), a.btn("msg_set_tpm_refresh", a.refresh))}
		for _, k := range strings.Fields("manufacturer version present ready enabled activated owned") {
			rows = append(rows, a.separator(), row(grow(a.note("msg_set_tpm_"+k)), a.text(st[k], 15, a.ink)))
		}
		list = append(list, a.panel(rows...), a.note("msg_set_tpm_note"))
	}
	return list
}
func (a *App) themeTiles() N {
	cols := 3
	if a.compact {
		cols = 2
	}
	var rows, tiles []N
	for i, key := range presets {
		p := colors(key, a.cx.Dark())
		selected := a.name == key
		ink, border := a.sub, a.line
		if selected {
			ink, border = a.active, a.accent
		}
		mini := box(S{Height: c.Pt(36), Direction: c.Row, Background: p.bg, CornerRadius: min(p.radius, 7), Gap: 6, Padding: c.All(5)}, box(S{Width: c.Pt(16), Background: p.nav, CornerRadius: 3, Padding: c.All(3)}, box(S{Height: c.Pt(8), CornerRadius: 2, Background: p.accent})), grow(box(S{Height: c.Pt(6), Width: c.Pct(48), Background: p.accent, CornerRadius: 3}), box(S{Height: c.Pt(12), Background: p.soft, CornerRadius: 3})))
		name := []N{grow(a.text(a.t(key), 13, ink))}
		if selected {
			name = append(name, glyph(lucide.Check, 15, ink))
		}
		tile := ui.Press{TestID: "preset-" + key, Label: a.t(key), Selected: func() bool { return selected }, Disabled: func() bool { return a.busy }, OnPress: func() { a.preference("preset", key) }, Style: S{BorderWidth: 1, BorderColor: border, CornerRadius: min(a.radius, 10), Gap: 6, Padding: c.All(8), Background: a.paper}, Children: []N{mini, row(name...)}}
		tiles = append(tiles, grow(tile))
		if (i+1)%cols == 0 {
			rows = append(rows, box(S{Direction: c.Row, Gap: 10}, tiles...))
			tiles = nil
		}
	}
	return box(S{Gap: 10}, rows...)
}
func (a *App) preferences() []N {
	field := func(key, label string, options []ui.Option[string]) N {
		return a.settingRow(label, a.dropdown("set-"+key, label, options, a.config.Prefs[key], func(v string) { a.preference(key, v) }))
	}
	langSelect := ui.Select[string]{TestID: "set-lang", Label: a.t("msg_lang"), Options: a.languageOptions(),
		Value: func() string { return a.config.Prefs["language"] }, Disabled: func() bool { return a.busy },
		OnChange: func(v string) { a.preference("language", v) }, Style: S{Width: c.Pt(150), Height: c.Pt(34), FontSize: 13, FontFamily: a.font},
		PopupStyle: S{MinWidth: c.Pt(200), FontFamily: a.font}}
	fonts := []ui.Option[string]{{Label: a.t("default"), Value: "system", TestID: "font-system"}, {Label: a.t("sarasa"), Value: "sarasa", TestID: "font-sarasa"}, {Label: "Maple Mono CN", Value: "maple", TestID: "font-maple"}}
	var modes []ui.Option[string]
	for _, key := range []string{"system", "light", "dark"} {
		modes = append(modes, ui.Option[string]{Label: a.t(key), Value: key, TestID: "appearance-" + key})
	}
	style := a.panel(a.text(a.t("msg_set_theme"), 16, a.ink), a.themeTiles(), a.separator(), field("appearance", "mode", modes))
	text := []N{row(grow(a.text(a.t("msg_lang"), 14, a.ink)), langSelect), a.separator(), field("font", "font", fonts)}
	if a.fontError {
		text = append(text, a.text(a.t("fontError"), 14, a.danger))
	}
	window := []N{a.switchRow("chk-transparent", "transparent", a.transparent(), func(v bool) {
		mode := "off"
		if v {
			mode = "on"
		}
		a.preference("transparent", mode)
	})}
	if a.transparent() {
		path := a.config.Prefs["background"]
		controls := []N{a.btn("wallpaper", a.chooseBackground)}
		if path != "" {
			controls = append(controls, a.btn("clearImage", func() { a.preference("background", "") }), a.note(filepath.Base(path)))
		}
		window = append(window, a.separator(), wrap(controls...))
	}
	return []N{style, a.panel(text...), a.panel(window...)}
}
