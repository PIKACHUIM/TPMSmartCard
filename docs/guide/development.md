# 开发方式

面向要改代码、出安装包的人。工程侧更细的约定见
[架构说明](/architecture)、[开发与调试指南](/dev-guide)、[安全模型](/security)。

## 1. 技术栈与代码结构

| 维度 | 取值 |
|---|---|
| 语言 / 运行时 | **Go 1.27.5+**，单一纯 Go 桌面程序（`CGO_ENABLED=0`） |
| 界面 | **nsgo v0.7.0** 原生 GUI，布局、主题与文案由 `resources/Config/*.json`、`resources/Config/locales/*.json` 驱动 |
| 卡片操作 | `tpmvscmgr` + OpenSC（随包）+ Go 原生 PnP / SetupAPI / DPAPI / 加密实现；证书流程调用 `certutil` / `certreq` |
| 备份还原 | Go 原生 `.tsb`（zip）打包 / 还原、DPAPI 加解密与令牌借用（`desktop/internal/backend/tsb_*.go`） |
| 打包 | 唯一入口 `desktop/package.go`，产物目录 `artifacts/package/win-x64`（arm64 为 `artifacts/package/win-arm64`）；Inno Setup 6.5+ 出安装器 |

```
desktop/                纯 Go 桌面程序（唯一发布实现）
├─ main_windows.go      入口：窗口、--minimized、.tsb 参数、后台启动
├─ internal/ui/         nsgo 界面（卡片 / 证书 / FIDO / SSH2 / 设置 / 表单）
├─ internal/backend/    原生后端：扫描、卡片、证书、TSB、云端导入、SSH、FIDO、设置、更新
├─ internal/startup/    开机自启、OpenSC 安装与本地化辅助
├─ package.go           纯 Go 打包器（唯一打包入口，含资源注入与运行期复制）
└─ packaging/           打包器集成测试
resources/              随包运行资源（与打包产物布局一致）
├─ Config/              文案与配置（desktop.json、global.json、locales）、字体、图标、tsb.reg、cacert
├─ OpenSC/              随包 OpenSC 工具与 MSI
├─ Import/              TPMImport 运行期（顶层为 x64；arm64/ 为 arm64 宿主）
├─ Fido/                x64 FIDO2 运行期（fido-go.exe、usbip/；src/ 含源码，不打包）
├─ Setups/              安装包编译前置（VC++ 运行库；不随绿色包分发）
└─ SSHCardAgent.exe     x64 可选 SSH 密钥代理
install.iss             Inno Setup 安装脚本
scripts/                安装器 / 签名 / 校验脚本
artifacts/              本地构建产物（.gitignore；默认输出 artifacts/package/win-*）
release/                发布产物与备份（.gitignore）
.github/workflows/      CI：x64 发布、arm64 发布、文档站
docs/                   文档（含本站；docs/readmes/ 多语言 README，docs/public/images/ 图片）
```

