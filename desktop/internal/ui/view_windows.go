package ui

import (
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"maps"
)

const (
	viewList  = "list"
	viewCards = "cards"
)

// viewMode returns the saved list/card preference; anything unexpected falls
// back to the full-width list layout.
func (a *App) viewMode() string {
	if a.config.Prefs["view"] == viewCards {
		return viewCards
	}
	return viewList
}

func (a *App) setViewMode(mode string) {
	if mode != viewCards {
		mode = viewList
	}
	if a.busy || a.viewMode() == mode {
		return
	}
	// Apply immediately, then persist through the existing appearance prefs.
	prefs := maps.Clone(a.config.Prefs)
	if prefs == nil {
		prefs = V{}
	}
	prefs["view"] = mode
	a.config.Prefs = prefs
	a.repaint()
	a.preference("view", mode)
}

func (a *App) viewToggle() N {
	seg := func(id, key string, pic symbol, mode string) N {
		active := a.viewMode() == mode
		bg, ink := c.Transparent, a.sub
		if active {
			bg, ink = a.accent, a.on
		}
		label := a.t(key)
		return ui.Press{
			TestID: id, Label: label, Selected: func() bool { return a.viewMode() == mode },
			Disabled: func() bool { return a.busy }, OnPress: func() { a.setViewMode(mode) },
			Tooltip:  a.note(label),
			Style:    S{Width: c.Pt(30), Height: c.Pt(30), CornerRadius: min(a.control, 8), Background: bg, AlignItems: c.AlignCenter, JustifyContent: c.JustifyCenter},
			Children: []N{glyph(pic, 17, ink)},
		}
	}
	return c.View{
		TestID: "view-toggle",
		Style:  S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 2, Padding: c.All(2), Background: a.muted, BorderWidth: 1, BorderColor: a.line, CornerRadius: min(a.radius, 10), FlexShrink: c.NoShrink},
		Children: []N{
			seg("view-list", "view_list", lucide.List, viewList),
			seg("view-cards", "view_cards", lucide.LayoutGrid, viewCards),
		},
	}
}

func (a *App) pageWidth() c.Points {
	if a.cx == nil {
		return 960
	}
	return c.Points(a.cx.Env().Window().Width) - c.Points(a.railWidth()) - 2*c.Points(a.workspacePadding())
}

func (a *App) gridWidth(avail c.Points, count int) (c.Points, int) {
	gap := c.Points(12)
	cols := 2
	if a.compact || avail < 760 {
		cols = 1
	} else if avail >= 1280 && count > 2 {
		cols = 3
	}
	width := (avail - gap*c.Points(cols-1) - c.Points(4)) / c.Points(cols)
	if width < 220 {
		width = max(avail-c.Points(4), c.Points(220))
	}
	return width, cols
}

// grid builds a wrapping, width-aware card grid. The callback receives the
// computed card width so every page keeps the same adaptive columns.
func (a *App) grid(avail c.Points, count int, build func(i int, width c.Points) N) N {
	width, _ := a.gridWidth(avail, count)
	items := make([]N, 0, count)
	for i := 0; i < count; i++ {
		items = append(items, build(i, width))
	}
	return box(S{Direction: c.Row, Wrap: c.Wrap, AlignItems: c.AlignStart, Gap: 12}, items...)
}

// pageBody keeps the 14px gap between each page toolbar and its list.
func (a *App) pageBody(toolbar, list N) N {
	return a.pageBodyAs("", toolbar, list)
}

func (a *App) pageBodyAs(id string, toolbar, list N) N {
	return c.View{TestID: id, Style: S{FlexGrow: 1, FlexBasis: c.Pt(0), MinWidth: c.Pt(0), MinHeight: c.Pt(0), Gap: 14}, Children: []N{toolbar, list}}
}

func (a *App) listPanel(surface bool, offsetKey string, content ...N) N {
	style := S{FlexGrow: 1, FlexBasis: c.Pt(0), MinWidth: c.Pt(0), MinHeight: c.Pt(0)}
	if surface {
		style = a.surface()
		style.FlexGrow = 1
		style.FlexBasis = c.Pt(0)
		style.MinWidth = c.Pt(0)
		style.MinHeight = c.Pt(0)
	}
	return c.View{TestID: "page-list", Style: style, Children: []N{
		c.Scroll{ContentOffset: a.positions[offsetKey], OnScroll: func(e c.ScrollEvent) { a.positions[offsetKey] = e.Offset }, Style: S{FlexGrow: 1, FlexBasis: c.Pt(0)}, Children: content},
	}}
}
