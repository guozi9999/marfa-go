# 启动本地服务端、GM 面板和客户端，已有游戏进程时先关闭再启动。
param(
    [switch]$RebuildWeb
)

$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot

$serverPort = 7000
$gmPort = 7071
$serverExe = Join-Path $PSScriptRoot 'server.exe'
$nextServerExe = Join-Path $PSScriptRoot 'server.next.exe'
$gmServerExe = Join-Path $PSScriptRoot 'gmserver.exe'
$nextGmServerExe = Join-Path $PSScriptRoot 'gmserver.next.exe'
$clientExe = Join-Path $PSScriptRoot 'client.exe'
$nextClientExe = Join-Path $PSScriptRoot 'client.next.exe'
$serverArgs = @('-config', 'serverconfig', '-maps', 'asset/client/Map')
$gmServerArgs = @('-config', 'serverconfig', '-addr', "127.0.0.1:$gmPort")

foreach ($path in 'serverconfig/server.jsonc', 'asset/client/Data', 'asset/client/Map') {
    if (-not (Test-Path -LiteralPath $path)) {
        throw "缺少启动所需的文件或目录：$path（若缺少 serverconfig，请先运行 go run ./dev-tool/serverconfig -input asset/server -output serverconfig）"
    }
}

# 通过 Go 构建信息识别从临时目录或其他路径启动的游戏进程。
function Test-GameExecutable($path, $component) {
    $go = Get-Command go.exe -ErrorAction SilentlyContinue
    if (-not $path -or -not $go) { return $false }
    $ErrorActionPreference = 'Continue'
    $buildInfo = & $go.Source version -m $path 2>$null
    return [bool]($buildInfo -match "^\s*path\s+github\.com/(guozi9999/marfago|pyq0109/mirgo)/cmd/$component\s*$")
}

$runningServers = @(
    Get-NetTCPConnection -LocalPort $serverPort -State Listen -ErrorAction SilentlyContinue |
        Select-Object -ExpandProperty OwningProcess -Unique |
        ForEach-Object { Get-Process -Id $_ -ErrorAction SilentlyContinue } |
        Where-Object { $_ }
)
foreach ($server in $runningServers) {
    if ($server.Path -ne $serverExe -and -not (Test-GameExecutable $server.Path 'server')) {
        throw "端口 $serverPort 已被其他程序占用（PID $($server.Id)）。"
    }
}

$runningGmByPort = @(
    Get-NetTCPConnection -LocalPort $gmPort -State Listen -ErrorAction SilentlyContinue |
        Select-Object -ExpandProperty OwningProcess -Unique |
        ForEach-Object { Get-Process -Id $_ -ErrorAction SilentlyContinue } |
        Where-Object { $_ }
)
foreach ($gm in $runningGmByPort) {
    if ($gm.Path -ne $gmServerExe -and -not (Test-GameExecutable $gm.Path 'gmserver')) {
        throw "GM 面板端口 $gmPort 已被其他程序占用（PID $($gm.Id)）。"
    }
}

# 仓库已内嵌预构建的 cmd/gmserver/webdist，默认无需 Node.js / pnpm；
# 仅在产物缺失或显式传入 -RebuildWeb 时构建前端。
$gmWebDir = Join-Path $PSScriptRoot 'cmd/gmserver/web'
$gmWebIndex = Join-Path $PSScriptRoot 'cmd/gmserver/webdist/index.html'
if ($RebuildWeb -or -not (Test-Path -LiteralPath $gmWebIndex)) {
    if (-not (Get-Command pnpm -ErrorAction SilentlyContinue)) {
        throw '需要构建 GM 前端但未检测到 pnpm，请安装 Node.js 与 pnpm 后重试。'
    }
    Write-Host '正在构建 GM 管理后台前端...'
    Push-Location -LiteralPath $gmWebDir
    try {
        if (-not (Test-Path -LiteralPath 'node_modules')) {
            pnpm install --frozen-lockfile
            if ($LASTEXITCODE -ne 0) { throw 'GM 管理后台前端依赖安装失败。' }
        }
        pnpm build
        if ($LASTEXITCODE -ne 0) { throw 'GM 管理后台前端构建失败。' }
    } finally {
        Pop-Location
    }
}
Write-Host '正在编译服务端...'
go build -o $nextServerExe ./cmd/server
if ($LASTEXITCODE -ne 0) { throw '服务端编译失败。' }
Write-Host '正在编译 GM 服务...'
go build -o $nextGmServerExe ./cmd/gmserver
if ($LASTEXITCODE -ne 0) { throw 'GM 服务编译失败。' }
Write-Host '正在编译客户端...'
go build -tags x11 -o $nextClientExe ./cmd/client
if ($LASTEXITCODE -ne 0) { throw '客户端编译失败。' }

