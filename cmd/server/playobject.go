// 处理玩家行为、消息和游戏状态。
// 本文件处理玩家对象的移动、战斗、视野和地图切换。
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strconv"
	"time"

	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

// sendCtrl 发送控制消息（+GOOD/+FAIL），附带时间戳（Delphi ObjBase.pas:4730,4737）。
// 技能标记（+PWR/+LNG 等）不附时间戳，直接使用 SendRaw。
func sendCtrl(server *netserver.TCPServer, sessionID int64, tag string) {
	server.SendRaw(sessionID, "#+"+tag+"/"+strconv.FormatInt(time.Now().UnixMilli(), 10)+"!")
}

// combatAction 保存已起手、等待动画命中帧的动作。
type combatAction struct {
	tick    int64
	envir   *Environment
	resolve func()
}

// processCombatActions 在主循环内结算到期动作，换图或死亡时取消未出手的动作。
func (p *PlayObject) processCombatActions(now int64) {
	pending := p.combatActions[:0]
	for _, action := range p.combatActions {
		if p.Death || p.Ghost || p.envir != action.envir {
			continue
		}
		if now < action.tick {
			pending = append(pending, action)
			continue
		}
		action.resolve()
	}
	clear(p.combatActions[len(pending):])
	p.combatActions = pending
}

// PendingMagic 延迟魔法（火球等弹道技能的飞行时间）。
type PendingMagic struct {
	OriginX, OriginY int // 弹道或射线的发射点。
	Dir              int // 直线法术发射方向。
	MagID            int
	Power            int
	TargetX          int
	TargetY          int
	TargetID         int32
	Envir            *Environment // 施法时所在地图，切图后不再结算
	FireTick         int64        // 预计命中时间
}

type PlayObject struct {
	*BaseObject

	Session     *netserver.Session
	AccountName string
	SessionID   int64
	ReadyToRun  bool
	MapMgr      *MapManager
	ItemDB      *ItemDB
	MagicDB     *MagicDB
	Engine      *UserEngine

	LearnedMagics   []*PlayerMagic
	equipmentMagics []*PlayerMagic // 穿戴期间可用的小极品技能。

	VisibleActors  map[int32]*VisibleEntry
	knownItems     map[int32]bool
	lastVisionTick int64
	visionInterval int64 // Delphi: Random(2000)+2000 = 2~4s
	lastRegenTick  int64
	deathTick      int64
	skeletonSent   bool

	// Delphi m_dwMoveTick/m_dwMoveCount（ObjBase.pas:617）：
	// walk/run/horserun 共享同一个移动节拍；MoveCount 是连续超速修正计数。
	MoveTick               int64
	MoveCount              int
	TurnTick               int64
	butchTick              int64 // 屠宰频限锚点（Delphi dwTurnIntervalTime，ObjBase.pas:17465-17471）
	SpellTick              int64
	DigUpTick              int64
	WalkSpeed              int64
	RunSpeed               int64
	OverSpeedCount         int
	LastSpeedViolationTick int64 // 上次超速违规时间（用于衰减）
	TestSpeedMode          bool  // Delphi m_boTestSpeedMode：速度测试模式豁免动作间隔校验（@TestSpeedMode，ObjBase.pas:15128-15144）
	LastActionTick         int64 // Delphi m_dwActionTick：动作转换间隔锚点（ObjBase.pas:25246）
	OldIdent               int   // Delphi m_wOldIdent：上一动作（归一化后，ObjBase.pas:25352）
	OldDir                 int   // Delphi m_btOldDir：上一动作方向（ObjBase.pas:25353）

	HitTick          int64
	lockedMelee      SendMessage
	lockedMeleeUntil int64
	FireHitTick      int64
	TwinHitTick      int64

	SkillPower int
	SkillLng   int
	SkillWid   int

	// 已学剑法默认启用，快捷键可在当前会话关闭。
	longHitDisabled bool
	wideHitDisabled bool
	twinHitDisabled bool

	// Delphi m_nHitPlus / m_nHitDouble (ObjBase.pas:22125-22132)
	HitPlus   int // PowerHit 平坦加成（攻杀剑术）
	HitDouble int // FireHit/TwinHit 百分比加成（烈火/狂风）

	// Delphi PowerHit 自动蓄力 (ObjBase.pas:8862-8875)
	PowerHitCount int
	PowerHitReady bool

	// Delphi FireHit 激活窗口 (ObjBase.pas:9782, 6427)
	FireHitActive bool

	// Delphi m_btGreenPoisoningPoint (ObjBase.pas:22730)
	GreenPoisonDamage int

	PkPoint         int
	LastPkDecayTick int64
	PKFlag          bool  // 正当防卫标记（Delphi m_boPKFlag）
	PKFlagTick      int64 // PK 旗设置时间
	OnHorse         bool
	HorseType       byte
	Permission      byte
	ShutupTick      int64 // 禁言到期时间

	// GM 命令状态（Delphi ProcessUserLineMsg 族，ObjBase.pas:7188-8600）。
	TeleportTick    int64 // 传送戒指冷却（m_dwTeleportTick，每玩家）
	SearchTick      int64 // 探测冷却（m_dwSearchHumanTick）
	GuildRecallTick int64 // 行会合一冷却（nGuildRecallTime=180s）
	GroupRecallTick int64 // 编组传送冷却（m_dwGroupRcallTick）
	LastRedMsgTick  int64 // GM 红字广播冷却（m_dwSayMsgTick，2s）
	AdminMode       bool  // 管理员模式（m_boAdminMode，@GameMaster）
	ObMode          bool  // 隐身模式（m_boObMode，@Observer）
	SuperManMode    bool  // 无敌模式（m_boSuperMan，@Superman）

	// 用户聊天/社交开关（Delphi 构造默认值，ObjBase.pas:1327-1332；
	// 注意 BanShout/BanGuildChat 为 Delphi 反义命名，TRUE=允许）。
	HearWhisper      bool     // m_boHearWhisper 默认 true（@AllowMsg）
	BanShout         bool     // m_boBanShout 默认 true，TRUE=允许群聊（@LetShout）
	AllowDeal        bool     // m_boAllowDeal 默认 true（@LetTrade）
	BanGuildChat     bool     // m_boBanGuildChat 默认 true，TRUE=允许行会聊天（@BanGuildChat）
	AllowGuildInvite bool     // m_boAllowGuild 默认 false（@LetGuild）
	AllowGroupReCall bool     // m_boAllowGroupReCall 默认 false（@AllowGroupRecall）
	AllowGuildReCall bool     // m_boAllowGuildReCall 默认 false（@AllowGuildRecall）
	BlockWhisper     []string // m_BlockWhisperList（@PrvMsg 私聊拉黑）
	ViewWhisperName  string   // m_GetWhisperHuman（@ViewWhisper GM 侦听私聊）
	FilterSendMsg    bool     // m_boFilterSendMsg（@DisableSendMsg 发言过滤）

	// 经济/杂项字段（GM 命令族消费）。
	GameGold  int // m_nGameGold 游戏币（@GameGold）
	GamePoint int // m_nGamePoint 游戏点（@GamePoint/@AddGamePoint/@DelGamePoint）
	Hunger    int // 饥饿值（@Hunger；Go 无饥饿消耗链路，仅存值）

	LastHiterID    int32 // 最后攻击者 ID（供奴隶目标选择）
	LastHiterTick  int64
	LastTargetID   int32 // 主人最近攻击的目标 ID（供宠物协助攻击）
	LastTargetTick int64
	EnterMapTick   int64 // 进入地图时间（切图保护）

	Deal         *DealState
	tryDealTick  int64 // DealTry 冷却（dwTryDealTime=3000ms）
	lastLampTick int64 // 光源耐久 tick（500ms，Delphi dwDecLightItemDrugTime）
	GuildName    string
	GuildRank    string
	StorageItems []*protocol.UserItem
	AttackMode   byte
	AllowGroup   bool // 是否接受组队邀请（CMGroupMode）

	MasterName       string
	ApprenticeNames  []string
	MasterRecallTick int64

	DearName       string // 配偶名字（Delphi m_sDearName）
	DearRecallTick int64  // 夫妻传送冷却

	Friends []string // 好友列表

	// 计算后的战斗属性（Delphi m_btHitPoint/m_btSpeedPoint，ObjBase.pas:1241-1242）。
	HitPoint   int
	SpeedPoint int
	BonusPoint int

	HasParalysis           bool
	HasRevival             bool
	HasTeleport            bool
	HasProbe               bool
	HasFlame               bool
	HasRecovery            bool
	equipmentSkillsChanged bool // 装备重算改变了魔法列表，等待同步给客户端。
	HasAngry               bool
	bubbleLevel            int   // 开启技能盾时的技能等级
	bubbleTick             int64 // 魔法盾上次扣减时长的毫秒时间戳
	HasMagicShield         bool
	HasMuscle              bool
	HasRecallSuite         bool
	HongMoSuite            int  // 虹魔套装吸血百分比 (Delphi m_nHongMoSuite)
	SpiritSuite            bool // 祈祷套 4 件生效 (Delphi m_bopirit)
	// 特效码扩展（Delphi ObjBase.pas:2960-3060）。
	HasUnParalysis   bool // 139 麻痹免疫
	HasSuperman      bool // 140 超人（Delphi 设置后无消费点，仅标记）
	HasUnMagicShield bool // 143 攻击无视对方魔法盾
	HasUnRevival     bool // 144 攻击禁止对方复活戒指
	HasGuildMove     bool // 145 行会传送（待行会传送功能实装）
	HasNoDropItem    bool // 171 死亡不掉背包
	HasNoDropUseItem bool // 172 死亡不掉装备

	// 临时 Buff（StdMode 3, Shape 12 神水/精酿）。
	BuffDC         int
	BuffMC         int
	BuffSC         int
	BuffHP         int
	BuffMP         int
	BuffHitSpeed   int
	BuffExpireTick int64

	SlaveIDs []int32 // 当前宠物 ID 列表

	// Delphi: RM_DELAYMAGIC 延迟魔法队列 (ObjBase.pas:4565-4582)
	combatActions []combatAction
	PendingMagics []PendingMagic

	// E2: 任务位标志（3×1024 bits，Delphi m_QuestUnitOpen/m_QuestUnit/m_QuestFlag）
	QuestUnitOpen [128]byte
	QuestUnit     [128]byte
	QuestFlag     [128]byte

	ScriptVars  [10]int
	ScriptVarsD [10]int  // 动态变量 D0-D9
	ScriptVarsM [100]int // 持久变量 M0-M99

	// CHECKITEM/CHECKDURA 等条件命中的物品实例（Delphi 脚本执行局部
	// 变量 UserItem，ObjNpc.pas:7074-7098），供 TAKECHECKITEM 收取。
	CheckedItemMakeIndex int32

	// PARAM1-4 暂存参数（Delphi nSC_PARAM1..4 局部变量，
	// ObjNpc.pas:7808-7827）。
	ScriptParamN [4]int
	ScriptParamS [4]string

	CreditPoint     int    // 声望点（Delphi m_nCreditPoint）
	ReNewLevel      int    // 转生等级（Delphi m_nReNewLevel）
	StoragePassword string // 仓库密码
	AutoGetExp      int    // 自动获取经验点数

	// 解锁药效果（StdMode 0 Shape 2，Delphi m_boUserUnLockDurg，
	// ObjBase.pas:23344-23348）：绕过 Reserved&2 与首饰封印的禁脱。
	UserUnLockDurg   bool
	HungerStatus     int  // 饥饿度（Delphi m_nHungerStatus，上限 5000）
	StoragePwdLocked bool // 仓库密码锁定（错 >3 次，Delphi m_boPasswordLocked）
	storagePwdFail   int  // 连续输错次数（Delphi m_btPwdFailCount）

	// Delphi: 自动获取经验 (ObjBase.pas:7100-7105)
	AutoGetExpTime     int64  // 间隔（毫秒）
	AutoGetExpPoint    int    // 每次经验值
	AutoGetExpMap      string // 限定地图（空=不限）
	AutoGetExpSafeZone bool   // 是否要求安全区
	autoGetExpTick     int64  // 上次给经验时间

	// Delphi: 反外挂 XOR 校验 (ObjBase.pas:7017-7048)
	RemoteXORKey int32 // 客户端上报密钥（-1=未设置）

	StrScriptVars map[string]string
	nameLists     map[string][]string

	// NPC 脚本导航状态（Delphi m_nScriptGotoCount/m_sScriptGoBackLable/m_sScriptCurrLable）
	ScriptGotoCount   int
	ScriptGoBackLabel string
	ScriptCurrLabel   string
	CurrentNpc        *NpcObject

	// 标签安全白名单（Delphi m_CanJmpScriptLableList, ObjBase.pas:25372）
	CanJmpLabels []string

	// TIMERECALL 定时传送回调 (Delphi ObjNpc.pas:7800-7807)
	TimeRecall       bool
	TimeRecallTick   int64
	RecallMap        string
	RecallX, RecallY int

	// Delphi: 经验/攻击倍率限时 (ObjBase.pas:6882-6903)
	KillMonExpRate     int   // 杀怪经验倍率（百分比，100=1x，0 视为 100）
	KillMonExpRateTick int64 // 到期时间（0=无限制）
	saveExpScroll      bool  // 下线时保存经验卷轴的剩余时长
	PowerRate          int   // 攻击力倍率（百分比，100=1x，0 视为 100）
	PowerRateTick      int64 // 到期时间

	// 渐进回复池（Delphi m_nIncHealth/m_nIncSpell/m_nIncHealing, ObjBase.pas:3782）
	IncHealth   int
	IncSpell    int
	IncHealing  int
	lastIncTick int64
}

type VisibleEntry struct {
	ID        int32
	Flag      int
	HP, MaxHP uint16 // 上次视野扫描同步的生命值
}

func NewPlayObject(session *netserver.Session, name string, id int32) *PlayObject {
	base := NewBaseObject(name, id)
	account := ""
	if session != nil {
		account = session.AccountName
	}
	now := time.Now().UnixMilli()
	p := &PlayObject{
		BaseObject:    base,
		Session:       session,
		AccountName:   account,
		VisibleActors: make(map[int32]*VisibleEntry),
		knownItems:    make(map[int32]bool),
		WalkSpeed:     1400,
		RunSpeed:      1400,
		MoveTick:      now,
		// 从入场开始计算自然回复间隔，避免重进时首个 tick 额外回血。
		lastRegenTick:  now,
		visionInterval: 2000 + rand.Int63n(2000),
		StrScriptVars:  make(map[string]string),
		nameLists:      make(map[string][]string),
		// Delphi 构造默认（ObjBase.pas:1327-1332）：私聊/群聊/交易/行会聊天
		// 默认允许（反义命名 TRUE=允许），编组/行会召回同意默认关闭。
		HearWhisper:  true,
		BanShout:     true,
		AllowDeal:    true,
		BanGuildChat: true,
	}
	base.outer = p
	return p
}

func (p *PlayObject) Operate(server *netserver.TCPServer) {
	p.processMessages(server)
	if p.Ghost {
		return
	}
	// Delphi: 祈祷套集齐触发神之祈祷（ObjBase.pas:6993 → ProcessSpiritSuite）
	p.processSpiritSuite(server)
	now := time.Now().UnixMilli()

	// 血条延迟开启与到期关闭（Delphi ObjBase.pas:4029-4032；
	// Run 循环中不分死活都执行）。怪物不消费消息队列，
	// 故用字段式 pending 而非 SendDelayMsg。
	if p.showHPPendingTick > 0 && now >= p.showHPPendingTick {
		p.showHPPendingTick = 0
		p.MakeOpenHealth()
	}
	if p.ShowHP && p.ShowHPInterval > 0 && now-p.ShowHPTick > p.ShowHPInterval {
		p.BreakOpenHealth()
	}

	p.ProcessStatusEffects(server, now)
	p.DecayPkPoint(now)
	p.CheckPKStatus(now)
	p.processLampDura(server, now)

	if p.Death {
		cfg := p.Engine.Config
		if p.deathTick > 0 && now-p.deathTick > cfg.GetDeathSkeletonDelay() && !p.skeletonSent {
			p.skeletonSent = true
			// 非新鲜死亡：SM_DEATH 直接显示尸体/骨架。
			p.envir.broadcastDeathMsg(p.BaseObject, p.ID, p.CurrX, p.CurrY, p.Dir, false)
		}
		if now-p.deathTick > cfg.GetAutoReviveDelay() {
			p.resurrect(server)
		}
		return
	}

	p.Regenerate(server, now)
	p.processIncHealth(server, now)

	// Delphi: FireHit 20s 过期 (ObjBase.pas:6427)
	if p.FireHitActive && now-p.FireHitTick >= p.Engine.Config.GetFireHitWindow() {
		p.FireHitActive = false
		server.SendRaw(p.Session.ID, "#+UFIR!")
	}

	// Delphi: 经验/攻击倍率到期重置 (ObjBase.pas:6882-6903)
	if p.KillMonExpRateTick > 0 && now >= p.KillMonExpRateTick {
		p.KillMonExpRate = 0
		p.KillMonExpRateTick = 0
		p.saveExpScroll = false
	}
	if p.PowerRateTick > 0 && now >= p.PowerRateTick {
		p.PowerRate = 0
		p.PowerRateTick = 0
	}

	// Delphi: 自动获取经验 (ObjBase.pas:7100-7105)
	if p.AutoGetExpPoint > 0 && p.AutoGetExpTime > 0 && now-p.autoGetExpTick >= p.AutoGetExpTime {
		mapOK := p.AutoGetExpMap == "" || p.MapName == p.AutoGetExpMap
		safeOK := !p.AutoGetExpSafeZone || CheckSafeZone(p.MapName, p.CurrX, p.CurrY)
		if mapOK && safeOK {
			p.autoGetExpTick = now
			p.addExp(server, p.AutoGetExpPoint)
		}
	}

	// TIMERECALL 到期检查
	if p.TimeRecall && now >= p.TimeRecallTick {
		p.TimeRecall = false
		// Delphi: NORECALL 地图禁止召回传送
		if recallAllowed(p.envir) && p.MapMgr != nil {
			if env := p.MapMgr.FindMap(p.RecallMap); env != nil {
				p.EnterAnotherMap(server, env, p.RecallX, p.RecallY)
			}
		}
	}

	if now-p.lastVisionTick >= p.visionInterval {
		p.lastVisionTick = now
		p.SearchViewRange(server)
	}
}

// processMessages 按入队顺序处理玩家指令和世界通知。
func (p *PlayObject) processMessages(server *netserver.TCPServer) {
	if p.Ghost {
		return
	}
	if p.BuffExpireTick > 0 && time.Now().UnixMilli() >= p.BuffExpireTick {
		p.RecalcAbilitys()
		p.SendAbility(server)
		p.sendHealthSpell(server)
	}
	for !p.Ghost {
		msg, ok := p.GetMsg()
		if !ok {
			return
		}
		p.ProcessMessage(msg, server)
	}
}

