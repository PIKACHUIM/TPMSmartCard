package ui

import (
	"encoding/json"
	"fmt"
	"strings"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	b "tpmsmartcard/desktop/internal/backend"
)

func chip(face bool) N {
	gold := c.RGB(0xF4CD7D)
	ink := c.RGB(0x66491F)
	if face {
		eye := func() N { return box(S{Width: c.Pt(6), Height: c.Pt(9), CornerRadius: 3, Background: ink}) }
		return box(S{Width: c.Pt(78), Height: c.Pt(58), Background: gold, CornerRadius: 16, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, Gap: 5}, row(eye(), box(S{Width: c.Pt(4)}), eye()), box(S{Width: c.Pt(13), Height: c.Pt(6), Borders: c.Edges{Bottom: 3}, BorderColor: ink, CornerRadius: 5}))
	}
	pad := func() N { return box(S{Width: c.Pt(8), Height: c.Pt(5), Background: gold, CornerRadius: 1}) }
	side := func() N { return box(S{Gap: 1}, pad(), pad(), pad()) }
	return box(S{Direction: c.Row, Gap: 1, Background: c.RGB(0xAB803B), Padding: c.All(2), CornerRadius: 5, AlignSelf: c.AlignCenter}, side(), box(S{Width: c.Pt(9), Background: gold, CornerRadius: 3}), side())
}
func (a *App) cardByID(id string) b.Item {
	for _, it := range a.data.Cards {
		if it.ID == id {
			return it
		}
	}
	return b.Item{}
}
func (a *App) current() b.Item { return a.cardByID(a.card) }
func (a *App) item() b.Item {
	for _, it := range a.data.Items {
		if it.ID == a.selected {
			return it
		}
	}
	return b.Item{}
}
func (a *App) separator() N { return box(S{Height: c.Pt(1), Background: a.line}) }
func (a *App) dropdown(id, label string, options []ui.Option[string], value string, change func(string)) N {
	return ui.Select[string]{TestID: id, Label: a.t(label), Placeholder: a.t(label), Options: options, Value: func() string { return value }, OnChange: change, Disabled: func() bool { return a.busy }, Placement: c.PlaceBottom, Searchable: len(options) > 10, SearchPlaceholder: a.t(label), Empty: a.t("none"), Style: S{Width: c.Pct(100), Height: c.Pt(34), FontSize: 13, FontFamily: a.font, Background: a.paper, BorderColor: a.line, CornerRadius: a.input}, PopupStyle: S{MinWidth: c.Pt(200), MaxHeight: c.Pt(300), FontFamily: a.font}}
}
func (a *App) restoreButton() N {
	return ui.Tooltip{Text: a.t("msg_rec_title"), Trigger: ui.Press{Label: a.t("msg_rec_title"), TestID: "restore-card", Disabled: func() bool { return a.busy }, OnPress: a.pickRestore, Style: S{Width: c.Pt(a.height), Height: c.Pt(a.height), Background: a.paper, BorderColor: a.line, BorderWidth: 1, CornerRadius: a.control, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter}, Children: []N{glyph(lucide.ArchiveRestore, 18, a.ink)}}}
}
func (a *App) workspacePadding() c.Points {
	if a.compact {
		return 10
	}
	return 20
}
func (a *App) workspace(title string, nodes ...N) N {
	return box(S{FlexGrow: 1, FlexBasis: c.Pt(0), Padding: c.Symmetric(14, a.workspacePadding()), Gap: 12}, append([]N{a.toolbar(title)}, nodes...)...)
}
func (a *App) home() N {
	vp := a.viewPage()
	counts := map[string]int{}
	for _, it := range a.data.Items {
		if it.Kind == "cert" {
			counts[it.Card]++
		}
	}
	count := grow(a.note(fmt.Sprintf("%s  ·  %d", a.t("cards"), len(a.data.Cards))))
	header := row(count, a.button("inspect-tsb", "TSB · "+a.t("details"), "", a.pickRestore), a.primary("b_add", func() { a.navigate("create") }))
	if !a.NativeOnly {
		header = row(count, a.restoreButton(), a.primary("b_add", func() { a.navigate("create") }))
	}
	var cards []N
	for _, card := range a.data.Cards {
		badge := box(S{Width: c.Pt(76), Height: c.Pt(50), Padding: c.All(10), CornerRadius: 9, JustifyContent: c.JustifyCenter, Gradients: []c.Gradient{c.LinearGradient(125, a.active, a.accent)}}, chip(false))
		identity := row(badge, grow(a.text(card.Name, 17, a.ink), a.note("#"+card.Summary+"    "+card.Fields["card_uuid"])))
		open := a.button("certs-"+card.Summary, fmt.Sprintf("%s  (%d)", a.t("viewCerts"), counts[card.ID]), "active", func() { a.openList("certificates", "card:"+card.ID) })
		selected := vp == "manage" && a.card == card.ID
		show := func() {
			a.card = card.ID
			a.positions["card-detail"] = c.Point{}
			a.navigate("manage")
		}
		details := ui.Press{TestID: "manage-" + card.Summary, Label: a.t("card_info") + " · " + card.Name, Selected: func() bool { return selected }, Disabled: func() bool { return a.busy }, OnPress: show, Children: []N{row(grow(identity), glyph(lucide.ChevronRight, 16, a.sub))}}
		var line N = row(grow(details), open)
		if a.narrow || vp == "manage" {
			line = box(S{Gap: 12}, details, wrap(open))
		}
		body := []N{line}
		if status := card.Fields["sc_status"]; status != "" {
			body = append(body, a.separator(), row(glyph(lucide.Cpu, 16, a.sub), grow(a.note(status))))
		}
		style := a.surface()
		style.Padding = c.All(16)
		style.Gap = 12
		if selected {
			style.Background = a.soft
			style.BorderColor = a.accent
		}
		cards = append(cards, box(style, body...))
	}
	if len(cards) == 0 && !a.busy {
		empty := []N{chip(true), a.title("empty")}
		if !a.NativeOnly {
			empty = append(empty, a.note("guide"))
		}
		cards = append(cards, box(S{AlignItems: c.AlignCenter, Padding: c.All(32), Gap: 14}, empty...))
	}
	list := c.View{TestID: "card-list-pane", Style: S{FlexGrow: 1, FlexBasis: c.Pt(0), MinWidth: c.Pt(0), Gap: 6}, Children: []N{header, a.scroll("card-list", cards...)}}
	if vp == "manage" {
		return a.workspace("more", a.withDetails(list, "card_info", lucide.CreditCard, a.cardDetails()))
	}
	return a.workspace("more", list)
}

