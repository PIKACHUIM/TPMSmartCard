<div align="center">

# Gestionnaire de cartes à puce virtuelles TPM

_Un outil graphique Windows pour gérer les cartes à puce virtuelles TPM, les certificats, les clés d'accès FIDO2 et l'authentification SSH2_

<img src="../public/images/screenshots/cards.png" width="760" alt="Gestionnaire de cartes à puce virtuelles TPM - Cartes">

Les cartes à puce virtuelles basées sur le TPM offrent une sécurité proche de celle des cartes physiques : la clé privée est protégée par le TPM et n'est jamais exportée en clair

Générez les clés et les CSR en local, ou recevez les certificats en toute sécurité depuis le cloud — en remplacement des besoins PIV des cartes physiques telles que YubiKey ou ePass

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-configuration-requise)

🌐 [Documentation en ligne](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [Architecture](../architecture.md) · 💾 [Conception sauvegarde/restauration](../design-backup-restore.md) · 🛠️ [Dépannage](../troubleshooting.md) · 🔐 [Modèle de sécurité](../security.md)

[English](README_en.md) | [简体中文](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/README.md) | [繁體中文](README_zh-Hant.md) | [日本語](README_ja.md) | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | Français | [Italiano](README_it.md) | [Português](README_pt.md) | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## 🖼️ Captures d'écran

| Cartes (vue liste) | Certificats |
|---|---|
| <img src="../public/images/screenshots/cards.png" width="420" alt="Cartes"> | <img src="../public/images/screenshots/certificates.png" width="420" alt="Certificats"> |
| **Détails du certificat** | **Clés d'accès FIDO2** |
| <img src="../public/images/screenshots/certificates-detail.png" width="420" alt="Détails du certificat"> | <img src="../public/images/screenshots/fido.png" width="420" alt="Clés d'accès FIDO2"> |
| **Gestion SSH2** | **Paramètres système** |
| <img src="../public/images/screenshots/ssh2.png" width="420" alt="Gestion SSH2"> | <img src="../public/images/screenshots/settings.png" width="420" alt="Paramètres système"> |
| **Paramètres de démarrage** | **À propos** |
| <img src="../public/images/screenshots/settings-startup.png" width="420" alt="Paramètres de démarrage"> | <img src="../public/images/screenshots/about.png" width="420" alt="À propos"> |
| **Paramètres de connexion SSH** | **Paramètres de l'environnement FIDO** |
| <img src="../public/images/screenshots/settings-ssh.png" width="420" alt="Paramètres de connexion SSH"> | <img src="../public/images/screenshots/settings-fido.png" width="420" alt="Paramètres de l'environnement FIDO"> |

Exemple de thème sombre :

<img src="../public/images/screenshots/dark.png" width="760" alt="Thème sombre">

---

## ✨ Fonctionnalités

### Cartes et certificats

* **Gestion des cartes à puce virtuelles / physiques** : créer et supprimer des cartes, modifier / réinitialiser le PIN (PUK et clé d'administration), détails de la carte avec copie de tous les champs, badges d'état et de politique PIN ; la vue liste est par défaut et la vue cartes est commutable avec préférence mémorisée ; les entrées et la vue cartes affichent les badges **« Certificats N »** et **« Identifiants N »** (nombre d'identifiants FIDO), et les détails de la carte affichent le nombre d'identifiants FIDO et un bouton **« Effacer les identifiants de cette carte »** (désactivé à 0 ; les détails d'un identifiant FIDO gardent uniquement la suppression individuelle) ; sauvegarde et restauration complètes `.tsb` avec bouton de restauration dans la barre d'outils Cartes
* **Gestion des certificats** : liste et détails des certificats, badges d'expiration rouge/orange/vert, affichage des algorithmes de clé / condensé / signature, analyse des usages du certificat, copie de tous les champs, création de CSR (CSR / auto-signé), export des certificats, ouverture de la visionneuse de certificats Windows, import PFX / P7B
* **Distribution cloud sécurisée** : générer la clé + le CSR en local puis les faire signer, ou recevoir la clé privée / le certificat en toute sécurité depuis le cloud (code de retrait dérivé par PBKDF2-HMAC-SHA256 + AES-256-CBC, ou échange de clés X25519 + AES-256-CBC)

### FIDO2 et SSH2

* **Clés d'accès FIDO2** : utiliser directement la boîte de dialogue PIN native de Windows Security (aucun champ PIN personnalisé) ; gestion / suppression individuelle des identifiants (l'effacement global est dans les détails de la carte), fenêtre de choix de carte + enregistrement PIN, actualisation automatique de la page des identifiants FIDO ; état et gestion de l'environnement FIDO, détection de l'état du pilote
* **Gestion SSH2** : liste des certificats enregistrables, filtre par carte à puce, interrupteur d'activation du service SSH enregistré, copie de la clé publique, affichage des certificats système, paramètres SSH / rechargement ; la page Paramètres de connexion SSH utilise un badge d'état + des cartes d'indicateurs (certificat / clés disponibles) + des lignes copiables Git ssh et authorized_keys + des boutons d'action groupés + des cartes à interrupteur avec courte description ; le programme principal intègre un agent SSH (canal nommé OpenSSH) et les paquets x64 fournissent aussi `resources/SSHCardAgent.exe` en option pour les scénarios compatibles Pageant

### Paramètres et expérience

* **Langue et apparence** : 11 langues (简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español), modes clair / sombre / transparent, polices système par défaut / Sarasa Gothic SC / Maple Mono CN (suit le système par défaut)
* **Paramètres de démarrage** : démarrage automatique de l'application à l'ouverture de session via un service Windows (sans invite UAC) ; démarrage automatique de l'agent WinSSH ; nouvel interrupteur **« Démarrage automatique du service FIDO »** (désactivé par défaut ; une fois activé, la tâche planifiée d'ouverture de session à privilèges élevés `TPMSmartCardFido` démarre le runtime FIDO intégré et enregistre le périphérique virtuel USB/IP sans UAC ; la désactivation supprime la tâche et arrête le service) ; installation et localisation d'OpenSC
* **Pages de paramètres** : connexion SSH, état du TPM, environnement FIDO (badge d'état + 4 cartes d'indicateurs service / pilote / côté périphérique / démarrage auto + groupe de boutons d'action + copie du journal + cartes d'options + dépannage repliable), À propos (logo aligné à gauche / version / auteur / fonctions principales / page d'accueil / visionneuse des licences open source avec titres de licence centrés et sans bandeau `===== TPMSmartCard =====`)
* **Expérience UI** : bascule liste / cartes avec mémorisation des préférences sur les quatre pages (Cartes / Certificats / FIDO / SSH2 ; la liste est par défaut) ; état de chargement plein écran au démarrage ; instance unique stricte ; exécution en administrateur ; fenêtre par défaut 1600×960 ; thèmes clair / sombre / transparent ; barre latérale repliable / dépliable sans détails au survol des éléments de navigation ; messages affichés sous forme de bulles toast flottantes copiables en bas à droite (les messages courts disparaissent après 5 secondes et mettent en pause au survol ; avertissements / erreurs / messages longs restent jusqu'à fermeture ; chacun avec copie et fermeture) ; boîtes d'avertissement / confirmation avec icône d'avertissement + titre + liste à puces + case de confirmation (textes réécrits pour suppression de carte, effacement d'identifiants, restauration TSB, PIN et SSH) ; actualisation automatique de la page des identifiants FIDO

### Sauvegarde et restauration

* **Sauvegarde complète de la carte** : empaquette une carte dans un `.tsb` (données de la carte + registre de l'appareil + index des clés TPM + propriétés de l'appareil + texte en clair DPAPI)
* **Restauration sur le même TPM** : une sauvegarde ne peut être restaurée que sur le **même TPM** (réinstallation de Windows sur cette machine : oui ; **autre machine : non**, et **une carte supprimée ne peut pas être restaurée**)
* **Diagnostic de restauration** : après restauration, l'outil évalue les trois couches nœud d'appareil / lecteur PC/SC / DPAPI et fournit une conclusion exploitable avec les journaux

---

## 🚀 Démarrage rapide

1. Téléchargez le paquet correspondant depuis [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases) :
   * installateur x64 : `TPMSmartCard-v<version>-winnt-x64-setup.exe` (préversion glissante : `TPMSmartCard-beta-winnt-x64-setup.exe`)
   * archive zip portable x64 : `TPMSmartCard-v<version>-winnt-x64-green.zip` (ou `TPMSmartCard-beta-winnt-x64-green.zip`)
   * paquets arm64 : `TPMSmartCard-v<version>-winnt-arm64-setup.exe` / `TPMSmartCard-v<version>-winnt-arm64-green.zip`
2. Pour l'installateur, suivez l'assistant (OpenSC, agent SSH, composants FIDO2 et démarrage automatique par service en option ; activables plus tard dans Paramètres → Paramètres de démarrage) ; pour l'archive portable, extrayez-la dans un dossier accessible en écriture et lancez `SmartCardAPP.exe`, **en autorisant l'invite UAC pour démarrer en administrateur** ;
3. L'application s'exécute en administrateur avec une **instance unique stricte** : créez une carte dans la page Cartes → importez ou générez un certificat dans la page Certificats → (facultatif) gérez clés d'accès et connexion SSH dans les pages FIDO / SSH2 ;
4. Sauvegarde : sélectionnez une carte dans la page Cartes et sauvegardez-la en `.tsb` ; Restauration : sélectionnez un `.tsb` et restaurez ;
5. Langue, thème, démarrage automatique (application / agent WinSSH / service FIDO), OpenSC, SSH, environnement TPM / FIDO et À propos se trouvent dans Paramètres.

> [!IMPORTANT]
> **La création / suppression de cartes à puce virtuelles est impossible dans une session Bureau à distance (Services Terminal Server)** ; Windows la refuse avec `0x800704d3`.
>
> Utilisez la console locale ou connectez-vous avec `mstsc /admin`.

> [!TIP]
> Les outils [OpenSC](https://github.com/OpenSC/OpenSC/releases) nécessaires à la lecture des cartes sont **fournis avec l'application** (dossier `resources/OpenSC` à côté du programme),
> aucune installation séparée n'est requise ; le composant OpenSC à l'échelle du système proposé par l'installateur est facultatif et ne sert qu'à d'autres logiciels (clients PKCS#11, minidrivers de cartes physiques, etc.).

---

## 🧩 Configuration requise

| Élément | Exigence |
|---|---|
| Système | **Windows 10 1703 (Build 15063) ou version ultérieure x64** ou **Windows 11 ARM64** (paquet arm64 natif ; **droits d'administrateur requis pour les opérations sur les cartes**) |
| Matériel | TPM 1.2 / 2.0 ou version ultérieure |
| Composants système | `tpmvscmgr`, `certutil` (fournis avec Windows) |
| Contenu du paquet | `SmartCardAPP.exe` à la racine + `resources/` (OpenSC, Config, Import, Fido et SSHCardAgent.exe pour x64) + `licenses/` ; le programme intègre l'agent SSH et la gestion de l'environnement FIDO, et l'installateur peut configurer le démarrage par service (`SmartCardAPP.exe --service`) |

> Windows 7 / 8 / 8.1 et x86 (32 bits) ne sont plus pris en charge ; les versions figées Python et le paquet de compatibilité `-compat` ont été supprimés.

---

## 🏗️ Architecture

| Aspect | Valeur |
|---|---|
| Langage / exécution | **Go 1.27.5+**, application de bureau pure Go unique (`CGO_ENABLED=0`) ; interface avec **nsgo v0.7.0** |
| Interface | GUI native nsgo (dispositions, thèmes et textes pilotés par `resources/Config/*.json` et `resources/Config/locales/*.json`) |
| Opérations sur la carte | `tpmvscmgr` + OpenSC + implémentation native Go de PnP / SetupAPI / DPAPI / cryptographie |
| Sauvegarde et restauration | paquet `.tsb` (zip) et restauration en Go natif, chiffrement DPAPI et emprunt de jeton (`desktop/internal/backend/tsb_*.go`) |
| Empaquetage | point d'entrée unique `desktop/package.go` (sortie `artifacts/package/win-x64`, arm64 : `artifacts/package/win-arm64`) + installateur Inno Setup 6.5+ |
| Localisation | `resources/Config/locales/*.json` + `resources/Config/desktop.json`, 11 langues |

> Ce dépôt est une implémentation pure Go à processus unique sans dépendance à Python : tout l'ancien code Python, les tests, les scripts de compilation et les listes de dépendances ont été supprimés ; les paquets publiés ne contiennent ni runtime Python ni fichiers `*.py`.

---

## 🛠️ Développement et compilation

Prérequis : Go **1.27.5+** sous Windows. L'empaqueteur exige que le dossier de sortie **n'existe pas encore** (supprimez l'ancien dossier avant de recompiler).

```powershell
# 1. Générer le paquet pure Go (seul point d'entrée d'empaquetage ; à exécuter dans desktop/)
cd desktop
$env:TPMSMART_VERSION = "2.1"   # facultatif : version à deux segments, ex. 2.1 / v2.1 ; 2.0 par défaut
go run package.go -out ../artifacts/package/win-x64   # facultatif : -arch amd64|arm64 (arm64 : ../artifacts/package/win-arm64)
cd ..

# 2. (Facultatif) Compiler l'installateur Inno Setup (nécessite Inno Setup 6.5+)
powershell -File scripts\Build-Installer.ps1
```

La version est toujours un nombre à deux segments `X.Y` et les étiquettes Git portent un `v` (ex. `v2.1`) ; `desktop/package.go` refuse les versions à trois segments.

Contenu du paquet : `SmartCardAPP.exe` à la racine ; dans `resources/` : `Config/`, `OpenSC/`, `Import/` selon l'architecture (avec `TPMImport.exe`), `resources/Fido/` réservé au x64 (`fido-go.exe` + `usbip/`, sans `src/`) et `SSHCardAgent.exe` ; dans `licenses/` : `LICENSE`, `nsgo-LICENSE.txt`, `nsgo-NOTICE.txt`, `lucide-LICENSE.txt`. Les paquets arm64 omettent `SSHCardAgent.exe` et le runtime `resources/Fido/`.

La sortie par défaut de l'installateur est `TPMSmartCard-v<version>-winnt-x64-setup.exe`, la préversion glissante `TPMSmartCard-beta-winnt-x64-setup.exe`, et arm64 utilise `winnt-arm64`. Le manifeste du programme principal exige les droits d'administrateur (`requireAdministrator`), et `--service` sert au démarrage automatique par service.

* Guide de développement complet (exécution, empaquetage, signature, CI, débogage sur machine réelle) : [guide de développement](../dev-guide.md)
* Structure du code et responsabilités des modules : [architecture](../architecture.md)

---

## 💾 Sauvegarde et restauration

Une carte à puce virtuelle TPM utilisable se compose de **cinq parties**, et le `.tsb` les contient toutes :

| Partie | Contenu | En cas d'absence |
|---|---|---|
| Dossier de données de la carte | `Tpm\<store GUID>\` (système de fichiers de la carte et tables clés / PIN) | La carte n'a aucun contenu |
| Registre de l'appareil | `ROOT\SMARTCARDREADER\<instance>` et clés associées | Le nœud d'appareil ne peut pas être créé |
| Index des clés TPM | `*.PCPKEY` (3 dossiers candidats) | Le pilote ne trouve pas les clés de la carte |
| Propriétés de l'appareil | nom de la carte, GUID de la carte, liaison du store (protégées par ACL ; l'export du registre ne les lit pas) | Le lecteur n'est pas publié sur PC/SC |
| Texte en clair DPAPI | texte en clair de `keymaps` / `pinmaps` / `pinpolicy` / `blobs\*` (rechiffré sur la machine cible) | Certificats et clé privée ne s'affichent pas |

> [!WARNING]
> Comme le dernier élément est inclus, un `.tsb` **équivaut au matériel de clé de la carte** : conservez-le hors ligne et ne le placez jamais dans un système de gestion de versions, un espace cloud ou un outil de messagerie.
>
> Lors de la restauration, l'outil le rechiffre avec le DPAPI de la machine cible avant de l'écrire ; conservez également le nom de la carte, le PIN, le PUK et la clé d'administration.

Autres remarques :

* **Prérequis** : le **même TPM** est nécessaire (réinstallation sur cette machine : oui ; autre machine ou autre TPM : non)
* Supprimer une carte efface aussi sa clé persistante dans le TPM : **même avec une sauvegarde, la restauration est alors impossible** ;
* Après une restauration, **un redémarrage de l'appareil (pilote) ou du système peut être nécessaire** pour que la carte apparaisse dans la liste des lecteurs ;

---

## ❓ Questions fréquentes

> **Q : Pourquoi la création d'une carte échoue-t-elle en Bureau à distance avec `0x800704d3` ?**
>
> R : Windows interdit la création / suppression de cartes à puce virtuelles dans une session Services Terminal Server. Utilisez la console locale ou `mstsc /admin`.
>
> **Q : Une sauvegarde peut-elle être restaurée sur une autre machine ?**
>
> R : **Non.** Une sauvegarde ne s'applique qu'au **même TPM** : elle fonctionne après une réinstallation sur cette machine, mais pas sur une autre machine ni avec un autre TPM ; et une **carte supprimée ne peut pas être restaurée** (sa suppression efface sa clé persistante dans le TPM). Si la carte n'apparaît pas après restauration, redémarrez d'abord l'appareil ou le système.
>
> **Q : La carte n'apparaît pas après la restauration, que faire ?**
>
> R : **Redémarrez d'abord** : la carte peut nécessiter un **redémarrage de l'appareil (pilote) ou du système** avant d'apparaître dans la liste des lecteurs. Si elle n'apparaît toujours pas, consultez le verdict en trois couches du journal (nœud d'appareil / lecteur / DPAPI) : la cause est souvent une sauvegarde d'une version antérieure ou l'absence des propriétés d'identité.
>
> **Q : Après restauration, le lecteur n'apparaît pas ou les certificats ne s'affichent pas. Que faire ?**
>
> R : Consultez le verdict en trois couches du journal de restauration (nœud d'appareil / lecteur / DPAPI) ; suivez le [guide de dépannage](../troubleshooting.md) étape par étape, ou joignez le journal à un ticket.
>
> **Q : Une connexion réseau est-elle nécessaire ?**
>
> R : Tout fonctionne hors ligne, sauf la « distribution des certificats depuis le cloud » et « rechercher des mises à jour ».
>
> **Q : La chaîne de certification signale `CERT_E_CHAINING`.**
>
> R : L'autorité intermédiaire émettrice n'est pas installée sur cette machine ; importez-la dans le magasin des autorités racine/intermédiaires approuvées.

---

## 🤝 Assistance

* 🐛 **Bogues ou demandes de fonctionnalités** : ouvrez un [ticket](https://github.com/PIKACHUIM/TPMSmartCard/issues) (joignez les journaux de `%APPDATA%\TPMSmartCard\logs\`)
* 💬 **Questions d'utilisation** : également bienvenues dans les tickets

---

## 📄 Licence

Ce projet est distribué sous licence **GPL-3.0**. Voir [LICENSE](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE).

## 🙏 Projets référencés

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) — outils et intergiciel open source pour cartes à puce
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. [buptczq/WinCryptSSHAgent](https://github.com/buptczq/WinCryptSSHAgent) — référence pour l'agent SSH intégré (Go)
