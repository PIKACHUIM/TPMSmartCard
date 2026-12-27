package ui

import (
	"crypto/rand"
	"encoding/hex"
	"github.com/nsgo-dev/nsgo/base"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"maps"
	"path/filepath"
	"strings"
	"time"
	b "tpmsmartcard/desktop/internal/backend"
)

func (a *App) save(name string, done func(string)) {
	a.cx.ChooseSaveDestination(c.SaveOptions{Name: name}, func(path string, err error) {
		if err != nil {
			a.warn(err.Error())
			return
		}
		if path != "" {
			if filepath.Ext(path) == "" {
				path += filepath.Ext(name)
			}
			done(path)
		}
	})
}
func (a *App) pick(types ...string) N {
	return a.btn("msg_open", func() {
		a.cx.PickFiles(c.PickFilesOptions{Types: types, TypesName: a.t("msg_file")}, func(files []c.File, e error) {
			if e != nil {
				a.warn(e.Error())
				return
			}
			if len(files) > 0 {
				a.form["path"] = files[0].Path
				a.repaint()
			}
		})
	})
}
func (a *App) warn(msg string) {
	body := a.t(msg)
	a.failed = true
	a.message = body
	a.detail = ""
	a.notify(toastWarning, a.t("warn"), body, "")
}
func (a *App) pickRestore() {
	a.cx.PickFiles(c.PickFilesOptions{Types: []string{".tsb"}, Title: a.t("msg_rec_dir"), TypesName: a.t("msg_dlg_tsb_files")}, func(files []c.File, err error) {
		if err != nil {
			a.warn(err.Error())
			return
		}
		if len(files) > 0 {
			a.preview(files[0].Path)
		}
	})
}
func (a *App) preview(path string) {
	if a.loading {
		a.loadStage = "preview"
	}
	a.request("preview", V{"path": path}, func(r b.Result) {
		a.restorePath = path
		a.restorePrompt = r.Message
		a.mismatch = r.Challenge
		a.finishLoading()
	})
}
func (a *App) cancelRestore() {
	a.restorePath = ""
	a.restorePrompt = ""
	a.mismatch = ""
	a.repaint()
	if a.data.Cards == nil && a.page == "" {
		a.scan()
	}
}
func (a *App) restoreDialog() N {
	second := a.mismatch != "" && a.restorePrompt == a.mismatch
	accept := func() {
		if a.mismatch != "" && !second {
			a.restorePrompt = a.mismatch
			a.repaint()
			return
		}
		args := V{"path": a.restorePath, "confirmed": "1"}
		if second {
			args["second"] = "1"
		}
		a.restorePath = ""
		a.restorePrompt = ""
		a.mismatch = ""
		a.perform("restore", args)
	}
	confirm := a.primary("msg_confirm", accept)
	if second {
		confirm = a.button("second", a.t("msg_rec_title"), "danger", accept)
	}
	fileCard := a.dangerTargetCard(lucide.Archive, "TSB", filepath.Base(a.restorePath), "")
	prompt := a.promptCallout(a.restorePrompt, second)
	content := c.Scroll{Style: S{MaxHeight: c.Pt(400), FlexShrink: c.Shrink(1)}, Children: []N{box(S{Gap: 10}, fileCard, prompt)}}
	return ui.Dialog{TestID: "restore-dialog", Open: func() bool { return a.restorePrompt != "" }, OnOpenChange: func(open bool, _ base.Reason) {
		if !open && a.restorePrompt != "" {
			a.cancelRestore()
		}
	}, Title: a.t("msg_rec_title"), TitleStyle: S{FontFamily: a.font, FontWeight: c.FontWeightSemibold}, Style: S{Width: c.Pt(500), Background: a.paper, CornerRadius: a.radius, BorderWidth: 1, BorderColor: a.line},
		Children: []N{content},
		Footer:   []N{a.btn("msg_cancel", a.cancelRestore), confirm}}
}
func (a *App) perform(method string, p V) {
	p = maps.Clone(p)
	if method == "clearCard" {
		method = "clear"
		p["scope"] = "card"
	}
	p["card"] = a.card
	p["uuid"] = a.current().Fields["card_uuid"]
	if p["scope"] == "card" {
		if strings.TrimSpace(p["card_name"]) == "" {
			p["card_name"] = a.current().Name
		}
		p["id"] = ""
	} else if p["id"] == "" {
		p["id"] = a.selected
	}
	if method == "deleteItem" || method == "clear" || method == "public" || method == "sshOn" || method == "sshOff" || method == "view" || method == "export" {
		if p["scope"] != "card" {
			for _, it := range a.data.Items {
				if it.ID == p["id"] {
					p["card"] = it.Card
					break
				}
			}
		}
	}
	a.request(method, p, func(r b.Result) {
		if method == "view" {
			return
		}
		if method == "public" {
			a.copy(r.Copy)
			return
		}
		if method != "export" && method != "backup" && !a.Standalone {
			switch method {
			case "deleteItem", "clear":
				if method == "clear" && p["scope"] == "card" {
					a.navigate("manage")
				} else if a.item().Kind == "fido" {
					a.openList("fido", a.filter)
				} else {
					a.openList("certificates", a.filter)
				}
			case "sshOn", "sshOff":
				// 刷新登记状态时保留证书详情与所属卡片。
			default:
				// 表单完成后回到打开表单的来源页，并保留列表筛选与选中项。
				a.navigate(a.formBase())
			}
			a.scanThen(func() {
				if a.page == "ssh" {
					a.loadSSHCatalog()
				}
				if method == "clear" && p["scope"] == "card" {
					a.refreshFidoCredentials(true)
				}
			})
		} else if method == "backup" {
			a.navigate(a.formBase())
		} else if a.Standalone {
			a.navigate("import")
		}
		a.message = r.Message
		if a.message == "" {
			a.message = a.t("done")
		}
		if method == "csr" && p["path"] != "" {
			a.message = strings.TrimSpace(a.message + " · " + p["path"])
		}
		a.detail = r.Detail
		a.notifyResult(a.message, r.Detail)
	})
}
func (a *App) toggle(id, label string) N {
	return a.choice(id, a.t(label), a.form[id] == "1", func() {
		if a.form[id] == "1" {
			delete(a.form, id)
		} else {
			a.form[id] = "1"
		}
		a.repaint()
	})
}
func (a *App) radio(k string, values ...string) N {
	nodes := []N{}
	for i := 0; i < len(values); i += 2 {
		v := values[i]
		nodes = append(nodes, a.choice(k+v, a.t(values[i+1]), a.form[k] == v, func() { a.form[k] = v; a.repaint() }))
	}
	return wrap(nodes...)
}
func (a *App) backupFileName(card b.Item) string {
	name := strings.TrimSpace(card.Name)
	var clean strings.Builder
	for _, r := range name {
		if strings.ContainsRune(`\/:*?"<>|`, r) {
			r = '_'
		}
		clean.WriteRune(r)
	}
	runes := []rune(clean.String())
	if len(runes) > 60 {
		runes = runes[:60]
	}
	name = string(runes)
	if name == "" {
		name = "card"
	}
	uid := strings.TrimSpace(card.Summary)
	if uid == "" {
		uid = strings.TrimSpace(card.Fields["card_list"])
	}
	if uid == "" {
		return name + ".tsb"
	}
	return name + "-" + uid + ".tsb"
}

