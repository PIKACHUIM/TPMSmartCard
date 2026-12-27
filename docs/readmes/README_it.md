<div align="center">

# Gestore di Smart Card Virtuali TPM

_Uno strumento grafico per Windows per gestire smart card virtuali TPM, certificati, passkey FIDO2 e autenticazione SSH2_

<img src="../public/images/screenshots/cards.png" width="760" alt="Gestore di Smart Card Virtuali TPM - Card">

Le smart card virtuali basate su TPM offrono una sicurezza vicina a quella delle smart card fisiche: la chiave privata è protetta dal TPM e non viene mai esportata in chiaro

Consente di generare chiavi e CSR in locale o di distribuire i certificati in modo sicuro dal cloud, sostituendo le esigenze PIV di card fisiche come YubiKey ed ePass

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-requisiti)

🌐 [Documentazione online](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [Architettura](../architecture.md) · 💾 [Progettazione backup/ripristino](../design-backup-restore.md) · 🛠️ [Risoluzione dei problemi](../troubleshooting.md) · 🔐 [Modello di sicurezza](../security.md)

[English](README_en.md) | [简体中文](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/README.md) | [繁體中文](README_zh-Hant.md) | [日本語](README_ja.md) | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | [Français](README_fr.md) | Italiano | [Português](README_pt.md) | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## 🖼️ Schermate

| Card (vista elenco) | Certificati |
|---|---|
| <img src="../public/images/screenshots/cards.png" width="420" alt="Card"> | <img src="../public/images/screenshots/certificates.png" width="420" alt="Certificati"> |
| **Dettagli certificato** | **Passkey FIDO2** |
| <img src="../public/images/screenshots/certificates-detail.png" width="420" alt="Dettagli certificato"> | <img src="../public/images/screenshots/fido.png" width="420" alt="Passkey FIDO2"> |
| **Gestione SSH2** | **Impostazioni** |
| <img src="../public/images/screenshots/ssh2.png" width="420" alt="Gestione SSH2"> | <img src="../public/images/screenshots/settings.png" width="420" alt="Impostazioni"> |
| **Impostazioni di avvio** | **Informazioni sul software** |
| <img src="../public/images/screenshots/settings-startup.png" width="420" alt="Impostazioni di avvio"> | <img src="../public/images/screenshots/about.png" width="420" alt="Informazioni sul software"> |
| **Impostazioni accesso SSH** | **Impostazioni ambiente FIDO** |
| <img src="../public/images/screenshots/settings-ssh.png" width="420" alt="Impostazioni accesso SSH"> | <img src="../public/images/screenshots/settings-fido.png" width="420" alt="Impostazioni ambiente FIDO"> |

Esempio di tema scuro:

<img src="../public/images/screenshots/dark.png" width="760" alt="Tema scuro">

---

## ✨ Funzionalità

### Card e certificati

* **Gestione smart card virtuali / fisiche**: creazione ed eliminazione delle card, modifica / reimpostazione del PIN (PUK e chiave di amministrazione), dettagli della card con copia di tutti i campi, badge di stato e criteri PIN; la vista elenco è predefinita e la vista card è commutabile con preferenza memorizzata; le voci e la vista card mostrano i badge **«Certificati N»** e **«Credenziali N»** (numero di credenziali FIDO), i dettagli della card mostrano il numero di credenziali FIDO e un pulsante **«Cancella le credenziali di questa card»** (disabilitato a 0; i dettagli delle credenziali FIDO mantengono solo l'eliminazione singola); backup e ripristino completi `.tsb` con pulsante di ripristino nella barra strumenti Card
* **Gestione certificati**: elenco e dettagli dei certificati, badge di scadenza rosso/arancione/verde, visualizzazione degli algoritmi di chiave / digest / firma, analisi degli utilizzi del certificato, copia di tutti i campi, creazione CSR (CSR / autofirmato), esportazione certificati, apertura del visualizzatore certificati di Windows, importazione PFX / P7B
* **Distribuzione cloud sicura**: generazione locale di chiave + CSR e firma, oppure ricezione sicura di chiave privata / certificato dal cloud (codice di ritiro con derivazione PBKDF2-HMAC-SHA256 + AES-256-CBC, oppure scambio di chiavi X25519 + AES-256-CBC)

### FIDO2 e SSH2

* **Passkey FIDO2**: usa direttamente la finestra PIN nativa di Sicurezza di Windows (nessun campo PIN personalizzato); gestione / eliminazione singola delle credenziali (la cancellazione totale è nei dettagli della card), finestra di selezione card + registrazione PIN, aggiornamento automatico della pagina delle credenziali FIDO; stato e gestione dell'ambiente FIDO, rilevamento dello stato del driver
* **Gestione SSH2**: elenco dei certificati registrabili, filtro per smart card, interruttore di attivazione del servizio SSH registrato, copia della chiave pubblica, visualizzazione dei certificati di sistema, impostazioni SSH / ricarica; la pagina delle impostazioni di accesso SSH usa badge di stato + schede metriche (certificato / chiavi disponibili) + righe copiabili Git ssh e authorized_keys + pulsanti di azione raggruppati + schede interruttore con breve descrizione; l'applicazione principale integra un agente SSH (named pipe OpenSSH) e i pacchetti x64 includono anche l'opzionale `resources/SSHCardAgent.exe` per scenari compatibili con Pageant

### Impostazioni ed esperienza

* **Lingua e aspetto**: 11 lingue (简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español), modalità chiara / scura / trasparente, font predefinito di sistema / Sarasa Gothic SC / Maple Mono CN (predefinito: segue il sistema)
* **Impostazioni di avvio**: avvio automatico dell'app all'accesso tramite servizio Windows (senza richiesta UAC); avvio automatico dell'agente WinSSH; nuovo interruttore **«Avvio automatico del servizio FIDO»** (disattivato per impostazione predefinita; se attivato, l'attività pianificata di accesso con privilegi massimi `TPMSmartCardFido` avvia il runtime FIDO integrato e registra il dispositivo virtuale USB/IP senza UAC; disattivandolo l'attività viene rimossa e il servizio arrestato); installazione e localizzazione di OpenSC
* **Pagine delle impostazioni**: accesso SSH, stato TPM, ambiente FIDO (badge di stato + 4 schede metriche servizio / driver / lato dispositivo / avvio automatico + gruppo di pulsanti di azione + copia del registro + schede opzioni + risoluzione dei problemi comprimibile), Informazioni sul software (logo a sinistra / versione / autore / funzioni principali / homepage / visualizzatore licenze open source con titoli delle licenze centrati e senza intestazione `===== TPMSmartCard =====`)
* **Esperienza UI**: commutazione vista elenco / card con preferenza memorizzata in tutte e quattro le pagine (Card / Certificati / FIDO / SSH2; l'elenco è predefinito); stato di caricamento a pagina intera all'avvio; istanza singola rigorosa; esecuzione come amministratore; finestra predefinita 1600×960; temi chiaro / scuro / trasparente; barra laterale comprimibile / espandibile senza dettagli al passaggio del mouse sulle voci di navigazione; messaggi mostrati come bulle toast flottanti copiabili in basso a destra (i messaggi brevi scompaiono dopo 5 secondi e si mettono in pausa al passaggio del mouse; avvisi / errori / messaggi lunghi restano fino alla chiusura; ciascuno con copia e chiusura); finestre di avviso / conferma con icona di avviso + titolo + elenco puntato + casella di conferma (testi riscritti per eliminazione card, cancellazione credenziali, ripristino TSB, PIN e SSH); aggiornamento automatico della pagina delle credenziali FIDO

### Backup e ripristino

* **Backup completo della card**: pacchettizza una card in un `.tsb` (dati della card + registro di sistema del dispositivo + indice chiavi TPM + proprietà del dispositivo + testo in chiaro DPAPI)
* **Ripristino sullo stesso TPM**: un backup può essere ripristinato solo sullo **stesso TPM** (reinstallazione di Windows su questa macchina: sì; **altra macchina: no**, e **una scheda eliminata non può essere ripristinata**)
* **Diagnostica del ripristino**: dopo il ripristino lo strumento verifica i tre livelli nodo dispositivo / lettore PC/SC / DPAPI e fornisce una conclusione operativa con i log

---

## 🚀 Avvio rapido

1. Scarica il pacchetto corrispondente da [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases):
   * installer x64: `TPMSmartCard-v<versione>-winnt-x64-setup.exe` (prerelease continuo: `TPMSmartCard-beta-winnt-x64-setup.exe`)
   * zip portatile x64: `TPMSmartCard-v<versione>-winnt-x64-green.zip` (o `TPMSmartCard-beta-winnt-x64-green.zip`)
   * pacchetti arm64: `TPMSmartCard-v<versione>-winnt-arm64-setup.exe` / `TPMSmartCard-v<versione>-winnt-arm64-green.zip`
2. Per l'installer segui la procedura guidata (OpenSC, agente SSH, componenti FIDO2 e avvio automatico tramite servizio sono opzionali; potrai abilitarli in Impostazioni → Impostazioni di avvio). Per lo zip portatile estrailo in una cartella scrivibile ed esegui `SmartCardAPP.exe`, **consentendo la richiesta UAC per avviare come amministratore**;
3. L'applicazione viene eseguita come amministratore con **istanza singola rigorosa**: crea una card nella pagina Card → importa o genera un certificato nella pagina Certificati → (facoltativo) gestisci passkey e accesso SSH nelle pagine FIDO / SSH2;
4. Backup: seleziona una card nella pagina Card e salvala in `.tsb`; Ripristino: seleziona un `.tsb` e ripristina;
5. Lingua, tema, avvio automatico (applicazione / agente WinSSH / servizio FIDO), OpenSC, SSH, ambiente TPM / FIDO e informazioni sul software sono tutti in Impostazioni.

> [!IMPORTANT]
> **La creazione / eliminazione di smart card virtuali non è possibile in una sessione Desktop remoto (Servizi terminal)**; Windows la rifiuta con `0x800704d3`.
>
> Usa la console locale oppure collegati con `mstsc /admin`.

> [!TIP]
> Gli strumenti [OpenSC](https://github.com/OpenSC/OpenSC/releases) necessari per leggere le card sono **inclusi nell'applicazione** (la cartella `resources/OpenSC` accanto al programma),
> quindi non serve installarli separatamente; il componente OpenSC a livello di sistema nel programma di installazione è facoltativo e serve solo ad altri software (client PKCS#11, minidriver per card fisiche, ecc.).

---

## 🧩 Requisiti

| Voce | Requisito |
|---|---|
| Sistema | **Windows 10 1703 (Build 15063) o successivo x64** oppure **Windows 11 ARM64** (pacchetto arm64 nativo; **privilegi di amministratore richiesti per le operazioni sulla card**) |
| Hardware | TPM 1.2 / 2.0 o successivo |
| Componenti di sistema | `tpmvscmgr`, `certutil` (inclusi in Windows) |
| Struttura del pacchetto | `SmartCardAPP.exe` nella radice + `resources/` (OpenSC, Config, Import, Fido e SSHCardAgent.exe per x64) + `licenses/`; l'applicazione include l'agente SSH e la gestione dell'ambiente FIDO, e l'installer può configurare l'avvio tramite servizio (`SmartCardAPP.exe --service`) |

> Windows 7 / 8 / 8.1 e x86 (32 bit) non sono più supportati; sono state rimosse anche le build congelate Python e il pacchetto di compatibilità `-compat`.

---

## 🏗️ Architettura

| Aspetto | Valore |
|---|---|
| Linguaggio / runtime | **Go 1.27.5+**, singola app desktop in Go puro (`CGO_ENABLED=0`); UI con **nsgo v0.7.0** |
| Interfaccia | GUI nativa nsgo (layout, temi e testi guidati da `resources/Config/*.json` e `resources/Config/locales/*.json`) |
| Operazioni sulla card | `tpmvscmgr` + OpenSC + implementazione nativa Go di PnP / SetupAPI / DPAPI / crittografia |
| Backup e ripristino | pacchetto e ripristino `.tsb` (zip) nativi Go, cifratura DPAPI e impersonificazione del token (`desktop/internal/backend/tsb_*.go`) |
| Packaging | unico punto di ingresso `desktop/package.go` (output `artifacts/package/win-x64`, arm64: `artifacts/package/win-arm64`) + installer Inno Setup 6.5+ |
| Localizzazione | `resources/Config/locales/*.json` + `resources/Config/desktop.json`, 11 lingue |

> Questo repository è un'implementazione pure Go a processo singolo senza dipendenze da Python: tutto il vecchio codice Python, i test, gli script di build e gli elenchi delle dipendenze sono stati rimossi; i pacchetti di rilascio non contengono runtime Python né file `*.py`.

---

## 🛠️ Sviluppo e build

Requisiti: Go **1.27.5+** su Windows. Il packager richiede che la cartella di output **non esista ancora** (eliminare quella vecchia prima di ricompilare).

```powershell
# 1. Generare il pacchetto in Go puro (unico punto di ingresso del packaging; eseguire in desktop/)
cd desktop
$env:TPMSMART_VERSION = "2.1"   # facoltativo: versione a due segmenti, es. 2.1 / v2.1; predefinita 2.0
go run package.go -out ../artifacts/package/win-x64   # facoltativo: -arch amd64|arm64 (arm64 usa ../artifacts/package/win-arm64)
cd ..

# 2. (Facoltativo) Compilare l'installer Inno Setup (richiede Inno Setup 6.5+)
powershell -File scripts\Build-Installer.ps1
```

La versione è sempre un numero a due segmenti `X.Y` e i tag Git portano una `v` (es. `v2.1`); `desktop/package.go` rifiuta le versioni a tre segmenti.

Contenuto del pacchetto: `SmartCardAPP.exe` nella radice; in `resources/`: `Config/`, `OpenSC/`, `Import/` per architettura (con `TPMImport.exe`), `resources/Fido/` solo x64 (`fido-go.exe` + `usbip/`, senza `src/`) e `SSHCardAgent.exe`; in `licenses/`: `LICENSE`, `nsgo-LICENSE.txt`, `nsgo-NOTICE.txt`, `lucide-LICENSE.txt`. I pacchetti arm64 omettono `SSHCardAgent.exe` e il runtime `resources/Fido/`.

L'output predefinito dell'installer è `TPMSmartCard-v<versione>-winnt-x64-setup.exe`, la prerelease continua è `TPMSmartCard-beta-winnt-x64-setup.exe`, arm64 usa `winnt-arm64`. Il manifest del programma principale richiede privilegi di amministratore (`requireAdministrator`) e `--service` serve per l'avvio automatico tramite servizio.

* Guida completa allo sviluppo (esecuzione, packaging, firma, CI, debug su macchina reale): [guida allo sviluppo](../dev-guide.md)
* Struttura del codice e responsabilità dei moduli: [architettura](../architecture.md)

---

## 💾 Backup e ripristino

Una smart card virtuale TPM utilizzabile è composta da **cinque parti** e il `.tsb` le raccoglie tutte:

| Parte | Contenuto | Se manca |
|---|---|---|
| Cartella dati della card | `Tpm\<store GUID>\` (filesystem della card e mappe chiavi / PIN) | La card non ha contenuto |
| Registro del dispositivo | `ROOT\SMARTCARDREADER\<istanza>` e chiavi correlate | Il nodo del dispositivo non può essere creato |
| Indice chiavi TPM | `*.PCPKEY` (3 cartelle candidate) | Il driver non trova le chiavi della card |
| Proprietà del dispositivo | nome della card, GUID della card, binding dello store (protette da ACL; l'esportazione del registro non le legge) | Il lettore non viene pubblicato su PC/SC |
| Testo in chiaro DPAPI | testo in chiaro di `keymaps` / `pinmaps` / `pinpolicy` / `blobs\*` (ri-cifrato sulla macchina di destinazione) | Certificati e chiave privata non compaiono |

> [!WARNING]
> Poiché è inclusa l'ultima voce, un `.tsb` **equivale al materiale di chiave della card**: conservalo offline e non inserirlo in sistemi di controllo versione, cloud drive o strumenti di chat.
>
> Al ripristino lo strumento lo ri-cifra con il DPAPI della macchina di destinazione prima di riscriverlo; conserva anche nome della card, PIN, PUK e chiave di amministrazione.

Altre note:

* **Prerequisiti**: serve lo **stesso TPM** (reinstallazione su questa macchina: sì; altra macchina o altro TPM: no)
* Eliminando una scheda si rimuove anche la sua chiave persistente nel TPM: **dopo, nemmeno un backup può ripristinarla**;
* Dopo il ripristino **può essere necessario riavviare il dispositivo (driver) o il sistema** perché la scheda compaia nell'elenco dei lettori;

---

## ❓ Domande frequenti

> **D: Perché la creazione di una card in Desktop remoto fallisce con `0x800704d3`?**
>
> R: Windows vieta la creazione / eliminazione di smart card virtuali in una sessione Servizi terminal. Usa la console locale o `mstsc /admin`.
>
> **D: Un backup può essere ripristinato su un'altra macchina?**
>
> R: **No.** Un backup vale solo per lo **stesso TPM**: funziona dopo una reinstallazione su questa macchina, ma non su un'altra macchina o con un altro TPM; inoltre una **scheda eliminata non può essere ripristinata** (l'eliminazione rimuove la sua chiave persistente nel TPM). Se la scheda non compare dopo il ripristino, riavvia prima il dispositivo o il sistema.
>
> **D: Dopo il ripristino la scheda non compare. Cosa fare?**
>
> R: **Riavvia prima**: la scheda può comparire nell'elenco dei lettori solo dopo un **riavvio del dispositivo (driver) o del sistema**. Se ancora non compare, leggi la valutazione sui tre livelli nel log (nodo dispositivo / lettore / DPAPI): di solito è una copia creata da una versione precedente o la mancanza delle proprietà di identità.
>
> **D: Dopo il ripristino il lettore non compare o i certificati non si vedono. Cosa fare?**
>
> R: Leggi la valutazione sui tre livelli nel log di ripristino (nodo dispositivo / lettore / DPAPI); segui la [guida alla risoluzione dei problemi](../troubleshooting.md) oppure allega il log a una issue.
>
> **D: Serve una connessione di rete?**
>
> R: Tutto funziona offline tranne la «distribuzione dei certificati dal cloud» e il «controllo aggiornamenti».
>
> **D: La catena di certificazione riporta `CERT_E_CHAINING`?**
>
> R: La CA intermedia emittente non è installata su questa macchina: importala nell'archivio delle autorità di certificazione attendibili / intermedie.

---

## 🤝 Supporto

* 🐛 **Bug o richieste di funzionalità**: apri una [issue](https://github.com/PIKACHUIM/TPMSmartCard/issues) (allega i log in `%APPDATA%\TPMSmartCard\logs\`)
* 💬 **Domande d'uso**: benvenute anche nelle issue

---

## 📄 Licenza

Questo progetto è distribuito con licenza **GPL-3.0**. Vedi [LICENSE](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE).

## 🙏 Progetti citati

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) — strumenti e middleware open source per smart card
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. [buptczq/WinCryptSSHAgent](https://github.com/buptczq/WinCryptSSHAgent) — riferimento per l'agente SSH integrato (Go)
