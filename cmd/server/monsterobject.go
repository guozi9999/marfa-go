// 处理怪物状态、移动、攻击和玩家宠物跟随。
// 本文件实现怪物对象、战斗行为与运行状态。
package main

import (
	"math/rand"
	"strings"

	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

const LA_UNDEAD = 1

type MonsterObject struct {
	*BaseObject
	Race        byte
	RaceImg     byte
	Appr        uint16
	MaxHP       int
	WalkSpeed   int64
	AttackSpeed int64
	Exp         int

	AIBehavior      int // 0=近战, 1=远程, 2=逃跑, 3=范围, 4=召唤, 5+=扩展
	meleeDamageType int // 普攻的伤害类型，默认物理。

	TargetID       int32
	MasterID       int32 // 所属召唤者怪物 ID（0 = 野生）
	HomeX, HomeY   int
	WalkTick       int64
	SearchTick     int64
	HitTick        int64
	DeathTick      int64
	LootDropped    bool
	lastSummonTick int64

	// 可屠宰动物的肉质（Delphi m_nMeatQuality/m_nBodyLeathery，
	// UsrEngn.pas:1839-1862）。
	MeatQuality  int
	BodyLeathery int  // 坚韧度：每次挖肉扣 5~20，耗尽出货（ObjBase.pas:17478-17495）
	Skeleton     bool // m_boSkeleton：已被剔成骨架（ObjBase.pas:17486）
	// 动物死亡时结算的物品，挖肉皮量耗尽时入玩家背包。
	CorpseItems []*protocol.UserItem

	LastHiterID   int32
	LastHiterTick int64
	FocusTick     int64

	walkCount      int
	walkWaitTick   int64
	walkWaitLocked bool // Delphi m_boWalkWaitLocked：步频休息锁存
	WalkStep       int
	WalkWait       int64

	lastRegenTick  int64
	holySeizeUntil int64 // 困魔咒结束时间，毫秒时间戳。
	lionRoarUntil  int64 // 狮子吼结束时间，毫秒时间戳。
	runTick        int64 // Delphi m_dwRunTick：Run 节流（250ms）

	ViewRange int
	CoolEye   int
	MagID     int

	slaveName string

	lastThinkTick int64

	FixedHide      bool  // 潜地状态（m_boFixedHideMode）
	StickMode      bool  // 固定模式（m_boStickMode，不可移动）
	Animal         bool  // 动物标志（m_boAnimal）
	spawnTick      int64 // 出生时间（自爆计时用）
	searchInterval int64 // SearchViewRange 随机间隔
	burstCount     int   // 连射计数（飞斧用）
	spitPoison     bool  // 喷吐附带绿毒（Race 82/119 true，Race 118 false）

	// TScultureKingMonster（Race 102）：危险等级召唤（ObjMon.pas:1444）
	dangerLevel int

	// TCentipedeKingMonster（Race 107）：潜地/出土节奏（ObjMon2.pas:153）
	attickTick int64

	// TCowKingMonster（Race 92）：血量阶段狂暴
	rageState       int // 0=正常 1=停滞 2=狂暴
	rageTick        int64
	hpBracket       int
	saveAttackSpeed int64
	saveWalkSpeed   int64

	// 主人-奴隶系统（玩家宠物）
	PlayerMasterID int32 // 玩家主人 ID（0=非玩家宠物，区别于 MasterID 的怪物父子关系）
	SlaveRelax     bool  // 休息模式（不传送跟随）
	slaveRank      int   // 本只宠物的成长等级

	// 幽灵两阶段清理
	ghostTick int64

	// 逃跑改进（Delphi GetNextPosition 5 格）
	fleeTargetX, fleeTargetY int
	fleeExpireTick           int64

	// 飞斧延迟伤害（Delphi FlyAxeAttack: max(dx,dy)*50+600ms）
	pendingAxeDmg    int
	pendingAxeTarget int32
	pendingAxeTick   int64

	// Delphi m_btGreenPoisoningPoint
	GreenPoisonDamage int

	// 吸血配置（Delphi btGetBackHP）
	leechDivisor int

	// 升级骷髅（Delphi TWhiteSkeleton 经验升级）
	petXP    int
	petLevel int
	petMaxXP int

	// 变形（Delphi TElfMonster Race 113 双形态切换）
	transformForm          int
	transformTick          int64
	transformAppr2         uint16
	saveDC, saveAC, saveMC uint32

	// 火焰光环（Delphi TFireMonster 十字火事件）
	lastAuraTick int64

	// 不死属性（Delphi m_btLifeAttrib）
	LifeAttrib byte

	// 疯狂/厌恶模式（Delphi m_boCrazyMode/m_boNastyMode）
	CrazyMode bool // 攻击一切对象
	NastyMode bool // 攻击所有非NPC对象

	// 训练师（Delphi TTrainer Race 55，ObjNpc.pas:2628-2676）伤害统计
	trainDmgTotal    int
	trainHitCount    int
	trainLastTick    int64
	trainLastHiterID int32

	// 足球（Delphi TSoccerBall Race 120，ObjMon2.pas:303-366）滚动状态
	rollDist                 int // n550：剩余滚动距离（受击累加，上限 20）
	rollTargetX, rollTargetY int // m_nTargetX/Y：滚动目标格

	// 运行时缓存（Run 期间有效）
	engine *UserEngine

	// 安全区守卫标志（不可被玩家击杀）
	IsSafeZoneGuard bool

	// 城门/城墙静态建筑（race 110/111）：伤害转发城堡系统、
	// 死亡不掉落、尸体常驻不 ghost（Delphi TCastleDoor/TWallStructure）。
	IsStructure bool

	// 配置化扩展字段（来自 monster_db.jsonc）
	Script         string
	DropMultiplier int
	AnnounceKill   string
}

var aiBehaviorByName = map[string]int{
	"melee":            AIMelee,
	"ranged":           AIRanged,
	"flee":             AIFlee,
	"area":             AIArea,
	"summoner":         AISummoner,
	"burrow":           AIBurrow,
	"explode":          AIExplode,
	"teleport":         AITeleport,
	"magic":            AIMagicCast,
	"magiccast":        AIMagicCast,
	"clone":            AIClone,
	"poison":           AIPoison,
	"guard":            AIGuard,
	"passive":          AIPassive,
	"dualaxe":          AIDualAxe,
	"split":            AISplit,
	"stone":            AIStone,
	"leech":            AILeech,
	"critical":         AICritical,
	"fireball":         AIFireball,
	"spit":             AISpit,
	"hive":             AISpawnHive,
	"spawnhive":        AISpawnHive,
	"centiking":        AICentiKing,
	"cowking":          AICowKing,
	"pulse":            AIPulse,
	"lightning":        AILightning,
	"fireaura":         AIFireAura,
	"transform":        AITransform,
	"skeleton":         AILevelingSkeleton,
	"levelingskeleton": AILevelingSkeleton,
	"boneking":         AIBoneKing,
	"greenpoison":      AIGreenPoison,
	"redpoison":        AIRedPoison,
	"khazard":          AIKhazard,
	"frosttiger":       AIFrostTiger,
	"trainer":          AITrainer,
	"soccerball":       AISoccerBall,
}

// ParseAIBehaviorName 将配置文件中的可读 AI 名称解析为内部 AI 编号。
func ParseAIBehaviorName(name string) (int, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return 0, false
	}
	v, ok := aiBehaviorByName[key]
	return v, ok
}

