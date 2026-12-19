@echo off
rem ============================================================
rem  DO NOT USE - the game detects Sandboxie!
rem  Verified 2025-12-18: Assembly-CSharp.dll checks SbieDll.dll
rem  and sets FlagSandbox -> server refuses login.
rem  Keep this file only as a reminder that Sandboxie is dead.
rem ============================================================

echo.
echo  DO NOT USE: DarkStory NewBorn detects Sandboxie (SbieDll.dll check).
echo  Running the game inside Sandboxie will get flagged.
echo.
pause
exit /b 1
