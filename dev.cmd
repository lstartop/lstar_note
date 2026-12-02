@echo off
chcp 65001 >nul
cd /d "%~dp0"
set "PATH=%PATH%;%USERPROFILE%\go\bin"
wails3 task dev
if errorlevel 1 pause