func (a *App) formTitleKey() string {
	return map[string]string{"create": "msg_new_tpm_card", "pin": "msg_pass_change_tx", "puk": "msg_pass_resets_tx", "deleteCard": "b_del", "deleteItem": "msg_remove", "backup": "msg_bak_title", "import": "msg_import", "csr": "msg_create_csr", "clear": "msg_fido_clear", "clearCard": "msg_fido_clear"}[a.page]
}
func (a *App) csrSelf() bool {
	return a.form["mode"] == "self" || a.form["self"] == "1"
}
func (a *App) setCSRMode(mode string) {
	if mode == "self" {
		a.form["mode"] = "self"
		a.form["self"] = "1"
	} else {
		a.form["mode"] = "csr"
		delete(a.form, "self")
	}
	a.repaint()
}
func (a *App) formTitle() string {
	if a.page == "csr" {
		if a.csrSelf() {
			return a.t("csr_mode_self")
		}
		return a.t("csr_mode_csr")
	}
	return a.t(a.formTitleKey())
}

// dangerFormBody 统一渲染删除/清空等危险操作的结构化确认内容。
func (a *App) dangerFormBody() []N {
	card := a.current()
	it := a.item()
	p := a.form
	var target N
	var title, desc, confirmLabel, actionLabel string
	var points []string
	switch a.page {
	case "deleteCard":
		meta := "#" + card.Summary
		if card.Fields["card_uuid"] != "" {
			meta += " · " + card.Fields["card_uuid"]
		}
		target = a.dangerTargetCard(lucide.CreditCard, a.t("msg_card"), card.Name, meta)
		title, desc = a.t("delete_card_warning_title"), a.t("delete_card_warning_desc")
		points = []string{a.t("delete_risk_access"), a.t("delete_risk_irreversible"), a.t("delete_card_risk_key"), a.t("delete_card_risk_backup")}
		confirmLabel = a.format("delete_cert_checks", a.t("msg_card"))
		actionLabel = a.t("b_del")
	case "deleteItem":
		if it.Kind == "fido" {
			meta := it.Summary
			if cardName := it.Fields["msg_fido_cred_card"]; cardName != "" {
				if meta != "" {
					meta += " · "
				}
				meta += cardName
			}
			target = a.dangerTargetCard(lucide.KeyRound, a.t("msg_fido_type"), it.Name, meta)
			title, desc = a.t("delete_fido_warning_title"), a.t("delete_fido_warning_desc")
			confirmLabel = a.format("delete_cert_checks", a.t("msg_fido_type"))
		} else {
			target = a.dangerTargetCard(lucide.FileBadge, a.t("msg_cert"), it.Name, it.Fields["cert_guid"])
			title, desc = a.t("delete_cert_warning_title"), a.t("delete_cert_warning_desc")
			points = []string{a.t("delete_risk_access"), a.t("delete_risk_irreversible")}
			confirmLabel = a.format("delete_cert_checks", a.t("msg_cert"))
		}
		actionLabel = a.t("msg_remove")
	case "clearCard":
		count := a.fidoCountForCard(card)
		target = a.dangerTargetCard(lucide.CreditCard, a.t("msg_card"), card.Name, "#"+card.Summary)
		title, desc = a.t("clear_fido_warning_title"), a.t("clear_fido_warning_desc")
		points = []string{a.format("clear_fido_warning_count", count), a.t("delete_risk_irreversible")}
		confirmLabel = a.t("clear_fido_checks")
		actionLabel = a.t("msg_fido_clear")
	}
	nodes := []N{target, a.warningCallout(title, desc, points), a.confirmCheck("confirmed", confirmLabel)}
	var fn func()
	if p["confirmed"] == "1" {
		fn = func() { a.perform(a.page, p) }
	}
	nodes = append(nodes, a.dangerFooter(a.back, actionLabel, fn))
	return nodes
}

