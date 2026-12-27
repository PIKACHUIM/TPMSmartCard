# 开发与调试指南

## 1. 环境

| 项 | 值 |
|---|---|
| 语言 / 运行时 | **Go 1.27.5+**（Windows）；纯 Go 桌面程序，`CGO_ENABLED=0` |
| 桌面程序 | `desktop/`（入口 `main_windows.go`，界面 `internal/ui`，后端 `internal/backend`，启动辅助 `internal/startup`）；界面使用 nsgo v0.7.0 |
| 打包器 | `desktop/package.go`（唯一发布打包入口） |
| 安装器 | Inno Setup **6.5+** + `install.iss`；`scripts/Build-Installer.ps1` 调用 ISCC |
| 签名 | `scripts/Sign-Windows.ps1` + `CertumSigning.ps1`（需要 Windows SDK 的 signtool 与 Certum 云证书） |
| 文档站 | `docs/`（VitePress，`npm install` / `npm run docs:dev`） |

## 2. 运行

| 目标 | 命令 | 备注 |
|---|---|---|
| 主程序（Go 源码） | `cd desktop` 后 `go run .` | 建议管理员终端；`--minimized` 只驻留托盘；传入 `.tsb` 路径进入还原流程 |
| Go 单元测试 | `cd desktop` 后 `go test ./...` | 平台：Windows |
| 完整打包集成测试 | `cd desktop` 后 `$env:TPMSMART_PACKAGE_TEST="1"; go test ./packaging` | 实际运行 `go run package.go`，较耗时 |

常用环境变量（以当前 Go 实现为准）：

| 变量 | 作用 |
|---|---|
| `TPMSMART_VERSION` | 打包时注入版本（两段数字，如 `2.1` / `v2.1`，默认 `2.0`）；同时作为 TSB 清单工具版本 |
| `TPMSMART_LANG` | 强制界面语言 |
| `TPMSMART_HOME` | 覆盖 TSB 诊断查找 `resources\OpenSC\` 工具的安装根目录 |
| `TPMSMART_SIGN_SKIP` | 置 `1` 跳过签名（安装器 / 签名脚本） |
| `TPMSMART_SIGN_REQUIRED` | 置 `1` 时签名失败即构建失败 |

## 3. 打包

| 方式 | 命令 | 产物 |
|---|---|---|
| **纯 Go（唯一打包入口）** | `cd desktop` 后 `go run package.go -out ../artifacts/package/win-x64`（arm64 用 `../artifacts/package/win-arm64`，可选 `-arch amd64\|arm64`） | 纯 Go 目录包（输出到 `artifacts/package/win-x64` 或 `win-arm64`）；输出目录必须不存在；设置 `TPMSMART_VERSION` 注入两段版本号 |
| 安装包 | `scripts/Build-Installer.ps1`（内部调 `iscc install.iss`，需要 Inno Setup 6.5+） | `release\<PackageName>-setup.exe`，默认 `TPMSmartCard-v<版本>-winnt-x64-setup.exe`（如 `TPMSmartCard-v2.0-winnt-x64-setup.exe`） |
| 签名 | `scripts/Sign-Windows.ps1` + `CertumSigning.ps1` | signtool + Certum 云签名，TSA `http://time.certum.pl`；未配置证书时优雅跳过，`TPMSMART_SIGN_REQUIRED=1` 时失败 |

**产物内容**（`desktop/package.go` 当前实际逻辑）：

* 根目录 `SmartCardAPP.exe`（纯 Go / nsgo，写入图标与清单，`TPMSMART_VERSION` 经 ldflags 注入后端版本）；
* `resources/Config/`（完整目录：locales、myfont、iconer、`desktop.json`、`global.json`、`tsb.reg`、`cacert` 等）；
* `resources/OpenSC/`（随包工具与 MSI）；
* `resources/Import/`（按架构：含 `TPMImport.exe` 及其 DLL/JSON；arm64 取 `resources/Import/arm64` 顶层运行时，不含其他架构目录或源码）；
* **仅 x64**：`resources/Fido/`（`fido-go.exe` + `usbip/`，不含 `src/`）与 `resources/SSHCardAgent.exe`（仓库存在时）；
* `licenses/` 下：`LICENSE` 以及从 nsgo 模块复制的 `nsgo-LICENSE.txt`、`nsgo-NOTICE.txt`、`lucide-LICENSE.txt`；
* 纯 Go 单进程产物，不依赖 Python。

CI 在绿色版 zip 中会额外写入 `BUILD_INFO.txt`。arm64 包省略 `resources/SSHCardAgent.exe` 与 `resources/Fido/` 运行期。

版本号规则：始终两段数字 `X.Y`，Git 标签带 `v`（如 `v2.1`）；`desktop/package.go` 拒绝三段版本号（如 `1.2.3`）；`install.iss` 的 `TPMSMART_VERSION4` 默认由 `X.Y` 补 `.0.0` 得到四段版本（如 `2.1.0.0`）。

