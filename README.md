# MarfaGo（玛法重铸）

[![GitHub stars](https://img.shields.io/github/stars/guozi9999/marfago?style=social)](https://github.com/guozi9999/marfago)
[![GitHub forks](https://img.shields.io/github/forks/guozi9999/marfago?style=social)](https://github.com/guozi9999/marfago/fork)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](#开源协议)
[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue)](https://go.dev/)

**GitHub 仓库：<https://github.com/guozi9999/marfago>** — 欢迎 Star、Fork、提交 Issue 或 PR。

MarfaGo 使用 Go 语言重新实现经典 2D MMORPG（MIR2 协议）的客户端与服务端，并提供地图查看器、WIL 图像资源查看器、服务端配置转换工具和 GM 管理面板。项目仍处于开发阶段，部分游戏功能尚未完善。

- 服务端：单端口统一处理登录/选角/游戏消息，覆盖战斗、技能、怪物 AI、掉落、行会、交易、攻城等玩法；支持 JSONC 配置、沙箱化 Lua 后置脚本与不停服热重载
- 客户端：OpenGL 3.3 渲染，三层地图、动画、特效、小地图、光照与完整 UI
- 工具链：`dev-tool/` 下提供配置转换、地图查看器、WIL 资源查看器
- 文档：更多调试说明和技术参考见[项目文档索引](doc/README.md)，配置与 Lua 玩法扩展见[服务端配置与 Lua 脚本指南](doc/开发/服务端配置与Lua脚本指南.md)

> 本项目仅用于学习与技术研究，与《热血传奇》官方及任何权利人无关联，详见[免责声明](#免责声明)。

## 项目来源

本项目基于 [pyq0109/mirgo](https://github.com/pyq0109/mirgo) 的早期代码继续开发和重构，当前维护仓库为 <https://github.com/guozi9999/marfago>。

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
├── client/          # 客户端美术资源（Data/ + Map/）
└── server/          # 原始服务端配置（Envir/ 等）
```

所需资源需自行通过合法渠道获取（本仓库不包含、也不分发这些文件，亦不提供下载链接）：

- **客户端美术资源**：准备与十周年客户端兼容的资源目录，重命名为 `client` 放入 `asset/client/`，其中至少包含 `Data/` 与 `Map/` 两部分；本项目只使用其中的美术资源与地图数据。
- **服务端配置文件**：准备 GEE 引擎格式的服务端配置目录（包含 `Envir/` 等），重命名为 `server` 放入 `asset/server/`。

准备好原始资源后，按下方「本地运行」第 1 步转换生成 `serverconfig/`。

> **资源使用提醒**：上述客户端资源、地图、美术素材及服务端配置等文件，其版权归各自权利人所有。本仓库不包含也不分发这些资源文件，请确保你获取的资源来源合法，仅用于本地学习研究，请勿二次传播、商用或用于搭建公开/商业私服，并请在试用后及时删除。
>
> **安全提醒**：第三方资源（客户端资源、服务端配置、参考源码）可能存在病毒或恶意程序，请自行甄别来源并做好安全防护，由此产生的风险由使用者自行承担。

## 本地运行

以下命令均在仓库根目录执行。

> **Windows 快捷一键启动（推荐）**：
> - 首次准备好 `asset/` 并完成下方第 1 步配置转换后，可直接双击 **`start-game.bat`** 一键编译并启动**服务端 + GM 管理面板 + 客户端**。
> - 若只需单独启动/重启 GM 管理面板，直接双击 **`start-gm.bat`**，就绪后会自动在浏览器打开 `http://127.0.0.1:7071`。
> - GM 管理后台前端已预构建并内嵌到 `cmd/gmserver/webdist/`，**日常启动无需安装 Node.js 或执行 `pnpm`**。

### 1. 转换服务端配置

首次运行或更新原始配置后，将 `asset/server/` 转换为服务端读取的 JSONC 文件。已有可用的 `serverconfig/` 时可跳过此步。

```bash
go run ./dev-tool/serverconfig -input asset/server -output serverconfig -v
```

### 2. 启动服务端

服务端默认监听 TCP 7000 端口（同时在本机 `127.0.0.1:7072` 提供 GM 控制接口）。下面的命令使用客户端地图。如果已准备服务端地图，可将 `-maps` 指向 `asset/server/Map`。

```bash
go run ./cmd/server -config serverconfig -maps asset/client/Map
```

### 3. 启动客户端

客户端默认使用 **1024×768** 逻辑分辨率。在 1024×768 窗口、地图缩放 100% 下，每格为 48×32 像素。可按 **F12 → 视距 → 还原 100%** 恢复地图缩放。**Alt+Enter** 循环切换窗口大小，地图视野保持不变。桌面工作区不足时，窗口会按 4:3 缩小。

另开一个终端执行以下命令。Linux 下可使用 `x11` 构建标签。

```bash
go run -tags x11 ./cmd/client -data asset/client/Data -maps asset/client/Map -server localhost:7000
```

首次进入客户端可在登录界面注册账号，随后登录、选择服务器和角色进入游戏。

### 4. 启动 GM 管理面板（可选）

另开一个终端执行以下命令（Windows 也可直接双击 `start-gm.bat`）：

```bash
go run ./cmd/gmserver -config serverconfig
```

启动后访问 `http://127.0.0.1:7071`，使用客户端注册过的游戏账号和密码登录即可。本机控制令牌 `serverconfig/guards/admin_control.jsonc` 会自动生成，无需手动配置；游戏服未运行时也可先单独启动 GM 面板修改配置。

## GM 服务与配置热重载

独立 GM 服务（`cmd/gmserver`）提供网页管理面板，默认监听 `http://127.0.0.1:7071`，通过自动生成的 `serverconfig/guards/admin_control.jsonc` 本机令牌调用游戏服 `127.0.0.1:7072` 控制接口。

- **一键启动（Windows）**：双击 `start-gm.bat` 单独启动并自动打开浏览器；双击 `start-game.bat` 会同时启动服务端、GM 面板与客户端
- **命令行启动（全平台）**：`go run ./cmd/gmserver -config serverconfig`（可选参数：`-addr 127.0.0.1:7071`、`-control http://127.0.0.1:7072`）
- **登录方式**：在客户端先注册一个游戏账号后，直接使用该账号和密码登录 GM 面板即可（例如测试账号 `123456` / `123456`）
- **前端构建说明**：仓库已内嵌编译好的前端产物（`cmd/gmserver/webdist/`），日常运行不需要 Node.js / pnpm；仅在修改 `cmd/gmserver/web/` 前端源码后需要执行 `start-gm.bat -RebuildWeb`（或进入 `cmd/gmserver/web` 执行 `pnpm install && pnpm build`）

登录后可在 GM 网页中直接可视化修改并热生效，无需手动翻改本地文件：

- **GM 在线运营**（`/`）：发放道具/金币、传送、恢复/复活、调整等级与经验、授予技能、强制踢人、全服实时公告、封禁/解封（角色/账号/IP）、沙巴克攻城战与税率控制、敏感词过滤开关及一键全量/分项热重载
- **玩法倍率配置**（`/gameplay`）：刷怪数量倍率、分段经验倍率、全局爆率倍率与角色速度
- **爆率与小极品配置**（`/drops`）：可视化编辑各怪物爆率表（`mon_items/*.jsonc`，支持权重掉落池、全服播报）与小极品规则（`gameplay/loot_bonus.jsonc`，支持 0–100 属性增幅范围、攻/魔/道开关及全职业跨职业技能池与权重）
- **物品与装备配置**（`/items`）：在线搜索、编辑、复制、新增和删除装备/药品/道具（`items/std_items.jsonc`）
- **技能数值配置**（`/magics`）：在线调整各职业技能威力、蓝耗、冷却与学习等级（`magic/magic_db.jsonc`）
- **怪物属性配置**（`/monsters`）：在线搜索、编辑、复制和新增怪物数值、`ai` 覆盖、专属 Lua `script`、单怪爆率倍率与刷新/击杀公告
- **地图刷怪配置**（`/spawns`）：可视化新增刷新点（指定地图、坐标、半径、怪物、数量、间隔）、行内修改刷怪位置与数量、删除刷新点，并支持按地图/怪物批量调整
- **NPC 与商店配置**（`/npcs`）：增删改普通 NPC 与商人 NPC，可视化编辑商店出售道具（`[goods]`）、库存/补货时间、价格倍率、买卖修理仓库等能力开关与对话脚本
- **地图与传送门配置**（`/maps`）：快捷开关地图标志（`SAFE/FIGHT/NORANDOMMOVE/MINE` 等），增删改地图间踩点传送门路线与安全区出生点
- **传送员配置**（`/teleports`）：覆盖标准/BOSS 顶层传送费、城镇站点、区域分档与顶层名称
- **核心参数与公告**（`/server`）：在线编辑新手出生/初始物品、角色上限、武器升级/PK/战斗参数（`server.jsonc`）、升级经验曲线（`exp_table.jsonc`）、登录公告、屏蔽词表与游戏内 GM 权限表
- **Lua 后置脚本编辑器**（`/scripts`）：在线新建、编辑（内置模板与 API 速查）、删除 `scripts/*.lua`，保存后原子热重载并实时反馈脚本报错

游戏服运行中保存配置会立即热生效，未运行时落盘并在下次启动读取；游戏内也可执行 `@ReloadScripts` / `@ReloadAll`。详细写法见[服务端配置与 Lua 脚本指南](doc/开发/服务端配置与Lua脚本指南.md)。

## 编译与调试

以下命令使用 Windows 可执行文件名。Linux 下可去掉文件名末尾的 `.exe`。

```bash
go build -o server.exe ./cmd/server
go build -o gmserver.exe ./cmd/gmserver
go build -tags x11 -o client.exe ./cmd/client
go build -tags x11 -o mapviewer.exe ./dev-tool/mapviewer
go build -tags x11 -o wilviewer.exe ./dev-tool/wilviewer
```

在 VS Code 中，按 **F5** 可选择「启动游戏（服务端 + GM 面板 + 客户端）」或单独调试服务端、GM 面板、客户端。按 **Ctrl+Shift+B** 可运行「启动游戏（不调试）」任务，也可在终端任务中单独运行「启动 GM 面板」。

## 资源查看器

开发工具位于 `dev-tool/`，各工具的说明见其目录下的 `README.md`。

```bash
go run -tags x11 ./dev-tool/mapviewer ./asset/client/Map/0.map
go run -tags x11 ./dev-tool/wilviewer ./asset/client/Data
```

## 反馈与贡献

- 问题反馈 / 功能建议：<https://github.com/guozi9999/marfago/issues>
- 欢迎提交 Pull Request 一起完善项目；如果本项目对你有帮助，欢迎点一个 Star 支持作者。

## 免责声明

1. 本项目仅供学习、技术研究和个人交流使用，不得用于任何商业运营、盈利活动或非法用途。
2. 本项目与《热血传奇》的版权方、运营方及其他相关权利人无任何关联，也未获得其授权或认可。《热血传奇》、MIR2 等名称及相关商标仅用于客观说明协议与资源格式的兼容性，其权利归各自权利人所有。
3. 本仓库仅包含 Go 语言源代码、配置转换工具与文档，不包含也不分发游戏客户端资源、地图、美术素材、原始服务端配置等版权文件。使用者需自行通过合法渠道获取上述文件，并自行承担相应责任，请勿二次传播、商用或用于搭建公开/商业私服。
4. 请勿使用本项目搭建公开或商业私服、从事侵权、赌博或其他违反法律法规和公序良俗的活动。
5. 使用本项目及第三方资源产生的任何直接或间接后果及法律风险，均由使用者自行承担；项目作者和贡献者不承担任何责任。
6. 如相关权利方认为本仓库内容或链接侵犯其合法权益，请通过项目 Issue 联系，我们将及时核实并删除相关内容或链接。

如不同意上述声明，请立即停止使用并删除本项目相关内容。

## 开源协议

MarfaGo 继承原项目 [pyq0109/mirgo](https://github.com/pyq0109/mirgo) 的 MIT 开源协议。
