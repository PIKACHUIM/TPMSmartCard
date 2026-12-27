<div align="center">

# TPM Virtual Smartcard Manager

_一款在 Windows 上创建与管理 TPM 虚拟智能卡、证书、FIDO2 通行密钥与 SSH2 认证的图形化工具_

<img src="docs/public/images/screenshots/cards.png" width="760" alt="TPM 虚拟智能卡管理器 - 卡片管理">

基于 TPM 的虚拟智能卡提供接近物理智能卡的强度，私钥由 TPM 保护、始终不以明文导出

支持本地生成密钥与 CSR 和云端安全下发证书，替代 YubiKey、ePass 等物理卡的 PIV 需求

[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-系统要求)

🌐 [在线文档](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [架构说明](docs/architecture.md) · 💾 [备份还原](docs/design-backup-restore.md) · 🛠️ [故障排查](docs/troubleshooting.md) · 🔐 [安全模型](docs/security.md)

[English](docs/readmes/README_en.md) | 简体中文 | [繁體中文](docs/readmes/README_zh-Hant.md) | [日本語](docs/readmes/README_ja.md) | [한국어](docs/readmes/README_ko.md) | [Deutsch](docs/readmes/README_de.md) <br> [Français](docs/readmes/README_fr.md) | [Italiano](docs/readmes/README_it.md) | [Português](docs/readmes/README_pt.md) | [Русский](docs/readmes/README_ru.md) | [Español](docs/readmes/README_es.md)
</div>

---

## 🖼️ 界面预览

| 卡片管理（列表视图） | 证书管理 |
|---|---|
| <img src="docs/public/images/screenshots/cards.png" width="420" alt="卡片管理"> | <img src="docs/public/images/screenshots/certificates.png" width="420" alt="证书管理"> |
| **证书详情** | **FIDO2 通行密钥** |
| <img src="docs/public/images/screenshots/certificates-detail.png" width="420" alt="证书详情"> | <img src="docs/public/images/screenshots/fido.png" width="420" alt="FIDO2 通行密钥"> |
| **SSH2 管理** | **设置** |
| <img src="docs/public/images/screenshots/ssh2.png" width="420" alt="SSH2 管理"> | <img src="docs/public/images/screenshots/settings.png" width="420" alt="设置"> |
| **启动设置** | **关于软件** |
| <img src="docs/public/images/screenshots/settings-startup.png" width="420" alt="启动设置"> | <img src="docs/public/images/screenshots/about.png" width="420" alt="关于软件"> |
| **SSH 登录设置** | **FIDO 环境设置** |
| <img src="docs/public/images/screenshots/settings-ssh.png" width="420" alt="SSH 登录设置"> | <img src="docs/public/images/screenshots/settings-fido.png" width="420" alt="FIDO 环境设置"> |

暗色主题示例：

<img src="docs/public/images/screenshots/dark.png" width="760" alt="暗色主题">

---

## ✨ 功能

### 卡片与证书

* **虚拟 / 物理智能卡管理**：创建、删除卡片，修改 / 重置 PIN（PUK 与管理密钥），卡片详情与全字段复制，状态与密码策略标签；默认列表视图并可切换卡片视图（记忆偏好），卡片条目与卡片视图显示「证书 N」和「凭据 N（FIDO 凭据）」徽章；卡片详情显示 FIDO 凭据数量并提供「清空该卡凭据」按钮（0 条时禁用）；支持 TSB 整卡备份与还原（还原按钮在卡片工具栏）
* **证书管理**：证书列表与详情、过期红橙绿徽章、密钥 / 摘要 / 签名算法展示、证书用途解析、全字段复制、创建 CSR（CSR / 自签名）、导出证书、调用系统证书查看器、PFX / P7B 证书导入
* **云端安全下发**：本地生成密钥 + CSR 后签发；或从云端安全下发私钥 / 证书（取件码 PBKDF2-HMAC-SHA256 派生 + AES-256-CBC，或 X25519 交换密钥 + AES-256-CBC）

### FIDO2 与 SSH2

* **FIDO2 通行密钥**：直接使用 Windows 安全中心原生 PIN 认证（无自定义 PIN 输入框）；凭据管理 / 单条删除（清空入口在卡片详情）、选卡 + PIN 注册窗口、FIDO 凭据页自动刷新；FIDO 环境状态与管理、驱动状态检测
* **SSH2 管理**：可注册证书列表、按智能卡筛选、启用注册 SSH 服务开关、复制公钥、显示系统证书、SSH 设置 / 重新加载；SSH 登录设置页采用状态徽章 + 指标卡（证书 / 可用密钥）+ 可复制的 Git ssh 与 authorized_keys 信息行 + 分组操作按钮 + 带短说明的开关卡片；主程序内置 SSH 代理（OpenSSH 命名管道），x64 包另附可选的 `resources/SSHCardAgent.exe` 供 Pageant 等兼容场景使用

### 设置与体验

* **语言外观**：11 种语言（简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español），浅色 / 暗色 / 透明模式，系统默认 / 更纱黑体 / Maple Mono CN 字体（默认跟随系统）
* **启动设置**：开机自动启动本程序（Windows 服务在登录会话启动、不弹 UAC）；开机自动启动 WinSSH 代理；新增「开机自动启动 FIDO 服务」开关（默认关闭，开启后通过最高权限登录计划任务 `TPMSmartCardFido` 启动主程序内置 FIDO runtime 并注册 USB/IP 虚拟设备，无需 UAC；关闭时清理任务并停止服务）；OpenSC 安装与本地化
* **设置页**：SSH 登录、TPM 状态、FIDO 环境（状态徽章 + 4 项指标卡（服务 / 驱动 / 设备端 / 开机自启）+ 操作按钮组 + 日志复制 + 选项卡片 + 可折叠故障排查）、关于软件（Logo 左置 / 版本 / 作者 / 核心功能 / 主页 / 开源许可查看器：许可标题居中、不再显示 `===== TPMSmartCard =====` 标题）
* **界面体验**：卡片 / 证书 / FIDO / SSH2 四页均支持列表与卡片视图切换并记忆偏好（默认列表）；启动全页载入状态；严格单实例；管理员权限运行；默认窗口 1600×960；支持白 / 暗 / 透明主题；侧边栏可折叠 / 展开且导航项不再悬浮显示详情；消息以右下角可复制悬浮气泡通知展示（短消息 5 秒自动消失、悬停暂停，警告 / 错误 / 长消息常驻，每条带复制与关闭）；删除卡 / 清空凭据 / TSB 还原 / PIN / SSH 等警告与确认对话框采用「警告图标 + 标题 + 要点列表 + 确认勾选」结构

### 备份与还原

* **整卡备份**：把一张卡完整打包成 `.tsb`（卡片数据 + 设备注册表 + TPM 密钥索引 + 设备属性 + DPAPI 明文）
* **卡片还原**：只能在同一颗 TPM 上还原（在本机重装系统后可以；**换机器无效**，**删除卡片后也无法还原**）
* **还原诊断**：还原后自动判定设备节点 / 读卡器 / DPAPI 三层状态，并给出可执行的结论与日志

---

## 🚀 快速开始

1. 到 [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases) 下载对应产物：
   * x64 安装包：`TPMSmartCard-v<版本>-winnt-x64-setup.exe`（滚动预发布为 `TPMSmartCard-beta-winnt-x64-setup.exe`）
   * x64 绿色包：`TPMSmartCard-v<版本>-winnt-x64-green.zip`（或 `TPMSmartCard-beta-winnt-x64-green.zip`）
   * arm64 产物：`TPMSmartCard-v<版本>-winnt-arm64-setup.exe` / `TPMSmartCard-v<版本>-winnt-arm64-green.zip`
2. 安装版按向导安装（可选 OpenSC、SSH 代理、FIDO2 组件与服务方式开机自启，未勾选可在「设置 → 启动设置」中启用）；绿色版解压到有写权限的目录后运行 `SmartCardAPP.exe`，**需要允许 UAC 以管理员身份启动**；
3. 程序以管理员权限与**严格单实例**运行：在「卡片」页创建卡片 → 在「证书」页导入或生成证书 →（可选）在「FIDO」「SSH2」页管理通行密钥与 SSH 登录；
4. 备份：在卡片页选择卡片并备份，得到 `.tsb`；还原：选择 `.tsb` 执行还原；
5. 语言、主题、开机自启（本程序 / WinSSH 代理 / FIDO 服务）、OpenSC、SSH、TPM / FIDO 环境与关于信息都在「设置」页。

> [!IMPORTANT]
> **创建 / 删除虚拟智能卡不能在远程桌面（终端服务）会话中进行**，Windows 会拒绝并返回 `0x800704d3`。
>
> 请到本机控制台操作，或用 `mstsc /admin` 连接到控制台会话。

> [!TIP]
> 读卡所需的 [OpenSC](https://github.com/OpenSC/OpenSC/releases) 工具**已随程序分发**（程序目录的 `resources/OpenSC` 文件夹），
> 无需另外安装；安装包里的系统级 OpenSC 组件是可选项，仅供其它软件使用（PKCS#11 客户端、物理卡 minidriver 等）。

---

## 🧩 系统要求

| 项 | 要求 |
|---|---|
| 系统 | **Windows 10 1703（Build 15063）及以上 x64**；或 **Windows 11 ARM64**（原生 arm64 包，**建卡等操作需要管理员权限**） |
| 硬件 | TPM 1.2 / 2.0 或更高 |
| 系统组件 | `tpmvscmgr`、`certutil`（系统自带） |
| 随包布局 | 根目录 `SmartCardAPP.exe` + `resources/`（OpenSC、Config、Import、x64 的 Fido 与 SSHCardAgent.exe）+ `licenses/`；主程序自带 SSH 代理与 FIDO 环境管理，安装包可在安装时配置服务自启（`SmartCardAPP.exe --service`） |

> 不再支持 Windows 7 / 8 / 8.1 与 x86（32 位），也不再提供 Python 冻结版或 `-compat` 兼容包。

---

## 🏗️ 技术架构

| 维度 | 取值 |
|---|---|
| 语言 / 运行时 | **Go 1.27.5+**，单一纯 Go 桌面程序（`CGO_ENABLED=0`）；界面使用 **nsgo v0.7.0** |
| 界面 | nsgo 原生 GUI（布局、主题与文案由 `resources/Config/*.json`、`resources/Config/locales/*.json` 驱动） |
| 卡片操作 | `tpmvscmgr`（建卡 / 删卡 / 改 PIN）+ OpenSC（读卡与证书）+ Go 原生 PnP / SetupAPI / DPAPI / 加密实现 |
| 备份还原 | Go 原生实现 `.tsb`（zip）打包、还原与 DPAPI 加解密 / 令牌借用（`desktop/internal/backend/tsb_*.go`） |
| 打包 | 唯一入口 `desktop/package.go`（输出 `artifacts/package/win-x64`，arm64 为 `artifacts/package/win-arm64`），Inno Setup 6.5+ 生成安装包 |
| 多语言 | `resources/Config/locales/*.json` + `resources/Config/desktop.json`，11 种语言 |

> 仓库为纯 Go 单进程实现，不依赖 Python：全部旧 Python 代码、测试、构建脚本与依赖清单均已移除，发布产物不包含 Python 运行时或任何 `*.py` 文件。

---

## 🛠️ 开发构建

要求：Go **1.27.5+**（Windows）。打包器要求输出目录**尚不存在**（重复构建请先删除旧目录）。

```powershell
# 1. 生成纯 Go 包（唯一打包入口；在 desktop 目录执行）
cd desktop
$env:TPMSMART_VERSION = "2.1"   # 可选：两段版本号，如 2.1 / v2.1；省略默认 2.0
go run package.go -out ../artifacts/package/win-x64   # 可选：-arch amd64|arm64（arm64 用 ../artifacts/package/win-arm64）
cd ..

# 2. （可选）编译 Inno Setup 安装包（需要 Inno Setup 6.5+）
powershell -File scripts\Build-Installer.ps1
```

版本号始终是两段数字 `X.Y`，Git 标签带 `v`（如 `v2.1`）；`desktop/package.go` 会拒绝三段版本号。

产物内容：根目录 `SmartCardAPP.exe`；`resources/` 下含 `Config/`、`OpenSC/`、按架构的 `Import/`（含 `TPMImport.exe`）、x64 的 `resources/Fido/`（`fido-go.exe` + `usbip/`，不含 `src/`）与 `SSHCardAgent.exe`；`licenses/` 下含 `LICENSE`、`nsgo-LICENSE.txt`、`nsgo-NOTICE.txt`、`lucide-LICENSE.txt`。arm64 包省略 `SSHCardAgent.exe` 与 `resources/Fido/` 运行期。

安装包默认产物为 `TPMSmartCard-v<版本>-winnt-x64-setup.exe`，滚动预发布为 `TPMSmartCard-beta-winnt-x64-setup.exe`；arm64 对应 `winnt-arm64`。主程序清单要求管理员权限（`requireAdministrator`），`--service` 供服务方式开机自启使用。

* 完整开发说明（运行方式、打包、签名、CI、真机调试方法）：[开发与调试指南](docs/dev-guide.md)
* 代码结构与模块职责：[架构说明](docs/architecture.md)

---

## 💾 备份还原

一张可用的 TPM 虚拟智能卡由**五个部分**共同构成，`.tsb` 会把这五部分全部收进包里：

| 组成 | 内容 | 缺失后果 |
|---|---|---|
| 卡片数据目录 | `Tpm\<store GUID>\`（卡内文件系统与密钥 / PIN 映射） | 卡片没有内容 |
| 设备注册表 | `ROOT\SMARTCARDREADER\<实例>` 等 | 设备节点建不出来 |
| TPM 密钥索引 | `*.PCPKEY`（3 个候选目录） | 驱动找不到卡上密钥 |
| 设备属性 | 卡片名、卡片 GUID、store 绑定（ACL 保护，注册表导出拿不到） | 读卡器不会发布到 PC/SC |
| DPAPI 明文 | `keymaps` / `pinmaps` / `pinpolicy` / `blobs\*` 的明文（还原时用目标机重新加密） | 证书与私钥不显示 |

> [!WARNING]
> 因为包含上表最后一项，**`.tsb` 等同于卡片密钥材料**：请离线妥善保管，不要放进版本库、云盘或聊天工具。
>
> 还原时工具会用目标机的 DPAPI 重新加密后写回；建议同时保管好卡片名称、PIN、PUK 与管理密钥。

其它说明：

* **还原前提**：必须**同一颗 TPM**（在本机重装系统后可以还原；换机器、换TPM则不行）
* 删除卡片会清除它在 TPM 内的持久密钥，删除之后**即使有备份也无法还原**；
* 还原后**可能需要重启设备（驱动）或重启系统**，卡片才会出现在读卡器列表中；

---

## ❓ 常见问题

> **Q：为什么在远程桌面里创建卡片失败，报 `0x800704d3`？**
>
> A：Windows 禁止在终端服务会话中创建 / 删除虚拟智能卡。请在本机控制台操作，或用 `mstsc /admin` 连接控制台会话。
>
> **Q：备份能在别的机器上还原吗？**
>
> A：**不能**。备份只适用于**同一颗 TPM**：在本机重装系统后可以还原，换机器或换 TPM 都不行；而且**卡片被删除后也无法还原**（删除卡片会清除它在 TPM 内的持久密钥）。还原后若卡片没出现，先重启设备或重启系统再试。
>
> **Q：还原后卡片没出现怎么办？**
>
> A：**先重启一次**：还原后卡片可能需要**重启设备（驱动）或重启系统**才会出现在读卡器列表中。若仍不出现，看还原日志的三层判定（设备节点 / 读卡器 / DPAPI）：常见原因是「用旧版本备份的包」或缺卡片身份属性。
>
> **Q：还原后读卡器没出现 / 证书不显示怎么办？**
>
> A：先看还原日志的三层判定（设备节点 / 读卡器 / DPAPI）。常见原因是「用旧版本备份的包」或缺卡片身份属性；对照 [故障排查手册](docs/troubleshooting.md) 逐步判定，或把日志发到 Issues。
>
> **Q：需要联网吗？**
>
> A：除「云端下发证书」与「检查更新」外全部离线可用。
>
> **Q：证书链报 `CERT_E_CHAINING`？**
>
> A：签发该证书的中级 CA 没装在当前机器上，把它导入「受信任的根/中间证书」即可。

---

## 🤝 帮助支持

* 🐛 **Bug 或功能请求**：请到 [Issues](https://github.com/PIKACHUIM/TPMSmartCard/issues) 提交（附上 `%APPDATA%\TPMSmartCard\logs\` 下的日志）
* 💬 **使用问题**：也欢迎在 Issues 中讨论

---

## 📄 开源许可

本项目基于 **GPL-3.0** 许可证开源，详见 [LICENSE](LICENSE)。

## 🙏 引用项目

1. [OpenSC/OpenSC](https://github.com/OpenSC/OpenSC) —— 开源智能卡工具与中间件
2. [Microsoft Docs: Virtual Smart Cards](https://github.com/MicrosoftDocs/windows-itpro-docs/tree/public/windows/security/identity-protection/virtual-smart-cards)
3. [buptczq/WinCryptSSHAgent](https://github.com/buptczq/WinCryptSSHAgent) —— 内置 SSH 代理（Go 实现）的参考