func (p *PlayObject) ProcessMessage(msg SendMessage, server *netserver.TCPServer) {
	if p.Death {
		switch msg.Ident {
		case protocol.CMSay, protocol.CMQueryBagItems, protocol.CMTakeOnItem, protocol.CMTakeOffItem, protocol.CMWantMinimap, protocol.CMSitdown:
			// 死亡时允许的查询/聊天类消息
		default:
			// RM 中继必须正常下发：死亡玩家仍需接收周围世界更新
			// 与自己的死亡/骨架转换消息——自己的 RM_DEATH 是客户端
			// SM_NOWDEATH（死亡动画+灰屏）的唯一来源，此前被死亡守卫
			// 一并丢弃导致客户端永远不进入死亡流程。只拦截 CM_* 动作
			// 消息（RM_* 编号均 >= rmIdentBase，CM_* 均小于它）。
			if msg.Ident < rmIdentBase {
				return
			}
		}
	}
	switch msg.Ident {
	case protocol.CMTurn, protocol.CMWalk, protocol.CMRun, protocol.CMHorseRun, protocol.CMSitdown, protocol.CMSpell:
		p.lockedMeleeUntil = 0
	}
	switch msg.Ident {
	case protocol.CMTurn:
		p.HandleTurn(msg, server)
	case protocol.CMWalk:
		p.HandleWalk(msg, server)
	case protocol.CMRun:
		p.HandleRun(msg, server)
	case protocol.CMHit, protocol.CMHeavyHit, protocol.CMBigHit, protocol.CMPowerHit, protocol.CMLongHit, protocol.CMWideHit, protocol.CMFireHit, protocol.CMCrsHit, protocol.CMTwinHit:
		switch {
		case msg.TargetID > 0:
			if msg.Param1 >= 0 && msg.Param1 <= 7 {
				p.lockedMelee = msg
				p.lockedMeleeUntil = time.Now().UnixMilli() + 100
			}
		case msg.TargetID == protocol.CancelLockedMelee:
			p.lockedMeleeUntil = 0
		case msg.TargetID == 0:
			p.lockedMeleeUntil = 0
			p.HandleHit(msg, server)
		}
	case protocol.CMSpell:
		p.HandleSpellFull(msg, server)
	case protocol.CMPickup:
		p.HandlePickup(msg, server)
	case protocol.CMTakeOnItem:
		p.HandleTakeOnItem(msg, server)
	case protocol.CMTakeOffItem:
		p.HandleTakeOffItem(msg, server)
	case protocol.CMEat:
		p.HandleEatItem(msg, server)
	case protocol.CMMagicKeyChange:
		p.HandleMagicKeyChange(msg, server)
	case protocol.CMSay:
		p.HandleSay(msg, server)
	case protocol.CMWhisper:
		p.HandleWhisper(msg, server)
	case protocol.CMAddFriend:
		p.HandleAddFriend(msg, server)
	case protocol.CMDelFriend:
		p.HandleDelFriend(msg, server)
	case protocol.CMQueryFriends:
		p.HandleQueryFriends(server)
	case protocol.CMClickNPC:
		p.HandleNpcClick(msg, server)
	case protocol.CMCreateGroup:
		p.HandleCreateGroup(msg, server)
	case protocol.CMGroupMode:
		p.HandleGroupMode(msg, server)
	case protocol.CMAddGroupMember:
		p.HandleAddGroupMember(msg, server)
	case protocol.CMDelGroupMember:
		p.HandleDelGroupMember(msg, server)
	case protocol.CMOpenGuildDlg:
		p.HandleOpenGuildDlg(msg, server)
	case protocol.CMGuildMemberList:
		p.HandleGuildMemberListRequest(msg, server)
	case protocol.CMGuildUpdateRankInfo:
		p.HandleGuildUpdateRankInfo(msg, server)
	case protocol.CMGuildHome:
		p.HandleGuildHome(msg, server)
	case protocol.CMDealTry:
		p.HandleDealTry(msg, server)
	case protocol.CMDealAddItem:
		p.HandleDealAddItem(msg, server)
	case protocol.CMDealDelItem:
		p.HandleDealDelItem(msg, server)
	case protocol.CMDealCancel:
		p.HandleDealCancel(server)
	case protocol.CMDealChgGold:
		p.HandleDealChgGold(msg, server)
	case protocol.CMDealEnd:
		p.HandleDealEnd(server)
	case protocol.CMUserStorageItem:
		p.HandleStorageItem(msg, server)
	case protocol.CMUserTakeBackStorageItem:
		p.HandleTakeBackStorageItem(msg, server)
	case protocol.CMGuildAddMember:
		p.HandleGuildAddMember(msg, server)
	case protocol.CMGuildDelMember:
		p.HandleGuildDelMember(msg, server)
	case protocol.CMGuildAlly:
		p.HandleGuildAlly(msg, server)
	case protocol.CMGuildBreakAlly:
		p.HandleGuildBreakAlly(msg, server)
	case protocol.CMGuildUpdateNotice:
		p.HandleGuildUpdateNotice(msg, server)
	case protocol.CMGuildWar:
		p.HandleGuildWar(msg, server)
	case protocol.CMHorseRun:
		p.HandleHorseRun(msg, server)
	case protocol.CMOpenDoor:
		p.HandleOpenDoor(msg, server)
	case protocol.CMMineDig:
		p.HandleMineDig(server)
	case protocol.CMButch:
		p.HandleButch(msg, server)
	case protocol.CMUserBuyItem:
		p.HandleBuyItem(msg, server)
	case protocol.CMUserSellItem:
		p.HandleSellItem(msg, server)
	case protocol.CMUserRepairItem:
		p.HandleRepairItem(msg, server)
	case protocol.CMMerchantQuerySellPrice:
		p.HandleQuerySellPrice(msg, server)
	case protocol.CMMerchantQueryRepairCost:
		p.HandleQueryRepairCost(msg, server)
	case protocol.CMUserMakeDrugItem:
		p.HandleMakeDrugItem(msg, server)
	case protocol.CMMerchantDlgSelect:
		p.HandleMerchantDlgSelect(msg, server)
	case protocol.CMDropItem:
		p.HandleDropItem(msg, server)
	case protocol.CMDropGold:
		p.HandleDropGold(msg, server)
	case protocol.CMChangeAttackMode:
		p.HandleChangeAttackMode(msg, server)
	case protocol.CMAdjustBonus:
		p.HandleAdjustBonus(msg, server)
	case protocol.CMQueryUserState:
		p.HandleQueryUserState(msg, server)
	case protocol.CMQueryUsername:
		p.HandleQueryUsername(msg, server)
	case protocol.CMSitdown:
		p.HandleSitDown(msg, server)
	case protocol.CMUserGetDetailItem:
		p.HandleGetDetailItem(msg, server)
	case protocol.CMWantMinimap:
		p.HandleWantMinimap(server)
	case RM_WALK:
		p.sendMovementToClient(server, protocol.SMWalk, msg)
	case RM_RUN:
		p.sendMovementToClient(server, protocol.SMRun, msg)
	case RM_RUSHKUNG:
		p.sendRushMovement(server, msg)
	case RM_HORSERUN:
		p.sendMovementToClient(server, protocol.SMHorseRun, msg)
	case RM_TURN:
		p.sendTurnToClient(server, msg)
	case RM_DISAPPEAR:
		p.sendDisappearToClient(server, msg)
	case RM_SPACEMOVE_FIRE:
		server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMSpaceMoveHide, msg.SourceID, 0, 0, 0), "")
	case RM_SPACEMOVE_SHOW:
		if source, ok := p.envir.getObjectByID(msg.SourceID).(*PlayObject); ok &&
			abs(source.CurrX-p.CurrX) <= p.ViewRange && abs(source.CurrY-p.CurrY) <= p.ViewRange {
			resp, body := p.newVisibleEntryMsg(source)
			if resp.Ident == protocol.SMTurn {
				resp.Ident = protocol.SMSpaceMoveShow
				server.Send(p.Session.ID, resp, body)
				p.sendFeatureChangedToClient(server, msg)
			}
		}
	case RM_HIT:
		p.sendHitToClient(server, protocol.SMHit, msg)
	case RM_HEAVYHIT:
		p.sendHitToClient(server, protocol.SMHeavyHit, msg)
	case RM_BIGHIT:
		p.sendHitToClient(server, protocol.SMBigHit, msg)
	case RM_POWERHIT:
		p.sendHitToClient(server, protocol.SMPowerHit, msg)
	case RM_LONGHIT:
		p.sendHitToClient(server, protocol.SMLongHit, msg)
	case RM_WIDEHIT:
		p.sendHitToClient(server, protocol.SMWideHit, msg)
	case RM_FIREHIT:
		p.sendHitToClient(server, protocol.SMFireHit, msg)
	case RM_CRSHIT:
		p.sendHitToClient(server, protocol.SMCrsHit, msg)
	case RM_TWINHIT:
		p.sendHitToClient(server, protocol.SMTwinHit, msg)
	case RM_STRUCK:
		p.sendStruckToClient(server, msg)
	case RM_DEATH:
		p.sendDeathToClient(server, msg)
	case RM_SKELETON:
		p.sendSkeletonToClient(server, msg)
	case RM_ALIVE:
		p.sendAliveToClient(server, msg)
	case RM_DIGUP:
		p.sendDigUpToClient(server, msg)
	case RM_DIGDOWN:
		p.sendDigDownToClient(server, msg)
	case RM_FLYAXE:
		p.sendFlyAxeToClient(server, msg)
	case RM_LIGHTING:
		p.sendLightingToClient(server, msg)
	case RM_SPELL:
		p.sendSpellToClient(server, msg)
	case RM_MAGICFIRE:
		p.sendMagicFireToClient(server, msg)
	case RM_FEATURECHANGED:
		p.sendFeatureChangedToClient(server, msg)
	case RM_BREAKWEAPON:
		breakMsg := protocol.MakeDefaultMsg(protocol.SMBreakWeapon, msg.SourceID, 0, 0, 0)
		server.Send(p.Session.ID, breakMsg, "")
	case RM_CHANGENAMECOLOR:
		colorMsg := protocol.MakeDefaultMsg(protocol.SMChangeNameColor, msg.SourceID, uint16(msg.Param1), 0, 0)
		server.Send(p.Session.ID, colorMsg, "")
	case RM_CHARSTATUSCHANGED:
		// 客户端重组 State = Param<<16 | Tag（main.go SMCharStatusChanged）
		statusMsg := protocol.MakeDefaultMsg(protocol.SMCharStatusChanged, msg.SourceID, uint16(msg.Param1), uint16(msg.Param2), 0)
		server.Send(p.Session.ID, statusMsg, "")
	case RM_OPENHEALTH:
		// Delphi ObjBase.pas:6288-6296：Recog=对象ID、Param=HP、Tag=MaxHP
		p.rememberVisibleHealth(msg.SourceID, uint16(msg.Param1), uint16(msg.Param2))
		openMsg := protocol.MakeDefaultMsg(protocol.SMOpenHealth, msg.SourceID, uint16(msg.Param1), uint16(msg.Param2), 0)
		server.Send(p.Session.ID, openMsg, "")
	case RM_CLOSEHEALTH:
		// Delphi ObjBase.pas:6297-6305
		closeMsg := protocol.MakeDefaultMsg(protocol.SMCloseHealth, msg.SourceID, 0, 0, 0)
		server.Send(p.Session.ID, closeMsg, "")
	case RM_HEALTHSPELLCHANGED:
		// Delphi ObjBase.pas:5715-5723：Recog=角色ID、Param=HP、Tag=MP、Series=MaxHP
		p.rememberVisibleHealth(msg.SourceID, uint16(msg.Param1), uint16(msg.Param3))
		hpMsg := protocol.MakeDefaultMsg(protocol.SMHealthSpellChanged, msg.SourceID, uint16(msg.Param1), uint16(msg.Param2), uint16(msg.Param3))
		server.Send(p.Session.ID, hpMsg, "")
	case RM_DOOPENHEALTH:
		// Delphi ObjBase.pas:4623-4626：心灵启示延迟 1500ms 生效
		if b := objectBase(p.envir.getObjectByID(msg.SourceID)); b != nil {
			b.MakeOpenHealth()
		}
	}
}

func (p *PlayObject) HandleTurn(msg SendMessage, server *netserver.TCPServer) {
	dir := msg.Param1
	if dir < 0 || dir > 7 {
		return
	}
	now := time.Now().UnixMilli()
	if !p.checkActionSpeed(now, p.Engine.Config.GetTurnInterval(), &p.TurnTick, msg.Ident, server) {
		return
	}
	p.TurnTo(dir)
	p.recordAction(protocol.CMTurn, dir)
	sendCtrl(server, p.Session.ID, "GOOD")
}

