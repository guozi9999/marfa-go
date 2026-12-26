# 服务端配置化与 Lua 后置脚本指南

本文档说明如何**不改 Go 代码、不重新编译**，通过 `serverconfig/` 配置文件和 `serverconfig/scripts/*.lua` 后置脚本调整爆率、小极品、怪物行为、传送目录、新手初始配置与自定义玩法，并在线热重载生效。

---

## 一、爆率表增强（`serverconfig/monsters/mon_items/*.jsonc`）

原有 `1/N` 格式保持 100% 兼容，同时新增了以下能力：

- **分数 / 百分比概率**：支持 `"3/100"`、`"25%"`、`"0.5%"`、`"1"`。
- **数量 / 金币区间**：支持 `minCount` + `maxCount`。
- **显式倍率控制**：`scaleWithRate` 为 `true` 时吃全局爆率倍率，`false` 时不吃；省略则沿用默认（仅装备吃倍率）。
- **掉落全服公告**：`broadcast: true`。
- **权重掉落池（`pools`）**：按概率触发后，从候选项中按 `weight` 权重随机抽取 `rolls` 次（例如“Boss 必掉 1 件祖玛装”）。

示例：

```jsonc
{
  "monster": "白野猪",
  "items": [
    { "prob": "50%", "name": "金币", "minCount": 500, "maxCount": 1500 },
    { "prob": "3/100", "name": "祝福油", "count": 1, "scaleWithRate": true, "broadcast": true }
  ],
  "pools": [
    {
      "name": "武器必掉池",
      "prob": "1/5",
      "rolls": 1,
      "scaleWithRate": true,
      "entries": [
        { "name": "裁决之杖", "weight": 2, "broadcast": true },
        { "name": "井中月",   "weight": 10 },
        { "name": "炼狱",     "weight": 30 }
      ]
    }
  ]
}
```

### 小极品配置（`serverconfig/gameplay/loot_bonus.jsonc`，可选）

```jsonc
{
  "enabled": true,
  "chance": 10,      // 1/10 概率出小极品（省略时回退 server.jsonc 的 drop.addValueChance）
  "skillWeight": 1,  // 附加技能权重
  "statWeight": 1    // 附加属性权重
}
```

---

## 二、怪物表扩展（`serverconfig/monsters/monster_db.jsonc`）

在原有怪物字段基础上，新增 5 个可选配置字段：

| 字段 | 说明 |
| :--- | :--- |
| `ai` | 可读 AI 名称，覆盖 `race` 默认行为（如 `"melee"`、`"ranged"`、`"poison"`、`"fireball"`、`"cowking"`、`"summoner"`、`"lightning"`、`"area"` 等） |
| `script` | 绑定专属 Lua AI 函数名（如 `"boss_flame_ai"`），无需写 Go 代码即可定制 Boss 阶段机制 |
| `dropMultiplier` | 单怪独立爆率倍率（例如 Boss 设为 `2` 或 `3`） |
| `announceSpawn` | 刷出时全服公告（填 `"true"` 用默认文案，或用模板支持 `{name}`、`{map}`、`{x}`、`{y}`） |
| `announceKill` | 击杀时全服公告（支持 `{killer}`、`{name}`、`{map}`） |

示例：

```jsonc
{
  "name": "烈焰白野猪",
  "race": 81,
  "raceImg": 50,
  "appr": 190,
  "lvl": 45,
  "hp": 5000,
  "exp": 3000,
  "dc": 30,
  "dcMax": 55,
  "ai": "fireball",
  "script": "boss_flame_ai",
  "dropMultiplier": 2,
  "announceSpawn": "[世界BOSS] {name} 已降临在 {map}({x},{y})！",
  "announceKill": "[全服播报] 勇士 {killer} 终结了 {name}！"
}
```

---

## 三、传送员与新手配置

