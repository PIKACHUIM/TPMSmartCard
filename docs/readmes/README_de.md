<div align="center">

# TPM Virtual-Smartcard-Manager

_Ein grafisches Windows-Werkzeug zum Verwalten virtueller TPM-Smartcards, Zertifikate, FIDO2-Passkeys und SSH2-Authentifizierung_

<img src="../public/images/screenshots/cards.png" width="760" alt="TPM Virtual-Smartcard-Manager - Karten">

Virtuelle Smartcards auf TPM-Basis bieten eine Sicherheit, die physischen Karten nahekommt: Der private Schlüssel wird vom TPM geschützt und niemals im Klartext exportiert

Schlüssel und CSR lassen sich lokal erzeugen, Zertifikate sicher aus der Cloud bereitstellen – als Ersatz für die PIV-Nutzung physischer Karten wie YubiKey oder ePass

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-anforderungen)

🌐 [Online-Dokumentation](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [Architektur](../architecture.md) · 💾 [Entwurf Sicherung/Wiederherstellung](../design-backup-restore.md) · 🛠️ [Fehlerbehebung](../troubleshooting.md) · 🔐 [Sicherheitsmodell](../security.md)

[English](README_en.md) | [简体中文](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/README.md) | [繁體中文](README_zh-Hant.md) | [日本語](README_ja.md) | [한국어](README_ko.md)<br>Deutsch | [Français](README_fr.md) | [Italiano](README_it.md) | [Português](README_pt.md) | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## 🖼️ Screenshots

| Karten (Listenansicht) | Zertifikate |
|---|---|
| <img src="../public/images/screenshots/cards.png" width="420" alt="Karten"> | <img src="../public/images/screenshots/certificates.png" width="420" alt="Zertifikate"> |
| **Zertifikatsdetails** | **FIDO2-Passkeys** |
| <img src="../public/images/screenshots/certificates-detail.png" width="420" alt="Zertifikatsdetails"> | <img src="../public/images/screenshots/fido.png" width="420" alt="FIDO2-Passkeys"> |
| **SSH2-Verwaltung** | **Systemeinstellungen** |
| <img src="../public/images/screenshots/ssh2.png" width="420" alt="SSH2-Verwaltung"> | <img src="../public/images/screenshots/settings.png" width="420" alt="Systemeinstellungen"> |
| **Starteinstellungen** | **Über das Programm** |
| <img src="../public/images/screenshots/settings-startup.png" width="420" alt="Starteinstellungen"> | <img src="../public/images/screenshots/about.png" width="420" alt="Über das Programm"> |
| **SSH-Anmeldeeinstellungen** | **FIDO-Umgebungseinstellungen** |
| <img src="../public/images/screenshots/settings-ssh.png" width="420" alt="SSH-Anmeldeeinstellungen"> | <img src="../public/images/screenshots/settings-fido.png" width="420" alt="FIDO-Umgebungseinstellungen"> |

Beispiel für das dunkle Design:

<img src="../public/images/screenshots/dark.png" width="760" alt="Dunkles Design">

---

## ✨ Funktionen

### Karten und Zertifikate

* **Verwaltung virtueller / physischer Smartcards**: Karten erstellen und löschen, PIN ändern / zurücksetzen (PUK und Administratorschlüssel), Karten-Details mit Kopieren aller Felder, Status- und PIN-Richtlinien-Chips; Listenansicht ist Standard, Kartenansicht ist umschaltbar (Auswahl wird gemerkt); Karteneinträge und Kartenansicht zeigen **„Zertifikate N“** und **„Anmeldedaten N“** (Anzahl der FIDO-Anmeldedaten); Karten-Details zeigen die Anzahl der FIDO-Anmeldedaten und die Schaltfläche **„Anmeldedaten dieser Karte löschen“** (bei 0 deaktiviert; FIDO-Anmeldedaten-Details behalten nur das Löschen einzelner Einträge); vollständige `.tsb`-Kartensicherung und -Wiederherstellung mit Schaltfläche zum Wiederherstellen in der Karten-Symbolleiste
* **Zertifikatsverwaltung**: Zertifikatsliste und -details, rote/orange/grüne Ablauf-Badges, Anzeige von Schlüssel- / Digest- / Signaturalgorithmus, Auswertung der Zertifikatsverwendung, Kopieren aller Felder, CSR erstellen (CSR / selbstsigniert), Zertifikate exportieren, Windows-Zertifikatsanzeige öffnen, PFX- / P7B-Import
* **Sichere Cloud-Bereitstellung**: Schlüssel + CSR lokal erzeugen und signieren lassen oder privaten Schlüssel / Zertifikat sicher aus der Cloud beziehen (Abholcode mit PBKDF2-HMAC-SHA256-Ableitung + AES-256-CBC oder X25519-Schlüsselaustausch + AES-256-CBC)

### FIDO2 und SSH2

* **FIDO2-Passkeys**: direkte Nutzung der nativen Windows-Sicherheits-PIN-Abfrage (kein eigenes PIN-Feld); Anmeldedaten-Verwaltung / Löschen einzelner Einträge (Löschen gesamt in den Karten-Details), Fenster zur Kartenauswahl + PIN-Registrierung, automatische Aktualisierung der FIDO-Anmeldedaten-Seite; Status und Verwaltung der FIDO-Umgebung, Treiberstatusprüfung
* **SSH2-Verwaltung**: Liste registrierbarer Zertifikate, Filter nach Smartcard, Schalter zum Aktivieren des registrierten SSH-Dienstes, Kopieren des öffentlichen Schlüssels, Systemzertifikate anzeigen, SSH-Einstellungen / Neu laden; die Seite „SSH-Anmeldung“ nutzt Status-Badge + Kennzahlenkarten (Zertifikat / verfügbare Schlüssel) + kopierbare Zeilen für Git-ssh und authorized_keys + gruppierte Aktionsschaltflächen + Schalterkarten mit Kurzbeschreibung; integrierter SSH-Agent (OpenSSH-Named-Pipe) im Hauptprogramm, x64-Pakete enthalten zusätzlich das optionale `resources/SSHCardAgent.exe` für Pageant-kompatible Szenarien

### Einstellungen und Bedienung

* **Sprache und Aussehen**: 11 Sprachen (简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español), Hell- / Dunkel- / Transparentmodus, Schriftarten Systemstandard / Sarasa Gothic SC / Maple Mono CN (standardmäßig Systemeinstellung)
* **Starteinstellungen**: automatischer Start der App bei der Anmeldung über einen Windows-Dienst (ohne UAC-Abfrage); automatischer Start des WinSSH-Agents; neuer Schalter **„FIDO-Dienst automatisch starten“** (standardmäßig aus; wenn aktiviert, startet die Anmelde-Aufgabenplanung mit höchsten Rechten `TPMSmartCardFido` die integrierte FIDO-Laufzeit und registriert das virtuelle USB/IP-Gerät ohne UAC; beim Ausschalten werden Aufgabe entfernt und Dienst beendet); OpenSC-Installation und -Lokalisierung
* **Einstellungsseiten**: SSH-Anmeldung, TPM-Status, FIDO-Umgebung (Status-Badge + 4 Kennzahlenkarten für Dienst / Treiber / Geräteseite / Autostart + Aktionsgruppe + Protokollkopie + Optionskarten + einklappbare Fehlerbehebung), Über das Programm (linksbündiges Logo / Version / Autor / Kernfunktionen / Homepage / Open-Source-Lizenzanzeige mit zentrierten Lizenzüberschriften und ohne `===== TPMSmartCard =====`-Titel)
* **Bedienung**: Listen- und Kartenansicht mit gemerkter Auswahl auf allen vier Seiten (Karten / Zertifikate / FIDO / SSH2; Standard ist Liste); ganzseitiger Ladezustand beim Start; strikte Einzelinstanz; Ausführung als Administrator; Standardfenster 1600×960; helles / dunkles / transparentes Design; Seitenleiste ein-/ausklappbar, keine Hover-Details mehr an Navigationseinträgen; Meldungen erscheinen als kopierbare schwebende Toast-Blasen unten rechts (kurze Meldungen verschwinden nach 5 Sekunden und pausieren beim Hovern; Warnungen / Fehler / lange Meldungen bleiben bis zum Schließen; jede mit Kopieren und Schließen); Warn- / Bestätigungsdialoge mit Warnsymbol + Titel + Stichpunktliste + Bestätigungshäkchen (neu formulierte Texte für Karten löschen, Anmeldedaten löschen, TSB-Wiederherstellung, PIN und SSH); automatische Aktualisierung der FIDO-Anmeldedaten-Seite

### Sicherung und Wiederherstellung

* **Vollständige Kartensicherung**: packt eine Karte in eine `.tsb`-Datei (Kartendaten + Geräteregistrierung + TPM-Schlüsselindex + Geräteeigenschaften + DPAPI-Klartext)
* **Wiederherstellung nur auf demselben TPM**: eine Sicherung lässt sich ausschließlich auf dem **selben TPM** wiederherstellen (Neuinstallation von Windows auf diesem Rechner: ja; **anderer Rechner: nein**, und **eine gelöschte Karte kann nicht wiederhergestellt werden**)
* **Diagnose der Wiederherstellung**: nach der Wiederherstellung prüft das Werkzeug die drei Ebenen Geräteknoten / PC/SC-Leser / DPAPI und liefert eine umsetzbare Schlussfolgerung samt Protokoll

---

## 🚀 Schnellstart

1. Laden Sie das passende Paket von [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases) herunter:
   * x64-Installer: `TPMSmartCard-v<Version>-winnt-x64-setup.exe` (Rolling-Prerelease: `TPMSmartCard-beta-winnt-x64-setup.exe`)
   * x64-Portable-ZIP: `TPMSmartCard-v<Version>-winnt-x64-green.zip` (oder `TPMSmartCard-beta-winnt-x64-green.zip`)
   * arm64-Pakete: `TPMSmartCard-v<Version>-winnt-arm64-setup.exe` / `TPMSmartCard-v<Version>-winnt-arm64-green.zip`
2. Installer: dem Assistenten folgen (OpenSC, SSH-Agent, FIDO2-Komponenten und dienstbasierter Autostart optional; später unter Einstellungen → Starteinstellungen aktivierbar). Portable ZIP: in einen beschreibbaren Ordner entpacken und `SmartCardAPP.exe` starten, **die UAC-Abfrage zum Start als Administrator zulassen**;
3. Das Programm läuft als Administrator mit **strikter Einzelinstanz**: Karte auf der Seite „Karten“ erstellen → Zertifikat auf der Seite „Zertifikate“ importieren oder erzeugen → (optional) Passkeys und SSH-Anmeldung auf den Seiten „FIDO“ / „SSH2“ verwalten;
4. Sicherung: auf der Karten-Seite eine Karte auswählen und als `.tsb` sichern; Wiederherstellung: `.tsb` auswählen und wiederherstellen;
5. Sprache, Design, Autostart (App / WinSSH-Agent / FIDO-Dienst), OpenSC, SSH, TPM- / FIDO-Umgebung und „Über das Programm“ finden Sie unter „Einstellungen“.

> [!IMPORTANT]
> **Virtuelle Smartcards können nicht in einer Sitzung für Remotedesktop (Terminaldienste) erstellt oder gelöscht werden**; Windows lehnt dies mit `0x800704d3` ab.
>
> Verwenden Sie die lokale Konsole oder verbinden Sie sich mit `mstsc /admin`.

> [!TIP]
> Die zum Lesen der Karten benötigten [OpenSC](https://github.com/OpenSC/OpenSC/releases)-Werkzeuge sind **im Programm enthalten** (Ordner `resources/OpenSC` neben dem Programm),
> eine separate Installation ist also nicht nötig; die systemweite OpenSC-Komponente im Installationsprogramm ist optional und nützt nur anderer Software (PKCS#11-Clients, Minidriver für physische Karten usw.).

---

## 🧩 Anforderungen

| Punkt | Anforderung |
|---|---|
| System | **Windows 10 1703 (Build 15063) oder höher x64** oder **Windows 11 ARM64** (natives arm64-Paket; **für Kartenoperationen sind Administratorrechte erforderlich**) |
| Hardware | TPM 1.2 / 2.0 oder höher |
| Systemkomponenten | `tpmvscmgr`, `certutil` (in Windows enthalten) |
| Paketaufbau | `SmartCardAPP.exe` im Wurzelverzeichnis + `resources/` (OpenSC, Config, Import, x64 Fido und SSHCardAgent.exe) + `licenses/`; das Hauptprogramm enthält SSH-Agent und FIDO-Umgebungsverwaltung, der Installer kann dienstbasierten Autostart (`SmartCardAPP.exe --service`) einrichten |

> Windows 7 / 8 / 8.1 und x86 (32 Bit) werden nicht mehr unterstützt; auch die Python-gefrorenen Builds und das `-compat`-Kompatibilitätspaket wurden entfernt.

---

## 🏗️ Architektur

| Aspekt | Wert |
|---|---|
| Sprache / Laufzeit | **Go 1.27.5+**, eine einzige reine Go-Desktop-App (`CGO_ENABLED=0`); UI mit **nsgo v0.7.0** |
| Oberfläche | nsgo native GUI (Layouts, Themes und Texte über `resources/Config/*.json` und `resources/Config/locales/*.json`) |
| Kartenoperationen | `tpmvscmgr` + OpenSC + native Go-Implementierung von PnP / SetupAPI / DPAPI / Krypto |
| Sicherung und Wiederherstellung | natives Go-`.tsb`-Format (ZIP), Wiederherstellung sowie DPAPI-Ver-/Entschlüsselung und Token-Impersonation (`desktop/internal/backend/tsb_*.go`) |
| Paketierung | einziger Einstieg `desktop/package.go` (Ausgabe `artifacts/package/win-x64`, arm64: `artifacts/package/win-arm64`) plus Inno-Setup-6.5+-Installer |
| Lokalisierung | `resources/Config/locales/*.json` + `resources/Config/desktop.json`, 11 Sprachen |

> Dieses Repository ist eine reine Go-Einzelprozess-Implementierung ohne Python-Abhängigkeit: Der gesamte alte Python-Code, Tests, Build-Skripte und Abhängigkeitslisten wurden entfernt; Release-Pakete enthalten weder Python-Laufzeit noch `*.py`-Dateien.

---

## 🛠️ Entwicklung und Build

Voraussetzung: Go **1.27.5+** unter Windows. Der Packager verlangt, dass das Ausgabeverzeichnis **noch nicht existiert** (vor einem erneuten Build das alte Verzeichnis löschen).

```powershell
# 1. Reines Go-Paket erzeugen (einziger Paketierungseinstieg; im Ordner desktop/ ausführen)
cd desktop
$env:TPMSMART_VERSION = "2.1"   # optional: zweiteilige Version wie 2.1 / v2.1; Standard 2.0
go run package.go -out ../artifacts/package/win-x64   # optional: -arch amd64|arm64 (arm64 nutzt ../artifacts/package/win-arm64)
cd ..

# 2. (Optional) Inno-Setup-Installer bauen (erfordert Inno Setup 6.5+)
powershell -File scripts\Build-Installer.ps1
```

Die Version ist stets eine zweiteilige Zahl `X.Y`, Git-Tags tragen ein `v` (z. B. `v2.1`); `desktop/package.go` lehnt dreiteilige Versionen ab.

Paketinhalt: `SmartCardAPP.exe` im Wurzelverzeichnis; unter `resources/`: `Config/`, `OpenSC/`, architekturspezifisches `Import/` (mit `TPMImport.exe`), nur für x64 `resources/Fido/` (`fido-go.exe` + `usbip/`, ohne `src/`) und `SSHCardAgent.exe`; unter `licenses/`: `LICENSE`, `nsgo-LICENSE.txt`, `nsgo-NOTICE.txt`, `lucide-LICENSE.txt`. arm64-Pakete lassen `SSHCardAgent.exe` und die `resources/Fido/`-Laufzeit weg.

Die Standardausgabe des Installers ist `TPMSmartCard-v<Version>-winnt-x64-setup.exe`, das Rolling-Prerelease `TPMSmartCard-beta-winnt-x64-setup.exe`, arm64 nutzt `winnt-arm64`. Das Manifest der Hauptanwendung verlangt Administratorrechte (`requireAdministrator`), `--service` dient dem dienstbasierten Autostart.

* Vollständige Entwicklungsanleitung (Ausführen, Paketieren, Signieren, CI, Debugging auf echter Hardware): [Entwicklungsanleitung](../dev-guide.md)
* Codestruktur und Aufgaben der Module: [Architektur](../architecture.md)

---

## 💾 Sicherung und Wiederherstellung

Eine nutzbare virtuelle TPM-Smartcard besteht aus **fünf Teilen**, und die `.tsb`-Datei enthält alle:

| Teil | Inhalt | Wenn er fehlt |
|---|---|---|
| Karten-Datenordner | `Tpm\<store GUID>\` (Dateisystem der Karte sowie Schlüssel-/PIN-Zuordnungen) | Karte ohne Inhalt |
| Geräteregistrierung | `ROOT\SMARTCARDREADER\<Instanz>` und zugehörige Schlüssel | Geräteknoten lässt sich nicht erstellen |
| TPM-Schlüsselindex | `*.PCPKEY` (3 mögliche Ordner) | Treiber findet die Kartenschlüssel nicht |
| Geräteeigenschaften | Kartenname, Karten-GUID, Store-Bindung (ACL-geschützt; Registrierungsexport liest sie nicht) | Leser wird nicht an PC/SC veröffentlicht |
| DPAPI-Klartext | Klartext von `keymaps` / `pinmaps` / `pinpolicy` / `blobs\*` (wird auf dem Zielrechner neu verschlüsselt) | Zertifikate und privater Schlüssel erscheinen nicht |

> [!WARNING]
> Da der letzte Punkt enthalten ist, **entspricht eine `.tsb`-Datei dem Schlüsselmaterial der Karte**: bewahren Sie sie offline auf und legen Sie sie nicht in Versionsverwaltung, Cloud-Speicher oder Chat-Tools ab.
>
> Bei der Wiederherstellung verschlüsselt das Werkzeug sie mit dem DPAPI des Zielrechners neu, bevor sie zurückgeschrieben wird; bewahren Sie ebenso Kartenname, PIN, PUK und Administratorschlüssel auf.

Weitere Hinweise:

* **Voraussetzungen**: es muss dasselbe **TPM** sein (Neuinstallation auf diesem Rechner: ja; anderer Rechner oder anderes TPM: nein)
* Beim Löschen einer Karte wird auch ihr persistenter TPM-Schlüssel entfernt; **danach hilft auch eine Sicherung nicht mehr**;
* Nach der Wiederherstellung **kann ein Neustart des Geräts (Treibers) oder von Windows nötig sein**, bis die Karte in der Leserliste erscheint;

---

## ❓ Häufige Fragen

> **F: Warum schlägt das Erstellen einer Karte in einer Remotedesktop-Sitzung mit `0x800704d3` fehl?**
>
> A: Windows verbietet das Erstellen / Löschen virtueller Smartcards in einer Terminaldienstesitzung. Nutzen Sie die lokale Konsole oder `mstsc /admin`.
>
> **F: Kann eine Sicherung auf einem anderen Rechner wiederhergestellt werden?**
>
> A: **Nein.** Eine Sicherung gilt nur für dasselbe **TPM**: nach einer Neuinstallation auf diesem Rechner ja, auf einem anderen Rechner oder mit einem anderen TPM nein; eine **gelöschte Karte kann nicht wiederhergestellt werden** (beim Löschen wird ihr persistenter TPM-Schlüssel entfernt). Erscheint die Karte nach der Wiederherstellung nicht, starten Sie zuerst das Gerät bzw. das System neu.
>
> **F: Die Karte erscheint nach der Wiederherstellung nicht – was tun?**
>
> A: **Zuerst neu starten**: Die Karte erscheint unter Umständen erst nach einem **Neustart des Geräts (Treibers) oder von Windows** in der Leserliste. Erscheint sie danach immer noch nicht, sehen Sie das dreistufige Urteil im Protokoll an (Geräteknoten / Leser / DPAPI): meist liegt es an einer Sicherung aus einer älteren Version oder an fehlenden Identitätseigenschaften der Karte.
>
> **F: Nach der Wiederherstellung erscheint kein Leser oder keine Zertifikate – was tun?**
>
> A: Sehen Sie sich das dreistufige Urteil im Protokoll an (Geräteknoten / Leser / DPAPI); folgen Sie der [Fehlerbehebungsanleitung](../troubleshooting.md) oder hängen Sie das Protokoll an ein Issue an.
>
> **F: Ist eine Netzwerkverbindung nötig?**
>
> A: Alles funktioniert offline, außer der „Zertifikatsbereitstellung aus der Cloud“ und „nach Updates suchen“.
>
> **F: Die Zertifikatskette meldet `CERT_E_CHAINING`.**
>
> A: Die ausstellende Zwischen-CA ist auf diesem Rechner nicht installiert; importieren Sie sie in den Speicher für vertrauenswürdige Stamm-/Zwischenzertifikate.

---

## 🤝 Support

* 🐛 **Fehler oder Funktionswünsche**: bitte ein [Issue](https://github.com/PIKACHUIM/TPMSmartCard/issues) öffnen (Protokolle aus `%APPDATA%\TPMSmartCard\logs\` anhängen)
* 💬 **Fragen zur Nutzung**: ebenfalls willkommen in den Issues

---

## 📄 Lizenz

Dieses Projekt steht unter der **GPL-3.0**-Lizenz. Siehe [LICENSE](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE).

## 🙏 Referenzierte Projekte

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) — Open-Source-Werkzeuge und Middleware für Smartcards
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. [buptczq/WinCryptSSHAgent](https://github.com/buptczq/WinCryptSSHAgent) — Referenz für den integrierten SSH-Agent (Go)
