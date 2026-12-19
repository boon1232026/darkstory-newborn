@echo off
rem ============================================================
rem  DarkStory NewBorn - Launch all instances (multi-window)
rem  Usage: 2_start_all.bat [count] [delay_seconds]
rem  Example: 2_start_all.bat 2 10
rem  Official rule: max 2 game windows per machine (incl. offline bot)
rem ============================================================

setlocal

set "BASE=C:\Games"
set "COUNT=%~1"
set "DELAY=%~2"

if "%COUNT%"=="" set "COUNT=2"
if "%DELAY%"=="" set "DELAY=10"

for /L %%i in (1,1,%COUNT%) do (
    if exist "%BASE%\DS%%i\DarkStory NewBorn.exe" (
        echo [START] instance %%i
        start "" /D "%BASE%\DS%%i" "%BASE%\DS%%i\DarkStory NewBorn.exe"
        if %%i lss %COUNT% timeout /t %DELAY% /nobreak >nul
    ) else (
        echo [MISS] %BASE%\DS%%i not found - run 1_setup_folders.bat first
    )
)

echo.
echo All instances launched.
pause