func getAIBehavior(race byte) int {
	// Race 到 AI 的映射，参考 Delphi 工厂方法（UsrEngn.pas:1819-1938）。
	switch race {
	case 11: // TSuperGuard — 大刀守卫/锦衣卫（ObjGuard.pas）
		return AIGuardMelee
	case 20: // TArcherPolice — TArcherGuard 子类，构造仅设 Race（ObjMon2.pas:984-988）
		return AIGuard
	case 51: // 鸡 — 被动动物
		return AIPassive
	case 52: // 鹿 — 由 SpawnMonster 掷骰决定 AIFlee/AIPassive
		return AIPassive
	case 53: // 狼 — TATMonster + 动物（主动搜索）
		return AIMelee
	case 55: // 训练师（Delphi TRAINER，M2Share.pas:152，怪物工厂 UsrEngn.pas:1865-1868）
		return AITrainer
	case 80: // TMonster — 基础游荡（不主动搜索）
		return AIPassive
	case 82: // TSpitSpider — 2格锥形喷吐
		return AISpit
	case 83: // TSlowATMonster — 慢速近战（AttackSpeed 在 SpawnMonster 中翻倍）
		return AIMelee
	case 85: // TStickMonster — 固定潜地伏击
		return AIBurrow
	case 87: // TDualAxeMonster — 远程飞斧
		return AIDualAxe
	case 90: // TGasAttackMonster — 毒气近战
		return AIPoison
	case 91: // TMagCowMonster — 魔法近战
		return AIMagicCast
	case 92: // TCowKingMonster — 牛魔王（目标点 AoE + 血量阶段狂暴）
		return AICowKing
	case 93: // TThornDarkMonster — 远程飞斧变种
		return AIRanged
	case 94: // TLightingZombi — 线性闪电（穿透一条线上所有目标）
		return AILightning
	case 95: // TDigOutZombi — 潜地僵尸
		return AIBurrow
	case 96: // TZilKinZombi — 死亡分裂
		return AISplit
	case 100: // TWhiteSkeleton — 升级骷髅（道士召唤，经验升级）
		return AILevelingSkeleton
	case 101: // TScultureMonster — 石化伏击
		return AIStone
	case 102: // TScultureKingMonster — 祖玛教主（石化 + 危险等级召唤 + 魔法近战）
		return AISummoner
	case 103: // TBeeQueen — 蜂王（固定召唤蜂群）
		return AISpawnHive
	case 104: // TArcherMonster — 远程弓箭
		return AIRanged
	case 105: // TGasMothMonster — 毒气近战
		return AIPoison
	case 106: // TGasDungMonster — 毒气近战
		return AIPoison
	case 107: // TCentipedeKingMonster — 蜈蚣王（潜地 + 毒 AoE）
		return AICentiKing
	case 110: // TCastleDoor — 城门（静态建筑，攻城战未实现）
		return AIPassive
	case 111: // TWallStructure — 城墙（静态建筑）
		return AIPassive
	case 112: // TArcherGuard — 弓箭守卫（固定炮台，只打红名/攻击者）
		return AIGuard
	case 113: // TElfMonster — 变形精灵（HP 阈值切换形态/属性）
		return AITransform
	case 114: // TElfWarriorMonster — 潜地战士
		return AIBurrow
	case 115: // TBigHeartMonster — 触角神（固定 16 格脉冲）
		return AIPulse
	case 116: // TSpiderHouseMonster — 蜘蛛巢（固定召唤蜘蛛）
		return AISpawnHive
	case 117: // TExplosionSpider — 自爆
		return AIExplode
	case 118: // THighRiskSpider — 非毒喷吐
		return AISpit
	case 119: // TBigPoisionSpider — 毒喷吐
		return AISpit
	case 120: // TSoccerBall — 足球，可推动滚动（ObjMon2.pas:303-366）
		return AISoccerBall
	case 130: // TDoubleCriticalMonster — 远程双暴击
		return AICritical
	case 131: // TRonObject — 范围攻击
		return AIArea
	case 132: // TSandMobObject — 潜地沙怪
		return AIBurrow
	case 133: // TMagicMonObject — 魔法攻击
		return AIMagicCast
	case 134: // TBoneKingMonster — 骷髅王召唤（ObjMon3.pas:54）
		return AIBoneKing
	case 200: // TElectronicScolpionMon — 闪电吸血
		return AILeech
	case 201: // TClone — 分身怪（DB 未使用）
		return AIClone
	case 203: // TTeleMonster — 瞬移怪（DB 未使用）
		return AITeleport
	case 206: // TKhazard — 对角2格拖拽+绿毒（ObjMon3.pas:1354-1403）
		return AIKhazard
	case 208: // TGreenMonster — 对角相邻施绿毒（ObjMon3.pas:1269-1296）
		return AIGreenPoison
	case 209: // TRedMonster — 对角相邻施红毒（ObjMon3.pas:1312-1339）
		return AIRedPoison
	case 210: // TFrostTiger — 无目标隐身伏击（ObjMon3.pas:1220-1253）
		return AIFrostTiger
	case 214: // TFireMonster — 火焰光环十字火（ObjMon3.pas:110）
		return AIFireAura
	case 215: // TFireBallMonster — 远程火球
		return AIFireball
	default:
		// 81(沃玛战士), 84(蝎子), 86/88/89(TATMonster), 97(牛怪),
		// 100(骷髅战士), 113(精灵), 150/156(人形怪) 等
		return AIMelee
	}
}

func NewMonsterObject(name string, id int32, race, raceImg byte, appr uint16, hp int, walkSpeed, attackSpeed int64, exp int) *MonsterObject {
	base := NewBaseObject(name, id)
	mon := &MonsterObject{
		BaseObject:  base,
		Race:        race,
		RaceImg:     raceImg,
		Appr:        appr,
		MaxHP:       hp,
		WalkSpeed:   walkSpeed,
		AttackSpeed: attackSpeed,
		Exp:         exp,
		AIBehavior:  getAIBehavior(race),
		WalkStep:    3,
		WalkWait:    1000,
	}
	base.outer = mon
	return mon
}

func (o *MonsterObject) Feature() int32 {
	return protocol.MakeMonsterFeature(o.RaceImg, 0, o.Appr)
}

