package ui

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	b "tpmsmartcard/desktop/internal/backend"
)

// fidoPollInterval 是 FIDO 凭据页可见时的轻量轮询间隔（可在测试中调整）。
var fidoPollInterval = 2 * time.Second

func (a *App) serviceNotice() N {
	return a.panel(box(S{AlignItems: c.AlignCenter, Gap: 12, Padding: c.Symmetric(24, 16)},
		box(S{Padding: c.All(12), CornerRadius: min(a.radius, 12), Background: a.soft}, glyph(lucide.Terminal, 24, a.active)),
		a.text(a.t("serviceUnavailable"), 14, a.ink)))
}
func (a *App) loadFidoStatus() {
	if a.cx == nil || a.fidoLoading || a.Call == nil {
		return
	}
	a.fidoLoading = true
	go func() {
		r, err := a.Call("settings.fido", V{"action": "", "value": ""})
		a.cx.Post(func() {
			a.fidoLoading = false
			a.fidoLoaded = true
			if err != nil || r.Error != "" {
				a.fidoErr = r.Error
				if err != nil {
					a.fidoErr = err.Error()
				}
				if strings.TrimSpace(a.fidoErr) == "" {
					a.fidoErr = a.t("fail")
				}
				a.fidoState = nil
				a.repaint()
				return
			}
			a.fidoErr = ""
			a.fidoState = r.State
			a.repaint()
		})
	}()
}

// fidoPageActive 表示当前正展示 FIDO 凭据页（不含详情/确认等表单覆盖层）。
func (a *App) fidoPageActive() bool {
	if a.cx == nil || a.loading || a.viewPage() != "fido" || isFormPage(a.page) {
		return false
	}
	return a.restorePrompt == "" && !a.licenseOpen
}

// cardPageActive 表示当前正展示卡片管理/卡片列表页（不含详情表单）。
func (a *App) cardPageActive() bool {
	if a.cx == nil || a.loading || isFormPage(a.page) {
		return false
	}
	vp := a.viewPage()
	return vp == "" || vp == "manage"
}

// fidoActivated 在窗口重新激活/获得焦点时刷新 FIDO 状态与凭据列表；
// 卡片管理页也会同步刷新，以便凭据数量徽章更新。
func (a *App) fidoActivated() {
	if a.cx == nil || a.loading || a.busy {
		return
	}
	if a.fidoPageActive() {
		a.loadFidoStatus()
		a.refreshFidoCredentials(true)
		return
	}
	if a.cardPageActive() {
		a.refreshFidoCredentials(true)
	}
}

// fidoItemBelongsToCard 判断一条 FIDO 凭据是否属于指定卡片。
// 优先使用后端补充的卡片序列号 / GUID，名称匹配用于旧凭据库与测试数据。
func (a *App) fidoItemBelongsToCard(it, card b.Item) bool {
	if it.Kind != "fido" {
		return false
	}
	names := []string{it.Card, it.Fields["msg_fido_cred_card"]}
	cardNames := []string{card.ID, card.Name}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		for _, cn := range cardNames {
			if cn = strings.TrimSpace(cn); cn != "" && strings.EqualFold(n, cn) {
				return true
			}
		}
	}
	cardSerial := strings.ToLower(strings.TrimSpace(card.Fields["card_uuid"]))
	if serial := strings.ToLower(strings.TrimSpace(it.Fields["fido_card_serial"])); serial != "" && cardSerial != "" && serial == cardSerial {
		return true
	}
	cardGUID := strings.ToLower(strings.Trim(strings.TrimSpace(firstNonEmpty(card.Fields["card_guid"], card.Fields["card_uuid"])), "{}"))
	if guid := strings.ToLower(strings.Trim(strings.TrimSpace(it.Fields["fido_card_guid"]), "{}")); guid != "" && cardGUID != "" && guid == cardGUID {
		return true
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// fidoCountForCard 统计当前数据里属于某张卡片的 FIDO 凭据数量。
func (a *App) fidoCountForCard(card b.Item) int {
	count := 0
	for _, it := range a.data.Items {
		if a.fidoItemBelongsToCard(it, card) {
			count++
		}
	}
	return count
}

func fidoItemsEqual(a, b []b.Item) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Card != b[i].Card || a[i].Name != b[i].Name ||
			a[i].Summary != b[i].Summary || a[i].Kind != b[i].Kind || !maps.Equal(a[i].Fields, b[i].Fields) {
			return false
		}
	}
	return true
}