安装器相关环境变量：`TPMSMART_VERSION`（默认 `2.0`）、`TPMSMART_VERSION4`、`TPMSMART_PACKAGENAME`（默认 `TPMSmartCard-v<版本>-winnt-x64`，如 `TPMSmartCard-v2.0-winnt-x64`）、`TPMSMART_BUILDDIR`（默认 `artifacts\package\win-x64`）、`TPMSMART_ARCH`（`x64` / `arm64`）。

## 4. CI

| 工作流 | 触发 | 产物 |
|---|---|---|
| `.github/workflows/build-client-release.yml` | push `main` → 覆盖发布到滚动预发布 `beta`；`workflow_dispatch` 可发正式 Release（可草稿） | x64 绿色版 zip + Inno 安装包（`TPMSmartCard-beta-winnt-x64-*` / `TPMSmartCard-v<X.Y>-winnt-x64-*`）；含版本唯一性校验；Certum 签名需三个 Secrets 配齐 |
| `.github/workflows/build-client-release-arm64.yml` | 改动 `desktop/**`、`resources/Config/**` 等路径的 push `main`；`workflow_dispatch` 可选 beta / release / 仅构建 | Windows 11 ARM64 绿色版 zip + Inno 安装包（`TPMSmartCard-beta-winnt-arm64-*` / `TPMSmartCard-v<X.Y>-winnt-arm64-*`）；当前不签名（`TPMSMART_SIGN_SKIP=1`） |
| `.github/workflows/build-docs.yml` | 改动 `docs/**` 等 | 文档站（GitHub Pages） |

已移除的工作流：`build-client-release-x86.yml` 与 `build-client-nuitka.yml`（x86 / Nuitka 构建线已取消）。

## 5. 代码约定

1. **失败不得伪装成"没有"**：读不到数据要么报错、要么给出明确告警；禁止静默返回空值后当作正常继续。
   读取类接口建议「失败返回 `None`、确实为空返回 `[]`」（Go 侧区分错误与空结果）。
