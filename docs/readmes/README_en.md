<div align="center">

# TPM Virtual Smartcard Manager

_A graphical Windows tool for managing TPM Virtual Smart Cards, certificates, FIDO2 passkeys and SSH2 authentication_

<img src="../public/images/screenshots/cards.png" width="760" alt="TPM Virtual Smartcard Manager - Cards">

TPM-based virtual smart cards offer security close to physical smart cards: the private key is protected by the TPM and is never exported in plaintext

Generate keys and CSRs locally, or deliver certificates securely from the cloud — a replacement for the PIV needs of physical cards such as YubiKey and ePass

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-requirements)

🌐 [Online docs](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [Architecture](../architecture.md) · 💾 [Backup & restore design](../design-backup-restore.md) · 🛠️ [Troubleshooting](../troubleshooting.md) · 🔐 [Security model](../security.md)

English | [简体中文](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/README.md) | [繁體中文](README_zh-Hant.md) | [日本語](README_ja.md) | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | [Français](README_fr.md) | [Italiano](README_it.md) | [Português](README_pt.md) | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## 🖼️ Screenshots

| Cards (list view) | Certificates |
|---|---|
| <img src="../public/images/screenshots/cards.png" width="420" alt="Cards"> | <img src="../public/images/screenshots/certificates.png" width="420" alt="Certificates"> |
| **Certificate details** | **FIDO2 passkeys** |
| <img src="../public/images/screenshots/certificates-detail.png" width="420" alt="Certificate details"> | <img src="../public/images/screenshots/fido.png" width="420" alt="FIDO2 passkeys"> |
| **SSH2 management** | **Settings** |
| <img src="../public/images/screenshots/ssh2.png" width="420" alt="SSH2 management"> | <img src="../public/images/screenshots/settings.png" width="420" alt="Settings"> |
| **Startup settings** | **About** |
| <img src="../public/images/screenshots/settings-startup.png" width="420" alt="Startup settings"> | <img src="../public/images/screenshots/about.png" width="420" alt="About"> |
| **SSH login settings** | **FIDO environment settings** |
| <img src="../public/images/screenshots/settings-ssh.png" width="420" alt="SSH login settings"> | <img src="../public/images/screenshots/settings-fido.png" width="420" alt="FIDO environment settings"> |

Dark theme example:

<img src="../public/images/screenshots/dark.png" width="760" alt="Dark theme">

---

## ✨ Features

### Cards and certificates

* **Virtual / physical smart card management**: create and delete cards, change / reset PIN (PUK and admin key), card details with full-field copy, status and PIN-policy chips; list view is the default and card view can be toggled with a remembered preference; card entries and card-view tiles show **"Certificates N"** and **"Credentials N"** (FIDO credential count) badges, and card details show the FIDO credential count plus a **"Clear credentials on this card"** button (disabled at 0; FIDO credential details keep single-item deletion only); full-card `.tsb` backup and restore with the TSB restore button in the Cards toolbar
* **Certificate management**: certificate list and details, red/orange/green expiry badges, key / digest / signature algorithm display, certificate usage parsing, copy every field, create CSR (CSR / self-signed), export certificates, open the Windows certificate viewer, PFX / P7B certificate import
* **Secure cloud delivery**: generate key + CSR locally and get it signed, or receive the private key / certificate securely from the cloud (pickup code PBKDF2-HMAC-SHA256 derivation + AES-256-CBC, or X25519 key exchange + AES-256-CBC)

### FIDO2 and SSH2

* **FIDO2 passkeys**: use the native Windows Security PIN prompt directly (no custom PIN input box); credential management / single deletion (the clear entry is in card details), card selection + PIN registration window, and automatic refresh of the FIDO credentials page; FIDO environment status and management, driver status detection
* **SSH2 management**: registrable certificate list, filter by smart card, enable-registered-SSH-service switch, copy public key, show system certificates, SSH settings / reload; the SSH login settings page uses a status badge + metric cards (certificate / available keys) + copyable Git ssh and authorized_keys info rows + grouped action buttons + toggle cards with short descriptions; the main app has a built-in SSH agent (OpenSSH named pipe), and x64 packages also ship the optional `resources/SSHCardAgent.exe` for Pageant-compatible scenarios

### Settings and experience

* **Language & appearance**: 11 languages (Simplified Chinese / Traditional Chinese / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español), light / dark / transparent modes, system default / Sarasa Gothic SC / Maple Mono CN fonts (system default by default)
* **Startup settings**: auto-start the app via a Windows service at sign-in (no UAC prompt); auto-start the WinSSH agent; new **"Auto-start FIDO service"** switch (off by default; when enabled, a highest-privilege logon scheduled task `TPMSmartCardFido` starts the built-in FIDO runtime and registers the USB/IP virtual device without UAC; turning it off removes the task and stops the service); OpenSC installation and localization
* **Settings pages**: SSH login, TPM status, FIDO environment (status badge + 4 metric cards for service / driver / device runtime / auto-start + action button group + log copy + option cards + collapsible troubleshooting), About (left-aligned logo / version / author / core features / homepage / open-source license viewer with centered license headings and no `===== TPMSmartCard =====` banner)
* **UI experience**: list and card view switching with remembered preferences on all four pages (Cards / Certificates / FIDO / SSH2; list view is the default); full-page loading state at startup; strict single instance; runs as administrator; default window 1600×960; light / dark / transparent themes; collapsible/expandable sidebar with no hover details on nav items; messages appear as copyable bottom-right floating toast bubbles (short messages auto-dismiss after 5 seconds and pause on hover; warnings / errors / long messages stay until closed; each has copy and close); warning / confirmation dialogs use a warning icon + title + bullet list + confirm checkbox (rewritten wording for card deletion, credential clearing, TSB restore, PIN and SSH); automatic refresh on the FIDO credentials page

### Backup and restore

* **Full-card backup**: package a card into a `.tsb` (card data + device registry + TPM key index + device properties + DPAPI plaintext)
* **Same-TPM restore**: a backup can only be restored on the **same TPM** (reinstalling Windows on that machine works; **another machine does not**, and **a deleted card cannot be restored**)
* **Restore diagnostics**: after a restore the tool checks the device node / PC/SC reader / DPAPI layers and reports an actionable verdict with logs

---

## 🚀 Quick start

1. Download the matching package from [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases):
   * x64 installer: `TPMSmartCard-v<version>-winnt-x64-setup.exe` (rolling prerelease: `TPMSmartCard-beta-winnt-x64-setup.exe`)
   * x64 portable zip: `TPMSmartCard-v<version>-winnt-x64-green.zip` (or `TPMSmartCard-beta-winnt-x64-green.zip`)
   * arm64 packages: `TPMSmartCard-v<version>-winnt-arm64-setup.exe` / `TPMSmartCard-v<version>-winnt-arm64-green.zip`
2. For the installer, follow the wizard (optional OpenSC, SSH agent, FIDO2 components and service-based auto-start; you can enable them later in Settings → Startup); for the portable zip, extract it to a writable folder and run `SmartCardAPP.exe`, **allowing the UAC prompt to start as administrator**;
3. The app runs as administrator with **strict single-instance** behavior: create a card on the Cards page → import or generate a certificate on the Certificates page → (optional) manage passkeys and SSH login on the FIDO / SSH2 pages;
4. Backup: select a card on the Cards page and back it up to a `.tsb`; Restore: select a `.tsb` and restore;
5. Language, theme, auto-start (app / WinSSH agent / FIDO service), OpenSC, SSH, TPM / FIDO environment and About are all under Settings.

> [!IMPORTANT]
> **Creating / deleting a virtual smart card cannot be done inside a Remote Desktop (Terminal Services) session**; Windows rejects it with `0x800704d3`.
>
> Use the local console, or connect with `mstsc /admin`.

> [!TIP]
> The [OpenSC](https://github.com/OpenSC/OpenSC/releases) tools needed for reading cards are **bundled with the app** (the `resources/OpenSC` folder next to the program),
> so no separate installation is required; the system-wide OpenSC component in the installer is optional and only benefits other software (PKCS#11 clients, physical-card minidrivers, etc.).

---

## 🧩 Requirements

| Item | Requirement |
|---|---|
| OS | **Windows 10 1703 (Build 15063)+ x64** or **Windows 11 ARM64** (native arm64 package; **administrator rights required for card operations**) |
| Hardware | TPM 1.2 / 2.0 or later |
| System components | `tpmvscmgr`, `certutil` (bundled with Windows) |
| Package layout | `SmartCardAPP.exe` at the root + `resources/` (OpenSC, Config, Import, x64 Fido and SSHCardAgent.exe) + `licenses/`; the app includes the SSH agent and FIDO environment management, and the installer can configure service-based auto-start (`SmartCardAPP.exe --service`) |

> Windows 7 / 8 / 8.1 and x86 (32-bit) are no longer supported; Python-frozen builds and the `-compat` package have been removed.

---

## 🏗️ Architecture

| Aspect | Value |
|---|---|
| Language / runtime | **Go 1.27.5+**, single pure-Go desktop app (`CGO_ENABLED=0`); UI powered by **nsgo v0.7.0** |
| UI | nsgo native GUI (layouts, themes and text driven by `resources/Config/*.json` and `resources/Config/locales/*.json`) |
| Card operations | `tpmvscmgr` + OpenSC + native Go PnP / SetupAPI / DPAPI / crypto implementation |
| Backup and restore | native Go `.tsb` (zip) packaging and restore with DPAPI encryption and token impersonation (`desktop/internal/backend/tsb_*.go`) |
| Packaging | single entry point `desktop/package.go` (outputs `artifacts/package/win-x64`, arm64: `artifacts/package/win-arm64`) plus Inno Setup 6.5+ installer |
| Localization | `resources/Config/locales/*.json` + `resources/Config/desktop.json`, 11 languages |

> This repository is a pure Go single-process implementation with no Python dependency: all legacy Python code, tests, build scripts and dependency manifests have been removed, and release packages contain no Python runtime or `*.py` files.

---

## 🛠️ Development and building

Requirements: Go **1.27.5+** on Windows. The packager requires that the output directory **does not exist yet** (delete the old one before rebuilding).

```powershell
# 1. Build the pure Go package (the only packaging entry point; run inside desktop/)
cd desktop
$env:TPMSMART_VERSION = "2.1"   # optional: two-part version such as 2.1 / v2.1; defaults to 2.0
go run package.go -out ../artifacts/package/win-x64   # optional: -arch amd64|arm64
cd ..

# 2. (Optional) Build the Inno Setup installer (requires Inno Setup 6.5+)
powershell -File scripts\Build-Installer.ps1
```

The version is always a two-part number `X.Y` and Git tags carry a `v` (e.g. `v2.1`); `desktop/package.go` rejects three-part versions.

Package contents: `SmartCardAPP.exe` at the root; under `resources/`: `Config/`, `OpenSC/`, architecture-specific `Import/` (including `TPMImport.exe`), x64-only `resources/Fido/` (`fido-go.exe` + `usbip/`, without `src/`) and `SSHCardAgent.exe`; under `licenses/`: `LICENSE`, `nsgo-LICENSE.txt`, `nsgo-NOTICE.txt`, `lucide-LICENSE.txt`. arm64 packages omit `SSHCardAgent.exe` and the `resources/Fido/` runtime.

The installer default output is `TPMSmartCard-v<version>-winnt-x64-setup.exe`, rolling prerelease is `TPMSmartCard-beta-winnt-x64-setup.exe`, and arm64 uses `winnt-arm64`. The main binary manifest requires administrator rights (`requireAdministrator`), and `--service` is used for service-based auto-start.

* Full development guide (running, packaging, signing, CI, on-device debugging): [development guide](../dev-guide.md)
* Module layout and responsibilities: [architecture](../architecture.md)

---

## 💾 Backup and restore

A usable TPM Virtual Smart Card consists of **five parts**, and a `.tsb` captures all of them:

| Part | Content | If missing |
|---|---|---|
| Card data folder | `Tpm\<store GUID>\` (card filesystem and key / PIN maps) | Card has no content |
| Device registry | `ROOT\SMARTCARDREADER\<instance>` and related keys | Device node cannot be created |
| TPM key index | `*.PCPKEY` (3 candidate folders) | Driver cannot find the card keys |
| Device properties | card name, card GUID, store binding (ACL-protected; registry export cannot read them) | Reader is not published to PC/SC |
| DPAPI plaintext | plaintext of `keymaps` / `pinmaps` / `pinpolicy` / `blobs\*` (re-encrypted on the target machine) | Certificates and private key do not show up |

> [!WARNING]
> Because the last item is included, a `.tsb` is **equivalent to card key material**: keep it safe offline and never put it into version control, cloud drives or chat tools.
>
> On restore the tool re-encrypts it with the target machine's DPAPI before writing it back; keep the card name, PIN, PUK and admin key safe as well.

Other notes:

* **Preconditions**: the **same TPM** is required (a clean reinstall on that machine works; another machine or another TPM does not)
* Deleting a card removes its persistent TPM key, and **even a backup cannot bring it back** afterwards;
* After a restore you **may need to restart the device (driver) or reboot Windows** before the card appears in the reader list;

---

## ❓ FAQ

> **Q: Why does creating a card fail inside a Remote Desktop session with `0x800704d3`?**
>
> A: Windows forbids creating / deleting virtual smart cards in a Terminal Services session. Use the local console, or connect with `mstsc /admin`.
>
> **Q: Can a backup be restored on another machine?**
>
> A: **No.** A backup only applies to the **same TPM**: it works after reinstalling Windows on that machine, but not on another machine or another TPM; and a **deleted card cannot be restored** (deleting a card removes its persistent TPM key). If the card does not appear after a restore, restart the device or reboot first.
>
> **Q: After a restore the card does not show up. What should I do?**
>
> A: **Restart first**: the card may need a device (driver) restart or a system reboot before it appears in the reader list. If it still does not appear, read the three-layer verdict in the restore log (device node / reader / DPAPI): the usual causes are a backup made by an older version or missing card identity properties.
>
> **Q: After a restore the reader does not appear, or certificates do not show up. What now?**
>
> A: Read the three-layer verdict in the restore log (device node / reader / DPAPI); follow the [troubleshooting guide](../troubleshooting.md) step by step, or attach the log to an issue.
>
> **Q: Does it need a network connection?**
>
> A: Everything works offline except "cloud certificate delivery" and "check for updates".
>
> **Q: The certificate chain reports `CERT_E_CHAINING`?**
>
> A: The issuing intermediate CA is not installed on this machine — import it into the trusted root/intermediate store.

---

## 🤝 Support

* 🐛 **Bugs or feature requests**: open an [issue](https://github.com/PIKACHUIM/TPMSmartCard/issues) (please attach the logs under `%APPDATA%\TPMSmartCard\logs\`)
* 💬 **Usage questions**: also welcome in the issue tracker

---

## 📄 License

This project is released under the **GPL-3.0** license. See [LICENSE](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE).

## 🙏 Referenced projects

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) — open source smart card tools and middleware
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. [buptczq/WinCryptSSHAgent](https://github.com/buptczq/WinCryptSSHAgent) — reference for the built-in Go SSH agent
