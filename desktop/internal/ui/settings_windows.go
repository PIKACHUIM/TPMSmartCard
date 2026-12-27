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
	a.fidoHelpOpen = false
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
		if r.Message != "" {
			if action == "" {
				a.notifyInfo(r.Message, r.Detail)
			} else if toastLooksWarning(r.Message) {
				a.notify(toastWarning, a.t("warn"), r.Message, r.Detail)
			} else {
				a.notify(toastSuccess, a.t("done"), r.Message, r.Detail)
			}
		}
		if a.tab == "fido" {
			a.fidoState = r.State
			a.fidoLoaded = true
			a.fidoErr = ""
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
func (a *App) settingsHeader(titleKey, subKey string, pic symbol) N {
	icon := box(S{Width: c.Pt(36), Height: c.Pt(36), CornerRadius: min(a.radius, 10), Background: a.soft, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, FlexShrink: c.NoShrink}, glyph(pic, 19, a.active))
	return row(icon, grow(box(S{Gap: 2, MinWidth: c.Pt(0)}, a.text(a.t(titleKey), 17, a.ink), a.note(subKey))))
}

func (a *App) statusBadge(testID, label, kind string) N {
	ink, bg, border, dot := a.sub, a.muted, a.line, a.sub
	switch kind {
	case "ready":
		ink, bg, border, dot = a.active, a.soft, ui.Alpha(a.accent, .35), a.active
	case "warn":
		ink, bg, border, dot = a.danger, ui.Alpha(a.danger, .10), ui.Alpha(a.danger, .32), a.danger
	}
	return c.View{TestID: testID, Style: S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 6, Padding: c.Symmetric(3, 9), CornerRadius: min(a.radius, 8), Background: bg, BorderWidth: 1, BorderColor: border, FlexShrink: c.NoShrink}, Children: []N{
		box(S{Width: c.Pt(7), Height: c.Pt(7), CornerRadius: 4, Background: dot, FlexShrink: c.NoShrink}),
		c.Text{Content: label, Style: S{FontFamily: a.font, FontSize: 12, FontWeight: c.FontWeightSemibold, Color: ink}},
	}}
}

func (a *App) actionButton(id, key string, pic symbol, mode string, fn func()) N {
	label := a.t(key)
	bg, fg, border := a.paper, a.ink, a.line
	switch mode {
	case "primary":
		bg, fg, border = a.accent, a.on, a.accent
	case "active":
		bg, fg, border = a.soft, a.active, a.soft
	case "danger":
		fg, border = a.danger, a.danger
	case "quiet":
		fg, border = a.sub, a.paper
	}
	if fn == nil {
		fg, bg, border = a.sub, a.bg, a.line
	}
	scale := 0.98
	if a.cx != nil && a.cx.Env().ReduceMotion() {
		scale = 1
	}
	children := []N{}
	if pic != nil {
		children = append(children, glyph(pic, 15, fg))
	}
	children = append(children, c.Text{Content: label, Style: S{FontFamily: a.font, FontSize: 13, FontWeight: c.FontWeightSemibold, Color: fg, FlexShrink: c.Shrink(1)}})
	return ui.Press{TestID: id, Label: label, Scale: scale, Disabled: func() bool { return fn == nil || a.busy }, OnPress: fn,
		Style:    S{Direction: c.Row, Gap: 6, Background: bg, Padding: c.Symmetric(6, 12), MinHeight: c.Pt(a.height), CornerRadius: a.control, BorderWidth: 1, BorderColor: border, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, FlexShrink: c.Shrink(1)},
		Children: children}
}

func (a *App) metricTile(testID string, pic symbol, label, value, kind string) N {
	ink := a.ink
	switch kind {
	case "ready":
		ink = a.active
	case "warn":
		ink = a.danger
	}
	var icon N = box(S{Width: c.Pt(28), Height: c.Pt(28)})
	if pic != nil {
		icon = box(S{Width: c.Pt(28), Height: c.Pt(28), CornerRadius: min(a.radius, 8), Background: a.paper, BorderWidth: 1, BorderColor: a.line, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, FlexShrink: c.NoShrink}, glyph(pic, 15, a.active))
	}
	return c.View{TestID: testID, Style: S{FlexGrow: 1, FlexBasis: c.Pt(148), MinWidth: c.Pt(126), Direction: c.Row, AlignItems: c.AlignCenter, Gap: 9, Padding: c.Symmetric(9, 11), Background: a.muted, BorderWidth: 1, BorderColor: a.line, CornerRadius: min(a.radius, 10)}, Children: []N{
		icon,
		box(S{Gap: 2, MinWidth: c.Pt(0), FlexGrow: 1, FlexBasis: c.Pt(0)},
			c.Text{Content: label, Style: S{FontFamily: a.font, FontSize: 12, Color: a.sub, FlexShrink: c.Shrink(1)}},
			c.Text{TestID: testID + "-value", Content: value, Style: S{FontFamily: a.font, FontSize: 14, FontWeight: c.FontWeightSemibold, Color: ink, FlexShrink: c.Shrink(1)}}),
	}}
}