// OnStruck 记录攻击者并尝试切换目标，按命中类型决定是否推迟攻击。
func (o *MonsterObject) OnStruck(attackerID int32, now int64, userEngine *UserEngine, delayAttack bool) {
	// Delphi TSoccerBall.Struck（ObjMon2.pas:359-366）：足球被踢沿攻击者朝向滚动，不记仇不索敌
	if o.AIBehavior == AISoccerBall {
		o.kickSoccerBall(attackerID, userEngine)
		return
	}
	o.LastHiterID = attackerID
	o.LastHiterTick = now
	// Delphi: 攻击延迟惩罚 m_dwHitTick += 150 - min(130, Level*4)
	penaltyBase, penaltyLevel, penaltyMin := 150, 130, 20
	targetSwitchChance := 6
	if userEngine != nil && userEngine.Config != nil {
		cfg := userEngine.Config
		penaltyBase = cfg.GetStruckPenaltyBase()
		penaltyLevel = cfg.GetStruckPenaltyLevel()
		penaltyMin = cfg.GetStruckPenaltyMin()
		targetSwitchChance = cfg.GetTargetSwitchChance()
	}
	if delayAttack {
		penalty := penaltyMin
		if lvl := int(o.WAbil.Level) * 4; lvl < penaltyLevel {
			penalty = penaltyBase - lvl
		}
		o.HitTick += int64(penalty)
	}
	// Delphi: 无目标 OR 当前目标相邻 OR 1/6随机 → 切换目标
	switchTarget := o.TargetID == 0 || rand.Intn(targetSwitchChance) == 0
	if !switchTarget && o.TargetID != 0 && userEngine != nil {
		if cur := userEngine.GetPlayer(o.TargetID); cur != nil {
			dx := abs(cur.CurrX - o.CurrX)
			dy := abs(cur.CurrY - o.CurrY)
			if dx <= 1 && dy <= 1 {
				switchTarget = true
			}
		}
	}
	if switchTarget {
		o.TargetID = attackerID
		o.FocusTick = now
	}
}