func (a *App) textWidth(value string, size c.Points, weight c.FontWeight) float32 {
	var widest float32
	for _, line := range strings.Split(value, "\n") {
		widest = max(widest, a.cx.MeasureText(line, c.Font{Family: a.font, Size: size, Weight: weight}).Width)
	}
	return widest
}

var certDetailGroups = []struct{ title, keys string }{
	{"cert_user", "user_name user_on_t user_ou_t user_code user_area user_city uid_serial subject_alt_names"},
	{"cert_last", "last_name last_on_t last_ou_t last_code last_area last_city authority_access crl_distribution"},
	{"details", "cert_open cert_stop is_expired is_ca_cert cert_sign cert_type cert_guid cert_uuid"},
	{"key_usages", "key_usages sub_usages cer_policy key_identy sub_identy"},
	{"SHA-256 / SHA-1", "fingerprint_sha256 cert_sha1"},
}

func (a *App) certFieldLabel(key string) string {
	switch key {
	case "fingerprint_sha256":
		return "SHA-256"
	case "cert_sha1":
		return "SHA-1"
	}
	return a.t(key)
}
func (a *App) certDetailWidth(minWidth c.Points) c.Points {
	it := a.item()
	labelWidth := float32(96)
	valueWidth := float32(0)
	for _, group := range certDetailGroups {
		for _, key := range strings.Fields(group.keys) {
			v := it.Fields[key]
			if v == "" {
				continue
			}
			labelWidth = max(labelWidth, a.textWidth(a.certFieldLabel(key), 13, c.FontWeightNormal))
			valueWidth = max(valueWidth, a.textWidth(v, 13, c.FontWeightNormal))
		}
	}
	labelWidth = min(labelWidth, 170)
	headerWidth := float32(36) + a.textWidth(it.Name, 18, c.FontWeightBold)
	contentWidth := max(labelWidth+8+valueWidth, headerWidth, 330)
	return c.Points(min(max(contentWidth+26+8+18, float32(minWidth)), 570))
}
func (a *App) cardDetailWidth(minWidth c.Points) c.Points {
	card := a.current()
	labelWidth := float32(0)
	for _, key := range strings.Fields("card_list card_uuid card_path sc_status sc_length") {
		if card.Fields[key] != "" {
			labelWidth = max(labelWidth, a.textWidth(a.t(key), 13, c.FontWeightNormal))
		}
	}
	var valueWidth float32
	for _, key := range strings.Fields("card_list card_uuid card_path sc_status sc_length") {
		valueWidth = max(valueWidth, a.textWidth(card.Fields[key], 14, c.FontWeightNormal))
	}
	nameWidth := a.textWidth(card.Name, 16, c.FontWeightSemibold)
	// 卡面图标 76 + 间距 10；字段行：标签 + 间距 8 + 值 + 间距 8 + 复制按钮 30。
	header := float32(86) + nameWidth
	row := labelWidth + 8 + valueWidth + 8 + 30
	width := max(float32(minWidth), header, row) + 26 + 8 + 18
	return c.Points(min(width, 680))
}
func (a *App) detailsFit(required c.Points) (c.Points, bool) {
	available := c.Points(a.cx.Env().Window().Width) - a.railWidth() - 2*c.Points(a.workspacePadding()) - 24
	// 左侧至少留出 420，保留卡片本身和打开证书的按钮。
	room := min(required, available-420)
	if room < required {
		return min(max(available, 320), required), false
	}
	return required, true
}
func (a *App) panelText(key, label, value string, size int, weight c.FontWeight) N {
	return c.Text{TestID: "card-value-" + key, Content: value, Selectable: c.SelectableOn, MaxLines: 1,
		Style: S{FlexGrow: 1, FlexBasis: c.Pt(0), MinWidth: c.Pt(0), FontSize: c.Points(size), FontFamily: a.font, FontWeight: weight, Color: a.ink}}
}
func (a *App) withDetails(list N, title string, icon symbol, content N) N {
	style := a.surface()
	width := c.Points(364)
	if title == "card_info" {
		width = a.cardDetailWidth(width)
	} else if title == "cert_info" {
		width = a.certDetailWidth(480)
	}
	width, fit := a.detailsFit(width)
	a.detailsOverlay = !fit
	style.Width = c.Pt(width)
	style.FlexShrink = c.NoShrink
	style.MinHeight = c.Pt(0)
	style.Padding = c.Symmetric(10, 12)
	style.Gap = 8
	closeID := "back"
	if isFormPage(a.page) {
		closeID = "base-back"
	}
	close := ui.Button{TestID: closeID, Variant: ui.ButtonGhost, Label: a.t("msg_set_close"), Icon: lucide.X, Side: 30, IconSize: 17, Disabled: func() bool { return a.busy }, OnPress: a.back}
	head := row(glyph(icon, 18, a.active), grow(a.text(a.t(title), 16, a.ink)), close)
	panel := c.View{TestID: "right-" + title, Style: style, Children: []N{head, a.separator(), content}}
	line := S{FlexGrow: 1, FlexBasis: c.Pt(0), MinHeight: c.Pt(0), Direction: c.Row, Gap: 12, Position: c.Relative}
	if a.narrow || a.detailsOverlay {
		// 覆盖层移出排版流，左侧保持完整宽度；右侧只隐藏其后的一小块列表。
		panel.Style.Background = colors(a.name, a.cx.Dark()).paper
		panel.Style.CornerRadius = 0
		panel.Style.Borders = c.Edges{Left: 1}
		panel.Style.BorderColors = c.EdgeColors{Left: a.line}
		container := S{Position: c.Relative, FlexGrow: 1, FlexBasis: c.Pt(0), MinHeight: c.Pt(0)}
		panel.Style.Position = c.Absolute
		panel.Style.Top = c.Pt(0)
		panel.Style.Right = c.Pt(0)
		panel.Style.Height = c.Pct(100)
		return box(container, list, panel)
	}
	return box(line, list, panel)
}
func (a *App) copyIcon(key, label, value string) N {
	return ui.Button{TestID: "copy-" + key, Variant: ui.ButtonGhost, Icon: lucide.Copy, IconSize: 15, Side: 30, Label: a.t("copy") + " · " + label, OnPress: func() { a.copy(value) }}
}
func (a *App) cardDetails() N {
	card := a.current()
	nodes := []N{row(chip(false), a.panelText("name", a.t("card_info"), card.Name, 16, c.FontWeightSemibold))}
	labelWidth := float32(0)
	for _, key := range strings.Fields("card_list card_uuid card_path sc_status sc_length") {
		if card.Fields[key] != "" {
			labelWidth = max(labelWidth, a.textWidth(a.t(key), 13, c.FontWeightNormal))
		}
	}
	for _, key := range strings.Fields("card_list card_uuid card_path sc_status sc_length") {
		value := card.Fields[key]
		if value == "" {
			continue
		}
		label := c.View{Style: S{Width: c.Pt(c.Points(labelWidth + 4)), FlexShrink: c.NoShrink}, Children: []N{a.note(key)}}
		nodes = append(nodes, c.View{TestID: "card-" + key, Style: S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 8}, Children: []N{label, grow(a.cardValueNode(key, value)), a.copyIcon(key, a.t(key), value)}})
	}
	action := func(page, key string, icon symbol) N {
		ink, border, bg := a.ink, a.line, a.paper
		if page == "deleteCard" {
			ink = a.danger
			border = ui.Alpha(a.danger, .45)
			bg = ui.Alpha(a.danger, .06)
		}
		return ui.Press{TestID: page, Label: a.t(key), Disabled: func() bool { return a.busy }, OnPress: func() { a.navigate(page) }, Style: S{Direction: c.Row, Gap: 7, JustifyContent: c.JustifyCenter, AlignItems: c.AlignCenter, MinHeight: c.Pt(a.height), Padding: c.Symmetric(7, 8), BorderWidth: 1, BorderColor: border, Background: bg, CornerRadius: a.control}, Children: []N{glyph(icon, 16, ink), a.text(a.t(key), 13, ink)}}
	}
	if a.NativeOnly {
		nodes = append(nodes, a.separator(), row(grow(action("pin", "b_pin", lucide.KeyRound)), grow(action("puk", "b_puk", lucide.RotateCcwKey))), row(grow(action("deleteCard", "b_del", lucide.Trash))))
	} else {
		nodes = append(nodes, a.separator(), row(grow(action("pin", "b_pin", lucide.KeyRound)), grow(action("puk", "b_puk", lucide.RotateCcwKey))), row(grow(action("backup", "b_bak", lucide.Archive)), grow(action("deleteCard", "b_del", lucide.Trash))))
	}
	return a.scroll("card-detail", nodes...)
}