func (a *App) copyInfoRow(id, copyKey string, pic symbol, label, value string) N {
	icon := lucide.Copy
	if a.copiedField == copyKey {
		icon = lucide.Check
	}
	btn := ui.Button{TestID: id, Variant: ui.ButtonGhost, Icon: icon, IconSize: 15, Side: 28, Label: a.t("copy") + " · " + label, Disabled: func() bool { return a.busy }, OnPress: func() { a.copyField(copyKey, value) }}
	return c.View{TestID: "info-" + id, Style: S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 8, Padding: c.Symmetric(6, 8), BorderWidth: 1, BorderColor: a.line, CornerRadius: min(a.radius, 9), Background: a.muted, MinWidth: c.Pt(0)}, Children: []N{
		glyph(pic, 15, a.sub),
		grow(box(S{Gap: 1, MinWidth: c.Pt(0)},
			c.Text{Content: label, Style: S{FontFamily: a.font, FontSize: 12, Color: a.sub, FlexShrink: c.Shrink(1)}},
			c.Text{TestID: id + "-value", Content: value, Selectable: c.SelectableOn, Style: S{FontFamily: a.font, FontSize: 13, Color: a.ink, FlexShrink: c.Shrink(1)}})),
		btn,
	}}
}

func (a *App) settingsToggle(id, labelKey, descKey string, pic symbol, on bool, change func(bool)) N {
	label := a.t(labelKey)
	texts := []N{c.Text{TestID: id + "-label", Content: label, Style: S{FontFamily: a.font, FontSize: 14, FontWeight: c.FontWeightSemibold, Color: a.ink, FlexShrink: c.Shrink(1)}}}
	if descKey != "" {
		texts = append(texts, c.Text{Content: a.t(descKey), Style: S{FontFamily: a.font, FontSize: 12, Color: a.sub, FlexShrink: c.Shrink(1)}})
	}
	icon := box(S{Width: c.Pt(32), Height: c.Pt(32), CornerRadius: min(a.radius, 9), Background: a.muted, BorderWidth: 1, BorderColor: a.line, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, FlexShrink: c.NoShrink}, glyph(pic, 16, a.sub))
	return box(S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 10, MinWidth: c.Pt(0)}, icon, grow(box(S{Gap: 2, MinWidth: c.Pt(0)}, texts...)),
		ui.Switch{TestID: id, Label: label, Checked: func() bool { return on }, Disabled: func() bool { return a.busy }, OnChange: change})
}

func (a *App) settingsCardHeader(pic symbol, key string, right ...N) N {
	nodes := []N{glyph(pic, 17, a.active), grow(a.text(a.t(key), 16, a.ink))}
	nodes = append(nodes, right...)
	return row(nodes...)
}

func (a *App) bulletLine(text string) N {
	return box(S{Direction: c.Row, AlignItems: c.AlignStart, Gap: 8},
		box(S{Width: c.Pt(5), Height: c.Pt(5), CornerRadius: 3, Background: a.sub, FlexShrink: c.NoShrink, Margin: c.Edges{Top: 6}}),
		grow(a.text(text, 13, a.sub)))
}

func (a *App) settingsToggleChange(id string) func(bool) {
	return func(v bool) {
		value := "0"
		if v {
			value = "1"
		}
		a.setting(id, value)
	}
}

