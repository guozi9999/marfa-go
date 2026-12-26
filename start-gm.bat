@echo off
rem 双击一键启动或重启本地 GM 管理面板（http://127.0.0.1:7071）。
setlocal
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\start-gm.ps1" %*
if errorlevel 1 (
    pause
    exit /b 1
)