func (a *App) formBody() []N {
	if a.page == "deleteCard" || a.page == "deleteItem" || a.page == "clearCard" {
		return a.dangerFormBody()
	}
	card := a.current()
	p := a.form
	nodes := []N{}
	if card.ID != "" && a.page != "create" && a.page != "import" && a.page != "csr" {
		nodes = append(nodes, row(chip(false), a.text(card.Name, 16, a.ink)))
	}
	submit := func() { a.perform(a.page, p) }
	switch a.page {
	case "create":
		nodes = append(nodes, a.field("name", "card_name", false), a.field("pin", "PIN  ·  8–15", true), a.field("confirm", a.t("msg_confirm")+" PIN", true), a.toggle("nopuk", a.t("msg_disable")+" PUK"))
		if p["nopuk"] == "1" {
			nodes = append(nodes, a.noticeCallout(lucide.TriangleAlert, a.t("msg_ban_puk_warn")))
		} else {
			nodes = append(nodes, a.field("puk", "PUK  ·  16", true))
		}
		nodes = append(nodes, a.field("admin", a.t("mag_admin_key")+"  ·  48", true), wrap(a.btn("mag_random_new", func() { buf := make([]byte, 24); rand.Read(buf); p["admin"] = hex.EncodeToString(buf); a.repaint() }), a.toggle("reveal", "b_sys")), a.note("keep"))
		if p["reveal"] == "1" {
			nodes = append(nodes, a.pair("mag_admin_key", p["admin"]))
		}
		if a.data.State["admin"] == "False" {
			nodes = append(nodes, a.note("msg_need_admin"))
		} else if a.data.State["remote"] == "True" {
			nodes = append(nodes, a.note("msg_remote_session"))
		} else {
			nodes = append(nodes, a.primary("msg_create", func() {
				if p["pin"] != p["confirm"] {
					a.warn("msg_pass_not_same_")
					return
				}
				if p["nopuk"] == "1" {
					delete(p, "puk")
				} else if len(p["puk"]) != 16 {
					a.warn("msg_new_card_puk_e")
					return
				}
				submit()
			}))
		}
	case "pin", "puk":
		nodes = append(nodes, a.field("old", a.t("msg_old")+" "+strings.ToUpper(a.page), true), a.field("pin", a.t("msg_new")+" PIN  ·  8–15", true), a.field("confirm", a.t("msg_confirm")+" PIN", true), a.primary("msg_confirm", func() {
			if p["pin"] != p["confirm"] {
				a.warn("msg_pass_not_same_")
				return
			}
			submit()
		}))
	case "backup":
		if card.ID == "" {
			nodes = append(nodes, a.note("msg_bak_select"))
		} else {
			nodes = append(nodes, a.note("msg_bak_dir"), a.primary("msg_dlg_save_as", func() { a.save(a.backupFileName(card), func(path string) { a.perform("backup", V{"path": path}) }) }))
		}
	case "import":
		nodes = append(nodes, a.importForm()...)
	case "csr":
		nodes = append(nodes, a.csrForm()...)
	}
	return nodes
}
func (a *App) formPanel(dialog bool) N {
	title := a.formTitle()
	nodes := a.formBody()
	var head N
	if dialog {
		head = row(grow(a.text(title, 20, a.ink)), a.button("back", a.t("back"), "quiet", a.back))
	} else {
		head = row(a.btn("back", a.back), grow(a.text(title, 20, a.ink)))
	}
	inner := a.panel(nodes...)
	if !dialog {
		inner = box(S{MaxWidth: c.Pt(740), Width: c.Pct(100), AlignSelf: c.AlignCenter}, inner)
	}
	scroll := a.scroll("form", inner)
	if !dialog {
		return box(S{FlexGrow: 1, FlexBasis: c.Pt(0), Gap: 16}, head, scroll)
	}
	style := a.surface()
	style.Width = c.Pt(520)
	if a.narrow {
		style.Width = c.Pct(100)
	}
	style.Height = c.Pct(100)
	style.MinHeight = c.Pt(0)
	style.Padding = c.Symmetric(14, 16)
	style.Gap = 10
	style.Position = c.Absolute
	style.Top = c.Pt(0)
	style.Right = c.Pt(0)
	style.ZIndex = 10
	style.CornerRadius = 0
	style.Background = colors(a.name, a.cx.Dark()).paper
	style.BorderWidth = 0
	style.Borders = c.Edges{Left: 1}
	style.BorderColors = c.EdgeColors{Left: a.line}
	return c.View{TestID: "form-panel", Style: style, Children: []N{head, a.separator(), scroll}}
}

