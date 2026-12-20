@echo off
py -3 "%~dp0publish-vi-remote.py" %*
set result=%errorlevel%
pause
exit /b %result%
