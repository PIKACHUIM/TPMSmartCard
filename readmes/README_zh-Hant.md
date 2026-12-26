<div align="center">

# TPM 虛擬智慧卡管理員

_一款在 Windows 上建立與管理 TPM 虛擬智慧卡的圖形化工具_

<img src="../Images/20261016-184916.png" width="760" alt="TPM 虛擬智慧卡管理員">



以 TPM 為基礎的虛擬智慧卡提供接近實體智慧卡的強度，私鑰由 TPM 保護、始終不以明文匯出

支援在本機產生金鑰與 CSR，以及從雲端安全下發憑證，可替代 YubiKey、ePass 等實體卡的 PIV 需求


[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](../LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-系統需求)

🌐 [線上文件](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [架構說明](../docs/architecture.md) · 💾 [備份還原設計](../docs/design-backup-restore.md) · 🛠️ [疑難排解](../docs/troubleshooting.md) · 🔐 [安全模型](../docs/security.md)

[English](README_en.md) | [简体中文](../README.md) | 繁體中文 | [日本語](README_ja.md) | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | [Français](README_fr.md) | [Italiano](README_it.md) | [Português](README_pt.md) | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## ✨ 功能

### 卡片與憑證

* **虛擬智慧卡**：建立、刪除卡片，修改 / 重設 PIN、PUK 與管理金鑰
* **憑證與金鑰**：匯入、刪除、檢視 X.509 憑證與卡上金鑰物件，檢視憑證鏈與金鑰用途
* **產生與下發**：在本機產生金鑰 + CSR 後簽發；或從雲端安全下發（X25519 金鑰協商 + AES 加密）

### 備份與還原

* **整卡備份**：把一張卡完整打包成 `.tsb`（卡片資料 + 裝置登錄檔 + TPM 金鑰索引 + 裝置屬性 + DPAPI 明文）
* **同 TPM 還原**：只能在同一顆 TPM 上還原（在本機重裝系統後可以；**換機器 / 換 TPM 不行**，**刪除卡片後也無法還原**）
* DPAPI 資料在備份時解開、還原時用本機主金鑰重新加密（詳見 [備份還原設計](../docs/design-backup-restore.md)）
* **還原診斷**：還原後自動判定裝置節點 / 讀卡機 / DPAPI 三層狀態，並給出可執行的結論與日誌

### 情境與工具

* **SSH2 登入**：內建 SSH 代理（OpenSSH 具名管道）使用卡上私鑰登入遠端伺服器；x64 套件另附可選的 `resources/SSHCardAgent.exe`
* **環境工具**：安裝 / 啟動 OpenSC 與 SSH 代理、檢視 TPM 狀態、匯出憑證與公鑰
* **多語言介面**：11 種語言（简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español）

---

## 🚀 快速開始

1. 到 [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases) 下載 `TPMSmartCard-*-setup.exe`（或綠色版 zip）並安裝；
2. **以管理員身分執行**（註冊卡片裝置、讀寫系統目錄都需要管理員權限）；
3. 在「卡片管理」中建立卡片 → 匯入或產生憑證 →（可選）在「系統設定」中安裝並啟動 SSH 代理；
4. 備份：選取卡片 → 備份，得到 `.tsb`；還原：選取 `.tsb` → 還原。

> [!IMPORTANT]
> **建立 / 刪除虛擬智慧卡不能在遠端桌面（終端機服務）工作階段中進行**，Windows 會拒絕並傳回 `0x800704d3`。
>
> 請到本機主控台操作，或用 `mstsc /admin` 連線到主控台工作階段。

> [!TIP]
> 讀卡所需的 [OpenSC](https://github.com/OpenSC/OpenSC/releases) 工具**已隨程式散布**（程式目錄的 `resources/OpenSC` 資料夾），
> 無需另外安裝；安裝程式中的系統級 OpenSC 元件是選用項目，僅供其它軟體使用（PKCS#11 用戶端、實體卡 minidriver 等）。

---

## 🧩 系統需求

| 項目 | 需求 |
|---|---|
| 系統 | **Windows 10 1703（Build 15063）以上 x64**；或 **Windows 11 ARM64**（原生 arm64 套件；**建立卡片等操作需要管理員權限**） |
| 硬體 | TPM 1.2 / 2.0 或更高 |
| 系統元件 | `tpmvscmgr`、`certutil`（系統內建） |
| 隨包元件 | `resources/` 內含 OpenSC 工具、`Import`（含 `TPMImport.exe` 的 .NET 憑證匯入工具）與 `Config`；SSH 代理已內建於主程式；x64 套件另附 `resources/SSHCardAgent.exe` 與 `resources/Fido/` 執行期（`fido-go.exe`、`usbip/`）；授權檔案位於 `licenses/` |

> 不再支援 Windows 7 / 8 / 8.1 與 x86（32 位元），也不再提供 Python 凍結版或 `-compat` 相容套件。

---

## 🏗️ 技術架構

| 面向 | 取值 |
|---|---|
| 語言 / 執行環境 | **Go 1.27.5+**，單一純 Go 桌面程式（`CGO_ENABLED=0`）；介面使用 **nsgo v0.7.0** |
| 介面 | nsgo 原生 GUI（版面、主題與文案由 `resources/Config/*.json`、`resources/Config/locales/*.json` 驅動） |
| 卡片操作 | `tpmvscmgr`（建立 / 刪除 / 變更 PIN）+ OpenSC（讀卡與憑證）+ Go 原生 PnP / SetupAPI / DPAPI / 加密實作 |
| 備份還原 | Go 原生實作 `.tsb`（zip）封裝、還原與 DPAPI 加解密 / 權杖借用（`desktop/internal/backend/tsb_*.go`） |
| 封裝 | 唯一入口 `desktop/package.go`（輸出 `build/package/win-x64`，arm64 為 `build/package/win-arm64`），Inno Setup 6.5+ 產生安裝程式 |
| 多語言 | `resources/Config/locales/*.json` + `resources/Config/desktop.json`，11 種語言 |

> 本倉庫為純 Go 單行程式實作，不依賴 Python：全部舊 Python 程式碼、測試、建置腳本與依賴清單均已移除，發布產物不包含 Python 執行期或任何 `*.py` 檔案。

---

## 🛠️ 開發建置

需求：Go **1.27.5+**（Windows）。封裝器要求輸出目錄**尚不存在**（重複建置前請先刪除舊目錄）。

```powershell
# 1. 產生純 Go 套件（唯一封裝入口；在 desktop 目錄執行）
cd desktop
$env:TPMSMART_VERSION = "2.1"   # 可選：兩段版本號，如 2.1 / v2.1；省略預設 2.0
go run package.go -out ../build/package/win-x64   # 可選：-arch amd64|arm64
cd ..

# 2. （可選）編譯 Inno Setup 安裝包（需要 Inno Setup 6.5+）
powershell -File Builds\Build-Installer.ps1
```

產物內容：根目錄的 `SmartCardAPP.exe`；`resources/` 內含 `Config/`、`OpenSC/`、按架構的 `Import/`（含 `TPMImport.exe`）、x64 的 `Fido/`（`fido-go.exe` + `usbip/`，不含 `src/`）與 `SSHCardAgent.exe`；`licenses/` 內含 `LICENSE`、`nsgo-LICENSE.txt`、`nsgo-NOTICE.txt`、`lucide-LICENSE.txt`。arm64 套件省略 `SSHCardAgent.exe` 與 `Fido/` 執行期。

* 完整開發說明（執行方式、封裝、簽章、CI、真機偵錯方法）：[開發與偵錯指南](../docs/dev-guide.md)
* 程式結構與模組職責：[架構說明](../docs/architecture.md)

---

## 💾 備份還原

一張可用的 TPM 虛擬智慧卡由**五個部分**共同構成，`.tsb` 會把這五個部分全部收進包裡：

| 組成 | 內容 | 缺少的後果 |
|---|---|---|
| 卡片資料目錄 | `Tpm\<store GUID>\`（卡內檔案系統與金鑰 / PIN 對應） | 卡片沒有內容 |
| 裝置登錄檔 | `ROOT\SMARTCARDREADER\<實例>` 等 | 裝置節點建不出來 |
| TPM 金鑰索引 | `*.PCPKEY`（3 個候選目錄） | 驅動程式找不到卡上金鑰 |
| 裝置屬性 | 卡片名稱、卡片 GUID、store 綁定（受 ACL 保護，登錄檔匯出拿不到） | 讀卡機不會發布到 PC/SC |
| DPAPI 明文 | `keymaps` / `pinmaps` / `pinpolicy` / `blobs\*` 的明文（還原時用目標機重新加密） | 憑證與私鑰不會顯示 |

> [!WARNING]
> 因為包含上表最後一項，**`.tsb` 等同於卡片金鑰材料**：請離線妥善保管，不要放進版本庫、雲端硬碟或聊天工具。
>
> 還原時工具會用目標機的 DPAPI 重新加密後寫回；建議同時保管好卡片名稱、PIN、PUK 與管理金鑰。

其它說明：

* **還原前提**：必須**同一顆 TPM**（在本機重裝系統後可以還原；換機器、換 TPM 則不行）
* 刪除卡片會清除它在 TPM 內的持久金鑰，刪除之後**即使有備份也無法還原**；
* 還原後**可能需要重新啟動裝置（驅動程式）或重新啟動系統**，卡片才會出現在讀卡機清單中；

---

## ❓ 常見問題

> **Q：為什麼在遠端桌面中建立卡片會失敗，並回報 `0x800704d3`？**
>
> A：Windows 禁止在終端機服務工作階段中建立 / 刪除虛擬智慧卡。請在本機主控台操作，或用 `mstsc /admin` 連線主控台工作階段。
>
> **Q：備份能在別的機器上還原嗎？**
>
> A：**不能**。備份只適用於**同一顆 TPM**：在本機重裝系統後可以還原，換機器或換 TPM 都不行；而且**卡片被刪除後**
>
> **也無法還原**（刪除卡片會清除它在 TPM 內的持久金鑰）。還原後若卡片沒出現，先重新啟動裝置或系統再試。
>
> **Q：還原後卡片沒出現怎麼辦？**
>
> A：**先重新啟動一次**：還原後卡片可能需要**重新啟動裝置（驅動程式）或系統**才會出現在讀卡機清單中。若仍未出現，
>
> 請看還原日誌的三層判定（裝置節點 / 讀卡機 / DPAPI）：常見原因是「用舊版備份的包」或缺卡片身分屬性。
>
> **Q：還原後讀卡機沒出現 / 憑證不顯示怎麼辦？**
>
> A：先看還原日誌的三層判定（裝置節點 / 讀卡機 / DPAPI）。常見原因是「用舊版備份的包」或缺卡片身分屬性；
>
> 對照 [疑難排解手冊](../docs/troubleshooting.md) 逐步判定，或把日誌發到 Issues。
>
> **Q：需要連線網路嗎？**
>
> A：除「雲端下發憑證」外全部可離線使用。
>
> **Q：憑證鏈回報 `CERT_E_CHAINING`？**
>
> A：簽發該憑證的中繼 CA 沒安裝在目前機器上，把它匯入「受信任的根 / 中繼憑證」即可。

---

## 🤝 協助支援

* 🐛 **Bug 或功能請求**：請到 [Issues](https://github.com/PIKACHUIM/TPMSmartCard/issues) 提交（附上 `%APPDATA%\TPMSmartCard\logs\` 下的日誌）
* 💬 **使用問題**：也歡迎在 Issues 中討論

---

## 📄 開源授權

本專案以 **GPL-3.0** 授權條款開源，詳見 [LICENSE](../LICENSE)。

## 🙏 引用專案

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) —— 開源智慧卡工具與中介軟體
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. WinCryptSSHAgent —— 以智慧卡私鑰做 SSH 認證的代理程式





