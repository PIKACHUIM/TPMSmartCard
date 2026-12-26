<div align="center">

# TPM Virtual Smartcard Manager

_A graphical tool for creating and managing TPM Virtual Smart Cards on Windows_

<img src="../Images/20261016-184916.png" width="760" alt="TPM Virtual Smartcard Manager">



TPM-based virtual smart cards offer security close to physical smart cards: the private key is protected by the TPM and is never exported in plaintext

Generate keys and CSRs locally, or deliver certificates securely from the cloud — a replacement for the PIV needs of physical cards such as YubiKey and ePass


[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](../LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-requirements)

🌐 [Online docs](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [Architecture](../docs/architecture.md) · 💾 [Backup & restore design](../docs/design-backup-restore.md) · 🛠️ [Troubleshooting](../docs/troubleshooting.md) · 🔐 [Security model](../docs/security.md)

English | [简体中文](../README.md) | [繁體中文](README_zh-Hant.md) | [日本語](README_ja.md) | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | [Français](README_fr.md) | [Italiano](README_it.md) | [Português](README_pt.md) | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## ✨ Features

### Cards and credentials

* **Virtual smart cards**: create and delete cards; change or reset PIN, PUK and admin key
* **Certificates and keys**: import, delete and inspect X.509 certificates and on-card key objects; view certificate chains and key usages
* **Generation and delivery**: generate key + CSR locally and get it signed, or receive certificates securely from the cloud (X25519 key agreement + AES encryption)

### Backup and restore

* **Full-card backup**: package a card into a `.tsb` (card data + device registry + TPM key index + device properties + DPAPI plaintext)
* **Same-TPM restore**: a backup can only be restored on the **same TPM** (reinstalling Windows on that machine works; **another machine / another TPM does not**, and **a deleted card cannot be restored**)
* DPAPI data is decrypted when backing up and re-encrypted with the local master key when restoring (see [backup & restore design](../docs/design-backup-restore.md))
* **Restore diagnostics**: after a restore the tool checks the device node / PC-SC reader / DPAPI layers and reports an actionable verdict with logs

### Scenarios and tools

* **SSH2 login**: built-in SSH agent (OpenSSH named pipe) with the on-card private key; x64 packages also include the optional `resources/SSHCardAgent.exe`
* **Environment helpers**: install / start OpenSC and the SSH agent, inspect TPM status, export certificates and public keys
* **Localized UI**: 11 languages (Simplified Chinese / Traditional Chinese / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español)

---

## 🚀 Quick start

1. Download `TPMSmartCard-*-setup.exe` (or the portable zip) from [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases) and install it;
2. **Run as administrator** (registering card devices and reading/writing system folders require administrator rights);
3. Create a card in "Card Management" → import or generate a certificate → (optional) install and start the SSH agent in "System Settings";
4. Backup: select a card → Backup to get a `.tsb`; Restore: select a `.tsb` → Restore.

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
| Bundled components | Under `resources/`: OpenSC tools, `Import` (.NET certificate import tool with `TPMImport.exe`) and `Config`; SSH agent is built into the main app; x64 packages also include `resources/SSHCardAgent.exe` and the `resources/Fido/` runtime (`fido-go.exe`, `usbip/`); license files under `licenses/` |

> Windows 7 / 8 / 8.1 and x86 (32-bit) are no longer supported; Python-frozen builds and the `-compat` package have been removed.

---

## 🏗️ Architecture

| Aspect | Value |
|---|---|
| Language / runtime | **Go 1.27.5+**, single pure-Go desktop app (`CGO_ENABLED=0`); UI powered by **nsgo v0.7.0** |
| UI | nsgo native GUI (layouts, themes and text driven by `resources/Config/*.json` and `resources/Config/locales/*.json`) |
| Card operations | `tpmvscmgr` + OpenSC + native Go PnP / SetupAPI / DPAPI / crypto implementation |
| Backup and restore | native Go `.tsb` (zip) packaging and restore with DPAPI encryption and token impersonation (`desktop/internal/backend/tsb_*.go`) |
| Packaging | single entry point `desktop/package.go` (outputs `build/package/win-x64`, arm64: `build/package/win-arm64`) plus Inno Setup 6.5+ installer |
| Localization | `resources/Config/locales/*.json` + `resources/Config/desktop.json`, 11 languages |

> This repository is a pure Go single-process implementation with no Python dependency: all legacy Python code, tests, build scripts and dependency manifests have been removed, and release packages contain no Python runtime or `*.py` files.

---

## 🛠️ Development and building

Requirements: Go **1.27.5+** on Windows. The packager requires that the output directory **does not exist yet** (delete the old one before rebuilding).

```powershell
# 1. Build the pure Go package (the only packaging entry point; run inside desktop/)
cd desktop
$env:TPMSMART_VERSION = "2.1"   # optional: two-part version such as 2.1 / v2.1; defaults to 2.0
go run package.go -out ../build/package/win-x64   # optional: -arch amd64|arm64
cd ..

# 2. (Optional) Build the Inno Setup installer (requires Inno Setup 6.5+)
powershell -File Builds\Build-Installer.ps1
```

Package contents: `SmartCardAPP.exe` at the root; under `resources/`: `Config/`, `OpenSC/`, architecture-specific `Import/` (including `TPMImport.exe`), x64-only `Fido/` (`fido-go.exe` + `usbip/`, without `src/`) and `SSHCardAgent.exe`; under `licenses/`: `LICENSE`, `nsgo-LICENSE.txt`, `nsgo-NOTICE.txt`, `lucide-LICENSE.txt`. arm64 packages omit `SSHCardAgent.exe` and the `Fido/` runtime.

* Full development guide (running, packaging, signing, CI, on-device debugging): [development guide](../docs/dev-guide.md)
* Module layout and responsibilities: [architecture](../docs/architecture.md)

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
> A: **No.** A backup only applies to the **same TPM**: it works after reinstalling Windows on that machine, but not on another machine or another TPM; and a **deleted card**
>
> **cannot be restored** (deleting a card removes its persistent TPM key). If the card does not appear after a restore, restart the device or reboot first.
>
> **Q: After a restore the card does not show up. What should I do?**
>
> A: **Restart first**: the card may need a device (driver) restart or a system reboot before it appears in the reader list. If it still does not appear,
>
> read the three-layer verdict in the restore log (device node / reader / DPAPI): the usual causes are a backup made by an older version or missing card identity properties.
>
> **Q: After a restore the reader does not appear, or certificates do not show up. What now?**
>
> A: Read the three-layer verdict in the restore log (device node / reader / DPAPI). The most common causes are a backup made by an older version or missing card identity properties;
>
> follow the [troubleshooting guide](../docs/troubleshooting.md) step by step, or attach the log to an issue.
>
> **Q: Does it need a network connection?**
>
> A: Everything works offline except "cloud certificate delivery".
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

This project is released under the **GPL-3.0** license. See [LICENSE](../LICENSE).

## 🙏 Referenced projects

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) — open source smart card tools and middleware
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. WinCryptSSHAgent — an SSH agent backed by smart card private keys



