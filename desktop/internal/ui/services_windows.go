package ui

import (
	"fmt"
	"strconv"
	"strings"

	c "github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	b "tpmsmartcard/desktop/internal/backend"
)

func (a *App) serviceNotice() N {
	return a.panel(box(S{AlignItems: c.AlignCenter, Gap: 12, Padding: c.Symmetric(24, 16)},
		box(S{Padding: c.All(12), CornerRadius: min(a.radius, 12), Background: a.soft}, glyph(lucide.Terminal, 24, a.active)),
		a.text(a.t("serviceUnavailable"), 14, a.ink)))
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
	})
}
func (a *App) sshCatalogRow(i int, it b.Item) N {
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
	identity := row(glyph(lucide.FileBadge, 20, a.active), grow(a.text(it.Name, 15, a.ink), a.note(strings.Join(meta, " · "))))
	var line N = row(grow(identity), controls)
	if a.narrow {
		line = box(S{Gap: 10}, identity, controls)
	}
	return box(S{Padding: c.Symmetric(12, 2)}, line)
}
func (a *App) sshPage() N {
	header := a.panel(
		row(glyph(lucide.Terminal, 18, a.active), grow(a.text(a.t("navSSHFull"), 16, a.ink)),
			a.button("ssh-settings", a.t("ssh_settings"), "", func() { a.section("ssh") }),
			a.button("ssh-refresh", a.t("b_ing"), "", a.refresh)),
		a.note("ssh_cert_tip"),
		a.separator(),
		a.switchRow("ssh-show-system", "ssh_show_system", a.sshShowSystem, func(v bool) {
			a.sshShowSystem = v
			a.loadSSHCatalog()
		}),
	)
	if !a.sshLoaded {
		var pending N = a.note("working")
		if !a.busy {
			pending = a.panel(row(grow(a.note("ssh_no_certs")), a.button("ssh-retry", a.t("retry"), "", a.loadSSHCatalog)))
		}
		return a.workspace("navSSHFull", a.scroll("ssh-service", header, pending))
	}
	items := a.ssh.Items
	enabled := 0
	for _, it := range items {
		if it.Registered {
			enabled++
		}
	}
	rows := []N{row(glyph(lucide.KeyRound, 18, a.active), grow(a.text(fmt.Sprintf("%s  ·  %d / %d", a.t("ssh_cert_count"), enabled, len(items)), 16, a.ink)))}
	if len(items) == 0 {
		rows = append(rows, a.separator(), box(S{Padding: c.All(20), AlignItems: c.AlignCenter}, a.note("ssh_no_certs")))
	}
	for i, it := range items {
		rows = append(rows, a.separator(), a.sshCatalogRow(i, it))
	}
	list := a.panel(rows...)
	return a.workspace("navSSHFull", a.scroll("ssh-service", header, list))
}
