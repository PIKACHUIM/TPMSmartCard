# 架构说明

> 定位：把「TPM 虚拟智能卡管理工具」的结构讲清楚 —— 有哪些进程、代码怎么分层、界面与配置怎么驱动、
> 依赖哪些系统组件、数据落在哪里。设计细节见 [`design-backup-restore.md`](design-backup-restore.md)。

## 1. 项目定位

面向 Windows 10 1703（Build 15063）及以上 x64 / Windows 11 ARM64 的纯 Go 桌面工具，用于**创建与管理 TPM 虚拟智能卡**（TPM Virtual Smart Card），
并管理卡上的 X.509 证书与密钥：建卡 / 删卡 / 改 PIN、导入与导出证书、本地生成密钥与 CSR / 自签名证书、
云端安全下发证书、借助 OpenSC 与内置 SSH 代理把卡用于 SSH 登录，以及整卡 `.tsb` 备份与还原。
底层依赖 Windows 自带的 `tpmvscmgr`、`certutil`、`certreq`、随包分发的 OpenSC 工具与 TPM 硬件。

## 2. 进程与入口

| 入口 | 形态 | 说明 |
|---|---|---|
| `desktop/main_windows.go` ★ | 纯 Go 桌面程序（nsgo 原生 GUI，`SmartCardAPP.exe`） | 解析 `--minimized`、`.tsb` 路径等参数；定位含 `Config` 的程序根目录；初始化 `ui.App` 与进程内原生后端；`nsgo.Run` 启动窗口 |
| `desktop/internal/ui` | GUI 层 | 卡片管理、证书管理、FIDO、SSH2、设置、表单与主题；所有状态通过 `backend.Client.Call` 调用 |
| `desktop/internal/backend` | 原生后端（进程内） | 读卡扫描、卡片操作、证书流程、云端导入、TSB 备份还原、SSH 代理、FIDO2 凭据存储 / CTAP2 设备端核心、偏好设置、更新检查 |
| `desktop/package.go` | 打包器（`//go:build ignore`） | 唯一发布打包入口：交叉编译 `SmartCardAPP.exe`、注入图标 / 清单 / 版本，复制运行期资源 |
| `desktop/internal/startup` | 启动辅助 | 开机自启（计划任务 / Run 键）、OpenSC 安装、语言与路径辅助 |

当前实现是**纯 Go 单进程**：不启动独立后端进程或 Web 服务，也不依赖 Python。仓库内的旧 Python 实现、测试、构建脚本与依赖清单已全部移除。

## 3. 模块分层

Go 桌面代码位于 `desktop/`：

| 分层 | 位置 / 文件 | 职责 |
|---|---|---|
| **界面** | `desktop/internal/ui/app_windows.go` ★ | 应用状态、路由、刷新与后端请求分发 |
| | `home_windows.go`、`navigation_windows.go`、`forms_windows.go` | 卡片列表 / 详情、侧栏导航、建卡 / 导入 / CSR / 删除等表单 |
| | `settings_windows.go`、`theme_windows.go`、`about_windows.go` | 外观、启动、SSH、TPM、FIDO、关于与更新、主题 |
| | `services_windows.go`、`card_format_windows.go` | 服务提示与卡片显示格式化 |
| **原生后端** | `desktop/internal/backend/client_windows.go` | `Client.Call` 方法路由与结果结构 |
| | `scan_windows.go` | OpenSC 读卡器 / 序列号 / PIN / 密钥与证书扫描 |
| | `cardops_windows.go` | `tpmvscmgr` 建卡 / 删卡、OpenSC 改 PIN / 重置 PIN、`certutil` 导入 PFX / 删除密钥 |
| | `enrollment_windows.go` | `certreq` 生成 CSR / 自签名证书 / 接受 P7B、CSP 列表 |
| | `certificates_windows.go` | 证书详情解析、系统查看器打开、导出 `.crt` |
| | `cloud_windows.go` | 云端下发导入：取件码（PBKDF2-HMAC-SHA256 + AES-256-CBC）与交换密钥（X25519） |
| | `tsb_windows.go`、`tsb_device_*_windows.go` | `.tsb` 打包 / 校验 / 还原；设备属性、DPAPI 令牌借用、TPM 指纹、FIDO 凭据随卡备份与还原 |
| | `ssh_windows.go`、`sshagent_windows.go` | 证书目录 / 公钥登记 / `~/.ssh/authorized_keys` 维护；内置 OpenSSH 命名管道 SSH 代理 |
| | `fido_cbor.go`、`fido_helpers_windows.go`、`fido_clientpin_windows.go`、`fido_store_windows.go`、`fido_ctap_windows.go`、`fido_runtime_windows.go`、`fido_service_windows.go`、`fido_api_windows.go` | FIDO2 完整 Go 实现：CBOR 编解码、clientPIN 密码学、凭据存储与设置、CTAP2 设备端核心（GetInfo / MakeCredential / GetAssertion / ClientPIN 等）、设备运行期与命名管道服务、API 及与 `Client.Call` / `scan` / UI 的接线，并支持 TSB 中的 FIDO 凭据备份/还原 |
| | `preferences_windows.go`、`update_windows.go` | 设置 / 主题 / 语言、关于与检查更新 |
| **启动辅助** | `desktop/internal/startup/*` | 开机自启项管理、OpenSC 安装与本地化 |
| **打包** | `desktop/package.go` | Go 构建、图标与清单资源注入、版本注入、产物复制 |
| | `desktop/packaging/package_test.go` | 打包器参数与产物内容测试 |

