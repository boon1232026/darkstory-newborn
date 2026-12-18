@echo off
rem ============================================================
rem  DarkStory NewBorn - Clone game folder into N instances
rem  Double-click and follow the prompt, or:
rem  Usage: 1_setup_folders.bat [source_folder] [count]
rem ============================================================

setlocal

set "BASE=C:\Games"
set "SRC=%~1"
set "COUNT=%~2"

if "%COUNT%"=="" set "COUNT=5"

if "%SRC%"=="" (
    if exist "%BASE%\DarkStory NewBorn\DarkStory NewBorn.exe" (
        set "SRC=%BASE%\DarkStory NewBorn"
    ) else (
        echo.
        echo  Drag the extracted game folder into this window,
        echo  or type its path, then press Enter.
        echo  Example: C:\Games\DarkStory NewBorn
        echo.
        set /p "SRC=Game folder: "
        set "SRC=%SRC:"=%"
    )
)

if not exist "%SRC%\DarkStory NewBorn.exe" (
    echo.
    echo [ERROR] Not found: "%SRC%\DarkStory NewBorn.exe"
    echo Make sure you extracted the zip first - do not point to the zip file.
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
echo Next: run 2_start_all.bat to open all windows.
pause