// HandleSitDown — Delphi ClientSitDownHit（ObjBase.pas:17024-17042）：
// 死亡/石化禁止（+FAIL），TurnInterval 限速，广播 RM_POWERHIT 后 +GOOD。
// 客户端屠宰（Alt+左键）也随 CMButch 发送本消息播放下蹲动作。
func (p *PlayObject) HandleSitDown(msg SendMessage, server *netserver.TCPServer) {
	if p.Death || p.StatusTimeArr[POISON_STONE] > 0 {
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	now := time.Now().UnixMilli()
	if !p.checkActionSpeed(now, p.Engine.Config.GetTurnInterval(), &p.TurnTick, msg.Ident, server) {
		return
	}
	if dir := msg.Param1; dir >= 0 && dir <= 7 {
		p.Dir = dir
	}
	p.SendRefMsg(RM_POWERHIT, p.Dir, p.CurrX, p.CurrY, "")
	sendCtrl(server, p.Session.ID, "GOOD")
}

func (p *PlayObject) HandleWalk(msg SendMessage, server *netserver.TCPServer) {
	// Delphi ClientWalkXY（ObjBase.pas:9593-9594）：麻痹/石化无论是否延迟消息都拦截。
	if !p.CanMoveCheck() {
		log.Logf(log.LevelDebug, "Move", "%s walk rejected: status effect (posion/stone) at (%d,%d)", p.Name, p.CurrX, p.CurrY)
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	if !msg.LateDelivery {
		now := time.Now().UnixMilli()
		interval := p.Engine.Config.GetWalkInterval()
		if p.WAbil.Weight > p.WAbil.MaxWeight && p.WAbil.MaxWeight > 0 {
			interval *= 2
		}
		// Delphi: 步频过快 → 延迟重投而非 +FAIL（ObjBase.pas:9604-9626）
		if !p.checkMoveInterval(now, interval, protocol.CMWalk, msg, server) {
			return
		}
	} else {
		// 延迟消息到期执行：跳过间隔复查（ObjBase.pas:9596），
		// 但入队后位置若已改变（传送等）则丢弃并纠偏。
		if msg.Param2 != p.CurrX || msg.Param3 != p.CurrY {
			log.Logf(log.LevelDebug, "Move", "%s delayed walk dropped: position changed to (%d,%d)", p.Name, p.CurrX, p.CurrY)
			p.sendMoveFail(server)
			return
		}
	}
	p.MoveTick = time.Now().UnixMilli() // Delphi ObjBase.pas:9637（含 WalkTo 失败也消耗间隔）

	dir := msg.Param1
	if dir < 0 || dir > 7 {
		log.Logf(log.LevelDebug, "Move", "%s walk rejected: invalid dir=%d at (%d,%d)", p.Name, dir, p.CurrX, p.CurrY)
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	// F11: GM 穿墙（仅检查地形）
	if p.Permission > 9 {
		dx, dy := dirToOffset(dir)
		nx, ny := p.CurrX+dx, p.CurrY+dy
		if p.envir != nil && p.envir.CanWalkAdmin(nx, ny) {
			p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
			p.CurrX, p.CurrY = nx, ny
			p.Dir = dir
			p.envir.AddObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
			p.SendRefMsg(RM_WALK, dir, p.CurrX, p.CurrY, "")
			sendCtrl(server, p.Session.ID, "GOOD")
			p.recordAction(protocol.CMWalk, dir)
			p.CheckMapRoute(server)
			return
		}
	}
	if p.WalkTo(dir) {
		p.SendRefMsg(RM_WALK, dir, p.CurrX, p.CurrY, "")
		sendCtrl(server, p.Session.ID, "GOOD")
		p.recordAction(protocol.CMWalk, dir)
		p.CheckMapRoute(server)
	} else {
		p.MoveCount = 0 // Delphi ObjBase.pas:9696
		dx, dy := dirToOffset(dir)
		log.Logf(log.LevelDebug, "Move", "%s walk rejected: blocked dir=%d target=(%d,%d) from (%d,%d)", p.Name, dir, p.CurrX+dx, p.CurrY+dy, p.CurrX, p.CurrY)
		p.sendMoveFail(server)
	}
}

func (p *PlayObject) HandleRun(msg SendMessage, server *netserver.TCPServer) {
	if !p.CanMoveCheck() {
		log.Logf(log.LevelDebug, "Move", "%s run rejected: status effect (poison/stone) at (%d,%d)", p.Name, p.CurrX, p.CurrY)
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	// F10: 仅步行模式（延迟消息同样拦截）
	if p.Engine.Config.Game.WalkOnly && p.Permission < 10 {
		log.Logf(log.LevelDebug, "Move", "%s run rejected: walk-only mode at (%d,%d)", p.Name, p.CurrX, p.CurrY)
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	if !msg.LateDelivery {
		now := time.Now().UnixMilli()
		interval := p.Engine.Config.GetRunInterval()
		if p.WAbil.Weight > p.WAbil.MaxWeight && p.WAbil.MaxWeight > 0 {
			interval *= 2
		}
		// Delphi: 步频过快 → 延迟重投（ClientRunXY, ObjBase.pas:9521-9543）
		if !p.checkMoveInterval(now, interval, protocol.CMRun, msg, server) {
			return
		}
	} else {
		if msg.Param2 != p.CurrX || msg.Param3 != p.CurrY {
			log.Logf(log.LevelDebug, "Move", "%s delayed run dropped: position changed to (%d,%d)", p.Name, p.CurrX, p.CurrY)
			p.sendMoveFail(server)
			return
		}
	}
	p.MoveTick = time.Now().UnixMilli() // Delphi ObjBase.pas:9554

	dir := msg.Param1
	if dir < 0 || dir > 7 {
		log.Logf(log.LevelDebug, "Move", "%s run rejected: invalid dir=%d at (%d,%d)", p.Name, dir, p.CurrX, p.CurrY)
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	dx, dy := dirToOffset(dir)
	x1, y1 := p.CurrX+dx, p.CurrY+dy
	x2, y2 := p.CurrX+dx*2, p.CurrY+dy*2
	// F11: GM 穿墙
	if p.Permission > 9 {
		if p.envir == nil || !p.envir.CanWalkAdmin(x2, y2) {
			p.sendMoveFail(server)
			return
		}
	} else {
		ignore := p.runIgnoreEntities()
		if p.envir == nil || !p.envir.CanWalkEx(x1, y1, ignore) || !p.envir.CanWalkEx(x2, y2, ignore) {
			log.Logf(log.LevelDebug, "Move", "%s run rejected: blocked dir=%d path=(%d,%d)->(%d,%d) from (%d,%d)", p.Name, dir, x1, y1, x2, y2, p.CurrX, p.CurrY)
			p.sendMoveFail(server)
			return
		}
	}
	p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
	p.CurrX, p.CurrY = x2, y2
	p.Dir = dir
	p.envir.AddObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
	p.SendRefMsg(RM_RUN, dir, p.CurrX, p.CurrY, "")
	sendCtrl(server, p.Session.ID, "GOOD")
	p.recordAction(protocol.CMRun, dir)
	p.CheckMapRoute(server, [2]int{x1, y1})
}

func (p *PlayObject) HandleHorseRun(msg SendMessage, server *netserver.TCPServer) {
	if !p.CanMoveCheck() {
		log.Logf(log.LevelDebug, "Move", "%s horserun rejected: status effect at (%d,%d)", p.Name, p.CurrX, p.CurrY)
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	// F10: 仅步行模式（延迟消息同样拦截）
	if p.Engine.Config.Game.WalkOnly && p.Permission < 10 {
		log.Logf(log.LevelDebug, "Move", "%s horserun rejected: walk-only mode at (%d,%d)", p.Name, p.CurrX, p.CurrY)
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	if !msg.LateDelivery {
		now := time.Now().UnixMilli()
		interval := p.Engine.Config.GetRunInterval()
		if p.WAbil.Weight > p.WAbil.MaxWeight && p.WAbil.MaxWeight > 0 {
			interval *= 2
		}
		// Delphi: 步频过快 → 延迟重投（ClientHorseRunXY, ObjBase.pas:8914-8936）
		if !p.checkMoveInterval(now, interval, protocol.CMHorseRun, msg, server) {
			return
		}
	} else {
		if msg.Param2 != p.CurrX || msg.Param3 != p.CurrY {
			log.Logf(log.LevelDebug, "Move", "%s delayed horserun dropped: position changed to (%d,%d)", p.Name, p.CurrX, p.CurrY)
			p.sendMoveFail(server)
			return
		}
	}
	p.MoveTick = time.Now().UnixMilli() // Delphi ObjBase.pas:8939

	dir := msg.Param1
	if dir < 0 || dir > 7 {
		log.Logf(log.LevelDebug, "Move", "%s horserun rejected: invalid dir=%d at (%d,%d)", p.Name, dir, p.CurrX, p.CurrY)
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	if !p.OnHorse {
		p.OnHorse = true
		p.broadcastFeatureChanged(server)
	}
	dx, dy := dirToOffset(dir)
	x1, y1 := p.CurrX+dx, p.CurrY+dy
	x2, y2 := p.CurrX+dx*2, p.CurrY+dy*2
	x3, y3 := p.CurrX+dx*3, p.CurrY+dy*3
	// F11: GM 穿墙
	if p.Permission > 9 {
		if p.envir == nil || !p.envir.CanWalkAdmin(x3, y3) {
			p.sendMoveFail(server)
			return
		}
	} else {
		ignore := p.runIgnoreEntities()
		if p.envir == nil || !p.envir.CanWalkEx(x1, y1, ignore) || !p.envir.CanWalkEx(x2, y2, ignore) || !p.envir.CanWalkEx(x3, y3, ignore) {
			log.Logf(log.LevelDebug, "Move", "%s horserun rejected: blocked dir=%d path=(%d,%d)->(%d,%d)->(%d,%d) from (%d,%d)", p.Name, dir, x1, y1, x2, y2, x3, y3, p.CurrX, p.CurrY)
			p.sendMoveFail(server)
			return
		}
	}
	p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
	p.CurrX, p.CurrY = x3, y3
	p.Dir = dir
	p.envir.AddObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
	p.SendRefMsg(RM_HORSERUN, dir, p.CurrX, p.CurrY, "")
	sendCtrl(server, p.Session.ID, "GOOD")
	p.recordAction(protocol.CMRun, dir)
	p.CheckMapRoute(server, [2]int{x1, y1}, [2]int{x2, y2})
}

func (p *PlayObject) runIgnoreEntities() bool {
	cfg := p.Engine.Config
	return cfg.Game.DisableRun || (p.Permission > 9 && cfg.Game.GMRunAll)
}

// checkMoveInterval Delphi 移动间隔检查（ObjBase.pas:9604-9626）：
// 步频过快时不拒绝，而是算出剩余延迟走延迟重投；返回 true 表示可立即执行。
func (p *PlayObject) checkMoveInterval(now, interval int64, cmIdent int, msg SendMessage, server *netserver.TCPServer) bool {
	elapsed := now - p.MoveTick
	if elapsed >= interval {
		return true
	}
	p.MoveCount++
	delay := interval - elapsed
	if delay > interval/3 {
		if p.MoveCount >= 4 {
			// 安全阀：连续小幅超速后重置节拍，把延迟钳到 interval/3
			// （ObjBase.pas:9611-9617）。
			p.MoveTick = now
			p.MoveCount = 0
			delay = interval / 3
		} else {
			p.MoveCount = 0
		}
	}
	log.Logf(log.LevelDebug, "Move", "%s move delayed: speed limit (%dms left, interval=%dms) at (%d,%d)", p.Name, delay, interval, p.CurrX, p.CurrY)
	p.delayMoveOrFail(cmIdent, msg, server, delay)
	return false
}

// delayMoveOrFail Delphi 移动消息延迟重投（ObjBase.pas:4967-5011）：
// 队列中同类消息未积压时重新入队延迟执行（不回复客户端，到期后执行并发 +GOOD）；
// 已积压则回 +FAIL 并计超速。Go 移动包只带方向，重投时附带当前坐标供到期校验。
func (p *PlayObject) delayMoveOrFail(cmIdent int, msg SendMessage, server *netserver.TCPServer, delay int64) {
	if delay <= 0 {
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	now := time.Now().UnixMilli()
	// 超速计数衰减（与 checkActionSpeed 一致）
	if p.OverSpeedCount > 0 && now-p.LastSpeedViolationTick > p.Engine.Config.GetSpeedDecayInterval() {
		p.OverSpeedCount--
		p.LastSpeedViolationTick = now
	}
	// Delphi nMaxWalkMsgCount/nMaxRunMsgCount 默认均为 1：
	// 队列里已有一条同类移动消息就不再积压（ObjBase.pas:4974-4992）。
	if p.QueuedMsgCount(cmIdent) >= 1 {
		p.OverSpeedCount++
		p.LastSpeedViolationTick = now
		cfg := p.Engine.Config
		if p.OverSpeedCount > cfg.GetSpeedHackMax() && cfg.Game.SpeedHackKick {
			log.Logf(log.LevelWarn, "Server", "speed-hack kick: %s (count=%d)", p.Name, p.OverSpeedCount)
			p.kickOutOfGame(server)
			return
		}
		sendCtrl(server, p.Session.ID, "FAIL")
		return
	}
	p.SendDelayMsg(cmIdent, msg.Param1, p.CurrX, p.CurrY, "", delay)
}

// kickOutOfGame — Delphi m_boKickFlag 路径（ObjBase.pas:6584-6587）：
// 先发 SM_OUTOFCONNECTION 通知客户端，再断开连接。
func (p *PlayObject) kickOutOfGame(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMOutOfConnection, 0, 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
	server.CloseSession(p.Session.ID)
}

// checkActionSpeed 校验动作间隔并记录超速违规。
// 返回 true 表示允许动作，false 表示拒绝（速度过快）。
func (p *PlayObject) checkActionSpeed(now, interval int64, tick *int64, ident int, server *netserver.TCPServer) bool {
	// Delphi m_boTestSpeedMode 豁免（ObjBase.pas:4735/4949/4993 动作速度校验）。
	if p.TestSpeedMode {
		*tick = now
		return true
	}
	// E5: 超速计数衰减 — 10秒无违规则 -1
	if p.OverSpeedCount > 0 && now-p.LastSpeedViolationTick > p.Engine.Config.GetSpeedDecayInterval() {
		p.OverSpeedCount--
		p.LastSpeedViolationTick = now
	}
	if now-*tick < interval {
		p.OverSpeedCount++
		p.LastSpeedViolationTick = now
		cfg := p.Engine.Config
		if p.OverSpeedCount > cfg.GetSpeedHackMax() && cfg.Game.SpeedHackKick {
			log.Logf(log.LevelWarn, "Server", "speed-hack kick: %s (count=%d)", p.Name, p.OverSpeedCount)
			p.kickOutOfGame(server)
			return false
		}
		// 施法被限速时使用专属失败消息，避免客户端回滚同时发出的移动。
		if ident == protocol.CMSpell {
			p.sendMagicFail(server)
		} else {
			sendCtrl(server, p.Session.ID, "FAIL")
		}
		return false
	}
	*tick = now
	return true
}

// normalizeActionIdent — Delphi ObjBase.pas:25330-25340：
// 普攻变体（重击/攻杀/半月/烈火等）统一按 CM_HIT 记录，供动作转换判定。
func normalizeActionIdent(ident int) int {
	switch ident {
	case protocol.CMHit, protocol.CMHeavyHit, protocol.CMBigHit,
		protocol.CMPowerHit, protocol.CMWideHit, protocol.CMFireHit:
		return protocol.CMHit
	}
	return ident
}

// checkActionTransition — Delphi CheckActionStatus（ObjBase.pas:25226-25365）：
// 不同动作之间的转换间隔。连续相同动作不受限（ObjBase.pas:25253-25258）；
// 动作不同且方向改变时按四组合取间隔：跑位刺杀 RunLongHit / 跑位普攻 RunHit /
// 走位普攻 WalkHit / 跑位魔法 RunMagic（ObjBase.pas:25266-25327），
// 施法的通用转换间隔最多取施法间隔。无论通过与否都记录本次动作。
func (p *PlayObject) checkActionTransition(now int64, ident, dir int, server *netserver.TCPServer) bool {
	ident = normalizeActionIdent(ident)
	if ident == p.OldIdent {
		return true
	}
	cfg := p.Engine.Config
	interval := cfg.GetActionInterval()
	if ident == protocol.CMSpell {
		interval = min(interval, cfg.GetSpellInterval())
	}
	if dir != p.OldDir {
		switch ident {
		case protocol.CMLongHit:
			if p.OldIdent == protocol.CMRun {
				interval = cfg.GetRunLongHitInterval()
			}
		case protocol.CMHit:
			switch p.OldIdent {
			case protocol.CMWalk:
				interval = cfg.GetWalkHitInterval()
			case protocol.CMRun:
				interval = cfg.GetRunHitInterval()
			}
		case protocol.CMSpell:
			if p.OldIdent == protocol.CMRun {
				interval = cfg.GetRunMagicInterval()
			}
		}
	}
	ok := p.checkActionSpeed(now, interval, &p.LastActionTick, ident, server)
	p.OldIdent = ident
	p.OldDir = dir
	return ok
}

// recordAction — 移动/转身成功后记录动作（Delphi m_wOldIdent/m_btOldDir,
// ObjBase.pas:25352-25353），供后续攻击/施法的转换间隔判定。
func (p *PlayObject) recordAction(ident, dir int) {
	p.OldIdent = normalizeActionIdent(ident)
	p.OldDir = dir
}

func hitSkillMagID(ident int) (int, bool) {
	switch ident {
	case protocol.CMPowerHit:
		return 7, true // 攻杀剑术
	case protocol.CMLongHit:
		return 12, true // 刺杀剑术
	case protocol.CMWideHit:
		return 25, true // 半月弯刀
	case protocol.CMCrsHit:
		return 39, true // 十字斩
	case protocol.CMTwinHit:
		return 40, true // 双龙斩（当前技能配置）
	default:
		return 0, false
	}
}

// HandleHit 处理近战出刀及其附带的剑术效果。
func (p *PlayObject) HandleHit(msg SendMessage, server *netserver.TCPServer) {
	p.handleHit(msg, server, time.Now().UnixMilli(), p.Engine.Config.GetHitIntervalTime(), false)
}

// lockedMeleePollInterval 是待处理攻击请求的轮询间隔。
const lockedMeleePollInterval = 10 * time.Millisecond

// processLockedMelee 消费一次攻击请求，并检查锁定目标是否仍在刀口。
func (p *PlayObject) processLockedMelee(server *netserver.TCPServer, now int64) {
	if now >= p.lockedMeleeUntil {
		return
	}
	interval := p.Engine.Config.GetHitIntervalTime()
	if now-p.HitTick < interval {
		return
	}
	p.lockedMeleeUntil = 0
	if p.Ghost || p.Death || p.OnHorse || p.envir == nil ||
		p.StatusTimeArr[POISON_STONE] > 0 {
		return
	}

	msg := p.lockedMelee
	if msg.Param2 == 1 && (p.envir.Flag.Safe || p.envir.Flag.NoHangup || IsSafeZone(p.envir, p.CurrX, p.CurrY)) {
		return
	}
	dx, dy := dirToOffset(msg.Param1)
	target := p.findAttackTarget(p.CurrX+dx, p.CurrY+dy)
	if (target == nil || target.ID != msg.TargetID) && !p.longHitDisabled && p.Job == 0 &&
		p.UseItems[protocol.UWeapon] != nil && p.findMagic(12) != nil {
		target = p.findAttackTarget(p.CurrX+2*dx, p.CurrY+2*dy)
	}
	if target == nil || target.ID != msg.TargetID || !p.canMeleeAttackTarget(target) {
		return
	}
	if msg.Param2 == 1 && p.envir.getMonsterByBase(target) == nil {
		return
	}
	if player := p.envir.getPlayerByBase(target); player != nil && p.IsProtectTarget(player) {
		return
	}
	if msg.Ident == protocol.CMPowerHit && !p.PowerHitReady {
		msg.Ident = protocol.CMHit
	}
	p.handleHit(msg, server, now, interval, true)
}

// handleHit 共用手动和锁定近战的剑术、命中与伤害结算。
func (p *PlayObject) handleHit(msg SendMessage, server *netserver.TCPServer, now, hitInterval int64, locked bool) {
	if now-p.HitTick < hitInterval {
		p.OverSpeedCount++
		p.LastSpeedViolationTick = now
		return
	}

	if (p.longHitDisabled && msg.Ident == protocol.CMLongHit) ||
		(p.wideHitDisabled && msg.Ident == protocol.CMWideHit) ||
		(p.twinHitDisabled && msg.Ident == protocol.CMTwinHit) {
		msg.Ident = protocol.CMHit
	}

	// Delphi: 动作转换间隔（跑砍/走砍/跑位刺杀四组合，ObjBase.pas:25246-25327）
	if locked && (p.OldIdent == protocol.CMHit || p.OldIdent == protocol.CMLongHit ||
		p.OldIdent == protocol.CMCrsHit || p.OldIdent == protocol.CMTwinHit) {
		p.recordAction(msg.Ident, msg.Param1)
	} else if !p.checkActionTransition(now, msg.Ident, msg.Param1, server) {
		return
	}

	var fireHit *PlayerMagic
	if msg.Ident == protocol.CMFireHit {
		if p.FireHitActive && now-p.FireHitTick < p.Engine.Config.GetFireHitWindow() &&
			p.UseItems[protocol.UWeapon] != nil {
			fireHit = p.findMagic(26)
		}
		if fireHit == nil {
			msg.Ident = protocol.CMHit
		}
	} else if magID, ok := hitSkillMagID(msg.Ident); ok && p.findMagic(magID) == nil {
		msg.Ident = protocol.CMHit
	}

	p.CheckWeaponUpgradeStatus(server)
	if p.UseItems[protocol.UWeapon] == nil && msg.Ident != protocol.CMHit {
		return
	}

	// Delphi: TwinHit 冷却 (ObjBase.pas:9797)
	if msg.Ident == protocol.CMTwinHit {
		if now-p.TwinHitTick < p.Engine.Config.GetTwinHitCooldown() {
			msg.Ident = protocol.CMHit
		} else {
			p.TwinHitTick = now
		}
		p.SendSpecialAttackFlags(server)
	}

	p.HitTick = now

	// Delphi: 攻击延迟回血 Dec(m_nHealthTick, 30) (ObjBase.pas:8876-8880)
	p.lastRegenTick = now

	dir := msg.Param1
	if dir < 0 || dir > 7 {
		return
	}
	p.Dir = dir

	if p.envir == nil {
		return
	}

	// Delphi: CM_HEAVYHIT + 鹤嘴锄(Shape=19) + 前方格不可通行 → 挖矿
	// (ObjBase.pas:8823-8856)；挖矿失败（无矿脉）则回退普通重击。
	if msg.Ident == protocol.CMHeavyHit && !IsSafeZone(p.envir, p.CurrX, p.CurrY) {
		if weapon := p.UseItems[protocol.UWeapon]; weapon != nil && weapon.Dura > 0 && p.ItemDB != nil {
			if def := p.ItemDB.GetByIdx(int(weapon.WIndex)); def != nil && def.Shape == 19 {
				fdx, fdy := dirToOffset(dir)
				fx, fy := p.CurrX+fdx, p.CurrY+fdy
				if !p.envir.CanWalk(fx, fy) && p.tryMineAt(server, fx, fy) {
					server.SendRaw(p.Session.ID, "#=DIG!")
					sendCtrl(server, p.Session.ID, "GOOD")
					return
				}
			}
		}
	}
	// 刺杀穿透与其他剑术叠加。空手攻击和已结算的挖矿动作不触发穿透。
	longHit := !p.longHitDisabled && p.Job == 0 && p.UseItems[protocol.UWeapon] != nil && p.findMagic(12) != nil

	// Delphi: PowerHit 自动蓄力 (ObjBase.pas:8862-8875)
	p.advancePowerHitCharge(msg.Ident, server)

	// 蓝量不足时先回退普攻，再选择出刀动画。
	if (msg.Ident == protocol.CMWideHit || msg.Ident == protocol.CMCrsHit) && !p.consumeSkillMP(msg.Ident, server) {
		msg.Ident = protocol.CMHit
	}

	// 烈火出刀消耗蓄力，冷却从本次出刀重新计算。
	if fireHit != nil {
		p.FireHitActive = false
		p.FireHitTick = now
		server.SendRaw(p.Session.ID, "#+UFIR!")
	}

	// 确定广播 RM_ 类型
	rmIdent := RM_HIT
	switch {
	case fireHit != nil:
		rmIdent = RM_FIREHIT
	case p.PowerHitReady && (msg.Ident == protocol.CMHit || msg.Ident == protocol.CMLongHit):
		rmIdent = RM_POWERHIT
		msg.Ident = protocol.CMPowerHit
		p.PowerHitReady = false
	case msg.Ident == protocol.CMHeavyHit:
		rmIdent = RM_HEAVYHIT
	case msg.Ident == protocol.CMBigHit:
		rmIdent = RM_BIGHIT
	case msg.Ident == protocol.CMPowerHit:
		rmIdent = RM_POWERHIT
	case msg.Ident == protocol.CMLongHit:
		rmIdent = RM_LONGHIT
	case msg.Ident == protocol.CMWideHit:
		rmIdent = RM_WIDEHIT
	case msg.Ident == protocol.CMCrsHit:
		rmIdent = RM_CRSHIT
	case msg.Ident == protocol.CMTwinHit:
		rmIdent = RM_TWINHIT
	}
	if longHit && (rmIdent == RM_HIT || rmIdent == RM_HEAVYHIT || rmIdent == RM_BIGHIT) {
		rmIdent = RM_LONGHIT
	}
	p.SendRefMsg(rmIdent, dir, p.CurrX, p.CurrY, "")
	if !locked {
		sendCtrl(server, p.Session.ID, "GOOD")
	}

	// 对齐客户端 HA 挥刀模板的第 2 帧（从 0 计数），逐帧缩放攻速。
	frame := int64(85)
	switch rmIdent {
	case RM_HEAVYHIT:
		frame = 90
	case RM_BIGHIT:
		frame = 70
	}
	impact := now + 2*protocol.ScaleActionInterval(frame, p.Engine.Config.getGameplayRates().AttackSpeed)
	x, y := p.CurrX, p.CurrY
	p.combatActions = append(p.combatActions, combatAction{impact, p.envir, func() {
		if p.CurrX == x && p.CurrY == y {
			p.resolveMelee(server, msg, longHit, fireHit)
		}
	}})
}

// resolveMelee 按命中帧的刀口位置判定正面、刺杀和范围伤害。
func (p *PlayObject) resolveMelee(server *netserver.TCPServer, msg SendMessage, longHit bool, fireHit *PlayerMagic) {
	dir := msg.Param1
	dx, dy := dirToOffset(dir)

	// 一刀可能命中多格，每种剑术只练一次，升级后的属性从下一刀生效。
	var frontHit, pierced, splash bool
	defer func() {
		if !frontHit && !pierced && !splash {
			return
		}
		if basic := p.findMagic(3); basic != nil && p.UseItems[protocol.UWeapon] != nil {
			p.trainSkill(basic, server)
		}
		if pierced {
			p.trainSkill(p.findMagic(12), server)
		}
		if frontHit && msg.Ident == protocol.CMPowerHit {
			p.trainSkill(p.findMagic(7), server)
		}
		if msg.Ident == protocol.CMWideHit && (frontHit || splash) {
			p.trainSkill(p.findMagic(25), server)
		}
		if fireHit != nil && (frontHit || pierced) {
			p.trainSkill(fireHit, server)
		}
	}()

	// 刺杀对正前方第二格造成双倍伤害，无视物防，并计入同一刀的烈火加成。
	if longHit {
		if target := p.findAttackTarget(p.CurrX+dx*2, p.CurrY+dy*2); target != nil && p.canMeleeAttackTarget(target) {
			player := p.envir.getPlayerByBase(target)
			if player == nil || !p.IsProtectTarget(player) {
				if p.hitCheck(target) {
					attack := p.rollMeleePower(fireHit, protocol.CMLongHit)
					p.applyDamage(server, target, max(1, attack)*2, protocol.StruckMelee)
					pierced = true
				} else {
					p.sendMeleeDodge(server, target)
				}
			}
		}
	}

	// 半月与十字斩附带范围伤害，正前方仍走普通近战结算。
	attack := p.rollMeleePower(fireHit, msg.Ident)
	switch msg.Ident {
	case protocol.CMWideHit:
		splash = p.doWideAttack(server, dir, 25, attack, []int{-1, 1, 2})
	case protocol.CMCrsHit:
		splash = p.doWideAttack(server, dir, 39, attack, []int{-1, 1, 2, 3, 4, 5, 6})
	}

	target := p.findAttackTarget(p.CurrX+dx, p.CurrY+dy)

	if target == nil {
		if p.Engine.Castle != nil && p.envir.Castle != nil && !IsSafeZone(p.envir, p.CurrX, p.CurrY) {
			attackX, attackY := p.CurrX+dx, p.CurrY+dy
			damage := p.rollDC()
			if p.Engine.Castle.HandleStructureDamage(server, p.Engine, attackX, attackY, damage) {
				p.SendRefMsg(RM_HIT, dir, attackX, attackY, "")
			}
		}
		return
	}

	// Delphi: IsProperTarget 攻击模式检查 (ObjBase.pas:21495)
	if !p.canMeleeAttackTarget(target) {
		return
	}

	// Delphi: IsProtectTarget 等级保护 (ObjBase.pas:21258-21330)
	if tp := p.envir.getPlayerByBase(target); tp != nil && p.IsProtectTarget(tp) {
		return
	}

	// Delphi: 命中/闪避 (ObjBase.pas:22243)
	if !p.hitCheck(target) {
		p.sendMeleeDodge(server, target)
		return
	}

	damage := meleeDamage(target, attack)
	if damage <= 0 {
		return
	}
	p.applyDamage(server, target, damage, protocol.StruckMelee)
	frontHit = true
}

// canMeleeAttackTarget 检查攻击模式及安全区保护，普通怪物可在区内受击。
func (p *PlayObject) canMeleeAttackTarget(target *BaseObject) bool {
	if !p.CanAttackTarget(target) {
		return false
	}
	if !IsSafeZone(p.envir, p.CurrX, p.CurrY) && !IsSafeZone(p.envir, target.CurrX, target.CurrY) {
		return true
	}
	// 保留玩家、玩家宠物及攻城建筑的安全区保护。
	switch obj := p.envir.getObjectByID(target.ID).(type) {
	case *PlayObject:
		return false
	case *MonsterObject:
		return obj.PlayerMasterID == 0 && !obj.IsStructure
	}
	return true
}

// doWideAttack 结算主目标以外的剑气伤害（ObjBase.pas:22028-22075）。
func (p *PlayObject) doWideAttack(server *netserver.TCPServer, dir, magID, attack int, offsets []int) bool {
	pm := p.findMagic(magID)
	// 技能等级上限为 3，先做等级缩放再按 Delphi Round 取整。
	damage := int(math.RoundToEven(float64(attack*(pm.Level+2)) / 13))
	if damage <= 0 {
		return false
	}

	hit := false
	for _, off := range offsets {
		d := ((dir+off)%8 + 8) % 8
		ddx, ddy := dirToOffset(d)
		t := p.findAttackTarget(p.CurrX+ddx, p.CurrY+ddy)
		if t == nil {
			continue
		}
		if !p.canMeleeAttackTarget(t) {
			continue
		}
		player := p.envir.getPlayerByBase(t)
		if player != nil && p.IsProtectTarget(player) {
			continue
		}
		if !p.hitCheck(t) {
			p.sendMeleeDodge(server, t)
			continue
		}
		p.applyDamage(server, t, damage, protocol.StruckMelee)
		hit = true
	}
	return hit
}

// sendMeleeDodge 仅向出刀者反馈闪避。SM_STRUCK 的伤害为 0，客户端仅显示飘字。
func (p *PlayObject) sendMeleeDodge(server *netserver.TCPServer, target *BaseObject) {
	msg := protocol.MakeDefaultMsg(protocol.SMStruck, target.ID, target.WAbil.HP, target.WAbil.MaxHP, 0)
	body := protocol.EncodeBuffer(protocol.EncodeMessageBodyWL(&protocol.MessageBodyWL{LTag1: p.ID}))
	server.Send(p.Session.ID, msg, body)
}

// hitCheck 沿用 Delphi 命中判定，战士近战打怪时每 5 级额外获得 1 点准确。
func (p *PlayObject) hitCheck(target *BaseObject) bool {
	hit := p.HitPoint
	if p.Job == 0 && p.envir != nil && p.envir.getMonsterByBase(target) != nil {
		hit += int(p.WAbil.Level) / 5
	}
	return hit >= rand.Intn(max(1, target.SpeedPoint))
}

// rollDC — 仅掷 DC 骰（不含防御减伤），用于攻城等场景。
func (p *PlayObject) rollDC() int {
	loDC := int(p.WAbil.DC & 0xFFFF)
	hiDC := int(p.WAbil.DC >> 16)
	if hiDC > loDC {
		return loDC + rand.Intn(hiDC-loDC+1)
	}
	if loDC < 1 {
		return 1
	}
	return loDC
}

// advancePowerHitCharge — Delphi PowerHit 自动蓄力 (ObjBase.pas:8862-8875)
func (p *PlayObject) advancePowerHitCharge(ident int, server *netserver.TCPServer) {
	pm := p.findMagic(7) // 攻杀剑术
	if pm == nil {
		return
	}
	if ident == protocol.CMPowerHit {
		if p.PowerHitReady {
			p.PowerHitReady = false
		}
		return
	}
	p.PowerHitCount--
	if p.PowerHitCount <= 0 {
		p.PowerHitReady = true
		maxCycle := max(7-pm.Level, 1)
		p.PowerHitCount = rand.Intn(maxCycle) + 1
		if server != nil {
			p.SendSpecialAttackFlags(server)
		}
	}
}

// consumeSkillMP — Delphi 半月/CRS 消耗 MP (ObjBase.pas:18788-18811)
func (p *PlayObject) consumeSkillMP(ident int, server *netserver.TCPServer) bool {
	var magID int
	switch ident {
	case protocol.CMWideHit:
		magID = 25
	case protocol.CMCrsHit:
		magID = 39
	default:
		return true
	}
	pm := p.findMagic(magID)
	if pm == nil {
		return false
	}
	var def *MagicDef
	if p.MagicDB != nil {
		def = p.MagicDB.GetByID(magID)
	}
	cost := 0
	if def != nil {
		cost = def.spellCost(pm.Level)
	}
	if int(p.WAbil.MP) < cost {
		return false
	}
	p.WAbil.MP -= uint16(cost)
	p.sendHealthSpell(server)
	return true
}

func (p *PlayObject) findAttackTarget(x, y int) *BaseObject {
	if p.envir == nil {
		return nil
	}
	if x < 0 || x >= p.envir.Width || y < 0 || y >= p.envir.Height {
		return nil
	}
	idx := y*p.envir.Width + x
	for _, o := range p.envir.Cells[idx].ObjList {
		if o.Type != OS_MOVINGOBJECT {
			continue
		}
		switch obj := o.Obj.(type) {
		case *MonsterObject:
			if !obj.Death && !obj.Ghost {
				return obj.BaseObject
			}
		case *PlayObject:
			if obj.ID != p.ID && !obj.Death && !obj.Ghost {
				return obj.BaseObject
			}
		}
	}
	return nil
}

// rollAttackPower 按原版 GetAttackPower 结算幸运、诅咒和人物攻击倍率。
func (p *PlayObject) rollAttackPower(base int, ability uint32) int {
	low := int(ability & 0xffff)
	high := max(low, int(ability>>16))
	attack := getRPow(int(ability))
	if p.Luck > 0 && rand.Intn(10-min(9, p.Luck)) == 0 {
		attack = high
	} else if p.Luck < 0 && rand.Intn(10-min(9, -p.Luck)) == 0 {
		attack = low
	}
	attack += base
	if rate := p.PowerRate; rate > 0 && rate != 100 {
		attack = int(math.RoundToEven(float64(attack*rate) / 100))
	}
	return attack
}

// rollMeleePower 掷出本刀攻击力，供主目标及剑气目标共用。
func (p *PlayObject) rollMeleePower(fireHit *PlayerMagic, ident int) int {
	attack := p.rollAttackPower(0, p.WAbil.DC)
	// 烈火按等级增加攻击力，供贴身伤害和刺杀穿透使用。
	if fireHit != nil {
		percent := (fireHit.Level + 1) * 40
		attack += int(math.RoundToEven(float64(attack*percent) / 100))
	}
	// 攻杀和双龙斩先增加本刀攻击力，再扣目标物防（ObjBase.pas:22119-22141、22254）。
	switch ident {
	case protocol.CMPowerHit:
		attack += p.HitPlus
	case protocol.CMTwinHit:
		attack += int(math.RoundToEven(float64(attack*p.HitDouble) / 10))
	}

	return attack
}

// meleeDamage 按目标物防区间减伤，防御足够时完全抵挡。
func meleeDamage(target *BaseObject, attack int) int {
	return max(0, attack-getRPow(int(target.WAbil.AC)))
}

// struckDamage 先计算技能盾和红毒，再由装备护盾消耗魔法值抵扣伤害。
func (p *PlayObject) struckDamage(server *netserver.TCPServer, damage int, ignoreShield bool, cfg *ServerConfig) int {
	if damage <= 0 || p.SuperManMode {
		return 0
	}
	if remaining := p.StatusTimeArr[STATE_BUBBLEDEFENCE]; remaining > 0 {
		damage = int(math.RoundToEven(float64(damage*(p.bubbleLevel+2)*8) / 100))
		p.StatusTimeArr[STATE_BUBBLEDEFENCE] = max(1, remaining-3)
	}
	if p.StatusTimeArr[POISON_DAMAGEARMOR] > 0 {
		damage += int(math.RoundToEven(float64(damage) / float64(cfg.GetRedPoisonBonus())))
	}
	if p.HasMagicShield && !ignoreShield && p.WAbil.MP > 0 && damage > 0 {
		ratio := float64(cfg.GetMagicShieldRatio()) / 100
		cost := int(math.RoundToEven(float64(damage) * ratio))
		spent := min(cost, int(p.WAbil.MP))
		p.WAbil.MP -= uint16(spent)
		p.sendHealthSpell(server)
		damage = int(math.RoundToEven(float64(cost-spent) / ratio))
	}
	return damage
}

// applyDamage 处理玩家对目标造成的伤害及受击效果。
func (p *PlayObject) applyDamage(server *netserver.TCPServer, target *BaseObject, damage int, kind int) {
	cfg := p.Engine.Config
	// GM 无敌模式（Delphi m_boSuperMan）：被攻击不扣血。
	if tp := p.envir.getPlayerByBase(target); tp != nil && tp.SuperManMode {
		return
	}
	// 安全区守卫不可被玩家伤害
	if mon := p.envir.getMonsterByBase(target); mon != nil && mon.IsSafeZoneGuard {
		return
	}
	// 城门/城墙：伤害转发城堡系统（Delphi 攻城伤害走 Castle 血量，
	// ObjMon2.pas:1061-1086），不走怪物实体；同步建筑外观状态。
	if mon := p.envir.getMonsterByBase(target); mon != nil && mon.IsStructure {
		if p.Engine != nil && p.Engine.Castle != nil {
			p.Engine.Castle.HandleStructureDamage(server, p.Engine, mon.CurrX, mon.CurrY, damage)
		}
		return
	}
	// 石化伏击的怪物（石像）未激活前免疫所有伤害，不扣血也不受击激活。
	if mon := p.envir.getMonsterByBase(target); mon != nil && mon.StoneMode {
		return
	}
	// Delphi TTrainer（ObjNpc.pas:2628-2676）：训练师为无敌沙袋，仅累计伤害统计
	if mon := p.envir.getMonsterByBase(target); mon != nil && isTrainer(mon) {
		mon.addTrainingDamage(server, p.ID, damage)
		return
	}
	// Delphi TSoccerBall（ObjMon2.pas:303-310）：m_boSuperMan 无敌，被击不扣血只触发踢滚
	if mon := p.envir.getMonsterByBase(target); mon != nil && mon.AIBehavior == AISoccerBall {
		mon.OnStruck(p.ID, time.Now().UnixMilli(), p.Engine, false)
		return
	}

	if tp := p.envir.getPlayerByBase(target); tp != nil {
		damage = tp.struckDamage(server, damage, p.HasUnMagicShield, cfg)
	} else if target.StatusTimeArr[POISON_DAMAGEARMOR] > 0 {
		damage += int(math.RoundToEven(float64(damage) / float64(cfg.GetRedPoisonBonus())))
	}

	hp := int(target.WAbil.HP)
	hp -= damage

	// Delphi: 麻痹戒指 Random(target.AntiPoison + nAttackPosionRate) == 0 (ObjBase.pas:22265)。
	// 目标佩戴防麻痹（139）时免疫（Magic.pas:1341 m_boUnParalysis）。
	if p.HasParalysis && damage > 0 {
		targetUnPara := false
		if tp := p.envir.getPlayerByBase(target); tp != nil {
			targetUnPara = tp.HasUnParalysis
		}
		if !targetUnPara {
			antiPoison := max(target.AntiPoison, 0)
			if rand.Intn(antiPoison+cfg.GetParalysisDenom()) == 0 {
				paraDuration := int16(cfg.GetParalysisDuration())
				if tp := p.envir.getPlayerByBase(target); tp != nil {
					tp.MakePoison(POISON_STONE, paraDuration, 0)
				} else if mon := p.envir.getMonsterByBase(target); mon != nil {
					mon.StatusTimeArr[POISON_STONE] = paraDuration
				}
			}
		}
	}

	if hp < 0 {
		hp = 0
	}
	target.WAbil.HP = uint16(hp)

	// Delphi: 动物肉质按伤害类型下降——物理被击 -rand(300)
	//（TAnimalObject.Struck，ObjBase.pas:2807-2811）；魔法 -伤害×1000
	//（ObjBase.pas:4517，用魔法盾吸收后的最终伤害）。绿毒每跳 -1000
	// 在怪物 Run 内独立处理（monsterobject.go）。
	if damage > 0 {
		if mon := p.envir.getMonsterByBase(target); mon != nil && mon.Animal {
			if kind == protocol.StruckMagic {
				mon.MeatQuality -= damage * 1000
			} else {
				mon.MeatQuality -= rand.Intn(300)
			}
			if mon.MeatQuality < 0 {
				mon.MeatQuality = 0
			}
		}
	}

	// 仅当伤害>0 才向周围广播 SM_STRUCK（ObjBase.pas:5470）；
	// 魔法盾完全吸收（damage=0）时客户端不应播放受击动画。
	// SM_STRUCK 携带受击后 HP/MaxHP（ObjBase.pas:5508-5518），
	// 客户端血条数值据此实时更新。
	if damage > 0 {
		p.envir.broadcastStruckMsg(target, p.ID, int(target.WAbil.HP), int(target.WAbil.MaxHP), damage, kind)
		// 受击开启血条（Go 配置 showHPOnStruck，默认开启；
		// Delphi 原版无此行为，仅心灵启示开启）。致死伤害不开，
		// 死亡流程统一处理。
		if hp > 0 && p.Engine.Config.GetShowHPOnStruck() {
			target.StruckOpenHealth()
		}
		// 被"心灵启示"标记的目标同步血量（Delphi HealthSpellChanged
		// 仅 m_boShowHP 时广播，ObjBase.pas:2239-2249）。
		if target.ShowHP {
			p.envir.broadcastRefMsg(target, RM_HEALTHSPELLCHANGED, target.ID, int(target.WAbil.HP), 0, int(target.WAbil.MaxHP))
		}
	}

	// 攻击方武器磨损（Delphi ObjBase.pas:22255 + DoDamageWeapon:18967）：
	// 损量 = Random(5)+2 − 自身衣服 Source（btWeaponStrong），≤0 不磨损。
	if damage > 0 {
		if wp := p.UseItems[protocol.UWeapon]; wp != nil && wp.Dura > 0 {
			wear := rand.Intn(5) + 2
			if dress := p.UseItems[protocol.UDress]; dress != nil && p.ItemDB != nil {
				if def := p.ItemDB.GetByIdx(int(dress.WIndex)); def != nil && def.Source > 0 {
					wear -= int(def.Source)
				}
			}
			if wear > 0 {
				wear = cfg.ScaleEquipDuraWear(wear)
				oldUnit := int(wp.Dura) / 1000
				oldDura := wp.Dura
				if int(wp.Dura) <= wear {
					p.warnDuraBelow30(server, wp, oldDura, 0)
					p.UseItems[protocol.UWeapon] = nil
					p.RecalcAbilitys()
					p.updateAppearance()
					p.SendUseItemsFull(server)
					log.Logf(log.LevelInfo, "Items", "%s weapon broke (Dura was %d)", p.Name, wp.Dura)
				} else {
					wp.Dura -= uint16(wear)
					p.warnDuraBelow30(server, wp, oldDura, wp.Dura)
					// 显示粒度（Dura/1000）变化才下发（Delphi 18999-19007）。
					if int(wp.Dura)/1000 != oldUnit {
						p.sendDuraChange(server, wp)
					}
				}
			}
		}
	}

	if mon := p.envir.getMonsterByBase(target); mon != nil {
		now := time.Now().UnixMilli()
		p.LastTargetID = mon.ID
		p.LastTargetTick = now
		mon.OnStruck(p.ID, now, p.Engine, kind != protocol.StruckMelee)
	}

	// 被击方装备磨损与破碎（Delphi: StruckDamage, ObjBase.pas:22461）
	if tp := p.envir.getPlayerByBase(target); tp != nil {
		tp.LastHiterID = p.ID
		tp.LastHiterTick = time.Now().UnixMilli()

		// Delphi: 被玩家击中标记正当防卫旗 (ObjBase.pas:21220-21236)
		tp.SetPKFlag(p)

		// 基础损量 5..14；红毒（POISON_DAMAGEARMOR）×1.2
		//（Delphi StruckDamage，ObjBase.pas:22471-22476，nPosionDamagarmor=12）。
		nDam := rand.Intn(10) + 5
		if tp.StatusTimeArr[POISON_DAMAGEARMOR] > 0 {
			nDam = nDam * 12 / 10
		}
		nDam = cfg.ScaleEquipDuraWear(nDam)
		equipChanged := false
		// 衣服每击必掉（ObjBase.pas:22478-22516）。
		if tp.damageSlotDura(server, protocol.UDress, nDam) {
			equipChanged = true
		}
		// 全部槽位（含衣服）各 1/8 概率再判定一次
		//（ObjBase.pas:22517-22560：Low..High 无衣服豁免）。
		for i := range 13 {
			if tp.UseItems[i] != nil && tp.UseItems[i].Dura > 0 && rand.Intn(8) == 0 {
				if tp.damageSlotDura(server, i, nDam) {
					equipChanged = true
				}
			}
		}
		if equipChanged {
			tp.RecalcAbilitys()
			tp.updateAppearance()
			tp.SendUseItemsFull(server)
		}
	}

	if hp <= 0 {
		// 攻击者佩戴禁复活（144）时对方复活戒指不生效。
		if tp := p.envir.getPlayerByBase(target); tp != nil && tp.HasRevival && !p.HasUnRevival {
			tp.HasRevival = false
			tp.WAbil.HP = tp.WAbil.MaxHP / uint16(cfg.GetReviveHPRatio())
			tp.damageRevivalRings(server)
			tp.sendHealthSpell(server)
		} else {
			target.Death = true
			p.envir.broadcastDeathMsg(target, target.ID, target.CurrX, target.CurrY, target.Dir, true)

			if mon := p.envir.getMonsterByBase(target); mon != nil {
				mon.DeathTick = time.Now().UnixMilli()
				p.awardExp(server, mon)
			}
			if tp := p.envir.getPlayerByBase(target); tp != nil {
				tp.deathTick = time.Now().UnixMilli()
				tp.Death = true
				p.OnPlayerKilled(server, tp)
				// 被玩家击杀：默认不掉装备（Delphi boKillByHumanDropUseItem=False）。
				tp.DropDeathItems(server, false)
			}
		}
	} else {
		if tp := p.envir.getPlayerByBase(target); tp != nil {
			tp.sendHealthSpell(server)
		}
	}

	// Delphi: 虹魔套装吸血 (ObjBase.pas:22272-22281)
	if p.HongMoSuite > 0 && damage > 0 {
		heal := damage * p.HongMoSuite / 100
		if heal > 0 {
			hp := min(int(p.WAbil.HP)+heal, int(p.WAbil.MaxHP))
			p.WAbil.HP = uint16(hp)
			p.sendHealthSpell(server)
		}
	}

	log.Logf(log.LevelInfo, "Combat", "%s attacked %s dealing %d damage (HP: %d/%d)",
		p.Name, target.Name, damage, hp, target.WAbil.MaxHP)
}

func (p *PlayObject) sendHitToClient(server *netserver.TCPServer, smIdent uint16, msg SendMessage) {
	if p.envir == nil {
		return
	}
	obj := p.envir.getObjectByID(msg.SourceID)
	src := objectBase(obj)
	if src == nil {
		return
	}
	resp := protocol.MakeDefaultMsg(smIdent, src.ID, uint16(src.CurrX), uint16(src.CurrY), uint16(src.Dir))
	body := protocol.EncodeBuffer(p.encodeCharDesc(objectFeature(obj), objectFeatureEx(obj)))
	server.Send(p.Session.ID, resp, body)
}

// sendStruckToClient 对应 Delphi RM_STRUCK→SM_STRUCK（ObjBase.pas:5508-5518）：
// Recog=受害者 ID，Param=受害者 HP，Tag=MaxHP，Series=伤害，
// body=TMessageBodyWL{lParam1=feature, lParam2=charStatus, lTag1=攻击者 ID,
// lTag2=命中类型}。broadcastStruckMsg 约定：Param1=HP, Param2=MaxHP,
// Param3=damage, Dir=命中类型，TargetID=攻击者 ID。
func (p *PlayObject) sendStruckToClient(server *netserver.TCPServer, msg SendMessage) {
	p.rememberVisibleHealth(msg.SourceID, uint16(msg.Param1), uint16(msg.Param2))
	resp := protocol.MakeDefaultMsg(protocol.SMStruck, msg.SourceID, uint16(msg.Param1), uint16(msg.Param2), uint16(msg.Param3))
	obj := any(nil)
	if p.envir != nil {
		obj = p.envir.getObjectByID(msg.SourceID)
	}
	wl := protocol.MessageBodyWL{
		LParam1: objectFeature(obj),
		LParam2: int32(objectCharStatus(obj)),
		LTag1:   msg.TargetID,
		LTag2:   int32(msg.Dir),
	}
	body := protocol.EncodeBuffer(protocol.EncodeMessageBodyWL(&wl))
	server.Send(p.Session.ID, resp, body)
}

func (p *PlayObject) sendDeathToClient(server *netserver.TCPServer, msg SendMessage) {
	// Param3==1 表示新鲜击杀 → SM_NOWDEATH（客户端播放死亡
	// 动画）；否则 SM_DEATH（直接显示尸体/骨架）。
	ident := uint16(protocol.SMDeath)
	if msg.Param3 == 1 {
		ident = protocol.SMNowDeath
	}
	resp := protocol.MakeDefaultMsg(ident, msg.SourceID, uint16(msg.Param1), uint16(msg.Param2), uint16(msg.Dir))
	// Delphi SM_DEATH/SM_NOWDEATH 携带 TCharDesc body（ObjBase.pas:5547-5549），
	// 后进入视野的玩家靠它创建尸体 actor（PlayScn.pas:2321-2338）。
	body := ""
	if p.envir != nil {
		if obj := p.envir.getObjectByID(msg.SourceID); obj != nil {
			body = protocol.EncodeBuffer(p.encodeCharDesc(objectFeature(obj), int32(objectCharStatus(obj))))
		}
	}
	server.Send(p.Session.ID, resp, body)
}

// sendSkeletonToClient 对应 Delphi RM_SKELETON→SM_SKELETON
// （ObjBase.pas:5558-5568），body=TCharDesc。
func (p *PlayObject) sendSkeletonToClient(server *netserver.TCPServer, msg SendMessage) {
	resp := protocol.MakeDefaultMsg(protocol.SMSkeleton, msg.SourceID, uint16(msg.Param1), uint16(msg.Param2), uint16(msg.Dir))
	body := ""
	if p.envir != nil {
		if obj := p.envir.getObjectByID(msg.SourceID); obj != nil {
			body = protocol.EncodeBuffer(p.encodeCharDesc(objectFeature(obj), int32(objectCharStatus(obj))))
		}
	}
	server.Send(p.Session.ID, resp, body)
}

// sendAliveToClient 对应 Delphi RM_ALIVE→SM_ALIVE（城门修复/复活），
// body=TCharDesc（SM_ALIVE 在 Delphi NewActor 列表中，PlayScn.pas:2323-2326）。
func (p *PlayObject) sendAliveToClient(server *netserver.TCPServer, msg SendMessage) {
	resp := protocol.MakeDefaultMsg(protocol.SMAlive, msg.SourceID, uint16(msg.Param1), uint16(msg.Param2), uint16(msg.Dir))
	body := ""
	if p.envir != nil {
		if obj := p.envir.getObjectByID(msg.SourceID); obj != nil {
			body = protocol.EncodeBuffer(p.encodeCharDesc(objectFeature(obj), int32(objectCharStatus(obj))))
		}
	}
	server.Send(p.Session.ID, resp, body)
}

// objectCharStatus 计算状态位（Delphi m_nCharStatus，StatusChanged
// ObjBase.pas:20139-20142）：StatusTimeArr[i]>0 → bit(31-i)。
// ShowHP 时并入 STATE_OPENHEATH 低字位（GetCharStatus，
// ObjBase.pas:20074-20088）。
func objectCharStatus(obj any) uint32 {
	base := objectBase(obj)
	if base == nil {
		return 0
	}
	return base.characterStatus()
}

// characterStatus 汇总角色当前状态和公开血条标志。
func (base *BaseObject) characterStatus() uint32 {
	status := uint32(0)
	for i := range 12 {
		if base.StatusTimeArr[i] > 0 {
			status |= 0x80000000 >> uint(i)
		}
	}
	if base.ShowHP {
		status |= STATE_OPENHEATH
	}
	if base.StoneMode {
		status |= protocol.StateStoneMode
	}
	return status
}

// sendDigUpToClient 对应 Delphi RM_DIGUP→SM_DIGUP（ObjBase.pas:6077-6090）：
// Series=MakeWord(dir, light)；body=TMessageBodyWL{feature, charStatus, 0, 0}。
// Go SendRefMsg 约定：Param1=dir, Param2=x, Param3=y。
func (p *PlayObject) sendDigUpToClient(server *netserver.TCPServer, msg SendMessage) {
	resp := protocol.MakeDefaultMsg(protocol.SMDigUp, msg.SourceID, uint16(msg.Param2), uint16(msg.Param3), uint16(msg.Param1&0xFF))
	body := ""
	if p.envir != nil {
		if obj := p.envir.getObjectByID(msg.SourceID); obj != nil {
			buf := make([]byte, 16)
			binary.LittleEndian.PutUint32(buf[0:4], uint32(objectFeature(obj)))
			binary.LittleEndian.PutUint32(buf[4:8], objectCharStatus(obj))
			body = protocol.EncodeBuffer(buf)
		}
	}
	server.Send(p.Session.ID, resp, body)
}

// sendDigDownToClient 对应 Delphi RM_DIGDOWN→SM_DIGDOWN
// （ObjBase.pas:6091-6099），空 body。
func (p *PlayObject) sendDigDownToClient(server *netserver.TCPServer, msg SendMessage) {
	resp := protocol.MakeDefaultMsg(protocol.SMDigDown, msg.SourceID, uint16(msg.Param2), uint16(msg.Param3), 0)
	server.Send(p.Session.ID, resp, "")
}

// sendFlyAxeToClient 对应 Delphi RM_FLYAXE→SM_FLYAXE（ObjBase.pas:6100-6117）。
// body=TMessageBodyW 8 字节{目标x, 目标y, 目标ID低/高字}。
// 约定：Param1=x, Param2=y, Dir=dir, Param3=目标ID；目标不存在则不发。
func (p *PlayObject) sendFlyAxeToClient(server *netserver.TCPServer, msg SendMessage) {
	if p.envir == nil {
		return
	}
	tb := objectBase(p.envir.getObjectByID(int32(msg.Param3)))
	if tb == nil {
		return
	}
	buf := make([]byte, 8)
	binary.LittleEndian.PutUint16(buf[0:2], uint16(tb.CurrX))
	binary.LittleEndian.PutUint16(buf[2:4], uint16(tb.CurrY))
	binary.LittleEndian.PutUint16(buf[4:6], uint16(uint32(tb.ID)&0xFFFF))
	binary.LittleEndian.PutUint16(buf[6:8], uint16(uint32(tb.ID)>>16))
	resp := protocol.MakeDefaultMsg(protocol.SMFlyAxe, msg.SourceID, uint16(msg.Param1), uint16(msg.Param2), uint16(msg.Dir))
	server.Send(p.Session.ID, resp, protocol.EncodeBuffer(buf))
}

// sendLightingToClient 对应 Delphi RM_LIGHTING→SM_LIGHTING
// （ObjBase.pas:6118-6133）。body=TMessageBodyWL 16 字节
// {目标x, 目标y, 目标ID, wParam}。约定同 sendFlyAxeToClient。
func (p *PlayObject) sendLightingToClient(server *netserver.TCPServer, msg SendMessage) {
	if p.envir == nil {
		return
	}
	tb := objectBase(p.envir.getObjectByID(int32(msg.Param3)))
	if tb == nil {
		return
	}
	buf := make([]byte, 16)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(uint16(tb.CurrX)))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(uint16(tb.CurrY)))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(tb.ID))
	binary.LittleEndian.PutUint32(buf[12:16], uint32(uint16(msg.Dir)))
	resp := protocol.MakeDefaultMsg(protocol.SMLighting, msg.SourceID, uint16(msg.Param1), uint16(msg.Param2), uint16(msg.Dir))
	server.Send(p.Session.ID, resp, protocol.EncodeBuffer(buf))
}

// awardExp 结算杀怪经验，组队平分后按每名角色结算前的等级应用倍率。
func (p *PlayObject) awardExp(server *netserver.TCPServer, mon *MonsterObject) {
	exp := mon.Exp
	if exp <= 0 {
		exp = p.Engine.Config.GetFallbackExp()
	}
	if p.Engine != nil && p.Engine.Lua != nil {
		exp = p.Engine.Lua.OnMonsterKill(server, p, mon, exp)
		if exp <= 0 {
			return
		}
	}

	// Delphi: 经验倍率 (ObjBase.pas:1828-1842)
	if rate := p.KillMonExpRate; rate > 0 && rate != 100 &&
		(p.KillMonExpRateTick == 0 || p.KillMonExpRateTick > time.Now().UnixMilli()) {
		exp = max(exp*rate/100, 1)
	}

	expRecipients := []*PlayObject{p}
	if party := p.partyOf(); party != nil && len(party.Members) > 1 {
		var recipients []*PlayObject
		for _, id := range party.Members {
			member := p.Engine.GetPlayer(id)
			if member != nil && !member.Ghost && !member.Death && member.MapName == p.MapName {
				recipients = append(recipients, member)
			}
		}
		if len(recipients) > 1 {
			expRecipients = recipients
			exp = max(1, exp/len(recipients))
		}
	}
	rates := p.Engine.Config.getGameplayRates()
	for _, recipient := range expRecipients {
		gain := exp * rates.KillExpMultiplier(recipient.WAbil.Level)
		if bonus := recipient.gemExpBonusPercent(); bonus > 0 {
			gain = gain * (100 + bonus) / 100
		}
		recipient.addExp(server, gain)
	}

	if len(p.SlaveIDs) > 0 {
		p.gainSlaveExp()
	}
}

// gemExpBonusPercent 返回宝石槽强化神珠（StdMode 59）提供的经验加成百分比。
func (p *PlayObject) gemExpBonusPercent() int {
	item := p.UseItems[protocol.UCharm]
	if item == nil || item.Dura <= 0 || p.ItemDB == nil {
		return 0
	}
	if def := p.ItemDB.GetByIdx(int(item.WIndex)); def != nil && def.StdMode == 59 {
		return 10
	}
	return 0
}

// addExp 发放经验并一次结算本次经验足以提升的所有等级。
func (p *PlayObject) addExp(server *netserver.TCPServer, exp int) {
	// Delphi: 地图 EXPRATE(n) 经验倍率（MapFlag.nEXPRATE）
	if p.envir != nil && p.envir.Flag.ExpRate > 1 {
		exp *= p.envir.Flag.ExpRate
	}
	p.WAbil.Exp += uint32(exp)

	// Delphi SM_WINEXP（ObjBase.pas:5577-5581）：Recog=新总经验，
	// Param/Tag=增量低/高字，客户端聊天框提示"已获得 N 点经验值.."。
	expMsg := protocol.MakeDefaultMsg(protocol.SMWinExp, int32(p.WAbil.Exp), uint16(exp&0xFFFF), uint16(exp>>16), 0)
	server.Send(p.Session.ID, expMsg, "")

	oldLevel := p.WAbil.Level
	for maxExp := p.GetMaxExp(); p.WAbil.Exp >= maxExp; maxExp = p.GetMaxExp() {
		p.WAbil.Exp -= maxExp
		p.WAbil.Level++
		p.BonusPoint += p.Engine.Config.GetBonusPerLevel()
	}
	leveledUp := p.WAbil.Level != oldLevel
	if leveledUp {
		p.RecalcAbilitys()
		p.WAbil.HP = p.WAbil.MaxHP
		p.WAbil.MP = p.WAbil.MaxMP

		// Delphi SM_LEVELUP（ObjBase.pas:5582-5596）：Recog=当前经验，Param=等级。
		levelMsg := protocol.MakeDefaultMsg(protocol.SMLevelUp, int32(p.WAbil.Exp), uint16(p.WAbil.Level), 0, 0)
		server.Send(p.Session.ID, levelMsg, "")

		log.Logf(log.LevelInfo, "Combat", "%s leveled up to %d", p.Name, p.WAbil.Level)
	}
	p.SendAbility(server)
	p.sendHealthSpell(server)
	if leveledUp {
		p.sendWeightChanged(server)
		if p.Engine != nil && p.Engine.Lua != nil {
			p.Engine.Lua.OnPlayerLevelUp(server, p, oldLevel, p.WAbil.Level)
		}
	}
}

func (p *PlayObject) GetMaxExp() uint32 {
	level := int(p.WAbil.Level)
	if level <= 0 {
		level = 1
	}
	if p.Engine != nil {
		if exp, ok := p.Engine.getExpForLevel(level); ok {
			return exp
		}
	}
	return uint32(level * level * 100)
}

func (p *PlayObject) sendHealthSpell(server *netserver.TCPServer) {
	// Delphi 格式（ObjBase.pas:5715-5723）：Recog=角色 ID、Param=HP、
	// Tag=MP、Series=MaxHP。MaxMP 不在本消息内，客户端由 SMAbility 提供。
	resp := protocol.MakeDefaultMsg(protocol.SMHealthSpellChanged,
		p.ID, uint16(p.WAbil.HP), uint16(p.WAbil.MP), uint16(p.WAbil.MaxHP))
	server.Send(p.Session.ID, resp, "")
	// 被"心灵启示"标记时向周围广播（ObjBase.pas:2239-2249）。
	if p.ShowHP && p.envir != nil {
		p.envir.broadcastRefMsg(p.BaseObject, RM_HEALTHSPELLCHANGED, p.ID, int(p.WAbil.HP), int(p.WAbil.MP), int(p.WAbil.MaxHP))
	}
}

func (p *PlayObject) Regenerate(server *netserver.TCPServer, now int64) {
	if p.Death {
		return
	}
	cfg := p.Engine.Config
	if now-p.lastRegenTick < cfg.GetHPRegenInterval() {
		return
	}
	p.lastRegenTick = now

	changed := false
	maxHP := int(p.WAbil.MaxHP)
	maxMP := int(p.WAbil.MaxMP)

	if int(p.WAbil.HP) < maxHP {
		regen := max(p.HealthRecover, 1)
		if base := maxHP / cfg.GetHPRegenRatio(); base > regen {
			regen = base
		}
		hp := min(int(p.WAbil.HP)+regen, maxHP)
		p.WAbil.HP = uint16(hp)
		changed = true
	}

	if int(p.WAbil.MP) < maxMP {
		regen := max(p.SpellRecover, 1)
		if base := maxMP / cfg.GetMPRegenRatio(); base > regen {
			regen = base
		}
		mp := min(int(p.WAbil.MP)+regen, maxMP)
		p.WAbil.MP = uint16(mp)
		changed = true
	}

	if changed {
		p.sendHealthSpell(server)
	}
}

// processLampDura 右手光源耐久消耗（Delphi UseLamp，ObjBase.pas:15825-15871）：
// 每 500ms 检查一次；仅 StdItem.Source=0 的物品掉耐久（Delphi 中
// 火把类 Source≠0 跳过，实际只有蜡烛类消耗）；归零销毁并下发 655。
func (p *PlayObject) processLampDura(server *netserver.TCPServer, now int64) {
	if p.Death || p.ItemDB == nil {
		return
	}
	if now-p.lastLampTick < 500 {
		return
	}
	p.lastLampTick = now
	item := p.UseItems[protocol.URightHand]
	if item == nil || item.Dura == 0 {
		return
	}
	def := p.ItemDB.GetByIdx(int(item.WIndex))
	if def == nil || def.Source != 0 {
		return
	}
	oldUnit := int(item.Dura) / 1000
	item.Dura--
	destroyed := item.Dura == 0
	if destroyed {
		p.UseItems[protocol.URightHand] = nil
		p.RecalcAbilitys()
		p.updateAppearance()
		p.SendUseItemsFull(server)
	} else if int(item.Dura)/1000 == oldUnit {
		return // 显示粒度（Dura/1000）未变化不下发
	}
	resp := protocol.MakeDefaultMsg(protocol.SMLampChangeDura, int32(item.Dura), 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
}

// damageRevivalRings 复活戒指触发掉耐久（Delphi ItemDamageRevivalRing，
// ObjBase.pas:3625-3670）：Shape∈{114,160,161,162} 的物品（或武器/
// 右手 AniCount 命中）各扣 1000 耐久，归零销毁。
func (p *PlayObject) damageRevivalRings(server *netserver.TCPServer) {
	if p.ItemDB == nil {
		return
	}
	changed := false
	for i := range 13 {
		it := p.UseItems[i]
		if it == nil || it.Dura == 0 {
			continue
		}
		def := p.ItemDB.GetByIdx(int(it.WIndex))
		if def == nil {
			continue
		}
		isRevival := false
		switch def.Shape {
		case 114, 160, 161, 162:
			isRevival = true
		}
		if !isRevival && (i == protocol.UWeapon || i == protocol.URightHand) {
			switch def.AniCount {
			case 114, 160, 161, 162:
				isRevival = true
			}
		}
		if !isRevival {
			continue
		}
		oldUnit := int(it.Dura) / 1000
		if int(it.Dura) <= 1000 {
			p.UseItems[i] = nil
			changed = true
		} else {
			it.Dura -= 1000
			if int(it.Dura)/1000 != oldUnit {
				p.sendDuraChange(server, it)
			}
		}
	}
	if changed {
		p.RecalcAbilitys()
		p.updateAppearance()
		p.SendUseItemsFull(server)
	}
}

// damageSlotDura 槽位装备扣耐久，返回物品是否破碎
// （Delphi StruckDamage 内循环，ObjBase.pas:22478-22560）。
func (p *PlayObject) damageSlotDura(server *netserver.TCPServer, slot, amount int) bool {
	it := p.UseItems[slot]
	if it == nil || it.Dura == 0 || amount <= 0 {
		return false
	}
	oldUnit := int(it.Dura) / 1000
	oldDura := it.Dura
	if int(it.Dura) <= amount {
		p.warnDuraBelow30(server, it, oldDura, 0)
		p.UseItems[slot] = nil
		return true
	}
	it.Dura -= uint16(amount)
	p.warnDuraBelow30(server, it, oldDura, it.Dura)
	if int(it.Dura)/1000 != oldUnit {
		p.sendDuraChange(server, it)
	}
	return false
}

// duraBelow30Crossed 判断持久是否从 30% 以上跌破 30%（整数比较避免浮点误差）。
func duraBelow30Crossed(oldDura, newDura, duraMax uint16) bool {
	if duraMax == 0 || oldDura <= newDura {
		return false
	}
	return int(oldDura)*10 >= int(duraMax)*3 && int(newDura)*10 < int(duraMax)*3
}

// warnDuraBelow30 装备持久跌破上限 30% 时提示玩家修理。
// 通过磨损前后的比例跨越判断，仅在跌破瞬间提示一次；修复后再次跌破会重新提示。
func (p *PlayObject) warnDuraBelow30(server *netserver.TCPServer, it *protocol.UserItem, oldDura, newDura uint16) {
	if it == nil || !duraBelow30Crossed(oldDura, newDura, it.DuraMax) {
		return
	}
	name := "装备"
	if p.ItemDB != nil {
		if def := p.ItemDB.GetByIdx(int(it.WIndex)); def != nil && def.Name != "" {
			name = def.Name
		}
	}
	p.sysMsg(server, fmt.Sprintf("【提示】%s 持久力已低于30%%（%d/%d），请及时修理或使用修复神水。",
		name, (int(newDura)+500)/1000, (int(it.DuraMax)+500)/1000))
}

// processIncHealth 处理渐进回复池（Delphi: Run 循环, ObjBase.pas:3782-3855）。
// 间隔 = 600 - min(400, Level*10) ms，每次回复 Level/10+5 点。
func (p *PlayObject) processIncHealth(server *netserver.TCPServer, now int64) {
	if p.IncHealth <= 0 && p.IncSpell <= 0 && p.IncHealing <= 0 {
		return
	}
	level := int(p.WAbil.Level)
	interval := max(int64(600-level*10), 200)
	if now-p.lastIncTick < interval {
		return
	}
	p.lastIncTick = now

	perTick := level/10 + 5
	changed := false

	if p.IncHealth > 0 && int(p.WAbil.HP) < int(p.WAbil.MaxHP) {
		heal := min(perTick, p.IncHealth)
		p.IncHealth -= heal
		hp := min(int(p.WAbil.HP)+heal, int(p.WAbil.MaxHP))
		p.WAbil.HP = uint16(hp)
		changed = true
	} else if int(p.WAbil.HP) >= int(p.WAbil.MaxHP) {
		p.IncHealth = 0
	}

	if p.IncSpell > 0 && int(p.WAbil.MP) < int(p.WAbil.MaxMP) {
		heal := min(perTick, p.IncSpell)
		p.IncSpell -= heal
		mp := min(int(p.WAbil.MP)+heal, int(p.WAbil.MaxMP))
		p.WAbil.MP = uint16(mp)
		changed = true
	} else if int(p.WAbil.MP) >= int(p.WAbil.MaxMP) {
		p.IncSpell = 0
	}

	if p.IncHealing > 0 && int(p.WAbil.HP) < int(p.WAbil.MaxHP) {
		heal := min(5, p.IncHealing)
		p.IncHealing -= heal
		hp := min(int(p.WAbil.HP)+heal, int(p.WAbil.MaxHP))
		p.WAbil.HP = uint16(hp)
		changed = true
	} else if int(p.WAbil.HP) >= int(p.WAbil.MaxHP) {
		p.IncHealing = 0
	}

	if changed {
		p.sendHealthSpell(server)
	}
}

// DropDeathItems 死亡掉落（Delphi Die，ObjBase.pas:20983-21015）：
// killedByMonster=false（被玩家杀）默认不掉装备
// （boKillByHumanDropUseItem=False，M2Share.pas:2019-2026）；
// 被怪物杀才掉（boKillByMonstDropUseItem=True）。
// 背包：非红名每件 1/nDieScatterBagRate，红名全掉。金币不掉
// （boDieDropGold=False）。FIGHT/FIGHT3 格斗区死亡不掉。
func (p *PlayObject) DropDeathItems(server *netserver.TCPServer, killedByMonster bool) {
	if p.envir == nil || p.HasAngry {
		return
	}
	if p.envir.Flag.Fight || p.envir.Flag.Fight3 {
		return
	}
	now := time.Now().UnixMilli()
	cfg := p.Engine.Config

	// 特效码 171/172：死亡不掉背包/装备（Delphi m_boNoDropItem/
	// m_boNoDropUseItem，ObjBase.pas:20690/20611）。
	if killedByMonster && !p.HasNoDropUseItem {
		equipRate := cfg.GetDropEquipRate()
		if p.PKLevel() > 2 {
			equipRate = cfg.GetDropEquipRateRed()
		}
		equipChanged := false
		// Delphi DropUseItems（ObjBase.pas:20689-20763）：只扫槽 0..8，
		// U_BUJUK 与腰带不参与死亡掉落。
		for i := 0; i <= 8 && i < len(p.UseItems); i++ {
			item := p.UseItems[i]
			if item == nil {
				continue
			}
			var def *ItemDef
			if p.ItemDB != nil {
				def = p.ItemDB.GetByIdx(int(item.WIndex))
			}
			// Reserved&8：死亡直接销毁。
			if def != nil && def.Reserved&8 != 0 {
				p.UseItems[i] = nil
				equipChanged = true
				continue
			}
			// Reserved&10：死亡保护，落地前拦截（修正 Delphi 原版
			// "地上有副本+身上仍装备"的复制 bug）。
			if def != nil && def.Reserved&10 != 0 {
				continue
			}
			// 禁脱列表物品不参与死亡掉落（M2Share.pas:4642-4660）。
			if def != nil && p.ItemDB.InDisableTakeOffList(item.WIndex) {
				continue
			}
			if rand.Intn(equipRate) == 0 {
				p.dropItemToGround(item, server, now)
				p.UseItems[i] = nil
				equipChanged = true
			}
		}
		if equipChanged {
			p.RecalcAbilitys()
			p.updateAppearance()
			p.SendUseItemsFull(server)
		}
	}

	// 背包：Delphi ScatterBagItems（ObjBase.pas:26648-26698）——
	// 红名（PKLevel>=2 且 boDieRedScatterBagAll）全掉，否则每件 1/3；
	// 特效码 171（m_boNoDropItem）或地图 NODROPITEM 不掉背包。
	if p.HasNoDropItem || p.envir.Flag.NoDropItem {
		return
	}
	dropAll := p.PKLevel() >= 2
	var remaining []*protocol.UserItem
	for _, item := range p.ItemList {
		var def *ItemDef
		if p.ItemDB != nil {
			def = p.ItemDB.GetByIdx(int(item.WIndex))
		}
		if def != nil && def.Reserved&8 != 0 {
			continue // 死亡销毁
		}
		if def != nil && def.Reserved&10 != 0 {
			remaining = append(remaining, item)
			continue // 死亡保护
		}
		if dropAll || rand.Intn(cfg.GetDropBagRate()) == 0 {
			p.dropItemToGround(item, server, now)
		} else {
			remaining = append(remaining, item)
		}
	}
	p.ItemList = remaining
	if len(remaining) == 0 {
		p.ItemList = nil
	}
}

func (p *PlayObject) dropItemToGround(item *protocol.UserItem, server *netserver.TCPServer, now int64) {
	name := "Item"
	looks := 0
	if p.ItemDB != nil {
		if def := p.ItemDB.GetByIdx(int(item.WIndex)); def != nil {
			name = def.Name
			looks = int(def.Looks)
			// Delphi DropItemDown（ObjBase.pas:1597-1603）：肉落地扣 2000 耐久。
			if def.StdMode == 40 {
				if int(item.Dura) > 2000 {
					item.Dura -= 2000
				} else {
					item.Dura = 0
				}
			}
			// 矿石随机外观（ObjBase.pas:1608-1611 GetRandomLook；
			// Delphi 源码 StdMode=45，GEEM2 库矿石为 43，两者均适用）。
			if (def.StdMode == 43 || def.StdMode == 45) && def.Shape > 0 {
				looks += rand.Intn(int(def.Shape))
			}
		}
	}
	dropX := p.CurrX + rand.Intn(3) - 1
	dropY := p.CurrY + rand.Intn(3) - 1
	p.Engine.mu.Lock()
	id := p.Engine.nextItemID
	p.Engine.nextItemID++
	p.Engine.mu.Unlock()
	gi := &GroundItem{
		ID:       id,
		Name:     name,
		Looks:    looks,
		X:        dropX,
		Y:        dropY,
		DropTick: now,
		UserItem: item,
	}
	// 每格满 5 件拒绝落地（Delphi 同样丢失该物品）。
	if p.envir.AddGroundItem(gi) == nil {
		return
	}
	resp := protocol.MakeDefaultMsg(protocol.SMItemShow, gi.ID, uint16(gi.X), uint16(gi.Y), uint16(gi.Looks))
	objs := p.envir.GetRangeObjects(p.CurrX, p.CurrY, p.ViewRange)
	for _, obj := range objs {
		if other, ok := obj.(*PlayObject); ok && !other.Ghost {
			if other.knownItems == nil {
				other.knownItems = make(map[int32]bool)
			}
			other.knownItems[gi.ID] = true
			if server != nil && other.Session != nil {
				server.Send(other.Session.ID, resp, encodeGroundItemName(gi))
			}
		}
	}
}

// resurrect 将自动复活的角色送到安全区并同步客户端地图和生命。
func (p *PlayObject) resurrect(server *netserver.TCPServer) {
	p.Death = false
	p.skeletonSent = false
	p.WAbil.HP = uint16(max(1, int(p.WAbil.MaxHP)/p.Engine.Config.GetReviveHPRatio()))
	p.WAbil.MP = p.WAbil.MaxMP / 2
	p.lastRegenTick = time.Now().UnixMilli()

	safeMap, safeX, safeY := GetSafeZonePoint()
	if p.MapMgr != nil {
		if env := p.MapMgr.FindMap(safeMap); env != nil && env.CanWalkAdmin(safeX, safeY) {
			p.EnterAnotherMap(server, env, safeX, safeY)
		}
	}

	resp := protocol.MakeDefaultMsg(protocol.SMAlive, p.ID, uint16(p.CurrX), uint16(p.CurrY), uint16(p.Dir))
	server.Send(p.Session.ID, resp, protocol.EncodeBuffer(p.encodeCharDesc(p.Feature(), p.FeatureEx())))
	p.SendRefMsg(RM_TURN, p.Dir, p.CurrX, p.CurrY, p.Name)
	p.sendHealthSpell(server)

	log.Logf(log.LevelInfo, "Combat", "%s resurrected at %s(%d,%d)", p.Name, p.MapName, p.CurrX, p.CurrY)
}

func IsSafeZone(envir *Environment, x, y int) bool {
	if envir == nil {
		return false
	}
	// Delphi: 地图级 SAFE 标志全图为安全区（ObjBase.pas:4473,21533 消费 boSAFE）
	if envir.Flag.Safe {
		return true
	}
	return CheckSafeZone(envir.Name, x, y)
}

// recallAllowed Delphi: NORECALL 地图禁止作为召回来源（MapFlag.boNORECALL）。
func recallAllowed(env *Environment) bool {
	return env == nil || !env.Flag.NoRecall
}

// incGold 增加金币（Delphi IncGold，ObjBase.pas:1978-1987）：
// 超过上限整体拒收（无部分收取），返回是否成功。
func (p *PlayObject) incGold(amount int) bool {
	if amount <= 0 {
		return true
	}
	maxGold := 10000000
	if p.Engine != nil {
		maxGold = p.Engine.Config.GetMaxGold()
	}
	if p.Gold+amount > maxGold {
		return false
	}
	p.Gold += amount
	return true
}

func (p *PlayObject) HandlePickup(msg SendMessage, server *netserver.TCPServer) {
	if p.envir == nil {
		return
	}
	// Delphi（ObjBase.pas:1695）：交易中禁止拾取。
	if p.Deal != nil {
		return
	}
	// Delphi 只拾取人物脚下格子的物品（GetItem(m_nCurrX, m_nCurrY)，
	// ObjBase.pas:1696），相邻格的物品需要走过去才能捡。
	item := p.envir.GetGroundItemAt(p.CurrX, p.CurrY)
	if msg.Param1 != 0 {
		item = nil
		for _, drop := range p.envir.GroundItems {
			if drop.ID == int32(msg.Param1) && drop.X == p.CurrX && drop.Y == p.CurrY {
				item = drop
				break
			}
		}
	}
	if item == nil {
		return
	}

	// 拾取保护：2 分钟内仅归属者/队友可拾取（Delphi: ClientPickUpItem, ObjBase.pas:1699）
	now := time.Now().UnixMilli()
	if item.OwnerID != 0 && item.OwnerID != p.ID && now-item.OwnerTick < pickupProtectMs {
		allowed := false
		if party := p.partyOf(); party != nil {
			if slices.Contains(party.Members, item.OwnerID) {
				allowed = true
			}
		}
		if !allowed {
			return
		}
	}

	if item.Gold > 0 {
		// 超上限整堆拒收不拆分（Delphi ObjBase.pas:1712/1727-1728）。
		if !p.incGold(item.Gold) {
			p.sysMsg(server, "金币已达到上限")
			return
		}
		resp := protocol.MakeDefaultMsg(protocol.SMGoldChanged, int32(p.Gold), 0, 0, 0)
		server.Send(p.Session.ID, resp, "")
		log.Logf(log.LevelInfo, "PlayObject", "%s picked up %d gold (total: %d)", p.Name, item.Gold, p.Gold)
	} else {
		added := false
		var addedItem *protocol.UserItem
		if item.UserItem != nil {
			if len(p.ItemList) < p.Engine.Config.GetMaxBagSlots() {
				// 负重检查（Delphi: IsAddWeightAvailable, ObjBase.pas:2085）
				if p.ItemDB != nil {
					if def := p.ItemDB.GetByIdx(int(item.UserItem.WIndex)); def != nil {
						if int(p.WAbil.Weight)+int(def.Weight) > int(p.WAbil.MaxWeight) {
							p.sysMsg(server, "物品太重，无法携带更多")
							return
						}
					}
				}
				p.ItemList = append(p.ItemList, item.UserItem)
				addedItem = item.UserItem
				added = true
			} else {
				p.sysMsg(server, "背包已满")
				return
			}
		} else if p.ItemDB != nil {
			if def := p.ItemDB.GetByName(item.Name); def != nil {
				addedItem, added = p.GiveItem(def.Idx)
			}
		}
		if added {
			// 拾取成功 → SM_ADDITEM + TClientItem body（Delphi SendAddItem，
			// ObjBase.pas:2094-2125）；客户端显示绿字"放到包囊"
			//（ClMain.pas:5253-5262）。SMDropItemSuccess 仅留给扔物品流程。
			if addedItem != nil && p.ItemDB != nil {
				if def := p.ItemDB.GetByIdx(int(addedItem.WIndex)); def != nil {
					ci := protocol.ClientItem{
						S:         StdItemOf(def),
						MakeIndex: addedItem.MakeIndex,
						Dura:      addedItem.Dura,
						DuraMax:   addedItem.DuraMax,
					}
					addMsg := protocol.MakeDefaultMsg(protocol.SMAddItem, 0, 0, 0, 0)
					server.Send(p.Session.ID, addMsg, protocol.EncodeBuffer(protocol.EncodeClientItem(&ci)))
				}
			}
			p.RecalcAbilitys()
			p.SendBagItemsFull(server)
			p.sendWeightChanged(server)
			log.Logf(log.LevelInfo, "PlayObject", "%s picked up %s", p.Name, item.Name)
		}
	}

	p.envir.RemoveGroundItem(item.ID)

	hideResp := protocol.MakeDefaultMsg(protocol.SMItemHide, item.ID, 0, 0, 0)
	objs := p.envir.GetRangeObjects(item.X, item.Y, p.ViewRange)
	for _, obj := range objs {
		op, ok := obj.(*PlayObject)
		if !ok || op.Ghost {
			continue
		}
		server.Send(op.Session.ID, hideResp, "")
	}
}

func (p *PlayObject) sendMoveFail(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMMoveFail, p.ID, uint16(p.CurrX), uint16(p.CurrY), uint16(p.Dir))
	server.Send(p.Session.ID, resp, "")
}

func (p *PlayObject) sendMovementToClient(server *netserver.TCPServer, smIdent uint16, msg SendMessage) {
	if p.envir == nil {
		return
	}
	obj := p.envir.getObjectByID(msg.SourceID)
	if obj == nil {
		return
	}
	resp := protocol.MakeDefaultMsg(smIdent, msg.SourceID, uint16(msg.Param2), uint16(msg.Param3), uint16(msg.Param1))
	// body=TCharDesc{feature, charStatus}（ObjBase.pas:5296-5299）。
	// 马/衣服特效改由 SMFeatureChanged 携带（ObjBase.pas:5456-5465）。
	body := protocol.EncodeBuffer(p.encodeCharDesc(objectFeature(obj), int32(objectCharStatus(obj))))
	server.Send(p.Session.ID, resp, body)
}

func (p *PlayObject) sendTurnToClient(server *netserver.TCPServer, msg SendMessage) {
	if p.envir == nil {
		return
	}
	obj := p.envir.getObjectByID(msg.SourceID)
	src := objectBase(obj)
	if src == nil {
		return
	}
	resp := protocol.MakeDefaultMsg(protocol.SMTurn, msg.SourceID, uint16(msg.Param2), uint16(msg.Param3), uint16(msg.Param1))
	// body=TCharDesc{feature, charStatus}（ObjBase.pas:5449-5454）。
	body := protocol.EncodeBuffer(p.encodeCharDesc(objectFeature(obj), int32(objectCharStatus(obj))))
	if name := src.displayName(); name != "" {
		body += protocol.EncodeString(name)
	}
	server.Send(p.Session.ID, resp, body)
	// Delphi RM_TURN 后紧跟 SM_FEATURECHANGED 携带扩展外观
	//（ObjBase.pas:5456-5465）：移动 body 不再带 featureEx 后，
	// 观察者客户端靠它获得马/衣服特效状态。
	p.sendFeatureChangedToClient(server, msg)
}

func (p *PlayObject) sendDisappearToClient(server *netserver.TCPServer, msg SendMessage) {
	resp := protocol.MakeDefaultMsg(protocol.SMDisappear, msg.SourceID, 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
}

func (p *PlayObject) sendFeatureChangedToClient(server *netserver.TCPServer, msg SendMessage) {
	if p.envir == nil {
		return
	}
	obj := p.envir.getObjectByID(msg.SourceID)
	src := objectBase(obj)
	if src == nil {
		return
	}
	resp := protocol.MakeDefaultMsg(protocol.SMFeatureChanged, src.ID, 0, 0, 0)
	body := protocol.EncodeBuffer(p.encodeCharDesc(objectFeature(obj), objectFeatureEx(obj)))
	server.Send(p.Session.ID, resp, body)
}

func (p *PlayObject) encodeCharDesc(feature, featureEx int32) []byte {
	buf := make([]byte, 8)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(feature))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(featureEx))
	return buf
}

// FeatureEx 编码扩展外观：低字节=马类型，高字节=衣服特效。
func (p *PlayObject) FeatureEx() int32 {
	if p.OnHorse {
		return 1
	}
	return 0
}

// broadcastFeatureChanged 通知视野内玩家和自身客户端外观发生变化。
func (p *PlayObject) broadcastFeatureChanged(server *netserver.TCPServer) {
	p.SendRefMsg(RM_FEATURECHANGED, 0, 0, 0, "")
	resp := protocol.MakeDefaultMsg(protocol.SMFeatureChanged, p.ID, 0, 0, 0)
	server.Send(p.Session.ID, resp, protocol.EncodeBuffer(p.encodeCharDesc(p.Feature(), p.FeatureEx())))
}

// newVisibleEntryMsg 按对象状态选择新入视野通告消息（Delphi
// SearchViewRange，ObjBase.pas:25697-25726）：死亡对象发 SM_DEATH
// （骨架发 SM_SKELETON）让客户端创建尸体；活体发 SM_TURN。
// 尸体消息 body 只有 TCharDesc、不带名字（ObjBase.pas:5547-5549）。
func (p *PlayObject) newVisibleEntryMsg(obj any) (protocol.DefaultMessage, string) {
	base := objectBase(obj)
	dead, skeleton := false, false
	switch o := obj.(type) {
	case *MonsterObject:
		dead, skeleton = o.Death, o.Skeleton
	case *PlayObject:
		dead = o.Death
	}
	if dead {
		ident := uint16(protocol.SMDeath)
		if skeleton {
			ident = protocol.SMSkeleton
		}
		resp := protocol.MakeDefaultMsg(ident, base.ID, uint16(base.CurrX), uint16(base.CurrY), uint16(base.Dir))
		body := protocol.EncodeBuffer(p.encodeCharDesc(objectFeature(obj), int32(objectCharStatus(obj))))
		return resp, body
	}
	resp := protocol.MakeDefaultMsg(protocol.SMTurn, base.ID, uint16(base.CurrX), uint16(base.CurrY), uint16(base.Dir))
	body := protocol.EncodeBuffer(p.encodeCharDesc(objectFeature(obj), int32(objectCharStatus(obj))))
	if name := base.displayName(); name != "" {
		body += protocol.EncodeString(name)
	}
	return resp, body
}

// rememberVisibleHealth 记录战斗消息已同步的血量，视野扫描只补发尚未同步的变化。
func (p *PlayObject) rememberVisibleHealth(id int32, hp, maxHP uint16) {
	if entry := p.VisibleActors[id]; entry != nil {
		entry.HP, entry.MaxHP = hp, maxHP
	}
}

func (p *PlayObject) SearchViewRange(server *netserver.TCPServer) {
	if p.envir == nil {
		return
	}
	for _, entry := range p.VisibleActors {
		entry.Flag = 0
	}

	objs := p.envir.GetRangeObjects(p.CurrX, p.CurrY, p.ViewRange)
	for _, obj := range objs {
		var id int32
		var skip bool
		switch o := obj.(type) {
		case *PlayObject:
			// 死亡玩家保留在可见集合（Delphi 对死亡玩家同样通告
			// SM_DEATH，ObjBase.pas:25705-25718），尸体对后进入者可见。
			if o.ID == p.ID || o.Ghost || o.Hidden {
				skip = true
			} else {
				id = o.ID
			}
		case *MonsterObject:
			// 死亡怪物保留在可见集合直至 ghost（Delphi 尸体时限
			// dwMakeGhostTime=3分钟，M2Share.pas:1796）。
			// 潜地怪只屏蔽首次入视野，已见过的由回潜消息播放退场。
			if o.Ghost || o.Hidden || (o.FixedHide && p.VisibleActors[o.ID] == nil) {
				skip = true
			} else {
				id = o.ID
			}
		case *NpcObject:
			id = o.ID
		default:
			skip = true
		}
		if skip {
			continue
		}
		if entry, exists := p.VisibleActors[id]; exists {
			entry.Flag = 1
		} else {
			p.VisibleActors[id] = &VisibleEntry{ID: id, Flag: 2}
		}
	}

	for id, entry := range p.VisibleActors {
		if entry.Flag == 0 {
			resp := protocol.MakeDefaultMsg(protocol.SMDisappear, id, 0, 0, 0)
			server.Send(p.Session.ID, resp, "")
			delete(p.VisibleActors, id)
			continue
		}
		obj := p.envir.getObjectByID(id)
		base := objectBase(obj)
		if base == nil {
			delete(p.VisibleActors, id)
			continue
		}
		if entry.Flag == 2 {
			resp, body := p.newVisibleEntryMsg(obj)
			server.Send(p.Session.ID, resp, body)
			// 新入视野活体补发 SMFeatureChanged 携带马/衣服特效
			//（Delphi SM_TURN 后紧跟 SM_FEATURECHANGED，
			// ObjBase.pas:5456-5465；移动 body 不再带 featureEx）。
			if resp.Ident == protocol.SMTurn {
				p.sendFeatureChangedToClient(server, SendMessage{SourceID: id})
			}
		}
		if base.Death || base.WAbil.MaxHP == 0 {
			entry.HP, entry.MaxHP = 0, 0
			continue
		}
		// 首次入视野发送初始血量，后续仅补发回血、中毒等造成的变化。
		hp, maxHP := base.WAbil.HP, base.WAbil.MaxHP
		if entry.HP != hp || entry.MaxHP != maxHP {
			entry.HP, entry.MaxHP = hp, maxHP
			msg := protocol.MakeDefaultMsg(protocol.SMHealthSpellChanged, id, hp, 0, maxHP)
			server.Send(p.Session.ID, msg, "")
		}
	}

	inViewItems := make(map[int32]struct{}, len(p.knownItems))
	for _, item := range p.envir.GroundItems {
		dx := abs(item.X - p.CurrX)
		dy := abs(item.Y - p.CurrY)
		if dx <= p.ViewRange && dy <= p.ViewRange {
			inViewItems[item.ID] = struct{}{}
			if !p.knownItems[item.ID] {
				p.knownItems[item.ID] = true
				resp := protocol.MakeDefaultMsg(protocol.SMItemShow, item.ID, uint16(item.X), uint16(item.Y), uint16(item.Looks))
				server.Send(p.Session.ID, resp, encodeGroundItemName(item))
			}
		}
	}
	for id := range p.knownItems {
		if _, ok := inViewItems[id]; !ok {
			delete(p.knownItems, id)
			resp := protocol.MakeDefaultMsg(protocol.SMItemHide, id, 0, 0, 0)
			server.Send(p.Session.ID, resp, "")
		}
	}
}

// 回应查看玩家装备的请求，消息体为各装备槽的物品实例，后接玩家名。
func (p *PlayObject) HandleQueryUserState(msg SendMessage, server *netserver.TCPServer) {
	if p.Engine == nil {
		return
	}
	target := p.Engine.GetPlayer(int32(msg.Param1))
	if target == nil {
		return
	}
	size := len(target.UseItems) * protocol.ItemInstanceSize
	buf := make([]byte, size, size+len(target.Name))
	for i, item := range target.UseItems {
		protocol.PutItemInstance(buf[i*protocol.ItemInstanceSize:], item)
	}
	buf = append(buf, target.Name...)
	resp := protocol.MakeDefaultMsg(protocol.SMSendUserState, target.ID, 0, 0, 0)
	server.Send(p.Session.ID, resp, protocol.EncodeBuffer(buf))
}

// HandleQueryUsername — Delphi ClientQueryUserName（ObjBase.pas:2638-2652）：
// Param1=目标ID Param2=x Param3=y。目标位于 (x,y) 3×3 范围内则回
// SM_USERNAME（名字+名字颜色），否则回 SM_GHOST（CretInNearXY，ObjBase.pas:16854）。
func (p *PlayObject) HandleQueryUsername(msg SendMessage, server *netserver.TCPServer) {
	targetID := int32(msg.Param1)
	x, y := msg.Param2, msg.Param3
	var target any
	if p.envir != nil {
		for _, obj := range p.envir.GetRangeObjects(x, y, 1) {
			var base *BaseObject
			switch t := obj.(type) {
			case *PlayObject:
				base = t.BaseObject
			case *MonsterObject:
				base = t.BaseObject
			case *NpcObject:
				base = t.BaseObject
			default:
				continue
			}
			if base != nil && base.ID == targetID {
				target = obj
				break
			}
		}
	}
	if target == nil {
		resp := protocol.MakeDefaultMsg(protocol.SMGhost, targetID, uint16(x), uint16(y), 0)
		server.Send(p.Session.ID, resp, "")
		return
	}
	color := 255
	var name string
	switch t := target.(type) {
	case *PlayObject:
		color = t.NameColor()
		name = t.Name
	case *MonsterObject:
		name = t.displayName()
		// Delphi GetShowName（ObjBase.pas:2654-2663）：召唤物附带主人名
		if t.PlayerMasterID != 0 && p.Engine != nil {
			if master := p.Engine.GetPlayer(t.PlayerMasterID); master != nil {
				name += "(" + master.Name + ")"
			}
		}
	case *NpcObject:
		name = t.Name
	}
	resp := protocol.MakeDefaultMsg(protocol.SMUsername, targetID, uint16(color), 0, 0)
	server.Send(p.Session.ID, resp, protocol.EncodeString(name))
}

// HandleWantMinimap 响应 CM_WANTMINIMAP：下发当前地图的小地图图像号。
// Delphi: TPlayObject.ClientGetMinMap（ObjBase.pas:17985-17998）——
// 索引放在 Param 字段（SendDefMessage(SM_READMINIMAP_OK, 0, nMinMap, 0, 0, ”)）。
func (p *PlayObject) HandleWantMinimap(server *netserver.TCPServer) {
	n := 0
	if p.envir != nil {
		n = p.envir.MinMap
	}
	if n > 0 {
		server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMReadMinimapOK, 0, uint16(n), 0, 0), "")
	} else {
		server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMReadMinimapFail, 0, 0, 0, 0), "")
	}
}

// 所有地图恒亮。进图报文的暗度和昼夜报文的亮度使用不同的协议值。
const (
	mapDarkLevel      = 0
	dayChangingBright = 3
)

// SendMapInfo 下发当前地图和玩家坐标。
func (p *PlayObject) SendMapInfo(server *netserver.TCPServer) {
	mapResp := protocol.MakeDefaultMsg(protocol.SMNewMap, int32(p.CurrX), uint16(p.CurrY), mapDarkLevel, 0)
	server.Send(p.Session.ID, mapResp, protocol.EncodeString(p.MapName))
}

func (p *PlayObject) SendLogon(server *netserver.TCPServer) {
	logonResp := protocol.MakeDefaultMsg(protocol.SMLogon, p.ID, uint16(p.CurrX), uint16(p.CurrY), uint16(p.Dir))
	body := p.encodeLogonBody()
	server.Send(p.Session.ID, logonResp, body)
}

func (p *PlayObject) encodeLogonBody() string {
	buf := make([]byte, 16)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(p.Feature()))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(p.FeatureEx()))
	// 第三个槽位存放职业（0 战士 / 1 法师 / 2 道士）；feature
	// 不包含职业信息，客户端 HUD/职业界面需要它。
	binary.LittleEndian.PutUint32(buf[8:12], uint32(p.Job))
	binary.LittleEndian.PutUint32(buf[12:16], 0)
	return protocol.EncodeBuffer(buf)
}