func (o *MonsterObject) Run(server *netserver.TCPServer, now int64, userEngine *UserEngine) {
	if o.Ghost {
		return
	}
	// 血条延迟开启与到期关闭（Delphi ObjBase.pas:4029-4032，
	// 不分死活都执行）。怪物不消费消息队列，用字段式 pending。
	if o.showHPPendingTick > 0 && now >= o.showHPPendingTick {
		o.showHPPendingTick = 0
		o.MakeOpenHealth()
	}
	if o.ShowHP && o.ShowHPInterval > 0 && now-o.ShowHPTick > o.ShowHPInterval {
		o.BreakOpenHealth()
	}
	if o.Death {
		return
	}
	o.engine = userEngine

	// Delphi: 奴隶跟随/传送/叛变（ObjMon.pas:468-497）
	var followMaster *PlayObject
	if o.PlayerMasterID != 0 {
		followMaster = o.slaveFollow(userEngine, now)
		if o.Ghost || o.Death {
			return
		}
	}

	// Delphi TSoccerBall（ObjMon2.pas:320-357）：可推动物体——不搜索目标、不受状态影响，
	// m_boSuperMan 每 tick 回满 HP（ObjBase.pas:3712-3716），被踢才滚动。
	if o.AIBehavior == AISoccerBall {
		o.WAbil.HP = uint16(o.MaxHP)
		o.runSoccerRoll(now)
		return
	}

	// 状态效果 tick（所有对象都需要，包括石化中的怪物）
	poisonExpired := false
	for i := range 12 {
		if o.StatusTimeArr[i] > 0 {
			o.StatusTimeArr[i]--
			if o.StatusTimeArr[i] == 0 && (i == POISON_DECHEALTH || i == POISON_DAMAGEARMOR) {
				poisonExpired = true
			}
		}
	}
	if poisonExpired {
		o.broadcastCharacterStatus()
	}
	// Delphi: 绿毒可致死 (ObjBase.pas:4261)
	if o.StatusTimeArr[POISON_DECHEALTH] > 0 && !o.StoneMode {
		// Delphi: 绿毒每跳动物肉质 -1000（ObjBase.pas:4260）
		if o.Animal {
			o.MeatQuality -= 1000
			if o.MeatQuality < 0 {
				o.MeatQuality = 0
			}
		}
		dmg := o.GreenPoisonDamage
		if dmg < 1 {
			dmg = 2
		}
		hp := int(o.WAbil.HP) - dmg
		if hp <= 0 {
			o.WAbil.HP = 0
			o.Death = true
			o.DeathTick = now
			if o.envir != nil {
				o.envir.broadcastDeathMsg(o.BaseObject, o.ID, o.CurrX, o.CurrY, o.Dir, true)
			}
			if userEngine != nil {
				userEngine.awardExpForMonster(o, server)
			}
			return
		}
		o.WAbil.HP = uint16(hp)
	}

	// Delphi: 石化状态跳过 AI（POISON_STONE 状态效果）
	if o.StatusTimeArr[POISON_STONE] > 0 || now < o.holySeizeUntil || now < o.lionRoarUntil {
		return
	}

	// 石化伏击期间只检查唤醒条件，解封后再进入常规索敌。
	if o.StoneMode {
		o.checkStoneAwakening()
		return
	}

	if int(o.WAbil.HP) < o.MaxHP {
		regenInterval := int64(6000)
		regenDivisor := 75
		if o.engine != nil && o.engine.Config != nil {
			regenInterval = o.engine.Config.GetMonHPRegenInterval()
			regenDivisor = o.engine.Config.GetMonHPRegenDivisor()
		}
		if now-o.lastRegenTick >= regenInterval {
			o.lastRegenTick = now
			regen := o.MaxHP/regenDivisor + 1
			hp := min(int(o.WAbil.HP)+regen, o.MaxHP)
			o.WAbil.HP = uint16(hp)
		}
	}

	overlapInterval := int64(3000)
	if o.engine != nil && o.engine.Config != nil {
		overlapInterval = o.engine.Config.GetOverlapThinkInterval()
	}
	if now-o.lastThinkTick >= overlapInterval {
		o.lastThinkTick = now
		// Delphi dup mode (ObjMon.pas:359-381)：本格 GetXYObjCount >= 2 → 随机方向逃逸。
		if o.envir != nil {
			self := o.self()
			overlapped := false
			for _, obj := range o.envir.GetRangeObjects(o.CurrX, o.CurrY, 0) {
				if obj != self && blocksMovement(obj) {
					overlapped = true
					break
				}
			}
			if overlapped {
				dir := rand.Intn(8)
				if o.WalkTo(dir) {
					o.SendRefMsg(RM_WALK, dir, o.CurrX, o.CurrY, "")
				}
			}
		}
	}

	// 玩家宠物始终走主从索敌（不受守卫/被动 AI 限制），不进入安全区固定炮台逻辑。
	if o.PlayerMasterID != 0 {
		o.searchTarget(now, userEngine)
		o.validateTarget(now)
	} else {
		// 守卫使用独立索敌与攻击流程：
		//   AIGuardMelee（Race 11 TSuperGuard）近战砍怪物/红名；
		//   AIGuard（Race 20/112 TArcherGuard）远程固定炮台。
		if o.AIBehavior == AIGuard || o.AIBehavior == AIGuardMelee {
			o.runGuardAI(server, now)
			return
		}
		// AIPassive（Race 51/80）不主动搜索目标，仅通过 OnStruck 获得；
		// AITrainer（Race 55）为沙袋，不搜索不攻击。
		if o.AIBehavior != AIPassive && o.AIBehavior != AITrainer {
			o.searchTarget(now, userEngine)
		}
		o.validateTarget(now)
	}

	if o.TargetID != 0 {
		target := userEngine.GetPlayer(o.TargetID)
		if target == nil || target.Death || target.Ghost {
			if monTarget := userEngine.GetMonster(o.TargetID); monTarget != nil && !monTarget.Death {
				o.attackMonsterTarget(server, monTarget, now)
			} else {
				o.TargetID = 0
			}
			return
		}
		dx := abs(target.CurrX - o.CurrX)
		dy := abs(target.CurrY - o.CurrY)
		dist := max(dy, dx)

		if userEngine != nil && userEngine.Lua != nil && userEngine.Lua.OnMonsterAI(server, o, target, dist, now) {
			return
		}

		switch o.AIBehavior {
		case AIMelee:
			if dist <= 1 {
				o.meleeAttack(server, target, now)
			} else {
				o.chaseTarget(target.BaseObject, now)
			}
		case AIRanged:
			rangedDist := 5
			if o.engine != nil && o.engine.Config != nil {
				rangedDist = o.engine.Config.GetRangedDistance()
			}
			if dist <= 1 {
				o.meleeAttack(server, target, now)
			} else if dist <= rangedDist && o.envir.CanFlyLine(o.CurrX, o.CurrY, target.CurrX, target.CurrY) {
				if now-o.HitTick > o.AttackSpeed {
					o.HitTick = now
					o.Dir = dirToward(o.CurrX, o.CurrY, target.CurrX, target.CurrY)
					spd := max(target.SpeedPoint, 1)
					if rand.Intn(spd) < o.HitPoint {
						damage := o.calcMonsterDamage(target.BaseObject)
						o.applyMonsterDamageToPlayer(server, target, damage, now)
						o.FocusTick = now
					}
					o.SendRefMsg(RM_HIT, o.Dir, o.CurrX, o.CurrY, "")
				}
			} else {
				o.chaseTarget(target.BaseObject, now)
			}
		case AIFlee:
			// Delphi TChickenDeer (ObjMon.pas:542-598)：计算远离方向 5 格目标点，跑到位
			if o.StatusTimeArr[POISON_DONTMOVE] > 0 {
				break
			}
			if o.fleeTargetX == 0 && o.fleeTargetY == 0 || now > o.fleeExpireTick {
				fleeDir := dirToward(target.CurrX, target.CurrY, o.CurrX, o.CurrY)
				fdx, fdy := dirToOffset(fleeDir)
				o.fleeTargetX = o.CurrX + fdx*5
				o.fleeTargetY = o.CurrY + fdy*5
				o.fleeExpireTick = now + 5000
			}
			if now-o.WalkTick >= o.WalkSpeed {
				o.WalkTick = now
				if o.CurrX == o.fleeTargetX && o.CurrY == o.fleeTargetY {
					o.fleeTargetX, o.fleeTargetY = 0, 0
					break
				}
				dir := dirToward(o.CurrX, o.CurrY, o.fleeTargetX, o.fleeTargetY)
				if o.WalkTo(dir) {
					o.SendRefMsg(RM_WALK, dir, o.CurrX, o.CurrY, "")
				} else {
					for i := 1; i < 8; i++ {
						altDir := (dir + i) % 8
						if o.WalkTo(altDir) {
							o.SendRefMsg(RM_WALK, altDir, o.CurrX, o.CurrY, "")
							break
						}
					}
				}
			}
		case AIArea:
			// Delphi TRonObject: 目标在6格内 → AroundAttack（1格半径AoE）
			if o.envir == nil {
				return
			}
			areaDist := 6
			if o.engine != nil && o.engine.Config != nil {
				areaDist = o.engine.Config.GetAreaDistance()
			}
			if dist <= areaDist && now-o.HitTick > o.AttackSpeed {
				o.HitTick = now
				for a_dy := -1; a_dy <= 1; a_dy++ {
					for a_dx := -1; a_dx <= 1; a_dx++ {
						tx, ty := o.CurrX+a_dx, o.CurrY+a_dy
						obj := o.envir.GetMovingObject(tx, ty)
						if obj == nil {
							continue
						}
						if p, ok := obj.(*PlayObject); ok && !p.Death && !p.Ghost {
							damage := o.calcMonsterDamage(p.BaseObject)
							o.applyMonsterDamageToPlayer(server, p, damage, now)
						}
					}
				}
				o.Dir = dirToward(o.CurrX, o.CurrY, target.CurrX, target.CurrY)
				o.FocusTick = now
				o.SendRefMsg(RM_HIT, o.Dir, o.CurrX, o.CurrY, "")
			} else if dist > areaDist {
				o.chaseTarget(target.BaseObject, now)
			}
		case AISummoner:
			if dist <= 1 {
				o.magicMeleeAttack(server, target, now)
			} else {
				o.chaseTarget(target.BaseObject, now)
			}
			summonMaxMinions := 3
			if o.engine != nil && o.engine.Config != nil {
				summonMaxMinions = o.engine.Config.GetSummonMaxMinions()
			}
			if o.slaveName != "" && now-o.lastSummonTick > 10000 {
				live := userEngine.countLiveChildren(o.ID)
				if live < summonMaxMinions {
					o.lastSummonTick = now
					for i := live; i < summonMaxMinions; i++ {
						x := o.CurrX + rand.Intn(5) - 2
						y := o.CurrY + rand.Intn(5) - 2
						if child := userEngine.SpawnMonsterByName(o.MapName, x, y, o.slaveName, now); child != nil {
							child.MasterID = o.ID
							child.TargetID = o.TargetID
						}
					}
				}
			}
			// Delphi TScultureKingMonster danger level mechanic
			if o.dangerLevel > 0 && o.MaxHP > 0 &&
				int64(o.dangerLevel) > int64(o.WAbil.HP)*5/int64(o.MaxHP) {
				o.dangerLevel--
				o.callSlave(userEngine, now)
			}
			if int(o.WAbil.HP) >= o.MaxHP {
				o.dangerLevel = 5
			}
		case AIPassive:
			// 被动型：有目标时正常追击/攻击（目标仅来自 OnStruck）
			if dist <= 1 {
				o.meleeAttack(server, target, now)
			} else {
				o.chaseTarget(target.BaseObject, now)
			}
		default:
			o.runExtendedAI(server, userEngine, target, dist, now)
		}
	} else {
		if o.PlayerMasterID != 0 {
			if followMaster != nil && !o.FixedHide {
				o.chaseTarget(followMaster.BaseObject, now)
			}
			return
		}
		// Delphi TFrostTiger（ObjMon3.pas:1231-1235）：无目标→进入隐身伏击；
		// 隐身中原地不动（Delphi 移动会破隐，ObjBase.pas:2061）。
		if o.AIBehavior == AIFrostTiger {
			if o.StatusTimeArr[STATE_TRANSPARENT] == 0 {
				o.enterAmbush(server)
			}
			return
		}
		// 训练师：无目标时周期汇报伤害统计（Delphi TTrainer.Run，ObjNpc.pas:2663-2676）
		if o.AIBehavior == AITrainer {
			o.checkTrainingReport(server, now)
			return
		}
		// 潜地/固定/定身怪物无目标时不闲逛
		if o.FixedHide || o.StickMode || o.StatusTimeArr[POISON_DONTMOVE] > 0 {
			// Delphi TStickMonster/TCentipedeKingMonster：出土状态下丢失目标 → 回潜
			if o.StickMode && !o.FixedHide && (o.AIBehavior == AIBurrow || o.AIBehavior == AICentiKing) {
				o.FixedHide = true
				o.SendRefMsg(RM_DIGDOWN, 0, o.CurrX, o.CurrY, "")
			}
			return
		}
		if now-o.WalkTick > o.WalkSpeed {
			// Delphi m_boWalkWaitLocked：突发-休息循环
			if o.walkWaitLocked {
				if now-o.walkWaitTick >= o.WalkWait {
					o.walkWaitLocked = false
				} else {
					return
				}
			}
			if rand.Intn(20) == 0 {
				o.WalkTick = now
				o.walkCount++
				if o.WalkStep > 0 && o.walkCount > o.WalkStep {
					o.walkCount = 0
					o.walkWaitLocked = true
					o.walkWaitTick = now
				} else if rand.Intn(4) == 0 {
					o.TurnTo(rand.Intn(8))
				} else {
					if o.monsterWalkTo(o.Dir, userEngine) {
						o.SendRefMsg(RM_WALK, o.Dir, o.CurrX, o.CurrY, "")
					}
				}
			}
		}
	}
}

