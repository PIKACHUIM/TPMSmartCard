<#
 scripts/Prepare-ArchResources.ps1 —— 准备 arm64 纯 Go 打包的随包二进制并逐个校验 PE 位宽
 ---------------------------------------------------------------------------
 纯 Go 打包只发布 amd64（x64）与 arm64：

   - amd64：随包直接使用仓库里的 resources\OpenSC\（x64）与 resources\Import\（x64 宿主），
     由 desktop/package.go 复制，无需本脚本额外准备。

   - arm64（纯 Go arm64 包，目标 Windows 11 ARM64）
     OpenSC 官方**没有** Windows arm64 构建（0.25.1 只有 win32/win64 与 macOS dmg），
     所以随包仍用仓库里的 x64 工具 —— 在 Windows 11 ARM64 上靠 x64 仿真运行
     （Windows 10 ARM64 只有 x86 仿真，跑不了 x64 工具，因此 arm64 包面向 Win11）：
     1) 校验 resources\OpenSC\ 下的工具就绪（不重新解包，也不改架构）；
     2) 校验 resources\Import\arm64\TPMImport.exe 是 arm64；
     3) SSH 代理没有 arm64 版，该组件直接跳过。

 关于 TPMImport 的 resources\Import\arm64：
     TPMImport 是 net8.0 的普通 .NET 应用，**应用本体** TPMImport.dll 是 AnyCPU（与架构无关，
     deps.json 也不带 RID），只有 **宿主 apphost** TPMImport.exe 与架构有关。
     所以这个目录就是同一批 dll/json 配上「arm64 架构的宿主」：
       · 宿主用 dotnet 生成（本机 SDK 即可，不需要 C# 源码）：
           建个 net8.0 空壳工程（OutputType=Exe，与 x64 那份一样是控制台子系统），
           dotnet build -c Release -r win-arm64 -p:AssemblyName=TPMImport -p:OutputType=Exe
           取输出里的 TPMImport.exe，与 resources\Import\ 下的 dll/deps.json/runtimeconfig.json 放一起；
       · 换新版 TPMImport.dll 时宿主不用重新生成（宿主只负责加载同名 dll）。
     冒烟：无参数运行应打印 "Usage: TPMImport [-user] [-delete] ..."（与 x64 那份输出一致）。

 用法（仓库根目录）：
     pwsh -File scripts\Prepare-ArchResources.ps1 -Arch arm64
 ---------------------------------------------------------------------------
#>
param(
    [ValidateSet('arm64')]
    [string]$Arch = 'arm64',
    [string]$ImportDir = 'resources\Import\arm64',
    [string]$SshAgent = 'SSHCardAgent-arm64.exe'
)

$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
Set-Location $repo

$naming = @{
    Machine = 'arm64'
    Tag     = 'arm64 位'
}

function Get-PEMachine {
    param([string]$Path)
    try {
        $stream = [IO.File]::OpenRead($Path)
        try {
            $reader = New-Object IO.BinaryReader($stream)
            $stream.Position = 0x3C
            $offset = $reader.ReadInt32()
            $stream.Position = $offset + 4
            $machine = $reader.ReadUInt16()
        } finally {
            $stream.Dispose()
        }
    } catch {
        return 'unknown'
    }
    switch ($machine) {
        0x8664 { return 'x64' }
        0xAA64 { return 'arm64' }
        default { return ('0x{0:X}' -f $machine) }
    }
}

function Assert-Machine {
    param([string]$Path, [string]$What)
    $actual = Get-PEMachine $Path
    if ($actual -ne $naming.Machine) {
        throw "$What 不是 $($naming.Machine)（实际 $actual）：$Path"
    }
}

function Import-Hint {
    @"
缺少 $ImportDir\TPMImport.exe
程序运行时会调用 resources\Import\TPMImport.exe（desktop 后端），所以 $($naming.Tag)包必须带对应位宽的版本。
准备办法：把 C# 工程按 win-arm64 发布后，把 TPMImport.exe + *.dll + *.json 放进 $ImportDir\，
    例如：dotnet publish -c Release -r win-arm64 --self-contained false -o $ImportDir
也可以直接把现成的运行时文件拷进该目录（只需顶层文件，不要源码工程）。
"@
}

Write-Host '==> 1/3 检查 OpenSC 工具（arm64：沿用仓库里的 x64 工具，靠 Win11 的 x64 仿真运行）'
$opensc = Join-Path $repo 'resources\OpenSC'
if (-not (Test-Path -LiteralPath $opensc)) { throw "仓库里找不到 resources\OpenSC\ 目录：$opensc" }
$toolCount = (Get-ChildItem -LiteralPath $opensc -File -Filter *.exe).Count
if ($toolCount -eq 0) { throw "resources\OpenSC\ 下没有任何工具：$opensc" }
Write-Host "    resources\OpenSC\ 下 $toolCount 个工具就绪（x64，官方没有 Windows arm64 构建）"

Write-Host "==> 2/3 校验 $($naming.Tag) TPMImport 运行时"
$importPath = Join-Path $repo $ImportDir
$importExe = Join-Path $importPath 'TPMImport.exe'
if (-not (Test-Path -LiteralPath $importExe)) { throw (Import-Hint) }
Assert-Machine $importExe 'TPMImport.exe'
$importFiles = (Get-ChildItem -LiteralPath $importPath -File).Count
Write-Host "    $ImportDir 就绪（$importFiles 个文件），TPMImport.exe 是 $($naming.Machine)"

Write-Host '==> 3/3 检查可选的 SSH 密钥代理'
$agent = Join-Path $repo $SshAgent
if (Test-Path -LiteralPath $agent) {
    Assert-Machine $agent $SshAgent
    Write-Host "    $SshAgent 就绪，会随包分发"
} else {
    Write-Host "    WinCryptSSHAgent 没有 arm64 版，arm64 产物不含 SSH 密钥代理组件" -ForegroundColor Yellow
}
