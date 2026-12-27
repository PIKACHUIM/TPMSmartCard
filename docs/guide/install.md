# 安装方式

三种安装方式按需选择：**安装包**（大多数人的选择）、**绿色版 zip**（不想安装 / 便携）、
**源码运行**（开发与调试）。

## 方式一：安装包（推荐）

1. 打开 [Releases](https://github.com/PIKACHUIM/TPMSmartCard/releases)，按架构下载对应的安装包：
   `TPMSmartCard-<通道>-winnt-x64-setup.exe`（x64）或 `TPMSmartCard-<通道>-winnt-arm64-setup.exe`（arm64；
   `<通道>` 为 `beta` 或 `v<版本号>`，如 `v2.0`；正式版与滚动 beta 预发布都在同一页面）；
2. 双击运行 —— 安装器**需要管理员权限**（写入 `Program Files`、注册 `.tsb` 文件关联）；
   进程版本信息与产品名见下表；
3. 在向导里选择**安装位置、开始菜单组、附加任务**：

   | 项 | 默认 | 说明 |
   |---|---|---|
   | 安装目录 | `C:\Program Files\TPM Virtual Smart Card Manager` | 显示名为「TPM VSC管理」 |
   | 桌面快捷方式 | 勾选 | |
   | 开始菜单 | 始终创建（含卸载入口） | |
   | 组件：`OpenSC 智能卡中间件（推荐）` | **勾选** | 装系统级 OpenSC（`OpenSC-0.25.1_win64-Light.msi`），供其它软件使用；arm64 也使用这份 x64 MSI（靠 Windows 11 的 x64 仿真） |
   | 组件：`SSH 密钥代理（WinCryptSSHAgent）` | 不勾选 | 仅 x64 包提供 `resources\SSHCardAgent.exe`；主程序已内置 SSH 代理，只有 Pageant 协议客户端等兼容场景需要 |
   | 组件：`FIDO2 / 通行密钥支持（虚拟 USB 安全密钥）` | **勾选** | 仅 x64 包带 `resources\Fido\` 运行期；组件决定安装时是否立即安装虚拟 USB 总线驱动（失败可在程序「设置 → FIDO环境」重试） |
   | `resources\Config\tsb.reg`（.tsb 文件关联） | 自动 | 双击备份包即可用本工具打开 |
   | Visual C++ 运行库 | 按需 | 缺失时安装器会自动静默安装（arm64 未随包携带时只提示不报错） |

4. 安装完成后可勾选「运行 TPM VSC管理」；
5. 后续启动：主程序以 `requireAdministrator` 清单启动，双击时由 Windows 请求管理员权限；开机自启默认勾选，通过 Windows 服务 `TPMSmartCardAutoStart` 在登录会话中启动 GUI，不弹 UAC。
6. **FIDO 服务开机自启**（可选，默认关闭）：在「设置 → 启动设置」中打开「开机自动启动 FIDO 服务」。开启后会创建最高权限的登录计划任务 `TPMSmartCardFido`，登录时自动启动主程序内置 FIDO runtime 并注册 USB/IP 虚拟设备，全程无需 UAC；关闭时会清理该计划任务并停止 FIDO 服务。同一页面还保留「开机自动启动本程序」与「开机自动启动 WinSSH 代理」开关。

> 静默安装（批量部署）：Inno Setup 标准参数可用，例如
> `TPMSmartCard-v2.0-winnt-x64-setup.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART /DIR="D:\Tools\TPMSmartCard" /LOG="%TEMP%\tpmvsc-install.log"`。
> 组件选择请以 Inno Setup 官方参数（`/COMPONENTS`）与实际安装包为准。

### 安装器细节（便于排查）

* 压缩使用 `lzma2/max` + solid 压缩，安装时解压较慢属正常现象；
* 两条架构线各自出包：`x64compatible` 与 `arm64`（arm64 装到 64 位模式；不再提供 x86 包），
  安装器要求 **Windows 10 1703（Build 15063）及以上**；
* 卸载时会停止并删除开机自启服务 `TPMSmartCardAutoStart` 与旧计划任务，结束相关进程（含 `fido-go.exe`），
  不会动你的 `.tsb` 备份与 `%APPDATA%\TPMSmartCard` 下的设置和日志。若曾开启 FIDO 服务开机自启，建议先在
  「设置 → 启动设置」中关闭该开关（会清理计划任务 `TPMSmartCardFido` 并停止服务）再卸载。

## 方式二：绿色版 zip

CI 同时产出绿色版 zip（x64：`TPMSmartCard-<通道>-winnt-x64-green.zip`；arm64：`TPMSmartCard-<通道>-winnt-arm64-green.zip`），适合不想安装的场景：

1. 解压到一个**你有写权限**的目录（不要放在受保护目录，否则日志与缓存写不进去）；
2. **以管理员身份运行** `SmartCardAPP.exe`；
3. 与安装版相比缺少：**系统级 OpenSC**（读卡仍可用，程序自带的 `resources\OpenSC\` 目录够用）、
   **`.tsb` 文件关联**（双击 `.tsb` 不会打开本工具，但可以在界面里手动选文件）、
   开始菜单与卸载入口。

## 方式三：源码运行

适合开发与调试，详见 [开发方式](/guide/development)。当前桌面程序为纯 Go，需要 Go **1.27.5+**：

```powershell
# 在仓库根目录的 desktop 子目录运行（建议以管理员身份运行终端）
cd desktop
go run .
```

> 本工具为纯 Go 单进程程序，不需要安装 Python 或任何 Python 依赖。

## 安装后的第一次启动

1. **以管理员身份运行**，接受 UAC；程序为严格单实例，重复启动会激活已有窗口；
2. 首次启动会创建工作目录并写入设置：`%APPDATA%\TPMSmartCard\settings.json`；
3. 进入 **设置 → TPM 状态**，确认 TPM 存在且就绪（未就绪先按
   [硬件与软件要求](/guide/requirements) 自查）；
4. 确认卡片列表为空、读卡器正常后，进入 [卡片管理](/guide/usage-cards) 创建第一张卡；
5. 需要改语言 / 主题 / 字体时点 **设置 → 语言外观**；开机自启（本程序 / WinSSH 代理 / FIDO 服务）与 OpenSC 在 **设置 → 启动设置**；SSH 代理在 **设置 → SSH 登录**（状态徽章、证书 / 可用密钥指标卡、可复制信息行与分组开关）；FIDO 环境在 **设置 → FIDO环境**（状态徽章、4 项指标卡、日志复制、选项卡片与可折叠故障排查）；版本与许可在 **设置 → 关于软件**。

::: tip 想少踩坑，先做三件事
1. **确认自己在本地控制台**，不是远程桌面会话；
2. **准备好要保存的凭据**：卡片 PIN、PUK、管理密钥（Admin Key）—— 建卡后工具会把它们
   复制到剪贴板，请立刻存进密码管理器；
3. **先做一次备份**：卡一旦创建就尽早备份，删卡之后备份也救不回卡上私钥（见
   [备份与还原](/guide/backup)）。
:::

## 卸载

* 从「设置 → 应用」或开始菜单的卸载入口卸载；
* 卸载不会删除：`%APPDATA%\TPMSmartCard`（设置、日志）、你的 `.tsb` 备份、已经创建并存在于
  系统中的虚拟智能卡。**如果卡还要用，请勿卸载后直接删卡**；
* 卸载后卡片仍会留在读卡器列表里，需要清理时用 `tpmvscmgr destroy` 或先重新安装工具再删除卡片。

## 安装阶段常见问题

| 现象 | 原因与处理 |
|---|---|
| SmartScreen「Windows 已保护你的电脑」 | 未签名或签名不受信任；点「更多信息 → 仍要运行」。企业环境请让管理员核验哈希 |
| OpenSC MSI 安装失败，报 `1625` / `0x80070659` | MSI 安装策略被限制；仓库自带排障脚本 `scripts/Fix-MsiPolicy.ps1` / `scripts/Fix-MsiPolicy.bat`，或安装时不勾选 OpenSC 组件 |
| 提示需要管理员权限 | 安装器要求管理员；主程序为 `requireAdministrator` 清单，正常启动会请求管理员权限；如被降权运行请重新以管理员身份启动 |
| 装完打不开 / 闪退 | 先看 `%APPDATA%\TPMSmartCard\logs\`；也可从命令行运行 `SmartCardAPP.exe` 观察输出 |
| 双击 `.tsb` 没反应 | 绿色版没有注册文件关联，在界面里手动选择备份文件即可 |

下一步：[卡片管理](/guide/usage-cards)。
