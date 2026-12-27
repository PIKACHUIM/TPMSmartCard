<div align="center">

# TPM 虛擬智慧卡管理員

_一款在 Windows 上建立與管理 TPM 虛擬智慧卡、憑證、FIDO2 通行密鑰與 SSH2 認證的圖形化工具_

<img src="../public/images/screenshots/cards.png" width="760" alt="TPM 虛擬智慧卡管理員 - 卡片管理">

以 TPM 為基礎的虛擬智慧卡提供接近實體智慧卡的強度，私鑰由 TPM 保護、始終不以明文匯出

支援在本機產生金鑰與 CSR，以及從雲端安全下發憑證，可替代 YubiKey、ePass 等實體卡的 PIV 需求

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-系統需求)

🌐 [線上文件](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [架構說明](../architecture.md) · 💾 [備份還原設計](../design-backup-restore.md) · 🛠️ [疑難排解](../troubleshooting.md) · 🔐 [安全模型](../security.md)

[English](README_en.md) | [简体中文](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/README.md) | 繁體中文 | [日本語](README_ja.md) | [한국어](README_ko.md)<br>[Deutsch](README_de.md) | [Français](README_fr.md) | [Italiano](README_it.md) | [Português](README_pt.md) | [Русский](README_ru.md) | [Español](README_es.md)
</div>

---

## 🖼️ 介面預覽

| 卡片管理（清單檢視） | 憑證管理 |
|---|---|
| <img src="../public/images/screenshots/cards.png" width="420" alt="卡片管理"> | <img src="../public/images/screenshots/certificates.png" width="420" alt="憑證管理"> |
| **憑證詳情** | **FIDO2 通行密鑰** |
| <img src="../public/images/screenshots/certificates-detail.png" width="420" alt="憑證詳情"> | <img src="../public/images/screenshots/fido.png" width="420" alt="FIDO2 通行密鑰"> |
| **SSH2 管理** | **設定** |
| <img src="../public/images/screenshots/ssh2.png" width="420" alt="SSH2 管理"> | <img src="../public/images/screenshots/settings.png" width="420" alt="設定"> |
| **啟動設定** | **關於軟體** |
| <img src="../public/images/screenshots/settings-startup.png" width="420" alt="啟動設定"> | <img src="../public/images/screenshots/about.png" width="420" alt="關於軟體"> |
| **SSH 登入設定** | **FIDO 環境設定** |
| <img src="../public/images/screenshots/settings-ssh.png" width="420" alt="SSH 登入設定"> | <img src="../public/images/screenshots/settings-fido.png" width="420" alt="FIDO 環境設定"> |

暗色主題範例：

<img src="../public/images/screenshots/dark.png" width="760" alt="暗色主題">

---

## ✨ 功能

### 卡片與憑證

* **虛擬 / 實體智慧卡管理**：建立、刪除卡片，修改 / 重設 PIN（PUK 與管理金鑰），卡片詳情與全欄位複製，狀態與密碼原則標籤；預設清單檢視並可切換卡片檢視（記住偏好），卡片項目與卡片檢視顯示「憑證 N」「憑據 N（FIDO 憑據）」徽章；卡片詳情顯示 FIDO 憑據數量與「清空該卡憑據」按鈕（0 筆時停用）；支援 TSB 整卡備份與還原（還原按鈕在卡片工具列）
* **憑證管理**：憑證清單與詳情、到期紅橙綠徽章、金鑰 / 摘要 / 簽章演算法顯示、憑證用途解析、全欄位複製、建立 CSR（CSR / 自簽章）、匯出憑證、呼叫系統憑證檢視器、PFX / P7B 憑證匯入
* **雲端安全下發**：在本機產生金鑰 + CSR 後簽發；或從雲端安全下發私鑰 / 憑證（取件碼 PBKDF2-HMAC-SHA256 派生 + AES-256-CBC，或 X25519 交換金鑰 + AES-256-CBC）

### FIDO2 與 SSH2

* **FIDO2 通行密鑰**：直接使用 Windows 安全性中心原生 PIN 認證（無自訂 PIN 輸入框）；憑據管理 / 單筆刪除（清空入口在卡片詳情）、選卡 + PIN 註冊視窗、FIDO 憑據頁自動重新整理；FIDO 環境狀態與管理、驅動狀態偵測
* **SSH2 管理**：可註冊憑證清單、依智慧卡篩選、啟用註冊 SSH 服務開關、複製公鑰、顯示系統憑證、SSH 設定 / 重新載入；SSH 登入設定頁採用狀態徽章 + 指標卡（憑證 / 可用金鑰）+ 可複製的 Git ssh 與 authorized_keys 資訊列 + 分組操作按鈕 + 帶短說明的開關卡片；主程式內建 SSH 代理（OpenSSH 具名管道），x64 套件另附可選的 `resources/SSHCardAgent.exe` 供 Pageant 等相容情境使用

### 設定與體驗

* **語言外觀**：11 種語言（简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español），淺色 / 暗色 / 透明模式，系統預設 / 更紗黑體 / Maple Mono CN 字型（預設跟隨系統）
* **啟動設定**：開機自動啟動本程式（Windows 服務在工作階段登入時啟動、不彈 UAC）；開機自動啟動 WinSSH 代理；新增「開機自動啟動 FIDO 服務」開關（預設關閉，開啟後透過最高權限登入排程工作 `TPMSmartCardFido` 啟動主程式內建 FIDO runtime 並註冊 USB/IP 虛擬裝置，無需 UAC；關閉時清理工作並停止服務）；OpenSC 安裝與在地化
* **設定頁**：SSH 登入、TPM 狀態、FIDO 環境（狀態徽章 + 4 項指標卡（服務 / 驅動 / 裝置端 / 開機自啟）+ 操作按鈕組 + 日誌複製 + 選項卡片 + 可摺疊疑難排解）、關於軟體（Logo 左置 / 版本 / 作者 / 核心功能 / 首頁 / 開源授權檢視器：授權標題居中、不再顯示 `===== TPMSmartCard =====` 標題）
* **介面體驗**：卡片 / 憑證 / FIDO / SSH2 四頁皆支援清單與卡片檢視切換並記住偏好（預設清單）；啟動全頁載入狀態；嚴格單一實例；管理員權限執行；預設視窗 1600×960；支援白 / 暗 / 透明主題；側邊欄可摺疊 / 展開且導覽項目不再懸浮顯示詳情；訊息以右下角可複製懸浮氣泡通知展示（短訊息 5 秒自動消失、懸停暫停，警告 / 錯誤 / 長訊息常駐，每條帶複製與關閉）；刪除卡 / 清空憑據 / TSB 還原 / PIN / SSH 等警告與確認對話框採用「警告圖示 + 標題 + 要點清單 + 確認勾選」結構；FIDO 憑據頁自動重新整理

### 備份與還原

* **整卡備份**：把一張卡完整打包成 `.tsb`（卡片資料 + 裝置登錄檔 + TPM 金鑰索引 + 裝置屬性 + DPAPI 明文）
* **同 TPM 還原**：只能在同一顆 TPM 上還原（在本機重裝系統後可以；**換機器無效**，**刪除卡片後也無法還原**）
* **還原診斷**：還原後自動判定裝置節點 / 讀卡機 / DPAPI 三層狀態，並給出可執行的結論與日誌

---

## 🚀 快速開始

1. 到 [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases) 下載對應產物：
   * x64 安裝包：`TPMSmartCard-v<版本>-winnt-x64-setup.exe`（滾動預發布為 `TPMSmartCard-beta-winnt-x64-setup.exe`）
   * x64 綠色包：`TPMSmartCard-v<版本>-winnt-x64-green.zip`（或 `TPMSmartCard-beta-winnt-x64-green.zip`）
   * arm64 產物：`TPMSmartCard-v<版本>-winnt-arm64-setup.exe` / `TPMSmartCard-v<版本>-winnt-arm64-green.zip`
2. 安裝版依精靈安裝（可選 OpenSC、SSH 代理、FIDO2 元件與服務方式開機自啟，未勾選可稍後在「設定 → 啟動設定」啟用）；綠色版解壓到有寫入權限的目錄後執行 `SmartCardAPP.exe`，**需允許 UAC 以管理員身分啟動**；
3. 程式以管理員權限與**嚴格單一實例**執行：在「卡片」頁建立卡片 → 在「憑證」頁匯入或產生憑證 →（可選）在「FIDO」「SSH2」頁管理通行密鑰與 SSH 登入；
4. 備份：在卡片頁選擇卡片並備份，得到 `.tsb`；還原：選擇 `.tsb` 執行還原；
5. 語言、主題、開機自啟（本程式 / WinSSH 代理 / FIDO 服務）、OpenSC、SSH、TPM / FIDO 環境與關於資訊都在「設定」頁。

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
| 系統 | **Windows 10 1703（Build 15063）以上 x64**；或 **Windows 11 ARM64**（原生 arm64 套件，**建立卡片等操作需要管理員權限**） |
| 硬體 | TPM 1.2 / 2.0 或更高 |
| 系統元件 | `tpmvscmgr`、`certutil`（系統內建） |
| 隨包配置 | 根目錄 `SmartCardAPP.exe` + `resources/`（OpenSC、Config、Import、x64 的 Fido 與 SSHCardAgent.exe）+ `licenses/`；主程式內建 SSH 代理與 FIDO 環境管理，安裝包可在安裝時設定服務自啟（`SmartCardAPP.exe --service`） |

> 不再支援 Windows 7 / 8 / 8.1 與 x86（32 位元），也不再提供 Python 凍結版或 `-compat` 相容套件。

---

## 🏗️ 技術架構

| 面向 | 取值 |
|---|---|
| 語言 / 執行環境 | **Go 1.27.5+**，單一純 Go 桌面程式（`CGO_ENABLED=0`）；介面使用 **nsgo v0.7.0** |
| 介面 | nsgo 原生 GUI（版面、主題與文案由 `resources/Config/*.json`、`resources/Config/locales/*.json` 驅動） |
| 卡片操作 | `tpmvscmgr`（建立 / 刪除 / 變更 PIN）+ OpenSC（讀卡與憑證）+ Go 原生 PnP / SetupAPI / DPAPI / 加密實作 |
| 備份還原 | Go 原生實作 `.tsb`（zip）封裝、還原與 DPAPI 加解密 / 權杖借用（`desktop/internal/backend/tsb_*.go`） |
| 封裝 | 唯一入口 `desktop/package.go`（輸出 `artifacts/package/win-x64`，arm64 為 `artifacts/package/win-arm64`），Inno Setup 6.5+ 產生安裝程式 |
| 多語言 | `resources/Config/locales/*.json` + `resources/Config/desktop.json`，11 種語言 |

> 本倉庫為純 Go 單行程式實作，不依賴 Python：全部舊 Python 程式碼、測試、建置腳本與依賴清單均已移除，發布產物不包含 Python 執行期或任何 `*.py` 檔案。

---

## 🛠️ 開發建置

需求：Go **1.27.5+**（Windows）。封裝器要求輸出目錄**尚不存在**（重複建置前請先刪除舊目錄）。

```powershell
# 1. 產生純 Go 套件（唯一封裝入口；在 desktop 目錄執行）
cd desktop
$env:TPMSMART_VERSION = "2.1"   # 可選：兩段版本號，如 2.1 / v2.1；省略預設 2.0
go run package.go -out ../artifacts/package/win-x64   # 可選：-arch amd64|arm64（arm64 用 ../artifacts/package/win-arm64）
cd ..

# 2. （可選）編譯 Inno Setup 安裝包（需要 Inno Setup 6.5+）
powershell -File scripts\Build-Installer.ps1
```

版本號始終是兩段數字 `X.Y`，Git 標籤帶 `v`（如 `v2.1`）；`desktop/package.go` 會拒絕三段版本號。

產物內容：根目錄的 `SmartCardAPP.exe`；`resources/` 內含 `Config/`、`OpenSC/`、按架構的 `Import/`（含 `TPMImport.exe`）、x64 的 `resources/Fido/`（`fido-go.exe` + `usbip/`，不含 `src/`）與 `SSHCardAgent.exe`；`licenses/` 內含 `LICENSE`、`nsgo-LICENSE.txt`、`nsgo-NOTICE.txt`、`lucide-LICENSE.txt`。arm64 套件省略 `SSHCardAgent.exe` 與 `resources/Fido/` 執行期。

安裝包預設產物為 `TPMSmartCard-v<版本>-winnt-x64-setup.exe`，滾動預發布為 `TPMSmartCard-beta-winnt-x64-setup.exe`；arm64 對應 `winnt-arm64`。主程式清單要求管理員權限（`requireAdministrator`），`--service` 供服務方式開機自啟使用。

* 完整開發說明（執行方式、封裝、簽章、CI、真機偵錯方法）：[開發與偵錯指南](../dev-guide.md)
* 程式結構與模組職責：[架構說明](../architecture.md)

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
> A：**不能**。備份只適用於**同一顆 TPM**：在本機重裝系統後可以還原，換機器或換 TPM 都不行；而且**卡片被刪除後也無法還原**（刪除卡片會清除它在 TPM 內的持久金鑰）。還原後若卡片沒出現，先重新啟動裝置或系統再試。
>
> **Q：還原後卡片沒出現怎麼辦？**
>
> A：**先重新啟動一次**：還原後卡片可能需要**重新啟動裝置（驅動程式）或系統**才會出現在讀卡機清單中。若仍未出現，請看還原日誌的三層判定（裝置節點 / 讀卡機 / DPAPI）：常見原因是「用舊版備份的包」或缺卡片身分屬性。
>
> **Q：還原後讀卡機沒出現 / 憑證不顯示怎麼辦？**
>
> A：先看還原日誌的三層判定（裝置節點 / 讀卡機 / DPAPI）。常見原因是「用舊版備份的包」或缺卡片身分屬性；對照 [疑難排解手冊](../troubleshooting.md) 逐步判定，或把日誌發到 Issues。
>
> **Q：需要連線網路嗎？**
>
> A：除「雲端下發憑證」與「檢查更新」外全部可離線使用。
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

本專案以 **GPL-3.0** 授權條款開源，詳見 [LICENSE](https://github.com/PIKACHUIM/TPMSmartCard/blob/main/LICENSE)。

## 🙏 引用專案

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) —— 開源智慧卡工具與中介軟體
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. [buptczq/WinCryptSSHAgent](https://github.com/buptczq/WinCryptSSHAgent) —— 內建 SSH 代理（Go 實作）的參考
