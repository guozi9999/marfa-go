# 启动本地游戏，等服务端开始监听后再打开客户端。
$root = Split-Path -Parent $PSScriptRoot
$serverPort = 7000

# 结束上一次 go run 启动的客户端/服务端，避免残留旧进程导致改代码后仍跑旧版本
Get-Process -Name client, server -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -like '*\go-build*\*' -or $_.Path -like "$root\*" } |
    Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Milliseconds 500

if (-not (Get-NetTCPConnection -LocalPort $serverPort -State Listen -ErrorAction SilentlyContinue)) {
    $serverProcess = Start-Process -FilePath go -ArgumentList @(
        'run', './cmd/server',
        '-config', 'serverconfig',
        '-maps', 'asset/client/Map'
    ) -WorkingDirectory $root -WindowStyle Hidden -PassThru -ErrorAction Stop `
        -RedirectStandardOutput "$root\.vscode\server.out.log" `
        -RedirectStandardError "$root\.vscode\server.err.log"

    Write-Host "等待服务端监听 $serverPort 端口..."
    $deadline = (Get-Date).AddSeconds(30)
    while (-not (Get-NetTCPConnection -LocalPort $serverPort -State Listen -ErrorAction SilentlyContinue)) {
        if ($serverProcess.HasExited -or (Get-Date) -ge $deadline) {
            throw "服务端未能监听 $serverPort 端口。请查看 .vscode/server.out.log 和 .vscode/server.err.log。"
        }
        Start-Sleep -Milliseconds 500
    }
} else {
    throw "端口 $serverPort 仍被占用，无法启动当前版本。请先关闭占用端口的服务端，再启动游戏。"
}

if (Get-Process client -ErrorAction SilentlyContinue) {
    Write-Host '客户端已在运行，跳过启动。'
    return
}

Start-Process -FilePath go -ArgumentList @(
    'run', './cmd/client',
    '-data', 'asset/client/Data',
    '-maps', 'asset/client/Map',
    '-server', "localhost:$serverPort"
) -WorkingDirectory $root `
    -RedirectStandardOutput "$root\.vscode\client.out.log" `
    -RedirectStandardError "$root\.vscode\client.err.log"
