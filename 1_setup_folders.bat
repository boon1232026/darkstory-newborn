@echo off
rem ============================================================
rem  DarkStory NewBorn - Clone game folder into N instances
rem  Usage: 1_setup_folders.bat [source_folder] [count]
rem  Example: 1_setup_folders.bat "C:\Games\DarkStory NewBorn" 5
rem ============================================================

setlocal

set "BASE=C:\Games"
set "SRC=%~1"
set "COUNT=%~2"

if "%SRC%"=="" set "SRC=%BASE%\DarkStory NewBorn"
if "%COUNT%"=="" set "COUNT=5"

if not exist "%SRC%\DarkStory NewBorn.exe" (
    echo [ERROR] Not found: "%SRC%\DarkStory NewBorn.exe"
    echo Put the extracted game folder path as argument 1
    pause
    exit /b 1
)

for /L %%i in (1,1,%COUNT%) do (
    if exist "%BASE%\DS%%i\DarkStory NewBorn.exe" (
        echo [SKIP] %BASE%\DS%%i already exists
    ) else (
        echo [COPY] %BASE%\DS%%i ...
        xcopy "%SRC%" "%BASE%\DS%%i\" /E /I /H /Y >nul
    )
)

echo.
echo Done. Folders: %BASE%\DS1 .. DS%COUNT%
pause