模块职责的完整划分见[架构说明 §3](/architecture#_3-模块分层)。

## 2. 环境准备

```powershell
# 1. 安装 Go 1.27.5+（确认 go version 可用）
go version

# 2. 进入 Go 桌面目录，可选下载模块
cd desktop
go mod download

# 3. （可选）安装 Inno Setup 6.5+ 用于编译安装包；签名需要 Windows SDK 的 signtool 与 Certum 云证书
```

* 当前构建与运行均不需要 Python；仓库已移除全部 Python 源码、测试、旧构建脚本与依赖清单。

## 3. 运行与自检

| 目标 | 命令 | 备注 |
|---|---|---|
| 主程序（源码运行） | `cd desktop` 后 `go run .` | 建议以管理员身份运行终端；支持 `--minimized` 只驻留托盘、传入 `.tsb` 路径 |
| Go 单元测试 | `cd desktop` 后 `go test ./...` | 覆盖启动、偏好、打包器及后端契约等（平台：Windows） |
| 完整打包集成测试 | `cd desktop` 后 `$env:TPMSMART_PACKAGE_TEST="1"; go test ./packaging` | 会实际调用 `go run package.go`，较耗时 |

常用环境变量（以当前 Go 实现为准）：

| 变量 | 作用 |
|---|---|
| `TPMSMART_VERSION` | 版本号注入：打包时要求两段数字（如 `2.1` / `v2.1`，默认 `2.0`）；也写入 TSB 清单工具版本 |
| `TPMSMART_LANG` | 强制界面语言 |
| `TPMSMART_HOME` | 覆盖 TSB 诊断时查找 `resources\OpenSC\` 工具的安装根目录 |
| `TPMSMART_SIGN_SKIP` / `TPMSMART_SIGN_REQUIRED` | 控制签名跳过 / 强制签名（CI 用） |

## 4. 打包与发布

| 方式 | 命令 | 产物 |
|---|---|---|
| **纯 Go（唯一打包入口）** | `cd desktop` 后 `go run package.go -out ../artifacts/package/win-x64`（arm64 用 `../artifacts/package/win-arm64`，可选 `-arch amd64\|arm64`） | `artifacts/package/win-x64/` 或 `artifacts/package/win-arm64/`（输出目录必须不存在）；设置 `TPMSMART_VERSION` 注入版本 |
| 安装包 | `scripts/Build-Installer.ps1`（内部调 `iscc install.iss`，需要 Inno Setup 6.5+） | `release\<PackageName>-setup.exe`，默认 `TPMSmartCard-v<版本>-winnt-x64-setup.exe`（如 `TPMSmartCard-v2.0-winnt-x64-setup.exe`） |
| 签名 | `scripts/Sign-Windows.ps1` + `CertumSigning.ps1` | signtool + Certum 云签名，TSA `time.certum.pl`；未配置证书时优雅跳过，`TPMSMART_SIGN_REQUIRED=1` 时失败 |

* **纯 Go 打包细节**：
  * `desktop/package.go` 在 `desktop/` 目录执行，`-out` 指定的目录**必须尚不存在**；
  * `-arch` 支持 `amd64`（默认当前构建机架构）与 `arm64`；**不接受 `x86`**，`-compat` 会明确报错退出；
  * 可选环境变量 `TPMSMART_VERSION` 必须是两段数字（可带 `v` 前缀，如 `2.1` / `v2.1`，默认 `2.0`），通过 `-ldflags` 注入 `tpmsmartcard/desktop/internal/backend.version`；三段版本号会被拒绝；
  * 产物：根目录 `SmartCardAPP.exe`；`resources/` 下含 `Config/`（locales、myfont、iconer、`desktop.json`、`global.json`、`tsb.reg`、`cacert` 等全量）、`OpenSC/`、按架构的 `Import/`（含 `TPMImport.exe`）、x64 的 `resources/Fido/`（`fido-go.exe` + `usbip/`，不含 `src/`）与 x64 的 `SSHCardAgent.exe`（存在时）；`licenses/` 下含 `LICENSE`、`nsgo-LICENSE.txt`、`nsgo-NOTICE.txt`、`lucide-LICENSE.txt`；
  * arm64 包省略 `resources/SSHCardAgent.exe` 与 `resources/Fido/` 运行期；产物为纯 Go 单进程程序，不依赖 Python。
* **版本号规则**：始终两段数字 `X.Y`，Git 标签带 `v`（如 `v2.1`）；安装包内部四段版本由 `install.iss` 的 `TPMSMART_VERSION4` 或默认补 `.0.0` 得到（如 `2.1.0.0`）。
* **安装包环境变量**（`install.iss`）：`TPMSMART_VERSION`（默认 `2.0`）、`TPMSMART_VERSION4`、`TPMSMART_PACKAGENAME`（默认 `TPMSmartCard-v<版本>-winnt-x64`，如 `TPMSmartCard-v2.0-winnt-x64`）、`TPMSMART_BUILDDIR`（默认 `artifacts\package\win-x64`）、`TPMSMART_ARCH`（`x64` / `arm64`）。
* **CI 工作流**：

  | 工作流 | 触发 | 产物 |
  |---|---|---|
  | `build-client-release.yml` | push `main` → 覆盖发布到滚动预发布 `beta`；手动触发可发正式 Release（可草稿） | x64 绿色版 zip + Inno 安装包；含版本唯一性校验；Certum 签名需三个 Secrets 配齐 |
  | `build-client-release-arm64.yml` | 改动 `desktop/**`、`resources/Config/**` 等路径的 push `main`；手动触发可 beta / release / 仅构建 | Windows 11 ARM64 绿色版 zip + 安装包（当前不签名） |
  | `build-docs.yml` | 改动 `docs/**` 等 | 文档站（GitHub Pages），见 [文档站部署](/guide/deploy-docs) |

  > 已移除：`build-client-release-x86.yml` 与 `build-client-nuitka.yml`（x86 / Nuitka 线已取消）。

## 5. 代码约定（改代码前先看）

1. **失败不得伪装成"没有"**：读不到数据要么报错、要么给出明确告警；禁止静默返回空值后当作正常继续。
   读取类接口建议「失败返回 `None`、确实为空返回 `[]`」（Go 侧对应区分错误与空结果）。
2. **结果要三段可读**：结论（可执行的一句话）+ 逐条日志（过程）+ 现场诊断（可复核的事实），
   并落盘到 `%APPDATA%\TPMSmartCard\logs\`。成功的重复细节收敛成一行，失败保留完整原因。
3. **Win32 互操作**：统一使用 `golang.org/x/sys/windows` 的句柄与指针类型，避免把 64 位句柄或指针截断成 32 位；跨 API 传递的字节数组保持明确长度与类型。
4. **权限**：主程序为 `requireAdministrator` 清单，正常启动由 Windows 请求管理员权限；`--service` 模式供开机自启服务使用，不初始化界面。需要管理员的功能在程序内仍校验权限并提示。
5. **多语言**：新增界面文案必须走 `resources/Config/locales/*.json`（新界面还可能涉及 `resources/Config/desktop.json`），键名遵循既有前缀
   （`msg_*` / `b_*` / `theme_*` / `web_*`），至少同步 `zh-Hans` / `zh-Hant` / `en`。
6. **文档同步**：行为变化同时更新 `docs/` 下对应文档；过程与证据写进 `devlog-*`。
7. **提交信息**：`type(scope): 中文描述`（`type` 用 `feat/fix/docs/build/chore` 等）。

## 6. 真机调试：本项目最容易踩的部分

Windows 的智能卡子系统对**会话类型**与**调用者身份**很敏感，本地复现不了的坑基本都在这里：

| 事项 | 限制 | 正确做法 |
|---|---|---|
| 建卡 / 删卡（`tpmvscmgr`） | 远程会话、SSH 会话、服务会话都会被拒（`0x800704d3` / `0x80070005`） | 在本机控制台执行；脚本化时用计划任务并勾选「只在用户登录时运行」落到交互会话 |
| 枚举读卡器（PC/SC） | 非交互会话返回 `ERROR_ACCESS_DENIED` | 同上；把探针结果写到文件再读 |
| 读设备属性（`{2065F23D-…}` / `{2BEED4A8-…}`） | `Enum\…\Properties` 受 ACL 保护，`reg query` / `reg export` 读不到 | 走 PnP 属性接口：`SetupDiGetDevicePropertyKeys` / `SetupDiGetDevicePropertyW` |
| DPAPI（卡上 `keymaps` 等） | 数据由服务账户（SYSTEM）写入，管理员直接解密会失败 | 借一次 SYSTEM 令牌再调 `CryptProtectData` / `CryptUnprotectData`，借到后做往返探针 |
| 判断设备节点是否真被创建 | `reg import` 返回成功**不代表**设备存在 | 用 `CM_Locate_DevNodeW` 查 PnP 设备树，或 `pnputil /enum-devices` |
| 判断"是否同一颗 TPM" | — | 比对 EK 指纹（备份清单里记录了源机的型号 / 厂商 / EK 指纹） |

**调试脚本的卫生要求**：临时脚本不得把口令、密钥写进仓库或长期留在磁盘上，用完即删；
留在测试机上的计划任务要禁用或删除，避免被定时触发。相关约定见
[开发与调试指南 §6](/dev-guide#_6-真机调试方法-本项目最容易踩的部分)。

## 7. 文档与本站

* 工程文档统一放在 `docs/`，文件名用小写英文 + 连字符，**结论与过程分离**
  （结论进正式文档，逐日过程进 `devlog-*`）；
* 本文档站（VitePress）的源码就在 `docs/` 下：新增页面 = 在 `docs/guide/` 里加一个 `.md`，
  再到 `docs/.vitepress/config.mts` 的 `sidebar` 里登记；
* 本地预览：`cd docs && npm install && npm run docs:dev`；
* 部署方式见 [文档站部署](/guide/deploy-docs)。
