@echo off
REM Run DarkStorySessions.exe INSIDE the VM with the monitor reachable
REM from the host (binds all interfaces + opens the firewall port).
REM Place next to DarkStorySessions.exe and double-click (as admin).

cd /d "%~dp0"
set DS_BIND=0.0.0.0
start "" "DarkStorySessions.exe"
