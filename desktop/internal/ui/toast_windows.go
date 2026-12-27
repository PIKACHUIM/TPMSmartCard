package ui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// toastKind 决定气泡的图标与强调色。
type toastKind uint8

const (
	toastInfo toastKind = iota
	toastSuccess
	toastWarning
	toastError
)

const (
	toastLimit           = 3
	toastShortDuration   = 5 * time.Second
	toastCopyFeedback    = 1500 * time.Millisecond
	toastWidth           = 380
	toastBodyMaxHeight   = 220
	toastDetailMaxHeight = 160
	toastLongRunes       = 120
	toastLongLines       = 2
)

// toastItem 是一条可复制、可关闭的悬浮消息；Duration <= 0 表示需手动关闭。
type toastItem struct {
	ID         int
	Kind       toastKind
	Title      string
	Body       string
	Detail     string
	ShowDetail bool
	Copied     bool
	Hover      bool
	Duration   time.Duration
	Remaining  time.Duration
	Deadline   time.Time
	stop       func() bool
}

// CopyText 返回完整消息文本：标题/名称 + 正文 + 展开的详细信息，保持原有换行。
func (t *toastItem) CopyText() string {
	parts := make([]string, 0, 3)
	if s := strings.TrimSpace(t.Title); s != "" {
		parts = append(parts, s)
	}
	if s := strings.TrimSpace(t.Body); s != "" {
		parts = append(parts, s)
	}
	if s := strings.TrimSpace(t.Detail); s != "" {
		parts = append(parts, s)
	}
	return strings.Join(parts, "\n")
}

func toastLong(body, detail string) bool {
	text := strings.TrimSpace(body)
	lines := strings.Count(text, "\n")
	if lines > toastLongLines || utf8.RuneCountInString(text) > toastLongRunes {
		return true
	}
	return utf8.RuneCountInString(strings.TrimSpace(detail)) > toastLongRunes
}

