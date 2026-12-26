package ui

import (
	"regexp"
	"strings"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

var statusCodePattern = regexp.MustCompile(`^\[?0x([0-9a-fA-F]+)\]?$`)
var lengthRulePattern = regexp.MustCompile(`(?i)(min_len|max_len|stored_len)\s*[:=]\s*(\d+)`)
var hexPattern = regexp.MustCompile(`^[0-9a-fA-F]+$`)

func (a *App) cardValueNode(key, value string) N {
	testID := "card-value-" + key
	switch key {
	case "card_list":
		return c.View{TestID: testID, Selectable: true, Style: S{Direction: c.Row, AlignItems: c.AlignCenter},
			Children: []N{box(S{Padding: c.Symmetric(4, 10), CornerRadius: min(a.radius, 8), Background: a.soft},
				c.Text{Content: "#" + strings.TrimPrefix(value, "#"), Style: S{FontFamily: a.font, FontSize: 16, FontWeight: c.FontWeightSemibold, Color: a.active}})}}
	case "card_uuid":
		clean := strings.TrimSpace(value)
		if len(clean) > 8 && hexPattern.MatchString(clean) {
			var groups []N
			for i := 0; i < len(clean); i += 8 {
				end := min(i+8, len(clean))
				groups = append(groups, c.Text{Content: clean[i:end], Style: S{FontFamily: a.font, FontSize: 13, Color: a.ink}})
			}
			return c.View{TestID: testID, Selectable: true, Style: S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 6}, Children: groups}
		}
	case "card_path":
		parts := strings.FieldsFunc(value, func(r rune) bool { return r == '\\' || r == '/' })
		if len(parts) > 1 {
			var partsNodes []N
			for i, part := range parts {
				if i > 0 {
					partsNodes = append(partsNodes, glyph(lucide.ChevronRight, 12, a.sub))
				}
				partsNodes = append(partsNodes, box(S{Padding: c.Symmetric(3, 6), CornerRadius: min(a.radius, 6), Background: a.bg, BorderWidth: 1, BorderColor: a.line}, c.Text{Content: part, Style: S{FontFamily: a.font, FontSize: 12, Color: a.ink}}))
			}
			return c.View{TestID: testID, Selectable: true, Style: S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 3}, Children: partsNodes}
		}
	case "sc_status":
		var chips []N
		for _, raw := range strings.Split(value, ",") {
			token := strings.TrimSpace(raw)
			if token == "" {
				continue
			}
			label := token
			accent := false
			if m := statusCodePattern.FindStringSubmatch(token); m != nil {
				label = a.t("card_state_code") + "  0x" + strings.ToUpper(m[1])
				accent = true
			} else {
				switch strings.ToLower(token) {
				case "local":
					label = a.t("card_state_local")
				case "initialized":
					label = a.t("card_state_initialized")
				case "present":
					label = a.t("card_state_present")
				case "absent":
					label = a.t("card_state_absent")
				}
			}
			ink, bg, border := a.ink, a.bg, a.line
			if accent {
				ink, bg, border = a.active, a.soft, a.soft
			}
			chips = append(chips, box(S{Padding: c.Symmetric(4, 8), CornerRadius: min(a.radius, 8), Background: bg, BorderWidth: 1, BorderColor: border},
				c.Text{Content: label, Style: S{FontFamily: a.font, FontSize: 12, Color: ink}}))
		}
		if len(chips) > 0 {
			return c.View{TestID: testID, Selectable: true, Style: S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 5}, Children: chips}
		}
	case "sc_length":
		labels := map[string]string{"min_len": "card_min_length", "max_len": "card_max_length", "stored_len": "card_stored_length"}
		var stats []N
		seen := map[string]bool{}
		for _, m := range lengthRulePattern.FindAllStringSubmatch(value, -1) {
			if seen[m[1]] {
				continue
			}
			seen[m[1]] = true
			stats = append(stats, box(S{Padding: c.Symmetric(6, 9), CornerRadius: min(a.radius, 8), Background: a.bg, BorderWidth: 1, BorderColor: a.line, Gap: 2},
				c.Text{Content: a.t(labels[m[1]]), Style: S{FontFamily: a.font, FontSize: 11, Color: a.sub}},
				c.Text{Content: m[2], Style: S{FontFamily: a.font, FontSize: 17, FontWeight: c.FontWeightSemibold, Color: a.ink}}))
		}
		if len(stats) > 0 {
			return c.View{TestID: testID, Selectable: true, Style: S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 7}, Children: stats}
		}
	}
	return c.View{TestID: testID, Selectable: true, Style: S{Gap: 2}, Children: []N{a.text(value, 14, a.ink)}}
}
