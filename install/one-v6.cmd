@echo off
setlocal
cd /d "%~dp0"
fracture-hub.exe device card-setup
if errorlevel 1 echo Setup stopped. Python 3.11 or later is required.
pause
