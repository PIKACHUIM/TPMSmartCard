; =============================================================================
;  TPM 虚拟智能卡管理工具 —— Inno Setup 安装包脚本
;
;  本地编译：  iscc install.iss
;  CI 编译：   .github/workflows/build-client-release.yml（自动设置下列环境变量）
;
;  可选环境变量（都有默认值，本地直接编译也能用）：
;    TPMSMART_VERSION      显示版本号（两段版本号），如 2.0 / 2.1（默认 2.0）
;    TPMSMART_VERSION4     写入安装包版本资源的 4 段版本号，如 2.0.0.0（默认按 AppVersion 补 .0.0）
;    TPMSMART_PACKAGENAME  产物基础名 = TPMSmartCard-<通道>-winnt-<架构>
;                          （<通道> 为 v<版本> 或 beta；默认 TPMSmartCard-v<版本>-winnt-x64，如 TPMSmartCard-v2.0-winnt-x64；安装包名在此基础上拼 -setup）
;    TPMSMART_BUILDDIR     纯 Go 打包产物目录（由 desktop/package.go 生成，默认 artifacts\package\win-x64；
;                          arm64 为 artifacts\package\win-arm64）
;
;  语言：简体中文 + 英文。中文语言包使用随仓库分发的 ChineseSimplified.isl
;        （Inno Setup 官方翻译，维护者 Zhenghan Yang），英文用 Inno 自带的
;        Default.isl；Inno 按系统 UI 语言自动选择，中文系统直接显示中文向导。
;
;  权限：PrivilegesRequired=admin —— 安装包必须由管理员运行（写入 Program Files、
;        静默安装 OpenSC 的 MSI、创建开机自启服务都需要）。Inno Setup 7 的 SetupLdr
;        模板自带 asInvoker 清单，scripts\Build-Installer.ps1 会在编译后原位改写
;        setup.exe 的 RT_MANIFEST 为 requireAdministrator，双击时由 Windows 弹出 UAC 提权。
;        主程序 SmartCardAPP.exe 为 requireAdministrator 清单，正常启动时由 Windows 请求管理员权限；
;        开机自启通过 Windows 服务（TPMSmartCardAutoStart）在登录会话中以管理员令牌启动 GUI，
;        不经过外壳提权，因此不会弹出 UAC。
;        SSH 密钥代理属于托盘程序，按原用户身份启动、不继承管理员权限。
;
;  组件（向导里可勾选，见 [Components]）：
;    · OpenSC（默认勾选，完整/自定义两种安装类型下都默认勾选）：静默安装随包分发的
;      OpenSC-0.25.1_win64-Light.msi（x64 与 arm64 通用，arm64 靠 Win11 的 x64 仿真），
;      并跳过它的开始菜单快捷方式（REMOVE=OpenSC_menu）。
;      注意：**本程序读卡/建卡不依赖它** —— 读卡用的是随程序主体安装的 {app}\resources\OpenSC
;      工具目录（纯 Go 后端直接调用该目录下的 OpenSC 工具），这个 MSI 是给「其它软件」用的（PKCS#11、
;      物理卡的 minidriver/CNG 等）。所以程序里已去掉首次启动的安装提示，装不上
;      也只影响其它软件，不影响本程序功能；
;    · WinCryptSSHAgent（默认不勾选）：部署随包分发的 SSH 密钥代理
;      （SSHCardAgent.exe）。它的快捷方式不默认创建、安装后也不默认启动，
;      开机自启改由程序「系统设置 - 启动与托盘」管理；
;    · Visual C++ 2015-2022 运行库（x64 或 arm64，随包分发）：缺少时始终静默安装。
;
;  安装完成后可勾选（都默认不勾）：访问项目主页（GitHub）；主程序默认勾选。
;
;  需要 Inno Setup 6.5 或更高版本（UTF-8 无 BOM 脚本 + x64compatible；
;  ChineseSimplified.isl 与编译器自带的 Default.isl 同为 “6.5.0+” 语言文件级别，
;  用更低版本的编译器会出现语言文件版本不匹配的告警/错误）
;
;  代码签名（Certum 云签名，SimplySign）：
;    Inno 的 [Setup] SignTool 只接受「签名工具名」，命令必须由 IDE 或命令行
;    （ISCC /S<名字>=<命令>）注入，因此本脚本不写死签名命令：
;      · 调用方设置 TPMSMART_SIGNTOOL=<名字> 并传 /S<名字>=<命令> 时，才会声明
;        SignTool / SignedUninstaller，Inno 会签名「卸载器 + setup.exe」，
;        并自行校验签名是否真的生效；
;      · 没有该变量时完全不签名（本地无证书/调试时直接 iscc install.iss 仍可用）。
;    推荐用 scripts\Build-Installer.ps1 编译，它会解析证书、组装签名命令并注入；
;    签名本身由 scripts\Sign-Windows.ps1 完成（signtool + Certum TSA 时间戳）。
; =============================================================================

#define AppName "TPM VSC管理"
#define AppNameEn "TPM Virtual Smart Card Manager"
#define AppPublisher "Pikachu Ren"
#define AppUrl "https://github.com/PIKACHUIM/TPMSmartCard"
#define AppReleasesUrl "https://github.com/PIKACHUIM/TPMSmartCard/releases"

; ---- 版本号 ---------------------------------------------------------------
#define AppVersion GetEnv("TPMSMART_VERSION")
#if Len(AppVersion) == 0
  #define AppVersion "2.0"
#endif

#define Version4 GetEnv("TPMSMART_VERSION4")
#if Len(Version4) == 0
  #define Version4 AppVersion + ".0.0"
#endif

