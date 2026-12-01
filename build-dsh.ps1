# build-dsh.ps1 - 同步上游 -> 编译带 DSH 补丁的 Magpie -> 成功后替换本机 exe
# 用法:
#   pwsh -File .\build-dsh.ps1            同步、编译、安装
#   pwsh -File .\build-dsh.ps1 -NoInstall 同步、编译，不碰正在跑的程序
#   pwsh -File .\build-dsh.ps1 -Go 'E:\path\to\go.exe'  go 不在 PATH 上时指定
# 任一步失败立即退出，不替换 exe。
param(
    [string]$Version  = '0.1.9999+dsh.1',
    [string]$Target   = 'E:\Downloads\magpie-windows-amd64.exe',
    [string]$Upstream = 'upstream',
    [string]$Go       = 'go',
    [switch]$NoInstall
)

$ErrorActionPreference = 'Stop'
$repo = $PSScriptRoot
$out  = Join-Path ([System.IO.Path]::GetTempPath()) ("magpie-dsh-$PID.exe")
$proc = [System.IO.Path]::GetFileNameWithoutExtension($Target)

function Step([string]$msg) { Write-Host "==> $msg" -ForegroundColor Cyan }
function Fail([string]$msg) { Write-Host "!! $msg" -ForegroundColor Red; exit 1 }

# 1. 同步上游
Step "同步 $Upstream/main"
git -C $repo rev-parse --verify "$Upstream/main" 2>$null | Out-Null
if ($LASTEXITCODE -ne 0) {
    Fail "没有 $Upstream 远端。先执行: git remote add $Upstream https://github.com/yetone/magpie.git"
}
git -C $repo fetch $Upstream --tags --prune
if ($LASTEXITCODE -ne 0) { Fail '拉取上游失败，本次不安装。' }
git -C $repo merge "$Upstream/main" --no-edit
if ($LASTEXITCODE -ne 0) {
    git -C $repo merge --abort 2>$null | Out-Null
    Fail '上游合并失败（多为 transcript.go 的 case 列表冲突），已中止，本次不安装。手工解决后重跑。'
}

# 2. 编译
Step "编译 version=$Version"
$ldflags = "-s -w -X main.version=$Version"
& $Go build -tags production -trimpath -ldflags $ldflags -o $out .
if ($LASTEXITCODE -ne 0 -or -not (Test-Path $out)) { Fail '编译失败，本次不安装。' }

if ($NoInstall) { Step "完成: $out（未安装）"; exit 0 }

# 3. 替换 exe
Step "替换 $Target"
if (Get-Process -Name $proc -ErrorAction SilentlyContinue) {
    Stop-Process -Name $proc -Force
    Start-Sleep -Milliseconds 800
}
if (Test-Path $Target) { Copy-Item -LiteralPath $Target -Destination "$Target.bak" -Force }
Copy-Item -LiteralPath $out -Destination $Target -Force
Remove-Item -LiteralPath $out -Force -ErrorAction SilentlyContinue
Start-Process -FilePath $Target
Step '完成，已启动新版本'
