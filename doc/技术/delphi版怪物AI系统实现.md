# Delphi 版怪物 AI 系统实现

> 本文档描述参考实现的系统结构与行为。

## 一、架构总览

MIR2 服务端的怪物 AI 系统是**隐式状态机 + 继承多态 + Race 工厂**结构：没有显式的状态枚举，状态由布尔标志和目标指针隐式编码；不同 AI 行为通过类继承和方法覆写实现；怪物类由数据库 `btRace` 字段在刷怪时工厂选择。

```
┌──────────────────────────────────────────────────────────────────────────┐
│  引擎调度层 TUserEngine                                                   │
│    ProcessMonsters      每 tick 轮询所有 Mongen 刷怪器 + 驱动怪物 Run      │
│    AddBaseObject        Race ID → 类工厂（case 语句，58 分支）             │
│    MonInitialize        从 TMonInfo 数据库加载属性                         │
│    RegenMonsters        在刷怪点范围内随机放置新怪物                        │
├──────────────────────────────────────────────────────────────────────────┤
│  对象基类层                                                                │
│    TBaseObject          消息队列、HP/MP、战斗公式、死亡、状态效果           │
│    └── TAnimalObject    视野搜索、目标选取、移动、逃跑、闲逛               │
│         └── TMonster    AI 主循环 Run  、Think 防卡、攻击分发              │
├──────────────────────────────────────────────────────────────────────────┤
│  特化子类层                                                               │
│    TATMonster           近战追击        TSpitSpider      远程喷吐          │
│    TChickenDeer         逃跑            TStickMonster    潜地伏击          │
│    TExplosionSpider     自爆            TDualAxeMonster  远程飞斧          │
│    TRonObject           范围攻击        TElectronicScolpionMon 闪电吸血    │
│    TScultureMonster     石化 ambush     TBeeQueen        召唤蜂群          │
│    TFireMonster         火焰光环        TFireBallMonster 火球术            │
│    TElfMonster          变形            TGuardUnit       城堡守卫          │
│    ... 共 ~40 个类                                                        │
├──────────────────────────────────────────────────────────────────────────┤
│  数据驱动层                                                                │
│    TMonInfo                       怪物属性表（race/hp/dc/ac/speed/hit）   │
│    TMonGenInfo                    刷怪点定义（地图/坐标/范围/数量/间隔）   │
│    g_Config                       全局配置（刷怪速率/视野/毒 tick 等）     │
└──────────────────────────────────────────────────────────────────────────┘
```

### 核心设计原则

1. **隐式状态机**：无 FSM 枚举。怪物状态由 `m_boDeath`（死亡）、`m_boGhost`（销毁中）、`m_boFixedHideMode`（潜地）、`m_boRunAwayMode`（逃跑）、`m_boStoneMode`（石化）等布尔标志和 `m_TargetCret`（目标指针）的有无组合表达。
2. **继承多态**：AI 差异通过覆写 `Run`、`AttackTarget`、`Attack`、`Struck`、`Die` 等虚方法实现，而非 switch/case 行为码。
3. **Race 工厂**：刷怪时由 `TUserEngine.AddBaseObject` 的 `case nMonRace of` 语句选择实例化哪个子类。Race ID 来自怪物数据库 `TMonInfo.btRace`。
4. **引擎驱动**：怪物不自行调度。`TUserEngine.ProcessMonsters`每 tick 遍历所有怪物，按 `m_nRunTime` 间隔调用 `Run`，按 `m_dwSearchTime` 间隔调用 `SearchViewRange`。
5. **时间片预算**：刷怪有 `g_dwZenLimit` 时间预算防止单 tick 卡顿；怪物处理按 round-robin 轮询刷怪器列表。

---

## 二、AI 相关字段与数据结构

### 2.1 TBaseObject 字段