; ---- 产物名（基础名，安装包最终叫 <PackageName>-setup.exe）-----------------
#define PackageName GetEnv("TPMSMART_PACKAGENAME")
#if Len(PackageName) == 0
  #define PackageName "TPMSmartCard-v" + AppVersion + "-winnt-x64"
#endif

; ---- 纯 Go 打包输出目录 ---------------------------------------------------
#define BuildDir GetEnv("TPMSMART_BUILDDIR")
#if Len(BuildDir) == 0
  #define BuildDir "artifacts\package\win-x64"
#endif

; ---- 目标架构 -------------------------------------------------------------
; 仅发布 x64（默认）与 arm64；x86（32 位）安装包已取消：
;   · arm64：ArchitecturesAllowed/InstallIn64BitMode 都用 arm64 —— 装到
;            Program Files、写 64 位注册表视图，与原生 arm64 进程一致；
;   · x64  ：两者都用 x64compatible。
#define TargetArch GetEnv("TPMSMART_ARCH")
#if Len(TargetArch) == 0
  #define TargetArch "x64"
#endif

; ---- 随包分发的依赖（按架构选 OpenSC 的 MSI 与 VC++ 运行库）-----------------
; arm64 也用 win64 那份 OpenSC MSI：官方没有 Windows arm64 构建，
; Windows 11 ARM64 靠 x64 仿真安装/运行（Win10 ARM64 只有 x86 仿真，不适用）。
#define OpenScMsi GetEnv("TPMSMART_OPENSC_MSI")
#if Len(OpenScMsi) == 0
  #define OpenScMsi "OpenSC-0.25.1_win64-Light.msi"
#endif

#define VcRedistExe GetEnv("TPMSMART_VCREDIST_EXE")
#if Len(VcRedistExe) == 0
  #if TargetArch == "arm64"
    #define VcRedistExe "VC_redist.arm64.exe"
  #else
    #define VcRedistExe "VC_redist.x64.exe"
  #endif
#endif

#define VcRedistPath GetEnv("TPMSMART_VCREDIST_PATH")
#if Len(VcRedistPath) == 0
  #if TargetArch == "arm64"
    #define VcRedistPath "resources\Setups\Visual C++ Redistributable for Visual Studio 2015-2022 arm64\VC_redist.arm64.exe"
  #else
    #define VcRedistPath "resources\Setups\Visual C++ Redistributable for Visual Studio 2015-2022 x64\VC_redist.x64.exe"
  #endif
#endif

; 运行库安装包不在仓库里时不报错，只是这次不带它（arm64 的 VC_redist.arm64.exe 通常还需要
; 自己塞进上面的目录；缺了也不影响编译，安装后在「系统设置」或手动补装即可）。
#if FileExists(AddBackslash(SourcePath) + VcRedistPath)
  #define HaveVcRedist
#endif

; ---- 代码签名 -------------------------------------------------------------
; 由 scripts\Build-Installer.ps1（或 CI）设置；非空即表示启用签名，值 = 签名工具名
; （对应 ISCC /S<名字>=<命令> 里定义的那个工具，见文件头部说明）
#define InnoSignToolName GetEnv("TPMSMART_SIGNTOOL")

; ---- Import 运行时的来源目录 ----------------------------------------------
; 默认取仓库里的 resources\Import\；启用签名时 scripts\Build-Installer.ps1 会把 Import 顶层文件
; 复制到临时目录、先给 TPMImport.exe 签好名，再把这个变量指过去。
; 这样做是因为 [Files] 的 SignTool 参数要求 Inno 6.5+（本机 6.4.2 会报
; "Unrecognized parameter name"），而且签名条目不压缩会白白撑大安装包；
; 让构建脚本在打包前签好，安装包本体仍可正常压缩。
#define ImportDir GetEnv("TPMSMART_IMPORTDIR")
#if Len(ImportDir) == 0
  #define ImportDir "resources\Import"
#endif

