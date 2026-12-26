<div align="center">

# TPM 仮想スマートカードマネージャー

_Windows 上で TPM 仮想スマートカードを作成・管理する GUI ツール_

<img src="../Images/20261016-184916.png" width="760" alt="TPM 仮想スマートカードマネージャー">



TPM ベースの仮想スマートカードは物理カードに近い強度を提供します。秘密鍵は TPM に保護され、平文でエクスポートされることはありません

ローカルでの鍵と CSR の生成、クラウドからの安全な証明書配布に対応し、YubiKey や ePass などの物理カードの PIV 用途を代替できます


[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](../LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-システム要件)

🌐 [オンラインドキュメント](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [アーキテクチャ](../docs/architecture.md) · 💾 [バックアップ/復元の設計](../docs/design-backup-restore.md) · 🛠️ [トラブルシューティング](../docs/troubleshooting.md) · 🔐 [セキュリティモデル](../docs/security.md)

[English](README_en.md) | [简体中文](../README.md) | [繁體中文](README_zh-Hant.md) | 日本語 | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | [Français](README_fr.md) | [Italiano](README_it.md) | [Português](README_pt.md) | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## ✨ 機能

### カードと資格情報

* **仮想スマートカード**：カードの作成・削除、PIN / PUK / 管理者キーの変更・リセット
* **証明書とキー**：X.509 証明書とカード上のキーオブジェクトのインポート・削除・表示、証明書チェーンとキー用途の確認
* **生成と配布**：ローカルで鍵 + CSR を生成して署名、またはクラウドから安全に配布（X25519 鍵交換 + AES 暗号化）

### バックアップと復元

* **カード全体のバックアップ**：カードを `.tsb` にまとめる（カードデータ + デバイスレジストリ + TPM キーインデックス + デバイスプロパティ + DPAPI 平文）
* **同一 TPM への復元**：復元できるのは**同じ TPM** 上だけです（そのマシンで OS を再インストールした場合は可、**別のマシン / 別の TPM は不可**、**カードを削除した後も復元不可**）
* DPAPI データはバックアップ時に復号し、復元時にローカルのマスターキーで再暗号化します（[バックアップ/復元の設計](../docs/design-backup-restore.md)）
* **復元診断**：復元後にデバイスノード / リーダー / DPAPI の 3 層を判定し、実行可能な結論とログを出力

### 用途とツール

* **SSH2 ログイン**：内蔵 SSH エージェント（OpenSSH 名前付きパイプ）でカード上の秘密鍵を使ってリモートサーバーにログイン。x64 パッケージには任意の `resources/SSHCardAgent.exe` も同梱
* **環境ツール**：OpenSC と SSH エージェントのインストール / 起動、TPM 状態の確認、証明書と公開鍵のエクスポート
* **多言語 UI**：11 言語（简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español）

---

## 🚀 はじめに

1. [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases) から `TPMSmartCard-*-setup.exe`（またはポータブル zip）をダウンロードしてインストールします。
2. **管理者として実行**します（カードデバイスの登録、システムフォルダーの読み書きに管理者権限が必要です）。
3. 「カード管理」でカードを作成 → 証明書をインポートまたは生成 →（任意）「システム設定」で SSH エージェントをインストールして起動します。
4. バックアップ：カードを選択 → バックアップで `.tsb` を取得。復元：`.tsb` を選択 → 復元。

> [!IMPORTANT]
> **仮想スマートカードの作成 / 削除はリモートデスクトップ（ターミナルサービス）セッションでは行えません**。Windows は `0x800704d3` で拒否します。
>
> ローカルコンソールで操作するか、`mstsc /admin` でコンソールセッションに接続してください。

> [!TIP]
> カード読み取りに必要な [OpenSC](https://github.com/OpenSC/OpenSC/releases) ツールは**アプリに同梱**されています（プログラムフォルダーの `resources/OpenSC`）。
> 別途インストールは不要です。インストーラーのシステム全体向け OpenSC コンポーネントは任意で、他のソフトウェア（PKCS#11 クライアント、物理カードのミニドライバーなど）専用です。

---

## 🧩 システム要件

| 項目 | 要件 |
|---|---|
| システム | **Windows 10 1703（Build 15063）以降 x64**、または **Windows 11 ARM64**（ネイティブ arm64 パッケージ、**カード作成などには管理者権限が必要**） |
| ハードウェア | TPM 1.2 / 2.0 以降 |
| システム コンポーネント | `tpmvscmgr`、`certutil`（Windows 同梱） |
| 同梱コンポーネント | `resources/` に OpenSC ツール、`Import`（`TPMImport.exe` を含む .NET 証明書インポートツール）、`Config`。SSH エージェントは本体に内蔵。x64 パッケージには `resources/SSHCardAgent.exe` と `resources/Fido/` ランタイム（`fido-go.exe`、`usbip/`）も同梱。ライセンスファイルは `licenses/` |

> Windows 7 / 8 / 8.1 および x86（32 ビット）はサポート対象外です。Python 凍結版と `-compat` 互換パッケージも削除されました。

---

## 🏗️ 技術構成

| 項目 | 内容 |
|---|---|
| 言語 / ランタイム | **Go 1.27.5+**、単一の純粋な Go デスクトップアプリ（`CGO_ENABLED=0`）。UI は **nsgo v0.7.0** |
| UI | nsgo ネイティブ GUI（レイアウト・テーマ・文言は `resources/Config/*.json` と `resources/Config/locales/*.json` で駆動） |
| カード操作 | `tpmvscmgr` + OpenSC + Go ネイティブの PnP / SetupAPI / DPAPI / 暗号実装 |
| バックアップと復元 | Go ネイティブ実装の `.tsb`（zip）パッケージ / 復元、DPAPI 暗号化とトークン借用（`desktop/internal/backend/tsb_*.go`） |
| パッケージング | 唯一の入口 `desktop/package.go`（`build/package/win-x64` を出力、arm64 は `build/package/win-arm64`）+ Inno Setup 6.5+ インストーラー |
| ローカライズ | `resources/Config/locales/*.json` + `resources/Config/desktop.json`、11 言語 |

> 本リポジトリは Python に依存しない純粋な Go の単一プロセス実装です。旧 Python コード、テスト、ビルドスクリプト、依存関係一覧はすべて削除済みで、リリース成果物には Python ランタイムも `*.py` ファイルも含まれません。

---

## 🛠️ 開発とビルド

必要条件：Windows 上の Go **1.27.5+**。パッケージャーは出力ディレクトリが**まだ存在しない**ことを要求します（再ビルド時は先に旧ディレクトリを削除）。

```powershell
# 1. 純粋な Go パッケージを生成（唯一のパッケージ入口。desktop ディレクトリで実行）
cd desktop
$env:TPMSMART_VERSION = "2.1"   # 任意：2 段階バージョン（2.1 / v2.1 など）。省略時は 2.0
go run package.go -out ../build/package/win-x64   # 任意：-arch amd64|arm64
cd ..

# 2. （任意）Inno Setup インストーラーをビルド（Inno Setup 6.5+ が必要）
powershell -File Builds\Build-Installer.ps1
```

成果物：ルートの `SmartCardAPP.exe`、`resources/` に `Config/`、`OpenSC/`、アーキテクチャ別 `Import/`（`TPMImport.exe` を含む）、x64 のみ `Fido/`（`fido-go.exe` + `usbip/`、`src/` なし）と `SSHCardAgent.exe`、`licenses/` に `LICENSE`、`nsgo-LICENSE.txt`、`nsgo-NOTICE.txt`、`lucide-LICENSE.txt`。arm64 パッケージは `SSHCardAgent.exe` と `Fido/` ランタイムを省略します。

* 開発の詳細（実行方法、パッケージング、署名、CI、実機デバッグ）：[開発ガイド](../docs/dev-guide.md)
* コード構成とモジュールの役割：[アーキテクチャ](../docs/architecture.md)

---

## 💾 バックアップと復元

使用可能な TPM 仮想スマートカードは**5 つの部分**で構成され、`.tsb` はそのすべてを格納します：

| 構成要素 | 内容 | 欠けた場合 |
|---|---|---|
| カードデータフォルダー | `Tpm\<store GUID>\`（カードのファイルシステムと鍵 / PIN マップ） | カードに内容がない |
| デバイスレジストリ | `ROOT\SMARTCARDREADER\<インスタンス>` など | デバイスノードを作成できない |
| TPM キーインデックス | `*.PCPKEY`（3 つの候補フォルダー） | ドライバーがカードの鍵を見つけられない |
| デバイスプロパティ | カード名、カード GUID、store バインディング（ACL 保護のためレジストリ エクスポートでは取得不可） | リーダーが PC/SC に公開されない |
| DPAPI 平文 | `keymaps` / `pinmaps` / `pinpolicy` / `blobs\*` の平文（復元時に復元先で再暗号化） | 証明書と秘密鍵が表示されない |

> [!WARNING]
> 上表の最後の項目を含むため、**`.tsb` はカードの鍵素材と同等**です：オフラインで厳重に保管し、バージョン管理・クラウドストレージ・チャットツールに置かないでください。
>
> 復元時にはツールが復元先の DPAPI で再暗号化して書き戻します。カード名、PIN、PUK、管理者キーも併せて保管してください。

その他：

* **前提条件**：**同じ TPM** が必要です（そのマシンでの OS 再インストールは可、別のマシンや別の TPM は不可）
* カードを削除すると TPM 内の永続キーも消えるため、**バックアップがあっても復元できません**。
* 復元後、カードがリーダー一覧に現れるまで**デバイス（ドライバー）の再起動または OS の再起動が必要**な場合があります。

---

## ❓ よくある質問

> **Q：リモートデスクトップでカード作成に失敗し、`0x800704d3` が返るのはなぜですか？**
>
> A：Windows はターミナルサービス セッションでの仮想スマートカードの作成 / 削除を禁止しています。ローカルコンソールで操作するか、`mstsc /admin` で接続してください。
>
> **Q：別のマシンに復元できますか？**
>
> A：**できません**。バックアップは**同じ TPM** にのみ有効です（そのマシンで OS を再インストールした場合は可、別のマシンや別の TPM は不可）。また**削除されたカードは**
>
> **復元できません**（削除時に TPM 内の永続キーも消えるため）。復元後にカードが現れない場合は、デバイスまたは OS を再起動してから確認してください。
>
> **Q：復元後にカードが現れない場合は？**
>
> A：**まず再起動**してください：復元したカードは**デバイス（ドライバー）またはシステムの再起動**後にリーダー一覧へ現れることがあります。それでも現れない場合は、
>
> 復元ログの 3 層判定（デバイスノード / リーダー / DPAPI）を確認してください。多くは「旧バージョンで作成したバックアップ」またはカード識別プロパティの欠落が原因です。
>
> **Q：復元後にリーダーが出ない / 証明書が表示されない場合は？**
>
> A：まず復元ログの 3 層判定（デバイスノード / リーダー / DPAPI）を確認してください。多くは「旧バージョンで作成したバックアップ」またはカード識別プロパティの欠落が原因です。
>
> [トラブルシューティング](../docs/troubleshooting.md) に沿って切り分けるか、ログを Issue に添付してください。
>
> **Q：ネットワーク接続は必要ですか？**
>
> A：「クラウドからの証明書配布」以外はすべてオフラインで利用できます。
>
> **Q：証明書チェーンで `CERT_E_CHAINING` が報告されます。**
>
> A：発行元の中間 CA がこのマシンにインストールされていません。「信頼されたルート / 中間証明書」にインポートしてください。

---

## 🤝 サポート

* 🐛 **不具合・機能要望**：[Issues](https://github.com/PIKACHUIM/TPMSmartCard/issues) へ（`%APPDATA%\TPMSmartCard\logs\` のログを添付してください）
* 💬 **使い方の質問**：Issues での議論も歓迎します

---

## 📄 ライセンス

本プロジェクトは **GPL-3.0** ライセンスで公開されています。詳細は [LICENSE](../LICENSE) を参照してください。

## 🙏 引用プロジェクト

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) —— オープンソースのスマートカード ツールとミドルウェア
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. WinCryptSSHAgent —— スマートカードの秘密鍵で SSH 認証を行うエージェント





