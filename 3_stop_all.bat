@echo off
rem ============================================================
rem  DarkStory NewBorn - Close all game windows
rem ============================================================

taskkill /F /IM "DarkStory NewBorn.exe" >nul 2>&1
if %errorlevel%==0 (
    echo All DarkStory instances closed.
) else (
    echo No running instance found.
)
pause