| 字段 | 类型 | 用途 |
| ------ | ------ | ------ |
| `m_nViewRange` | Integer | 视野/搜索半径（格数） |
| `m_btRaceServer` | Byte | Race 类型常量（决定阵营判定） |
| `m_btHitPoint` | Byte | 命中值（攻击方） |
| `m_btSpeedPoint` | Byte | 闪避值（防御方） |
| `m_btLifeAttrib` | Byte | 生命属性（LA_UNDEAD = 不死系） |
| `m_btCoolEye` | Byte | 反隐概率（0-100） |
| `m_Master` | TBaseObject | 主人指针（召唤/驯服关系） |
| `m_boAnimal` | Boolean | 动物标志（掉肉） |
| `m_boFixedHideMode` | Boolean | 永久隐藏（潜地状态） |
| `m_boStickMode` | Boolean | 固定模式（不可移动） |
| `m_boNoAttackMode` | Boolean | 被动模式（不主动攻击） |
| `m_boCrazyMode` | Boolean | 疯狂模式（攻击一切） |
| `m_boDeath` | Boolean | 已死亡 |
| `m_boGhost` | Boolean | 销毁中 |
| `m_boCoolEye` | Boolean | 能看穿隐身 |
| `m_dwSearchTime` | LongWord | SearchViewRange 调用间隔（ms） |
| `m_dwSearchTick` | LongWord | 上次 SearchViewRange 的 tick |
| `m_dwRunTick` | LongWord | 上次 Run 执行的 tick |
| `m_nRunTime` | Integer | Run 调用最小间隔（ms） |
| `m_TargetCret` | TBaseObject | 当前攻击目标 |
| `m_dwTargetFocusTick` | LongWord | 上次与目标交互的时间 |
| `m_LastHiter` | TBaseObject | 最后攻击自己的对象（仇恨） |
| `m_LastHiterTick` | LongWord | 最后被攻击时间戳 |
| `m_ExpHitter` | TBaseObject | 击杀经验归属者 |
| `m_dwHitTick` | LongWord | 上次攻击 tick（冷却用） |
| `m_dwWalkTick` | LongWord | 上次移动 tick（冷却用） |
| `m_dwSearchEnemyTick` | LongWord | 上次搜索敌人 tick |
| `m_VisibleActors` | TList | 视野内可见对象列表 |
| `m_nWalkSpeed` | Integer | 移动冷却（ms） |
| `m_nWalkStep` | Integer | 连续移动步数上限（之后休息） |
| `m_nWalkCount` | Integer | 当前连续步数计数 |
| `m_dwWalkWait` | LongWord | 休息持续时间（ms） |
| `m_dwWalkWaitTick` | LongWord | 休息开始 tick |
| `m_boWalkWaitLocked` | Boolean | 当前正在休息 |
| `m_nNextHitTime` | Integer | 攻击冷却（ms） |
| `m_boNastyMode` | Boolean | 厌恶模式（攻击所有非 NPC） |

### 2.2 TAnimalObject 附加字段

| 字段 | 类型 | 用途 |
| ------ | ------ | ------ |
| `m_nNotProcessCount` | Integer | 未处理消息计数 |
| `m_nTargetX` | Integer | 移动目标 X（1 = 无） |
| `m_nTargetY` | Integer | 移动目标 Y |
| `m_boRunAwayMode` | Boolean | 逃跑模式 |
| `m_dwRunAwayStart` | LongWord | 逃跑开始 tick |
| `m_dwRunAwayTime` | LongWord | 逃跑持续时间（0 = 无限） |

### 2.3 TMonster 附加字段

| 字段 | 类型 | 用途 |
| ------ | ------ | ------ |
| `m_dwThinkTick` | LongWord | 上次 Think 的 tick |
| `m_boDupMode` | Boolean | 与其他对象重叠（卡住） |

### 2.4 TMonGenInfo 刷怪点结构

| 字段 | 含义 |
| ------ | ------ |
| `sMapName` | 地图名 |
| `nX`、`nY` | 刷怪中心坐标 |
| `sMonName` | 怪物名称 |
| `nRange` | 刷怪区域半径（格） |
| `nCount` | 最大存活数量 |
| `dwZenTime` | 重生间隔（ms） |
| `nMissionGenRate` | 任务刷怪概率（%） |
| `CertList` | 存活实例列表 |
| `Envir` | 地图环境引用 |
| `nRace` | Race ID（用于决定实例类型） |
| `dwStartTick` | 上次刷怪 tick |

### 2.5 TMonInfo 怪物属性结构

包含字段：`sName`、`btRace`、`btRaceImg`、`wAppear`、`wLifeSpan`、`wHP`、`wMP`、`wAC`、`wMAC`、`wDC`、`wMaxDC`、`wMC`、`wSC`、`wSpeed`、`wWalkSpeed`、`wWalkStep`、`wWalkWait`、`wAttackSpeed`、`wExp`、`wUndead`、`btCoolEye`、`wHitPoint` 等。由 `MonInitialize` 加载到对象实例。

---

## 三、AI 主循环

### 3.1 引擎调度：ProcessMonsters

```
引擎 tick（每帧）
  │
  ├── 刷怪维护（round-robin 轮询 m_MonGenList）
  │     条件：(GetTickCount - dwRegenMonstersTick) > g_Config.dwRegenMonstersTime
  │     对当前刷怪器：
  │       如果 dwStartTick=0 或超过 dwZenTime：
  │         统计存活数 → 不足则 RegenMonsters   补充
  │         重置 dwStartTick
  │
  └── 怪物 AI 驱动（遍历所有存活怪物）
          if (dwCurrentTick - m_dwRunTick) > m_nRunTime then
            if (dwCurrentTick - m_dwSearchTick) > m_dwSearchTime then
              SearchViewRange;     // 更新视野列表
              Run;                 // 执行 AI
         如果 m_boGhost 且超过 5 分钟 → Free
```

- **m_nRunTime**：TMonster 默认 250ms。
- **m_dwSearchTime**：TMonster 默认 `3000 + Random(2000)` ms，即 3-5 秒随机。
- **SearchViewRange**：扫描以怪物为中心、边长 `2*m_nViewRange+1` 的正方形区域，将有效对象加入 `m_VisibleActors`。

### 3.2 TBaseObject.Run 基础处理

所有怪物通过 `inherited` 调用此方法，处理与 AI 无关但影响 AI 的基础逻辑：