// applyFidoItems 只替换凭据列表中的 FIDO 项，保留筛选、视图模式和证书等其它数据；
// 列表未变化时返回 false，避免无谓重绘。
func (a *App) applyFidoItems(items []b.Item) bool {
	fresh := make([]b.Item, 0, len(items))
	for _, it := range items {
		if it.Kind == "fido" {
			fresh = append(fresh, it)
		}
	}
	var current []b.Item
	for _, it := range a.data.Items {
		if it.Kind == "fido" {
			current = append(current, it)
		}
	}
	if fidoItemsEqual(current, fresh) {
		return false
	}
	merged := make([]b.Item, 0, len(a.data.Items)+len(fresh))
	for _, it := range a.data.Items {
		if it.Kind != "fido" {
			merged = append(merged, it)
		}
	}
	a.data.Items = append(merged, fresh...)
	if a.selected != "" && a.item().ID == "" {
		a.selected = ""
	}
	return true
}

// refreshFidoCredentials 轻量拉取 FIDO 凭据列表（services 只读本地凭据库）。
// 浏览器/Windows 通过 fido-go 写入的新凭据由轮询或窗口激活触发自动出现。
func (a *App) refreshFidoCredentials(force bool) {
	if a.cx == nil || a.Call == nil || a.fidoRefreshLoading {
		return
	}
	if !force && (a.busy || !a.fidoPageActive()) {
		return
	}
	a.fidoRefreshLoading = true
	go func() {
		r, err := a.Call("services", nil)
		a.cx.Post(func() {
			a.fidoRefreshLoading = false
			if err != nil || r.Error != "" {
				return
			}
			if a.applyFidoItems(r.Items) {
				a.repaint()
			}
		})
	}()
}

type fidoEnvInfo struct {
	key, kind, detail string
}

func (a *App) fidoEnvInfo() fidoEnvInfo {
	if !a.fidoLoaded {
		return fidoEnvInfo{key: "fido_status_checking", kind: "checking"}
	}
	detail := strings.TrimSpace(a.fidoState["summary"])
	if a.fidoErr != "" {
		if detail == "" {
			detail = a.fidoErr
		}
		return fidoEnvInfo{key: "fido_status_error", kind: "error", detail: detail}
	}
	lower := strings.ToLower(detail)
	bad := false
	for _, marker := range []string{"异常", "失败", "缺少", "未安装", "无法", "错误", "error", "failed"} {
		if strings.Contains(lower, marker) {
			bad = true
			break
		}
	}
	if a.fidoState["running"] == "True" && !bad {
		return fidoEnvInfo{key: "fido_status_ready", kind: "ready", detail: detail}
	}
	if bad {
		return fidoEnvInfo{key: "fido_status_error", kind: "error", detail: detail}
	}
	if detail == "" {
		detail = a.t("fido_status_not_ready")
	}
	return fidoEnvInfo{key: "fido_status_not_ready", kind: "not_ready", detail: detail}
}

func (a *App) fidoStatusBadge() N {
	info := a.fidoEnvInfo()
	badge := cardStatusBadge{label: a.t(info.key), accent: info.kind == "ready", warn: info.kind == "error"}
	detail := info.detail
	if detail == "" {
		detail = a.t(info.key)
	}
	return ui.Tooltip{TestID: "fido-status-tip", Text: detail, Trigger: a.statusChip(badge, "fido-status")}
}