// encodeAbilityBody 构建 SMAbility 消息体：固定 60 字节布局，
// 双端统一定义（Go 闭环）。客户端镜像见 GameState.ParseAbility。
func (p *PlayObject) encodeAbilityBody() string {
	buf := make([]byte, 0, 60)
	var tmp [4]byte
	putU16 := func(v uint16) {
		binary.LittleEndian.PutUint16(tmp[:2], v)
		buf = append(buf, tmp[:2]...)
	}
	putU32 := func(v uint32) {
		binary.LittleEndian.PutUint32(tmp[:4], v)
		buf = append(buf, tmp[:4]...)
	}
	putU16(p.WAbil.Level)
	putU32(p.WAbil.AC)
	putU32(p.WAbil.MAC)
	putU32(p.WAbil.DC)
	putU32(p.WAbil.MC)
	putU32(p.WAbil.SC)
	putU16(p.WAbil.HP)
	putU16(p.WAbil.MaxHP)
	putU16(p.WAbil.MP)
	putU16(p.WAbil.MaxMP)
	putU32(p.WAbil.Exp)
	putU32(p.GetMaxExp())
	putU16(p.WAbil.Weight)
	putU16(p.WAbil.MaxWeight)
	putU16(p.WAbil.WearWeight)
	putU16(p.WAbil.MaxWearWeight)
	putU16(p.WAbil.HandWeight)
	putU16(p.WAbil.MaxHandWeight)
	putU16(uint16(p.HitPoint))
	putU16(uint16(p.SpeedPoint))
	putU16(uint16(p.BonusPoint))
	putU32(uint32(p.Gold))
	// HitSpeed（Delphi m_nHitSpeed，装备攻速修正，可为负）追加在 offset 60。
	// 旧客户端只读前 60 字节，向后兼容；新客户端 ParseAbility 按需读取。
	putU16(uint16(int16(p.HitSpeed)))
	// offset 62 起：抗性/恢复五属性（Delphi SM_SUBABILITY 承载，
	// Go 闭环并入 SMAbility body；客户端镜像见 GameState.ParseAbility）。
	putU16(uint16(p.AntiMagic))
	putU16(uint16(p.AntiPoison))
	putU16(uint16(p.PoisonRecover))
	putU16(uint16(p.HealthRecover))
	putU16(uint16(p.SpellRecover))
	return protocol.EncodeBuffer(buf)
}