1. **传送员配置（`serverconfig/gameplay/teleports.jsonc`，可选）**：可覆盖 `standardFee`、`deepDungeonFee`、`towns`、`regions`、`presets`、`deepDungeons`、`deepDungeonTitles`、`noDirectMaps`、`dungeonGroups`、`extraTitles`；文件不存在时沿用内置默认配置。
   - `regions` 定义分组顺序、标题、兜底强度阈值与统一收费；`presets` 以 `{分组key: [地图编号...]}` 指定每张地图归属分组和组内展示顺序（由浅到深），新增地图直接写进这里即可，无需改代码。
   - `deepDungeons` 为有序数组 `[{ "id": "d003", "title": "兽人古墓三层" }]`，决定 BOSS 顶层直达的名称和展示顺序；`extraTitles` 为 `{地图编号: 显示名}`，补充地图中文名。
   - `towns` 为城镇传送站点，`noDirectMaps` 为不提供直达的地图，`dungeonGroups` 为多层地图的首层/顶层/中间层划分（`first`/`top`/`inner`）。
   - 配置目录中的 `serverconfig/gameplay/teleports.jsonc` 已提供与内置默认一致的完整示例，修改后可在 GM 后台执行 `/teleports` 重载或重启服务端生效。
2. **新手初始配置（`serverconfig/server.jsonc` 的 `player` 段，可选）**：
   ```jsonc
   "player": {
     "startingGold": 100000,
     "startingItems": ["金创药(小量)", "魔法药(小量)", "乌木剑", "盟重回城石"]
   }
   ```

---

## 四、Lua 后置脚本引擎（`serverconfig/scripts/*.lua`）

服务端启动时会自动按文件名顺序加载 `serverconfig/scripts/*.lua`。脚本运行在纯 Go 沙箱（`gopher-lua`）中：
- 已屏蔽 `io`/`os`/`dofile`/`loadfile`，防止脚本逃逸；
- 单次钩子调用带 50ms 超时保护，死循环不会卡死服务端；
- 热重载采用**原子替换**：新脚本语法报错时自动保留旧脚本继续运行。

### 支持的 6 个玩法钩子

既可以直接定义全局函数（`function on_monster_drop(...)`），也可以用 `on("monster_drop", function(...) ... end)` 在多个文件中叠加注册：

| 事件名 | 全局函数名 | 参数与返回值 |
| :--- | :--- | :--- |
| `monster_drop` | `on_monster_drop` | `(player, monster, ctx)` — 修改/追加/清空掉落、权重池、保底与公告 |
| `monster_kill` | `on_monster_kill` | `(player, monster, base_exp)` -> 返回新 `exp`（可选） |
| `use_item` | `on_use_item` | `(player, item)` -> 返回 `true` 消费并接管；返回 `"keep"` 生效但不扣物品；返回 `false`/`nil` 走默认逻辑 |
| `player_levelup` | `on_player_levelup` | `(player, old_level, new_level)` |
| `player_login` | `on_player_login` | `(player)` |
| `monster_ai` | `on_monster_ai`（及 `monster.script` 指定函数） | `(monster, target, dist, now)` -> 返回 `true` 跳过内置 AI；返回 `false`/`nil` 叠加执行内置 AI |

### 常用内置 API

- `world`：`world.broadcast(text)`、`world.log(text)`、`world.online_count()`、`world.rand(min, max)`、`world.get_rates()`、`world.spawn_monster(map, x, y, name)`、`world.get_var(k)`、`world.set_var(k, v)`、`world.inc_var(k [, delta])`
- `player`：字段 `id/name/level/job/gender/map/x/y/gold/hp/max_hp/mp/max_mp/pk_point`；方法 `msg/sys_msg/green_msg`、`give_item(name, count)`、`take_item(name, count)`、`has_item(name, count)`、`add_gold(n)`、`add_exp(n)`、`teleport(map, x, y)`、`teleport_random()`、`summon_pet(name, rank)`、`upgrade_pets(rank)`、`get_var/set_var`
- `monster`：字段 `id/name/race/level/map/x/y/hp/max_hp/hp_percent/exp/is_pet/script`；方法 `heal(n)`、`set_speed(walkMs, atkMs)`、`spawn_minion(name, count)`、`get_var/set_var`
- `ctx`（掉落上下文）：`ctx:add_item(name [, count [, broadcast]])`、`ctx:add_gold(amount [, broadcast])`、`ctx:add_pool(entries [, rolls])`、`ctx:remove_item(name)`、`ctx:clear()`、`ctx:has_item(name)`、`ctx:items()`

### 示例脚本（`serverconfig/scripts/01_gameplay.lua`）

