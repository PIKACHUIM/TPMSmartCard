<div align="center">

# TPM 仮想スマートカードマネージャー

_Windows 上で TPM 仮想スマートカード、証明書、FIDO2 パスキー、SSH2 認証を管理する GUI ツール_

<img src="../public/images/screenshots/cards.png" width="760" alt="TPM 仮想スマートカードマネージャー - カード管理">

TPM ベースの仮想スマートカードは物理カードに近い強度を提供します。秘密鍵は TPM に保護され、平文でエクスポートされることはありません

ローカルでの鍵と CSR の生成、クラウドからの安全な証明書配布に対応し、YubiKey や ePass などの物理カードの PIV 用途を代替できます

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-システム要件)

🌐 [オンラインドキュメント](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [アーキテクチャ](../architecture.md) · 💾 [バックアップ/復元の設計](../design-backup-restore.md) · 🛠️ [トラブルシューティング](../troubleshooting.md) · 🔐 [セキュリティモデル](../security.md)

[English](README_en.md) | [简体中文](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/README.md) | [繁體中文](README_zh-Hant.md) | 日本語 | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | [Français](README_fr.md) | [Italiano](README_it.md) | [Português](README_pt.md) | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## 🖼️ スクリーンショット

| カード管理（リスト表示） | 証明書管理 |
|---|---|
| <img src="../public/images/screenshots/cards.png" width="420" alt="カード管理"> | <img src="../public/images/screenshots/certificates.png" width="420" alt="証明書管理"> |
| **証明書の詳細** | **FIDO2 パスキー** |
| <img src="../public/images/screenshots/certificates-detail.png" width="420" alt="証明書の詳細"> | <img src="../public/images/screenshots/fido.png" width="420" alt="FIDO2 パスキー"> |
| **SSH2 管理** | **システム設定** |
| <img src="../public/images/screenshots/ssh2.png" width="420" alt="SSH2 管理"> | <img src="../public/images/screenshots/settings.png" width="420" alt="システム設定"> |
| **起動設定** | **ソフトウェア情報** |
| <img src="../public/images/screenshots/settings-startup.png" width="420" alt="起動設定"> | <img src="../public/images/screenshots/about.png" width="420" alt="ソフトウェア情報"> |
| **SSH ログイン設定** | **FIDO 環境設定** |
| <img src="../public/images/screenshots/settings-ssh.png" width="420" alt="SSH ログイン設定"> | <img src="../public/images/screenshots/settings-fido.png" width="420" alt="FIDO 環境設定"> |

ダークテーマの例：

<img src="../public/images/screenshots/dark.png" width="760" alt="ダークテーマ">

---

## ✨ 機能

### カードと証明書

* **仮想 / 物理スマートカード管理**：カードの作成・削除、PIN の変更・リセット（PUK と管理者キー）、カード詳細と全項目コピー、状態・PIN ポリシーのチップ表示；既定はリスト表示でカード表示へ切り替え可能（設定を記憶）、カード項目とカード表示に「証明書 N」「認証情報 N（FIDO 認証情報）」バッジを表示；カード詳細に FIDO 認証情報の件数と「このカードの認証情報をクリア」ボタン（0 件時は無効）を表示；TSB によるカード全体のバックアップと復元（復元ボタンはカードツールバー）
* **証明書管理**：証明書一覧と詳細、有効期限の赤・橙・緑バッジ、鍵 / ダイジェスト / 署名アルゴリズム表示、証明書用途の解析、全項目コピー、CSR 作成（CSR / 自己署名）、証明書のエクスポート、Windows 証明書ビューアーの起動、PFX / P7B 証明書のインポート
* **安全なクラウド配布**：ローカルで鍵 + CSR を生成して署名、またはクラウドから秘密鍵 / 証明書を安全に配布（取引コードは PBKDF2-HMAC-SHA256 派生 + AES-256-CBC、または X25519 鍵交換 + AES-256-CBC）

### FIDO2 と SSH2

* **FIDO2 パスキー**：Windows セキュリティのネイティブ PIN 認証を直接使用（独自 PIN 入力欄なし）、認証情報の管理 / 単件削除（一括クリアはカード詳細内）、カード選択 + PIN 登録ウィンドウ、FIDO 認証情報ページの自動更新、FIDO 環境の状態と管理、ドライバー状態の検出
* **SSH2 管理**：登録可能な証明書一覧、スマートカードによる絞り込み、登録済み SSH サービスを有効にするスイッチ、公開鍵のコピー、システム証明書の表示、SSH 設定 / 再読み込み。SSH ログイン設定ページは状態バッジ + 指標カード（証明書 / 利用可能な鍵）+ コピー可能な Git ssh と authorized_keys の情報行 + グループ化された操作ボタン + 短い説明付きのスイッチカードで構成。本体には SSH エージェント（OpenSSH 名前付きパイプ）を内蔵し、x64 パッケージには Pageant 互換などのための任意の `resources/SSHCardAgent.exe` も同梱

### 設定と操作性

* **言語と外観**：11 言語（简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español）、ライト / ダーク / 透過モード、システム既定 / 更紗ゴシック / Maple Mono CN フォント（既定はシステムに追従）
* **起動設定**：Windows サービス方式の自動起動（ログオンセッションで起動し UAC を表示しない）、WinSSH エージェントの自動起動、「FIDO サービスの自動起動」スイッチを追加（既定はオフ。オンにすると最高権限のログオン スケジュール タスク `TPMSmartCardFido` で内蔵 FIDO ランタイムを起動し USB/IP 仮想デバイスを登録、UAC 不要。オフにするとタスクを削除してサービスを停止）、OpenSC のインストールとローカライズ
* **設定項目**：SSH ログイン、TPM 状態、FIDO 環境（状態バッジ + サービス / ドライバー / デバイス側 / 自動起動の 4 指標カード + 操作ボタン群 + ログのコピー + オプションカード + 折りたたみ可能なトラブルシューティング）、ソフトウェア情報（左寄せロゴ / バージョン / 作者 / 主な機能 / ホームページ / オープンソース ライセンス ビューアー：ライセンス見出しを中央寄せにし `===== TPMSmartCard =====` 見出しを廃止）
* **UI 体験**：カード / 証明書 / FIDO / SSH2 の 4 ページでリスト表示とカード表示を切り替え可能（設定を記憶、既定はリスト）、起動時の全画面読み込み、厳密な単一インスタンス、管理者権限で実行、既定ウィンドウ 1600×960、ライト / ダーク / 透過テーマ；サイドバーは折りたたみ / 展開可能で、ナビゲーション項目のホバー詳細表示を廃止；メッセージは右下のコピー可能なフローティング トースト通知で表示（短いメッセージは 5 秒で自動消去しホバーで一時停止、警告 / エラー / 長文は常駐、各通知にコピーと閉じるボタン）；カード削除 / 認証情報クリア / TSB 復元 / PIN / SSH などの警告・確認ダイアログは「警告アイコン + タイトル + 要点リスト + 確認チェック」構成；FIDO 認証情報ページは自動更新

### バックアップと復元

* **カード全体のバックアップ**：カードを `.tsb` にまとめる（カードデータ + デバイスレジストリ + TPM キーインデックス + デバイスプロパティ + DPAPI 平文）
* **同一 TPM への復元**：復元できるのは**同じ TPM** 上だけです（そのマシンで OS を再インストールした場合は可、**別のマシンは不可**、**カードを削除した後も復元不可**）
* **復元診断**：復元後にデバイスノード / PC/SC リーダー / DPAPI の 3 層を判定し、実行可能な結論とログを出力

---

## 🚀 はじめに

1. [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases) から対応するパッケージをダウンロードします：
   * x64 インストーラー：`TPMSmartCard-v<バージョン>-winnt-x64-setup.exe`（ローリングプレリリースは `TPMSmartCard-beta-winnt-x64-setup.exe`）
   * x64 ポータブル zip：`TPMSmartCard-v<バージョン>-winnt-x64-green.zip`（または `TPMSmartCard-beta-winnt-x64-green.zip`）
   * arm64：`TPMSmartCard-v<バージョン>-winnt-arm64-setup.exe` / `TPMSmartCard-v<バージョン>-winnt-arm64-green.zip`
2. インストーラーはウィザードに従ってインストール（OpenSC、SSH エージェント、FIDO2 コンポーネント、サービス方式の自動起動を任意で選択可能。後から「設定 → 起動設定」で有効にできます）。ポータブル版は書き込み可能なフォルダーに展開し `SmartCardAPP.exe` を実行します。**管理者として起動するため UAC を許可してください**。
3. アプリは管理者権限と**厳密な単一インスタンス**で動作します。「カード」ページでカードを作成 → 「証明書」ページで証明書をインポートまたは生成 →（任意）「FIDO」「SSH2」ページでパスキーと SSH ログインを管理します。
4. バックアップ：カードページでカードを選択してバックアップし `.tsb` を取得。復元：`.tsb` を選択して復元。
5. 言語、テーマ、自動起動（本体 / WinSSH エージェント / FIDO サービス）、OpenSC、SSH、TPM / FIDO 環境、ソフトウェア情報はすべて「設定」ページにあります。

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
| パッケージ構成 | ルートの `SmartCardAPP.exe` + `resources/`（OpenSC、Config、Import、x64 の Fido と SSHCardAgent.exe）+ `licenses/`。本体に SSH エージェントと FIDO 環境管理を内蔵し、インストーラーでサービス方式の自動起動（`SmartCardAPP.exe --service`）を設定可能 |

> Windows 7 / 8 / 8.1 および x86（32 ビット）はサポート対象外です。Python 凍結版と `-compat` 互換パッケージも削除されました。

---

## 🏗️ 技術構成

| 項目 | 内容 |
|---|---|
| 言語 / ランタイム | **Go 1.27.5+**、単一の純粋な Go デスクトップアプリ（`CGO_ENABLED=0`）。UI は **nsgo v0.7.0** |
| UI | nsgo ネイティブ GUI（レイアウト・テーマ・文言は `resources/Config/*.json` と `resources/Config/locales/*.json` で駆動） |
| カード操作 | `tpmvscmgr` + OpenSC + Go ネイティブの PnP / SetupAPI / DPAPI / 暗号実装 |
| バックアップと復元 | Go ネイティブ実装の `.tsb`（zip）パッケージ / 復元、DPAPI 暗号化とトークン借用（`desktop/internal/backend/tsb_*.go`） |
| パッケージング | 唯一の入口 `desktop/package.go`（`artifacts/package/win-x64` を出力、arm64 は `artifacts/package/win-arm64`）+ Inno Setup 6.5+ インストーラー |
| ローカライズ | `resources/Config/locales/*.json` + `resources/Config/desktop.json`、11 言語 |

> 本リポジトリは Python に依存しない純粋な Go の単一プロセス実装です。旧 Python コード、テスト、ビルドスクリプト、依存関係一覧はすべて削除済みで、リリース成果物には Python ランタイムも `*.py` ファイルも含まれません。

---

## 🛠️ 開発とビルド

必要条件：Windows 上の Go **1.27.5+**。パッケージャーは出力ディレクトリが**まだ存在しない**ことを要求します（再ビルド時は先に旧ディレクトリを削除）。

```powershell
# 1. 純粋な Go パッケージを生成（唯一のパッケージ入口。desktop ディレクトリで実行）
cd desktop
$env:TPMSMART_VERSION = "2.1"   # 任意：2 段階バージョン（2.1 / v2.1 など）。省略時は 2.0
go run package.go -out ../artifacts/package/win-x64   # 任意：-arch amd64|arm64（arm64 は ../artifacts/package/win-arm64）
cd ..

# 2. （任意）Inno Setup インストーラーをビルド（Inno Setup 6.5+ が必要）
powershell -File scripts\Build-Installer.ps1
```

バージョンは常に 2 段階の数字 `X.Y` で、Git タグには `v` を付けます（例：`v2.1`）。`desktop/package.go` は 3 段階バージョンを拒否します。

成果物：ルートの `SmartCardAPP.exe`、`resources/` に `Config/`、`OpenSC/`、アーキテクチャ別 `Import/`（`TPMImport.exe` を含む）、x64 のみ `resources/Fido/`（`fido-go.exe` + `usbip/`、`src/` なし）と `SSHCardAgent.exe`、`licenses/` に `LICENSE`、`nsgo-LICENSE.txt`、`nsgo-NOTICE.txt`、`lucide-LICENSE.txt`。arm64 パッケージは `SSHCardAgent.exe` と `resources/Fido/` ランタイムを省略します。

インストーラーの既定出力は `TPMSmartCard-v<バージョン>-winnt-x64-setup.exe`、ローリングプレリリースは `TPMSmartCard-beta-winnt-x64-setup.exe`、arm64 は `winnt-arm64` です。メイン実行ファイルのマニフェストは管理者権限（`requireAdministrator`）を要求し、`--service` はサービス方式の自動起動用です。

* 開発の詳細（実行方法、パッケージング、署名、CI、実機デバッグ）：[開発ガイド](../dev-guide.md)
* コード構成とモジュールの役割：[アーキテクチャ](../architecture.md)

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
> A：**できません**。バックアップは**同じ TPM** にのみ有効です（そのマシンで OS を再インストールした場合は可、別のマシンや別の TPM は不可）。また**削除されたカードは復元できません**（削除時に TPM 内の永続キーも消えるため）。復元後にカードが現れない場合は、デバイスまたは OS を再起動してから確認してください。
>
> **Q：復元後にカードが現れない場合は？**
>
> A：**まず再起動**してください：復元したカードは**デバイス（ドライバー）またはシステムの再起動**後にリーダー一覧へ現れることがあります。それでも現れない場合は、復元ログの 3 層判定（デバイスノード / リーダー / DPAPI）を確認してください。多くは「旧バージョンで作成したバックアップ」またはカード識別プロパティの欠落が原因です。
>
> **Q：復元後にリーダーが出ない / 証明書が表示されない場合は？**
>
> A：まず復元ログの 3 層判定（デバイスノード / リーダー / DPAPI）を確認してください。多くは「旧バージョンで作成したバックアップ」またはカード識別プロパティの欠落が原因です。[トラブルシューティング](../troubleshooting.md) に沿って切り分けるか、ログを Issue に添付してください。
>
> **Q：ネットワーク接続は必要ですか？**
>
> A：「クラウドからの証明書配布」と「更新の確認」以外はすべてオフラインで利用できます。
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

本プロジェクトは **GPL-3.0** ライセンスで公開されています。詳細は [LICENSE](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE) を参照してください。

## 🙏 引用プロジェクト

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) —— オープンソースのスマートカード ツールとミドルウェア
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. [buptczq/WinCryptSSHAgent](https://github.com/buptczq/WinCryptSSHAgent) —— 内蔵 SSH エージェント（Go 実装）の参考
