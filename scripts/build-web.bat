@echo off
setlocal
rem Script lives in scripts\, so step up to the project root for wails3.
cd /d "%~dp0.."

echo ============================================
echo   Lstar Note - build browser-mode exe
echo ============================================
echo.

rem Close a running app first, otherwise the exe file is locked and the build fails.
taskkill /F /IM lstarnote-web.exe >nul 2>&1

rem wails3 and friends live in the default go install location.
set "PATH=%PATH%;%USERPROFILE%\go\bin;%GOPATH%\bin"

rem === Git for Windows' POSIX tools (uname / mkdir / cp / grep / awk) ===
rem wails3 runs every task step in its own POSIX shell and looks these up on
rem PATH, but Git only adds <Git>\cmd there (git.exe alone). Without them the
rem build dies with: "uname": executable file not found in $PATH.
set "GIT_USR_BIN="
for /f "delims=" %%g in ('where git 2^>nul') do (
  for %%r in ("%%~dpg..") do if not defined GIT_USR_BIN if exist "%%~fr\usr\bin\uname.exe" set "GIT_USR_BIN=%%~fr\usr\bin"
)
if not defined GIT_USR_BIN if exist "%ProgramFiles%\Git\usr\bin\uname.exe" set "GIT_USR_BIN=%ProgramFiles%\Git\usr\bin"
if not defined GIT_USR_BIN if exist "%LOCALAPPDATA%\Programs\Git\usr\bin\uname.exe" set "GIT_USR_BIN=%LOCALAPPDATA%\Programs\Git\usr\bin"
if not defined GIT_USR_BIN if exist "D:\Environment\Git\usr\bin\uname.exe" set "GIT_USR_BIN=D:\Environment\Git\usr\bin"
if not defined GIT_USR_BIN (
  echo [ERROR] Git for Windows not found, so the POSIX tools wails3 needs
  echo         ^(uname, mkdir, cp, grep, awk^) are missing.
  echo Install Git for Windows: https://git-scm.com/download/win
  pause
  exit /b 1
)
set "PATH=%GIT_USR_BIN%;%PATH%"
echo Using Unix tools: %GIT_USR_BIN%

where wails3 >nul 2>&1
if errorlevel 1 (
  echo [ERROR] wails3 not found in PATH.
  echo Install it with:  go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
  pause
  exit /b 1
)

wails3 task windows:build:web
if errorlevel 1 (
  echo.
  echo [ERROR] Build failed. Check the output above.
  pause
  exit /b 1
)

echo.
echo Build OK. Output: package\lstarnote-web.exe
echo Double-click it: the browser opens, the app stays in the tray (right-click for Open / Quit).
echo.
pause
