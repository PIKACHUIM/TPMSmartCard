package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (a *App) aboutContent() []N {
	version := strings.TrimSpace(a.config.Version)
	if version == "" {
		version = "1.7.0"
		if st := a.settings.State; st != nil {
			for _, line := range strings.Split(st["summary"], "\n") {
				if parts := strings.Fields(line); len(parts) >= 2 && strings.HasPrefix(parts[len(parts)-1], "v") {
					version = strings.TrimPrefix(parts[len(parts)-1], "v")
				}
			}
		}
	}
	action := func(id, key, mode string) N { return a.button(id, a.t(key), mode, func() { a.setting(id, "") }) }
	logo := c.Image{TestID: "about-logo", Source: c.ImageSource{Data: a.logo}, Style: S{Width: c.Pt(88), Height: c.Pt(88), FlexShrink: c.Shrink(0)}}
	badge := func(id, label string, accent bool) N {
		ink, bg, border := a.sub, a.bg, a.line
		if accent {
			ink, bg, border = a.active, a.soft, a.soft
		}
		return c.View{TestID: id, Style: S{Padding: c.Symmetric(4, 10), CornerRadius: min(a.radius, 8), Background: bg, BorderWidth: 1, BorderColor: border, FlexShrink: c.Shrink(0)}, Children: []N{a.text(label, 12, ink)}}
	}
	title := c.Text{TestID: "about-title", Content: "TPM Virtual Smart Card Manager",
		Style: S{FontSize: 21, FontWeight: ui.Bold, Color: a.ink, FontFamily: a.font, FlexShrink: c.Shrink(1)}}
	versionBadge := badge("about-version", "v"+version, true)
	var titleBlock N
	if a.compact {
		titleBlock = box(S{Gap: 6, AlignItems: c.AlignStart}, title, row(versionBadge))
	} else {
		titleBlock = row(grow(title), versionBadge)
	}
	identity := box(S{Gap: 8, FlexGrow: 1, FlexBasis: c.Pt(0), FlexShrink: c.Shrink(1)},
		titleBlock,
		a.text(a.t("about_description"), 14, a.sub),
		wrap(
			badge("about-badge-author", a.t("msg_set_author")+" · Pikachu Ren", false),
			badge("about-badge-license", "GPL-3.0", false),
			badge("about-badge-url", a.t("msg_set_url")+" · GitHub", false),
		),
	)
	heroBody := box(S{Direction: c.Row, AlignItems: c.AlignCenter, Gap: 16}, logo, identity)
	hero := a.panel(heroBody, wrap(
		action("home", "msg_set_home", "primary"),
		a.button("open-licenses", a.t("about_view_license"), "", a.openLicenses),
	))

	features := []struct {
		icon  symbol
		label string
	}{
		{lucide.CreditCard, "more"}, {lucide.FileBadge, "navCerts"}, {lucide.KeyRound, "navPasskeys"},
		{lucide.Terminal, "navSSHFull"}, {lucide.Archive, "msg_bak_title"}, {lucide.Palette, "msg_set_theme"},
	}
	cols := 3
	if a.compact {
		cols = 2
	}
	var tiles, rows []N
	for i, item := range features {
		tile := box(S{FlexGrow: 1, FlexBasis: c.Pt(0), Direction: c.Row, AlignItems: c.AlignCenter, Gap: 10, Padding: c.Symmetric(10, 12), BorderWidth: 1, BorderColor: a.line, CornerRadius: min(a.radius, 10), Background: a.bg},
			box(S{Padding: c.All(8), CornerRadius: min(a.radius, 8), Background: a.soft}, glyph(item.icon, 18, a.active)),
			grow(a.text(a.t(item.label), 14, a.ink)))
		tiles = append(tiles, tile)
		if (i+1)%cols == 0 || i == len(features)-1 {
			rows = append(rows, box(S{Direction: c.Row, Gap: 8}, tiles...))
			tiles = nil
		}
	}
	featurePanel := a.panel(a.text(a.t("about_features_title"), 16, a.ink), box(S{Gap: 8}, rows...))
	updatePanel := a.panel(
		row(glyph(lucide.RefreshCw, 18, a.active), grow(a.text(a.t("msg_set_update"), 16, a.ink))),
		a.note(a.t("msg_set_version")+": v"+version),
		wrap(action("check", "msg_set_check", ""), action("download", "msg_set_download", "")),
	)
	return []N{hero, featurePanel, updatePanel}
}
func (a *App) licenseTexts() []string {
	type document struct {
		path     string
		licenses bool
	}
	files := []document{
		{"LICENSE", true},
		{"nsgo-LICENSE.txt", true},
		{"lucide-LICENSE.txt", true},
		{filepath.Join("Config", "myfont", "MapleMono-LICENSE.txt"), false},
		{filepath.Join("Config", "myfont", "Sarasa-LICENSE.txt"), false},
	}
	licenseRoot := a.InstallRoot
	if licenseRoot == "" {
		licenseRoot = a.Root
	}
	readLicense := func(doc document) ([]byte, error) {
		if !doc.licenses {
			return os.ReadFile(filepath.Join(a.Root, doc.path))
		}
		candidates := []string{
			filepath.Join(licenseRoot, "licenses", doc.path),
			filepath.Join(a.Root, "licenses", doc.path),
			filepath.Join(a.Root, doc.path),
			filepath.Join(licenseRoot, doc.path),
		}
		var firstErr error
		for _, candidate := range candidates {
			data, err := os.ReadFile(candidate)
			if err == nil {
				return data, nil
			}
			if firstErr == nil {
				firstErr = err
			}
		}
		return nil, firstErr
	}
	const limit = 2 << 20
	var docs []string
	for _, doc := range files {
		data, err := readLicense(doc)
		if err != nil || len(data) == 0 {
			continue
		}
		if len(data) > limit {
			data = data[:limit]
		}
		text := strings.TrimPrefix(string(data), "\ufeff")
		text = strings.ReplaceAll(text, "\r\n", "\n")
		text = strings.ReplaceAll(text, "\r", "\n")
		text = strings.TrimSpace(text)
		if text != "" {
			docs = append(docs, text)
		}
	}
	return docs
}

