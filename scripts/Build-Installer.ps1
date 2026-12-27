<#
 scripts/Build-Installer.ps1 —— 编译 Inno Setup 安装包（带 Certum 云签名）
 ---------------------------------------------------------------------------
 Inno 的签名工具不能写在 [Setup] 里（SignTool= 只接受「工具名」，命令要通过
 IDE 或 ISCC /S<name>=<command> 注入），所以这里统一做三件事：

   1) 解析 signtool.exe 与 Certum 云证书（证书不在就直接不签名，或在 CI 上失败）
   2) 生成签名工具命令行，把 $f（待签文件）交给 scripts\Sign-Windows.ps1
   3) 运行 ISCC，注入 /S 定义与 TPMSMART_SIGNTOOL 环境变量

 这样 install.iss 里只用：
     #define InnoSignTool GetEnv("TPMSMART_SIGNTOOL")
     #if Len(InnoSignTool) > 0
       SignTool={#InnoSignTool}
       SignedUninstaller=yes
     #endif
 Inno 会用它给「卸载器 uninst.e32 / 安装包 setup.exe / [Files] 里标了 SignTool 的条目」
 签名，并**自行校验**签名结果（签名工具必须真的产出签名，否则编译直接失败）。

 用法：
   .\scripts\Build-Installer.ps1                       # 有证书就签，没有就出未签名安装包
   .\scripts\Build-Installer.ps1 -NoSign               # 强制不签名
   $env:TPMSMART_SIGN_REQUIRED=1; .\scripts\Build-Installer.ps1   # 没证书/签名失败即失败（CI 用）
 ---------------------------------------------------------------------------
#>
param(
    [string]$IssFile = 'install.iss',
    [string]$Iscc = '',
    [string[]]$IsccArgs = @(),
    [string]$SetupDir = 'release',   # 编译产物目录（与 install.iss 的 OutputDir 一致），用于汇报签名结果
    [string]$ImportDir = 'resources\Import',  # Import 运行时的来源目录（arm64 包传 resources\Import\arm64）
    [switch]$NoSign,
    [switch]$Quiet
)

$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
. (Join-Path $PSScriptRoot 'CertumSigning.ps1')

# 纯 Go 打包输出目录：调用方未指定时使用默认的 artifacts\package\win-x64
if (-not $env:TPMSMART_BUILDDIR) {
    $env:TPMSMART_BUILDDIR = 'artifacts\package\win-x64'
}
$resolvedBuildDir = if ([IO.Path]::IsPathRooted($env:TPMSMART_BUILDDIR)) {
    $env:TPMSMART_BUILDDIR
} else {
    Join-Path $repoRoot $env:TPMSMART_BUILDDIR
}
if (-not (Test-Path -LiteralPath (Join-Path $resolvedBuildDir 'SmartCardAPP.exe'))) {
    Write-SignLog "找不到纯 Go 打包产物：$resolvedBuildDir（请先在 desktop 目录运行 go run package.go -out ...）" 'ERROR'
    exit 1
}
$env:TPMSMART_BUILDDIR = $resolvedBuildDir

function Stop-RunningPackageProcesses {
    $repo = [IO.Path]::GetFullPath($repoRoot).TrimEnd('\')
    $build = [IO.Path]::GetFullPath($resolvedBuildDir).TrimEnd('\')
    $roots = @($repo, $build)
    $apps = @(Get-CimInstance Win32_Process -Filter "Name='SmartCardAPP.exe'" -ErrorAction SilentlyContinue | Where-Object {
            $p = $_.ExecutablePath
            if (-not $p) { return $false }
            $full = [IO.Path]::GetFullPath($p)
            foreach ($r in $roots) {
                if ($full.StartsWith($r + '\', [StringComparison]::OrdinalIgnoreCase)) { return $true }
            }
            return $false
        })
    if ($apps.Count -eq 0) { return }
    $appDirs = @()
    foreach ($app in $apps) {
        if ($app.ExecutablePath) { $appDirs += (Split-Path -Parent $app.ExecutablePath) }
    }
    $fidos = @(Get-CimInstance Win32_Process -Filter "Name='fido-go.exe'" -ErrorAction SilentlyContinue | Where-Object {
            $p = $_.ExecutablePath
            if (-not $p) { return $false }
            $full = [IO.Path]::GetFullPath($p)
            foreach ($d in $appDirs) {
                if ($full.StartsWith($d.TrimEnd('\') + '\', [StringComparison]::OrdinalIgnoreCase)) { return $true }
            }
            return $false
        })
    $stopped = @()
    foreach ($proc in (@($apps) + @($fidos))) {
        try {
            Stop-Process -Id $proc.ProcessId -Force -ErrorAction Stop
            $stopped += "$($proc.Name)(PID $($proc.ProcessId))"
        } catch {
            Write-SignLog "结束运行中的 $($proc.Name)(PID $($proc.ProcessId)) 失败：$($_.Exception.Message)" 'WARN'
        }
    }
    if ($stopped.Count -gt 0) {
        Write-SignLog ("已结束正在运行的程序：" + ($stopped -join '、')) 'INFO'
    }
}

function Find-Iscc {
    if ($Iscc -and (Test-Path -LiteralPath $Iscc)) { return (Resolve-Path -LiteralPath $Iscc).Path }
    foreach ($candidate in @($env:ISCC, $env:TPMSMART_ISCC)) {
        if ($candidate -and (Test-Path -LiteralPath $candidate)) { return (Resolve-Path -LiteralPath $candidate).Path }
    }
    $cmd = Get-Command ISCC.exe -ErrorAction SilentlyContinue
    if ($cmd -and $cmd.Source) { return $cmd.Source }
    foreach ($root in @(${env:ProgramFiles(x86)}, $env:ProgramFiles, (Join-Path $env:LOCALAPPDATA 'Programs'))) {
        if (-not $root -or -not (Test-Path -LiteralPath $root)) { continue }
        $hit = Get-ChildItem -LiteralPath $root -Directory -Filter 'Inno Setup*' -ErrorAction SilentlyContinue |
            ForEach-Object { Join-Path $_.FullName 'ISCC.exe' } |
            Where-Object { Test-Path -LiteralPath $_ } |
            Select-Object -First 1
        if ($hit) { return $hit }
    }
    return $null
}

$isccPath = Find-Iscc
if (-not $isccPath) {
    Write-SignLog '找不到 ISCC.exe（Inno Setup 命令行编译器）。' 'ERROR'
    exit 1
}
$issPath = if ([IO.Path]::IsPathRooted($IssFile)) { $IssFile }
           elseif (Test-Path -LiteralPath (Join-Path $repoRoot $IssFile)) { Join-Path $repoRoot $IssFile }
           else { $IssFile }
if (-not (Test-Path -LiteralPath $issPath)) {
    Write-SignLog "找不到安装包脚本：$IssFile" 'ERROR'
    exit 1
}
$issPath = (Resolve-Path -LiteralPath $issPath).Path

$required = Test-SignEnvFlag 'TPMSMART_SIGN_REQUIRED'
$signToolName = 'certum'
$signToolDefinition = ''
$cert = $null
$importStageDir = ''

if (-not $NoSign -and -not (Test-SignEnvFlag 'TPMSMART_SIGN_SKIP')) {
    $signtool = Get-SignToolPath
    $cert = Resolve-SigningCertificate
    if ($signtool -and $cert) {
        $signScript = Join-Path $PSScriptRoot 'Sign-Windows.ps1'
        $signToolDefinition = 'powershell -NoProfile -NonInteractive -ExecutionPolicy Bypass -WindowStyle Hidden' +
            " -File `$q$signScript`$q" +
            " -Path `$f -Thumbprint $($cert.Thumbprint) -Quiet"
        Write-SignLog "安装包签名证书：$($cert.Subject)"
        Write-SignLog "证书指纹      ：$($cert.Thumbprint)"
    } elseif (-not $signtool) {
        Write-SignLog '找不到 signtool.exe：请安装 Windows SDK（或通过 TPMSMART_SIGNTOOL 指定路径）。' 'ERROR'
    } else {
        Write-SignLog '证书库里没有可用的 Certum 云证书。' 'ERROR'
        Write-CertumGuidance
    }
}

if (-not $signToolDefinition) {
    if ($required) {
        Write-SignLog '要求强制签名（TPMSMART_SIGN_REQUIRED=1）但签名条件不满足，终止。' 'ERROR'
        exit 1
    }
    Write-SignLog '本次编译不带签名（产物为未签名安装包）。' 'WARN'
} elseif (-not $Quiet) {
    Write-SignLog '已启用安装包签名（卸载器 + setup.exe）。' 'OK'
}

# resources\Import\TPMImport.exe（程序会以管理员身份调用它）先签好再打包：
# Inno 的 [Files] SignTool 参数要 6.5+，而且签名条目不压缩会撑大安装包，
# 所以在临时目录签好、再让 install.iss 从那里取文件，安装包本身仍正常压缩。
# -ImportDir 指定来源（arm64 包传 resources\Import\arm64；默认仓库 resources\Import 为 x64）。
$importSourceDir = if ([IO.Path]::IsPathRooted($ImportDir)) { $ImportDir }
                   else { Join-Path $repoRoot $ImportDir }
if (-not (Test-Path -LiteralPath $importSourceDir)) {
    Write-SignLog "找不到 Import 来源目录：$importSourceDir" 'ERROR'
    exit 1
}

if ($signToolDefinition) {
    $importStageDir = Join-Path $env:TEMP ('TPMSmartCard-import-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
    New-Item -ItemType Directory -Force -Path $importStageDir | Out-Null
    Copy-Item -Path (Join-Path $importSourceDir '*') -Destination $importStageDir -Recurse -Force

    $importTargets = @(foreach ($name in @('TPMImport.exe', 'TPMImport.dll')) {
            $candidate = Join-Path $importStageDir $name
            if (Test-Path -LiteralPath $candidate) { $candidate }
        })
    if ($importTargets.Count) {
        # -Path 只能出现一次（powershell.exe -File 不会把重复的同名参数当做数组），用 ; 合并
        $signArgs = @('-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-File',
            (Join-Path $PSScriptRoot 'Sign-Windows.ps1'),
            '-Path', ($importTargets -join ';'),
            '-Thumbprint', $cert.Thumbprint, '-Quiet')
        & powershell.exe @signArgs
        if ($LASTEXITCODE -ne 0) {
            Write-SignLog 'Import 下的程序签名失败，终止编译。' 'ERROR'
            Remove-Item -LiteralPath $importStageDir -Recurse -Force -ErrorAction SilentlyContinue
            exit 1
        }
        if (-not $Quiet) { Write-SignLog "已签名 Import 组件：$($importTargets.Count) 个" }
    }
    Write-SignLog "Import 来源目录：$importStageDir"
}

# 子进程（ISCC → 签名工具）需要知道：签名工具名，以及「拿不到证书必须报错」，
# 否则 Sign-Windows.ps1 会优雅跳过，而 Inno 又会因为「文件没有签名」而编译失败。
$previous = @{
    TPMSMART_SIGNTOOL      = $env:TPMSMART_SIGNTOOL
    TPMSMART_SIGN_REQUIRED = $env:TPMSMART_SIGN_REQUIRED
    TPMSMART_IMPORTDIR     = $env:TPMSMART_IMPORTDIR
}
$distDir = if ([IO.Path]::IsPathRooted($SetupDir)) { $SetupDir } else { Join-Path $repoRoot $SetupDir }
$setupBefore = @{}
Get-ChildItem -LiteralPath $distDir -Filter '*-setup.exe' -File -ErrorAction SilentlyContinue |
    ForEach-Object { $setupBefore[$_.FullName] = $_.LastWriteTimeUtc.Ticks }
try {
    if ($signToolDefinition) {
        $env:TPMSMART_SIGNTOOL = $signToolName
        $env:TPMSMART_SIGN_REQUIRED = '1'
        $env:TPMSMART_IMPORTDIR = $importStageDir
    } else {
        Remove-Item Env:\TPMSMART_SIGNTOOL -ErrorAction SilentlyContinue
        # 不签名时直接让 install.iss 从调用方指定的来源目录取 Import
        # （例如 arm64 传 resources\Import\arm64，不设置的话会拿成 x64 的 resources\Import 目录）
        $env:TPMSMART_IMPORTDIR = $importSourceDir
    }

    $arguments = @()
    if ($signToolDefinition) { $arguments += "/S$signToolName=$signToolDefinition" }
    $arguments += $IsccArgs
    $arguments += $issPath

    Stop-RunningPackageProcesses
    Write-SignLog "运行 ISCC：$isccPath $(if ($signToolDefinition) { '(注入签名工具 /S' + $signToolName + '=…)' } else { '(不签名)' })"
    & $isccPath @arguments
    $code = $LASTEXITCODE
} finally {
    $env:TPMSMART_SIGNTOOL = $previous.TPMSMART_SIGNTOOL
    $env:TPMSMART_SIGN_REQUIRED = $previous.TPMSMART_SIGN_REQUIRED
    $env:TPMSMART_IMPORTDIR = $previous.TPMSMART_IMPORTDIR
    if ($importStageDir -and (Test-Path -LiteralPath $importStageDir)) {
        Remove-Item -LiteralPath $importStageDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if ($code -ne 0) {
    Write-SignLog "ISCC 编译失败（退出码 $code）。" 'ERROR'
    exit $code
}

# 定位本次编译生成的安装包（只认可被 ISCC 刷新的文件，避免误改旧产物）
$builtSetups = @(Get-ChildItem -LiteralPath $distDir -Filter '*-setup.exe' -File -ErrorAction SilentlyContinue |
        Where-Object { -not $setupBefore.ContainsKey($_.FullName) -or $setupBefore[$_.FullName] -ne $_.LastWriteTimeUtc.Ticks } |
        Sort-Object LastWriteTimeUtc -Descending)
if (-not $builtSetups.Count) {
    Write-SignLog 'ISCC 已结束，但没有找到本次新生成的 *-setup.exe。' 'ERROR'
    exit 1
}
$setup = $builtSetups[0]

# Inno Setup 7 的 SetupLdr 模板自带 asInvoker 清单，即使 PrivilegesRequired=admin 也不会
# 把外层 setup.exe 写成 requireAdministrator；这里原位改写 RT_MANIFEST，使双击即请求管理员。
$patchScript = Join-Path $PSScriptRoot 'Patch-SetupManifest.ps1'
& powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File $patchScript -Path $setup.FullName -Level requireAdministrator
if ($LASTEXITCODE -ne 0) {
    Write-SignLog "改写安装包 manifest 失败（退出码 $LASTEXITCODE）。" 'ERROR'
    exit 1
}
if (-not $Quiet) { Write-SignLog '已将安装包 manifest 设为 requireAdministrator。' 'OK' }

# 启用签名时 ISCC 已在编译阶段签过 setup.exe，但上面原位改写 manifest 会使该签名失效，
# 必须重新签名（卸载器不受影响，无需重签）。
if ($signToolDefinition) {
    $reSignScript = Join-Path $PSScriptRoot 'Sign-Windows.ps1'
    $reSignArgs = @('-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-File', $reSignScript,
        '-Path', $setup.FullName, '-Thumbprint', $cert.Thumbprint, '-Force')
    if ($Quiet) { $reSignArgs += '-Quiet' }
    $prevRequired = $env:TPMSMART_SIGN_REQUIRED
    try {
        $env:TPMSMART_SIGN_REQUIRED = '1'
        & powershell.exe @reSignArgs
        $reSignCode = $LASTEXITCODE
    } finally {
        $env:TPMSMART_SIGN_REQUIRED = $prevRequired
    }
    if ($reSignCode -ne 0) {
        Write-SignLog '改写 manifest 后重新签名安装包失败。' 'ERROR'
        exit 1
    }
}

# 汇报产物与签名校验结果
$setup = Get-Item -LiteralPath $setup.FullName
$state = Get-SignatureState -File $setup.FullName
if ($state.Signer) {
    Write-SignLog ("安装包：{0}（{1:N1} MB）· 签名者：{2} · 状态：{3}" -f `
            $setup.Name, ($setup.Length / 1MB), $state.Signer.Subject, $state.Status) 'OK'
    if ($state.Status -ne 'Valid') {
        Write-SignLog '安装包签名状态无效！' 'ERROR'
        exit 1
    }
} else {
    Write-SignLog ("安装包：{0}（{1:N1} MB）· 未签名" -f $setup.Name, ($setup.Length / 1MB)) 'WARN'
}
exit 0