// SendAbility 发送完整的属性数据块。消息头 Recog 保留等级供
// 旧客户端使用；完整数据在消息体中。
func (p *PlayObject) SendAbility(server *netserver.TCPServer) {
	abilResp := protocol.MakeDefaultMsg(protocol.SMAbility, int32(p.WAbil.Level), 0, 0, 0)
	server.Send(p.Session.ID, abilResp, p.encodeAbilityBody())
}

func (p *PlayObject) sendWeightChanged(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMWeightChanged,
		int32(p.WAbil.Weight), uint16(p.WAbil.MaxWeight), 0, 0)
	server.Send(p.Session.ID, resp, "")
}

// encodeStdItemsRaw 序列化物品定义数据库（未编码原始字节）。布局：count u16，
// 每个物品：Idx u16, Looks u16, StdMode/Shape/Weight/NeedLevel u8×4,
// AC/ACMax/MAC/MACMax/DC/DCMax/MC/MCMax/SC/SCMax u16×10, Price u32,
// Source u16(int16 位模式), Reserved/Need/AniCount u8×3,
// NameLen u8 + Name (UTF-8)。客户端镜像见 GameState.ParseItemDefs。
func encodeStdItemsRaw(items []ItemDef) []byte {
	buf := make([]byte, 2, 2+len(items)*45)
	binary.LittleEndian.PutUint16(buf, uint16(len(items)))
	var tmp [4]byte
	for i := range items {
		def := &items[i]
		binary.LittleEndian.PutUint16(tmp[:2], uint16(def.Idx))
		buf = append(buf, tmp[:2]...)
		binary.LittleEndian.PutUint16(tmp[:2], def.Looks)
		buf = append(buf, tmp[:2]...)
		// NeedLevel 线上仅传低字节（Go 物品库线格式；打包双条件分支
		// 10-13/40-44 等仅服务端穿装备校验使用，客户端只显示等级需求）。
		buf = append(buf, def.StdMode, def.Shape, def.Weight, byte(def.NeedLevel))
		for _, v := range []uint16{
			uint16(def.AC), uint16(def.ACMax), uint16(def.MAC), uint16(def.MACMax),
			uint16(def.DC), uint16(def.DCMax), uint16(def.MC), uint16(def.MCMax),
			uint16(def.SC), uint16(def.SCMax),
		} {
			binary.LittleEndian.PutUint16(tmp[:2], v)
			buf = append(buf, tmp[:2]...)
		}
		binary.LittleEndian.PutUint32(tmp[:4], def.Price)
		buf = append(buf, tmp[:4]...)
		// tooltip 需要 Source（强度/神圣/幸运诅咒显示）、Reserved
		//（(*) 前缀）与 Need（需求行）。
		binary.LittleEndian.PutUint16(tmp[:2], uint16(def.Source))
		buf = append(buf, tmp[:2]...)
		buf = append(buf, byte(def.Reserved), def.Need, def.AniCount)
		name := []byte(def.Name)
		if len(name) > 255 {
			name = name[:255]
		}
		buf = append(buf, byte(len(name)))
		buf = append(buf, name...)
	}
	return buf
}

