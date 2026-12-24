# serverconfig — 服务端配置转换工具

将 GEE / Delphi 服务端的原始配置目录（`!setup.txt`、`Envir/`、`数据库/GEEM2.db` 等）转换为 MarfaGo 服务端读取的 JSONC 配置目录（默认 `serverconfig/`）。

## 用法

在仓库根目录执行：

```bash
go run ./dev-tool/serverconfig -input asset/server -output serverconfig -v
```

参数：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-input` | `asset/server` | 原始服务端配置目录（GEE 服务端配置结构） |
| `-output` | `serverconfig` | JSONC 输出目录 |
| `-v` | `false` | 输出每个生成的文件 |

首次运行或更新原始配置后执行；已有可用的 `serverconfig/` 时可跳过。

## 输入目录要求

`-input` 目录需包含：

- `!setup.txt`、`Command.ini`、`系统插件.ini` → `server.jsonc`
- `Exps.ini` → `exp_table.jsonc`
- `String.ini` → `strings.jsonc`
- `GlobalVal.ini` → `global_vars.jsonc`
- `数据库/GEEM2.db`（SQLite，`StdItems` / `Monster` / `Magic` 表）→ `items/std_items.jsonc`、`monsters/monster_db.jsonc`、`magic/magic_db.jsonc`
- `Envir/mapinfo.txt`、`MiniMap.txt`、`StartPoint.txt` → `maps/` 下的 `map_info.jsonc`、`map_routes.jsonc`、`mini_map.jsonc`、`start_points.jsonc`（不再复制 `Map/*.map`，服务端用 `-maps` 指向地图目录）
- `Envir/` 下的物品与怪物列表、`MonItems/`、`mongen.txt` → `items/`、`monsters/`（不再复制 `SmartMonster/`、`MonUseItems/`，服务端不读取）
- `Envir/Npcs.txt`、`merchant.txt`、`Npc_def/`、`market_def/` → `npcs/`（脚本只平铺复制根目录文件，跳过子目录；不复制 `MapQuest_def/`）
- `Envir/GuardList.txt`、`AdminList.txt`、`Castle/0/SabukW.txt`、`Notice/Notice.txt` → `guards/`、`castle/`、`notice/`（不再复制 `CustomMagic/`）
- `Envir/WordFilter.txt` 存在时复制为 `WordFilter.txt`

`mon_gen_supplement.json` 和 `mon_item_supplement.json` 通过 `go:embed` 编入，用于补充 `mongen.txt` 与 `MonItems/` 未覆盖的刷怪和掉落。

## 输出说明

- 全部输出为带中文注释的 JSONC；`server.jsonc` 与 `cmd/server/config.go` 的配置结构对齐，原版配置中没有的 Go 专属参数按服务端默认值写入。
- 源文件按 GBK 读取后转 UTF-8，NPC 脚本保持原格式。
- 各字段含义见生成文件头部注释及 [doc/技术/技术参考.md](../../doc/技术/技术参考.md) 的 10.3 节。
- 转换完成后，可在 `serverconfig/gameplay/`（`loot_bonus.jsonc`、`teleports.jsonc`）和 `serverconfig/scripts/*.lua` 中补充扩展玩法配置与 Lua 后置脚本，并通过 GM 面板或 `@ReloadAll` 热重载，详见 [服务端配置与 Lua 脚本指南](../../doc/开发/服务端配置与Lua脚本指南.md)。

## 依赖与测试

- 读取 `GEEM2.db` 使用 `github.com/mattn/go-sqlite3`，需要启用 CGO 并安装 C 编译器（见仓库根目录 README 的环境说明）。
- 测试：`go test ./dev-tool/serverconfig -count=1`