| 步骤 | 内容 |
| ------ | ------ |
| 消息处理 | 排空消息队列，逐条调用 `Operate` |
| HP/MP 回复 | 按 `g_Config.nHealthFillTime` 定时回复 |
| 死亡检测 | HP=0 → 调用 `Die` |
| 幽灵清理 | 死亡超过 `dwMakeGhostTime`（3 分钟）→ `MakeGhost` |
| 目标过期 | 清除 `m_TargetCret`（条件见第四章） |
| LastHiter 过期 | 30 秒后清除 |
| ExpHitter 过期 | 6 秒后清除 |
| 主人死亡处理 | 奴隶叛变（变野怪）或跟随死亡 |
| 状态效果 tick | 毒/buff 持续时间递减 |
| 毒伤害 | 绿毒每 `dwPosionDecHealthTime`（2500ms）扣血 |

### 3.3 TMonster.Run 核心状态机

怪物 AI 主循环依次执行：

1. 前置守卫：处于幽灵、死亡、固定隐藏（潜地）或石化状态时，跳过本轮全部 AI。
2. 执行 `Think`：进行防卡与目标校验；若返回 `True`，仅执行基类通用处理并结束本轮。
3. 步频控制：未处于休息锁定时，按 `m_nWalkSpeed` 间隔推进步数；累计超过 `m_nWalkStep` 后进入休息状态，直至 `m_dwWalkWait` 到期解除。
4. 非逃跑状态：
 - 允许攻击且有目标时，调用 `AttackTarget`；若已进入攻击流程，则执行基类通用处理并结束本轮。
 - 无目标时重置目标坐标；若处于任务模式则使用任务路径点。
 - 若有主人且无目标，则取主人身后的位置作为移动目标；与主人不同地图或任一轴坐标差超过 20 格时立即瞬移归位。
5. 逃跑状态：超过逃跑持续时间后自动解除逃跑模式。
6. 移动执行：有目标坐标时向目标移动；否则在无目标时随机闲逛。
7. 最后执行基类通用处理。

### 3.4 Think 防卡逻辑

每 3 秒执行一次检查：若当前位置重叠对象数 ≥ 2，则标记为卡住；若当前目标不再合法，则清除目标。处于卡住状态时，随机选一个方向尝试走一步；若成功移动，则解除卡住标记并返回 `True`，本轮 AI 结束。

---

## 四、目标选择与仇恨系统

### 4.1 SearchViewRange 视野扫描

以怪物当前位置为中心，扫描 `m_nViewRange` 格半径的正方形区域。对每个格子调用 `GetMapBaseObjects` 获取对象列表，过滤死亡/幽灵对象后加入 `m_VisibleActors`。每次调用前清空旧列表。

### 4.2 SearchTarget 最近目标选取

遍历 `m_VisibleActors`，用**曼哈顿距离**选取最近的合法目标：

遍历视野内对象：跳过已死亡对象；筛选合法目标；若目标处于隐身状态，仅具备反隐能力（CoolEye）的怪物可以发现。对每个候选目标计算曼哈顿距离 `|dx| + |dy|`，选取距离最小者作为目标。

### 4.3 IsProperTarget / IsAttackTarget 目标合法性

**野怪**（`m_btRaceServer >= RC_ANIMAL`，无主人）：

| 条件 | 结果 |
| ------ | ------ |
| 目标是玩家 (`RC_PLAYOBJECT`) | 攻击 |
| 目标是 NPC (`RC_PEACENPC..RC_ANIMAL`) | 攻击 |
| 目标有主人（召唤物） | 攻击 |
| `m_boCrazyMode = True` | 攻击一切 |
| `m_boNastyMode = True` | 攻击所有非 NPC |
| 其他 | 不攻击 |

**召唤/驯服怪**（有主人）：

| 条件 | 结果 |
| ------ | ------ |
| 目标是主人的目标 | 攻击 |
| 目标是主人的 LastHiter | 攻击 |
| 目标正在攻击主人 | 攻击 |
| 目标与主人是同一主人 | 不攻击（友军） |
| 目标在安全区 | 不攻击 |

### 4.4 Struck 受击转目标

被攻击时的仇恨响应：

若当前无目标、当前目标相邻（可兼顾）或以 1/6 概率随机触发，并且攻击者属于合法目标，则将目标切换为攻击者。

附加惩罚：`m_dwHitTick := m_dwHitTick + (150 - min(130, Level*4))`——被击中后攻击冷却增加，等级越高惩罚越小。

### 4.5 目标过期条件

`m_TargetCret` 在以下任一条件满足时被清除：

| 条件 | 说明 |
| ------ | ------ |
| `m_dwTargetFocusTick` 超过 30 秒 | 长时间未与目标交互 |
| 目标 `m_boDeath` 或 `m_boGhost` | 目标已死/已销毁 |
| 目标在不同地图 | 跨图不可追 |
| 任一轴距离 > 15 格（切比雪夫/逐轴判定） | 超出追击范围 |

### 4.6 TATMonster 周期性搜索

搜索时机：距上次搜索超过 8 秒，或无目标且距上次搜索超过 1 秒时，更新计时并重新搜索目标。

