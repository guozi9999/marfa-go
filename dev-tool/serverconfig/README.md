# serverconfig — 服务端配置转换工具

将 GEE / Delphi 服务端原始配置转换为 MarfaGo 服务端读取的 JSONC 配置目录（默认 `serverconfig/`）。

## 用法

```bash
go run ./dev-tool/serverconfig -input asset/server -output serverconfig -v
```

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-input` | `asset/server` | 原始服务端配置目录 |
| `-output` | `serverconfig` | JSONC 输出目录 |
| `-v` | `false` | 输出每个生成的文件 |

首次运行或更新原始配置后执行；已有可用的 `serverconfig/` 时可跳过。

## 输入与输出

- `!setup.txt`、`Command.ini`、`系统插件.ini`、`Exps.ini`、`String.ini`、`GlobalVal.ini` → `server.jsonc`、`exp_table.jsonc`、`strings.jsonc`、`global_vars.jsonc`
- `数据库/GEEM2.db` → `items/std_items.jsonc`、`monsters/monster_db.jsonc`、`magic/magic_db.jsonc`
- `Envir/mapinfo.txt`、`MiniMap.txt`、`StartPoint.txt` → `maps/` 下的 `map_info.jsonc`、`map_routes.jsonc`、`mini_map.jsonc`、`start_points.jsonc`
- `Envir/` 下的物品/怪物列表、`MonItems/`、`mongen.txt` → `items/`、`monsters/`
- `Envir/Npcs.txt`、`merchant.txt`、`Npc_def/`、`market_def/` → `npcs/`
- `Envir/GuardList.txt`、`AdminList.txt`、`Castle/0/SabukW.txt`、`Notice/Notice.txt`、`WordFilter.txt` → `guards/`、`castle/`、`notice/`、`WordFilter.txt`

输出均为带中文注释的 JSONC；源文件按 GBK 读取并转 UTF-8；字段含义见生成文件头部注释。

## 掉落过滤

转换时会按当前物品表自动过滤掉落：物品存在则保留，不存在则跳过；后续导入新装备后重新运行转换即可自动生效，无需修改转换器代码。

## 依赖与测试

- `GEEM2.db` 使用 `github.com/mattn/go-sqlite3`，需启用 CGO 并安装 C 编译器。
- 测试：`go test ./dev-tool/serverconfig -count=1`
- 字段说明见 [技术参考.md](../../doc/技术/技术参考.md) 10.3 节；扩展玩法与热重载见 [服务端配置与 Lua 脚本指南](../../doc/开发/服务端配置与Lua脚本指南.md)。