// 卡片操作的目标和证书列表的筛选范围互不影响。
func (a *App) openList(page, filter string) {
	if a.busy {
		return
	}
	if page == "certificate" {
		page = "certificates"
	}
	a.filter = filter
	a.selected = ""
	a.checked = map[string]bool{}
	a.positions["items"] = c.Point{}
	a.navigate(page)
}
func (a *App) selectItem(id string) {
	a.selected = id
	a.positions["detail"] = c.Point{}
	if (a.page == "certificates" || a.page == "certificate") && id != "" {
		a.checked = map[string]bool{}
		a.navigate("certificate")
		return
	}
	a.repaint()
}
func (a *App) visible() []b.Item {
	var list []b.Item
	fidoPage := a.viewPage() == "fido"
	for _, it := range a.data.Items {
		if fidoPage != (it.Kind == "fido") {
			continue
		}
		switch a.filter {
		case "all":
		case "other":
			if a.cardByID(it.Card).ID != "" {
				continue
			}
		default:
			if a.filter != "card:"+it.Card {
				continue
			}
		}
		list = append(list, it)
	}
	return list
}
func (a *App) step(n int) {
	if a.page != "fido" || a.busy {
		return
	}
	list := a.visible()
	i := -1
	for j, x := range list {
		if x.ID == a.selected {
			i = j
			break
		}
	}
	if i+n >= 0 && i+n < len(list) {
		a.selectItem(list[i+n].ID)
	}
}
func (a *App) itemRow(i int, it b.Item) N {
	bg, ink := a.paper, a.sub
	if a.selected == it.ID {
		bg, ink = a.soft, a.active
	}
	pic := lucide.KeyRound
	if it.Kind == "cert" {
		pic = lucide.FileBadge
	}
	meta := strings.TrimSpace(it.Summary + "   " + it.Expiry)
	if it.Registered {
		meta += "   SSH"
	}
	if it.Kind == "key" {
		meta += "   " + a.t("msg_no_cert")
	}
	if a.filter == "all" && it.Card != "" {
		meta = it.Card + "   ·   " + meta
	}
	entry := ui.Press{Label: it.Name, TestID: fmt.Sprintf("item-%d", i), Disabled: func() bool { return a.busy }, OnPress: func() { a.selectItem(it.ID) }, Style: S{FlexGrow: 1, FlexBasis: c.Pt(0), Padding: c.Symmetric(14, 0)}, Children: []N{row(glyph(pic, 22, ink), grow(a.text(it.Name, 16, a.ink), a.note(meta)), glyph(lucide.ChevronRight, 16, ink))}}
	parts := []N{entry}
	canMark := true
	for _, other := range a.data.Items {
		if a.checked[other.ID] && it.Card != other.Card {
			canMark = false
			break
		}
	}
	if a.viewPage() == "certificates" && it.Kind == "cert" && canMark {
		mark := lucide.Square
		if a.checked[it.ID] {
			mark = lucide.SquareCheck
		}
		parts = append(parts, ui.Press{TestID: fmt.Sprintf("mark-%d", i), Label: "SSH · " + it.Name, Tooltip: a.note("SSH"), Selected: func() bool { return a.checked[it.ID] }, Disabled: func() bool { return a.busy }, Style: S{Padding: c.All(8)}, Children: []N{glyph(mark, 18, ink)}, OnPress: func() {
			if a.checked[it.ID] {
				delete(a.checked, it.ID)
			} else {
				a.checked[it.ID] = true
			}
			a.repaint()
		}})
	}
	return box(S{Padding: c.Symmetric(0, 16), Background: bg, Borders: c.Edges{Bottom: 1}, BorderColors: c.EdgeColors{Bottom: a.line}}, row(parts...))
}
func (a *App) certificatesPage() N {
	vp := a.viewPage()
	fido := vp == "fido"
	title := "navCerts"
	if fido {
		title = "navPasskeys"
	}
	list := a.visible()
	cards := []ui.Option[string]{{Value: "all", Label: a.t("allCards"), TestID: "all-cards"}}
	for _, it := range a.data.Cards {
		cards = append(cards, ui.Option[string]{Value: "card:" + it.ID, Label: it.Name + "   #" + it.Summary, TestID: "card-" + it.Summary})
	}
	if !fido {
		cards = append(cards, ui.Option[string]{Value: "other", Label: a.t("other"), TestID: "other"})
	}
	filter := row(glyph(lucide.CreditCard, 18, a.sub), grow(a.dropdown("cards", "cards", cards, a.filter, func(v string) { a.openList(a.page, v) })))
	var rows []N
	var options []ui.Option[string]
	for i, it := range list {
		rows = append(rows, a.itemRow(i, it))
		if it.Kind == "cert" {
			label := it.Name + "   " + it.Expiry
			if a.filter == "all" {
				label += "   " + it.Card
			}
			options = append(options, ui.Option[string]{Label: label, Value: it.ID, TestID: fmt.Sprintf("credential-%d", i)})
		}
	}
	if len(options) > 0 {
		picker := row(glyph(lucide.FileBadge, 18, a.sub), grow(a.dropdown("certificates", "msg_hint_cert", options, a.selected, a.selectItem)))
		if a.narrow || vp == "certificate" {
			filter = box(S{Gap: 10}, filter, picker)
		} else {
			filter = row(grow(filter), grow(picker))
		}
	}
	if len(rows) == 0 && !a.busy {
		msg := "none"
		if fido {
			msg = "msg_fido_none"
		}
		rows = append(rows, box(S{Padding: c.All(28), AlignItems: c.AlignCenter}, a.note(msg)))
	}
	var actions N
	switch {
	case fido:
		actions = a.btn("msg_set_fido", func() { a.section("fido") })
	case len(a.checked) > 0:
		actions = wrap(a.sshButtons(), a.btn("msg_cancel", func() { a.checked = map[string]bool{}; a.repaint() }))
	default:
		actions = wrap(a.btn("b_csr", func() { a.navigate("csr") }), a.primary("msg_import", func() { a.navigate("import") }))
	}
	if isFormPage(a.page) {
		actions = nil
	}
	frame := a.surface()
	frame.FlexGrow = 1
	frame.FlexBasis = c.Pt(0)
	body := []N{box(S{Padding: c.All(14)}, filter), a.separator(), c.Scroll{ContentOffset: a.positions["items"], OnScroll: func(e c.ScrollEvent) { a.positions["items"] = e.Offset }, Style: S{FlexGrow: 1, FlexBasis: c.Pt(0)}, Children: rows}}
	if actions != nil {
		body = append(body, a.separator(), box(S{Padding: c.All(12), AlignItems: c.AlignEnd}, actions))
	}
	center := box(frame, body...)
	if fido && a.selected != "" {
		if a.narrow {
			return a.workspace(title, a.passkeyDetail())
		}
		return a.workspace(title, box(S{FlexGrow: 1, FlexBasis: c.Pt(0), Direction: c.Row, Gap: 12}, center, box(S{Width: c.Pt(310)}, a.passkeyDetail())))
	}
	if vp == "certificate" {
		return a.workspace(title, a.withDetails(center, "cert_info", lucide.ShieldCheck, a.certificateDetails()))
	}
	return a.workspace(title, center)
}
func (a *App) certificateDetails() N {
	it := a.item()
	labelWidth := float32(96)
	for _, group := range certDetailGroups {
		for _, k := range strings.Fields(group.keys) {
			if it.Fields[k] != "" {
				labelWidth = max(labelWidth, a.textWidth(a.certFieldLabel(k), 13, c.FontWeightNormal))
			}
		}
	}
	labelWidth = min(labelWidth, 170)
	var tools []N
	if it.Kind == "cert" {
		tools = append(tools, a.button("b_sys", a.t("viewer"), "primary", func() { a.perform("view", V{}) }), a.btn("b_out", func() {
			a.save("certificate.crt", func(path string) { a.perform("export", V{"id": it.ID, "path": path}) })
		}))
	}
	owner := it.Card
	if owner == "" {
		owner = a.t("other")
	}
	header := row(glyph(lucide.FileBadge, 26, a.active), grow(a.text(it.Name, 18, a.ink), a.note(owner)))
	sections := []N{}
	group := func(title, keys string) {
		var rows []N
		for _, k := range strings.Fields(keys) {
			v := it.Fields[k]
			if v == "" {
				continue
			}
			label := a.certFieldLabel(k)
			if k == "is_expired" || k == "is_ca_cert" {
				switch strings.ToLower(v) {
				case "true":
					v = "✓"
				case "false":
					v = "—"
				case "unknown":
					v = a.t("msg_na")
				}
			}
			var field N = c.View{Selectable: true, Style: S{Direction: c.Row, Gap: 8}, Children: []N{box(S{Width: c.Pt(c.Points(labelWidth + 4)), FlexShrink: c.NoShrink}, a.note(label)), grow(a.text(v, 13, a.ink))}}
			if k == "fingerprint_sha256" || k == "cert_sha1" || k == "cert_uuid" {
				field = row(grow(a.pair(label, v)), a.copyIcon(k, label, v))
			}
			rows = append(rows, field)
		}
		if len(rows) > 0 {
			sections = append(sections, a.separator(), a.text(a.t(title), 14, a.active), box(S{Gap: 8}, rows...))
		}
	}
	sections = append(sections, header)
	if len(tools) > 0 {
		sections = append(sections, wrap(tools...))
	}
	for _, g := range certDetailGroups {
		group(g.title, g.keys)
	}
	for _, k := range []string{"extensions", "public_key", "full_pem"} {
		if v := it.Fields[k]; v != "" {
			label := a.t(k)
			if k == "full_pem" {
				label = "PEM"
			}
			open := a.expandedFields[k]
			icon := lucide.ChevronDown
			if open {
				icon = lucide.ChevronUp
			}
			toggle := ui.Press{TestID: "expand-" + k, Label: label, Selected: func() bool { return open }, OnPress: func() { a.expandedFields[k] = !open; a.repaint() }, Style: S{Padding: c.Symmetric(6, 0)}, Children: []N{row(glyph(icon, 16, a.sub), grow(a.text(label, 14, a.active)))}}
			sections = append(sections, a.separator(), row(grow(toggle), a.copyIcon(k, label, v)))
			if open {
				sections = append(sections, c.View{Selectable: true, Children: []N{a.text(v, 13, a.ink)}})
			}
		}
	}
	if it.Kind == "cert" {
		sections = append(sections, a.separator(), a.sshButtons())
	}
	sections = append(sections, box(S{AlignItems: c.AlignEnd}, a.button("deleteItem", a.t("msg_remove"), "danger", func() { a.navigate("deleteItem") })))
	return a.scroll("detail", sections...)
}
func (a *App) passkeyDetail() N {
	it := a.item()
	nodes := []N{row(grow(a.text(it.Name, 16, a.ink)), a.btn("back", a.back))}
	for _, k := range strings.Fields("card rp rp_name user display created used counter id uuid") {
		key := "msg_fido_cred_" + k
		if v := it.Fields[key]; v != "" {
			nodes = append(nodes, a.pair(key, v))
		}
	}
	nodes = append(nodes, wrap(a.button("deleteItem", a.t("msg_fido_delete"), "danger", func() { a.navigate("deleteItem") }), a.button("clear", a.t("msg_fido_clear"), "danger", func() { a.navigate("clear") })))
	return a.scroll("detail", a.panel(nodes...))
}
func (a *App) sshButtons() N {
	vp := a.viewPage()
	var ids []string
	all := true
	for _, it := range a.visible() {
		if (vp == "certificate" && it.ID == a.selected) || (vp == "certificates" && a.checked[it.ID]) {
			ids = append(ids, it.ID)
			all = all && it.Registered
		}
	}
	action, key := "sshOn", "b_ssh_reg"
	if all {
		action, key = "sshOff", "b_ssh_unreg"
	}
	raw, _ := json.Marshal(ids)
	call := func(m string) {
		if len(ids) > 0 {
			a.perform(m, V{"id": ids[0], "selection": string(raw)})
		}
	}
	return wrap(a.button(key, fmt.Sprintf("%s (%d)", a.t(key), len(ids)), "", func() { call(action) }), a.btn("b_ssh_pub", func() { call("public") }))
}
