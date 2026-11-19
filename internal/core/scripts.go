package core

import "strings"

func startBatScript(_ string) string {
	script := `@echo off
setlocal EnableExtensions EnableDelayedExpansion
cd /d "%~dp0"
title Minecraft Server - Pack2Server

where java >nul 2>nul
if errorlevel 1 (
  echo [Pack2Server] Java was not found in PATH. Install Java 17 or newer.
  pause
  exit /b 1
)

set "JVM_ARGS="
if exist user_jvm_args.txt (
  for /f "usebackq delims=" %%A in ("user_jvm_args.txt") do (
    set "LINE=%%A"
    if not "!LINE!"=="" if not "!LINE:~0,1!"=="#" set "JVM_ARGS=!JVM_ARGS! !LINE!"
  )
)
if not defined JVM_ARGS (
  echo [Pack2Server] user_jvm_args.txt not found or empty, using -Xms4G -Xmx4G.
  set "JVM_ARGS=-Xms4G -Xmx4G"
)

if exist run.bat (
  findstr /C:"win_args.txt" run.bat >nul 2>nul
  if not errorlevel 1 (
    echo [Pack2Server] Starting via existing Forge/NeoForge run.bat...
    call run.bat
    goto finish
  )
)

for %%F in (fabric-server-launch.jar fabric-server-launcher.jar quilt-server-launch.jar server.jar minecraft_server*.jar) do (
  if exist "%%F" (
    echo [Pack2Server] Starting %%F ...
    java %JVM_ARGS% -jar "%%F" nogui
    goto finish
  )
)

for %%F in (forge-*.jar neoforge-*.jar) do (
  set "FN=%%~nxF"
  if /I "!FN:installer=!"=="!FN!" (
    echo [Pack2Server] Starting %%F ...
    java %JVM_ARGS% -jar "%%F" nogui
    goto finish
  )
)

echo.
echo [Pack2Server] No server core was found in this folder.
echo Please install Forge/NeoForge/Fabric/Quilt according to Pack2Server-服务端说明.txt.
echo.
pause
exit /b 1

:finish
if errorlevel 1 (
  echo.
  echo [Pack2Server] The server exited with an error. Check logs/latest.log and crash-reports.
  pause
)
endlocal
`
	return strings.ReplaceAll(script, "\n", "\r\n")
}

func startShellScript(_ string) string {
	return `#!/usr/bin/env bash
set -u
cd "$(dirname "$0")"

if ! command -v java >/dev/null 2>&1; then
  echo "[Pack2Server] Java was not found in PATH. Install Java 17 or newer."
  exit 1
fi

JVM_ARGS=()
if [[ -f user_jvm_args.txt ]]; then
  while IFS= read -r line || [[ -n "$line" ]]; do
    line="${line%$'\r'}"
    [[ -z "$line" || "$line" == \#* ]] && continue
    read -r -a parts <<< "$line"
    JVM_ARGS+=("${parts[@]}")
  done < user_jvm_args.txt
else
  JVM_ARGS=(-Xms4G -Xmx4G)
fi

if [[ -f run.sh ]] && grep -Eq "win_args.txt|unix_args.txt" run.sh 2>/dev/null; then
  echo "[Pack2Server] Starting via existing Forge/NeoForge run.sh..."
  exec bash ./run.sh
fi

for candidate in fabric-server-launch.jar fabric-server-launcher.jar quilt-server-launch.jar server.jar minecraft_server*.jar; do
  if [[ -f "$candidate" ]]; then
    echo "[Pack2Server] Starting $candidate..."
    exec java "${JVM_ARGS[@]}" -jar "$candidate" nogui
  fi
done

for candidate in forge-*.jar neoforge-*.jar; do
  case "$candidate" in *installer*) continue ;; esac
  if [[ -f "$candidate" ]]; then
    echo "[Pack2Server] Starting $candidate..."
    exec java "${JVM_ARGS[@]}" -jar "$candidate" nogui
  fi
done

echo "[Pack2Server] No server core was found in this folder."
echo "Install Forge/NeoForge/Fabric/Quilt as described in Pack2Server-服务端说明.txt."
exit 1
`
}
