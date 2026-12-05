@echo off
cd /d "%~dp0"
py -3 build-release.py
set RESULT=%ERRORLEVEL%
pause
exit /b %RESULT%