> **原生后端文件清单**（`desktop/internal/backend/`，均为纯 Go 实现）：
> `client_windows.go`（`Client.Call` 路由）、`scan_windows.go`、`cardops_windows.go`、`enrollment_windows.go`、
> `certificates_windows.go`、`cloud_windows.go`、`preferences_windows.go`、`update_windows.go`、`ssh_windows.go`、
> `sshagent_windows.go`、`tsb_windows.go`、`tsb_device_windows.go`、`tsb_device_dpapi_windows.go`、
> `tsb_device_fido_windows.go`、`tsb_device_props_windows.go`、`tsb_device_restore_windows.go`、
> `tsb_device_tpm_windows.go`、`fido_cbor.go`、`fido_helpers_windows.go`、`fido_clientpin_windows.go`、
> `fido_store_windows.go`、`fido_ctap_windows.go`、`fido_runtime_windows.go`、`fido_service_windows.go`、
> `fido_api_windows.go`；测试文件为对应的 `*_test.go`。

## 4. 依赖的外部程序

| 程序 | 用途 | 来源 |
|---|---|---|
| `tpmvscmgr.exe` | 建卡 / 删卡 / 改 PIN（**必须在本地控制台会话**执行） | 只使用 `%SystemRoot%\System32\tpmvscmgr.exe`（Windows 自带）；代码中**没有**回退逻辑 |
| `certutil.exe` | 导入 PFX（`-importpfx`）、删除密钥（`-delkey`）、列出 CSP | 系统自带 |
| `certreq.exe` | 生成 CSR / 自签名证书（`-new -f`）、接受 P7B（`-Accept -machine`） | 系统自带 |
| OpenSC 工具（`opensc-tool.exe`、`pkcs15-tool.exe` 等） | 读卡、读序列号 / PIN / 密钥 / 证书 | **随程序分发**（`resources/OpenSC/` 目录），系统级安装可选 |
| `resources/Import/TPMImport.exe`（.NET） | 随包证书导入运行期组件（按架构提供） | 随程序分发 |
| `resources/SSHCardAgent.exe` | WinCryptSSHAgent，外挂 SSH 代理（可选，**仅 x64**） | 第三方，随程序分发 |
| `resources/Fido/fido-go.exe` + `resources/Fido/usbip/` | FIDO2 设备端 / 虚拟 USB 总线驱动运行期（**仅 x64**） | 随程序分发（不含 `src/`） |
| 内置 SSH 代理 | 监听 `\\.\pipe\openssh-ssh-agent`，用卡上证书私钥签名 | Go 原生实现，运行在主程序进程内 |

说明：当前 Go 原生读卡只走 OpenSC，不包含 `certutil` 回退分支；内置 SSH 代理与外挂 `SSHCardAgent.exe` 共用同一管道，默认推荐内置代理。

## 5. 界面与配置驱动

* 技术栈：**Go + nsgo** 原生 GUI；界面由 Go 代码实现，文案与配置来自 `resources/Config/`（`locales/*.json`、`desktop.json`、`global.json` 等）。
* `resources/Config/locales/*.json` 保存 11 种语言；`resources/Config/desktop.json` 保存桌面版新增文案与覆盖项；
  旧 ttkbootstrap 时代的布局与主题 JSON（`tables.json`、`frames.json`、`button.json`、`labels.json`、`cncode.json`、`themes.json`）已清理。
* 资源：`resources/Config/iconer/*`、`resources/Config/myfont/*`、`resources/Config/cacert/*`。
* 旧 Python Web 参考端及其 `templates/`、`static/` 资源已随 Python 代码一并移除。

## 6. 多语言机制

* 语言包：`resources/Config/locales/<code>.json`，扁平「键 → 字符串（或字符串数组）」；`_` 前缀为元数据
  （`_name` / `_font` / `_wide` / `_extends`）。当前 **11 种**：`de en es fr it ja ko pt ru zh-Hans zh-Hant`。
