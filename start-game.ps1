# 启动本地服务端和客户端，已有游戏进程时先关闭再启动。
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot

$serverPort = 7000
$serverExe = Join-Path $PSScriptRoot 'server.exe'
$nextServerExe = Join-Path $PSScriptRoot 'server.next.exe'
$clientExe = Join-Path $PSScriptRoot 'client.exe'
$nextClientExe = Join-Path $PSScriptRoot 'client.next.exe'
$serverArgs = @('-config', 'serverconfig', '-maps', 'asset/client/Map')

foreach ($path in 'serverconfig/server.jsonc', 'asset/client/Data', 'asset/client/Map') {
    if (-not (Test-Path -LiteralPath $path)) {
        throw "缺少启动所需的文件或目录：$path"
    }
}

# 通过 Go 构建信息识别从临时目录或其他路径启动的游戏进程。
function Test-GameExecutable($path, $component) {
    $go = Get-Command go.exe -ErrorAction SilentlyContinue
    if (-not $path -or -not $go) { return $false }
    $ErrorActionPreference = 'Continue'
    $buildInfo = & $go.Source version -m $path 2>$null
    return [bool]($buildInfo -match "^\s*path\s+github\.com/pyq0109/mirgo/cmd/$component\s*$")
}

$runningServers = @(
    Get-NetTCPConnection -LocalPort $serverPort -State Listen -ErrorAction SilentlyContinue |
        Select-Object -ExpandProperty OwningProcess -Unique |
        ForEach-Object { Get-Process -Id $_ }
)
foreach ($server in $runningServers) {
    if ($server.Path -ne $serverExe -and -not (Test-GameExecutable $server.Path 'server')) {
        throw "端口 $serverPort 已被其他程序占用（PID $($server.Id)）。"
    }

    # 重启时保留现有服务端的管理面板设置。
    $commandLine = (Get-CimInstance Win32_Process -Filter "ProcessId=$($server.Id)").CommandLine
    if ($commandLine -match '(^|\s)--?admin-panel(?:=true)?(\s|$)' -and '-admin-panel' -notin $serverArgs) {
        $serverArgs += '-admin-panel'
    }
}

# 每次使用当前源码构建，服务端和客户端均编译成功后才关闭现有游戏。
Write-Host '正在编译服务端...'
go build -o $nextServerExe ./cmd/server
if ($LASTEXITCODE -ne 0) { throw '服务端编译失败。' }
Write-Host '正在编译客户端...'
go build -tags x11 -o $nextClientExe ./cmd/client
if ($LASTEXITCODE -ne 0) { throw '客户端编译失败。' }

$runningClients = Get-Process -Name client -ErrorAction SilentlyContinue | Where-Object {
    $_.Path -eq $clientExe -or
        ($_.Path -like '*\go-build*\*' -and (Test-GameExecutable $_.Path 'client'))
}
foreach ($client in $runningClients) {
    if (-not ($client.CloseMainWindow() -and $client.WaitForExit(3000))) {
        Stop-Process -InputObject $client -Force
        Wait-Process -InputObject $client -Timeout 5
    }
}
foreach ($server in $runningServers) {
    Stop-Process -InputObject $server -Force
    Wait-Process -InputObject $server -Timeout 5
}

Move-Item -LiteralPath $nextServerExe -Destination $serverExe -Force
Move-Item -LiteralPath $nextClientExe -Destination $clientExe -Force

Write-Host "正在启动服务端，等待监听 $serverPort 端口..."
$serverProcess = Start-Process -FilePath $serverExe -ArgumentList $serverArgs -WorkingDirectory $PSScriptRoot -PassThru
$deadline = (Get-Date).AddSeconds(30)
while (-not (Get-NetTCPConnection -LocalPort $serverPort -State Listen -OwningProcess $serverProcess.Id -ErrorAction SilentlyContinue)) {
    if ($serverProcess.HasExited) { throw "服务端已退出，退出码 $($serverProcess.ExitCode)。" }
    if ((Get-Date) -ge $deadline) { throw "服务端未在 30 秒内监听端口 $serverPort，请查看服务端窗口。" }
    Start-Sleep -Milliseconds 300
}

Write-Host '正在启动客户端...'
Start-Process -FilePath $clientExe -WorkingDirectory $PSScriptRoot -ArgumentList @(
    '-data', 'asset/client/Data',
    '-maps', 'asset/client/Map',
    '-server', "localhost:$serverPort"
)