- 有目标时：每 8 秒重新搜索（可能切换到更近的）。
- 无目标时：每 1 秒搜索一次（快速响应）。

### 4.7 CoolEye 反隐

`m_btCoolEye`为 0-100 的概率值。在 `SearchTarget` 中，隐身目标（`m_boHideMode = True`）只有当怪物 `m_boCoolEye = True` 时才能被选取。`m_boCoolEye` 在初始化时由 `m_btCoolEye` 概率掷骰决定。

---

## 五、AI 行为类型（Race 工厂）

### 5.0 Race ID → 类映射表

完整工厂共 58 个分支，下表为全部映射：

| Race | 类 | 行为概述 |
| ------ | ----- | ---------- |
| 11 | TSuperGuard | 卫士（攻击红名/敌对） |
| 12 | TPetSuperGuard | 宠物卫士 |
| 20 | TArcherPolice | 城堡弓箭警察 |
| 51 | TMonster + m_boAnimal | 被动鸡（不主动攻击） |
| 52 (1/30) | TChickenDeer | 逃跑鹿 |
| 52 (29/30) | TMonster + m_boAnimal | 被动鹿 |
| 53 | TATMonster + m_boAnimal | 近战狼 |
| 55 | TTrainer（TRAINER） | 训练师（无敌沙袋+伤害统计） |
| 80 | TMonster | 基础游荡（不主动搜索） |
| 81 | TATMonster | 标准近战追击 |
| 82 | TSpitSpider | 远程喷吐（2 格锥形） |
| 83 | TSlowATMonster | 慢速近战 |
| 84 | TScorpion | 近战（动物） |
| 85 | TStickMonster | 固定潜地伏击 |
| 86/88/89 | TATMonster | 近战追击（沃玛战士等变体） |
| 87 | TDualAxeMonster | 远程飞斧（7 格） |
| 90 | TGasAttackMonster | 毒气近战 |
| 91 | TMagCowMonster | 魔法近战 |
| 92 | TCowKingMonster | Boss（牛魔王，AoE+狂暴阶段） |
| 93 | TThornDarkMonster | 远程（飞斧变种） |
| 94 | TLightingZombi | 线性穿透闪电 |
| 95 | TDigOutZombi | 潜地僵尸 |
| 96 | TZilKinZombi | 死亡分裂 |
| 97 | TCowMonster | 牛怪（近战） |
| 100 | TWhiteSkeleton | 升级骷髅（奴隶） |
| 101 | TScultureMonster | 石化伏击 |
| 102 | TScultureKingMonster | Boss + 危险等级召唤 |
| 103 | TBeeQueen | 固定召唤蜂群 |
| 104 | TArcherMonster | 远程弓箭 |
| 105 | TGasMothMonster | 毒气近战（楔蛾） |
| 106 | TGasDungMonster | 毒气近战 |
| 107 | TCentipedeKingMonster | 潜地毒 AoE Boss |
| 110 | TCastleDoor | 城门（静态建筑） |
| 111 | TWallStructure | 城墙（静态建筑） |
| 112 | TArcherGuard | 弓箭守卫（固定炮台） |
| 113 | TElfMonster | 变形精灵（HP 阈值切换形态） |
| 114 | TElfWarriorMonster | 潜地战士 |
| 115 | TBigHeartMonster | 固定 16 格脉冲 |
| 116 | TSpiderHouseMonster | 固定召唤蜘蛛巢 |
| 117 | TExplosionSpider | 自爆蜘蛛 |
| 118 | THighRiskSpider | 非毒喷吐 |
| 119 | TBigPoisionSpider | 毒喷吐 |
| 120 | TSoccerBall | 足球（可推动物体） |
| 130 | TDoubleCriticalMonster | 远程双暴击 |
| 131 | TRonObject | 范围攻击 |
| 132 | TSandMobObject | 潜地沙怪 |
| 133 | TMagicMonObject | 魔法攻击 |
| 134 | TBoneKingMonster | 骷髅王召唤 |
| 200 | TElectronicScolpionMon | 闪电 + 吸血 |
| 201 | TClone | 分身 + 直线闪电 |
| 203 | TTeleMonster | 瞬移 |
| 206 | TKhazard | 对角 2 格拖拽 + 绿毒 |
| 208 | TGreenMonster | 对角相邻施绿毒 |
| 209 | TRedMonster | 对角相邻施红毒 |
| 210 | TFrostTiger | 无目标隐身伏击 |
| 214 | TFireMonster | 火焰光环十字火 |
| 215 | TFireBallMonster | 远程火球 |

Race 常量定义于 （如 SUPREGUARD=11、TRAINER=55、MONSTER_OMA=80）。

### 5.1 基础游荡（TMonster, Race 80）

最基础的怪物。不主动搜索敌人（无 `SearchTarget` 调用），仅在被攻击后通过 `Struck` 获得目标，然后追击/攻击。无目标时 `Wondering` 闲逛。

### 5.2 近战追击（TATMonster, Race 81）

在 `TMonster.Run` 基础上增加周期性 `SearchTarget`（见 4.6 节）。是大多数近战怪物的基类。

**AttackTarget**：
若目标相邻：攻击冷却结束则更新计时并执行攻击，返回 `True`；否则将目标位置设为追击目标。