func (a *App) sshSettingsContent(st map[string]string) []N {
	running := st["running"] == "True"
	stateKey, stateKind := "msg_set_ssh_state_stopped", "off"
	if running {
		stateKey, stateKind = "msg_set_ssh_state_running", "ready"
	}
	cert := strings.TrimSpace(st["cert"])
	certDisplay, certKind := cert, "off"
	if certDisplay == "" {
		certDisplay = a.t("msg_set_ssh_cert_none")
	} else {
		certKind = "ready"
	}
	keys := strings.TrimSpace(st["keys"])
	if keys == "" {
		keys = "0"
	}
	keyKind := "off"
	if keys != "0" {
		keyKind = "ready"
	}
	gitSSH := strings.TrimSpace(st["ssh_git"])
	if gitSSH == "" {
		gitSSH = "-"
	}
	source := strings.TrimSpace(st["ssh_source"])
	if source == "" {
		source = "PATH"
	}
	authPath := strings.TrimSpace(st["authorized_keys"])
	agentErr := strings.TrimSpace(st["agent_error"])

	toggle := a.settingsToggleChange
	cmd, cmdKey, cmdPic, cmdMode := "start", "msg_set_ssh_start", lucide.Play, "primary"
	if running {
		cmd, cmdKey, cmdPic, cmdMode = "stop", "msg_set_ssh_stop", lucide.Square, ""
	}
	actions := []N{
		a.actionButton(cmd, cmdKey, cmdPic, cmdMode, func() { a.setting(cmd, "") }),
		a.actionButton("check", "msg_set_ssh_check", lucide.Activity, "", func() { a.setting("check", "") }),
		a.actionButton("open", "msg_set_ssh_open", lucide.FolderOpen, "", func() { a.setting("open", "") }),
	}
	statusTop := box(S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 8}, append([]N{a.statusBadge("ssh-status-badge", a.t(stateKey), stateKind)}, actions...)...)
	metrics := box(S{Direction: c.Row, Wrap: c.Wrap, AlignItems: c.AlignStretch, Gap: 8},
		a.metricTile("ssh-metric-cert", lucide.FileBadge, a.t("msg_set_ssh_metric_cert"), certDisplay, certKind),
		a.metricTile("ssh-metric-keys", lucide.KeyRound, a.t("msg_set_ssh_metric_keys"), keys, keyKind),
	)
	info := []N{
		a.copyInfoRow("ssh-copy-git", "ssh-git-ssh", lucide.Terminal, a.t("msg_set_ssh_git_ssh")+" · "+source, gitSSH),
	}
	if authPath != "" {
		info = append(info, a.copyInfoRow("ssh-copy-authorized-keys", "ssh-authorized-keys", lucide.FileText, a.t("msg_set_ssh_authorized_keys"), authPath))
	}
	statusChildren := []N{statusTop, metrics}
	statusChildren = append(statusChildren, info...)
	if agentErr != "" {
		statusChildren = append(statusChildren, a.noticeCallout(lucide.CircleAlert, agentErr))
	}
	statusChildren = append(statusChildren, a.note("msg_set_ssh_tip"))
	status := a.panel(statusChildren...)

	options := a.panel(
		a.settingsCardHeader(lucide.Terminal, "msg_set_ssh_options"),
		a.settingsToggle("builtin", "msg_set_ssh_builtin", "msg_set_ssh_builtin_tip", lucide.Terminal, st["builtin"] == "True", toggle("builtin")),
		a.separator(),
		a.settingsToggle("register", "msg_set_ssh_register", "msg_set_ssh_register_tip", lucide.KeyRound, st["register"] == "True", toggle("register")),
		a.separator(),
		a.settingsToggle("git", "msg_set_ssh_git", "msg_set_ssh_git_tip", lucide.GitBranch, st["git"] == "True", toggle("git")),
	)
	return []N{a.settingsHeader("msg_set_ssh", "msg_set_ssh_sub", lucide.Terminal), status, options}
}

