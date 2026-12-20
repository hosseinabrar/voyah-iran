@echo off
cd /d "%~dp0"
choice /c 12 /m "1. Install  2. Uninstall"
if errorlevel 3 exit /b 1
if errorlevel 2 (
    set action=uninstall
) else if errorlevel 1 (
    set action=install
) else exit /b 1
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0host_win.ps1" -Action %action%
set result=%errorlevel%
pause
exit /b %result%