### 5.3 慢速近战（TSlowATMonster, Race 83）

继承 TATMonster，覆写 `Attack` 方法增加额外攻击延迟。行为与标准近战相同但攻击频率更低。

### 5.4 远程喷吐（TSpitSpider, Race 82）

**AttackTarget**：使用 `TargetInSpitRange` 替代 `GetAttackDir`。

**TargetInSpitRange**：范围为 **2 格**（非相邻）。使用 `g_Config.SpitMap[btDir, y, x]` 查找表验证 5×5 网格中的合法喷吐位置。

**SpitAttack**：
- 方向锥形范围伤害。
- 伤害基于 DC（攻击力），检查命中。
- 可选附加绿毒（`POISON_DECHEALTH`）。

### 5.5 远程飞斧（TDualAxeMonster, Race 87）

**AttackTarget**：
- 范围：**7 格**。
- 连射机制：`m_nAttackMax`（默认 2）次快速连射，之后 1/5 概率重置计数器。
- 需要视线检查：`m_PEnvir.CanFly`。

**FlyAxeAttack**：
- 伤害延迟与距离成正比：`max(abs(dx), abs(dy)) * 50 + 600` ms。
- 发送 `RM_SPELL` 动画。

**Run**：自带 5 秒周期目标搜索（不使用 TATMonster 的）。

### 5.6 逃跑（TChickenDeer, Race 52, 1/30 概率）

**Run**：反转正常 AI 逻辑：
1. 搜索最近可见敌人。
2. 如果发现：`m_boRunAwayMode := True`，`m_TargetCret` 设为威胁源。
3. 计算逃跑位置：`GetNextPosition(target.X, target.Y, dir_away, 5)`——向远离威胁方向跑 5 格。
4. 如果无敌：`m_boRunAwayMode := False`，正常闲逛。

### 5.7 范围攻击（TRonObject, Race 131）

**Run**：目标在 6 格内且攻击冷却已过 → 调用 `AroundAttack`。

**AroundAttack**：
- `GetMapBaseObjects(envir, x, y, 1, list)` 获取 1 格半径内所有对象。
- 对列表中**所有**合法目标执行 `_Attack`。

### 5.8 潜地（TStickMonster, Race 85 / TDigOutZombi, Race 95）

**TStickMonster.Run**：双状态机：

| 状态 | 条件 | 行为 |
| ------ | ------ | ------ |
| 隐藏 | `m_boFixedHideMode = True` | `CheckComeOut`：检查 `nComeOutValue` 格内有无合法目标 |
| 出现 | 目标进入范围 | `ComeOut`：设 `m_boFixedHideMode := False`，发 `RM_DIGUP` |
| 可见 | 正常 | 搜索目标 → 攻击或追击 |
| 回潜 | 目标超出 `nAttackRange` 或无目标 | `ComeDown`：发 `RM_DIGDOWN`，清空视野，设 `m_boFixedHideMode := True` |

**TDigOutZombi**：类似但为移动型潜地，可在地下移动到目标附近再出现。

### 5.9 自爆（TExplosionSpider, Race 117）

**AttackTarget**：相邻时调用 `sub_4A65C4`。

**sub_4A65C4**：
- 设 `m_WAbil.HP := 0`（自杀）。
- 对 1 格内所有合法目标造成伤害：50% 物理（`GetHitStruckDamage`）+ 50% 魔法（`GetMagStruckDamage`）。

**Run**：额外 60 秒自毁计时器——存活超过 60 秒无论是否有目标都会自爆。

### 5.10 闪电吸血（TElectronicScolpionMon, Race 200）

**Run**：
- HP < 50% 时切换魔法模式（`m_boUseMagic`）。
- 目标在 2 格内且（魔法模式或距离恰好 2 格）→ 发射 `LightingAttack`。

**LightingAttack**：
- 使用 MC（魔法力）计算伤害。
- **吸血**：`Inc(m_WAbil.HP, nDamage div btGetBackHP)`。

### 5.11 毒气近战（TGasAttackMonster, Race 90）

继承 TATMonster，覆写 `Attack`：近战命中时附加绿毒效果（`POISON_DECHEALTH`）。

子类：
- **TGasMothMonster**：毒蛾。
- **TGasDungMonster**：毒粪怪。

### 5.12 石化伏击（TScultureMonster, Race 101）

初始 `m_boStoneMode = True`（石化不可见）。玩家靠近时解除石化并攻击。石化状态下完全跳过 AI（`TMonster.Run` 前置守卫）。

### 5.13 召唤类

| 类 | 行为 |
| ----- | ------ |
| TBeeQueen | 蜂后：周期召唤蜜蜂 |
| TSpiderHouseMonster | 蜘蛛巢：召唤蜘蛛 |
| TScultureKingMonster | 雕像王 Boss：召唤石像 |
| TBoneKingMonster | 骨王：召唤骷髅 |

召唤逻辑：检查当前存活 minion 数量 < 上限 → 在自身周围找空位 → `AddBaseObject` 创建新怪物 → 设 `m_Master := Self`。

### 5.14 死亡分裂（TZilKinZombi, Race 96）

