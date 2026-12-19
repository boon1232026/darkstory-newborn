@echo off
setlocal
set "CSC=%WINDIR%\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
if not exist "%CSC%" (
    echo Windows x64 with .NET Framework 4.8 is required.
    exit /b 1
)
"%CSC%" /nologo /target:winexe /platform:x64 /optimize+ /out:"%~dp0DarkStorySessions.exe" /reference:System.dll,System.Core.dll,System.Drawing.dll,System.Windows.Forms.dll "%~dp0PerformanceMonitor.cs"
exit /b %errorlevel%