2. **结果要三段可读**：结论（可执行的一句话）+ 逐条日志（过程）+ 现场诊断（可复核的事实），
   并落盘到 `%APPDATA%\TPMSmartCard\logs\`。日志里成功的重复细节收敛成一行，失败保留完整原因。
3. **Win32 互操作**：统一使用 `golang.org/x/sys/windows` 的句柄与指针类型，避免把 64 位句柄或指针截断成 32 位（历史实现曾因此触发 `OverflowError`）；跨 API 传递的字节数组保持明确长度与类型。
4. **权限**：主程序为 `requireAdministrator` 清单，正常启动由 Windows 请求管理员权限；`--service` 模式供开机自启服务（`TPMSmartCardAutoStart`）使用，不初始化界面。需要管理员的功能在程序内仍校验权限并提示。
5. **多语言**：新增界面文案必须走 `resources/Config/locales/*.json`（新界面还可能涉及 `resources/Config/desktop.json`），键名遵循既有前缀
   （`msg_*` / `b_*` / `theme_*` / `web_*`）；至少同步 `zh-Hans` / `zh-Hant` / `en`。
6. **文档同步**：行为变化同时更新 `docs/` 下对应文档；过程与证据写进 `devlog-*`。
7. **提交信息**：`type(scope): 中文描述`（`type` 用 `feat/fix/docs/build/chore` 等）。

## 6. 真机调试方法（本项目最容易踩的部分）

Windows 的智能卡子系统对**会话类型**和**调用者身份**很敏感，本地复现不了的坑基本都出在这里：

| 事项 | 限制 | 正确做法 |
|---|---|---|
| 建卡 / 删卡（`tpmvscmgr`） | 远程会话、SSH 会话、服务会话都会被拒（`0x800704d3` / `0x80070005`） | 在本机控制台执行；脚本化时用计划任务并勾选「只在用户登录时运行」（`schtasks /it`）落到交互会话 |
| 枚举读卡器（`SCardListReaders` / PC/SC） | 非交互会话返回 `ERROR_ACCESS_DENIED` | 同上，在交互会话里跑探针，把结果写到文件再读 |
| 读取设备属性（`{2065F23D-…}` / `{2BEED4A8-…}`） | `Enum\…\Properties` 受 ACL 保护，`reg query`/`reg export` 读不到 | 走 PnP 属性接口：`SetupDiGetDevicePropertyKeys` / `SetupDiGetDevicePropertyW`（`CM_Get_DevNode_PropertyKeys` 在 `cfgmgr32` 里没有导出，别用） |
| DPAPI（卡片 `keymaps` 等） | 数据由服务账户（SYSTEM）写入，管理员直接解密会失败（`err=-2146893813`） | 借一次 SYSTEM 令牌再调 `CryptProtectData` / `CryptUnprotectData`；借到后做一次往返探针确认可用 |
| 判断"是否同一颗 TPM" | — | 比对 EK 指纹（备份清单里记录了源机的型号/厂商/EK 指纹） |
| 判断设备节点是否真被创建 | `reg import` 返回成功**不代表**设备存在 | 用 `CM_Locate_DevNodeW` 查 PnP 设备树，或 `pnputil /enum-devices` |

**调试脚本的卫生要求**：临时脚本不得把口令、密钥写进仓库或长期留在磁盘上；用完即删
（历史上用过编译 `askpass` 的临时 SSH 助手脚本，均已按此约定清理）。留在测试机上的计划任务要
**禁用或删除**，避免被定时触发。

## 7. 工程清理记录

### 7.1 已移除的历史遗留

> 本节记录历史清理结果：旧 Python 应用、测试、构建脚本与依赖清单已全部移除；当前仅保留纯 Go 实现与唯一打包入口 `desktop/package.go`。

按「零引用 + 有替代」的标准逐项核实后移除；括号内为核实依据。

| 移除项 | 依据 | 替代 |
|---|---|---|
| 旧 Python 应用与测试（入口脚本、`Module/`、`SubApp/`、`desktop/test_backend.py`、`Fido/src/devtest/`、`templates/`、`static/`） | 已由 `desktop/` 纯 Go 实现完整替代，Go 代码与构建脚本无引用 | `desktop/internal/backend` 与 `desktop/internal/ui` |
| 旧 Python 构建脚本与依赖清单（均已删除：`BuildDesktop.py`、`BuildPackage.py`、`BuildNuitka.py`、`Builds/check_imports.py`、`Builds/NewVenv-PY313.ps1`、`Builds/BuildPackage-PY*.bat`、`requirements*.txt`、Python 缓存） | 已由纯 Go 打包器替代，CI 与安装脚本无引用 | `cd desktop` + `go run package.go -out ../artifacts/package/win-x64`、`scripts/Build-Installer.ps1` |
| `MoreConfig.exe`（7.1 MB） | 全仓库无 `startfile`/`Popen` 启动点；旧 Python 实现已移除 | — |
| `MoreConfig.spec` | 仅为上面那个 exe 的 PyInstaller 配方 | — |
| `tpmvscmgr.exe`（仓库副本） | 旧 Python 实现只用 `%SystemRoot%\System32\tpmvscmgr.exe`，无回退 | 系统自带（受支持的 Windows 10 1703+ / Win11 ARM64） |
| `install.aip`（550 KB） | Advanced Installer 工程，无任何 CI/脚本编译；`install.iss` 是唯一在用安装脚本 | `install.iss`（Inno Setup） |
| `install.rtf` | 全仓库 0 引用（Advanced Installer 许可文件残留） | — |
| `Module/CustomDateEntry.py` | 无任何 `import`、已随旧 Python 代码移除 | — |
| `Config/install.bat` | 无代码/脚本调用；相关逻辑已由 Go 实现接管 | — |
| `Images/20240901-185515.png` | 未被 README 或文档引用 | README 用另一张截图 |
| `Import/TPMImport.pdb` | C# 工具调试符号，运行期不需要 | — |
| `SubApp/__pycache__/*.pyc`（3 个） | 误提交的字节码缓存；已随 `SubApp/` 一并删除 | — |

### 7.2 明确保留（有引用或属发行必需）

`resources/SSHCardAgent.exe`（x64 可选 SSH 代理组件）、`resources/OpenSC/*.exe` 与 `opensc.dll`（读卡后端）、
`resources/OpenSC/OpenSC-0.25.1_win64-Light.msi`（安装包可选组件 + 程序内按需安装）、`resources/Setups/`（安装包编译与安装前置，缺失会导致
ISCC 编译失败）、`resources/Import/TPMImport.exe` 及其 DLL/JSON（随包运行期）、`install.iss`、
`ChineseSimplified.isl`、`resources/Config/tsb.reg`、`resources/Config/desktop.json`、`resources/Config/myfont/`、`LICENSE`、
`docs/public/images/screenshots/*.png`（README 界面截图，由 `nsgo test -target windows -screenshots` 渲染生成）、`resources/Fido/src/fido-go/`（Go 设备端/参考实现源码）。

### 7.3 待确认（需要功能决策，未擅自处理）

| 项 | 现状 | 建议 |
|---|---|---|
| `scripts/Fix-MsiPolicy.ps1` / `.bat` | 仅互相引用，无构建/CI/应用引用；用于 OpenSC MSI 安装失败（1625 / `0x80070659`）的手工排障 | 体积小、有排障价值，**建议保留**；若确定不再需要可删 |
| `resources/SSHCardAgent.exe`（4.1 MB） | x64 包随带；安装包作为可选项；主程序已内置 SSH 代理 | 保留供 Pageant 协议客户端或旧方案兼容 |
| `artifacts/` | 本地构建产物（`.gitignore` 已忽略）；`install.iss` 默认从 `artifacts\package\win-x64` 取文件 | 出安装包前不要删；重复打包前需先删除该输出目录（`package.go` 要求目录不存在） |
| `.idea/`、`release/`、`Caches/` | 本地/运行时产物，均已被 `.gitignore` 覆盖 | 无需处理 |
