package ui

import (
	"regexp"
	"strconv"
	"strings"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

var statusCodePattern = regexp.MustCompile(`^\[?0x([0-9a-fA-F]+)\]?$`)
var lengthRulePattern = regexp.MustCompile(`(?i)(min_len|max_len|stored_len)\s*[:=]\s*(\d+)`)
var hexPattern = regexp.MustCompile(`^[0-9a-fA-F]+$`)

// OpenSC PKCS#15 PIN flag bits (pkcs15.h / pkcs15-tool --list-pins).
var pinFlags = []struct {
	mask uint32
	key  string
}{
	{0x0001, "card_state_case_sensitive"},
	{0x0002, "card_state_local"},
	{0x0004, "card_state_change_disabled"},
	{0x0008, "card_state_unblock_disabled"},
	{0x0010, "card_state_initialized"},
	{0x0020, "card_state_needs_padding"},
	{0x0040, "card_state_unblocking_pin"},
	{0x0080, "card_state_so_pin"},
	{0x0100, "card_state_disable_allowed"},
	{0x0200, "card_state_integrity_protected"},
	{0x0400, "card_state_confidentiality_protected"},
	{0x0800, "card_state_exchange_ref_data"},
}

var pinFlagTokens = map[string]uint32{
	"case-sensitive":            0x0001,
	"case_sensitive":            0x0001,
	"local":                     0x0002,
	"change-disabled":           0x0004,
	"change_disabled":           0x0004,
	"unblock-disabled":          0x0008,
	"unblock_disabled":          0x0008,
	"initialized":               0x0010,
	"needs-padding":             0x0020,
	"needs_padding":             0x0020,
	"unblockingpin":             0x0040,
	"unblocking-pin":            0x0040,
	"unblocking_pin":            0x0040,
	"sopin":                     0x0080,
	"so-pin":                    0x0080,
	"so_pin":                    0x0080,
	"disable_allowed":           0x0100,
	"disable-allowed":           0x0100,
	"integrity-protected":       0x0200,
	"integrity_protected":       0x0200,
	"confidentiality-protected": 0x0400,
	"confidentiality_protected": 0x0400,
	"exchangerefdata":           0x0800,
	"exchange-ref-data":         0x0800,
	"exchange_ref_data":         0x0800,
}

var pinStatusTextTokens = map[string]string{
	"present": "card_state_present",
	"absent":  "card_state_absent",
}

type cardStatusBadge struct {
	label  string
	accent bool
	warn   bool
}

// cardStatusBadges turns OpenSC PIN flags such as "[0x12], local, initialized"
// into localized human-readable labels. 0x12 is LOCAL (0x02) + INITIALIZED (0x10).
func (a *App) cardStatusBadges(value string) []cardStatusBadge {
	var flags uint32
	var extras, unknown []string
	seenExtra := map[string]bool{}
	for _, raw := range strings.Split(value, ",") {
		token := strings.TrimSpace(raw)
		if token == "" {
			continue
		}
		if m := statusCodePattern.FindStringSubmatch(token); m != nil {
			if n, err := strconv.ParseUint(m[1], 16, 32); err == nil {
				flags |= uint32(n)
				continue
			}
		}
		if bit, ok := pinFlagTokens[strings.ToLower(token)]; ok {
			flags |= bit
			continue
		}
		if key, ok := pinStatusTextTokens[strings.ToLower(token)]; ok {
			if !seenExtra[key] {
				seenExtra[key] = true
				extras = append(extras, key)
			}
			continue
		}
		unknown = append(unknown, token)
	}
	var result []cardStatusBadge
	if flags != 0 {
		var known uint32
		for _, def := range pinFlags {
			known |= def.mask
			if flags&def.mask == 0 {
				continue
			}
			result = append(result, cardStatusBadge{
				label:  a.t(def.key),
				accent: def.key == "card_state_initialized",
				warn:   def.key == "card_state_change_disabled" || def.key == "card_state_unblock_disabled",
			})
		}
		if flags&^known != 0 {
			result = append(result, cardStatusBadge{label: a.t("card_state_other")})
		}
	}
	for _, key := range extras {
		result = append(result, cardStatusBadge{label: a.t(key), accent: key == "card_state_present", warn: key == "card_state_absent"})
	}
	for _, token := range unknown {
		result = append(result, cardStatusBadge{label: token})
	}
	if len(result) == 0 && strings.TrimSpace(value) != "" {
		result = append(result, cardStatusBadge{label: a.t("card_state_none")})
	}
	return result
}

func (a *App) cardStatusText(value string) string {
	badges := a.cardStatusBadges(value)
	labels := make([]string, 0, len(badges))
	for _, badge := range badges {
		labels = append(labels, badge.label)
	}
	return strings.Join(labels, " · ")
}

func (a *App) statusChip(badge cardStatusBadge, testID string) N {
	ink, bg, border := a.ink, a.muted, a.line
	if badge.accent {
		ink, bg, border = a.active, a.soft, ui.Alpha(a.accent, .28)
	}
	if badge.warn {
		ink, bg, border = a.danger, ui.Alpha(a.danger, .10), ui.Alpha(a.danger, .30)
	}
	return box(S{Padding: c.Symmetric(3, 8), CornerRadius: min(a.radius, 8), Background: bg, BorderWidth: 1, BorderColor: border},
		c.Text{TestID: testID, Content: badge.label, Style: S{FontFamily: a.font, FontSize: 12, Color: ink}})
}

func (a *App) infoChip(pic symbol, label string) N {
	return box(S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 4, Padding: c.Symmetric(3, 8), CornerRadius: min(a.radius, 8), Background: a.muted, BorderWidth: 1, BorderColor: a.line},
		glyph(pic, 13, a.sub), c.Text{Content: label, Style: S{FontFamily: a.font, FontSize: 12, Color: a.sub}})
}