* Go 后端 `preferences_windows.go` 加载 `resources/Config/locales`，以 `zh-Hans` / `en` 兜底并按 `_extends` 合并继承链；
  再叠加 `resources/Config/desktop.json` 中对应语言（以及 `en`）的桌面版文案。
* 选择优先级：用户设置 > `TPMSMART_LANG` > 系统 UI 语言 > `zh-Hans`。
* 键命名规律：`msg_set_*` / `msg_tpm_*` / `msg_bak_*` / `msg_rec_*` / `msg_cert_*`、按钮 `b_*`、`theme_*`、`web_*`、
  以及表格列名（`card_name` / `cert_guid` / `pub_length` 等）。

## 7. 运行时路径与数据

| 用途 | 路径 | 备注 |
|---|---|---|
| 程序根目录 | 含 `resources\Config` 子目录的那个目录（安装目录 / 绿色版解压目录） | TSB 诊断可用 `TPMSMART_HOME` 覆盖查找 `resources/OpenSC/` 的根目录 |
| 用户设置 | `%APPDATA%\TPMSmartCard\settings.json` | 语言、主题、SSH 等（Go 通过 `os.UserConfigDir()` 定位） |
| 备份 / 还原日志 | `%APPDATA%\TPMSmartCard\logs\<tag>-<时间戳>.log` | 另有 `enum-orphan-<uid>.reg` 等取证文件 |
| FIDO2 运行期数据 | `%APPDATA%\TPMSmartCard\Fido\` | 按卡保存的 FIDO2 凭据数据 |
| `.tsb` 备份包 | 用户自选；默认名 `卡片名-实例编号.tsb` | 格式见 `design-backup-restore.md` §2 |
| 卡片数据（系统侧） | `%SystemRoot%\ServiceProfiles\LocalService\AppData\Local\Microsoft\Windows\SmartCard\Tpm\<store GUID>\` | 见 §8 |
| 设备节点（系统侧） | `HKLM\SYSTEM\CurrentControlSet\Enum\ROOT\SMARTCARDREADER\<实例>` | `Properties` 子键受 ACL 保护 |

## 8. 卡片数据模型（本工程的核心认识）

一张可用的 TPM 虚拟智能卡由**五个部分**共同构成，缺任何一项都会表现为
「还原成功但卡片没出现 / 证书不显示」：

```
       ┌─────────────────────────────┐
       │ ① PnP 设备节点               │  Enum\ROOT\SMARTCARDREADER\<实例>
       │   （tpmvsc.dll + 模拟器驱动）│
       └──────────────┬──────────────┘
                      │ ④ 设备属性（ACL 保护）
                      │    {2065F23D-…},2 = store 路径
                      │    {2BEED4A8-…}   = 卡片名 / 驱动信息 ← 决定读卡器是否发布
                      ▼
       ┌─────────────────────────────┐        ┌──────────────────────────┐
       │ ② 卡片数据目录 store         │◀──────▶│ ③ TPM 密钥索引 *.PCPKEY   │
       │   keymaps / pinmaps /        │        │   「KSP 密钥名 → TPM 对象」│
       │   pinpolicy / blobs / fs     │        │   在 3 个候选目录下        │
       └──────────────┬──────────────┘        └──────────────────────────┘
                      │ ⑤ keymaps 等 5 个文件 = DPAPI blob（用户作用域，"TPMVSC"）
                      ▼
       ┌─────────────────────────────┐
       │ 源机 DPAPI 主密钥             │  ← 换机后不存在，必须"解密→重新加密"
       └─────────────────────────────┘
