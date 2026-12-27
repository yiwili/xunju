@echo off
setlocal
cd /d "%~dp0"
chcp 65001 >nul
title Xunju - Local Search
if exist "%~dp0xunju.exe" (
  "%~dp0xunju.exe" --open
) else (
  where go >nul 2>nul
  if errorlevel 1 (
    echo 源码版需要 Go 编译工具，请先安装 Go 或使用已解压的 Windows 发行包。
    pause
    exit /b 1
  )
  go build -trimpath -o "dist\xunju.exe" .
  if errorlevel 1 (
    pause
    exit /b 1
  )
  "dist\xunju.exe" --open
)
if errorlevel 1 pause