func (o *MonsterObject) calcMonsterDamage(target *BaseObject) int {
	return meleeDamage(target, getRPow(int(o.WAbil.DC)))
}

// calcMonsterMagicDamage 按魔御减伤。神兽普攻取魔法属性，原有怪物法术取攻击属性。
func (o *MonsterObject) calcMonsterMagicDamage(target *BaseObject) int {
	power := o.WAbil.DC
	if o.meleeDamageType == protocol.StruckMagic {
		power = o.WAbil.MC
	}
	return max(0, getRPow(int(power))-getRPow(int(target.WAbil.MAC)))
}

// calcMeleeDamage 让玩家和怪物目标按同一种普攻类型结算减伤。
func (o *MonsterObject) calcMeleeDamage(target *BaseObject) int {
	if o.meleeDamageType == protocol.StruckMagic {
		return o.calcMonsterMagicDamage(target)
	}
	return o.calcMonsterDamage(target)
}

// magicMeleeAttack — 相邻魔法近战（祖玛教主 Attack：DC 掷骰、魔法减伤路径）。
func (o *MonsterObject) magicMeleeAttack(server *netserver.TCPServer, target *PlayObject, now int64) {
	if now-o.HitTick < o.AttackSpeed {
		return
	}
	o.HitTick = now
	o.Dir = dirToward(o.CurrX, o.CurrY, target.CurrX, target.CurrY)
	if IsSafeZone(o.envir, target.CurrX, target.CurrY) {
		return
	}
	spd := max(target.SpeedPoint, 1)
	if rand.Intn(spd) >= o.HitPoint {
		o.SendRefMsg(RM_HIT, o.Dir, o.CurrX, o.CurrY, "")
		return
	}
	damage := o.calcMonsterMagicDamage(target.BaseObject)
	o.applyMonsterDamageToPlayer(server, target, damage, now)
	o.FocusTick = now
	o.SendRefMsg(RM_HIT, o.Dir, o.CurrX, o.CurrY, "")
}

// callSlave — Delphi TScultureKingMonster.CallSlave (ObjMon.pas:1490)：
// 一次生成 6-11 只祖玛随从（存活上限 30），优先生成于面前格。
func (o *MonsterObject) callSlave(e *UserEngine, now int64) {
	if e == nil || o.envir == nil {
		return
	}
	zumaMaxSlaves := 30
	if e.Config != nil {
		zumaMaxSlaves = e.Config.GetZumaMaxSlaves()
	}
	names := []string{"祖玛雕像", "祖玛卫士", "祖玛弓箭手"}
	count := 6 + rand.Intn(6)
	fdx, fdy := dirToOffset(o.Dir)
	for range count {
		if e.countLiveChildren(o.ID) >= zumaMaxSlaves {
			break
		}
		x, y := o.CurrX+fdx, o.CurrY+fdy
		if !o.envir.CanWalk(x, y) {
			placed := false
			for range 8 {
				tx := o.CurrX + rand.Intn(3) - 1
				ty := o.CurrY + rand.Intn(3) - 1
				if o.envir.CanWalk(tx, ty) {
					x, y = tx, ty
					placed = true
					break
				}
			}
			if !placed {
				continue
			}
		}
		e.spawnChild(o, names[rand.Intn(len(names))], x, y, now)
	}
	log.Logf(log.LevelInfo, "Monster", "%s called Zuma slaves", o.Name)
}

// initAITimers — 初始化 AI 计时器为 now 附近（Delphi 出生错峰：
// m_dwHitTick/m_dwWalkTick := GetTickCount - Random(3000)，防止首 tick 齐射）。
func (o *MonsterObject) initAITimers(now int64, cfg *ServerConfig) {
	o.spawnTick = now
	o.SearchTick = now
	o.WalkTick = now - rand.Int63n(3000)
	o.HitTick = now - rand.Int63n(3000)
	o.lastRegenTick = now
	o.lastThinkTick = now
	o.lastSummonTick = now
	o.attickTick = now
	searchInterval := int64(3000)
	searchRand := int64(2000)
	if cfg != nil {
		searchInterval = cfg.GetSearchInterval()
		searchRand = cfg.GetSearchRand()
	}
	o.searchInterval = searchInterval + rand.Int63n(searchRand)
}

func (o *MonsterObject) applyMonsterDamageToPlayer(server *netserver.TCPServer, target *PlayObject, damage int, now int64) {
	if IsSafeZone(o.envir, target.CurrX, target.CurrY) {
		return
	}
	target.LastHiterID = o.ID
	target.LastHiterTick = now
	if o.AIBehavior == AILevelingSkeleton {
		o.gainPetXP(damage / 10)
	}

	cfg := &ServerConfig{}
	if target.Engine != nil && target.Engine.Config != nil {
		cfg = target.Engine.Config
	}
	damage = target.struckDamage(server, damage, false, cfg)
	if damage == 0 {
		return
	}

	hp := int(target.WAbil.HP)
	hp -= damage
	if hp < 0 {
		hp = 0
	}
	target.WAbil.HP = uint16(hp)

	// Delphi 仅当伤害>0 才下发 SM_STRUCK（ObjBase.pas:5470）；
	// 携带受击后 HP/MaxHP（ObjBase.pas:5508-5518）。
	if damage > 0 && o.envir != nil {
		o.envir.broadcastStruckMsg(target.BaseObject, o.ID, int(target.WAbil.HP), int(target.WAbil.MaxHP), damage, o.meleeDamageType)
		// 受击开启血条（Go 配置 showHPOnStruck，默认开启；
		// Delphi 原版无此行为，仅心灵启示开启）。致死伤害不开。
		if hp > 0 && o.engine != nil && o.engine.Config != nil && o.engine.Config.GetShowHPOnStruck() {
			target.StruckOpenHealth()
		}
		// 被"心灵启示"标记的目标同步血量（ObjBase.pas:2239-2249）。
		if target.ShowHP {
			o.envir.broadcastRefMsg(target.BaseObject, RM_HEALTHSPELLCHANGED, target.ID, int(target.WAbil.HP), int(target.WAbil.MP), int(target.WAbil.MaxHP))
		}
	}

	if hp <= 0 {
		// Delphi: 复活戒指 (ObjBase.pas:3753-3763)
		if target.HasRevival {
			target.HasRevival = false
			target.WAbil.HP = target.WAbil.MaxHP / 2
			target.damageRevivalRings(server)
			target.sendHealthSpell(server)
			return
		}
		target.Death = true
		target.deathTick = now
		if o.envir != nil {
			o.envir.broadcastDeathMsg(target.BaseObject, target.ID, target.CurrX, target.CurrY, target.Dir, true)
		}
		// 被怪物击杀：掉装备（Delphi boKillByMonstDropUseItem=True）。
		target.DropDeathItems(server, true)
		log.Logf(log.LevelInfo, "Combat", "%s killed %s", o.Name, target.Name)
	} else {
		target.sendHealthSpell(server)
	}
}

