@echo off
cd /d "%~dp0"
where py >nul 2>nul
if errorlevel 1 (
 echo Python 3 is required. Attempting installation...
 winget install --id Python.Python.3.12 --exact --source winget
 where py >nul 2>nul
 if errorlevel 1 (
  echo Install Python manually and relaunch: https://www.python.org/downloads/windows/
  pause
  exit /b 1
 )
)
py -3 flash.py mpu
set RESULT=%ERRORLEVEL%
pause
exit /b %RESULT%