```lua
-- 1. Boss 保底 + 首杀播报
on("monster_drop", function(player, monster, ctx)
  if monster.name == "白野猪" then
    local n = world.inc_var("boar_pity", 1)
    if n >= 10 then
      world.set_var("boar_pity", 0)
      ctx:add_pool({
        { item = "裁决之杖", weight = 5, broadcast = true },
        { item = "井中月",   weight = 20, broadcast = true },
      }, 1)
    end
  end
end)

-- 2. 自定义礼包 / 召唤卷（新增物品不用改 Go 代码）
on("use_item", function(player, item)
  if item.name == "新手大礼包" then
    player:add_gold(50000)
    player:give_item("祝福油", 2)
    player:green_msg("开启新手大礼包，获得 50000 金币与 2 瓶祝福油！")
    return true
  end
  return false
end)

-- 3. Boss 半血狂暴 + 召唤小怪（在 monster_db.jsonc 配 "script": "boss_flame_ai"）
function boss_flame_ai(monster, target, dist, now)
  if monster.hp_percent <= 50 and monster:get_var("phase2") == nil then
    monster:set_var("phase2", "1")
    monster:set_speed(500, 600)
    monster:spawn_minion("黑野猪", 3)
    world.broadcast("【" .. monster.name .. "】进入狂暴状态，召唤了护卫！")
  end
  return false -- 继续执行内置 AI 追击/攻击
end
```

---

## 五、网页可视化编辑与不停服热重载

### 启动 GM 网页后台

无需安装 Node.js 或手动构建前端（`cmd/gmserver/webdist/` 已内嵌到 Go 程序中），任选一种方式即可启动：

- **Windows 单独启动（推荐）**：双击仓库根目录的 `start-gm.bat`，就绪后自动打开 `http://127.0.0.1:7071`。
- **Windows 一键全启**：双击 `start-game.bat`（或在 VS Code 按 F5），同时启动服务端、GM 面板与客户端。
- **命令行启动（全平台）**：
  ```bash
  go run ./cmd/gmserver -config serverconfig
  ```
  常用参数：`-addr 127.0.0.1:7071`（面板地址）、`-control http://127.0.0.1:7072`（游戏服控制地址）。

登录时直接使用在客户端注册过的游戏账号和密码；本机控制令牌 `serverconfig/guards/admin_control.jsonc` 会自动生成。仅在修改 `cmd/gmserver/web/` 前端源码后才需要传入 `-RebuildWeb`（如 `start-gm.bat -RebuildWeb`）或在 `cmd/gmserver/web` 执行 `pnpm build`。

### 可视化编辑与热重载入口

所有上述配置与 Lua 脚本均可在 **GM 网页后台**（`http://127.0.0.1:7071`）中直接编辑，保存时自动写入磁盘并热重载到在线游戏服务端：

- **爆率与小极品**：`/drops`（单怪爆率项、权重掉落池 `pools`、小极品规则 `loot_bonus.jsonc`）
- **怪物配置**：`/monsters`（基础数值、`ai` 覆盖、专属 `script`、单怪爆率倍率、刷新/击杀公告，支持一键复制造精英/Boss）
- **玩法倍率 / 刷怪点**：`/gameplay`、`/spawns`
- **传送员配置**：`/teleports`（费用、城镇、区域分档、BOSS 顶层名称，支持一键恢复默认）
- **Lua 后置脚本**：`/scripts`（在线编辑、常用模板、Ctrl+S 保存热重载、语法报错实时反馈且保留旧虚拟机）

除网页编辑保存自动生效外，若手动修改了本地文件，也可以通过以下方式触发热重载：

1. **GM 网页后台首页**（`/`）：底部「配置与 Lua 脚本热重载」栏点击「重载全部 / 重载爆率 / 重载怪物 / 重载物品 / 重载传送 / 重载 Lua 脚本」。
2. **游戏内 GM 命令**：`@ReloadScripts`（仅重载 Lua 脚本）、`@ReloadAll`（全量重载）。
3. **本机控制 API**：`POST http://127.0.0.1:7072/api/reload/{drops|monsters|items|teleports|scripts|all}`（需带 `X-Admin-Token` 请求头）。
