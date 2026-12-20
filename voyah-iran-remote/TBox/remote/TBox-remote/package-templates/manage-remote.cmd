@echo off
cd /d "%~dp0"
choice /c 12 /m "1. Install  2. Uninstall"
if errorlevel 3 exit /b 1
if errorlevel 2 (
    dist\telemetry-install-windows-amd64.exe -root "%CD%" -uninstall
) else if errorlevel 1 (
    dist\telemetry-install-windows-amd64.exe -root "%CD%" %*
) else exit /b 1
set result=%errorlevel%
pause
exit /b %result%
