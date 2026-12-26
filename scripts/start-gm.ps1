# 单独启动或重启本地 GM 管理面板，并默认在浏览器打开。
param(
    [string]$Config = 'serverconfig',
    [int]$Port = 7071,
    [string]$Control = 'http://127.0.0.1:7072',
    [switch]$RebuildWeb,
    [switch]$NoBrowser
)

$ErrorActionPreference = 'Stop'
$RepoRoot = Split-Path -Parent $PSScriptRoot
Set-Location -LiteralPath $RepoRoot

$gmServerExe = Join-Path $RepoRoot 'gmserver.exe'
$nextGmServerExe = Join-Path $RepoRoot 'gmserver.next.exe'
$configFile = Join-Path $Config 'server.jsonc'

if (-not (Test-Path -LiteralPath $configFile)) {
    throw "缺少配置文件：$configFile。请先运行：go run ./dev-tool/serverconfig -input asset/server -output serverconfig"
}

function Test-GMExecutable($path) {
    $go = Get-Command go.exe -ErrorAction SilentlyContinue
    if (-not $path -or -not $go) { return $false }
    $ErrorActionPreference = 'Continue'
    $buildInfo = & $go.Source version -m $path 2>$null
    return [bool]($buildInfo -match '^\s*path\s+github\.com/(guozi9999/marfago|pyq0109/mirgo)/cmd/gmserver\s*$')
}

$runningByPort = @(
    Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue |
        Select-Object -ExpandProperty OwningProcess -Unique |
        ForEach-Object { Get-Process -Id $_ -ErrorAction SilentlyContinue } |
        Where-Object { $_ }
)
foreach ($proc in $runningByPort) {
    if ($proc.Path -ne $gmServerExe -and -not (Test-GMExecutable $proc.Path)) {
        throw "端口 $Port 已被其他程序占用（PID $($proc.Id)），可通过 -Port 指定其他端口。"
    }
}

# 默认直接使用仓库内嵌的预构建前端（cmd/gmserver/webdist），无需 Node.js / pnpm。
$gmWebDir = Join-Path $RepoRoot 'cmd/gmserver/web'
$gmWebIndex = Join-Path $RepoRoot 'cmd/gmserver/webdist/index.html'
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

Write-Host '正在编译 GM 服务...'
go build -o $nextGmServerExe ./cmd/gmserver
if ($LASTEXITCODE -ne 0) { throw 'GM 服务编译失败。' }

$runningGmServers = @(
    Get-Process -Name gmserver -ErrorAction SilentlyContinue | Where-Object {
        $_.Path -eq $gmServerExe -or
            ($_.Path -like '*\go-build*\*' -and (Test-GMExecutable $_.Path))
    }
    $runningByPort
) | Sort-Object Id -Unique
foreach ($gmServer in $runningGmServers) {
    Stop-Process -InputObject $gmServer -Force -ErrorAction SilentlyContinue
    Wait-Process -InputObject $gmServer -Timeout 5 -ErrorAction SilentlyContinue
}

Move-Item -LiteralPath $nextGmServerExe -Destination $gmServerExe -Force

$url = "http://127.0.0.1:$Port"
Write-Host "正在启动 GM 服务（$url）..."
$gmProcess = Start-Process -FilePath $gmServerExe -WorkingDirectory $RepoRoot -PassThru -ArgumentList @(
    '-config', $Config,
    '-addr', "127.0.0.1:$Port",
    '-control', $Control
)

$deadline = (Get-Date).AddSeconds(15)
while (-not (Get-NetTCPConnection -LocalPort $Port -State Listen -OwningProcess $gmProcess.Id -ErrorAction SilentlyContinue)) {
    if ($gmProcess.HasExited) { throw "GM 服务已退出，退出码 $($gmProcess.ExitCode)。" }
    if ((Get-Date) -ge $deadline) { throw "GM 服务未在 15 秒内监听端口 $Port，请查看 GM 服务窗口。" }
    Start-Sleep -Milliseconds 300
}

Write-Host "GM 管理面板已就绪：$url（使用客户端注册的游戏账号和密码登录）"
if (-not $NoBrowser) {
    Start-Process $url | Out-Null
}
