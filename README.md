# mirgo

mirgo 使用 Go 重新实现《热血传奇》（MIR2）的客户端和服务端，并提供地图查看器、WIL 图像资源查看器和服务端配置转换工具。项目仍处于开发阶段，部分游戏功能尚未完善。

更多调试说明和技术参考见[项目文档索引](doc/README.md)。

## 环境与资源

使用 Go 1.26。编译需要启用 CGO，并安装 C/C++ 编译工具链。Windows 可使用 MinGW-w64，在 PowerShell 中设置 `$env:CGO_ENABLED = "1"`。Debian / Ubuntu 可安装以下依赖。

```bash
sudo apt install gcc g++ pkg-config libasound2-dev libgl1-mesa-dev xorg-dev
```

在仓库根目录准备以下资源目录。

```text
asset/
├── client/
│   ├── Data/    # 客户端美术资源
│   └── Map/     # 客户端地图
└── server/     # 原始服务端配置
```

- 客户端仅需从十周年硬盘版中提取 `Data/` 和 `Map/`，无需运行压缩包内的程序。[热血传奇十周年硬盘版（提取码 ussz）](https://pan.baidu.com/s/1Fo4rnHku8EFRXDUcE-incw?pwd=ussz)
- 将原始服务端配置放入 `asset/server/`。[Mir2-GeeM2 配置来源](https://github.com/cjlaaa/Mir2-GeeM2/tree/26b2881ae2e8aca0aac0ab58acbfca9c39dbfc9c)
- 项目实现参考原版 Delphi 源码。[MIR2 参考源码](https://github.com/lzxsz/MIR2/tree/98711dad31567d9a7e272956f6c5a2487000848b)

## 本地运行

以下命令均在仓库根目录执行。

### 1. 转换服务端配置

首次运行或更新原始配置后，将 `asset/server/` 转换为服务端读取的 JSONC 文件。已有可用的 `serverconfig/` 时可跳过此步。

```bash
go run ./cmd/serverconfig -input asset/server -output serverconfig -v
```

### 2. 启动服务端

服务端默认监听 TCP 7000 端口。下面的命令使用客户端地图。如果已准备服务端地图，可将 `-maps` 指向 `asset/server/Map`。

```bash
go run ./cmd/server -config serverconfig -maps asset/client/Map
```

### 3. 启动客户端

另开一个终端执行以下命令。Linux 下可使用 `x11` 构建标签。

```bash
go run -tags x11 ./cmd/client -data asset/client/Data -maps asset/client/Map -server localhost:7000
```

首次进入客户端可在登录界面注册账号，随后登录、选择服务器和角色进入游戏。

## 假玩家

假玩家随游戏服运行。默认从一级战士开始，在练级区域内寻怪、拾取掉落和更换装备。默认反击攻击自己的玩家，可为指定角色开启主动 PK。战斗、死亡、复活和掉落由游戏服按玩家规则结算。

以 `-admin-panel` 启动游戏服后，可在 GM 面板的「假玩家配置」中新增角色、按等级添加或编辑练级区，以及切换主动 PK。

游戏内命令默认需要 6 级 GM 权限。可在有低级怪的区域使用以下命令。

| 命令 | 功能 |
| --- | --- |
| `@BotAdd 林路客` | 在 GM 身边创建角色，初始练级范围为 24 格 |
| `@BotZone 林路客 8 0 330 280 20` | 从 8 级起在地图 0 的指定坐标附近练级，半径 20 格 |
| `@Bot` / `@Bot 林路客` | 列出假玩家 / 查看指定角色 |
| `@Bot 林路客 pause` / `@Bot 林路客 resume` | 暂停自动行动 / 恢复或重新上线 |
| `@Bot 林路客 offline` | 下线并存档 |
| `@Bot 林路客 pk` / `@Bot 林路客 defend` | 开启主动 PK / 仅反击 |

进度与管理状态存放在角色数据库旁的 `<数据库名>.fakeplayers.json`。在线假玩家会在重启后恢复运行。

## 编译与调试

以下命令使用 Windows 可执行文件名。Linux 下可去掉文件名末尾的 `.exe`。

```bash
go build -o server.exe ./cmd/server
go build -tags x11 -o client.exe ./cmd/client
go build -tags x11 -o mapviewer.exe ./cmd/mapviewer
go build -tags x11 -o wilviewer.exe ./cmd/wilviewer
```

在 VS Code 中，按 **F5** 可选择「启动游戏（服务端 + 客户端）」或单独调试客户端、服务端。按 **Ctrl+Shift+B** 可运行「启动游戏（不调试）」任务。

## 资源查看器

```bash
go run -tags x11 ./cmd/mapviewer ./asset/client/Map/0.map
go run -tags x11 ./cmd/wilviewer ./asset/client/Data
```

## 开源协议

MIT