func toastLooksWarning(msg string) bool {
	lower := strings.ToLower(msg)
	for _, marker := range []string{"警告", "提醒：", "提醒:", "失败", "错误", "不可用", "未找到", "warning", "failed", "error"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func (a *App) toastTitle(kind toastKind) string {
	switch kind {
	case toastSuccess:
		return a.t("done")
	case toastWarning:
		return a.t("warn")
	case toastError:
		return a.t("fail")
	}
	return a.t("msg_info")
}

func (a *App) toastColor(kind toastKind) c.Color {
	dark := a.cx != nil && a.cx.Dark()
	switch kind {
	case toastSuccess:
		if dark {
			return c.RGB(0x66d9a3)
		}
		return c.RGB(0x15804f)
	case toastWarning:
		if dark {
			return c.RGB(0xf0c45a)
		}
		return c.RGB(0xa8620b)
	case toastError:
		return a.danger
	}
	return a.active
}

func toastIcon(kind toastKind) symbol {
	switch kind {
	case toastSuccess:
		return lucide.CircleCheck
	case toastWarning:
		return lucide.TriangleAlert
	case toastError:
		return lucide.CircleX
	}
	return lucide.Info
}

// notify 追加一条悬浮气泡；相同内容会刷新旧气泡，超过上限时替换最旧一条。
func (a *App) notify(kind toastKind, title, body, detail string) int {
	body = strings.TrimSpace(body)
	detail = strings.TrimSpace(detail)
	title = strings.TrimSpace(title)
	if title == "" {
		title = a.toastTitle(kind)
	}
	a.toastSeq++
	t := &toastItem{ID: a.toastSeq, Kind: kind, Title: title, Body: body, Detail: detail}
	switch {
	case kind == toastError || kind == toastWarning:
		t.Duration = -1
	case toastLong(body, detail):
		t.Duration = -1
	default:
		t.Duration = toastShortDuration
	}
	for i, old := range a.toasts {
		if old.Kind == kind && old.Title == title && old.Body == body && old.Detail == detail {
			a.dropToastAt(i)
			break
		}
	}
	for len(a.toasts) >= toastLimit {
		a.dropToastAt(0)
	}
	a.toasts = append(a.toasts, t)
	if t.Duration > 0 && a.cx != nil {
		t.Remaining = t.Duration
		a.armToast(t)
	}
	a.repaint()
	return t.ID
}

func (a *App) notifyResult(body, detail string) int {
	if toastLooksWarning(body) {
		return a.notify(toastWarning, a.t("warn"), body, detail)
	}
	return a.notify(toastSuccess, a.t("done"), body, detail)
}

func (a *App) notifyInfo(body, detail string) int {
	if toastLooksWarning(body) {
		return a.notify(toastWarning, a.t("warn"), body, detail)
	}
	return a.notify(toastInfo, a.t("msg_info"), body, detail)
}

func (a *App) armToast(t *toastItem) {
	if t.Duration <= 0 || a.cx == nil {
		return
	}
	if t.Remaining <= 0 {
		t.Remaining = t.Duration
	}
	t.Deadline = a.cx.Now().Add(t.Remaining)
	id := t.ID
	t.stop = a.cx.AfterFunc(t.Remaining, func() { a.expireToast(id) })
}

func (a *App) expireToast(id int) {
	t := a.findToast(id)
	if t == nil || t.Hover {
		return
	}
	t.stop = nil
	a.removeToast(id)
}

func (a *App) findToast(id int) *toastItem {
	for _, t := range a.toasts {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (a *App) dropToastAt(i int) {
	if i < 0 || i >= len(a.toasts) {
		return
	}
	if a.toasts[i].stop != nil {
		a.toasts[i].stop()
		a.toasts[i].stop = nil
	}
	a.toasts = append(a.toasts[:i], a.toasts[i+1:]...)
}

func (a *App) removeToast(id int) {
	for i, t := range a.toasts {
		if t.ID == id {
			a.dropToastAt(i)
			a.repaint()
			return
		}
	}
}

func (a *App) pauseToast(id int) {
	t := a.findToast(id)
	if t == nil || t.Duration <= 0 || t.Hover {
		return
	}
	t.Hover = true
	if t.stop != nil {
		t.stop()
		t.stop = nil
	}
	if a.cx != nil && !t.Deadline.IsZero() {
		t.Remaining = t.Deadline.Sub(a.cx.Now())
		if t.Remaining < 0 {
			t.Remaining = 0
		}
	}
}

func (a *App) resumeToast(id int) {
	t := a.findToast(id)
	if t == nil || !t.Hover {
		return
	}
	t.Hover = false
	if t.Duration <= 0 || a.cx == nil {
		return
	}
	if t.Remaining <= 0 {
		a.removeToast(id)
		return
	}
	if t.stop != nil {
		t.stop()
	}
	a.armToast(t)
}

// copyToast 复制一条气泡的完整文本，并短暂把复制按钮切换成对勾。
func (a *App) copyToast(id int) {
	t := a.findToast(id)
	if t == nil {
		return
	}
	if a.cx != nil {
		a.cx.SetClipboard(t.CopyText())
		a.cx.AfterFunc(toastCopyFeedback, func() {
			if cur := a.findToast(id); cur != nil && cur.Copied {
				cur.Copied = false
				a.repaint()
			}
		})
	}
	t.Copied = true
	a.repaint()
}

func (a *App) toastLayer() N {
	if len(a.toasts) == 0 {
		return nil
	}
	items := make([]N, 0, len(a.toasts))
	for _, t := range a.toasts {
		items = append(items, a.toastView(t))
	}
	return c.View{
		TestID:        "toast-layer",
		PointerEvents: c.PointerEventsBoxNone,
		Style: S{
			Position:       c.Absolute,
			Left:           c.Pt(0),
			Top:            c.Pt(0),
			Width:          c.Pct(100),
			Height:         c.Pct(100),
			ZIndex:         80,
			Padding:        c.All(16),
			Direction:      c.Column,
			JustifyContent: c.JustifyEnd,
			AlignItems:     c.AlignEnd,
			Gap:            10,
		},
		Children: items,
	}
}

func (a *App) toastView(t *toastItem) N {
	tint := a.toastColor(t.Kind)
	style := a.surface()
	style.Width = c.Pt(toastWidth)
	style.MaxWidth = c.Pct(100)
	style.Padding = c.Symmetric(11, 13)
	style.Gap = 8
	style.CornerRadius = min(max(a.radius, 10), 14)
	style.BorderWidth = 1
	style.BorderColor = ui.Alpha(tint, 0.35)
	style.Shadows = []c.BoxShadow{{Offset: c.Point{X: 0, Y: 4}, Blur: 18, Color: c.RGBA(0x000000, 0.18)}}
	if a.transparent() {
		style.Background = ui.Alpha(a.paper, 0.92)
		style.BackdropFilters = []c.Filter{c.Blur(16)}
	}

	title := c.Text{
		TestID:  fmt.Sprintf("toast-%d-title", t.ID),
		Content: t.Title,
		Style:   S{FontFamily: a.font, FontSize: 14, FontWeight: ui.Bold, Color: tint, FlexShrink: c.Shrink(1)},
	}
	copyIcon, copyTint, copyTip := lucide.Copy, a.sub, a.t("copy")
	if t.Copied {
		copyIcon, copyTint, copyTip = lucide.Check, tint, a.t("copied")
	}
	copyID := fmt.Sprintf("toast-%d-copy", t.ID)
	copyButton := ui.Press{
		TestID:   copyID,
		Label:    copyTip,
		Tooltip:  a.text(copyTip, 13, a.ink),
		OnPress:  func() { a.copyToast(t.ID) },
		Style:    S{Padding: c.All(5), CornerRadius: min(a.control, 8)},
		Children: []N{glyph(copyIcon, 16, copyTint)},
	}
	closeButton := ui.Press{
		TestID:   fmt.Sprintf("toast-%d-close", t.ID),
		Label:    a.t("msg_set_close"),
		Tooltip:  a.text(a.t("msg_set_close"), 13, a.ink),
		OnPress:  func() { a.removeToast(t.ID) },
		Style:    S{Padding: c.All(5), CornerRadius: min(a.control, 8)},
		Children: []N{glyph(lucide.X, 16, a.sub)},
	}
	header := box(S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 7},
		glyph(toastIcon(t.Kind), 18, tint), grow(title), copyButton, closeButton)

	body := []N{header}
	if strings.TrimSpace(t.Body) != "" {
		text := c.Text{
			TestID:  fmt.Sprintf("toast-%d-body", t.ID),
			Content: t.Body,
			Style:   S{FontFamily: a.font, FontSize: 13, Color: a.ink, FlexShrink: c.Shrink(1), MaxWidth: c.Pct(100)},
		}
		body = append(body, c.Scroll{
			Style:    S{MaxHeight: c.Pt(toastBodyMaxHeight), FlexShrink: c.Shrink(1)},
			Children: []N{box(S{MinWidth: c.Pt(0)}, text)},
		})
	}
	if strings.TrimSpace(t.Detail) != "" {
		chevron := lucide.ChevronDown
		if t.ShowDetail {
			chevron = lucide.ChevronUp
		}
		detailID := fmt.Sprintf("toast-%d-detail", t.ID)
		toggle := ui.Press{
			TestID:   detailID,
			Label:    a.t("details"),
			OnPress:  func() { t.ShowDetail = !t.ShowDetail; a.repaint() },
			Style:    S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 4, Padding: c.Symmetric(2, 0), AlignSelf: c.AlignStart},
			Children: []N{glyph(chevron, 14, a.sub), a.text(a.t("details"), 13, a.sub)},
		}
		body = append(body, toggle)
		if t.ShowDetail {
			text := c.Text{
				TestID:  fmt.Sprintf("toast-%d-detail-text", t.ID),
				Content: t.Detail,
				Style:   S{FontFamily: a.font, FontSize: 12, Color: a.sub, FlexShrink: c.Shrink(1), MaxWidth: c.Pct(100)},
			}
			body = append(body, c.Scroll{
				Style:    S{MaxHeight: c.Pt(toastDetailMaxHeight), FlexShrink: c.Shrink(1)},
				Children: []N{box(S{MinWidth: c.Pt(0)}, text)},
			})
		}
	}

	id := t.ID
	return c.View{
		TestID:       fmt.Sprintf("toast-%d", id),
		Style:        style,
		OnMouseEnter: func(c.MouseEvent) { a.pauseToast(id) },
		OnMouseLeave: func(c.MouseEvent) { a.resumeToast(id) },
		Children:     body,
	}
}

// busyPill 是请求处理中的悬浮提示，不推挤页面布局。
func (a *App) busyPill() N {
	if a.cx == nil || !a.busy || a.loading {
		return nil
	}
	left := c.Points(20)
	if a.hasRail() {
		left += a.railWidth()
	}
	style := a.surface()
	style.Position = c.Absolute
	style.Left = c.Pt(left)
	style.Bottom = c.Pt(16)
	style.ZIndex = 70
	style.Padding = c.Symmetric(7, 12)
	style.CornerRadius = min(max(a.radius, 8), 18)
	return c.View{
		TestID:        "app-busy",
		PointerEvents: c.PointerEventsNone,
		Style:         style,
		Children:      []N{a.text(a.t("working"), 13, a.sub)},
	}
}