func (a *App) pinRuleText(value string) string {
	labels := map[string]string{"min_len": "card_min_length", "max_len": "card_max_length", "stored_len": "card_stored_length"}
	var parts []string
	seen := map[string]bool{}
	for _, m := range lengthRulePattern.FindAllStringSubmatch(value, -1) {
		key := strings.ToLower(m[1])
		if seen[key] {
			continue
		}
		seen[key] = true
		parts = append(parts, a.t(labels[key])+" "+m[2])
	}
	if len(parts) == 0 {
		return value
	}
	return strings.Join(parts, " · ")
}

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
		badges := a.cardStatusBadges(value)
		var chips []N
		for _, badge := range badges {
			chips = append(chips, a.statusChip(badge, ""))
		}
		if len(chips) > 0 {
			return c.View{TestID: testID, Selectable: true, Style: S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 5}, Children: chips}
		}
	case "sc_length":
		labels := map[string]string{"min_len": "card_min_length", "max_len": "card_max_length", "stored_len": "card_stored_length"}
		var stats []N
		seen := map[string]bool{}
		for _, m := range lengthRulePattern.FindAllStringSubmatch(value, -1) {
			key := strings.ToLower(m[1])
			if seen[key] {
				continue
			}
			seen[key] = true
			stats = append(stats, box(S{Padding: c.Symmetric(6, 9), CornerRadius: min(a.radius, 8), Background: a.bg, BorderWidth: 1, BorderColor: a.line, Gap: 2},
				c.Text{Content: a.t(labels[key]), Style: S{FontFamily: a.font, FontSize: 11, Color: a.sub}},
				c.Text{Content: m[2], Style: S{FontFamily: a.font, FontSize: 17, FontWeight: c.FontWeightSemibold, Color: a.ink}}))
		}
		if len(stats) > 0 {
			return c.View{TestID: testID, Selectable: true, Style: S{Direction: c.Row, AlignItems: c.AlignCenter, Wrap: c.Wrap, Gap: 7}, Children: stats}
		}
	}
	return c.View{TestID: testID, Selectable: true, Style: S{Gap: 2}, Children: []N{a.text(value, 14, a.ink)}}
}
