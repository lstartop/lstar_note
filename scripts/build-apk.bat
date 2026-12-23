@echo off
setlocal enabledelayedexpansion
rem Script lives in scripts\, so step up to the project root for wails3.
cd /d "%~dp0.."

echo ============================================
echo   Lstar Note - build Android APK (arm64)
echo ============================================
echo.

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
  goto :fail
)
set "PATH=%GIT_USR_BIN%;%PATH%"
echo Using Unix tools: %GIT_USR_BIN%

rem === Local toolchain paths (edit here if you move them) ===
set "JAVA_HOME=D:\Environment\Java\jdk-17"
set "ANDROID_HOME=D:\Environment\Android\Sdk"

rem Put the JDK we build with at the front of PATH. Gradle follows JAVA_HOME,
rem but `java -version` below (and anything else shelling out) would otherwise
rem pick up an older java that happens to sit earlier in the machine PATH, and
rem the JDK 1.x guard would abort a build that is actually fine.
set "PATH=%JAVA_HOME%\bin;%PATH%"

where wails3 >nul 2>&1
if errorlevel 1 (
  echo [ERROR] wails3 not found in PATH.
  echo Install it with:  go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
  goto :fail
)

rem === Java: Android Gradle Plugin requires JDK 17+, JDK 1.8 will NOT work ===
where java >nul 2>&1
if errorlevel 1 (
  if "%JAVA_HOME%"=="" (
    echo [ERROR] Java not found.
    echo Install JDK 17+ ^(Temurin / Oracle^), then set JAVA_HOME, e.g.:
    echo   setx JAVA_HOME "C:\Program Files\Eclipse Adoptium\jdk-21"
    goto :fail
  )
)
java -version 2>&1 | findstr /C:"version 1." >nul
if not errorlevel 1 (
  echo [ERROR] JDK 1.x detected. Android Gradle needs JDK 17+.
  echo Install JDK 17 or newer ^(e.g. Eclipse Temurin 21^) and update JAVA_HOME.
  echo Your current JAVA_HOME: %JAVA_HOME%
  goto :fail
)
for /f "tokens=3" %%v in ('java -version 2^>^&1 ^| findstr /i version') do echo Using Java %%v

rem === Android SDK: autodetect common locations ===
if "%ANDROID_HOME%"=="" (
  if exist "%LOCALAPPDATA%\Android\Sdk" set "ANDROID_HOME=%LOCALAPPDATA%\Android\Sdk"
)
if "%ANDROID_HOME%"=="" (
  if exist "%USERPROFILE%\AppData\Local\Android\Sdk" set "ANDROID_HOME=%USERPROFILE%\AppData\Local\Android\Sdk"
)
if "%ANDROID_HOME%"=="" (
  echo [ERROR] Android SDK not found.
  echo.
  echo Install one of:
  echo   1. Android Studio ^(SDK Manager^), then set ANDROID_HOME to the SDK path
  echo   2. Command-line tools: https://developer.android.com/studio#command-line-tools-only
  echo.
  echo You can verify your setup with:  wails3 task android:install:deps
  goto :fail
)
echo Using Android SDK: %ANDROID_HOME%

rem === Android NDK: required to compile the Go shared library ===
if not exist "%ANDROID_HOME%\ndk" (
  echo [ERROR] Android NDK not found under %ANDROID_HOME%\ndk
  echo Install it with Android Studio SDK Manager ^(SDK Tools - NDK, side by side^)
  echo or:  sdkmanager "ndk;26.3.11579264"
  goto :fail
)
set "NDK_FOUND="
for /d %%d in ("%ANDROID_HOME%\ndk\*") do set "NDK_FOUND=%%d"
if "%NDK_FOUND%"=="" (
  echo [ERROR] Android NDK directory is empty. Install NDK 26.x.
  goto :fail
)
echo Using Android NDK: %NDK_FOUND%
set "ANDROID_NDK_HOME=%NDK_FOUND%"
echo.

rem arm64 covers almost all real phones. Debug APK: wails3 task build GOOS=android
wails3 task package GOOS=android
if errorlevel 1 (
  echo.
  echo [ERROR] APK build failed. Check the output above.
  goto :fail
)

echo.
echo Build OK. Output: package\lstarnote.apk
echo Copy it to your phone and install - it is signed with the debug keystore.
echo.
pause
exit /b 0

:fail
echo.
pause
exit /b 1