**Die**（类声明在）：死亡时生成额外僵尸。通过 `nZilKillCount` 控制分裂数量。

### 5.15 火焰光环（TFireMonster）

**Run**：
- 创建 `TFireBurnEvent` 地图事件，十字形分布（中心 + 四个方向各 2 格 = 9 格）。
- 事件持续 20 秒，每 tick 对范围内对象造成 10 点伤害。
- 是**持续区域封锁**，非定向攻击。

### 5.16 火球术（TFireBallMonster, Race 215）

**Run**：
- 使用 MC 计算魔法伤害。
- 范围：8 格。
- 视线检查：`MagCanHitTarget`。
- 发送 `RM_SPELL` + `RM_MAGICFIRE` 特效。

### 5.17 变形（TElfMonster, Race 113）

****：可在两种形态间切换，切换时改变外观（`m_wAppearance`）和属性。

### 5.18 守卫（TGuardUnit / TArcherGuard）

****：
- TGuardUnit：城堡守卫基类。
- TArcherGuard：远程弓箭守卫。
- TArcherPolice：警察弓箭手。
- TCastleDoor：城门（不可移动）。
- TWallStructure：城墙结构。

守卫只攻击敌对阵营（攻沙时对方行会成员）。

### 5.19 远程双暴击（TDoubleCriticalMonster, Race 130）

****：远程攻击，有概率触发双倍伤害。

### 5.20 升级骷髅（TWhiteSkeleton, Race 100）

****：道士召唤的骷髅战士。通过战斗获得经验升级，升级时属性增长。有 `m_Master` 跟随逻辑。

---

## 六、移动系统

### 6.1 WalkTo 单步移动

单步移动流程：

1. 按方向计算目标格坐标。
2. 边界检查，越界则失败返回。
3. 危险地形检查（如岩浆）并校验可安全行走。
4. 有主人时避免走到主人正前方。
5. 调用地图碰撞与占用检测。
6. 成功后广播移动消息（`RM_WALK`）。

方向常量：`DR_UP=0, DR_UPRIGHT=1, DR_RIGHT=2, DR_DOWNRIGHT=3, DR_DOWN=4, DR_DOWNLEFT=5, DR_LEFT=6, DR_UPLEFT=7`。

### 6.2 GotoTargetXY 追踪

**非 A\* 的贪心追踪**：
1. 计算朝 `(m_nTargetX, m_nTargetY)` 的方向（sign 比较）。
2. 调用 `WalkTo(nDir)`。
3. 如果被阻挡（位置未变），尝试最多 **8 个备选方向**（螺旋搜索）：
被阻挡时，先随机决定绕行倾向，再按 8 个方向依次尝试（顺时针或逆时针轮转），每次尝试单步移动，直到移动成功或所有方向尝试完毕。

这是简单的**贴墙绕行**，不具备真正路径规划能力。复杂地形中怪物可能永久卡住。

### 6.3 Wondering 闲逛

每 tick 以 1/20 概率触发闲逛：其中 1/4 概率随机转向 8 个方向之一，3/4 概率沿当前方向前进一步。等效每 tick 移动概率约 1.25%、转向概率约 0.42%。

有效概率：每 tick ~1.25% 概率移动，~0.42% 概率转向。

### 6.4 步频控制

突发-休息循环：
- 每 `m_nWalkSpeed` ms 允许一步（来自数据库 `wWalkSpeed`）。
- 连续走 `m_nWalkStep` 步后，休息 `m_dwWalkWait` ms。
- 由 `m_boWalkWaitLocked` 控制休息状态。

### 6.5 主人跟随与瞬移

召唤/驯服怪物的跟随逻辑：
- 目标位置 = `m_Master.GetBackPosition`（主人背后一格）。
- 距离 > 20 格或不同地图 → `SpaceMove`（瞬移到主人身边）。
- 主人 `m_boSlaveRelax = True` 时不瞬移（休息模式）。

### 6.6 逃跑移动（TChickenDeer）

- 计算远离方向：从威胁到自身的方向。
- `GetNextPosition(target.X, target.Y, dir_away, 5)`：沿远离方向跑 5 格。
- 设置 `m_nTargetX/Y` 后由 `GotoTargetXY` 执行移动。

---

## 七、战斗系统

### 7.1 物理伤害公式

伤害结算步骤：

1. 攻击力：在武器 DC 下限与上限之间均匀取随机值。
2. 命中判定：以目标闪避值 `SpeedPoint` 为上限随机取数；小于攻击方命中值 `HitPoint` 则命中，否则闪避（伤害为 0）。
3. 防御减伤：在防御方 AC 下限与上限之间随机取护甲值，最终伤害 = max(0, 攻击力 - 护甲值)。
4. 不死系加成：攻击方为不死系时，额外加上目标的 `btUndead` 加成值。

### 7.2 魔法伤害公式

魔法减伤：在防御方 MAC 下限与上限之间随机取魔防值，最终伤害 = max(0, 原伤害 - 魔防值)。

### 7.3 攻击冷却

所有攻击检查：`if Integer(GetTickCount - m_dwHitTick) > m_nNextHitTime then`。
`m_nNextHitTime` 来自数据库 `wAttackSpeed`。

