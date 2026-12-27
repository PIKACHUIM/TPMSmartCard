package ui

import (
	"strings"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// dangerTargetCard 展示危险操作将要作用的对象，便于确认前核对目标。
func (a *App) dangerTargetCard(pic symbol, kind, title, meta string) N {
	icon := box(S{Width: c.Pt(34), Height: c.Pt(34), CornerRadius: min(a.radius, 9), Background: a.paper, BorderWidth: 1, BorderColor: a.line, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter},
		glyph(pic, 18, a.active))
	body := []N{a.note(kind), a.text(title, 15, a.ink)}
	if strings.TrimSpace(meta) != "" {
		body = append(body, a.note(meta))
	}
	return box(S{Background: a.muted, BorderWidth: 1, BorderColor: a.line, CornerRadius: min(a.radius, 10), Padding: c.All(12), Gap: 8},
		row(icon, grow(box(S{Gap: 3}, body...))))
}

// warningCallout 是危险确认的统一提示卡片：警告图标 + 标题 + 说明 + 要点列表。
func (a *App) warningCallout(title, desc string, points []string) N {
	tone := a.danger
	texts := []N{a.text(title, 16, a.ink)}
	if strings.TrimSpace(desc) != "" {
		texts = append(texts, a.text(desc, 13, a.sub))
	}
	children := []N{row(
		box(S{Width: c.Pt(34), Height: c.Pt(34), CornerRadius: min(a.radius, 9), Background: ui.Alpha(tone, .14), AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter},
			glyph(lucide.TriangleAlert, 19, tone)),
		grow(box(S{Gap: 3}, texts...)),
	)}
	if len(points) > 0 {
		items := make([]N, 0, len(points))
		for _, p := range points {
			if strings.TrimSpace(p) == "" {
				continue
			}
			items = append(items, box(S{Direction: c.Row, AlignItems: c.AlignStart, Gap: 8},
				box(S{Width: c.Pt(6), Height: c.Pt(6), CornerRadius: 3, Background: tone, FlexShrink: c.NoShrink, Margin: c.Edges{Top: 6}}),
				grow(a.text(p, 13, a.ink))))
		}
		if len(items) > 0 {
			children = append(children, box(S{Gap: 7}, items...))
		}
	}
	return box(S{Background: ui.Alpha(tone, .06), BorderWidth: 1, BorderColor: ui.Alpha(tone, .32), CornerRadius: min(a.radius, 12), Padding: c.All(14), Gap: 12}, children...)
}

// noticeCallout 是表单内的轻量警示说明，不改变原有输入流程。
func (a *App) noticeCallout(pic symbol, text string) N {
	tone := a.danger
	return box(S{Background: ui.Alpha(tone, .06), BorderWidth: 1, BorderColor: ui.Alpha(tone, .28), CornerRadius: min(a.radius, 10), Padding: c.All(10), Gap: 8},
		row(glyph(pic, 17, tone), grow(a.text(text, 13, a.ink))))
}

// confirmCheck 是统一风格的确认勾选控件（保留 id 与表单状态，测试可继续按原方式操作）。
func (a *App) confirmCheck(id, label string) N {
	checked := a.form[id] == "1"
	mark := lucide.Square
	ink, bg, border := a.sub, a.paper, a.line
	if checked {
		mark, ink, bg, border = lucide.SquareCheck, a.active, a.soft, ui.Alpha(a.accent, .45)
	}
	return ui.Press{TestID: id, Label: label, Selected: func() bool { return a.form[id] == "1" }, Disabled: func() bool { return a.busy },
		OnPress: func() {
			if a.form[id] == "1" {
				delete(a.form, id)
			} else {
				a.form[id] = "1"
			}
			a.repaint()
		},
		Style:    S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 9, Padding: c.Symmetric(9, 11), BorderWidth: 1, BorderColor: border, Background: bg, CornerRadius: min(a.radius, 9)},
		Children: []N{glyph(mark, 18, ink), grow(c.Text{Content: label, Style: S{FontFamily: a.font, FontSize: 13, Color: a.ink}})}}
}

// dangerFooter 统一危险操作对话框的底部按钮布局：取消在左、危险操作靠右。
func (a *App) dangerFooter(cancel func(), actionLabel string, action func()) N {
	return box(S{Direction: c.Row, Wrap: c.Wrap, JustifyContent: c.JustifyEnd, AlignItems: c.AlignCenter, Gap: 8},
		a.btn("msg_cancel", cancel), a.button("remove", actionLabel, "danger", action))
}

// splitParagraphs 把后端返回的确认提示按空行拆成段落，用于结构化展示。
func splitParagraphs(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var out []string
	for _, block := range strings.Split(text, "\n\n") {
		if p := strings.TrimSpace(block); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		if p := strings.TrimSpace(text); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// promptCallout 在还原确认框内展示结构化提示（普通确认用强调色，高风险用警告色）。
func (a *App) promptCallout(text string, danger bool) N {
	tone := a.active
	pic := lucide.Info
	if danger {
		tone, pic = a.danger, lucide.TriangleAlert
	}
	paras := splitParagraphs(text)
	body := make([]N, 0, len(paras))
	for i, p := range paras {
		style := S{FontFamily: a.font, FontSize: 14, Color: a.ink, FlexShrink: c.Shrink(1)}
		if i == 0 {
			style.FontWeight = c.FontWeightSemibold
			if danger {
				style.Color = a.danger
			}
		}
		body = append(body, c.Text{Content: p, Style: style})
	}
	return box(S{Background: ui.Alpha(tone, .07), BorderWidth: 1, BorderColor: ui.Alpha(tone, .32), CornerRadius: min(a.radius, 10), Padding: c.All(12), Gap: 9},
		row(box(S{Width: c.Pt(30), Height: c.Pt(30), CornerRadius: min(a.radius, 8), Background: ui.Alpha(tone, .14), AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter},
			glyph(pic, 17, tone)), grow(box(S{Gap: 7}, body...))))
}
