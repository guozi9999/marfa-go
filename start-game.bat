@echo off
rem 双击启动或重启本地服务端、GM 管理面板和客户端。
setlocal
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\start-game.ps1" %*
if errorlevel 1 (
    pause
    exit /b 1
)
