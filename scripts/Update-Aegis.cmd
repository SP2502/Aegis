@echo off
setlocal
set "AEGIS_UPDATE_SCRIPT=%~dp0scripts\update_installed.ps1"
"%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -Command "$script = $env:AEGIS_UPDATE_SCRIPT; $quote = [string][char]34; Start-Process -FilePath (Join-Path ([Environment]::SystemDirectory) 'WindowsPowerShell\v1.0\powershell.exe') -ArgumentList @('-NoProfile','-NoExit','-ExecutionPolicy','Bypass','-File',($quote + $script + $quote),'-Apply') -Verb RunAs -ErrorAction Stop"
if errorlevel 1 pause