func (o *MonsterObject) chaseTarget(target *BaseObject, now int64) {
	if o.StickMode || o.StatusTimeArr[POISON_DONTMOVE] > 0 {
		return
	}
	if now-o.WalkTick < o.WalkSpeed {
		return
	}
	// Delphi m_boWalkWaitLocked：突发-休息循环
	if o.walkWaitLocked {
		if now-o.walkWaitTick >= o.WalkWait {
			o.walkWaitLocked = false
		} else {
			return
		}
	}
	o.walkCount++
	if o.WalkStep > 0 && o.walkCount > o.WalkStep {
		o.walkCount = 0
		o.walkWaitLocked = true
		o.walkWaitTick = now
		return
	}
	o.WalkTick = now

	dir := dirToward(o.CurrX, o.CurrY, target.CurrX, target.CurrY)
	if o.monsterWalkTo(dir, o.engine) {
		o.SendRefMsg(RM_WALK, dir, o.CurrX, o.CurrY, "")
		return
	}
	// Delphi: n20 := Random(3)，顺/逆时针随机绕行
	clockwise := rand.Intn(3) != 0
	for i := range 7 {
		var altDir int
		if clockwise {
			altDir = (dir + i + 1) % 8
		} else {
			altDir = (dir - i - 1 + 8) % 8
		}
		if o.monsterWalkTo(altDir, o.engine) {
			o.SendRefMsg(RM_WALK, altDir, o.CurrX, o.CurrY, "")
			return
		}
	}
}

func (o *MonsterObject) meleeAttack(server *netserver.TCPServer, target *PlayObject, now int64) {
	if now-o.HitTick < o.AttackSpeed {
		return
	}
	o.HitTick = now
	o.Dir = dirToward(o.CurrX, o.CurrY, target.CurrX, target.CurrY)
	if IsSafeZone(o.envir, target.CurrX, target.CurrY) {
		return
	}
	// Delphi: Random(SpeedPoint) < HitPoint → 命中
	spd := max(target.SpeedPoint, 1)
	if rand.Intn(spd) >= o.HitPoint {
		o.SendRefMsg(RM_HIT, o.Dir, o.CurrX, o.CurrY, "")
		return
	}
	damage := o.calcMeleeDamage(target.BaseObject)
	o.applyMonsterDamageToPlayer(server, target, damage, now)
	o.FocusTick = now
	o.SendRefMsg(RM_HIT, o.Dir, o.CurrX, o.CurrY, "")
}

// checkStoneAwakening 按 ObjMon.pas 的两格触发规则解封，普通石化怪唤醒七格内的同类。
func (o *MonsterObject) checkStoneAwakening() {
	if o.envir == nil {
		return
	}
	for _, obj := range o.envir.GetRangeObjects(o.CurrX, o.CurrY, 2) {
		p, ok := obj.(*PlayObject)
		if !ok || p.Death || p.Ghost || p.AdminMode || p.ObMode || p.SuperManMode || (p.Hidden && o.CoolEye == 0) {
			continue
		}
		o.meltStone()
		if o.Race == 101 {
			for _, nearby := range o.envir.GetRangeObjects(o.CurrX, o.CurrY, 7) {
				if mon, ok := nearby.(*MonsterObject); ok && mon.Race == 101 && mon.StoneMode && !mon.Death && !mon.Ghost {
					mon.meltStone()
				}
			}
		}
		return
	}
}

// meltStone 清除伏击状态，并向视野内的玩家广播解封动作。
func (o *MonsterObject) meltStone() {
	o.StoneMode = false
	o.envir.broadcastRefMsg(o.BaseObject, RM_DIGUP, o.ID, o.Dir, o.CurrX, o.CurrY)
}

// searchTarget 从视野范围内选取可攻击的目标。
func (o *MonsterObject) searchTarget(now int64, userEngine *UserEngine) {
	// Delphi IsProperTarget（ObjBase.pas:21344-21373）：奴隶目标受主人约束
	if o.PlayerMasterID != 0 {
		o.searchTargetAsSlave(now, userEngine)
		return
	}

	hasTarget := o.TargetID != 0
	searchNoTarget := int64(1000)
	searchHasTarget := int64(8000)
	if o.engine != nil && o.engine.Config != nil {
		searchNoTarget = o.engine.Config.GetSearchNoTarget()
		searchHasTarget = o.engine.Config.GetSearchHasTarget()
	}
	interval := searchNoTarget
	if hasTarget {
		interval = o.searchInterval
		if interval <= 0 {
			interval = searchHasTarget
		}
	}
	if now-o.SearchTick <= interval {
		return
	}
	o.SearchTick = now

	if o.envir == nil {
		return
	}

	vr := o.ViewRange
	if vr <= 0 {
		vr = 5
		if o.engine != nil && o.engine.Config != nil {
			vr = o.engine.Config.GetDefaultViewRange()
		}
	}
	// CoolEye 用于判定能否识破隐身，索敌范围由视野半径决定。
	objs := o.envir.GetRangeObjects(o.CurrX, o.CurrY, vr)
	var best *PlayObject
	bestDist := 999999
	for _, obj := range objs {
		p, ok := obj.(*PlayObject)
		if !ok || p.Ghost || p.Death || IsSafeZone(o.envir, p.CurrX, p.CurrY) {
			continue
		}
		// F11: GM 不可被攻击；管理员/隐身/无敌模式同样不被怪物锁定
		//（Delphi m_boAdminMode/m_boObMode/m_boSuperMan）。
		if p.Permission > 9 || p.AdminMode || p.ObMode || p.SuperManMode {
			continue
		}
		// CoolEye > player level: always detect invisible; otherwise probabilistic
		if p.Hidden && o.CoolEye <= int(p.WAbil.Level) && rand.Intn(100) >= o.CoolEye {
			continue
		}
		d := abs(p.CurrX-o.CurrX) + abs(p.CurrY-o.CurrY)
		if d < bestDist {
			bestDist = d
			best = p
		}
	}
	if best != nil {
		if o.TargetID != best.ID {
			// 新目标从本次锁定开始计时，避免继承上一场战斗的超时状态。
			o.FocusTick = now
		}
		o.TargetID = best.ID
		return
	}

	if o.CrazyMode || o.NastyMode {
		var bestMon *MonsterObject
		bestMonDist := 999999
		for _, obj := range objs {
			m, ok := obj.(*MonsterObject)
			if !ok || m.Ghost || m.Death || m.ID == o.ID {
				continue
			}
			if m.MasterID == o.ID || o.MasterID == m.ID {
				continue
			}
			d := abs(m.CurrX-o.CurrX) + abs(m.CurrY-o.CurrY)
			if d < bestMonDist {
				bestMonDist = d
				bestMon = m
			}
		}
		if bestMon != nil {
			o.TargetID = bestMon.ID
		}
	}
}

