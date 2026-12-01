@echo off
setlocal
title BobbyIntel v1.2.0 - Unified Runner
cd /d "%~dp0"

if not exist backend\bobby-api.exe (
  echo [BobbyBookmarks] Building backend, please wait...
  cd backend
  go build -buildvcs=false -o bobby-api.exe ./cmd/api
  if errorlevel 1 (
    echo [BobbyBookmarks] Backend build failed. Install Go 1.25+ and retry.
    pause
    exit /b 1
  )
  cd /d "%~dp0"
)

set PORT=5000
echo [BobbyBookmarks] Starting API + dashboard on http://127.0.0.1:%PORT%/
start "BobbyBookmarks API" backend\bobby-api.exe
timeout /t 3 /nobreak >nul
start http://127.0.0.1:%PORT%/
echo [BobbyBookmarks] Running. Use stop.bat to quit the server.
endlocal