$runningGmServers = @(
    Get-Process -Name gmserver -ErrorAction SilentlyContinue | Where-Object {
        $_.Path -eq $gmServerExe -or
            ($_.Path -like '*\go-build*\*' -and (Test-GameExecutable $_.Path 'gmserver'))
    }
    $runningGmByPort
) | Sort-Object Id -Unique
$runningClients = Get-Process -Name client -ErrorAction SilentlyContinue | Where-Object {
    $_.Path -eq $clientExe -or
        ($_.Path -like '*\go-build*\*' -and (Test-GameExecutable $_.Path 'client'))
}
foreach ($gmServer in $runningGmServers) {
    Stop-Process -InputObject $gmServer -Force -ErrorAction SilentlyContinue
    Wait-Process -InputObject $gmServer -Timeout 5 -ErrorAction SilentlyContinue
}
foreach ($client in $runningClients) {
    if (-not ($client.CloseMainWindow() -and $client.WaitForExit(3000))) {
        Stop-Process -InputObject $client -Force -ErrorAction SilentlyContinue
        Wait-Process -InputObject $client -Timeout 5 -ErrorAction SilentlyContinue
    }
}
foreach ($server in $runningServers) {
    Stop-Process -InputObject $server -Force -ErrorAction SilentlyContinue
    Wait-Process -InputObject $server -Timeout 5 -ErrorAction SilentlyContinue
}

Move-Item -LiteralPath $nextServerExe -Destination $serverExe -Force
Move-Item -LiteralPath $nextGmServerExe -Destination $gmServerExe -Force
Move-Item -LiteralPath $nextClientExe -Destination $clientExe -Force

Write-Host "正在启动服务端，等待监听 $serverPort 端口..."
$serverProcess = Start-Process -FilePath $serverExe -ArgumentList $serverArgs -WorkingDirectory $PSScriptRoot -PassThru
$deadline = (Get-Date).AddSeconds(30)
while (-not (Get-NetTCPConnection -LocalPort $serverPort -State Listen -OwningProcess $serverProcess.Id -ErrorAction SilentlyContinue)) {
    if ($serverProcess.HasExited) { throw "服务端已退出，退出码 $($serverProcess.ExitCode)。" }
    if ((Get-Date) -ge $deadline) { throw "服务端未在 30 秒内监听端口 $serverPort，请查看服务端窗口。" }
    Start-Sleep -Milliseconds 300
}

Write-Host "正在启动 GM 服务，等待监听 $gmPort 端口..."
$gmProcess = Start-Process -FilePath $gmServerExe -ArgumentList $gmServerArgs -WorkingDirectory $PSScriptRoot -PassThru
$gmDeadline = (Get-Date).AddSeconds(15)
while (-not (Get-NetTCPConnection -LocalPort $gmPort -State Listen -OwningProcess $gmProcess.Id -ErrorAction SilentlyContinue)) {
    if ($gmProcess.HasExited) { throw "GM 服务已退出，退出码 $($gmProcess.ExitCode)。" }
    if ((Get-Date) -ge $gmDeadline) { throw "GM 服务未在 15 秒内监听端口 $gmPort，请查看 GM 服务窗口。" }
    Start-Sleep -Milliseconds 300
}
Write-Host "GM 管理面板已就绪：http://127.0.0.1:$gmPort"

Write-Host '正在启动客户端...'
Start-Process -FilePath $clientExe -WorkingDirectory $PSScriptRoot -ArgumentList @(
    '-data', 'asset/client/Data',
    '-maps', 'asset/client/Map',
    '-server', "localhost:$serverPort"
)
