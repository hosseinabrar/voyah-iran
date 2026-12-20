@echo off
py -3 "%~dp0publish-antenna.py" %*
set result=%errorlevel%
pause
exit /b %result%
