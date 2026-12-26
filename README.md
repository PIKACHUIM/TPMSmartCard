<div align="center">

# TPM Virtual Smartcard Manager

_一款在 Windows 上创建与管理 TPM 虚拟智能卡的图形化工具_

<img src="Images/20261016-184916.png" width="760" alt="TPM 虚拟智能卡管理器">



基于 TPM 的虚拟智能卡提供接近物理智能卡的强度，私钥由 TPM 保护、始终不以明文导出

支持本地生成密钥与 CSR 和云端安全下发证书，替代 YubiKey、ePass 等物理卡的PIV需求


[![License](https://img.shields.io/badge/license-GPL--3.0-blue.svg)](LICENSE)
[![Build](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml/badge.svg)](https://github.com/PIKACHUIM/TPMSmartCard/actions/workflows/build-client-release.yml)
[![Release](https://img.shields.io/github/v/release/PIKACHUIM/TPMSmartCard?include_prereleases&label=release)](https://github.com/PIKACHUIM/TPMSmartCard/releases)
[![Platform](https://img.shields.io/badge/platform-Windows%2010%2B-0078D6.svg)](#-系统要求)

🌐 [在线文档](https://pikachuim.github.io/TPMSmartCard/)  · 🧭 [架构说明](docs/architecture.md) · 💾 [备份还原](docs/design-backup-restore.md) · 🛠️ [故障排查](docs/troubleshooting.md) · 🔐 [安全模型](docs/security.md)

[English](readmes/README_en.md) | 简体中文 | [繁體中文](readmes/README_zh-Hant.md) | [日本語](readmes/README_ja.md) | [한국어](readmes/README_ko.md) | [Deutsch](readmes/README_de.md) <br> [Français](readmes/README_fr.md) | [Italiano](readmes/README_it.md) | [Português](readmes/README_pt.md) | [Русский](readmes/README_ru.md) | [Español](readmes/README_es.md)
</div>

---

## ✨ 功能

### 卡片与凭据

* **虚拟智能卡**：创建、删除卡片，修改 / 重置 PIN、PUK 与管理密钥
* **证书与密钥**：导入、删除、查看 X.509 证书与卡上密钥对象，查看证书链与密钥用法
* **生成与下发**：本地生成密钥 + CSR 后签发；或从云端安全下发（X25519 密钥协商 + AES 加密）

### 备份与还原

* **整卡备份**：把一张卡完整打包成 `.tsb`（卡片数据 + 设备注册表 + TPM 密钥索引 + 设备属性 + DPAPI 明文）
* **卡片还原**：只能在同一颗 TPM 上还原（在本机重装系统后可以；**换机器无效**，**删除卡片后也无法还原**）
* **还原诊断**：还原后自动判定设备节点 / 读卡器 / DPAPI 三层状态，并给出可执行的结论与日志

### 场景与工具

* **SSH2登录**：**内置 SSH 代理**（不再外挂 exe）用卡上私钥登录远程服务器，公钥可一键登记到 `~/.ssh/authorized_keys`
* **环境工具**：安装 OpenSC、查看 TPM 状态、导出证书与公钥
* **语言界面**：11 种语言（简体中文 / 繁體中文 / English / 日本語 / 한국어 / Deutsch / Français / Italiano / Português / Русский / Español）

---

## 🚀 快速开始

1. 到 [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases) 下载 `TPMSmartCard-*-setup.exe`（或绿色版 zip）并安装；
2. **以管理员身份运行**（注册卡片设备、读写系统目录都需要管理员权限）；
3. 在「卡片管理」里创建卡片 → 导入或生成证书 →（可选）在「系统设置 → SSH 登录」里启用内置 SSH 代理；
4. 备份：选中卡片 → 备份，得到 `.tsb`；还原：选中 `.tsb` → 还原。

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
| 随包组件 | `resources/` 下含 OpenSC 工具、`Import`（含 `TPMImport.exe` 的 .NET 证书导入工具）与 `Config`；SSH 代理已内建在主程序里；x64 包另带 `resources/SSHCardAgent.exe` 与 `resources/Fido/` 运行期（`fido-go.exe`、`usbip/`）；许可文件在 `licenses/` |

> 不再支持 Windows 7 / 8 / 8.1 与 x86（32 位），也不再提供 Python 冻结版或 `-compat` 兼容包。

---

## 🏗️ 技术架构

| 维度 | 取值 |
|---|---|
| 语言 / 运行时 | **Go 1.27.5+**，单一纯 Go 桌面程序（`CGO_ENABLED=0`）；界面使用 **nsgo v0.7.0** |
| 界面 | nsgo 原生 GUI（布局、主题与文案由 `resources/Config/*.json`、`resources/Config/locales/*.json` 驱动） |
| 卡片操作 | `tpmvscmgr`（建卡 / 删卡 / 改 PIN）+ OpenSC（读卡与证书）+ Go 原生 PnP / SetupAPI / DPAPI / 加密实现 |
| 备份还原 | Go 原生实现 `.tsb`（zip）打包、还原与 DPAPI 加解密 / 令牌借用（`desktop/internal/backend/tsb_*.go`） |
| 打包 | 唯一入口 `desktop/package.go`（输出 `build/package/win-x64`，arm64 为 `build/package/win-arm64`），Inno Setup 6.5+ 生成安装包 |
| 多语言 | `resources/Config/locales/*.json` + `resources/Config/desktop.json`，11 种语言 |

> 仓库为纯 Go 单进程实现，不依赖 Python：全部旧 Python 代码、测试、构建脚本与依赖清单均已移除，发布产物不包含 Python 运行时或任何 `*.py` 文件。

---

## 🛠️ 开发构建

要求：Go **1.27.5+**（Windows）。打包器要求输出目录**尚不存在**（重复构建请先删除旧目录）。

```powershell
# 1. 生成纯 Go 包（唯一打包入口；在 desktop 目录执行）
cd desktop
$env:TPMSMART_VERSION = "2.1"   # 可选：两段版本号，如 2.1 / v2.1；省略默认 2.0
go run package.go -out ../build/package/win-x64   # 可选：-arch amd64|arm64（arm64 用 ../build/package/win-arm64）
cd ..

# 2. （可选）编译 Inno Setup 安装包（需要 Inno Setup 6.5+）
powershell -File Builds\Build-Installer.ps1
```

版本号始终是两段数字 `X.Y`，Git 标签带 `v`（如 `v2.1`）；`desktop/package.go` 会拒绝三段版本号。

产物内容：根目录 `SmartCardAPP.exe`；`resources/` 下含 `Config/`、`OpenSC/`、按架构的 `Import/`（含 `TPMImport.exe`）、x64 的 `Fido/`（`fido-go.exe` + `usbip/`，不含 `src/`）与 `SSHCardAgent.exe`；`licenses/` 下含 `LICENSE`、`nsgo-LICENSE.txt`、`nsgo-NOTICE.txt`、`lucide-LICENSE.txt`。arm64 包省略 `SSHCardAgent.exe` 与 `Fido/` 运行期。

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
> A：**不能**。备份只适用于**同一颗 TPM**：在本机重装系统后可以还原，换机器或换 TPM 都不行；而且**卡片被删除后**
> 
> **也无法还原**（删除卡片会清除它在 TPM 内的持久密钥）。还原后若卡片没出现，先重启设备或重启系统再试。
> 
> **Q：还原后卡片没出现怎么办？**
> 
> A：**先重启一次**：还原后卡片可能需要**重启设备（驱动）或重启系统**才会出现在读卡器列表中。若仍不出现，
> 
> 看还原日志的三层判定（设备节点 / 读卡器 / DPAPI）：常见原因是「用旧版本备份的包」或缺卡片身份属性。
> 
> **Q：还原后读卡器没出现 / 证书不显示怎么办？**
> 
> A：先看还原日志的三层判定（设备节点 / 读卡器 / DPAPI）。常见原因是「用旧版本备份的包」或缺卡片身份属性；
> 
> 对照 [故障排查手册](docs/troubleshooting.md) 逐步判定，或把日志发到 Issues。
> 
> **Q：需要联网吗？**
> 
> A：除「云端下发证书」外全部离线可用。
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