func (a *App) fidoSettingsContent(st map[string]string) []N {
	running := st["running"] == "True"
	driver := strings.TrimSpace(st["driver"])
	ready := st["ready"] == "True"
	if _, present := st["ready"]; !present {
		ready = running && driver == "ok"
	}
	autostart := st["autostart"] == "True"
	serviceLabel, serviceKind := a.t("msg_fido_state_stopped"), "off"
	if running {
		serviceLabel, serviceKind = a.t("msg_fido_state_running"), "ready"
	}
	driverKey, driverKind := "msg_fido_driver_missing_state", "warn"
	switch driver {
	case "ok":
		driverKey, driverKind = "msg_fido_driver_ok", "ready"
	case "stopped":
		driverKey, driverKind = "msg_fido_driver_error", "warn"
	case "":
		driverKey, driverKind = "msg_fido_driver_missing_state", "off"
	}
	runtimeText := strings.TrimSpace(st["runtime_text"])
	runtimeKind := "off"
	if runtimeText == "" {
		runtimeText = a.t("msg_na")
	} else if st["runtime_ok"] == "True" {
		runtimeKind = "ready"
	}
	autoLabel, autoKind := a.t("msg_set_startup_off"), "off"
	if autostart {
		autoLabel, autoKind = a.t("msg_set_startup_on"), "ready"
	}
	overallKey, overallKind := "fido_status_not_ready", "off"
	if ready {
		overallKey, overallKind = "fido_status_ready", "ready"
	} else if driver == "stopped" || driver == "missing" {
		overallKind = "warn"
	}
	if strings.TrimSpace(st["error"]) != "" {
		overallKey, overallKind = "fido_status_error", "warn"
	}
	toggle := a.settingsToggleChange
	actions := []N{}
	if running {
		actions = append(actions, a.actionButton("stop", "msg_fido_stop", lucide.Square, "primary", func() { a.setting("stop", "") }))
	} else {
		actions = append(actions, a.actionButton("start", "msg_fido_start", lucide.Play, "primary", func() { a.setting("start", "") }))
	}
	actions = append(actions,
		a.actionButton("check", "msg_fido_check", lucide.Activity, "", func() { a.setting("check", "") }),
		a.actionButton("install", "msg_fido_install", lucide.Wrench, "", func() { a.setting("install", "") }),
		a.actionButton("fido-refresh", "msg_fido_refresh", lucide.RefreshCw, "", func() { a.setting("", "") }),
	)
	statusTop := box(S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 8}, append([]N{a.statusBadge("fido-env-status", a.t(overallKey), overallKind)}, actions...)...)
	metrics := box(S{Direction: c.Row, Wrap: c.Wrap, AlignItems: c.AlignStretch, Gap: 8},
		a.metricTile("fido-metric-service", lucide.Server, a.t("msg_fido_metric_service"), serviceLabel, serviceKind),
		a.metricTile("fido-metric-driver", lucide.Usb, a.t("msg_fido_metric_driver"), a.t(driverKey), driverKind),
		a.metricTile("fido-metric-runtime", lucide.Cpu, a.t("msg_fido_metric_runtime"), runtimeText, runtimeKind),
		a.metricTile("fido-metric-autostart", lucide.Power, a.t("msg_fido_metric_autostart"), autoLabel, autoKind),
	)
	statusChildren := []N{statusTop, metrics}
	if logPath := strings.TrimSpace(st["log"]); logPath != "" {
		statusChildren = append(statusChildren, a.copyInfoRow("fido-copy-log", "fido-log", lucide.FileText, a.t("msg_fido_log"), logPath))
	}
	if errText := strings.TrimSpace(st["error"]); errText != "" {
		statusChildren = append(statusChildren, a.noticeCallout(lucide.CircleAlert, errText))
	}
	statusChildren = append(statusChildren, a.note("msg_fido_tip"))
	status := a.panel(statusChildren...)

	modes := []ui.Option[string]{{Label: a.t("msg_fido_pin_mode_platform"), Value: "clientpin"}, {Label: a.t("msg_fido_pin_mode_app"), Value: "builtin"}}
	cards := []ui.Option[string]{{Label: a.t("msg_fido_card_auto"), Value: "auto"}}
	for _, card := range a.settings.Options {
		cards = append(cards, ui.Option[string]{Label: card, Value: "card:" + card})
	}
	current := "auto"
	if st["card"] != "" {
		current = "card:" + st["card"]
	}
	startupRow := box(S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 10},
		box(S{Width: c.Pt(32), Height: c.Pt(32), CornerRadius: min(a.radius, 9), Background: a.muted, BorderWidth: 1, BorderColor: a.line, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, FlexShrink: c.NoShrink}, glyph(lucide.Power, 16, a.sub)),
		box(S{FlexGrow: 1, FlexBasis: c.Pt(160), MinWidth: c.Pt(0), Gap: 2}, a.text(a.t("msg_fido_metric_autostart"), 14, a.ink), a.note("msg_fido_startup_hint")),
		a.statusBadge("fido-autostart-badge", autoLabel, autoKind),
		a.button("fido-startup-link", a.t("msg_set_startup"), "", func() { a.section("startup") }),
	)
	options := a.panel(
		a.settingsCardHeader(lucide.Settings, "msg_fido_options"),
		a.settingsToggle("auto", "msg_fido_auto", "msg_fido_auto_tip", lucide.Power, st["auto"] == "True", toggle("auto")),
		a.separator(),
		a.settingRow("msg_fido_pin_mode", a.dropdown("pin-mode", "msg_fido_pin_mode", modes, st["mode"], func(v string) { a.setting("mode", v) })),
		a.separator(),
		a.settingRow("msg_fido_card_label", a.dropdown("fido-card", "msg_fido_card_label", cards, current, func(v string) {
			card, _ := strings.CutPrefix(v, "card:")
			if v == "auto" {
				card = ""
			}
			a.setting("card", card)
		})),
		a.separator(),
		startupRow,
		box(S{Direction: c.Row, Wrap: c.Wrap, AlignItems: c.AlignCenter, Gap: 8}, a.btn("navPasskeys", func() { a.openList("fido", "all") })),
	)
	chev := lucide.ChevronRight
	if a.fidoHelpOpen {
		chev = lucide.ChevronDown
	}
	helpToggle := ui.Press{TestID: "fido-help-toggle", Label: a.t("msg_fido_help"), Selected: func() bool { return a.fidoHelpOpen }, Disabled: func() bool { return a.busy },
		OnPress:  func() { a.fidoHelpOpen = !a.fidoHelpOpen; a.repaint() },
		Style:    S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 8, Padding: c.Symmetric(2, 0), MinHeight: c.Pt(a.height)},
		Children: []N{glyph(lucide.Info, 16, a.sub), grow(a.text(a.t("msg_fido_help"), 14, a.ink)), glyph(chev, 15, a.sub)}}
	help := []N{helpToggle}
	if a.fidoHelpOpen {
		help = append(help, a.separator(), box(S{Gap: 6},
			a.bulletLine(a.t("msg_fido_help_driver")),
			a.bulletLine(a.t("msg_fido_help_sign")),
			a.bulletLine(a.t("msg_fido_help_pin")),
		))
	}
	return []N{a.settingsHeader("msg_set_fido", "msg_fido_sub", lucide.KeyRound), status, options, a.panel(help...)}
}