func encodeStdItemsBody(items []ItemDef) string {
	return protocol.EncodeBuffer(encodeStdItemsRaw(items))
}

// stdItemsChunkBudget 是单个 SMStdItems 分块的原始字节预算。
// 必须小于 protocol.BufferSize(10000)，否则 EncodeBuffer 返回空串。
const stdItemsChunkBudget = 8000

// stdItemRecordSize 返回单条物品记录在 SMStdItems body 中的字节数
// （固定段 38 + 名字，名字截断规则与 encodeStdItemsRaw 一致）。
func stdItemRecordSize(def *ItemDef) int {
	n := min(len(def.Name), 255)
	return 38 + n
}

// splitStdItems 按原始字节预算把物品列表切分为 [start,end) 区间，
// 区间串联覆盖全部物品且保持原序。
func splitStdItems(items []ItemDef) [][2]int {
	var chunks [][2]int
	for start := 0; start < len(items); {
		size, end := 2, start
		for end < len(items) {
			if size+stdItemRecordSize(&items[end]) > stdItemsChunkBudget && end > start {
				break
			}
			size += stdItemRecordSize(&items[end])
			end++
		}
		chunks = append(chunks, [2]int{start, end})
		start = end
	}
	return chunks
}

// SendStdItems 在登录时下发完整的物品定义数据库。
// 全库原始字节远超 protocol.BufferSize，必须分块发送（每块一条
// SMStdItems 消息），否则 EncodeBuffer 会静默返回空串、客户端拿不到
// 任何定义。消息头 Recog=物品总数，Param=块序号(0基)，Tag=总块数。
func (p *PlayObject) SendStdItems(server *netserver.TCPServer) {
	if p.ItemDB == nil {
		return
	}
	items := p.ItemDB.Items
	chunks := splitStdItems(items)
	for ci, c := range chunks {
		body := encodeStdItemsBody(items[c[0]:c[1]])
		if body == "" {
			log.Logf(log.LevelError, "Server", "SMStdItems chunk %d/%d (%d items) encode failed",
				ci, len(chunks), c[1]-c[0])
			continue
		}
		resp := protocol.MakeDefaultMsg(protocol.SMStdItems, int32(len(items)),
			uint16(ci), uint16(len(chunks)), 0)
		server.Send(p.Session.ID, resp, body)
	}
	// 追加药包与散药的索引对，客户端无需按名称猜测解包规则。
	var packs []byte
	for i := range items {
		pack := &items[i]
		if pack.StdMode != 31 || !pack.canUnpack() {
			continue
		}
		drug := p.ItemDB.GetByName(p.ItemDB.UnbindList[int(pack.Shape)])
		if drug != nil && drug.StdMode == 0 {
			packs = binary.LittleEndian.AppendUint16(packs, uint16(pack.Idx))
			packs = binary.LittleEndian.AppendUint16(packs, uint16(drug.Idx))
		}
	}
	if len(packs) > 0 {
		server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMStdItems, 0, 0, 0, 1), protocol.EncodeBuffer(packs))
	}
	// 追加上架商品索引集合（Series=2），内挂据此把商店可买装备归到初级。
	if p.Engine != nil && len(p.Engine.shopBuyable) > 0 {
		idxs := make([]int, 0, len(p.Engine.shopBuyable))
		for idx := range p.Engine.shopBuyable {
			idxs = append(idxs, idx)
		}
		slices.Sort(idxs)
		shopRaw := make([]byte, 0, len(idxs)*2)
		for _, idx := range idxs {
			shopRaw = binary.LittleEndian.AppendUint16(shopRaw, uint16(idx))
		}
		server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMStdItems, 0, 0, 0, 2), protocol.EncodeBuffer(shopRaw))
	}
}

