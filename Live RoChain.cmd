@echo off
pushd "%~dp0"
pwsh.exe -NoProfile -File ".\rochain.ps1" live
if errorlevel 1 pause
popd