// validateTarget 清除已经失效的战斗目标。
func (o *MonsterObject) validateTarget(now int64) {
	if o.TargetID == 0 {
		return
	}
	focusTimeout := int64(30000)
	targetLossDist := 15
	if o.engine != nil && o.engine.Config != nil {
		focusTimeout = o.engine.Config.GetTargetFocusTimeout()
		targetLossDist = o.engine.Config.GetTargetLossDist()
	}
	if o.FocusTick > 0 && now-o.FocusTick > focusTimeout {
		o.TargetID = 0
		return
	}
	obj := o.envir.getObjectByID(o.TargetID)
	target := objectBase(obj)
	if target == nil || target.Ghost || target.Death {
		o.TargetID = 0
		return
	}
	// Delphi 比较地图实例。刷怪配置和角色存档可能使用不同大小写的地图编号。
	if target.envir != o.envir {
		o.TargetID = 0
		return
	}
	if _, isPlayer := obj.(*PlayObject); isPlayer && IsSafeZone(o.envir, target.CurrX, target.CurrY) {
		o.TargetID = 0
		// 下次执行 AI 时重新索敌，无需等待旧目标的搜索间隔。
		o.SearchTick = 0
		return
	}
	// 曼哈顿距离超过上限时丢失目标。
	dx := abs(target.CurrX - o.CurrX)
	dy := abs(target.CurrY - o.CurrY)
	if dx+dy > targetLossDist {
		o.TargetID = 0
	}
}

// teleportToMaster 将宠物瞬移到主人身旁可用格位，并在旧地图广播消失、新地图广播出现。
func (o *MonsterObject) teleportToMaster(master *PlayObject) bool {
	if master == nil || master.envir == nil {
		return false
	}
	env := master.envir
	bdx, bdy := dirToOffset((master.Dir + 4) % 8)
	tx, ty := master.CurrX+bdx, master.CurrY+bdy
	placed := env.CanWalkEx(tx, ty, true)
	if !placed {
		// 先按 1..3 圈确定性扫描身旁空位，避免密集传送点随机重试失败。
		for r := 1; r <= 3 && !placed; r++ {
			for dy := -r; dy <= r && !placed; dy++ {
				for dx := -r; dx <= r; dx++ {
					if max(abs(dx), abs(dy)) != r {
						continue
					}
					rx, ry := master.CurrX+dx, master.CurrY+dy
					if env.CanWalkEx(rx, ry, true) {
						tx, ty = rx, ry
						placed = true
						break
					}
				}
			}
		}
	}
	if !placed {
		return false
	}
	if o.envir != nil {
		o.envir.RemoveObject(o.CurrX, o.CurrY, OS_MOVINGOBJECT, o)
		o.envir.broadcastRefMsg(o.BaseObject, RM_DISAPPEAR, o.ID, 0, 0, 0)
	}
	o.TargetID = 0
	o.MapName = master.MapName
	o.CurrX, o.CurrY = tx, ty
	o.envir = env
	env.AddObject(tx, ty, OS_MOVINGOBJECT, o)
	o.SendRefMsg(RM_TURN, o.Dir, o.CurrX, o.CurrY, o.Name)
	return true
}

// slaveFollow 处理脱离主人和远距瞬移，返回需要步行跟随的主人。
func (o *MonsterObject) slaveFollow(e *UserEngine, now int64) *PlayObject {
	// 祈祷生效宝宝叛变（Delphi g_dwSpiritMutinyTick 生效期，
	// M2Share.pas:1509）：宠物脱离主人变为野怪。
	// 最小闭环：复用"主人死亡 → 叛变"既有通路（主从纽带清除后
	// 按普通野怪索敌）；Delphi 叛变期结束后恢复跟随的语义不实装。
	e.mu.RLock()
	mutiny := e.SpiritMutinyTick > now
	e.mu.RUnlock()
	if mutiny {
		o.PlayerMasterID = 0
		o.TargetID = 0
		return nil
	}
	master := e.GetPlayer(o.PlayerMasterID)
	if master == nil || master.Ghost {
		o.PlayerMasterID = 0
		return nil
	}
	if master.Death {
		o.PlayerMasterID = 0
		o.TargetID = 0
		return nil
	}
	if o.SlaveRelax {
		return nil
	}
	followDist, teleportDist := 3, 20
	if o.engine != nil && o.engine.Config != nil {
		followDist = o.engine.Config.GetSlaveFollowDist()
		teleportDist = o.engine.Config.GetSlaveTeleportDist()
	}
	if master.MapName == o.MapName {
		dist := max(abs(master.CurrX-o.CurrX), abs(master.CurrY-o.CurrY))
		if dist <= followDist {
			return nil
		}
		if dist <= teleportDist {
			return master
		}
	}
	o.teleportToMaster(master)
	return nil
}

