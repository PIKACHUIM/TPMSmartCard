package ui

import (
	"errors"
	"fmt"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	b "tpmsmartcard/desktop/internal/backend"
	"unicode"
)

type N = c.Node
type S = c.Style
type V = b.Values
type App struct {
	Root, InstallRoot, Backup string
	Standalone, NativeOnly    bool
	Call                      func(string, V) (b.Result, error)
	cx                        *c.Scope
	rev                       *c.Signal[int]
	tray                      *c.Tray
	config, data, settings    b.Result
	palette
	font                                                                 string
	fonts                                                                map[string]string
	page, formParent, tab, card, selected, filter                        string
	checked                                                              map[string]bool
	expandedFields                                                       map[string]bool
	form                                                                 V
	options                                                              []string
	positions                                                            map[string]c.Point
	busy, failed, showDetail, narrow, compact, detailsOverlay, fontError bool
	message, detail                                                      string
	wallpaper, logo                                                      []byte
	wallpaperPath                                                        string
	restorePath, restorePrompt, mismatch                                 string
	ssh                                                                  b.Result
	licenseOpen                                                          bool
	licenseText                                                          string
	sshShowSystem, sshLoaded                                             bool
	langID                                                               uintptr
}

var displayID = syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

func (a *App) Init() error {
	r, e := a.Call("appearance", nil)
	if e != nil {
		return e
	}
	if r.Error != "" {
		return errors.New(r.Error)
	}
	a.config = r
	return nil
}
func (a *App) Appearance() c.Appearance {
	switch a.config.Prefs["appearance"] {
	case "dark":
		return c.AppearanceDark
	case "light":
		return c.AppearanceLight
	}
	return c.AppearanceSystem
}
func (a *App) t(k string) string {
	v, ok := a.config.Labels[k]
	if !ok {
		return k
	}
	if strings.HasPrefix(k, "b_") {
		v = strings.TrimLeftFunc(v, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	return strings.TrimSpace(v)
}
func (a *App) repaint() { a.rev.Update(func(i int) int { return i + 1 }) }
func (a *App) apply() {
	a.cx.SetAppearance(a.Appearance())
	a.applyMaterial()
	a.cx.SetLocale(a.config.Locale)
	a.cx.SetTitle(a.t("main_text"))
	if a.tray != nil {
		a.tray.SetTooltip(a.t("main_text"))
	}
	id := a.config.Prefs["font"]
	a.font = a.fonts[id]
	a.fontError = false
	if id == "system" || a.font != "" {
		return
	}
	files := map[string][]string{"maple": {"MapleMonoCN-Regular.woff2", "MapleMono-CN-Regular.ttf"}, "sarasa": {"SarasaGothicSC-Regular.woff2", "SarasaUiSC-Regular.ttf"}}
	for _, name := range files[id] {
		data, e := os.ReadFile(filepath.Join(a.Root, "Config", "myfont", name))
		if e != nil {
			continue
		}
		names, err := a.cx.RegisterFont(data)
		if err == nil && len(names) > 0 {
			a.font = names[0]
			a.fonts[id] = a.font
			return
		}
	}
	a.fontError = true
}
func (a *App) request(m string, p V, done func(b.Result)) {
	if a.busy {
		return
	}
	a.busy = true
	// 切换侧栏或外观时保留当前结果，不插入会推动整个窗口的进度条。
	if m != "appearance" {
		a.message = ""
		a.failed = false
		a.detail = ""
		a.showDetail = false
		a.repaint()
	}
	args := maps.Clone(p)
	go func() {
		r, e := a.Call(m, args)
		a.cx.Post(func() {
			a.busy = false
			if e != nil {
				r.Error = a.t("disconnected")
			}
			if r.Error != "" {
				a.detail = r.Detail
				a.failed = true
				a.message = strings.TrimSpace(r.Error + "\n" + r.Message)
			} else {
				done(r)
			}
			a.repaint()
		})
	}()
}
func (a *App) preference(k, v string) {
	p := V{}
	if k != "" {
		p[k] = v
	}
	a.request("appearance", p, func(r b.Result) { a.config = r; a.apply() })
}
func (a *App) refreshLanguage() {
	id, _, _ := displayID.Call()
	if a.busy {
		return
	}
	if id != a.langID && a.config.Prefs["language"] == "system" {
		a.preference("", "")
	}
	a.langID = id
}
func (a *App) Render(cx *c.Scope) N {
	a.cx = cx
	a.rev = c.NewSignal(cx, 0)
	a.logo, _ = os.ReadFile(filepath.Join(a.Root, "Config", "iconer", "icon02.png"))
	a.fonts = map[string]string{}
	a.positions = map[string]c.Point{}
	a.form = V{}
	a.formParent = ""
	a.checked = map[string]bool{}
	a.langID, _, _ = displayID.Call()
	a.apply()
	if a.Standalone {
		a.navigate("import")
	} else {
		if w := cx.CurrentWindow(); w != nil {
			show := func() { w.Show(); w.Focus(); a.refreshLanguage() }
			a.tray = cx.NewTray(c.TrayOptions{Tooltip: a.t("main_text"), Icon: a.logo, OnClick: show, Menu: func() []c.MenuItem {
				return []c.MenuItem{{Label: a.t("msg_tray_show"), OnSelect: show}, {Label: a.t("msg_tray_exit"), OnSelect: cx.Quit}}
			}})
			w.OnClosing(cx, func(e *c.WindowClosing) {
				if a.tray.Visible() {
					e.Cancel()
					w.Hide()
				}
			})
			c.Watch(cx, cx.Env().Minimized, func(v bool) {
				if v && a.tray.Visible() {
					w.Hide()
				}
			})
			cx.AfterFunc(time.Second, func() {
				if !a.tray.Visible() && !w.Visible() {
					w.Show()
				}
			})
		}
		a.request("start", nil, func(r b.Result) {
			if a.Backup != "" {
				a.preview(a.Backup)
			} else {
				a.scan()
				a.message = r.Message
			}
		})
	}
	cx.OnKey("escape", a.back)
	cx.OnKey("f5", a.refresh)
	cx.OnKey("mod+b", func() {
		if a.hasRail() {
			a.toggleRail()
		}
	})
	cx.OnKey("down", func() { a.step(1) })
	cx.OnKey("up", func() { a.step(-1) })
	c.Watch(cx, cx.Env().Lifecycle, func(c.Lifecycle) { a.refreshLanguage() })
	c.Watch(cx, cx.Env().LocaleSettings, func(c.LocaleSettings) { a.refreshLanguage() })
	var check func()
	check = func() { a.refreshLanguage(); cx.AfterFunc(4*time.Second, check) }
	cx.AfterFunc(4*time.Second, check)
	return c.Dynamic(func(cx *c.Scope) N {
		a.rev.Get()
		a.palette = colors(a.config.Prefs["preset"], cx.Dark())
		if a.transparent() {
			a.translucent(cx.Dark())
		}
		w := cx.Env().Window().Width
		a.compact = w < 760
		a.narrow = w-a.railWidth() < 740
		var content N
		if a.Standalone && isFormPage(a.page) {
			content = box(S{FlexGrow: 1, FlexBasis: c.Pt(0), Padding: c.All(18)}, a.formPanel(false))
		} else {
			switch a.viewPage() {
			case "", "manage":
				content = a.home()
			case "settings":
				content = a.settingsPage()
			case "certificates", "certificate", "fido":
				content = a.certificatesPage()
			case "ssh":
				content = a.sshPage()
			default:
				content = a.home()
			}
			if isFormPage(a.page) {
				content = a.withForm(content)
			}
		}
		nodes := []N{}
		if a.busy || a.message != "" {
			nodes = append(nodes, a.banner())
		}
		nodes = append(nodes, content)
		canvas := S{FlexGrow: 1, Background: a.bg, Direction: c.Row, Position: c.Relative, FontFamily: a.font}
		if a.name == "glass" && !a.transparent() {
			canvas.Gradients = []c.Gradient{c.LinearGradient(125, ui.Alpha(a.accent, 0.18), a.bg, ui.Alpha(a.accent, 0.1))}
		}
		layers := a.background()
		if a.hasRail() {
			layers = append(layers, a.rail())
		}
		layers = append(layers, grow(nodes...))
		if a.restorePrompt != "" {
			layers = append(layers, a.restoreDialog())
		}
		if a.licenseOpen {
			layers = append(layers, a.licenseDialog())
		}
		return box(canvas, layers...)
	})
}
func isFormPage(page string) bool {
	switch page {
	case "create", "pin", "puk", "deleteCard", "backup", "import", "csr", "deleteItem", "clear":
		return true
	}
	return false
}
func (a *App) formBase() string {
	if !isFormPage(a.page) {
		return a.page
	}
	if a.formParent != "" {
		return a.formParent
	}
	switch a.page {
	case "pin", "puk", "deleteCard", "backup":
		return "manage"
	case "deleteItem", "clear":
		if a.item().Kind == "fido" {
			return "fido"
		}
		return "certificates"
	case "import", "csr":
		return "certificates"
	}
	return ""
}

// 表单以右栏覆盖在来源页之上，渲染底层页面时继续使用来源页路由。
func (a *App) viewPage() string {
	if isFormPage(a.page) {
		return a.formBase()
	}
	return a.page
}
func (a *App) hasRail() bool {
	if a.Standalone {
		return false
	}
	switch a.viewPage() {
	case "", "manage", "certificates", "certificate", "fido", "ssh", "settings":
		return true
	}
	return false
}
func (a *App) navigate(page string) {
	if a.busy {
		return
	}
	returning := isFormPage(a.page)
	if isFormPage(page) {
		if !isFormPage(a.page) {
			a.formParent = a.page
		}
	} else {
		a.formParent = ""
	}
	a.page = page
	if page == "certificate" && !returning {
		a.expandedFields = map[string]bool{}
	}
	a.message = ""
	a.detail = ""
	a.options = nil
	a.form = V{}
	a.positions["form"] = c.Point{}
	if page == "import" {
		a.form["type"] = "pfx"
	}
	if page == "csr" {
		a.form = V{"bits": "2048", "hash": "SHA256", "DigitalSignature": "1", "Encipherment": "1", "data": "1", "mode": "csr"}
	}
	a.repaint()
}
func (a *App) back() {
	if a.licenseOpen {
		a.licenseOpen = false
		a.repaint()
		return
	}
	if a.restorePrompt != "" {
		a.cancelRestore()
		return
	}
	if a.busy {
		return
	}
	if a.Standalone {
		a.cx.Quit()
		return
	}
	if isFormPage(a.page) {
		a.navigate(a.formBase())
		return
	}
	switch a.page {
	case "certificate":
		a.selected = ""
		a.navigate("certificates")
	case "manage":
		a.card = ""
		a.navigate("")
	case "fido":
		if a.selected != "" {
			a.selectItem("")
		} else {
			a.navigate("")
		}
	case "ssh":
		a.navigate("")
	default:
		a.navigate("")
	}
}
func (a *App) refresh() {
	if a.page == "settings" {
		a.section(a.tab)
	} else if a.page == "ssh" {
		a.scanThen(func() {
			if a.page == "ssh" {
				a.loadSSHCatalog()
			}
		})
	} else if a.hasRail() && a.restorePrompt == "" {
		a.scan()
	}
}
func (a *App) scan() { a.scanThen(nil) }
func (a *App) scanThen(done func()) {
	a.request("scan", nil, func(r b.Result) {
		a.data = r
		if r.Message != "" {
			a.message = r.Message
		}
		if a.filter != "all" && a.filter != "other" && a.cardByID(strings.TrimPrefix(a.filter, "card:")).ID == "" {
			a.filter = "all"
		}
		if a.page == "manage" && a.current().ID == "" {
			a.page, a.card = "", ""
		}
		if a.item().ID == "" {
			a.selected = ""
			if a.page == "certificate" {
				a.page = "certificates"
			}
		}
		a.checked = map[string]bool{}
		if done != nil {
			done()
		}
	})
}
func (a *App) banner() N {
	color := a.accent
	if a.failed {
		color = a.danger
	}
	txt := a.message
	if a.busy {
		txt = a.t("working")
	}
	parts := []N{grow(a.text(txt, 14, color))}
	if !a.busy {
		if a.detail != "" {
			parts = append(parts, a.btn("details", func() { a.showDetail = !a.showDetail; a.repaint() }))
		}
		parts = append(parts, a.btn("msg_set_close", func() { a.message = ""; a.repaint() }))
	}
	body := []N{row(parts...)}
	if a.showDetail {
		body = append(body, a.text(a.detail, 13, a.sub))
	}
	return c.Scroll{Style: S{MaxHeight: c.Pt(180), Background: a.paper}, Children: []N{box(S{Padding: c.Symmetric(10, 20), Gap: 8}, body...)}}
}
func box(s S, n ...N) N { return c.View{Style: s, Children: n} }
func grow(n ...N) N {
	return box(S{FlexGrow: 1, FlexBasis: c.Pt(0), FlexShrink: c.Shrink(1), Gap: 6}, n...)
}
func row(n ...N) N { return box(S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 10}, n...) }
func wrap(n ...N) N {
	return box(S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 8}, n...)
}
func (a *App) scroll(id string, n ...N) N {
	return c.Scroll{ContentOffset: a.positions[id], OnScroll: func(e c.ScrollEvent) { a.positions[id] = e.Offset }, Style: S{FlexGrow: 1, FlexBasis: c.Pt(0)}, Children: []N{box(S{Gap: 14, Padding: c.All(4)}, n...)}}
}
func (a *App) text(v string, size c.Points, color c.Color) N {
	s := S{FontSize: size, Color: color, FontFamily: a.font, FlexShrink: c.Shrink(1)}
	if size >= 16 {
		s.FontWeight = ui.Bold
	}
	return c.Text{Content: v, Style: s}
}
func (a *App) title(s string) N { return a.text(a.t(s), 20, a.ink) }
func (a *App) note(s string) N  { return a.text(a.t(s), 13, a.sub) }
func (a *App) button(id, label, mode string, fn func()) N {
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
	scale := 0.98
	if a.cx.Env().ReduceMotion() {
		scale = 1
	}
	if fn == nil {
		fg = a.sub
		bg = a.bg
		border = a.line
	}
	return ui.Press{Label: label, TestID: id, Scale: scale, Disabled: func() bool { return fn == nil || a.busy }, OnPress: fn, Style: S{Background: bg, Padding: c.Symmetric(6, 13), MinHeight: c.Pt(a.height), CornerRadius: a.control, BorderWidth: 1, BorderColor: border, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter, FlexShrink: c.Shrink(1)}, Children: []N{a.text(label, 14, fg)}}
}
func (a *App) btn(k string, fn func()) N     { return a.button(k, a.t(k), "", fn) }
func (a *App) primary(k string, fn func()) N { return a.button(k, a.t(k), "primary", fn) }
func (a *App) choice(id, label string, on bool, fn func()) N {
	if on {
		return a.button(id, "✓  "+label, "active", fn)
	}
	return a.button(id, label, "", fn)
}
func (a *App) panel(nodes ...N) N {
	s := a.surface()
	s.Padding = c.All(18)
	s.Gap = a.inset + 3
	return box(s, nodes...)
}
func (a *App) field(id, label string, secret bool) N {
	return a.fieldHint(id, label, "", secret)
}
func (a *App) fieldHint(id, label, placeholder string, secret bool) N {
	return box(S{Gap: 6}, a.note(label), c.Input{Label: a.t(label), Placeholder: placeholder, TestID: id, DefaultValue: a.form[id], Masked: secret, Disabled: func() bool { return a.busy }, OnChange: func(text string) { a.form[id] = text }, Style: S{FontFamily: a.font, FontSize: 15, Color: a.ink, Background: a.bg, BorderWidth: 1, BorderColor: a.line, CornerRadius: a.input, MinHeight: c.Pt(a.height), Padding: c.Symmetric(9, 12)}})
}
func (a *App) pair(label, value string) N {
	return c.View{Selectable: true, Style: S{Gap: 4}, Children: []N{a.note(label), a.text(value, 14, a.ink)}}
}
func (a *App) format(k string, v ...any) string { return fmt.Sprintf(a.t(k), v...) }
func (a *App) copy(text string) {
	a.cx.SetClipboard(text)
	a.message = a.t("copied")
	a.failed = false
	a.repaint()
}