func (a *App) cardOptions(includeOther bool) []ui.Option[string] {
	cards := []ui.Option[string]{{Value: "all", Label: a.t("allCards"), TestID: "all-cards"}}
	for _, it := range a.data.Cards {
		cards = append(cards, ui.Option[string]{Value: "card:" + it.ID, Label: it.Name + "   #" + it.Summary, TestID: "card-" + it.Summary})
	}
	if includeOther {
		cards = append(cards, ui.Option[string]{Value: "other", Label: a.t("other"), TestID: "other"})
	}
	return cards
}
func (a *App) cardSelector(cards []ui.Option[string], value string, change func(string), maxWidth c.Points, extra ...N) N {
	children := []N{
		glyph(lucide.CreditCard, 18, a.sub),
		box(S{FlexGrow: 1, FlexBasis: c.Pt(0), MinWidth: c.Pt(120), MaxWidth: c.Pt(maxWidth)}, a.dropdown("cards", "cards", cards, value, change)),
	}
	children = append(children, extra...)
	return row(children...)
}
func (a *App) pageToolbar(left N, right ...N) N {
	controls := box(S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 8}, right...)
	if a.narrow {
		return box(S{Gap: 10}, left, controls)
	}
	return box(S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 10},
		box(S{FlexGrow: 1, FlexBasis: c.Pt(160), MinWidth: c.Pt(120), FlexShrink: c.Shrink(1)}, left),
		controls)
}
func (a *App) toolbarPanel(left N, right ...N) N {
	style := a.surface()
	style.Padding = c.Symmetric(10, 14)
	return c.View{TestID: "page-toolbar", Style: style, Children: []N{a.pageToolbar(left, right...)}}
}
func (a *App) inlineSwitch(id, label string, on bool, change func(bool)) N {
	text := a.t(label)
	return box(S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 10},
		c.Text{TestID: id + "-label", Content: text, Style: S{FontFamily: a.font, FontSize: 13, Color: a.ink, FlexShrink: c.Shrink(1)}},
		ui.Switch{TestID: id, Label: text, Checked: func() bool { return on }, Disabled: func() bool { return a.busy }, OnChange: change})
}
func (a *App) sshTip() N {
	return ui.Tooltip{TestID: "ssh-tip", Text: a.t("ssh_cert_tip"), Trigger: box(S{Padding: c.All(4)}, glyph(lucide.Info, 16, a.sub))}
}
func (a *App) sshFilterValue() string {
	filter := a.sshFilter
	if filter == "" || filter == "all" {
		return "all"
	}
	if filter == "other" {
		return filter
	}
	if id, ok := strings.CutPrefix(filter, "card:"); ok && a.cardByID(id).ID != "" {
		return filter
	}
	return "all"
}
func (a *App) visibleSSH() []b.Item {
	filter := a.sshFilterValue()
	if filter == "all" {
		return a.ssh.Items
	}
	if filter == "other" {
		var list []b.Item
		for _, it := range a.ssh.Items {
			if a.cardByID(it.Card).ID == "" {
				list = append(list, it)
			}
		}
		return list
	}
	id := strings.TrimPrefix(filter, "card:")
	card := a.cardByID(id)
	var list []b.Item
	for _, it := range a.ssh.Items {
		match := it.Card == id
		if !match {
			if name := it.Fields["card_name"]; name != "" && (name == id || (card.ID != "" && name == card.Name)) {
				match = true
			}
		}
		if match {
			list = append(list, it)
		}
	}
	return list
}
func (a *App) openSSH() {
	a.navigate("ssh")
	a.loadSSHCatalog()
}
func (a *App) loadSSHCatalog() {
	if a.busy {
		return
	}
	system := "0"
	if a.sshShowSystem {
		system = "1"
	}
	a.request("ssh.catalog", V{"system": system}, func(r b.Result) {
		a.ssh = r
		a.sshLoaded = true
		a.message = r.Message
		if r.Message != "" {
			a.notifyInfo(r.Message, r.Detail)
		}
	})
}
func (a *App) setSSHRegistration(it b.Item, enable bool) {
	value := "0"
	if enable {
		value = "1"
	}
	a.request("ssh.set", V{"id": it.ID, "enable": value}, func(r b.Result) {
		msg, detail := r.Message, r.Detail
		a.scanThen(func() {
			if a.page == "ssh" {
				a.loadSSHCatalog()
			}
		})
		a.message, a.detail = msg, detail
		if msg != "" {
			a.notifyResult(msg, detail)
		}
	})
}
func (a *App) sshCatalogRow(i int, it b.Item, card bool, width c.Points) N {
	sourceKey := "ssh_source_virtual"
	if it.Fields["source"] == "system" {
		sourceKey = "ssh_source_system"
	}
	meta := []string{a.t(sourceKey)}
	if it.Fields["source"] == "virtual" && it.Card != "" {
		meta = append(meta, it.Card)
	}
	if p := it.Fields["provider"]; p != "" && it.Fields["source"] == "system" {
		meta = append(meta, p)
	}
	if fp := it.Fields["fingerprint"]; fp != "" {
		if len(fp) > 16 {
			fp = fp[:16] + "…"
		}
		meta = append(meta, fp)
	}
	copyKey := "ssh-copy-" + strconv.Itoa(i)
	copyButton := a.button(copyKey, a.t("b_ssh_pub"), "", func() {
		if key := it.Fields["public_key"]; key != "" {
			a.copy(key)
		}
	})
	toggleID := fmt.Sprintf("ssh-cert-%d", i)
	sw := ui.Switch{TestID: toggleID, Label: a.t("ssh_enable_cert"), Checked: func() bool { return it.Registered }, Disabled: func() bool { return a.busy }, OnChange: func(v bool) { a.setSSHRegistration(it, v) }}
	controls := row(a.note("ssh_enable_cert"), sw, copyButton)
	if card {
		controls = wrap(a.note("ssh_enable_cert"), sw, copyButton)
	}
	identity := row(glyph(lucide.FileBadge, 20, a.active), grow(a.text(it.Name, 15, a.ink), a.note(strings.Join(meta, " · "))))
	if card {
		style := a.surface()
		style.Width = c.Pt(width)
		style.Padding = c.All(12)
		style.Gap = 10
		return c.View{TestID: fmt.Sprintf("ssh-card-%d", i), Style: style, Children: []N{identity, controls}}
	}
	var line N = row(grow(identity), controls)
	if a.narrow {
		line = box(S{Gap: 10}, identity, controls)
	}
	return c.View{TestID: fmt.Sprintf("ssh-row-%d", i), Style: S{Padding: c.Symmetric(12, 16)}, Children: []N{line}}
}
func (a *App) sshPage() N {
	a.sshFilter = a.sshFilterValue()
	cardView := a.viewMode() == viewCards
	selector := a.cardSelector(a.cardOptions(true), a.sshFilter, func(v string) {
		a.sshFilter = v
		a.positions["ssh-service"] = c.Point{}
		a.repaint()
	}, 240, a.sshTip())
	header := a.toolbarPanel(selector,
		a.button("ssh-settings", a.t("ssh_settings"), "", func() { a.section("ssh") }),
		a.button("ssh-refresh", a.t("b_ing"), "", a.refresh),
		a.inlineSwitch("ssh-show-system", "ssh_show_system", a.sshShowSystem, func(v bool) {
			a.sshShowSystem = v
			a.loadSSHCatalog()
		}),
		a.viewToggle(),
	)
	if !a.sshLoaded {
		var pending N = a.note("working")
		if !a.busy {
			pending = a.panel(row(grow(a.note("ssh_no_certs")), a.button("ssh-retry", a.t("retry"), "", a.loadSSHCatalog)))
		}
		list := a.listPanel(false, "ssh-service", box(S{Padding: c.All(16)}, pending))
		return a.workspace("navSSHFull", a.pageBody(header, list))
	}
	items := a.visibleSSH()
	enabled := 0
	for _, it := range items {
		if it.Registered {
			enabled++
		}
	}
	summary := row(glyph(lucide.KeyRound, 18, a.active), grow(a.text(fmt.Sprintf("%s  ·  %d / %d", a.t("ssh_cert_count"), enabled, len(items)), 16, a.ink)))
	var list N
	if cardView && len(items) > 0 {
		avail := max(a.pageWidth()-32, c.Points(260))
		list = a.listPanel(false, "ssh-service", box(S{Gap: 12, Padding: c.Symmetric(10, 16)},
			summary,
			a.grid(avail, len(items), func(i int, width c.Points) N {
				return a.sshCatalogRow(i, items[i], true, width)
			}),
		))
	} else {
		rows := []N{box(S{Padding: c.Symmetric(12, 16)}, summary)}
		if len(items) == 0 {
			rows = append(rows, a.separator(), box(S{Padding: c.All(20), AlignItems: c.AlignCenter}, a.note("ssh_no_certs")))
		}
		for i, it := range items {
			rows = append(rows, a.separator(), a.sshCatalogRow(i, it, false, 0))
		}
		list = a.listPanel(true, "ssh-service", box(S{}, rows...))
	}
	return a.workspace("navSSHFull", a.pageBody(header, list))
}
