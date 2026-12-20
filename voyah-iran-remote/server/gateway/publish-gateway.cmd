@echo off
py -3 "%~dp0publish-gateway.py"
if errorlevel 1 (
    pause
    exit /b 1
)
pause
