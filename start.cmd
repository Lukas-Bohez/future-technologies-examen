@echo off
rem Start heel Getij in een keer (server + golfwacht-brug). Zie tools\start.ps1 voor de opties.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0tools\start.ps1" %*
if errorlevel 1 pause
