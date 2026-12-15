# mirgo

用 Go 语言重新实现热血传奇客户端和服务端

目前处在非常早期的开发阶段, 功能很不完善存在大量 bug

讨论 QQ 群: 32309474

## 文档

[项目文档索引](doc/README.md) 汇集客户端界面检查、当前待办、调试说明和技术参考。

## 资源

- Delphi 源码参考: https://github.com/lzxsz/MIR2 (commit 98711dad31567d9a7e272956f6c5a2487000848b)
- 服务端配置文件: https://github.com/cjlaaa/Mir2-GeeM2 (commit 26b2881ae2e8aca0aac0ab58acbfca9c39dbfc9c)
- 客户端美术资源: [热血传奇十周年硬盘版.rar (提取码: ussz)](https://pan.baidu.com/s/1Fo4rnHku8EFRXDUcE-incw?pwd=ussz)

注意, 这个客户端美术资源也是我从网上收集到的, **会包含病毒程序请注意杀毒**. 本项目只使用美术资源部分

新建 asset 目录, 把 客户端美术资源 下载解压, 重命名为 client, 客户端美术资源解压放入 `asset/client/`; 下载 服务端配置文件 重命名为 server 放入 `asset/server/`

目录结构

```
mirgo
  ├── asset
  │     ├── client          # 客户端美术资源
  │     └── server          # 服务端配置文件
  └── ...
```

## 编译运行

依赖 Go 1.26 + CGO（C 编译器）:

```bash
# Linux (Debian/Ubuntu) 安装系统依赖
sudo apt install gcc g++ pkg-config libasound2-dev libgl1-mesa-dev xorg-dev
# Windows 安装 MinGW-w64 后启用 CGO
$env:CGO_ENABLED=1
```

```bash
go mod tidy && go mod vendor
```

### 1. 准备服务端配置

服务端读取 `serverconfig/` 下的 JSONC 配置。首次运行或更新了 `asset/server` 配置后执行转换:

```bash
go run ./cmd/serverconfig -input asset/server -output serverconfig -v
```

如果 `serverconfig/` 已经生成过，可跳过此步。

### 2. 启动服务端

在项目根目录执行（默认监听 `0.0.0.0:7000`）:

```bash
go run ./cmd/server -config serverconfig -maps asset/client/Map
```

- `-config` 配置目录，默认 `serverconfig`
- `-maps` 地图目录，默认 `asset/server/Map`；没有服务端地图资源时可直接用客户端地图 `asset/client/Map`

### 3. 启动客户端

另开一个终端（保持服务端运行）:

```bash
go run ./cmd/client -data asset/client/Data -maps asset/client/Map -server localhost:7000
```

- `-data` 客户端美术资源目录
- `-maps` 客户端地图目录
- `-server` 服务端地址，默认 `localhost:7000`

Linux 下需要 `x11` 构建标签（跳过 Wayland）:

```bash
go run -tags x11 ./cmd/client -data asset/client/Data -maps asset/client/Map -server localhost:7000
```

首次进入登录界面可点击“注册”创建账号，注册后登录、选择服务器、进入游戏。

### 4. 编译可执行文件

```bash
go build -o server.exe ./cmd/server
go build -tags x11 -o client.exe ./cmd/client
go build -tags x11 -o mapviewer.exe ./cmd/mapviewer
go build -tags x11 -o wilviewer.exe ./cmd/wilviewer
```

编译后启动:

```bash
./server.exe -config serverconfig -maps asset/client/Map
./client.exe -data asset/client/Data -maps asset/client/Map -server localhost:7000
```

### 5. 查看器工具

```bash
go run -tags x11 ./cmd/mapviewer ./asset/client/Map/0.map   # 地图查看器
go run -tags x11 ./cmd/wilviewer ./asset/client/Data        # WIL 资源查看器
```

### 6. IDE 中一键启动（F5）

仓库内置 `.vscode/launch.json` 与 `.vscode/tasks.json`：

- 按 **F5**（选择“启动游戏（服务端 + 客户端）”）会先拉起客户端，再以调试模式启动服务端
- `Ctrl+Shift+B` 可运行“启动游戏（不调试）”任务，同时启动服务端与客户端
- 调试配置中还提供“只启动服务端”“只启动客户端”两个单项

客户端会停在登录界面，服务端加载完地图后即可注册/登录。

## 开源协议

MIT
