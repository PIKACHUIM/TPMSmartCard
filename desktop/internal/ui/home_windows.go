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
	cardView := a.viewMode() == viewCards
	counts := map[string]int{}
	for _, it := range a.data.Items {
		if it.Kind == "cert" {
			counts[it.Card]++
		}
	}
	count := row(glyph(lucide.CreditCard, 18, a.sub), a.note(fmt.Sprintf("%s  ·  %d", a.t("cards"), len(a.data.Cards))))
	header := a.toolbarPanel(count, a.button("restore-card", a.t("b_rec"), "", a.pickRestore), a.primary("b_add", func() { a.navigate("create") }), a.viewToggle())
	buildCard := func(card b.Item, width c.Points) N {
		selected := vp == "manage" && a.card == card.ID
		ink := a.sub
		if selected {
			ink = a.active
		}
		// 浅线条卡片图标，与证书列表的线条图标保持一致。
		icon := box(S{Width: c.Pt(34), Height: c.Pt(34), CornerRadius: min(a.radius, 9), Background: a.muted, BorderWidth: 1, BorderColor: a.line, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter},
			glyph(lucide.CreditCard, 18, ink))
		identity := row(icon, grow(a.text(card.Name, 16, a.ink), a.note("#"+card.Summary)))
		open := a.button("certs-"+card.Summary, fmt.Sprintf("%s  (%d)", a.t("viewCerts"), counts[card.ID]), "active", func() { a.openList("certificates", "card:"+card.ID) })
		show := func() {
			a.card = card.ID
			a.positions["card-detail"] = c.Point{}
			a.navigate("manage")
		}
		details := ui.Press{TestID: "manage-" + card.Summary, Label: a.t("card_info") + " · " + card.Name, Selected: func() bool { return selected }, Disabled: func() bool { return a.busy }, OnPress: show, Children: []N{row(grow(identity), glyph(lucide.ChevronRight, 16, a.sub))}}
		var line N = row(grow(details), open)
		if a.narrow || vp == "manage" || (width > 0 && width < 380) {
			line = box(S{Gap: 10}, details, wrap(open))
		}
		body := []N{line}
		var facts []N
		if status := card.Fields["sc_status"]; status != "" {
			for _, item := range a.cardStatusBadges(status) {
				facts = append(facts, a.statusChip(item, ""))
			}
		}
		facts = append(facts, a.infoChip(lucide.FileBadge, fmt.Sprintf("%s %d", a.t("card_certs"), counts[card.ID])))
		facts = append(facts, a.infoChip(lucide.KeyRound, fmt.Sprintf("%s %d", a.t("card_fido"), a.fidoCountForCard(card))))
		body = append(body, wrap(facts...))
		// 卡片编号 / 实例路径 / 密码规则：紧凑的可复制标签，放在卡片上部。
		var info []N
		addInfo := func(key, label, value string) {
			value = strings.TrimSpace(value)
			if value == "" {
				return
			}
			copyKey := "cardlist-" + card.Summary + "-" + key
			testID := "card-copy-" + card.Summary + "-" + key
			info = append(info, a.copyChip(testID, copyKey, a.t(label), value, nil, a.muted))
		}
		addInfo("card_uuid", "card_uuid", card.Fields["card_uuid"])
		addInfo("card_path", "card_path", card.Fields["card_path"])
		if raw := strings.TrimSpace(card.Fields["sc_length"]); raw != "" {
			info = append(info, a.copyChip("card-copy-"+card.Summary+"-sc_length", "cardlist-"+card.Summary+"-sc_length", a.t("sc_length"), a.pinRuleText(raw), nil, a.muted))
		}
		if len(info) > 0 {
			body = append(body, wrap(info...))
		}
		style := a.surface()
		style.Gap = 8
		if width > 0 {
			style.Width = c.Pt(width)
			style.Padding = c.All(12)
		} else {
			// 列表视图：全宽紧凑行，不再限制为 600px 小卡片。
			style.Padding = c.Symmetric(10, 16)
		}
		if selected {
			style.Background = a.soft
			style.BorderColor = a.accent
		}
		return c.View{TestID: "card-item-" + card.Summary, Style: style, Children: body}
	}
	var cards []N
	if len(a.data.Cards) == 0 && !a.busy {
		empty := []N{chip(true), a.title("empty")}
		if !a.NativeOnly {
			empty = append(empty, a.note("guide"))
		}
		cards = append(cards, box(S{AlignItems: c.AlignCenter, Padding: c.All(32), Gap: 14}, empty...))
	} else if cardView {
		avail := a.pageWidth()
		if vp == "manage" {
			if w, fit := a.detailsFit(a.cardDetailWidth(364)); fit {
				avail -= w + 12
			}
		}
		avail = max(avail, c.Points(260))
		cards = append(cards, a.grid(avail, len(a.data.Cards), func(i int, width c.Points) N {
			return buildCard(a.data.Cards[i], width)
		}))
	} else {
		for _, card := range a.data.Cards {
			cards = append(cards, buildCard(card, 0))
		}
	}
	list := a.listPanel(false, "card-list", box(S{Gap: 14}, cards...))
	listPane := a.pageBodyAs("card-list-pane", header, list)
	if vp == "manage" {
		return a.workspace("more", a.withDetails(listPane, "card_info", lucide.CreditCard, a.cardDetails()))
	}
	return a.workspace("more", listPane)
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
	{"details", "cert_open cert_stop is_expired is_ca_cert cert_sign cert_type cert_sig_alg cert_digest_alg cert_pub_alg cert_pub_bits cert_guid cert_uuid"},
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
	nameWidth := a.textWidth(card.Name, 17, c.FontWeightSemibold)
	// 头部：卡面图标 76 + 间距 10 + 名称 + 间距 + 名称复制按钮 30 + 内边距 24。
	header := 76 + 10 + nameWidth + 8 + 30 + 24
	// 字段行：分组内边距 22 + 标签 + 间距 8 + 值 + 间距 8 + 复制按钮 30。
	row := 22 + labelWidth + 8 + valueWidth + 8 + 30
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
	icon := lucide.Copy
	if a.copiedField == key {
		icon = lucide.Check
	}
	return ui.Button{TestID: "copy-" + key, Variant: ui.ButtonGhost, Icon: icon, IconSize: 15, Side: 30, Label: a.t("copy") + " · " + label, OnPress: func() { a.copyField(key, value) }}
}
func (a *App) copyAllButton(id, label string, value func() string) N {
	return ui.Press{TestID: id, Label: label, Disabled: func() bool { return a.busy }, OnPress: func() { a.copyField(id, value()) },
		Style:    S{Direction: c.Row, Gap: 6, AlignItems: c.AlignCenter, Padding: c.Symmetric(5, 10), BorderWidth: 1, BorderColor: a.line, Background: a.paper, CornerRadius: a.control},
		Children: []N{glyph(lucide.Copy, 13, a.sub), a.text(label, 13, a.sub)}}
}
func (a *App) detailSection(pic symbol, title string, children ...N) N {
	head := []N{}
	if pic != nil {
		head = append(head, glyph(pic, 15, a.active))
	}
	head = append(head, c.Text{Content: title, Style: S{FontFamily: a.font, FontSize: 13, FontWeight: c.FontWeightSemibold, Color: a.active}})
	nodes := append([]N{row(head...)}, children...)
	return box(S{Background: a.muted, BorderWidth: 1, BorderColor: a.line, CornerRadius: min(a.radius, 10), Padding: c.All(11), Gap: 9}, nodes...)
}
func (a *App) detailField(testID, copyKey, label string, labelWidth c.Points, valueNode N, copyText string, top bool) N {
	align := c.AlignCenter
	if top {
		align = c.AlignStart
	}
	return c.View{TestID: testID, Style: S{Direction: c.Row, AlignItems: align, Gap: 8}, Children: []N{
		c.View{Style: S{Width: c.Pt(labelWidth), FlexShrink: c.NoShrink}, Children: []N{a.note(label)}},
		grow(valueNode),
		a.copyIcon(copyKey, label, copyText),
	}}
}
func (a *App) cardPlainText(card b.Item) string {
	var lines []string
	add := func(label, value string) {
		if strings.TrimSpace(value) != "" {
			lines = append(lines, label+": "+value)
		}
	}
	add(a.t("card_name"), card.Name)
	add(a.t("card_list"), card.Fields["card_list"])
	add(a.t("card_uuid"), card.Fields["card_uuid"])
	add(a.t("card_path"), card.Fields["card_path"])
	add(a.t("sc_status"), a.cardStatusText(card.Fields["sc_status"]))
	add(a.t("sc_length"), a.pinRuleText(card.Fields["sc_length"]))
	return strings.Join(lines, "\n")
}
func (a *App) cardDetails() N {
	card := a.current()
	labelWidth := float32(0)
	for _, key := range strings.Fields("card_list card_uuid card_path sc_status sc_length") {
		if card.Fields[key] != "" {
			labelWidth = max(labelWidth, a.textWidth(a.t(key), 13, c.FontWeightNormal))
		}
	}
	summary := card.Summary
	if summary == "" {
		summary = card.Fields["card_list"]
	}
	nameIcon := box(S{Width: c.Pt(34), Height: c.Pt(34), CornerRadius: min(a.radius, 9), Background: a.paper, BorderWidth: 1, BorderColor: a.line, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter},
		glyph(lucide.CreditCard, 18, a.active))
	nameRow := row(nameIcon, a.panelText("name", a.t("card_info"), card.Name, 17, c.FontWeightSemibold), a.copyIcon("name", a.t("card_name"), card.Name))
	header := box(S{Gap: 8, Padding: c.All(12), Background: a.soft, BorderWidth: 1, BorderColor: ui.Alpha(a.accent, .25), CornerRadius: min(a.radius, 10)},
		nameRow,
		row(grow(a.note("#"+summary)), a.copyAllButton("copy-all-card", a.t("copy_all"), func() string { return a.cardPlainText(card) })),
	)
	nodes := []N{header}
	copyText := func(key, value string) string {
		switch key {
		case "sc_status":
			return a.cardStatusText(value)
		case "sc_length":
			return a.pinRuleText(value)
		}
		return value
	}
	field := func(key string) N {
		value := card.Fields[key]
		label := a.t(key)
		return a.detailField("card-"+key, key, label, c.Points(labelWidth+4), a.cardValueNode(key, value), copyText(key, value), key == "sc_length" || key == "sc_status")
	}
	var identity, security, instance []N
	for _, key := range []string{"card_list", "card_uuid"} {
		if card.Fields[key] != "" {
			identity = append(identity, field(key))
		}
	}
	for _, key := range []string{"sc_status", "sc_length"} {
		if card.Fields[key] != "" {
			security = append(security, field(key))
		}
	}
	if card.Fields["card_path"] != "" {
		instance = append(instance, field("card_path"))
	}
	if len(identity) > 0 {
		nodes = append(nodes, a.detailSection(lucide.CreditCard, a.t("card_section_identity"), identity...))
	}
	if len(security) > 0 {
		nodes = append(nodes, a.detailSection(lucide.ShieldCheck, a.t("card_section_security"), security...))
	}
	if len(instance) > 0 {
		nodes = append(nodes, a.detailSection(lucide.Route, a.t("card_section_instance"), instance...))
	}
	action := func(page, key string, icon symbol) N {
		ink, border, bg := a.ink, a.line, a.paper
		if page == "deleteCard" {
			ink = a.danger
			border = ui.Alpha(a.danger, .45)
			bg = ui.Alpha(a.danger, .06)
		}
		label := a.t(key)
		return ui.Press{TestID: page, Label: label, Disabled: func() bool { return a.busy }, OnPress: func() { a.navigate(page) },
			Style:    S{Direction: c.Row, Gap: 7, JustifyContent: c.JustifyCenter, AlignItems: c.AlignCenter, MinWidth: c.Pt(0), MinHeight: c.Pt(a.height), Padding: c.Symmetric(7, 8), BorderWidth: 1, BorderColor: border, Background: bg, CornerRadius: a.control},
			Children: []N{glyph(icon, 16, ink), c.Text{Content: label, MaxLines: 1, Style: S{FontFamily: a.font, FontSize: 13, Color: ink, FlexShrink: c.Shrink(1), MinWidth: c.Pt(0)}}}}
	}
	actions := []N{
		row(grow(action("pin", "b_pin", lucide.KeyRound)), grow(action("puk", "b_puk", lucide.RotateCcwKey))),
		row(grow(action("backup", "b_bak", lucide.Archive)), grow(action("deleteCard", "b_del", lucide.Trash))),
	}
	fidoCount := a.fidoCountForCard(card)
	fidoLabel := a.format("card_fido_count", fidoCount)
	if fidoCount == 0 {
		fidoLabel = a.t("card_fido_empty")
	}
	fidoInk, fidoBorder, fidoBg := a.danger, ui.Alpha(a.danger, .45), ui.Alpha(a.danger, .06)
	if fidoCount == 0 {
		fidoInk, fidoBorder, fidoBg = a.sub, a.line, a.muted
	}
	clearLabel := a.t("msg_fido_clear")
	clearBtn := ui.Press{TestID: "clearCard", Label: clearLabel, Disabled: func() bool { return a.busy || fidoCount == 0 },
		OnPress: func() {
			if fidoCount == 0 {
				return
			}
			a.navigate("clearCard")
		},
		Style:    S{Direction: c.Row, Gap: 7, JustifyContent: c.JustifyCenter, AlignItems: c.AlignCenter, MinWidth: c.Pt(0), MinHeight: c.Pt(a.height), Padding: c.Symmetric(7, 10), BorderWidth: 1, BorderColor: fidoBorder, Background: fidoBg, CornerRadius: a.control},
		Children: []N{glyph(lucide.Trash, 15, fidoInk), c.Text{Content: clearLabel, MaxLines: 1, Style: S{FontFamily: a.font, FontSize: 13, Color: fidoInk, FlexShrink: c.Shrink(1), MinWidth: c.Pt(0)}}}}
	fidoInfo := row(glyph(lucide.KeyRound, 15, a.sub), c.Text{TestID: "card-fido-count", Content: fidoLabel, Style: S{FontFamily: a.font, FontSize: 13, Color: a.sub, FlexShrink: c.Shrink(1)}})
	actions = append(actions, box(S{Direction: c.Row, Wrap: c.Wrap, AlignItems: c.AlignCenter, Gap: 8, JustifyContent: c.JustifyEnd},
		box(S{FlexGrow: 1, FlexBasis: c.Pt(110), MinWidth: c.Pt(0)}, fidoInfo), clearBtn))
	nodes = append(nodes, a.detailSection(lucide.Wrench, a.t("detail_actions"), actions...))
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
	if page == "fido" {
		a.loadFidoStatus()
		a.refreshFidoCredentials(true)
	}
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
func (a *App) itemMeta(it b.Item) string {
	meta := strings.TrimSpace(it.Summary + "   " + it.Expiry)
	if raw := strings.TrimSpace(it.Fields["key_usage_raw"]); raw != "" && strings.Contains(meta, raw) {
		if usage := strings.Join(a.keyUsageLabels(it), " · "); usage != "" {
			meta = strings.ReplaceAll(meta, raw, usage)
		}
	}
	if it.Registered {
		meta += "   SSH"
	}
	if it.Kind == "key" {
		meta += "   " + a.t("msg_no_cert")
	}
	if a.filter == "all" && it.Card != "" {
		meta = it.Card + "   ·   " + meta
	}
	return meta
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
	var entry N
	if it.Kind == "cert" {
		var title N = a.text(it.Name, 16, a.ink)
		if badge := a.copyableExpiry(it, "item-expiry-"+it.ID, fmt.Sprintf("list-expiry-%d-%s", i, it.ID)); badge != nil {
			title = row(grow(a.text(it.Name, 16, a.ink)), badge)
		}
		header := ui.Press{Label: it.Name, TestID: fmt.Sprintf("item-%d", i), Disabled: func() bool { return a.busy }, OnPress: func() { a.selectItem(it.ID) }, Style: S{Padding: c.Symmetric(8, 0)}, Children: []N{row(glyph(pic, 22, ink), grow(title), glyph(lucide.ChevronRight, 16, a.sub))}}
		chips := a.certInfoChips(it, fmt.Sprintf("cert-list-%d", i), a.muted)
		if a.filter == "all" && it.Card != "" {
			chips = append([]N{a.copyChip(fmt.Sprintf("cert-list-%d-card", i), fmt.Sprintf("cert-list-%d-card", i), "", it.Card, lucide.CreditCard, a.muted)}, chips...)
		}
		children := []N{header}
		if len(chips) > 0 {
			children = append(children, wrap(chips...))
		}
		entry = box(S{FlexGrow: 1, FlexBasis: c.Pt(0), MinWidth: c.Pt(0), Gap: 4, Padding: c.Symmetric(10, 0)}, children...)
	} else {
		meta := a.itemMeta(it)
		entry = ui.Press{Label: it.Name, TestID: fmt.Sprintf("item-%d", i), Disabled: func() bool { return a.busy }, OnPress: func() { a.selectItem(it.ID) }, Style: S{FlexGrow: 1, FlexBasis: c.Pt(0), Padding: c.Symmetric(14, 0)}, Children: []N{row(glyph(pic, 22, ink), grow(a.text(it.Name, 16, a.ink), a.note(meta)), glyph(lucide.ChevronRight, 16, ink))}}
	}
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
func (a *App) itemCard(i int, it b.Item, width c.Points) N {
	bg, ink := a.paper, a.sub
	if a.selected == it.ID {
		bg, ink = a.soft, a.active
	}
	pic := lucide.KeyRound
	if it.Kind == "cert" {
		pic = lucide.FileBadge
	}
	var children []N
	if it.Kind == "cert" {
		var title N = a.text(it.Name, 16, a.ink)
		if badge := a.copyableExpiry(it, "item-expiry-"+it.ID, fmt.Sprintf("list-expiry-%d-%s", i, it.ID)); badge != nil {
			title = row(grow(a.text(it.Name, 16, a.ink)), badge)
		}
		header := ui.Press{Label: it.Name, TestID: fmt.Sprintf("item-%d", i), Disabled: func() bool { return a.busy }, OnPress: func() { a.selectItem(it.ID) }, Style: S{Padding: c.Symmetric(6, 0)}, Children: []N{row(glyph(pic, 22, ink), grow(title), glyph(lucide.ChevronRight, 16, a.sub))}}
		children = append(children, header)
		chips := a.certInfoChips(it, fmt.Sprintf("cert-list-%d", i), a.muted)
		if a.filter == "all" && it.Card != "" {
			chips = append([]N{a.copyChip(fmt.Sprintf("cert-list-%d-card", i), fmt.Sprintf("cert-list-%d-card", i), "", it.Card, lucide.CreditCard, a.muted)}, chips...)
		}
		if len(chips) > 0 {
			children = append(children, wrap(chips...))
		}
	} else {
		meta := a.itemMeta(it)
		header := ui.Press{Label: it.Name, TestID: fmt.Sprintf("item-%d", i), Disabled: func() bool { return a.busy }, OnPress: func() { a.selectItem(it.ID) }, Style: S{Padding: c.Symmetric(6, 0)}, Children: []N{row(glyph(pic, 22, ink), grow(a.text(it.Name, 16, a.ink), a.note(meta)), glyph(lucide.ChevronRight, 16, ink))}}
		children = append(children, header)
	}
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
		markButton := ui.Press{TestID: fmt.Sprintf("mark-%d", i), Label: "SSH · " + it.Name, Tooltip: a.note("SSH"), Selected: func() bool { return a.checked[it.ID] }, Disabled: func() bool { return a.busy }, Style: S{Padding: c.All(6)}, Children: []N{glyph(mark, 18, ink)}, OnPress: func() {
			if a.checked[it.ID] {
				delete(a.checked, it.ID)
			} else {
				a.checked[it.ID] = true
			}
			a.repaint()
		}}
		children = append(children, box(S{AlignItems: c.AlignEnd}, markButton))
	}
	style := a.surface()
	style.Width = c.Pt(width)
	style.Padding = c.All(12)
	style.Gap = 8
	style.Background = bg
	if a.selected == it.ID {
		style.BorderColor = a.accent
	}
	return c.View{TestID: fmt.Sprintf("item-card-%d", i), Style: style, Children: children}
}
func (a *App) certificatesPage() N {
	vp := a.viewPage()
	fido := vp == "fido"
	cardView := a.viewMode() == viewCards
	title := "navCerts"
	if fido {
		title = "navPasskeys"
	}
	list := a.visible()
	cards := a.cardOptions(!fido)
	selector := a.cardSelector(cards, a.filter, func(v string) { a.openList(a.page, v) }, 300)
	var content N
	if len(list) == 0 && !a.busy {
		msg := "none"
		if fido {
			msg = "msg_fido_none"
		}
		content = box(S{Padding: c.All(28), AlignItems: c.AlignCenter}, a.note(msg))
	} else if cardView {
		avail := a.pageWidth()
		if vp == "certificate" {
			if w, fit := a.detailsFit(a.certDetailWidth(480)); fit {
				avail -= w + 12
			}
		} else if fido && a.selected != "" && !a.narrow {
			avail -= 310 + 12
		}
		avail = max(avail, c.Points(260))
		content = a.grid(avail, len(list), func(i int, width c.Points) N {
			return a.itemCard(i, list[i], width)
		})
	} else {
		rows := make([]N, 0, len(list))
		for i, it := range list {
			rows = append(rows, a.itemRow(i, it))
		}
		content = box(S{}, rows...)
	}
	var toolbar N
	switch {
	case fido:
		toolbar = a.toolbarPanel(selector, a.fidoStatusBadge(), a.btn("msg_set_fido", func() { a.section("fido") }), a.viewToggle())
	case len(a.checked) > 0:
		toolbar = a.toolbarPanel(selector, a.sshButtons(), a.btn("msg_cancel", func() { a.checked = map[string]bool{}; a.repaint() }), a.viewToggle())
	case isFormPage(a.page):
		toolbar = a.toolbarPanel(selector, a.viewToggle())
	default:
		toolbar = a.toolbarPanel(selector, a.btn("b_csr", func() { a.navigate("csr") }), a.primary("msg_import", func() { a.navigate("import") }), a.viewToggle())
	}
	listPanel := a.listPanel(!cardView, "items", content)
	center := a.pageBody(toolbar, listPanel)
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
func certGroupIcon(title string) symbol {
	switch title {
	case "cert_user":
		return lucide.User
	case "cert_last":
		return lucide.Building
	case "key_usages":
		return lucide.KeyRound
	case "SHA-256 / SHA-1":
		return lucide.FingerprintPattern
	}
	return lucide.Info
}
func (a *App) certFieldValue(key, value string) string {
	if key == "is_expired" || key == "is_ca_cert" {
		switch strings.ToLower(value) {
		case "true":
			return "✓"
		case "false":
			return "—"
		case "unknown":
			return a.t("msg_na")
		}
	}
	return value
}
func (a *App) certFieldDisplay(it b.Item, key string) string {
	raw := it.Fields[key]
	if key == "key_usages" && raw == "" {
		raw = it.Fields["key_usage_raw"]
	}
	if raw == "" {
		return ""
	}
	switch key {
	case "key_usages":
		if labels := a.keyUsageLabels(it); len(labels) > 0 {
			return strings.Join(labels, " · ")
		}
	case "sub_usages":
		if labels := a.extUsageLabels(it); len(labels) > 0 {
			return strings.Join(labels, " · ")
		}
	}
	return a.certFieldValue(key, raw)
}
func (a *App) certPlainText(it b.Item) string {
	var out strings.Builder
	if it.Name != "" {
		fmt.Fprintf(&out, "%s: %s\n", a.t("cert_name"), it.Name)
	}
	if it.Card != "" {
		fmt.Fprintf(&out, "%s: %s\n", a.t("cards"), it.Card)
	}
	for _, g := range certDetailGroups {
		var rows []string
		for _, k := range strings.Fields(g.keys) {
			v := it.Fields[k]
			if v == "" {
				continue
			}
			rows = append(rows, a.certFieldLabel(k)+": "+a.certFieldDisplay(it, k))
		}
		if len(rows) > 0 {
			fmt.Fprintf(&out, "\n[%s]\n%s\n", a.t(g.title), strings.Join(rows, "\n"))
		}
	}
	for _, k := range []string{"extensions", "public_key", "full_pem"} {
		if v := it.Fields[k]; v != "" {
			label := a.t(k)
			if k == "full_pem" {
				label = "PEM"
			}
			fmt.Fprintf(&out, "\n[%s]\n%s\n", label, v)
		}
	}
	return strings.TrimSpace(out.String())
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
	tools = append(tools, a.copyAllButton("copy-all-cert", a.t("copy_all"), func() string { return a.certPlainText(it) }))
	owner := it.Card
	if owner == "" {
		owner = a.t("other")
	}
	subtitle := []N{a.note(owner)}
	if badge := a.copyableExpiry(it, "cert-detail-expiry", "detail-expiry-"+it.ID); badge != nil {
		subtitle = append(subtitle, badge)
	}
	headerBody := []N{
		row(grow(a.text(it.Name, 18, a.ink)), a.copyIcon("name", a.t("cert_name"), it.Name)),
		wrap(subtitle...),
	}
	if chips := a.certInfoChips(it, "cert-detail", a.paper); len(chips) > 0 {
		headerBody = append(headerBody, wrap(chips...))
	}
	header := box(S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 10, Padding: c.All(12), Background: a.soft, BorderWidth: 1, BorderColor: ui.Alpha(a.accent, .25), CornerRadius: min(a.radius, 10)},
		box(S{Width: c.Pt(40), Height: c.Pt(40), CornerRadius: min(a.radius, 9), Background: a.paper, BorderWidth: 1, BorderColor: a.line, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter}, glyph(lucide.FileBadge, 22, a.active)),
		grow(box(S{Gap: 4}, headerBody...)),
	)
	sections := []N{header}
	if len(tools) > 0 {
		sections = append(sections, wrap(tools...))
	}
	for _, g := range certDetailGroups {
		var rows []N
		for _, k := range strings.Fields(g.keys) {
			raw := it.Fields[k]
			if k == "key_usages" && raw == "" {
				raw = it.Fields["key_usage_raw"]
			}
			if raw == "" {
				continue
			}
			label := a.certFieldLabel(k)
			value := a.certFieldDisplay(it, k)
			valueNode := c.View{TestID: "cert-value-" + k, Selectable: true, Style: S{MinWidth: c.Pt(0)}, Children: []N{a.text(value, 13, a.ink)}}
			switch k {
			case "key_usages":
				if labels := a.keyUsageLabels(it); len(labels) > 0 {
					valueNode = c.View{TestID: "cert-value-" + k, Selectable: true, Style: S{MinWidth: c.Pt(0), Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 6}, Children: a.usageChips("detail-key-usage", labels, a.paper)}
				}
			case "sub_usages":
				if labels := a.extUsageLabels(it); len(labels) > 0 {
					valueNode = c.View{TestID: "cert-value-" + k, Selectable: true, Style: S{MinWidth: c.Pt(0), Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 6}, Children: a.usageChips("detail-sub-usage", labels, a.paper)}
				}
			}
			rows = append(rows, a.detailField("cert-"+k, k, label, c.Points(labelWidth+4), valueNode, value, true))
		}
		if len(rows) > 0 {
			sections = append(sections, a.detailSection(certGroupIcon(g.title), a.t(g.title), rows...))
		}
	}
	for _, k := range []string{"extensions", "public_key", "full_pem"} {
		v := it.Fields[k]
		if v == "" {
			continue
		}
		label := a.t(k)
		if k == "full_pem" {
			label = "PEM"
		}
		open := a.expandedFields[k]
		icon := lucide.ChevronDown
		if open {
			icon = lucide.ChevronUp
		}
		toggle := ui.Press{TestID: "expand-" + k, Label: label, Selected: func() bool { return open }, OnPress: func() { a.expandedFields[k] = !open; a.repaint() }, Style: S{Padding: c.Symmetric(4, 0)}, Children: []N{row(glyph(icon, 16, a.sub), grow(a.text(label, 14, a.active)))}}
		block := []N{row(grow(toggle), a.copyIcon(k, label, v))}
		if open {
			block = append(block, box(S{Background: a.bg, BorderWidth: 1, BorderColor: a.line, CornerRadius: min(a.radius, 8), Padding: c.All(10)}, c.View{Selectable: true, Children: []N{a.text(v, 13, a.ink)}}))
		}
		sections = append(sections, box(S{Background: a.muted, BorderWidth: 1, BorderColor: a.line, CornerRadius: min(a.radius, 10), Padding: c.All(10), Gap: 8}, block...))
	}
	var actions []N
	if it.Kind == "cert" {
		actions = append(actions, a.sshButtons())
	}
	actions = append(actions, box(S{AlignItems: c.AlignEnd}, a.button("deleteItem", a.t("msg_remove"), "danger", func() { a.navigate("deleteItem") })))
	sections = append(sections, a.detailSection(lucide.Wrench, a.t("detail_actions"), actions...))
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
	nodes = append(nodes, wrap(a.button("deleteItem", a.t("msg_fido_delete"), "danger", func() { a.navigate("deleteItem") })))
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