func (p *PlayObject) SendUseItems(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMSendUseItems, 0, 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
}

// SendDayChanging 同步客户端的全天亮度。
func (p *PlayObject) SendDayChanging(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMDayChanging, dayChangingBright, 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
}

// SendMapDescription 下发底栏显示的地图标题，地图文件编号由进图消息单独传输。
func (p *PlayObject) SendMapDescription(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMMapDescription, 0, 0, 0, 0)
	if p.Engine != nil && p.Engine.Config != nil {
		resp.Tag = uint16(p.Engine.Config.GetMagicAttackRange())
	}
	title := ""
	if p.envir != nil {
		title = p.envir.DisplayName
		// Param 同步内挂限制：最低三位依次是禁药、禁随机和禁挂机。
		if p.envir.Flag.NoDrug {
			resp.Param |= 1
		}
		if p.envir.Flag.NoRandomMove {
			resp.Param |= 2
		}
		if p.envir.Flag.Safe || p.envir.Flag.NoHangup {
			resp.Param |= 4
		}
	}
	server.Send(p.Session.ID, resp, protocol.EncodeString(title))
}

// SendAreaState — Delphi RefUserState（ObjBase.pas:4467-4476）：
// bit1=FIGHT 格斗区、bit2=SAFE 安全图、bit4=自由 PK 区（攻城战期间的城堡图）。
func (p *PlayObject) SendAreaState(server *netserver.TCPServer) {
	if p.envir == nil {
		return
	}
	state := 0
	if p.envir.Flag.Fight || p.envir.Flag.Fight3 {
		state |= 1
	}
	if p.envir.Flag.Safe {
		state |= 2
	}
	if p.Engine != nil && p.Engine.Castle != nil && p.Engine.Castle.IsAtWar() &&
		p.MapName == p.Engine.Castle.Config.MapName {
		state |= 4
	}
	resp := protocol.MakeDefaultMsg(protocol.SMAreaState, int32(state), 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
}

func (p *PlayObject) SendSubAbility(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMSubAbility, 0, 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
}

// CheckMapRoute 按经过顺序检查入口，避免跑动跨过只占一格的传送点。
func (p *PlayObject) CheckMapRoute(server *netserver.TCPServer, passed ...[2]int) {
	if p.MapMgr == nil {
		return
	}
	for _, pos := range append(passed, [2]int{p.CurrX, p.CurrY}) {
		route := p.MapMgr.FindRoute(p.MapName, pos[0], pos[1])
		if route != nil {
			if env := p.MapMgr.FindMap(route.DstMap); env != nil && p.EnterAnotherMap(server, env, route.DstX, route.DstY) {
				return
			}
		}
	}
}

// SpaceMove 执行带原版离场和登场特效的传送，供卷轴、随机传送和传送员复用。
func (p *PlayObject) SpaceMove(server *netserver.TCPServer, newEnvir *Environment, newX, newY int) bool {
	if newEnvir == nil || newX < 0 || newX >= newEnvir.Width || newY < 0 || newY >= newEnvir.Height {
		return false
	}
	// 原版卷轴在离场前通知旧视野，切图后通知本人和新视野。
	p.SendRefMsg(RM_SPACEMOVE_FIRE, 0, 0, 0, "")
	if !p.EnterAnotherMap(server, newEnvir, newX, newY) {
		return false
	}
	show := protocol.MakeDefaultMsg(protocol.SMSpaceMoveShow, p.ID, uint16(p.CurrX), uint16(p.CurrY), uint16(p.Dir))
	server.Send(p.Session.ID, show, protocol.EncodeBuffer(p.encodeCharDesc(p.Feature(), int32(objectCharStatus(p)))))
	p.SendRefMsg(RM_SPACEMOVE_SHOW, 0, 0, 0, "")
	return true
}

// EnterAnotherMap 放置玩家并下发地图切换。坐标无效时保留当前地图和位置。
func (p *PlayObject) EnterAnotherMap(server *netserver.TCPServer, newEnvir *Environment, newX, newY int) bool {
	if newX < 0 || newX >= newEnvir.Width || newY < 0 || newY >= newEnvir.Height {
		return false
	}
	p.lockedMeleeUntil = 0
	p.Ghost = true
	p.SendRefMsg(RM_DISAPPEAR, 0, 0, 0, "")
	p.Ghost = false

	// 丢弃旧地图上残留的（含延迟重投的）移动指令，避免在新地图多走一步。
	p.ClearQueuedMsgs(protocol.CMWalk, protocol.CMRun, protocol.CMHorseRun)

	clearMsg := protocol.MakeDefaultMsg(protocol.SMClearObjects, 0, 0, 0, 0)
	server.Send(p.Session.ID, clearMsg, "")

	if p.envir != nil {
		p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
	}

	mapChanged := p.MapName != newEnvir.Name
	p.envir = newEnvir
	p.MapName = newEnvir.Name
	p.CurrX = newX
	p.CurrY = newY
	p.EnterMapTick = time.Now().UnixMilli()

	newEnvir.AddObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)

	changeMsg := protocol.MakeDefaultMsg(protocol.SMChangeMap, p.ID, uint16(p.CurrX), uint16(p.CurrY), mapDarkLevel)
	server.Send(p.Session.ID, changeMsg, protocol.EncodeString(p.MapName))
	if mapChanged {
		p.SendMapDescription(server)
	}
	// 客户端重建本机角色后需要重新收到装备和坐骑外形。
	feature := protocol.MakeDefaultMsg(protocol.SMFeatureChanged, p.ID, 0, 0, 0)
	server.Send(p.Session.ID, feature, protocol.EncodeBuffer(p.encodeCharDesc(p.Feature(), p.FeatureEx())))

	// Delphi: 切图后刷新区域状态位（ObjBase.pas:5617-5625 SM_NEWMAP 序列含 RefUserState）
	p.SendAreaState(server)
	if mapChanged {
		// 同步目的地昼夜亮度，避免客户端沿用上一张地图的夜间遮罩。
		p.SendDayChanging(server)
	}

	p.VisibleActors = make(map[int32]*VisibleEntry)
	clear(p.knownItems)
	// 切图/飞地图时立即将存活且未休息的宠物带到身边，再同步视野，无需等待全局怪物轮询。
	p.followSlavesToCurrentMap()
	// 等客户端收到地图切换消息后，立即同步落点附近的对象。
	p.lastVisionTick = time.Now().UnixMilli()
	p.SearchViewRange(server)

	log.Logf(log.LevelInfo, "PlayObject", "%s entered map %s (position %d,%d)", p.Name, p.MapName, p.CurrX, p.CurrY)
	return true
}

