@echo off
pushd "%~dp0"
pwsh.exe -NoProfile -File ".\rochain.ps1" explorer
if errorlevel 1 pause
popd
