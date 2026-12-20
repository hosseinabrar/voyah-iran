@echo off
py -3 "%~dp0publish-remote.py" %*
set result=%errorlevel%
pause
exit /b %result%