// followSlavesToCurrentMap 将名下存活且处于非休息状态的宠物立即传送到主人当前地图与身旁。
func (p *PlayObject) followSlavesToCurrentMap() {
	if p.Engine == nil || p.envir == nil {
		return
	}
	teleportDist := 20
	if p.Engine.Config != nil {
		teleportDist = p.Engine.Config.GetSlaveTeleportDist()
	}
	for _, mon := range p.Engine.Monsters {
		if mon.PlayerMasterID != p.ID || mon.Death || mon.Ghost || mon.SlaveRelax {
			continue
		}
		if mon.envir == p.envir && max(abs(mon.CurrX-p.CurrX), abs(mon.CurrY-p.CurrY)) <= teleportDist {
			continue
		}
		mon.teleportToMaster(p)
	}
}

const MaxSlaveCount = 2

func (p *PlayObject) addSlave(id int32) bool {
	p.cleanSlaveList()
	if len(p.SlaveIDs) >= p.Engine.Config.GetMaxSlaves() {
		return false
	}
	p.SlaveIDs = append(p.SlaveIDs, id)
	return true
}

func (p *PlayObject) cleanSlaveList() {
	if p.Engine == nil {
		return
	}
	var alive []int32
	for _, sid := range p.SlaveIDs {
		for _, mon := range p.Engine.Monsters {
			if mon.ID == sid && !mon.Death && mon.PlayerMasterID == p.ID {
				alive = append(alive, sid)
				break
			}
		}
	}
	p.SlaveIDs = alive
}

// highestSlaveRank 返回当前名下存活宠物的最高成长等级。
func (p *PlayObject) highestSlaveRank() int {
	if p.Engine == nil {
		return 0
	}
	rank := 0
	for _, mon := range p.Engine.Monsters {
		if mon.PlayerMasterID == p.ID && !mon.Death && !mon.Ghost {
			rank = max(rank, mon.slaveRank)
		}
	}
	return rank
}

// gainSlaveExp 推进每只存活宠物的成长等级。
func (p *PlayObject) gainSlaveExp() {
	maxRank := p.Engine.Config.GetMaxSlaveLevel()
	for _, mon := range p.Engine.Monsters {
		if mon.PlayerMasterID == p.ID && !mon.Death && !mon.Ghost {
			mon.raiseSlaveRank(min(mon.slaveRank+1, maxRank))
		}
	}
}

func (p *PlayObject) toggleSlaveRelax(server *netserver.TCPServer) {
	found := false
	relax := true
	for _, mon := range p.Engine.Monsters {
		if mon.PlayerMasterID == p.ID && !mon.Death {
			found = true
			relax = !mon.SlaveRelax
			break
		}
	}
	// Delphi 仅在 m_SlaveList.Count > 0 时才切换，没有宝宝时不提示也不改状态。
	if !found {
		return
	}
	for _, mon := range p.Engine.Monsters {
		if mon.PlayerMasterID == p.ID && !mon.Death {
			mon.SlaveRelax = relax
		}
	}
	if relax {
		p.sysMsg(server, "宝宝行动：休息") // Delphi sPetRest（CmdChangeSalveStatus，ObjBase.pas:10987-10996）
	} else {
		p.sysMsg(server, "宝宝行动：攻击")
	}
}

func (p *PlayObject) recallSlaves(server *netserver.TCPServer) {
	count := 0
	for _, mon := range p.Engine.Monsters {
		if mon.PlayerMasterID == p.ID && !mon.Death {
			mon.WAbil.HP = 0
			mon.Death = true
			mon.DeathTick = time.Now().UnixMilli()
			if mon.envir != nil {
				mon.envir.broadcastRefMsg(mon.BaseObject, RM_DEATH, mon.ID, mon.CurrX, mon.CurrY, mon.Dir)
			}
			count++
		}
	}
	if count > 0 {
		p.sysMsg(server, "宠物已召回")
	}
}

// isNearNpc 检查玩家是否在NPC附近（15格范围内）且在同一地图
// Delphi ObjBase.pas:9833 使用 15 格距离。
func (p *PlayObject) isNearNpc(npc *NpcObject) bool {
	if npc == nil || p.MapName != npc.MapName {
		return false
	}
	dist := p.Engine.Config.GetNPCInteractDist()
	dx := p.CurrX - npc.CurrX
	dy := p.CurrY - npc.CurrY
	return dx >= -dist && dx <= dist && dy >= -dist && dy <= dist
}