// searchTargetAsSlave 让宠物在攻击状态下优先护主/协战，并主动搜索周围敌对野怪。
func (o *MonsterObject) searchTargetAsSlave(now int64, userEngine *UserEngine) {
	if o.SlaveRelax {
		o.TargetID = 0
		return
	}
	hasTarget := o.TargetID != 0
	searchNoTarget := int64(1000)
	searchHasTarget := int64(8000)
	if o.engine != nil && o.engine.Config != nil {
		searchNoTarget = o.engine.Config.GetSearchNoTarget()
		searchHasTarget = o.engine.Config.GetSearchHasTarget()
	}
	interval := searchNoTarget
	if hasTarget {
		interval = o.searchInterval
		if interval <= 0 {
			interval = searchHasTarget
		}
	}
	if now-o.SearchTick <= interval {
		return
	}
	o.SearchTick = now

	if o.envir == nil {
		return
	}
	master := userEngine.GetPlayer(o.PlayerMasterID)
	if master == nil || master.Death || master.Ghost {
		return
	}

	tryAssignTarget := func(targetID int32) bool {
		if targetID == 0 || targetID == master.ID || targetID == o.ID {
			return false
		}
		obj := o.envir.getObjectByID(targetID)
		if mon, ok := obj.(*MonsterObject); ok {
			if mon.PlayerMasterID == master.ID || mon.IsSafeZoneGuard || mon.IsStructure || mon.AIBehavior == AITrainer {
				return false
			}
		}
		if target := objectBase(obj); target != nil && !target.Death && !target.Ghost &&
			!IsSafeZone(o.envir, target.CurrX, target.CurrY) {
			if o.TargetID != target.ID {
				o.FocusTick = now
			}
			o.TargetID = target.ID
			return true
		}
		return false
	}

	// 1. 优先反击攻击主人的敌人
	if master.LastHiterID != 0 && now-master.LastHiterTick < 10000 {
		if tryAssignTarget(master.LastHiterID) {
			return
		}
	}
	// 2. 协助攻击主人正在攻打的目标
	if master.LastTargetID != 0 && now-master.LastTargetTick < 10000 {
		if tryAssignTarget(master.LastTargetID) {
			return
		}
	}
	// 3. 安全区内不主动挑起战斗；野外主动索敌视野内最近的野怪
	if IsSafeZone(o.envir, o.CurrX, o.CurrY) {
		return
	}
	vr := o.ViewRange
	if vr <= 0 {
		vr = 8
		if o.engine != nil && o.engine.Config != nil {
			vr = max(vr, o.engine.Config.GetDefaultViewRange())
		}
	}
	var bestMon *MonsterObject
	bestDist := 999999
	for _, obj := range o.envir.GetRangeObjects(o.CurrX, o.CurrY, vr) {
		m, ok := obj.(*MonsterObject)
		if !ok || m.Ghost || m.Death || m.ID == o.ID {
			continue
		}
		if m.PlayerMasterID != 0 || m.IsSafeZoneGuard || m.IsStructure ||
			m.AIBehavior == AIGuard || m.AIBehavior == AIGuardMelee || m.AIBehavior == AITrainer || m.AIBehavior == AISoccerBall ||
			m.FixedHide || m.StoneMode || m.Hidden {
			continue
		}
		if IsSafeZone(o.envir, m.CurrX, m.CurrY) {
			continue
		}
		d := abs(m.CurrX-o.CurrX) + abs(m.CurrY-o.CurrY)
		if d < bestDist {
			bestDist = d
			bestMon = m
		}
	}
	if bestMon != nil {
		if o.TargetID != bestMon.ID {
			o.FocusTick = now
		}
		o.TargetID = bestMon.ID
	}
}

// monsterWalkTo — 怪物专用移动：危险地形检查 + 主人面前阻挡（Delphi WalkTo 守卫）。
func (o *MonsterObject) monsterWalkTo(dir int, e *UserEngine) bool {
	dx, dy := dirToOffset(dir)
	newX, newY := o.CurrX+dx, o.CurrY+dy
	if o.envir != nil && !o.envir.CanSafeWalk(newX, newY) {
		return false
	}
	if o.PlayerMasterID != 0 && e != nil {
		if master := e.GetPlayer(o.PlayerMasterID); master != nil {
			fdx, fdy := dirToOffset(master.Dir)
			if newX == master.CurrX+fdx && newY == master.CurrY+fdy {
				return false
			}
		}
	}
	return o.WalkTo(dir)
}

func dirToward(fromX, fromY, toX, toY int) int {
	dx := toX - fromX
	dy := toY - fromY

	sx, sy := 0, 0
	if dx > 0 {
		sx = 1
	} else if dx < 0 {
		sx = -1
	}
	if dy > 0 {
		sy = 1
	} else if dy < 0 {
		sy = -1
	}

	switch {
	case sx == 0 && sy == -1:
		return 0
	case sx == 1 && sy == -1:
		return 1
	case sx == 1 && sy == 0:
		return 2
	case sx == 1 && sy == 1:
		return 3
	case sx == 0 && sy == 1:
		return 4
	case sx == -1 && sy == 1:
		return 5
	case sx == -1 && sy == 0:
		return 6
	case sx == -1 && sy == -1:
		return 7
	}
	return 0
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func (o *MonsterObject) attackMonsterTarget(server *netserver.TCPServer, target *MonsterObject, now int64) {
	dx := abs(target.CurrX - o.CurrX)
	dy := abs(target.CurrY - o.CurrY)
	dist := max(dy, dx)

	canAttack := dist <= 1
	if !canAttack && o.envir != nil {
		switch o.AIBehavior {
		case AIRanged, AIDualAxe, AISpit:
			rangedDist := 5
			if o.engine != nil && o.engine.Config != nil {
				rangedDist = o.engine.Config.GetRangedDistance()
			}
			if dist <= rangedDist && o.envir.CanFlyLine(o.CurrX, o.CurrY, target.CurrX, target.CurrY) {
				canAttack = true
			}
		}
	}

	if canAttack {
		if now-o.HitTick > o.AttackSpeed {
			o.HitTick = now
			o.Dir = dirToward(o.CurrX, o.CurrY, target.CurrX, target.CurrY)
			o.strikeMonsterTarget(server, target, now)
			o.SendRefMsg(RM_HIT, o.Dir, o.CurrX, o.CurrY, "")
			o.FocusTick = now
		}
	} else {
		o.chaseTarget(target.BaseObject, now)
	}
}

// strikeMonsterTarget 对怪物目标执行一次近战命中判定与伤害结算（含死亡广播）。
func (o *MonsterObject) strikeMonsterTarget(server *netserver.TCPServer, target *MonsterObject, now int64) {
	if target.StoneMode {
		return
	}
	spd := max(target.SpeedPoint, 1)
	if rand.Intn(spd) >= o.HitPoint {
		return
	}
	damage := o.calcMeleeDamage(target.BaseObject)
	if int(target.WAbil.HP) <= damage {
		target.WAbil.HP = 0
	} else {
		target.WAbil.HP -= uint16(damage)
	}
	// Delphi: 物理被击动物肉质 -rand(300)（TAnimalObject.Struck，
	// ObjBase.pas:2807-2811），怪物互殴同规则。
	if damage > 0 && target.Animal && o.meleeDamageType == protocol.StruckPhysical {
		target.MeatQuality -= rand.Intn(300)
		if target.MeatQuality < 0 {
			target.MeatQuality = 0
		}
	}
	if damage > 0 {
		target.OnStruck(o.ID, now, o.engine, o.meleeDamageType != protocol.StruckPhysical)
		if o.envir != nil {
			o.envir.broadcastRefMsg(target.BaseObject, RM_HEALTHSPELLCHANGED, target.ID, int(target.WAbil.HP), int(target.WAbil.MP), int(target.WAbil.MaxHP))
		}
	}
	if o.PlayerMasterID != 0 {
		target.LastHiterID = o.PlayerMasterID
	} else {
		target.LastHiterID = o.ID
	}
	target.LastHiterTick = now
	if target.WAbil.HP == 0 {
		target.Death = true
		target.DeathTick = now
		if o.envir != nil {
			o.envir.broadcastDeathMsg(target.BaseObject, target.ID, target.CurrX, target.CurrY, target.Dir, true)
		}
		if o.engine != nil && o.PlayerMasterID != 0 && server != nil {
			o.engine.awardExpForMonster(target, server)
		}
	}
}