func (a *App) licenseContent() string {
	docs := a.licenseTexts()
	if len(docs) == 0 {
		return a.t("msg_file_not_found")
	}
	return strings.Join(docs, "\n\n")
}

// splitLicenseHeading separates a license's own centered title block (such as
// "GNU GENERAL PUBLIC LICENSE") from the body, without inventing a heading.
func splitLicenseHeading(text string) (string, string) {
	lines := strings.Split(text, "\n")
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	end := start
	for end < len(lines) && strings.TrimSpace(lines[end]) != "" {
		end++
	}
	if start == end || end-start > 3 {
		return "", strings.TrimSpace(text)
	}
	first := strings.TrimSpace(lines[start])
	if len(first) > 72 || !strings.Contains(strings.ToLower(first), "license") {
		return "", strings.TrimSpace(text)
	}
	heading := make([]string, 0, end-start)
	for _, line := range lines[start:end] {
		heading = append(heading, strings.TrimSpace(line))
	}
	body := strings.TrimSpace(strings.Join(lines[end:], "\n"))
	return strings.Join(heading, "\n"), body
}

func (a *App) openLicenses() {
	a.licenseText = a.licenseContent()
	a.licenseOpen = true
	a.repaint()
}

func (a *App) licenseSections() []N {
	docs := a.licenseTexts()
	if len(docs) == 0 && strings.TrimSpace(a.licenseText) != "" {
		docs = []string{a.licenseText}
	}
	sections := make([]N, 0, len(docs))
	for i, doc := range docs {
		heading, body := splitLicenseHeading(doc)
		var children []N
		if heading != "" {
			children = append(children, c.View{
				TestID: fmt.Sprintf("license-heading-row-%d", i),
				Style:  S{AlignItems: c.AlignCenter},
				Children: []N{c.Text{
					TestID:  fmt.Sprintf("license-heading-%d", i),
					Content: heading,
					Style:   S{FontSize: 14, FontWeight: ui.Bold, Color: a.ink, FontFamily: a.font, TextAlign: c.TextAlignCenter, FlexShrink: c.Shrink(1)},
				}},
			})
		}
		if body != "" {
			children = append(children, c.Text{
				TestID:  fmt.Sprintf("license-body-%d", i),
				Content: body,
				Style:   S{FontSize: 12, Color: a.ink, FontFamily: a.font, FlexShrink: c.Shrink(1)},
			})
		}
		sections = append(sections, c.View{TestID: fmt.Sprintf("license-section-%d", i), Style: S{Gap: 8}, Children: children})
	}
	return sections
}

func (a *App) licenseDialog() N {
	close := func() { a.licenseOpen = false; a.repaint() }
	return ui.Dialog{TestID: "license-dialog", Open: func() bool { return a.licenseOpen },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open && a.licenseOpen {
				close()
			}
		},
		Title: a.t("about_view_license"), TitleStyle: S{FontFamily: a.font},
		Style: S{Width: c.Pt(720), MaxWidth: c.Pct(94), Background: a.paper, CornerRadius: a.radius},
		Children: []N{c.Scroll{Style: S{MaxHeight: c.Pt(480)}, Children: []N{
			c.View{TestID: "license-text", Selectable: true, Style: S{Padding: c.All(4), Gap: 18}, Children: a.licenseSections()},
		}}},
		Footer: []N{a.button("license-close", a.t("msg_set_close"), "", close)},
	}
}
