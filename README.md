# MarfaGo（玛法重铸）

MarfaGo 使用 Go 重新实现《热血传奇》（MIR2）的客户端和服务端，并提供地图查看器、WIL 图像资源查看器和服务端配置转换工具。项目仍处于开发阶段，部分游戏功能尚未完善。

更多调试说明和技术参考见[项目文档索引](doc/README.md)。

## 项目来源

本项目 fork 自 [pyq0109/mirgo](https://github.com/pyq0109/mirgo)，并在此基础上继续开发和修改。

- 原项目地址：<https://github.com/pyq0109/mirgo>
- 本项目仅是基于原项目的学习与衍生版本，原作者不对本仓库中的后续修改负责。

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

> **安全提醒**：上述第三方资源（客户端硬盘版、服务端配置、参考源码）可能存在病毒或恶意程序，请自行甄别来源并做好安全防护，由此产生的风险由使用者自行承担。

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

## GM 服务

独立 GM 服务（`cmd/gmserver`）提供网页管理面板，默认监听 `http://127.0.0.1:7071`，通过 `serverconfig/guards/admin_control.jsonc` 中的本机令牌调用游戏服的 `127.0.0.1:7072` 控制接口。登录只需填写游戏账号和密码（例如测试账号 `123456` / `123456`）。

登录后可在 GM 面板中执行在线角色操作，以及配置玩法倍率和怪物刷新；游戏服运行中保存配置会立即生效，未运行时会先写入配置并在下次启动时读取。

## 编译与调试

以下命令使用 Windows 可执行文件名。Linux 下可去掉文件名末尾的 `.exe`。

```bash
go build -o server.exe ./cmd/server
go build -o gmserver.exe ./cmd/gmserver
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

## 免责声明

1. 本项目仅供学习、技术研究和个人交流使用，不得用于任何商业运营、盈利活动或非法用途。
2. 本项目与《热血传奇》的版权方、运营方及其他相关权利人无任何关联，也未获得其授权或认可。
3. 游戏中涉及的客户端资源、地图、美术素材、商标、原始服务端配置及参考源码等，其版权归各自权利人所有。本仓库不提供也不分发上述资源文件，使用前请自行确认合法来源与使用权限。
4. 请勿使用本项目搭建公开或商业私服、从事侵权、赌博或其他违反法律法规和公序良俗的活动。
5. 使用本项目产生的任何直接或间接后果及法律风险，均由使用者自行承担；项目作者和贡献者不承担任何责任。
6. 如相关权利方认为本仓库内容侵犯其合法权益，请通过项目 Issue 联系，我们将及时处理。

如不同意上述声明，请立即停止使用并删除本项目相关内容。

## 开源协议

MarfaGo 继承原项目 [pyq0109/mirgo](https://github.com/pyq0109/mirgo) 的 MIT 开源协议。
