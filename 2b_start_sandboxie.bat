@echo off
rem ============================================================
rem  DarkStory NewBorn - Launch via Sandboxie Plus
rem  Use this ONLY if 2_start_all.bat can't open a 2nd window
rem  Requires: Sandboxie Plus installed + sandboxes DS1..DS5 created
rem  Usage: 2b_start_sandboxie.bat [count]
rem ============================================================

setlocal

set "BASE=C:\Games"
set "COUNT=%~1"
set "SBIE=C:\Program Files\Sandboxie-Plus\Start.exe"

if "%COUNT%"=="" set "COUNT=5"

if not exist "%SBIE%" (
    echo [ERROR] Sandboxie Plus not found at "%SBIE%"
    echo Install Sandboxie Plus first: https://sandboxie-plus.com
    pause
    exit /b 1
)

for /L %%i in (1,1,%COUNT%) do (
    if exist "%BASE%\DS%%i\DarkStory NewBorn.exe" (
        echo [START] sandbox DS%%i
        "%SBIE%" /box:DS%%i "%BASE%\DS%%i\DarkStory NewBorn.exe"
        timeout /t 10 /nobreak >nul
    ) else (
        echo [MISS] %BASE%\DS%%i not found
    )
)

echo.
echo All sandboxed instances launched.
pause