### 7.4 受击反馈

- 更新 `m_dwStruckTick`。
- 可能切换目标到攻击者（见 4.4 节）。
- 动物被击中降低肉品质。
- 攻击延迟惩罚：`m_dwHitTick += 150 - min(130, Level*4)`。

### 7.5 安全区保护

在安全区内，怪物不能攻击玩家，玩家也不能攻击其他玩家（PvP 保护）。由 `IsProperTarget` 中的安全区检查实现。

---

## 八、刷怪系统（Mongen）

### 8.1 引擎调度

当距上次刷怪调度超过配置间隔时，取出当前刷怪器并轮询推进到下一个；若该刷怪器从未刷怪或距上次刷怪已超过其重生间隔，则计算应有数量与当前存活数量之差，补足差额并更新时间戳。刷怪数量按全局刷怪倍率折算。

- 每 tick 只处理**一个**刷怪器（round-robin）。
- 尊重 `dwZenTime` 重生间隔。
- 按 `nMonGenRate` 配置分批刷怪。

### 8.2 RegenMonsters 随机位置生成

在以刷怪中心为原点、半径为 `nRange` 的正方形范围内随机取整点坐标，并在该位置创建对应怪物。

- 在 `[center-range, center+range]` 正方形内随机取点。
- 有 `g_dwZenLimit` 时间预算防止单 tick 刷怪过多导致卡顿。

### 8.3 AddBaseObject 工厂

1. `case nMonRace of` 选择类（见 5.0 节映射表）。
2. 调用 `MonInitialize` 加载属性。
3. 放置到地图；如果出生点被占，最多尝试 **31 次**随机偏移找空位。

### 8.4 MonInitialize 属性加载

初始化时把怪物数据库属性逐项写入对象：Race、等级、战斗经验、HP、AC、DC、闪避、命中、行走速度、行走步数、行走停顿与攻击间隔。

---

## 九、死亡与掉落

### 9.1 Die 流程

```
Die
  │
  ├── ① 设死亡状态：m_boDeath := True; m_dwDeathTick := GetTickCount  
  │
  ├── ② 经验分配（            ）
  │     优先级：m_ExpHitter > m_LastHiter
  │     如果 ExpHitter 是召唤物 → 经验也给其主人
  │     触发 @OnKillMob NPC 脚本
  │
  ├── ③ PK 处理（            ）
  │     玩家杀玩家 → PK 点数、行会战争检查
  │
  ├── ④ 物品掉落（            ）
  │     DropUseItems       掉落装备栏物品
  │     ScatterBagItems    掉落背包物品（3 格半径散布）
  │     ScatterGolds       掉落金币（每堆 nMonOneDropGoldCount，最多 17 堆）
  │     g_MonDropLimitLIst 掉落上限检查
  │
  └── ⑤ 广播死亡：SendRefMsg(RM_DEATH, ...)
```

### 9.2 经验分配规则

| 条件 | 经验归属 |
| ------ | ---------- |
| `m_ExpHitter` 存在 | 给 ExpHitter（最后造成显著伤害者） |
| ExpHitter 是召唤物 | 经验同时给其主人 |
| 无 ExpHitter | 给 `m_LastHiter` |
| 都没有 | 无经验 |

### 9.3 MakeGhost 清理

置幽灵标记并记录时间，随后执行消失逻辑，从其他对象视野中移除。

- 死亡后 3 分钟（`dwMakeGhostTime`）→ 变为幽灵。
- 幽灵状态再经过 5 分钟 → `ProcessMonsters` 中 `Free`。

### 9.4 特殊死亡

| 怪物 | 行为 |
| ------ | ------ |
| TZilKinZombi | 死亡时分裂生成额外僵尸 |
| TExplosionSpider | 自爆即死亡，无正常 Die 流程 |
| TWhiteSkeleton | 死亡时通知主人（道士） |

---

## 十、状态效果与特殊机制

### 10.1 毒效果

| 类型 | 常量 | 效果 |
| ------ | ------ | ------ |
| 绿毒 | `POISON_DECHEALTH` | 每 2500ms（`dwPosionDecHealthTime`）扣固定 HP |
| 红毒 | `POISON_DAMAGEARMOR` | 降低防御力 |
| 定身 | `POISON_DONTMOVE` | 禁止移动 |
| 石化 | `POISON_STONE` | 完全冻结（跳过 Run） |
| 封魔 | `POISON_LOCKSPELL` | 禁止施法 |

毒处理在 `TBaseObject.Run` 中，每 tick 递减持续时间，到期清除。

### 10.2 隐身与反隐

- `m_boHideMode`：隐身状态（道士隐身术）。
- `m_boCoolEye`：怪物能看穿隐身。
- 在 `SearchTarget` 中：`not BaseObject.m_boHideMode or m_boCoolEye`。

### 10.3 疯狂模式与厌恶模式

- `m_boCrazyMode`：攻击所有对象（包括其他怪物）。
- `m_boNastyMode`：攻击所有非 NPC 对象。
- 两者都通过 `IsAttackTarget` 中的条件分支生效。

