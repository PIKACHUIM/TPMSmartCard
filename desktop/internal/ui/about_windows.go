package ui

import (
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
	logo := c.Image{TestID: "about-logo", Source: c.ImageSource{Data: a.logo}, Style: S{Width: c.Pt(88), Height: c.Pt(88)}}
	badge := func(label string, accent bool) N {
		ink, bg, border := a.sub, a.bg, a.line
		if accent {
			ink, bg, border = a.active, a.soft, a.soft
		}
		return box(S{Padding: c.Symmetric(4, 10), CornerRadius: min(a.radius, 8), Background: bg, BorderWidth: 1, BorderColor: border}, a.text(label, 12, ink))
	}
	identity := box(S{Gap: 8, FlexGrow: 1},
		row(grow(a.text("TPM Virtual Smart Card Manager", 21, a.ink)), badge("v"+version, true)),
		a.text(a.t("about_description"), 14, a.sub),
		wrap(badge(a.t("msg_set_author")+" · Pikachu Ren", false), badge("GPL-3.0", false), badge(a.t("msg_set_url")+" · GitHub", false)),
	)
	var heroBody N = row(grow(identity), logo)
	if a.compact {
		heroBody = box(S{Gap: 12}, row(logo), identity)
	}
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
func (a *App) licenseContent() string {
	type document struct {
		name     string
		path     string
		licenses bool
	}
	files := []document{
		{"TPMSmartCard", "LICENSE", true},
		{"nsgo", "nsgo-LICENSE.txt", true},
		{"Lucide Icons", "lucide-LICENSE.txt", true},
		{"Maple Mono CN", filepath.Join("Config", "myfont", "MapleMono-LICENSE.txt"), false},
		{"Sarasa UI SC", filepath.Join("Config", "myfont", "Sarasa-LICENSE.txt"), false},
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
	var out strings.Builder
	const limit = 2 << 20
	for _, doc := range files {
		data, err := readLicense(doc)
		if err != nil || len(data) == 0 {
			continue
		}
		if len(data) > limit {
			data = data[:limit]
		}
		if out.Len() > 0 {
			out.WriteString("\n\n")
		}
		out.WriteString("===== " + doc.name + " =====\n\n")
		out.WriteString(strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")))
	}
	if out.Len() == 0 {
		return a.t("msg_file_not_found")
	}
	return out.String()
}
func (a *App) openLicenses() {
	a.licenseText = a.licenseContent()
	a.licenseOpen = true
	a.repaint()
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
			c.View{TestID: "license-text", Selectable: true, Style: S{Padding: c.All(4)}, Children: []N{a.text(a.licenseText, 12, a.ink)}},
		}}},
		Footer: []N{a.button("license-close", a.t("msg_set_close"), "", close)},
	}
}