```

依赖关系（还原顺序即由此决定）：④ 决定读卡器是否发布 → ② 提供卡内数据 →
③ 让驱动找到卡上密钥 → ⑤ 决定密钥容器能否建起来（证书才会出现）。

## 9. 平台、版本与发布

* **支持平台**：Windows 10 1703（Build 15063）+ x64（`amd64`）；Windows 11 ARM64（`arm64`，OpenSC 仍为 x64 工具、依赖 Win11 x64 仿真）。
  不再支持 Windows 7 / 8 / 8.1 与 x86（32 位）。
* **版本号**：始终两段数字 `X.Y`，Git 标签带 `v`（如 `v2.1`）。打包器读取 `TPMSMART_VERSION`（可带 `v` 前缀，省略默认 `2.0`）
  并以 `-ldflags -X .../backend.version=X.Y` 注入；`install.iss` 使用 `TPMSMART_VERSION` / `TPMSMART_VERSION4`
  （四段版本默认由 `X.Y` 补 `.0.0` 得到）。
* **唯一打包入口**：`desktop/package.go`，在 `desktop` 目录运行 `go run package.go -out ../artifacts/package/win-x64`
  （可选 `-arch amd64|arm64`，arm64 输出目录为 `../artifacts/package/win-arm64`；输出目录必须不存在）。产物包含：

| 产物 | 说明 |
|---|---|
| `SmartCardAPP.exe` | 根目录：纯 Go + nsgo 主程序（含图标与清单资源） |
| `resources/Config/` | 完整配置目录（locales、myfont、iconer、`desktop.json`、`global.json`、`tsb.reg`、`cacert` 等） |
| `resources/OpenSC/` | 随包 OpenSC 工具与 MSI |
| `resources/Import/` | 当前架构的 `TPMImport.exe` 及 DLL/JSON 运行期（arm64 取 `resources/Import/arm64`） |
| `resources/Fido/` | **仅 x64**：`fido-go.exe` + `usbip/`（不含 `src/`） |
| `resources/SSHCardAgent.exe` | **仅 x64**（仓库存在时）：可选外挂 SSH 代理 |
| `licenses/` | 许可文件：`LICENSE`、`nsgo-LICENSE.txt`、`nsgo-NOTICE.txt`、`lucide-LICENSE.txt` |

  纯 Go 单进程产物，不依赖 Python。arm64 包省略 `resources/SSHCardAgent.exe` 与 `resources/Fido/`。

* **安装包**：`install.iss`（Inno Setup 6.5+，`MinVersion=10.0.15063`），由 `scripts/Build-Installer.ps1` 编译；
  产物默认 `release\TPMSmartCard-v<版本>-winnt-x64-setup.exe`（如 `TPMSmartCard-v2.0-winnt-x64-setup.exe`；arm64 通过 `TPMSMART_ARCH=arm64` 切换）。
* **签名**：`scripts/Sign-Windows.ps1` + `CertumSigning.ps1`（signtool + Certum 云签名，TSA `time.certum.pl`）；
  未配置证书时优雅跳过，`TPMSMART_SIGN_REQUIRED=1` 时失败。
* **CI**：
  * `build-client-release.yml`：x64 绿色版 zip + Inno 安装包（push `main` → 滚动 `beta`；手动触发可发正式 Release，标签 `vX.Y`）；
  * `build-client-release-arm64.yml`：Windows 11 ARM64 绿色版 zip + 安装包（当前不签名）；
  * `build-docs.yml`：文档站。
  * 已移除 `build-client-nuitka.yml` 与 `build-client-release-x86.yml`。

## 10. 工程约定

1. **失败不得伪装成"没有"**：读不到数据要报错或明确告警，不允许静默返回空值后继续
   （历史上因此出过"厂商卡片身份 0 项"假警告、遍历时静默丢文件等问题）。
2. **诊断要能落地**：备份 / 还原结果必须同时给出「结论 + 逐条日志 + 现场诊断」并落盘到日志文件，
   保证 GUI 下也能看到失败在哪一步。
3. **Win32 句柄与指针**：统一使用 `golang.org/x/sys/windows` 的句柄与指针类型，避免把 64 位句柄或指针截断成 32 位（历史实现曾因此触发 `OverflowError`）。
4. **权限**：主程序为 `requireAdministrator` 清单，正常启动由 Windows 请求管理员权限；开机自启由 Windows 服务（`TPMSmartCardAutoStart`）在登录会话中拉起 GUI，不弹 UAC。涉及设备节点注册、`ProgramData` 写入、DPAPI 令牌借用、建卡/删卡/还原等操作仍在程序内校验管理员权限。
5. **系统限制要写进使用说明**：建卡 / 删卡不能在任何远程会话（RDP / Terminal Services）里执行。

## 11. 已知的结构性待办

| 项 | 说明 |
|---|---|
| 旧 Python 代码清理 | **已完成**：旧 Python 入口、模块、Web 参考端、测试、旧构建脚本与依赖清单已全部移除，仓库与发布均为纯 Go 实现 |
| FIDO2 实现 | **已完成**：Go 原生模块 `fido_cbor` / `fido_clientpin` / `fido_store` / `fido_ctap` / `fido_runtime` / `fido_service` / `fido_api`（含 `fido_helpers_windows.go`）已接线到 `Client.Call` / `scan` / UI，并支持 TSB 中的 FIDO 凭据备份/还原；旧 Python 已移除 |
| 测试缺口 | 已补 Go 单元测试与打包集成测试，但真机（建卡 / 读卡 / TSB 还原 / FIDO2）仍依赖手工验收与真机脚本 |
| 文档缺口 | 发布流程、云端下发协议尚未写成独立文档（见 [`README.md`](README.md) 待补清单） |