### 10.4 主人-奴隶关系

| 字段 | 用途 |
| ------ | ------ |
| `m_Master` | 主人指针 |
| `m_boSlaveRelax` | 休息模式（不瞬移跟随） |
| `m_SlaveList` | 主人的奴隶列表 |

- 召唤/驯服怪物通过 `m_Master` 关联主人。
- 主人死亡时：奴隶叛变（清除 Master，变为野怪）或跟随死亡。
- 奴隶攻击目标受主人约束（见 4.3 节）。

### 10.5 固定隐藏与潜地

- `m_boFixedHideMode`：完全从 AI 循环中跳过（`TMonster.Run` 前置守卫）。
- 用于 TStickMonster 的潜伏状态。
- 通过 `ComeOut`/`ComeDown` 切换，伴随 `RM_DIGUP`/`RM_DIGDOWN` 动画。

---

## 十一、关键常量与配置

### 11.1 Race 阵营常量

| 常量 | 值 | 含义 |
| ------ | ----- | ------ |
| `RC_PLAYOBJECT` | 0 | 玩家 |
| `RC_NPC` | 10 | NPC |
| `RC_GUARD` | 11 | 守卫 |
| `RC_PEACENPC` | 15 | 和平 NPC |
| `RC_ANIMAL` | 50 | 动物 |
| `RC_MONSTER` | 80 | 怪物 |
| `RC_ARCHERGUARD` | 112 | 弓箭守卫 |

### 11.2 方向常量

DR_UP=0 … DR_UPLEFT=7 八字节方向常量，见 `技术参考.md` 第八章，此处不重复。

### 11.3 时间常量

| 参数 | 默认值 | 用途 |
| ------ | -------- | ------ |
| `m_nRunTime` | 250ms | AI tick 间隔 |
| `m_dwSearchTime` | 3000-5000ms | 视野刷新间隔 |
| 目标过期 | 30s | FocusTick 超时 |
| 追击距离上限 | 15 格 | 超出则丢失目标 |
| LastHiter 过期 | 30s | 仇恨衰减 |
| ExpHitter 过期 | 6s | 经验归属窗口 |
| 死亡→幽灵 | 3 min | dwMakeGhostTime |
| 幽灵→销毁 | 5 min | Free 延迟 |
| 绿毒 tick | 2500ms | dwPosionDecHealthTime |
| Think 间隔 | 3000ms | 防卡检测 |
| 搜索间隔（有目标） | 8000ms | TATMonster |
| 搜索间隔（无目标） | 1000ms | TATMonster |
| 自爆计时 | 60s | TExplosionSpider |
| 瞬移距离 | 20 格 | 主人跟随 |

### 11.4 g_Config 相关配置项

| 配置项 | 用途 |
| -------- | ------ |
| `dwRegenMonstersTime` | 刷怪 tick 间隔 |
| `nMonGenRate` | 刷怪批次比率 |
| `dwZenLimit` | 单 tick 刷怪时间预算 |
| `nHealthFillTime` | HP 回复间隔 |
| `dwPosionDecHealthTime` | 绿毒伤害间隔 |
| `SpitMap[8,5,5]` | 喷吐范围查找表 |
| `nMonOneDropGoldCount` | 金币每堆数量 |

---

## 十二、AI 决策流程图

```
ProcessMonsters (引擎 tick)
  │
  ├── 每 m_dwSearchTime: SearchViewRange   → 填充 m_VisibleActors
  │
  └── 每 m_nRunTime: Monster.Run  
       │
       ├── TBaseObject.Run: 消息处理 / HP 回复 / 目标过期 / 状态效果
       │
       └── TMonster.Run (子类覆写):
            │
            ├── [守卫] 幽灵/死亡/潜地/石化 → 跳过
            │
            ├── Think  : 防卡(3s) + 目标校验
            │
            ├── 步频控制: m_nWalkSpeed / m_nWalkStep / m_dwWalkWait
            │
            ├── IF m_boRunAwayMode:
            │    └── 检查逃跑超时 → 解除
            │
            ├── ELSE IF m_TargetCret != nil:
            │    └── AttackTarget   [虚方法]
            │         ├── 近战: GetAttackDir(相邻) → Attack  
            │         ├── 喷吐: TargetInSpitRange(2格) → SpitAttack  
            │         ├── 飞斧: dist≤7 + CanFly → FlyAxeAttack  
            │         ├── 自爆: 相邻 → sub_4A65C4   (自杀+范围伤害)
            │         ├── 范围: dist<6 → AroundAttack   (1格半径全打)
            │         ├── 闪电: dist≤2 → LightingAttack   (吸血)
            │         ├── 火球: dist≤8 + MagCanHit → 魔法伤害
            │         └── 不在范围: SetTargetXY → 追击
            │
            ├── ELSE IF m_Master != nil:
            │    ├── 跟随主人背后位置
            │    └── dist>20 或跨图 → SpaceMove 瞬移
            │
            ├── ELSE IF m_nTargetX != -1:
            │    └── GotoTargetXY   → 贪心移动 + 绕行
            │
            └── ELSE:
                 └── Wondering   → 1.25% 走 / 0.42% 转向
```

