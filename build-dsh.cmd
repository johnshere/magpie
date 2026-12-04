@echo off
setlocal EnableExtensions
cd /d "%~dp0"

rem 双击即用：同步上游 -> 编译带 DSH 补丁的 Magpie -> 成功才替换本机 exe
rem 任一步失败立即停，不替换。

set "GO=E:\Workspace\00-dashboard\.dsh\temp\go1.27.4\go\bin\go.exe"
set "BUILDCACHE=E:\Workspace\00-dashboard\.dsh\temp"
rem 真实的基线上游版本，取自 git describe：v0.1.5290 -> 0.1.5290
git describe --tags --abbrev=0 > "%BUILDCACHE%\magpie-base.txt" 2>nul
set /p BASE=<"%BUILDCACHE%\magpie-base.txt"
del "%BUILDCACHE%\magpie-base.txt" >nul 2>&1
set "STRIPPED=%BASE:v=%"
if not defined STRIPPED set "STRIPPED=unknown"
rem 0.1.9999 在最前面，压住更新器；真实版本跟在后面
set "VERSION=0.1.9999+dsh.1.v%STRIPPED%"
set "TARGET=E:\Downloads\magpie-windows-amd64.exe"
set "OUT=%BUILDCACHE%\magpie-dsh-%RANDOM%.exe"

set "GOROOT=%BUILDCACHE%\go1.27.4\go"
set "PATH=%GOROOT%\bin;%PATH%"
set "GOPATH=%BUILDCACHE%\gopath"
set "GOCACHE=%BUILDCACHE%\gocache"
set "GOTMPDIR=%BUILDCACHE%\gotmp"
if not exist "%GOTMPDIR%" mkdir "%GOTMPDIR%"

if not exist "%GO%" (
    echo !! go not found: %GO%
    goto fail
)

echo ==^> fetch upstream
git rev-parse --verify upstream/main >nul 2>&1
if errorlevel 1 (
    echo !! no upstream remote. run: git remote add upstream https://github.com/yetone/magpie.git
    goto fail
)
git fetch upstream --tags --prune
if errorlevel 1 (
    echo !! fetch failed
    goto fail
)

echo ==^> merge upstream/main
git merge --no-commit --no-edit upstream/main
if errorlevel 1 (
    git rev-parse -q --verify MERGE_HEAD >nul 2>&1
    if errorlevel 1 (
        echo !! merge failed: not a conflict
        goto fail
    )
    echo ==^> resolve the dsh patch
    powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0resolve-dsh-merge.ps1"
    if errorlevel 1 (
        git merge --abort >nul 2>&1
        echo !! conflict outside the dsh patch: merge aborted, nothing built
        goto fail
    )
)
git rev-parse -q --verify MERGE_HEAD >nul 2>&1
if not errorlevel 1 (
    git commit --no-edit
    if errorlevel 1 (
        echo !! merge commit failed
        goto fail
    )
)

echo ==^> build
"%GO%" build -tags production -trimpath -ldflags "-s -w -H windowsgui -X main.version=%VERSION%" -o "%OUT%" .
if errorlevel 1 (
    echo !! build failed, nothing installed
    goto fail
)
if not exist "%OUT%" (
    echo !! no output at %OUT%
    goto fail
)

echo ==^> install
taskkill /f /im magpie-windows-amd64.exe >nul 2>&1
timeout /t 1 /nobreak >nul
if exist "%TARGET%" copy /y "%TARGET%" "%TARGET%.bak" >nul
copy /y "%OUT%" "%TARGET%" >nul
if errorlevel 1 (
    echo !! copy to %TARGET% failed
    goto fail
)
del /q "%OUT%" >nul 2>&1
start "" "%TARGET%"
echo ==^> done
pause
exit /b 0

:fail
if exist "%OUT%" del /q "%OUT%" >nul 2>&1
pause
exit /b 1