// 表单以固定宽度的右栏覆盖在来源页之上，左侧列表与导航保持原布局。
func (a *App) withForm(base N) N {
	container := S{Position: c.Relative, FlexGrow: 1, FlexBasis: c.Pt(0), MinHeight: c.Pt(0)}
	return box(container, base, a.formPanel(true))
}
func (a *App) dialog() N { return a.formPanel(false) }
func (a *App) provider() N {
	nodes := []N{wrap(a.btn("csp_sets", func() {
		if len(a.options) > 0 {
			a.options = nil
			delete(a.form, "csp")
			a.repaint()
			return
		}
		a.request("providers", nil, func(r b.Result) { a.options = r.Options })
	}))}
	if len(a.options) > 0 {
		var opts []string
		for _, s := range a.options {
			opts = append(opts, s, s)
		}
		nodes = append(nodes, a.radio("csp", opts...))
	}
	return box(S{Gap: 10}, nodes...)
}
func (a *App) importForm() []N {
	p := a.form
	nodes := []N{a.note("target")}
	var tabs []N
	for _, t := range []string{"pfx", "p7b", "code", "exchange"} {
		label := map[string]string{"pfx": "PFX / P12", "p7b": "P7B", "code": a.t("msg_cloud_code"), "exchange": a.t("msg_cloud_key")}[t]
		tabs = append(tabs, a.choice(t, label, p["type"] == t, func() {
			a.form = V{"type": t}
			a.options = nil
			if t == "exchange" {
				a.request("exchange", nil, func(r b.Result) {
					a.form["public"] = r.Copy
					if r.Copy != "" {
						a.copy(r.Copy)
					}
				})
			}
			a.repaint()
		}))
	}
	nodes = append(nodes, wrap(tabs...))
	if a.NativeOnly && (p["type"] == "code" || p["type"] == "exchange") {
		nodes = append(nodes, a.note("msg_cloud_native"))
	}
	switch p["type"] {
	case "pfx":
		nodes = append(nodes, row(grow(a.fieldHint("path", "msg_select_file_fp", "*.pfx / *.p12", false)), a.pick(".pfx", ".p12")), a.fieldHint("password", "web_pfxpass", "", true), a.note("pfx_text"), a.provider())
	case "p7b":
		nodes = append(nodes, row(grow(a.fieldHint("path", "msg_select_file_fp", "*.p7b", false)), a.pick(".p7b")))
	case "code":
		nodes = append(nodes, a.note("msg_tips_code"), a.fieldHint("url", "msg_urls_cloud", "https://...", false), a.fieldHint("password", "msg_cert_code", "XXXX-XXXX", true))
	case "exchange":
		copyBtn := a.btn("copy", func() { a.copy(p["public"]) })
		if p["public"] == "" {
			copyBtn = a.button("copy", a.t("copy"), "", nil)
		}
		nodes = append(nodes, a.note("msg_tips_cloud"), a.fieldHint("url", "msg_urls_cloud", "https://...", false), a.pair("msg_cloud_key", p["public"]), copyBtn)
	}
	return append(nodes, a.primary("msg_import", func() {
		switch p["type"] {
		case "code":
			if strings.TrimSpace(p["url"]) == "" || strings.TrimSpace(p["password"]) == "" {
				a.warn("msg_must_in")
				return
			}
		case "exchange":
			if strings.TrimSpace(p["url"]) == "" || strings.TrimSpace(p["public"]) == "" {
				a.warn("msg_must_in")
				return
			}
		case "pfx", "p7b":
			if strings.TrimSpace(p["path"]) == "" {
				a.warn("msg_file_not_exist")
				return
			}
		}
		a.perform("import", p)
	}))
}
func (a *App) csrForm() []N {
	p := a.form
	self := a.csrSelf()
	nodes := []N{a.note("target")}
	advance := func(s string) { p["step"] = s; a.positions["form"] = c.Point{}; a.repaint() }
	switch p["step"] {
	case "":
		nodes = append(nodes, a.note("csr_mode_title"), wrap(
			a.choice("modecsr", a.t("csr_mode_csr"), !self, func() { a.setCSRMode("csr") }),
			a.choice("modeself", a.t("csr_mode_self"), self, func() { a.setCSRMode("self") }),
		), a.note("csr_mode_tip"))
		nodes = append(nodes, a.field("CN", "user_name", false), a.field("C", a.t("user_code")+"  ·  ISO 3166-1", false), a.field("ST", "user_area", false), a.field("L", "user_city", false), a.field("O", "user_on_t", false), a.field("OU", "user_ou_t", false), a.field("Description", "DESCRIPTION", false), a.primary("next", func() {
			if strings.TrimSpace(p["CN"]) == "" {
				a.warn("msg_must_in")
				return
			}
			advance("usage")
		}))
	case "usage":
		nodes = append(nodes, a.radio("bits", "2048", "RSA 2048", "1024", "RSA 1024"), a.radio("hash", "SHA256", "SHA256", "SHA1", "SHA1"), a.toggle("data", "msg_data"))
		for _, g := range []struct{ title, keys string }{{"key_usages", "DigitalSignature nonRepudiation Encipherment KeyAgreement CertCRLsSign EncipherOnly DecipherOnly"}, {"sub_usages", "codeSign fileSign mailSign sslUsage sshUsage efsUsage bitLocks"}} {
			var items []N
			for _, k := range strings.Fields(g.keys) {
				items = append(items, a.toggle(k, k))
			}
			nodes = append(nodes, a.note(g.title), wrap(items...))
		}
		nodes = append(nodes, a.toggle("advanced", "advance"))
		if p["advanced"] == "1" || self {
			nodes = append(nodes, a.field("dns", "msg_domain", false), a.field("emails", "msg_emails", false), a.note("msg_splits"), a.provider())
			nodes = append(nodes, a.choice("self", a.t("is_self"), self, func() {
				if self {
					a.setCSRMode("csr")
				} else {
					a.setCSRMode("self")
				}
			}))
			if self {
				nodes = append(nodes, a.toggle("ca", "is_ca_t"),
					a.fieldHint("start", a.t("cert_open")+" · YYYY-MM-DD", time.Now().Format(time.DateOnly), false),
					a.fieldHint("end", a.t("cert_stop")+" · YYYY-MM-DD", time.Now().AddDate(0, 0, 365).Format(time.DateOnly), false))
			}
		}
		nodes = append(nodes, wrap(a.button("csr-back", a.t("back"), "", func() { advance("") }), a.primary("next", func() { advance("review") })))
	default:
		modeKey := "csr_mode_csr"
		if self {
			modeKey = "csr_mode_self"
		}
		nodes = append(nodes, a.pair("user_name", p["CN"]), a.pair("csr_mode_title", a.t(modeKey)), a.pair("cert_sign", "RSA "+p["bits"]+" / "+p["hash"]))
		for _, k := range strings.Fields("DigitalSignature nonRepudiation Encipherment KeyAgreement CertCRLsSign EncipherOnly DecipherOnly codeSign fileSign mailSign sslUsage sshUsage efsUsage bitLocks") {
			if p[k] == "1" {
				nodes = append(nodes, a.note(k))
			}
		}
		if p["advanced"] == "1" || self {
			for _, k := range []string{"dns", "emails", "csp"} {
				if p[k] != "" {
					nodes = append(nodes, a.note(p[k]))
				}
			}
		}
		if self {
			start, end := p["start"], p["end"]
			if start == "" {
				start = time.Now().Format(time.DateOnly)
			}
			if end == "" {
				end = time.Now().AddDate(0, 0, 365).Format(time.DateOnly)
			}
			nodes = append(nodes, a.note("is_self"), a.pair("cert_open", start), a.pair("cert_stop", end))
			if p["ca"] == "1" {
				nodes = append(nodes, a.note("is_ca_t"))
			}
		}
		labelKey := "csr_save_csr"
		fileName := "request-" + time.Now().Format("20060102") + ".csr"
		if self {
			labelKey = "csr_save_self"
			fileName = "selfsigned-" + time.Now().Format("20060102") + ".cer"
		}
		nodes = append(nodes, wrap(a.button("csr-back", a.t("back"), "", func() { advance("usage") }), a.button("msg_create_csr", a.t(labelKey), "primary", func() {
			a.save(fileName, func(path string) { p["path"] = path; a.perform("csr", p) })
		})))
	}
	return nodes
}