[Setup]
; AppId 保持恒定，后续版本才能正确覆盖升级
AppId={{57C60B14-6EF3-4FAC-BD01-7CC47679A32D}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher={#AppPublisher}
AppPublisherURL={#AppUrl}
AppSupportURL={#AppUrl}
AppUpdatesURL={#AppReleasesUrl}
VersionInfoVersion={#Version4}
VersionInfoProductVersion={#Version4}
VersionInfoCompany={#AppPublisher}
VersionInfoProductName={#AppNameEn}
VersionInfoDescription={#AppNameEn} Setup
VersionInfoCopyright=Copyright (C) {#AppPublisher}
DefaultDirName={autopf}\{#AppNameEn}
DefaultGroupName={#AppName}
UninstallDisplayIcon={app}\SmartCardAPP.exe
UninstallDisplayName={#AppName}
LicenseFile=LICENSE
OutputDir=release
OutputBaseFilename={#PackageName}-setup
SetupIconFile=resources\Config\iconer\icon02.ico
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
AllowNoIcons=yes
DisableProgramGroupPage=yes
DisableWelcomePage=yes
; 默认安装类型 = Full：Inno 取 [Types] 第一个条目作为默认类型（Full 在首位），
; 安装 OpenSC / 写入 Program Files 都需要管理员
PrivilegesRequired=admin
; 禁止命令行 /ALLUSERS、/CURRENTUSER 或向导覆盖提权方式（保持空白）
PrivilegesRequiredOverridesAllowed=
; 纯 Go 桌面程序使用 nsgo 原生界面与 Win10+ API
MinVersion=10.0.15063
; 已取消 x86（32 位）安装包，仅保留 x64 与 arm64 架构设置
#if TargetArch == "arm64"
; 注意：Inno 里 arm64 的标识符就是 arm64（没有 arm64compatible 这种写法，实测会报 invalid）
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#else
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
#endif
; 注册 .tsb 文件类型关联后需要通知外壳刷新（否则资源管理器不会立刻认图标）
ChangesAssociations=yes
SetupLogging=yes
; ---- 代码签名（Certum 云签名） --------------------------------------------
; 只有调用方通过 ISCC /S 定义并设置了 TPMSMART_SIGNTOOL 时才声明签名工具：
; Inno 会在签名工具执行后校验「文件确实带上了数字签名」，所以拿不到证书时
; 不能走「跳过签名」的路子，必须在编译前就决定签还是不签（见 scripts\Build-Installer.ps1）。
; SignedUninstaller=yes 让卸载器 uninst*.exe 也参与签名（否则它仍是未签名程序）。
#if Len(InnoSignToolName) > 0
SignTool={#InnoSignToolName}
SignedUninstaller=yes
; Certum 云签名走的是网络签名，失败多来自网络/时间戳抖动，给足重试
SignToolRetryCount=3
SignToolRetryDelay=1000
#endif

[Languages]
; 中文放在第一位：Inno 会按系统 UI 语言自动匹配，匹配不到时才弹语言选择框
Name: "chinesesimplified"; MessagesFile: "ChineseSimplified.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[CustomMessages]
; 界面文字按向导语言取用；{#AppName} 等编译期常量同样会被替换
english.AppShortcut=TPM Virtual Smart Card Manager
english.AgentShortcut=SSH Key Agent
english.GroupTasks=Additional tasks:
english.TaskAgentIcon=Create Start Menu and desktop shortcuts for the SSH key agent
english.RunAgent=Start the SSH key agent
english.RunApp=Run TPM Virtual Smart Card Manager
english.RunGithub=Open the project home page (GitHub)
english.TypeFull=Full installation
english.TypeCustom=Custom installation
english.CompOpenSc=OpenSC smart card middleware (recommended)
english.CompAgent=SSH key agent (WinCryptSSHAgent)
english.CompFido=FIDO2 / passkey support (virtual USB security key)
english.TaskFidoDriver=Install the virtual USB bus driver now (required by FIDO2)
english.TaskAutoStart=Start automatically at boot via a Windows service (no UAC prompt)
english.StatusFidoDriver=Installing the virtual USB bus driver...
english.StatusVcRedist=Installing Microsoft Visual C++ 2015-2022 runtime...
english.StatusOpenSc=Installing OpenSC (smart card middleware)...
english.ItemLine=%1: %2
english.ItemVcRedist=Visual C++ 2015-2022 runtime
english.ItemOpenSc=OpenSC
english.StateSkipped=already installed, skipped
english.StateInstalled=installed
english.StateFailed=installation failed (exit code %1)
english.StateUnselected=not selected, skipped
english.StateNoRedist=not bundled with this installer, skipped (install the Visual C++ runtime manually if the app fails to start)
english.PrereqWarnTitle=Some dependencies were not installed
english.PrereqWarnBody=Setup will continue. You can retry from the app's Settings page after installation, or run the installer manually (OpenSC is in the resources\OpenSC folder of the app directory). Card reading and creation use the OpenSC tool folder bundled with the app, so the app works without it.
chinesesimplified.AppShortcut={#AppName}
chinesesimplified.AgentShortcut=SSH 密钥代理
chinesesimplified.GroupTasks=附加任务：
chinesesimplified.TaskAgentIcon=创建 SSH 密钥代理的开始菜单与桌面快捷方式
chinesesimplified.RunAgent=启动 SSH 密钥代理
chinesesimplified.RunApp=运行 {#AppName}
chinesesimplified.RunGithub=访问项目主页（GitHub）
chinesesimplified.TypeFull=完整安装
chinesesimplified.TypeCustom=自定义安装
chinesesimplified.CompOpenSc=OpenSC 智能卡中间件（推荐）
chinesesimplified.CompAgent=SSH 密钥代理（WinCryptSSHAgent）
chinesesimplified.CompFido=FIDO2 / 通行密钥支持（虚拟 USB 安全密钥）
chinesesimplified.TaskFidoDriver=现在安装虚拟 USB 总线驱动（FIDO2 必需）
chinesesimplified.TaskAutoStart=开机自动启动（通过系统服务，无 UAC 提示）
chinesesimplified.StatusFidoDriver=正在安装虚拟 USB 总线驱动...
chinesesimplified.StatusVcRedist=正在安装 Visual C++ 2015-2022 运行库...
chinesesimplified.StatusOpenSc=正在安装 OpenSC（智能卡中间件）...
chinesesimplified.ItemLine=%1：%2
chinesesimplified.ItemVcRedist=Visual C++ 2015-2022 运行库
chinesesimplified.ItemOpenSc=OpenSC
chinesesimplified.StateSkipped=已安装，跳过
chinesesimplified.StateInstalled=安装完成
chinesesimplified.StateFailed=安装失败（退出码 %1）
chinesesimplified.StateUnselected=未选择安装，跳过
chinesesimplified.StateNoRedist=未随包分发，已跳过（如程序无法启动，请手动安装 VC++ 运行库）
chinesesimplified.PrereqWarnTitle=部分依赖未能自动安装
chinesesimplified.PrereqWarnBody=安装程序将继续。安装完成后可在程序「系统设置」中重试，或手动运行安装包（OpenSC 位于程序目录的 resources\OpenSC 文件夹）。本程序读卡与建卡使用随包的 OpenSC 工具目录，不装它不影响本程序功能。

[Types]
; 默认类型是第一个条目 Full（Inno 没有单独的 DefaultType 指令）；带 iscustom 的
; Custom 让用户仍可手动勾选/取消组件（勾选 SSH 代理时 Setup 会自动切到「自定义」）。
Name: "full"; Description: "{cm:TypeFull}"
Name: "custom"; Description: "{cm:TypeCustom}"; Flags: iscustom

[Components]
; OpenSC：默认勾选。full 与 custom 两种类型都列上——只写 full 的话，用户切到
; 「自定义安装」时 Inno 会按该类型重新勾选，OpenSC 会被静默取消勾选。
; 它只影响其它软件（PKCS#11 / 物理卡的 minidriver），不装也不影响本程序读卡。
; SSH 代理不属于任何类型 → 默认不勾选
Name: "opensc"; Description: "{cm:CompOpenSc}"; Types: full custom
Name: "agent"; Description: "{cm:CompAgent}"
; FIDO2：虚拟 USB 安全密钥。程序文件总是随包复制（几百 KB 驱动 + 设备端），
; 这个组件只决定「要不要现在就装驱动」——驱动是内核驱动，需管理员且可能
; 因签名策略失败，所以单独作为可勾选项，失败也能在程序里重试。
Name: "fido"; Description: "{cm:CompFido}"; Types: full custom

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"
; 代理的快捷方式默认不创建（选了「SSH 密钥代理」组件才可选）；
; 开机自启不再由安装包创建启动文件夹快捷方式，改由程序「系统设置 - 启动与托盘」管理
Name: "agenticon"; Description: "{cm:TaskAgentIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Components: agent; Flags: unchecked
; 选装「FIDO2」组件时，默认顺便把虚拟总线驱动装上（不装设备就不会出现）
Name: "fidodriver"; Description: "{cm:TaskFidoDriver}"; GroupDescription: "{cm:GroupTasks}"; Components: fido
; 开机自启：通过 Windows 服务（TPMSmartCardAutoStart，LocalSystem、自动启动）在
; 用户登录会话里拉起主程序（托盘常驻），登录时不弹 UAC；勾选默认开启
Name: "autostart"; Description: "{cm:TaskAutoStart}"; GroupDescription: "{cm:GroupTasks}"

[Files]
; 程序主体（desktop/package.go 生成的纯 Go 包：SmartCardAPP.exe + resources/ + licenses/）
Source: "{#BuildDir}\SmartCardAPP.exe"; DestDir: "{app}"; Flags: ignoreversion
; 资源目录与许可目录整体随包复制（Config / OpenSC / Import / Fido 位于 resources 下）
Source: "{#BuildDir}\resources\*"; Excludes: "SSHCardAgent.exe"; DestDir: "{app}\resources"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "{#BuildDir}\licenses\*"; DestDir: "{app}\licenses"; Flags: ignoreversion recursesubdirs createallsubdirs
; SSH 密钥代理：勾选「SSH 密钥代理」组件时才复制
Source: "{#BuildDir}\resources\SSHCardAgent.exe"; DestDir: "{app}\resources"; Components: agent; Flags: ignoreversion skipifsourcedoesntexist
; TPMImport：程序运行时以相对路径调用 resources\Import\TPMImport.exe
; 只收顶层运行时文件（不递归，避免把 resources\Import\TPMImport 源码工程一起打进去）
; 来源目录默认 resources\Import\，带签名构建时由 scripts\Build-Installer.ps1 改成「已签名的临时目录」
Source: "{#ImportDir}\TPMImport.exe"; DestDir: "{app}\resources\Import"; Flags: ignoreversion skipifsourcedoesntexist
Source: "{#ImportDir}\*.dll"; DestDir: "{app}\resources\Import"; Flags: ignoreversion skipifsourcedoesntexist
Source: "{#ImportDir}\*.json"; DestDir: "{app}\resources\Import"; Flags: ignoreversion skipifsourcedoesntexist
; 依赖安装包：不在安装阶段复制，由 [Code] 按需解包后静默安装
Source: "{#BuildDir}\resources\OpenSC\{#OpenScMsi}"; DestDir: "{tmp}"; Flags: dontcopy
; 运行库安装包不在仓库里时就不带它（见上面 HaveVcRedist 的说明）
#ifdef HaveVcRedist
Source: "{#VcRedistPath}"; DestDir: "{tmp}"; Flags: dontcopy
#endif

[Icons]
Name: "{group}\{cm:AppShortcut}"; Filename: "{app}\SmartCardAPP.exe"; WorkingDir: "{app}"
Name: "{group}\{cm:UninstallProgram,{#AppName}}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{cm:AppShortcut}"; Filename: "{app}\SmartCardAPP.exe"; WorkingDir: "{app}"; Tasks: desktopicon
; SSH 代理的快捷方式：要「装了代理」且「勾了创建快捷方式」两条都满足才创建
Name: "{group}\{cm:AgentShortcut} (WinCryptSSHAgent)"; Filename: "{app}\resources\SSHCardAgent.exe"; WorkingDir: "{app}"; Components: agent; Tasks: agenticon
Name: "{autodesktop}\{cm:AgentShortcut}"; Filename: "{app}\resources\SSHCardAgent.exe"; WorkingDir: "{app}"; Components: agent; Tasks: agenticon

[Registry]
; .tsb（智能卡备份文件）的文件类型关联中与安装路径相关的部分：
;   · 图标用主程序图标；
;   · 双击打开 = 用主程序还原（主程序收到 "%1" 后直接进入还原流程）。
; 与安装路径无关的部分（.tsb -> ProgID、Content Type 等）在 resources\Config\tsb.reg，
; 安装时用 reg import 合并（见下面 [Run] 段）。
Root: HKA; Subkey: "Software\Classes\TPMSmartCard.Backup\DefaultIcon"; ValueType: string; ValueData: "{app}\resources\Config\iconer\icon02.ico"; Flags: uninsdeletevalue
Root: HKA; Subkey: "Software\Classes\TPMSmartCard.Backup\shell\open\command"; ValueType: string; ValueData: """{app}\SmartCardAPP.exe"" ""%1"""; Flags: uninsdeletevalue

[Run]
; 合并 .tsb 文件类型注册（resources\Config\tsb.reg）
Filename: "{cmd}"; Parameters: "/c reg import ""{app}\resources\Config\tsb.reg"""; Flags: runhidden
; 主程序清单为 requireAdministrator：安装器本身已提权，直接以管理员身份启动即可，
; 不再经过 shellexec/runasoriginaluser，避免额外弹出一次 UAC。
Filename: "{app}\SmartCardAPP.exe"; Description: "{cm:RunApp}"; Flags: postinstall nowait
; SSH 密钥代理是托盘程序，按原用户身份启动（不继承管理员权限）；
; 默认不勾选，且没勾选「SSH 密钥代理」组件（没装代理）时直接跳过
Filename: "{app}\resources\SSHCardAgent.exe"; Description: "{cm:RunAgent}"; Components: agent; Flags: postinstall nowait runasoriginaluser unchecked skipifdoesntexist
; 项目主页：默认不勾选，勾选后交给外壳用默认浏览器打开（shellexec 支持 URL）
Filename: "{#AppUrl}"; Description: "{cm:RunGithub}"; Flags: postinstall nowait shellexec unchecked

[UninstallRun]
; 开机自启服务先停止并删除（[Code] 的 CurUninstallStepChanged 里也会调用同一组 API 清理），
; 防止卸载结束时服务又拉起主程序；服务不存在时忽略错误
Filename: "{cmd}"; Parameters: "/c sc stop TPMSmartCardAutoStart >nul 2>&1 & sc delete TPMSmartCardAutoStart >nul 2>&1"; Flags: runhidden; RunOnceId: "DelAutoStartService"
; 主程序常驻托盘、代理常驻后台：卸载前先结束，避免文件占用
Filename: "{sys}\taskkill.exe"; Parameters: "/f /im SmartCardAPP.exe"; Flags: runhidden; RunOnceId: "StopSmartCardApp"
; FIDO2 设备端进程（虚拟 USB 设备）也要先结束，否则 resources\Fido 目录删不掉
Filename: "{sys}\taskkill.exe"; Parameters: "/f /im fido-go.exe"; Flags: runhidden; RunOnceId: "StopFidoDevice"
; 移除 FIDO2 的虚拟总线设备节点（驱动包保留：可能被其它 USB/IP 工具共用；
; 需要彻底清理时可在程序里「系统设置 - FIDO2」卸载驱动）
Filename: "{cmd}"; Parameters: "/c pnputil /remove-device ""ROOT\VHCI_UDE\0000"" >nul 2>&1"; Flags: runhidden; RunOnceId: "RemoveFidoVhciUde"
Filename: "{cmd}"; Parameters: "/c pnputil /remove-device ""USBIPWIN\VHCI\0000"" >nul 2>&1"; Flags: runhidden; RunOnceId: "RemoveFidoVhci"
Filename: "{sys}\taskkill.exe"; Parameters: "/f /im SSHCardAgent.exe"; Flags: runhidden; RunOnceId: "StopSshAgent"
; 清理「系统设置 - 启动与托盘」写入的自启（计划任务与启动项；不存在时忽略）
Filename: "{cmd}"; Parameters: "/c schtasks /delete /tn ""TPMSmartCard"" /f"; Flags: runhidden; RunOnceId: "DelAppStartTask"
Filename: "{cmd}"; Parameters: "/c schtasks /delete /tn ""WinCryptSSHAgent"" /f"; Flags: runhidden; RunOnceId: "DelAgentStartTask"
Filename: "{cmd}"; Parameters: "/c reg delete ""HKCU\Software\Microsoft\Windows\CurrentVersion\Run"" /v TPMSmartCard /f"; Flags: runhidden; RunOnceId: "DelAppStartRun"
Filename: "{cmd}"; Parameters: "/c reg delete ""HKCU\Software\Microsoft\Windows\CurrentVersion\Run"" /v WinCryptSSHAgent /f"; Flags: runhidden; RunOnceId: "DelAgentStartRun"
; 移除 .tsb 文件类型关联（.tsb 是本工具自己的备份格式）
Filename: "{cmd}"; Parameters: "/c reg delete ""HKCR\TPMSmartCard.Backup"" /f"; Flags: runhidden; RunOnceId: "UnregisterTsbProgId"
Filename: "{cmd}"; Parameters: "/c reg delete ""HKCR\.tsb"" /f"; Flags: runhidden; RunOnceId: "UnregisterTsbExt"

[InstallDelete]
; 覆盖升级时清掉旧版运行库目录，避免残留
Type: filesandordirs; Name: "{app}\lib"

[UninstallDelete]
Type: filesandordirs; Name: "{app}\Caches"

[Code]
const
  VCRUNTIME_KEY = 'SOFTWARE\Microsoft\DevDiv\vc\Servicing\14.0\RuntimeMinimum';
  VCRUNTIME_MIN = '14.30.30704';

  AUTOSTART_SERVICE_NAME = 'TPMSmartCardAutoStart';
  AUTOSTART_SERVICE_DISPLAY = 'TPM VSC管理 开机自启';
  SC_ALL_ACCESS = $F003F;
  SC_CONNECT = $0001;
  SVC_ALL_ACCESS = $F01FF;
  SVC_WIN32_OWN_PROCESS = $10;
  SVC_AUTO_START = 2;
  SVC_ERROR_NORMAL = 1;
  SVC_CONTROL_STOP = 1;
  SVC_STOPPED = 1;
  ERR_SERVICE_ALREADY_RUNNING = 1056;
  ERR_SERVICE_MARKED_FOR_DELETE = 1072;
  ERR_SERVICE_EXISTS = 1073;

type
  TServiceStatus = record
    dwServiceType: Cardinal;
    dwCurrentState: Cardinal;
    dwControlsAccepted: Cardinal;
    dwWin32ExitCode: Cardinal;
    dwServiceSpecificExitCode: Cardinal;
    dwCheckPoint: Cardinal;
    dwWaitHint: Cardinal;
  end;

function OpenSCManagerW(lpMachineName, lpDatabaseName: String; dwDesiredAccess: Cardinal): THandle;
  external 'OpenSCManagerW@advapi32.dll stdcall';
function OpenServiceW(hSCManager: THandle; lpServiceName: String; dwDesiredAccess: Cardinal): THandle;
  external 'OpenServiceW@advapi32.dll stdcall';
function CreateServiceW(hSCManager: THandle; lpServiceName, lpDisplayName: String;
  dwDesiredAccess, dwServiceType, dwStartType, dwErrorControl: Cardinal;
  lpBinaryPathName, lpLoadOrderGroup: String; lpdwTagId: Cardinal;
  lpDependencies, lpServiceStartName, lpPassword: String): THandle;
  external 'CreateServiceW@advapi32.dll stdcall';
function ChangeServiceConfigW(hService: THandle;
  dwServiceType, dwStartType, dwErrorControl: Cardinal;
  lpBinaryPathName, lpLoadOrderGroup: String; lpdwTagId: Cardinal;
  lpDependencies, lpServiceStartName, lpPassword, lpDisplayName: String): Integer;
  external 'ChangeServiceConfigW@advapi32.dll stdcall';
function StartServiceW(hService: THandle; dwNumServiceArgs: Cardinal;
  lpServiceArgVectors: Cardinal): Integer;
  external 'StartServiceW@advapi32.dll stdcall';
function ControlService(hService: THandle; dwControl: Cardinal;
  var lpServiceStatus: TServiceStatus): Integer;
  external 'ControlService@advapi32.dll stdcall';
function QueryServiceStatus(hService: THandle;
  var lpServiceStatus: TServiceStatus): Integer;
  external 'QueryServiceStatus@advapi32.dll stdcall';
function DeleteService(hService: THandle): Integer;
  external 'DeleteService@advapi32.dll stdcall';
function CloseServiceHandle(hSCObject: THandle): Integer;
  external 'CloseServiceHandle@advapi32.dll stdcall';
function Win32GetLastError(): Cardinal;
  external 'GetLastError@kernel32.dll stdcall';

var
  PrereqLog: String;
  PrereqFailed: Boolean;

{ 比较形如 14.44.35211.0 的版本号：A >= B 返回 True }
function VersionAtLeast(const A, B: String): Boolean;
var
  I, J, NumA, NumB: Integer;
begin
  I := 1;
  J := 1;
  Result := True;
  while (I <= Length(A)) or (J <= Length(B)) do
  begin
    NumA := 0;
    NumB := 0;
    while (I <= Length(A)) and (A[I] <> '.') do
    begin
      if (A[I] >= '0') and (A[I] <= '9') then
        NumA := NumA * 10 + (Ord(A[I]) - Ord('0'));
      Inc(I);
    end;
    while (J <= Length(B)) and (B[J] <> '.') do
    begin
      if (B[J] >= '0') and (B[J] <= '9') then
        NumB := NumB * 10 + (Ord(B[J]) - Ord('0'));
      Inc(J);
    end;
    if NumA <> NumB then
    begin
      Result := NumA > NumB;
      Exit;
    end;
    Inc(I);
    Inc(J);
  end;
end;

{ VC++ 2015-2022 运行库是否已满足最低版本 }
function IsVcRedistInstalled(): Boolean;
var
  Value: String;
begin
  Result := False;
  if RegQueryStringValue(HKLM64, VCRUNTIME_KEY, 'Version', Value) then
    Result := VersionAtLeast(Value, VCRUNTIME_MIN);
end;

{ OpenSC 是否已安装（与程序自身的检测方式一致） }
function IsOpenScInstalled(): Boolean;
begin
  Result := DirExists(ExpandConstant('{commonpf}\OpenSC Project\OpenSC')) or
            DirExists(ExpandConstant('{commonpf32}\OpenSC Project\OpenSC'));
end;

{ 执行并等待结束，返回退出码（启动失败返回 -1） }
function RunPrereqFile(const FullPath, Params, StatusText: String): Integer;
begin
  WizardForm.StatusLabel.Caption := StatusText;
  Result := -1;
  if not Exec(FullPath, Params, '', SW_SHOWNORMAL, ewWaitUntilTerminated, Result) then
    Result := -1;
end;

{ 执行临时目录里已解包的依赖安装包 }
function RunPrereq(const FileName, Params, StatusText: String): Integer;
begin
  Result := RunPrereqFile(ExpandConstant('{tmp}\') + FileName, Params, StatusText);
end;

{ MSI / 运行库安装的“成功”退出码：0 成功；1638/1639 已安装；3010/1641 需要重启 }
function IsInstallSuccess(const Code: Integer): Boolean;
begin
  Result := (Code = 0) or (Code = 1638) or (Code = 1639) or
            (Code = 3010) or (Code = 1641);
end;

{ 取当前向导语言下的自定义消息（cm 常量在运行时可展开） }
function CM(const Name: String): String;
begin
  Result := ExpandConstant('{cm:' + Name + '}');
end;

{ 组装一行依赖处理结果，如 “· OpenSC：安装完成” }
function PrereqNote(const ItemName, StateText: String): String;
begin
  Result := '· ' + FmtMessage(CM('ItemLine'), [ItemName, StateText]) + #13#10;
end;

{ 退出码对应的状态文字 }
function PrereqState(const Code: Integer): String;
begin
  if IsInstallSuccess(Code) then
    Result := CM('StateInstalled')
  else
    Result := FmtMessage(CM('StateFailed'), [IntToStr(Code)]);
end;

function InstallDependencies(var NeedsRestart: Boolean): String;
var
  Code: Integer;
begin
  Result := '';
  PrereqLog := '';
  PrereqFailed := False;

  { 1) Visual C++ 运行库 }
  if IsVcRedistInstalled() then
    PrereqLog := PrereqLog + PrereqNote(CM('ItemVcRedist'), CM('StateSkipped'))
  else
  begin
#ifdef HaveVcRedist
    ExtractTemporaryFile('{#VcRedistExe}');
    Code := RunPrereq('{#VcRedistExe}', '/install /quiet /norestart', CM('StatusVcRedist'));
    PrereqLog := PrereqLog + PrereqNote(CM('ItemVcRedist'), PrereqState(Code));
    if IsInstallSuccess(Code) then
    begin
      if (Code = 3010) or (Code = 1641) then
        NeedsRestart := True;
    end
    else
      PrereqFailed := True;
#else
    { 安装包里没有带运行库（arm64 的 VC_redist.arm64.exe 需要自己放进 resources\Setups\ 下）：
      只提示，不视为失败 —— 大多数目标机已有运行库，缺了可手动装 }
    PrereqLog := PrereqLog + PrereqNote(CM('ItemVcRedist'), CM('StateNoRedist'));
#endif
  end;

  { 2) OpenSC（智能卡中间件）：没勾选组件时跳过，之后可在程序「系统设置」里安装 }
  if not WizardIsComponentSelected('opensc') then
    PrereqLog := PrereqLog + PrereqNote(CM('ItemOpenSc'), CM('StateUnselected'))
  else if IsOpenScInstalled() then
    PrereqLog := PrereqLog + PrereqNote(CM('ItemOpenSc'), CM('StateSkipped'))
  else
  begin
    ExtractTemporaryFile('{#OpenScMsi}');
    { REMOVE=OpenSC_menu：不创建 OpenSC 的开始菜单快捷方式（其余功能照常安装） }
    Code := RunPrereqFile(ExpandConstant('{sys}\msiexec.exe'),
      '/i "' + ExpandConstant('{tmp}\') + '{#OpenScMsi}' + '" /qn /norestart' +
      ' REMOVE=OpenSC_menu' +
      ' /l*v "' + ExpandConstant('{tmp}\opensc-install.log') + '"',
      CM('StatusOpenSc'));
    PrereqLog := PrereqLog + PrereqNote(CM('ItemOpenSc'), PrereqState(Code));
    if IsInstallSuccess(Code) then
    begin
      if (Code = 3010) or (Code = 1641) then
        NeedsRestart := True;
    end
    else
      PrereqFailed := True;
  end;
end;

procedure StopRunningApps();
var
  ResultCode: Integer;
begin
  { 覆盖升级前先结束常驻进程：FIDO2 设备端会占用 resources\Fido\fido-go.exe，
    主程序常驻托盘也会占用自己的 exe，不先结束会导致文件复制失败 }
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/f /im fido-go.exe', '',
       SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/f /im SmartCardAPP.exe', '',
       SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/f /im SSHCardAgent.exe', '',
       SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;

{ ---- 开机自启服务（advapi32 SCM API） -------------------------------------

  服务由 LocalSystem 运行 SmartCardAPP.exe --service，服务启动后在活动用户
  会话的交互桌面上用用户提升令牌拉起 GUI，登录时无需 UAC。 }

procedure StopServiceHandle(hSvc: THandle);
var
  Status: TServiceStatus;
  I: Integer;
begin
  if QueryServiceStatus(hSvc, Status) = 0 then
    Exit;
  if Status.dwCurrentState = SVC_STOPPED then
    Exit;
  ControlService(hSvc, SVC_CONTROL_STOP, Status);
  for I := 1 to 50 do
  begin
    if QueryServiceStatus(hSvc, Status) = 0 then
      Exit;
    if Status.dwCurrentState = SVC_STOPPED then
      Exit;
    Sleep(100);
  end;
  Log('等待开机自启服务停止超时');
end;

procedure StopAutoStartService();
var
  Mgr, Svc: THandle;
begin
  Mgr := OpenSCManagerW('', '', SC_CONNECT);
  if Mgr = 0 then
    Exit;
  Svc := OpenServiceW(Mgr, AUTOSTART_SERVICE_NAME, SVC_ALL_ACCESS);
  if Svc <> 0 then
  begin
    StopServiceHandle(Svc);
    CloseServiceHandle(Svc);
  end;
  CloseServiceHandle(Mgr);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  StopAutoStartService();
  StopRunningApps();
  InstallDependencies(NeedsRestart);
  if PrereqFailed then
    MsgBox(CM('PrereqWarnTitle') + #13#10 + #13#10 + PrereqLog + #13#10 +
           CM('PrereqWarnBody'), mbInformation, MB_OK);
end;

{ FIDO2：安装虚拟 USB 总线驱动。

  用驱动包自带的 usbip.exe install（它会找同目录的 inf/sys/cat、自己创建
  ROOT 枚举设备节点并处理签名），比在安装器里重写一遍 SetupAPI 调用可靠。
  失败不中断安装——程序「系统设置 → FIDO2」里可以重试，并给出签名诊断。 }
procedure InstallFidoDriver();
var
  ResultCode: Integer;
  DriverDir: String;
begin
  if not WizardIsTaskSelected('fidodriver') then
    exit;
  DriverDir := ExpandConstant('{app}\resources\Fido\usbip');
  if not FileExists(DriverDir + '\usbip.exe') then
  begin
    Log('FIDO2 驱动包缺失，跳过驱动安装：' + DriverDir);
    exit;
  end;
  WizardForm.StatusLabel.Caption := ExpandConstant('{cm:StatusFidoDriver}');
  if (not Exec(DriverDir + '\usbip.exe', 'install -u -f', DriverDir, SW_HIDE,
               ewWaitUntilTerminated, ResultCode)) or (ResultCode <> 0) then
    Log('FIDO2 驱动安装未成功，退出码 ' + IntToStr(ResultCode) +
        '（可在程序「系统设置 → FIDO2」里重试）')
  else
    Log('FIDO2 虚拟总线驱动安装完成');
end;

{ 创建/更新并启动开机自启服务（已存在则先停止再改写 binPath/启动类型）。 }
procedure ConfigureAutoStartService(hSvc: THandle; const BinPath: String);
var
  Err: Cardinal;
begin
  StopServiceHandle(hSvc);
  if ChangeServiceConfigW(hSvc, SVC_WIN32_OWN_PROCESS, SVC_AUTO_START,
       SVC_ERROR_NORMAL, BinPath, '', 0, '', '', '', AUTOSTART_SERVICE_DISPLAY) = 0 then
  begin
    Err := Win32GetLastError();
    Log('更新开机自启服务配置失败，错误码 ' + IntToStr(Err));
  end
  else
    Log('已更新开机自启服务配置：' + BinPath);
  if StartServiceW(hSvc, 0, 0) = 0 then
  begin
    Err := Win32GetLastError();
    if Err <> ERR_SERVICE_ALREADY_RUNNING then
      Log('启动开机自启服务失败，错误码 ' + IntToStr(Err));
  end
  else
    Log('已启动开机自启服务');
end;

procedure EnableAutoStartService();
var
  Mgr, Svc: THandle;
  BinPath: String;
  Err: Cardinal;
  I: Integer;
begin
  Mgr := OpenSCManagerW('', '', SC_ALL_ACCESS);
  if Mgr = 0 then
  begin
    Log('OpenSCManagerW 失败，错误码 ' + IntToStr(Win32GetLastError()));
    Exit;
  end;
  BinPath := '"' + ExpandConstant('{app}\SmartCardAPP.exe') + '" --service';
  Svc := 0;
  for I := 1 to 5 do
  begin
    Svc := OpenServiceW(Mgr, AUTOSTART_SERVICE_NAME, SVC_ALL_ACCESS);
    if Svc <> 0 then
      Break;
    Svc := CreateServiceW(Mgr, AUTOSTART_SERVICE_NAME, AUTOSTART_SERVICE_DISPLAY,
      SVC_ALL_ACCESS, SVC_WIN32_OWN_PROCESS, SVC_AUTO_START, SVC_ERROR_NORMAL,
      BinPath, '', 0, '', '', '');
    if Svc <> 0 then
      Break;
    Err := Win32GetLastError();
    if (Err = ERR_SERVICE_EXISTS) or (Err = ERR_SERVICE_MARKED_FOR_DELETE) then
    begin
      Log('开机自启服务暂不可创建（错误码 ' + IntToStr(Err) + '），等待后重试');
      Sleep(500);
    end
    else
    begin
      Log('CreateServiceW 失败，错误码 ' + IntToStr(Err));
      Break;
    end;
  end;
  if Svc <> 0 then
  begin
    ConfigureAutoStartService(Svc, BinPath);
    CloseServiceHandle(Svc);
  end;
  CloseServiceHandle(Mgr);
end;

procedure RemoveAutoStartService();
var
  Mgr, Svc: THandle;
  Err: Cardinal;
begin
  Mgr := OpenSCManagerW('', '', SC_CONNECT);
  if Mgr = 0 then
    Exit;
  Svc := OpenServiceW(Mgr, AUTOSTART_SERVICE_NAME, SVC_ALL_ACCESS);
  if Svc <> 0 then
  begin
    StopServiceHandle(Svc);
    if DeleteService(Svc) = 0 then
    begin
      Err := Win32GetLastError();
      if Err <> ERR_SERVICE_MARKED_FOR_DELETE then
        Log('删除开机自启服务失败，错误码 ' + IntToStr(Err));
    end
    else
      Log('已删除开机自启服务');
    CloseServiceHandle(Svc);
  end;
  CloseServiceHandle(Mgr);
end;

procedure RemoveLegacyAutoStart();
var
  ResultCode: Integer;
begin
  Exec(ExpandConstant('{sys}\schtasks.exe'), '/delete /tn "TPMSmartCard" /f', '',
       SW_HIDE, ewWaitUntilTerminated, ResultCode);
  RegDeleteValue(HKCU, 'Software\Microsoft\Windows\CurrentVersion\Run', 'TPMSmartCard');
end;

{ 开机自启：清理旧的计划任务/Run 键，再按任务勾选情况创建并启动服务或删除服务。 }
procedure EnableAutoStart();
begin
  RemoveLegacyAutoStart();
  if WizardIsTaskSelected('autostart') then
    EnableAutoStartService()
  else
    RemoveAutoStartService();
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    RemoveAutoStartService();
    RemoveLegacyAutoStart();
  end;
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
  begin
    InstallFidoDriver();
    EnableAutoStart();
  end;
end;