func (a *App) startupSettingsContent(st map[string]string) []N {
	toggle := a.settingsToggleChange
	rows := []N{
		a.settingsCardHeader(lucide.Power, "msg_set_startup"),
		a.settingsToggle("app", "msg_set_startup_app", "msg_set_startup_app_tip", lucide.Power, st["app"] == "True", toggle("app")),
		a.separator(),
		a.settingsToggle("startup-fido", "msg_set_startup_fido", "msg_set_startup_fido_tip", lucide.KeyRound, st["fido"] == "True", func(v bool) {
			value := "0"
			if v {
				value = "1"
			}
			a.setting("fido", value)
		}),
	}
	if st["builtin"] == "True" {
		rows = append(rows, a.separator(), a.note("msg_set_startup_agent_builtin"))
	} else if st["agent"] != "" {
		rows = append(rows, a.separator(), a.settingsToggle("agent", "msg_set_startup_agent", "msg_set_startup_agent_tip", lucide.Terminal, st["agent"] == "True", toggle("agent")))
	}
	rows = append(rows, a.note("msg_set_startup_tip"))
	openscHeader := row(
		box(S{Width: c.Pt(32), Height: c.Pt(32), CornerRadius: min(a.radius, 9), Background: a.muted, BorderWidth: 1, BorderColor: a.line, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, FlexShrink: c.NoShrink}, glyph(lucide.CreditCard, 17, a.active)),
		grow(a.text(a.t("msg_set_osc"), 16, a.ink)),
		a.actionButton("install", "msg_set_osc_install", lucide.Download, "", func() { a.setting("install", "") }),
	)
	return []N{
		a.settingsHeader("msg_set_startup", "msg_set_startup_head", lucide.Power),
		a.panel(rows...),
		a.panel(openscHeader, a.separator(), a.text(st["opensc"], 14, a.ink), a.note("msg_set_osc_tip")),
	}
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
	switch a.tab {
	case "ssh":
		return a.sshSettingsContent(st)
	case "fido":
		return a.fidoSettingsContent(st)
	case "startup":
		return a.startupSettingsContent(st)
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
		list = append(list, a.panel(status...))
	}
	switch a.tab {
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
