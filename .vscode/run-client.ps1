$root = Split-Path -Parent $PSScriptRoot

# 结束上一次 go run 启动的客户端，避免残留旧进程导致改代码后仍跑旧版本
Get-Process -Name client -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -like '*\go-build*\*' -or $_.Path -like "$root\*" } |
    Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Milliseconds 300

if (Get-Process client -ErrorAction SilentlyContinue) {
    Write-Host '客户端已在运行，跳过启动。'
    return
}

Start-Process -FilePath go -ArgumentList @(
    'run', './cmd/client',
    '-data', 'asset/client/Data',
    '-maps', 'asset/client/Map',
    '-server', 'localhost:7000'
) -WorkingDirectory $root `
    -RedirectStandardOutput "$root\.vscode\client.out.log" `
    -RedirectStandardError "$root\.vscode\client.err.log"
