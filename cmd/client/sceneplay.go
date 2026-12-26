// 本文件负责游戏场景的更新、地图和角色渲染、输入及界面调度。
package main

import (
	"fmt"
	"image"
	"math"
	"math/rand"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/wil"
)

const (
	cullMargin      = 3
	frontCullMargin = 35 // Delphi LONGHEIGHT_IMAGE 常量（PlayScn.pas:17）
)

var debugRenderFrame int

type GroundItemInfo struct {
	nextPickup int64 // 自动拾取失败时，稍后再试同一个地面物品。
	ID         int32
	X, Y       int
	Looks      int
	Name       string
	LootBonus  uint16 // 怪物掉落的小极品属性/技能编码
	// FlashTime 记录落地时刻，驱动每物品独立的闪光相位
	// （Delphi DropItem.FlashTime，PlayScn.pas:1352-1357）。
	FlashTime int64
}

type FloatingText struct {
	Text      string
	X, Y      float32
	Color     [4]float32
	StartTime int64
}

// meleeImpact 保存已结算的近战命中反馈，等本地挥刀到达命中帧再播放。
type meleeImpact struct {
	target, attacker *Actor
	damage           int
	kind             int32
}

// pendingChangeFace — SMChangeFace 变身暂存（Delphi ClMain.pas:4268-4278）。
type pendingChangeFace struct {
	oldRecog int32
	newRecog int32
	body     string
	start    int64
}

type ChatMessage struct {
	Text string
	Time int64
	Fg   [4]float32 // 前景色（Delphi ChatStrs.Objects，服务端 Param 低字节调色板索引）
	Bg   [4]float32 // 背景色（Delphi ChatBks，Param 高字节调色板索引）
}

// mapTexture 保存绘图所需的 GPU 纹理和尺寸、偏移，命中时无需再次查 WIL。
type mapTexture struct {
	id            uint32
	width, height int
	hotX, hotY    int16
}

// mapViewport 表示与地图投影一致的世界坐标可视区域。
type mapViewport struct {
	left, top, right, bottom float32
}

// intersects 用物件真正的绘制范围裁剪，保留伸进画面的树冠、建筑和混合特效。
func (v mapViewport) intersects(x, y float32, tex mapTexture) bool {
	return x < v.right && x+float32(tex.width) > v.left && y < v.bottom && y+float32(tex.height) > v.top
}

type PlayScene struct {
	gl        *engine.GLState
	resources *engine.ResourceManager
	mapDir    string
	cam       *engine.Camera2D
	mapData   *mapformat.MapData
	gray      *grayPass // 死亡灰度后处理（懒初始化）

	texCache         map[int]mapTexture
	smTexCache       map[int]mapTexture
	tilesCaches      map[int]map[int]mapTexture
	smTilesCaches    map[int]map[int]mapTexture
	objectsLoaders   map[int]*wil.File
	objectsCaches    map[int]map[int]mapTexture
	actorOpaqueCache map[actorOpaqueKey]actorOpaqueBounds
	monsterTopCache  map[actorOpaqueKey]monsterTop // 大型怪物每帧的主体顶边（相对格点，缩放前）

	animCounter int
	renderFrame int

	State                 *GameState
	sendMove              func(ident int, dir int)
	sendOpenDoor          func(doorID, x, y int)
	sendAttack            func(ident int, dir int)
	sendLockedAttack      func(ident, dir int, targetID int32) bool
	sendPickup            func()
	sendPickupItem        func(int32)
	sendButch             func(targetID int32)
	sendChat              func(text string)
	sendSpell             func(magID int, x, y int, targetID int32)
	sendRefreshBag        func()
	sendNpcClick          func(npcID int)
	sendDealCancel        func()
	sendPackedDrug        func(makeIndex int32, drug uint16)
	sendUseItem           func(makeIndex int32)                         // CMEat，通过 MakeIndex 定位物品
	sendBuyItem           func(npcID int32, makeIndex int, name string) // CMUserBuyItem（Delphi SendBuyItem）
	sendGetDetailItem     func(npcID int32, offset int, name string)    // CMUserGetDetailItem（装备子菜单）
	sendMakeDrugItem      func(npcID int32, name string)                // CMUserMakeDrugItem
	sendSellItem          func(makeIndex int32)                         // CMUserSellItem，通过 MakeIndex 定位
	sendDropItem          func(makeIndex int32)                         // CMDropItem，通过 MakeIndex 定位
	sendDropGold          func(amount int)                              // CMDropGold，数量放 Recog 字段
	sendDealTry           func()                                        // CMDealTry
	sendTakeOn            func(makeIndex int32, slot int)               // CMTakeOnItem
	sendTakeOff           func(slot int)                                // CMTakeOffItem
	sendMagicKey          func(magID, key int)                          // CMMagicKeyChange
	sendMerchantSelect    func(npcID int32, tag string)                 // CMMerchantDlgSelect
	sendQueryPrice        func(makeIndex int32)                         // CMMerchantQuerySellPrice
	sendQueryRepair       func(makeIndex int32)                         // CMMerchantQueryRepairCost
	sendRepairItem        func(makeIndex int32)                         // CMUserRepairItem
	sendStorageItem       func(makeIndex int32)                         // CMUserStorageItem
	sendTakeBackStorage   func(makeIndex int32)                         // CMUserTakeBackStorageItem
	sendDealAdd           func(makeIndex int32)                         // CMDealAddItem
	sendDealDel           func(makeIndex int32)                         // CMDealDelItem
	sendDealChgGold       func(amount int)                              // CMDealChgGold
	sendDealEnd           func()                                        // CMDealEnd
	sendOpenGuild         func()                                        // CMOpenGuildDlg
	sendGuildMemberList   func()                                        // CMGuildMemberList
	sendGuildAdd          func(name string)                             // CMGuildAddMember
	sendGuildDel          func(name string)                             // CMGuildDelMember
	sendGuildUpdateNotice func(text string)                             // CMGuildUpdateNotice
	sendGuildUpdateRank   func(text string)                             // CMGuildUpdateRankInfo
	sendGuildAlly         func(name string)                             // CMGuildAlly
	sendGuildBreakAlly    func(name string)                             // CMGuildBreakAlly
	sendGuildHome         func()                                        // CMGuildHome
	sendGroupMode         func(allow int)                               // CMGroupMode
	sendCreateGroup       func(name string)                             // CMCreateGroup
	sendAddGroupMember    func(name string)                             // CMAddGroupMember
	sendDelGroupMember    func(name string)                             // CMDelGroupMember
	sendAdjustBonus       func(remaining int, deltas [9]int)            // CMAdjustBonus
	sendQueryUserState    func(targetID int32)                          // CMQueryUserState
	sendAttackMode        func(mode int)
	sendLogout            func()
	sendExit              func()
	sendAddFriend         func(name string)
	sendDelFriend         func(name string)
	sendQueryFriends      func()
	sendWantMinimap       func() // CMWantMinimap
	lastMoveTick          int64
	lastAniTick           int64
	text                  *engine.TextRenderer

	groundItems   map[int32]*GroundItemInfo
	floatingTexts []FloatingText
	meleeImpacts  []meleeImpact
	// SMChangeFace 变身等待队列（Delphi m_nWaitForRecogId，PlayScn.pas:916-923）：
	// 等旧 actor 动作结束后再应用新外观。
	pendingFaces []pendingChangeFace
	chatMessages []ChatMessage
	chatInput    string
	chatMode     bool
	whisperName  string // 最近私聊对象（Delphi WhisperName，ClMain.pas:129）

	ActionLock     bool
	ActionLockTime int64
	digFragment    bool // =DIG 挖掘僵尸碎片标志（Delphi m_boDigFragment）

	actionFailLockUntil int64

	lastHitTick       int64
	lockedMeleeTarget int32

	// UI 框架（DWinCtl 移植）：面板、按钮、网格、模态框。
	ui            *UIManager
	itemMove      ItemMoveState
	tooltip       Tooltip
	hudPlusAbil   *UIControl
	hudBag        *UIControl
	bagLayout     bagLayout
	bagHoverItem  *BagItem // 背包窗口内信息区当前悬停的物品（FState:4465）
	hudState      *UIControl
	combatAssist  *UIControl
	gapThrust     bool // 锁定怪物后优先隔一格刺杀
	smartWideHit  bool // 半月只在正前方和剑气范围内都有怪物时使用
	assistItems   assistItemSettings
	protection    assistProtection
	assistOptions assistOptions
	assistHunt    assistHunt
	assistFile    string
	restoreSwords bool
	assistMap     uint16
	assistRange   int
	nextAutoSpell int64
	fireReadyAt   int64
	stateSlotBtns [13]*UIControl
	stateMagBtns  [5]*UIControl
	statePageUp   *UIControl
	statePageDown *UIControl
	magicPage     int
	stateShown    bool // 上帧 ShowEquip, 探测 OpenMyStatus toggle (FState:1784-1788)
	statePage     int  // 上帧 StatePage, 探测 PageChanged (FState:3219-3239)
	chatScroll    int  // 聊天板从最新消息向上回滚的行数

	// 交易窗口（uideal.go）。
	hudDealOwn, hudDealRemote *UIControl
	dealActionTick            int64
	dealWasOpen               bool // 上一帧 InDeal（打开瞬间强制开背包，FState:5623）

	// 行会 + 组队面板（uiguild.go）。
	hudGuild, hudGroup *UIControl
	hudFriend          *UIControl
	friendSelected     string
	friendPage         int
	guildAdminBtns     []*UIControl
	guildChatMode      bool
	groupTopRow        int      // 组队名单的首个可见行。
	guildChats         []string // 行会聊天缓冲，上限 500 / 裁剪至 100（FState:6465-6475）
	guildActionTick    int64    // 组队操作 5 秒共享间隔（FState:5514）

	// 属性加点 + 查看窗口（uiabil.go）。
	hudAbil, hudInspect *UIControl
	abilDeltas          [9]int
	abilPointsLeft      int
	showInspect         bool
	inspectItems        [13]*protocol.UserItem
	inspectName         string
	inspectSex          int
	inspectHair         int
	ctrlDown            bool // Ctrl 按住状态（加点面板 ×10，FState:6638）

	// NPC 对话 + 商店状态（uinpc.go）。
	hudNpc, hudMenu, hudSell *UIControl
	hudBottom                *UIControl
	npcLines                 [][]npcSegment
	npcLineCentered          []bool // 每行是否居中 (<C> 标签)
	npcClicks                []npcClickPoint
	npcSelectTag             string
	npcLastClickTag          string
	npcLastClickAt           time.Time
	npcPage                  int // NPC 对话当前页，从 0 开始
	menuTop                  int
	menuIndex                int
	curDetailItem            string // 详细列表当前物品名（Delphi CurDetailItem）
	lastBuyTick              int64
	sellItem                 *BagItem
	sellWait                 *BagItem // 等待服务器确认出售的物品
	sellPriceStr             string
	queryPrice               bool
	queryPriceTick           int64
	merchantWasOpen          bool
	shopWasOpen              bool // 上一帧 ShowShop（打开瞬间强制开背包，FState:4758,4773）

	// 逻辑空间下的鼠标坐标（每次移动时更新）。
	mouseX, mouseY float64
	// 双击合成（GLFW 无原生双击事件）：Delphi 收 WM_LBUTTONDBLCLK；
	// 这里检测两次左键按下间隔 <400ms 且距离 <4px。
	lastPressTick          int64
	lastPressX, lastPressY float64

	targetX, targetY int  // 等待执行的单步鼠标目标，-1 表示无目标
	targetRun        bool // 记录按下时的右键或 Ctrl 状态

	deathGray  bool
	focusActor *Actor

	// 小地图（Delphi PlayScn.pas DrawMiniMap 移植）。
	// 标记常亮：原版 m_boViewBlink 每 300ms 隐藏全部标记
	//（PlayScn.pas:801-819），此处有意改为常亮以提升观感。
	showWorldMap    bool   // 是否显示当前地图的整图
	worldTerrainTex uint32 // 当前地图的地形示意图纹理
	minimapLv       int    // 0 隐藏 / 1 半透明 / 2 不透明（g_nViewMinMapLv）

	// 小地图/交易/行会共享的 3 秒查询节流（g_dwQueryMsgTick，
	// MShare.pas:301；FState:5412,5427,5438,6372,6381）。
	queryMsgTick int64

	// NPC 对话打开时的自身坐标，走远 ≥8 格自动关闭
	// （g_nMDlgX/g_nMDlgY，ClMain.pas:1447-1452）。-1 = 无对话。
	npcDlgX, npcDlgY int
	lastNpcClickID   int32
	lastNpcClickTick int64

	// Delphi 输入还原（ClMain.pas / MShare.pas）
	targetCret       *Actor // 锁定攻击目标（g_TargetCret）
	spellTarget      *Actor // 手动指定或服务器确认的魔法目标。
	pendingSpellLock int    // 等待服务端自动选怪的技能编号，0 表示没有等待。
	legacySpellHit   bool   // 仅旧版施法确认没有编号时才等待伤害补锁。
	lastHitTarget    *Actor // 最近一次技能/攻击命中的目标（无显式锁定时作为展示目标）。
	mouseDownTick    int64  // 鼠标按下时间（拖拽检测）
	leftHeld         bool
	rightHeld        bool
	dupSelection     int  // 重叠选择循环（g_nDupSelection）
	autoDig          bool // 自动挖矿（g_boAutoDig）
	shiftDown        bool
	altDown          bool
	lastSpellTick    int64 // 施法冷却（g_dwLatestSpellTick）
	canPowerHit      bool  // +PWR 攻杀剑术（一次性）
	canLongHit       bool  // +LNG 刺杀剑术
	canWideHit       bool  // +WID 半月弯刀
	canCrsHit        bool  // +CRS 十字斩
	canTwnHit        bool  // +TWN 双龙斩
	canFireHit       bool  // +FIR 烈火剑法（一次性）
	canStnHit        bool  // +STN 石化攻击
	hoverItemName    string
	showAllItemNames bool  // Ctrl+Z 切换
	focusItemID      int32 // 悬停命中的地面物品（不画其名字）
	// 自动捡物（Delphi g_boAutoPuckUpItem，ClMain.pas:2443-2466）。
	// Delphi 由 ShowItem 配置对话框控制，Go 闭环以 Ctrl+P 切换。
	pickupRequested    bool // 手动拾取等待本次移动结束。
	autoPickup         bool
	lastAutoPickupTick int64

	// 血条显示开关（Delphi ClientConf，服务端默认均为 False，
	// M2Share.pas:2176-2177）。

	// 左上角绿字系统消息（Delphi AddSysMsg/DrawScreenTop，
	// DrawScrn.pas:141-145、392-415）。
	sysMsgs []sysMsgEntry

	effects *EffectManager
	events  *EventManager
}

// sysMsgEntry 是一条左上角绿字系统消息（拾取/升级等）。
type sysMsgEntry struct {
	Text string
	Tick int64
}

// AddSysMsg 追加一条左上角绿字系统消息（Delphi AddSysMsg，
// DrawScrn.pas:141-145），上限 10 条。
func (s *PlayScene) AddSysMsg(text string) {
	if len(s.sysMsgs) >= 10 {
		s.sysMsgs = s.sysMsgs[1:]
	}
	s.sysMsgs = append(s.sysMsgs, sysMsgEntry{Text: text, Tick: time.Now().UnixMilli()})
}

func NewPlayScene(gl *engine.GLState, resources *engine.ResourceManager, mapDir string) *PlayScene {
	texCache := make(map[int]mapTexture)
	smTexCache := make(map[int]mapTexture)
	s := &PlayScene{
		gl:             gl,
		resources:      resources,
		mapDir:         mapDir,
		texCache:       texCache,
		smTexCache:     smTexCache,
		tilesCaches:    map[int]map[int]mapTexture{0: texCache},
		smTilesCaches:  map[int]map[int]mapTexture{0: smTexCache},
		objectsLoaders: make(map[int]*wil.File),
		objectsCaches:  make(map[int]map[int]mapTexture),
		State:          NewGameState(),
		groundItems:    make(map[int32]*GroundItemInfo),
		targetX:        -1,
		targetY:        -1,
		npcDlgX:        -1,
		npcDlgY:        -1,
		effects:        NewEffectManager(),
		events:         NewEventManager(),
		ui:             NewUIManager(gl, resources, nil),

		showAllItemNames: true,
		assistOptions:    defaultAssistOptions(),
	}
	// 手持物品时点击空白处将物品丢到地面
	// （FState.pas:1865-1886 DBackgroundBackgroundClick）。
	// 未持物时 WantReturn 保持 false，点击仍传递给游戏世界。
	s.ui.Root.OnBackgroundClick = func(c *UIControl) {
		if s.backgroundClick() {
			c.WantReturn = true
		}
	}
	s.buildHUD()
	s.buildBag()
	s.buildState()
	s.buildNpcPanels()
	s.buildDealPanels()
	s.buildGuildPanels()
	s.buildAbilPanel()
	s.buildFriendPanel()
	s.buildCombatAssist()
	s.ui.Validate() // 建树后一次性审计布局一致性 (UIAudit 日志)
	return s
}

// backgroundClick 处理穿透所有控件的点击。返回是否消费了该点击
// （丢弃物品/金币），消费时设置 WantReturn 使世界层忽略同一次点击
// （FState:1865-1894）。
func (s *PlayScene) backgroundClick() bool {
	if !s.itemMove.Moving {
		return false
	}
	switch {
	case s.itemMove.FromInventory():
		// 将物品丢到地面（FState.pas:1842-1854）。
		if s.sendDropItem != nil {
			fromBelt := s.itemMove.FromBelt
			s.sendDropItem(s.itemMove.Item.MakeIndex)
			if slot := s.State.FindBagItemByMakeIndex(s.itemMove.Item.MakeIndex); slot >= 0 {
				s.State.BagItems[slot] = nil
			}
			if fromBelt >= 0 {
				s.saveAssistSettings()
			}
			s.itemMove.End()
			return true
		}
	case s.itemMove.Index == moveIdxBagGold:
		// 丢金币：询问数量（FState.pas:1870-1882）。
		gold := s.State.Gold
		ShowInput(s, "Drop how much gold?", func(ok bool, text string) {
			if !ok {
				return
			}
			amount := atoiClamped(text, 0, gold)
			if amount > 0 && s.sendDropGold != nil {
				s.sendDropGold(amount)
			}
		})
		s.itemMove.End()
		return true
	default:
		s.itemMove.Cancel(s.State)
	}
	return false
}

func (s *PlayScene) SetSendMove(fn func(ident int, dir int)) {
	s.sendMove = fn
}

func (s *PlayScene) SetSendOpenDoor(fn func(doorID, x, y int)) {
	s.sendOpenDoor = fn
}

func (s *PlayScene) SetSendAttack(fn func(ident int, dir int)) {
	s.sendAttack = fn
}

func (s *PlayScene) SetSendPickup(fn func()) {
	s.sendPickup = fn
}

func (s *PlayScene) SetSendButch(fn func(int32)) {
	s.sendButch = fn
}

func (s *PlayScene) SetSendChat(fn func(string)) {
	s.sendChat = fn
}

func (s *PlayScene) SetSendSpell(fn func(int, int, int, int32)) {
	s.sendSpell = fn
}

// SetSendRefreshBag 设置背包全量刷新请求的发送回调。
func (s *PlayScene) SetSendRefreshBag(fn func()) {
	s.sendRefreshBag = fn
}

func (s *PlayScene) SetSendNpcClick(fn func(int)) {
	s.sendNpcClick = fn
}

func (s *PlayScene) SetSendDealCancel(fn func()) {
	s.sendDealCancel = fn
}

func (s *PlayScene) SetSendUseItem(fn func(makeIndex int32)) {
	s.sendUseItem = fn
}

func (s *PlayScene) SetSendBuyItem(fn func(npcID int32, makeIndex int, name string)) {
	s.sendBuyItem = fn
}

func (s *PlayScene) SetSendGetDetailItem(fn func(npcID int32, offset int, name string)) {
	s.sendGetDetailItem = fn
}

func (s *PlayScene) SetSendMakeDrugItem(fn func(npcID int32, name string)) {
	s.sendMakeDrugItem = fn
}

func (s *PlayScene) SetSendSellItem(fn func(makeIndex int32)) {
	s.sendSellItem = fn
}

func (s *PlayScene) SetSendDropItem(fn func(makeIndex int32)) {
	s.sendDropItem = fn
}

func (s *PlayScene) SetSendDropGold(fn func(amount int)) {
	s.sendDropGold = fn
}

func (s *PlayScene) SetSendDealTry(fn func()) {
	s.sendDealTry = fn
}

func (s *PlayScene) SetSendTakeOn(fn func(makeIndex int32, slot int)) {
	s.sendTakeOn = fn
}

func (s *PlayScene) SetSendTakeOff(fn func(slot int)) {
	s.sendTakeOff = fn
}

func (s *PlayScene) SetSendMagicKey(fn func(magID, key int)) {
	s.sendMagicKey = fn
}

func (s *PlayScene) SetSendMerchantSelect(fn func(npcID int32, tag string)) {
	s.sendMerchantSelect = fn
}

func (s *PlayScene) SetSendQueryPrice(fn func(makeIndex int32)) {
	s.sendQueryPrice = fn
}

func (s *PlayScene) SetSendQueryRepair(fn func(makeIndex int32)) {
	s.sendQueryRepair = fn
}

func (s *PlayScene) SetSendRepairItem(fn func(makeIndex int32)) {
	s.sendRepairItem = fn
}

func (s *PlayScene) SetSendStorageItem(fn func(makeIndex int32)) {
	s.sendStorageItem = fn
}

func (s *PlayScene) SetSendTakeBackStorage(fn func(makeIndex int32)) {
	s.sendTakeBackStorage = fn
}

func (s *PlayScene) SetSendDealAdd(fn func(makeIndex int32)) {
	s.sendDealAdd = fn
}

func (s *PlayScene) SetSendDealDel(fn func(makeIndex int32)) {
	s.sendDealDel = fn
}

func (s *PlayScene) SetSendDealChgGold(fn func(amount int)) {
	s.sendDealChgGold = fn
}

func (s *PlayScene) SetSendDealEnd(fn func()) {
	s.sendDealEnd = fn
}

func (s *PlayScene) SetSendOpenGuild(fn func())                    { s.sendOpenGuild = fn }
func (s *PlayScene) SetSendGuildMemberList(fn func())              { s.sendGuildMemberList = fn }
func (s *PlayScene) SetSendGuildAdd(fn func(name string))          { s.sendGuildAdd = fn }
func (s *PlayScene) SetSendGuildDel(fn func(name string))          { s.sendGuildDel = fn }
func (s *PlayScene) SetSendGuildUpdateNotice(fn func(text string)) { s.sendGuildUpdateNotice = fn }
func (s *PlayScene) SetSendGuildUpdateRank(fn func(text string))   { s.sendGuildUpdateRank = fn }
func (s *PlayScene) SetSendGuildAlly(fn func(name string))         { s.sendGuildAlly = fn }
func (s *PlayScene) SetSendGuildBreakAlly(fn func(name string))    { s.sendGuildBreakAlly = fn }
func (s *PlayScene) SetSendGuildHome(fn func())                    { s.sendGuildHome = fn }
func (s *PlayScene) SetSendGroupMode(fn func(allow int))           { s.sendGroupMode = fn }
func (s *PlayScene) SetSendCreateGroup(fn func(name string))       { s.sendCreateGroup = fn }
func (s *PlayScene) SetSendAddGroupMember(fn func(name string))    { s.sendAddGroupMember = fn }
func (s *PlayScene) SetSendDelGroupMember(fn func(name string))    { s.sendDelGroupMember = fn }
func (s *PlayScene) SetSendAdjustBonus(fn func(remaining int, deltas [9]int)) {
	s.sendAdjustBonus = fn
}
func (s *PlayScene) SetSendQueryUserState(fn func(targetID int32)) { s.sendQueryUserState = fn }

func (s *PlayScene) SetSendAttackMode(fn func(mode int)) {
	s.sendAttackMode = fn
}

func (s *PlayScene) SetSendLogout(fn func()) {
	s.sendLogout = fn
}

func (s *PlayScene) SetSendExit(fn func()) {
	s.sendExit = fn
}

func (s *PlayScene) SetSendAddFriend(fn func(string)) {
	s.sendAddFriend = fn
}

func (s *PlayScene) SetSendDelFriend(fn func(string)) {
	s.sendDelFriend = fn
}

func (s *PlayScene) SetSendQueryFriends(fn func()) {
	s.sendQueryFriends = fn
}

func (s *PlayScene) SetSendWantMinimap(fn func()) {
	s.sendWantMinimap = fn
}

// toggleMinimap 小地图三态切换（M 键与底栏 DBotMiniMap 按钮共用）。
// Delphi: ClMain.pas:1613-1628 / FState.pas:5409-5423 ——
// 分支条件是 g_boViewMiniMap（服务端已确认显示），而非 Lv：
// 未确认显示时（含请求在途）：3 秒节流重发 CMWantMinimap 并置 Lv=1；
// 已显示时：Lv 1→2（半透明→不透明）→0（隐藏）循环。
func (s *PlayScene) toggleMinimap() {
	if s.minimapLv == 0 || s.State.MinimapIndex < 0 {
		now := time.Now().UnixMilli()
		if now >= s.queryMsgTick && s.sendWantMinimap != nil {
			s.queryMsgTick = now + 3000
			s.sendWantMinimap()
			s.minimapLv = 1
		}
		return
	}
	if s.minimapLv >= 2 {
		s.minimapLv = 0
		return
	}
	s.minimapLv++
}

func (s *PlayScene) AddGroundItem(id int32, x, y, looks int, name string) {
	// 服务端在名称后以 NUL 分隔附加小极品编码，用于名称着色。
	var lootBonus uint16
	if i := strings.IndexByte(name, 0); i >= 0 {
		if i+1 < len(name) {
			lootBonus = protocol.DecodeLootBonusGround([]byte(name[i+1:]))
		}
		name = name[:i]
	}
	// 闪光随机相位（Delphi ClMain.pas:5413：FlashTime := GetTickCount
	// + Random(3000)），避免同批落地物品齐闪。
	s.groundItems[id] = &GroundItemInfo{ID: id, X: x, Y: y, Looks: looks, Name: name,
		LootBonus: lootBonus, FlashTime: time.Now().UnixMilli() + rand.Int63n(3000)}
}

func (s *PlayScene) RemoveGroundItem(id int32) {
	delete(s.groundItems, id)
}

func (s *PlayScene) SetText(t *engine.TextRenderer) {
	// Delphi 原版全客户端含聊天板共用单一画布字体（宋体 9pt，
	// ClMain.pas:868-873、FState:3692-3706），聊天不另派生小字号。
	s.text = t
	s.ui.SetText(t)
}

func (s *PlayScene) LoadMap(mapName string) error {
	return s.loadMap(mapName, nil)
}

// loadMap 应用后台解析完成的地图，直接调用时也支持同步读图。
func (s *PlayScene) loadMap(mapName string, loaded *mapformat.MapData) error {
	// 同图传送保留地图和已同步的门状态，只重置场景对象。
	m := s.mapData
	sameMap := m != nil && s.State.MapName == mapName
	if !sameMap {
		if loaded == nil {
			var err error
			loaded, err = mapformat.Parse(filepath.Join(s.mapDir, mapName+".map"))
			if err != nil {
				return fmt.Errorf("load map %s: %w", mapName, err)
			}
		}
		s.clearWorldTerrain()
		m = loaded
		s.mapData = m
	}
	s.clearMapObjects()
	s.stopAssistHunt()
	s.assistMap = 0
	s.assistRange = 0
	s.stopLockedMelee()
	if !sameMap {
		s.events = NewEventManager()
	}
	s.targetCret = nil
	s.targetX, s.targetY = -1, -1
	s.autoDig = false
	s.leftHeld, s.rightHeld = false, false
	if s.cam == nil {
		s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
	}
	s.cam.CenterOn(float64(m.Width)*engine.TileWidth/2, float64(m.Height)*engine.TileHeight/2)
	if s.State.MapName != mapName {
		s.State.MapTitle = ""
	}
	s.State.MapName = mapName

	// 换图：清空小地图索引，若小地图开着则重新请求
	// （PlayScn.pas:2279-2283，不做节流检查——与 M 键路径不同）。
	s.State.MinimapIndex = -1
	if (s.minimapLv > 0 || s.showWorldMap) && s.sendWantMinimap != nil {
		s.sendWantMinimap()
	}

	// 过图关闭 NPC 对话/商店（ClMain.pas:2482-2485）。
	s.State.ShowNpcDialog = false
	s.State.ShowShop = false
	s.npcDlgX, s.npcDlgY = -1, -1

	// 三层纹理缓存（texCache/smTexCache/objectsCaches）跨地图保留：
	// PlayScene 与 GL 上下文同为进程级单例，同索引纹理 ID 始终有效；
	// 且前景层像素上传后即 ReleasePixels 成壳（wil.go 壳不可再解码），
	// 清空缓存会导致二次 LoadMap（重入/传送）后前景层无法重建。

	log.Logf(log.LevelInfo, "PlayScene", "map loaded: %s (%dx%d, cellSize=%d)", mapName, m.Width, m.Height, m.CellSize)
	return nil
}

func (s *PlayScene) OnResize() {}

func (s *PlayScene) Open() {
	gActiveUI = s.ui
	log.Logf(log.LevelInfo, "PlayScene", "opened")
}

func (s *PlayScene) Close() {
	s.stopAssistHunt()
	s.stopLockedMelee()
	gActiveUI = nil
	gSound.SilenceSound()
	if s.gray != nil {
		s.gray.dispose()
		s.gray = nil
	}
	s.clearMapObjects()
	s.clearWorldTerrain()
	s.showWorldMap = false
	s.events = NewEventManager()
	s.mapData = nil
	// 死亡灰屏状态：小退再进游戏时新角色是活体，
	// 不重置会把灰色画面带进下一局。
	s.deathGray = false

	// 清空跨会话的输入/UI 状态（对齐 Delphi CloseScene 隐藏 EdChat,
	// PlayScn.pas:489-496）。PlayScene/UI 均为进程级单例, 脏焦点、
	// 残留模态、chatMode 与手持物品不清会带进下一局。
	// 注意用 End() 而非 Cancel(): Cancel 会把幽灵物品塞回背包。
	if s.ui.Modal != nil {
		s.ui.CloseModal(s.ui.Modal)
	}
	s.ui.ReleaseFocus()
	s.ui.ReleaseCapture()
	s.chatMode = false
	s.chatInput = ""
	s.chatScroll = 0
	s.itemMove.End()
	s.gapThrust, s.smartWideHit = false, false
	s.assistItems = assistItemSettings{}
	s.protection = newAssistProtection()
	s.assistFile = ""
	s.restoreSwords = false
	s.assistMap = 0
	s.nextAutoSpell = 0
	s.fireReadyAt = 0
	s.canFireHit = false

	s.State.Reset()
	log.Logf(log.LevelInfo, "PlayScene", "closed")
}

// clearMapObjects 清理旧视野中的物品和临时动画。
func (s *PlayScene) clearMapObjects() {
	s.effects = NewEffectManager()
	clear(s.groundItems)
	s.floatingTexts = nil
	s.meleeImpacts = nil
	s.pendingFaces = nil
	s.focusActor = nil
	s.clearSpellLock()
	s.lastHitTarget = nil
	s.assistHunt.target = nil
}

func (s *PlayScene) Update(dt float64) {
	now := time.Now().UnixMilli()

	// 绿字系统消息 3000ms 过期，每帧至多删一条队首
	//（Delphi DrawScreenTop，DrawScrn.pas:409-410）。
	if len(s.sysMsgs) > 0 && now-s.sysMsgs[0].Tick >= 3000 {
		s.sysMsgs = s.sysMsgs[1:]
	}

	if len(s.floatingTexts) > 0 {
		alive := s.floatingTexts[:0]
		for _, ft := range s.floatingTexts {
			if now-ft.StartTime > 1000 {
				continue
			}
			ft.Y -= float32(dt * 30)
			alive = append(alive, ft)
		}
		s.floatingTexts = alive
	}

	moveTick := false
	if now-s.lastMoveTick >= moveTickMillis {
		s.lastMoveTick = now
		moveTick = true
	}

	// 地图动画计数器每 50ms 递增一次（Delphi m_nAniCount,
	// PlayScn.pas:892-896），与渲染帧率解耦。
	if now-s.lastAniTick >= 50 {
		s.lastAniTick = now
		s.animCounter++
	}

	s.State.Actors.Update(now, moveTick)
	if len(s.meleeImpacts) > 0 && !s.State.MySelf.windingUpMelee() {
		for _, impact := range s.meleeImpacts {
			if s.State.Actors.Get(impact.target.RecogID) == impact.target {
				s.showStruckFeedback(impact.target, impact.attacker, impact.damage, impact.kind)
			}
		}
		clear(s.meleeImpacts)
		s.meleeImpacts = s.meleeImpacts[:0]
	}
	s.spawnActorEffects()
	s.effects.Update(now)
	s.events.Update(now)
	s.pumpSellQuery()
	s.checkNpcWalkAway()
	s.updateProtection(now)

	s.updateAssistHunt(now)
	s.updateAssistPickup(now)
	s.updateAssistSpell(now)

	// SMInstanceHealGuage 瞬时血条到期关闭（Delphi ClMain.pas:4303-4313）
	for _, a := range s.State.Actors.All() {
		if a != nil && a.ShowHPUntil > 0 && now > a.ShowHPUntil {
			a.ShowHP = false
			a.ShowHPUntil = 0
		}
	}
	s.processPendingChangeFace(now)

	// ClearDropItem：距自己 x 且 y 均 >30 格的地面物品本地清理
	// （PlayScn.pas:633-652、984-990），SM_DELITEM 之外的兜底。
	if s.State.MySelf != nil && len(s.groundItems) > 0 {
		my := s.State.MySelf
		for id, gi := range s.groundItems {
			if absInt(gi.X-my.CurrX) > 30 && absInt(gi.Y-my.CurrY) > 30 {
				delete(s.groundItems, id)
			}
		}
	}

	if s.State.MySelf != nil && s.cam != nil && s.mapData != nil {
		s.cam.Zoom = float64(max(75, s.assistOptions.Zoom)) / 100
		my := s.State.MySelf
		wx := float64(my.Rx)*engine.TileWidth + my.ShiftX + engine.TileWidth/2
		wy := float64(my.Ry)*engine.TileHeight + my.ShiftY + engine.TileHeight/2
		positionMapCamera(s.cam, s.mapData, wx, wy)
	}

	my := s.State.MySelf
	attack := s.targetCret
	if attack != nil && (my == nil || my.Death || my.OnHorse || attack.Death ||
		s.State.Actors.Get(attack.RecogID) != attack) {
		s.targetCret = nil
		attack = nil
	}
	if my == nil || my.Death || (s.spellTarget != nil && !s.isValidLockedTarget(s.spellTarget)) {
		s.clearSpellLock()
	}
	if s.assistHunt.target != nil && (my == nil || my.Death || !s.isValidLockedTarget(s.assistHunt.target)) {
		s.assistHunt.target = nil
	}
	if s.lastHitTarget != nil && (my == nil || my.Death || !s.isValidLockedTarget(s.lastHitTarget)) {
		s.lastHitTarget = nil
	}
	if s.lockedMeleeTarget != 0 && (attack == nil || attack.RecogID != s.lockedMeleeTarget ||
		!s.shouldAttack(attack) || !s.inMeleeRange(attack) || !s.ServerAcceptNextAction() ||
		(!my.IsIdle() && !my.isMeleeAction())) {
		s.stopLockedMelee()
	}
	if my != nil && !my.Death && s.sendMove != nil {
		// 右键更早进入持续跑动，让远处路线受阻时能尽快绕行。
		holdDelay := int64(300)
		if s.rightHeld {
			holdDelay = 100
		}
		if s.targetX >= 0 {
			s.stepMouseTarget()
		} else if (s.leftHeld || s.rightHeld) && now-s.mouseDownTick >= holdDelay &&
			s.cam != nil && s.mouseY < MapSurfaceH && !s.ui.blocksWorldClick(int(s.mouseX), int(s.mouseY)) {
			// 按住时用当前镜头重新换算光标位置，松开后不再生成下一步。
			wx, wy := s.cam.ScreenToWorld(s.mouseX, s.mouseY)
			tx, ty := s.cam.WorldToTile(wx, wy)
			s.tryMoveStep(tx, ty, s.rightHeld || s.ctrlDown)
		}

		// 追击每次使用目标的最新坐标，避免继续走向旧位置。
		if a := s.targetCret; a != nil && !s.assistHunt.active && s.shouldAttack(a) {
			dist := max(absInt(my.CurrX-a.CurrX), absInt(my.CurrY-a.CurrY))
			if s.inMeleeRange(a) {
				s.attackTarget(a)
			} else if moveTick {
				// ClMain.AttackTarget：取来路方向的反向一格，相距两格时走近。
				dir := dirToward(my.CurrX, my.CurrY, a.CurrX, a.CurrY)
				dx, dy := dirOffset((dir + 4) % 8)
				s.tryMoveStep(a.CurrX+dx, a.CurrY+dy, dist > 2)
			}
		}
		if a := s.targetCret; a != nil && s.assistHunt.melee && s.shouldAttack(a) && s.inMeleeRange(a) &&
			huntContains(image.Pt(a.CurrX, a.CurrY), s.assistHunt.center, s.assistOptions.HuntRadius) {
			s.attackTarget(a)
		}
	}

	// 自动挖矿（ClMain:2432-2438）
	if s.autoDig && moveTick && s.State.MySelf != nil && !s.State.MySelf.Death {
		my := s.State.MySelf
		if my.IsIdle() && s.ServerAcceptNextAction() && s.canNextHit() {
			s.lastHitTick = time.Now().UnixMilli()
			if s.sendAttack != nil {
				s.sendAttack(protocol.CMHit+1, my.Dir)
			}
		}
	}
}

// showStruckFeedback 播放已确认的伤害飘字、受击音效和人物魔法盾效果。
func (s *PlayScene) showStruckFeedback(target, attacker *Actor, damage int, kind int32) {
	if damage == 0 {
		s.addFloatingText(target.CurrX, target.CurrY, "闪避", 0.85, 0.85, 0.85)
		return
	}
	s.addFloatingText(target.CurrX, target.CurrY, strconv.Itoa(damage), 1.0, 0.3, 0.3)
	target.playStruckSound(attacker, kind == protocol.StruckMagic)
	if target.Type == ActorHuman {
		target.StruckEffectUntil = time.Now().UnixMilli() + 240
	} else if target.Type == ActorMonster && kind != protocol.StruckMelee && target.HP > 0 && !target.Death {
		target.UpdateMsg(protocol.SMStruck, target.CurrX, target.CurrY, 0, 0, 0, 0)
	}
}

// spawnActorEffects 消费特化怪物动画触发的投射物/施法（Delphi
// RunFrameAction NewFlyObject/NewMagic，AxeMon.pas:578-594/702-718/
// 1530-1548/2019-2032/2345-2357/2550-2563）。
func (s *PlayScene) spawnActorEffects() {
	for _, a := range s.State.Actors.All() {
		if a.PendingProjectile != nil {
			spec := a.PendingProjectile
			a.PendingProjectile = nil
			s.spawnMonsterProjectile(a, spec)
		}
		if a.PendingCast != nil {
			spec := a.PendingCast
			a.PendingCast = nil
			s.spawnMonsterCast(a, spec)
		}
	}
}

// spawnMonsterProjectile 按投射物规格生成飞行特效。飞行时长按切比雪夫
// 距离估算（每 tick 约半格，Delphi 按像素匀速飞行的近似）。
func (s *PlayScene) spawnMonsterProjectile(a *Actor, spec *ProjectileSpec) {
	if s.resources == nil || s.effects == nil {
		return
	}
	var file *wil.File
	switch {
	case spec.Wil == WilEffect:
		file = s.resources.Effect
	case spec.Wil == WilDragon:
		file = s.resources.Dragon
	case spec.Wil >= 0 && spec.Wil < len(s.resources.Mon):
		file = s.resources.Mon[spec.Wil]
	}
	if file == nil {
		return
	}
	sx := float64(a.Rx*engine.TileWidth) + a.ShiftX
	sy := float64(a.Ry*engine.TileHeight) + a.ShiftY
	tx := float64(a.ProjTargetX * engine.TileWidth)
	ty := float64(a.ProjTargetY * engine.TileHeight)
	dist := absInt(a.ProjTargetX - a.Rx)
	if d := absInt(a.ProjTargetY - a.Ry); d > dist {
		dist = d
	}
	if dist < 1 {
		dist = 1
	}
	frameTime := int64(50)
	if spec.FrameTime > 0 {
		frameTime = int64(spec.FrameTime)
	}
	s.effects.AddMonsterFly(file, sx, sy, tx, ty, spec.Base, dist*2, frameTime,
		spec.CycleFrames, spec.ExplosionBase, spec.ArrowDir)
}

// spawnMonsterCast 按施法规格生成魔法特效（Delphi NewMagic，
// AxeMon.pas:1530-1548 半月守卫系/2494-2497 龙柱）。
func (s *PlayScene) spawnMonsterCast(a *Actor, spec *CastSpec) {
	if s.effects == nil {
		return
	}
	tx, ty := a.ProjTargetX, a.ProjTargetY
	if spec.AtSelf {
		tx, ty = a.Rx, a.Ry
	}
	px := float64(tx * engine.TileWidth)
	py := float64(ty * engine.TileHeight)
	switch spec.Kind {
	case CastThunder, CastThunder2:
		// mtThunder/mt13 均为 TThuderEffect(140)+Magic2（PlayScn.pas:1634-1638）
		s.effects.AddThunder2(px, py, 6, 80)
	case CastFly:
		sx := float64(a.Rx*engine.TileWidth) + a.ShiftX
		sy := float64(a.Ry*engine.TileHeight) + a.ShiftY
		effNum := spec.EffNum
		if effNum == 0 {
			effNum = 1
		}
		s.effects.AddFly(sx, sy, px, py, effNum, 6, 50)
	}
	if spec.Sound > 0 {
		gSound.PlaySound(spec.Sound)
	}
}

// stepMouseTarget 在角色可行动时消费最近一次鼠标按下产生的单步目标。
func (s *PlayScene) stepMouseTarget() {
	if s.tryMoveStep(s.targetX, s.targetY, s.targetRun) {
		s.targetX, s.targetY = -1, -1
	}
}

// tryMoveStep 尝试一次走、跑或开门。仍在执行上一个动作时返回 false，供单击稍后重试。
func (s *PlayScene) tryMoveStep(tx, ty int, run bool) bool {
	my := s.State.MySelf
	now := time.Now().UnixMilli()
	// 移动可以在施法首帧接续，技能冷却仍由施法入口和服务端控制。
	interruptSpell := my.CurrentAction == protocol.SMSpell && my.MsgCount() == 0
	if (!my.IsIdle() && !interruptSpell) || !s.ServerAcceptNextAction() {
		return false
	}
	if tx == my.CurrX && ty == my.CurrY {
		return true
	}
	dir := dirToward(my.CurrX, my.CurrY, tx, ty)
	dx, dy := dirOffset(dir)
	targetDX, targetDY := tx-my.CurrX, ty-my.CurrY
	dist := max(absInt(targetDX), absInt(targetDY))
	if nx, ny := my.CurrX+dx, my.CurrY+dy; !s.CanWalk(nx, ny) {
		if s.tryOpenDoor(nx, ny) {
			return true
		}
		if !run || !s.rightHeld || s.targetX >= 0 {
			return true
		}
		if dist <= 1 || s.mapData.GetDoor(nx, ny) > 0 && !s.mapData.IsDoorOpen(nx, ny) {
			return true
		}
		// 持续跑向远处时，沿障碍两侧选择更靠近目标的可走格。
		alternate := -1
		bestDistance := targetDX*targetDX + targetDY*targetDY
		for _, side := range [...]int{(dir + 7) % 8, (dir + 1) % 8} {
			sideX, sideY := dirOffset(side)
			remainingX, remainingY := targetDX-sideX, targetDY-sideY
			distance := remainingX*remainingX + remainingY*remainingY
			if distance < bestDistance && s.CanWalk(my.CurrX+sideX, my.CurrY+sideY) {
				alternate, dx, dy = side, sideX, sideY
				bestDistance = distance
			}
		}
		if alternate < 0 {
			return true
		}
		dir, run = alternate, false
	}

	ident, tiles := protocol.CMWalk, 1
	// CMRun 前进两格，骑马奔跑前进三格。距离不足或跑动路线受阻时走一格。
	if run && dist >= 2 && s.CanWalk(my.CurrX+2*dx, my.CurrY+2*dy) {
		ident, tiles = protocol.CMRun, 2
		if my.OnHorse && dist >= 3 && s.CanWalk(my.CurrX+3*dx, my.CurrY+3*dy) {
			ident, tiles = protocol.CMHorseRun, 3
		}
	}
	if interruptSpell {
		my.CurrentAction = 0
		my.UseMagic = false
		my.CurEffFrame = 0
	}
	my.UpdateMsg(ident, my.CurrX+tiles*dx, my.CurrY+tiles*dy, dir, 0, 0, now)
	s.ActionLock = true
	s.ActionLockTime = now
	s.sendMove(ident, dir)
	return true
}

func (s *PlayScene) Render(glState *engine.GLState, proj [16]float32) {
	if s.mapData == nil || s.cam == nil {
		return
	}
	s.renderFrame++
	debugRenderFrame = s.renderFrame
	verbose := s.renderFrame <= 2

	cam := s.cam

	gl.Enable(gl.BLEND)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)

	if verbose {
		var srcRGB, dstRGB, srcA, dstA int32
		gl.GetIntegerv(gl.BLEND_SRC_RGB, &srcRGB)
		gl.GetIntegerv(gl.BLEND_DST_RGB, &dstRGB)
		gl.GetIntegerv(gl.BLEND_SRC_ALPHA, &srcA)
		gl.GetIntegerv(gl.BLEND_DST_ALPHA, &dstA)
		log.Logf(log.LevelInfo, "Render", "frame=%d BLEND factors: srcRGB=0x%04X dstRGB=0x%04X srcA=0x%04X dstA=0x%04X (expect src=0x0302 dst=0x0303)",
			s.renderFrame, srcRGB, dstRGB, srcA, dstA)
		log.Logf(log.LevelInfo, "Render", "frame=%d const check: SRC_ALPHA=0x%04X ONE_MINUS_SRC_ALPHA=0x%04X ONE=0x%04X ZERO=0x%04X",
			s.renderFrame, gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA, gl.ONE, gl.ZERO)
	}

	// 地图渲染到全窗口；底栏上浮覆盖底部。
	fbW, fbH := s.gl.ViewW, s.gl.ViewH
	s.gl.SetViewport(0, 0, fbW, fbH)
	if verbose {
		log.Logf(log.LevelInfo, "Render", "frame=%d fb=%dx%d viewport=(0,0,%d,%d) blend=SRC_ALPHA,ONE_MINUS_SRC_ALPHA",
			s.renderFrame, fbW, fbH, fbW, fbH)
	}

	left := float32(cam.X)
	top := float32(cam.Y)
	right := float32(cam.X + float64(cam.ViewW)/cam.Zoom)
	bottom := float32(cam.Y + float64(cam.ViewH)/cam.Zoom)
	proj = engine.OrthoProj4(left, right, bottom, top)

	// 场景和头顶标签共用同一帧的绘制顺序。
	actors := s.State.Actors.SortedByY()
	// 地图使用原始全亮色彩，角色死亡时才套用灰度效果。
	if s.deathGray {
		// Delphi ceGrayScale：世界层画入离屏 FBO 后灰度输出
		// （PlayScn.pas:1397-1408）。初始化失败时退回直绘。
		if s.gray == nil {
			if gp, err := newGrayPass(ScreenWidth, ScreenHeight); err == nil {
				s.gray = gp
			} else {
				log.Logf(log.LevelError, "Render", "grayscale init failed: %v", err)
			}
		}
		if s.gray != nil {
			s.gray.bind()
			gl.ClearColor(0, 0, 0, 1)
			gl.Clear(gl.COLOR_BUFFER_BIT)
			s.renderWorld(proj, actors)
			s.gray.unbind()
			s.gl.SetViewport(0, 0, fbW, fbH)
			s.gray.draw(engine.OrthoProj(ScreenWidth, ScreenHeight))
			s.gl.InvalidateState()
		} else {
			s.renderWorld(proj, actors)
		}
	} else {
		s.renderWorld(proj, actors)
	}

	// 头顶标签使用世界投影，在世界层之后、界面之前绘制。
	s.drawActorLabels(proj, actors)

	// UI 层使用完整窗口逻辑视口。
	s.gl.SetViewport(0, 0, fbW, fbH)
	if verbose {
		log.Logf(log.LevelInfo, "Render", "frame=%d UI viewport=(0,0,%d,%d) uiProj=OrthoProj(%d,%d)", s.renderFrame, fbW, fbH, ScreenWidth, ScreenHeight)
	}
	uiProj := engine.OrthoProj(ScreenWidth, ScreenHeight)
	s.renderMinimap(uiProj)
	s.renderTargetHUD(uiProj)
	s.RenderUI(uiProj)
	if s.showWorldMap {
		s.renderWorldMap(uiProj)
	}
	s.ui.RenderDebug(uiProj)
}

// renderWorld 渲染世界层（地图三层 + 角色 + 特效 + 物品闪光 + 飘字），
// 供 Render 直绘或灰度 FBO 两用。UI 不在此列。
func (s *PlayScene) renderWorld(proj [16]float32, actors []*Actor) {
	m := s.mapData
	cam := s.cam
	view := mapViewport{
		left: float32(cam.X), top: float32(cam.Y),
		right: float32(cam.X + float64(cam.ViewW)/cam.Zoom), bottom: float32(cam.Y + float64(cam.ViewH)/cam.Zoom),
	}

	startX, startY, endX, endY := cam.ViewportTiles(cullMargin, cullMargin)
	startX = clamp(startX, 0, m.Width-1)
	startY = clamp(startY, 0, m.Height-1)
	endX = clamp(endX, 0, m.Width-1)
	endY = clamp(endY, 0, m.Height-1)

	fStartX, fStartY, fEndX, fEndY := cam.ViewportTiles(frontCullMargin, frontCullMargin)
	fStartX = clamp(fStartX, 0, m.Width-1)
	fStartY = clamp(fStartY, 0, m.Height-1)
	fEndX = clamp(fEndX, 0, m.Width-1)
	fEndY = clamp(fEndY, 0, m.Height-1)

	bStartX, bStartY, bEndX, bEndY := startX, startY, endX, endY
	if bStartX%2 == 1 {
		bStartX--
	}
	if bStartY%2 == 1 {
		bStartY--
	}
	if bEndX%2 == 1 {
		bEndX++
	}
	if bEndY%2 == 1 {
		bEndY++
	}
	bStartX = clamp(bStartX, 0, m.Width-1)
	bStartY = clamp(bStartY, 0, m.Height-1)
	bEndX = clamp(bEndX, 0, m.Width-1)
	bEndY = clamp(bEndY, 0, m.Height-1)

	// 背景和中间层从格子原点向右下绘制，右侧和下方可在读取纹理前截断。
	for y := bStartY; y <= bEndY && float32(y*engine.TileHeight) < view.bottom; y += 2 {
		for x := bStartX; x <= bEndX && float32(x*engine.TileWidth) < view.right; x += 2 {
			info := m.InfoAt(x, y)
			if info.BackLib < 0 || info.BackImage < 0 {
				continue
			}
			loader, cache := s.getTilesLoader(int(info.BackArea))
			tex := s.getTex(cache, loader, info.BackImage)
			if tex.id == 0 {
				continue
			}
			wx := float32(x * engine.TileWidth)
			wy := float32(y * engine.TileHeight)
			if !view.intersects(wx, wy, tex) {
				continue
			}
			s.gl.DrawQuad(tex.id, wx, wy, float32(tex.width), float32(tex.height), proj)
		}
	}

	for y := startY; y <= endY && float32(y*engine.TileHeight) < view.bottom; y++ {
		for x := startX; x <= endX && float32(x*engine.TileWidth) < view.right; x++ {
			info := m.InfoAt(x, y)
			if info.MiddleLib < 0 || info.MiddleImage < 0 {
				continue
			}
			loader, cache := s.getSmTilesLoader(int(info.MiddleArea))
			tex := s.getTex(cache, loader, info.MiddleImage)
			if tex.id == 0 {
				continue
			}
			wx := float32(x * engine.TileWidth)
			wy := float32(y * engine.TileHeight)
			if !view.intersects(wx, wy, tex) {
				continue
			}
			s.gl.DrawQuad(tex.id, wx, wy, float32(tex.width), float32(tex.height), proj)
		}
	}

	groundItems := s.sortedGroundItems()
	s.renderFrontWithActors(fStartX, fStartY, fEndX, fEndY, view, proj, actors, groundItems)
	// 晚层特效（爆炸类，Delphi m_EffectList.DrawEff，PlayScn.pas:1328-1335）。
	s.effects.Render(s.gl, s.resources, proj)

	// 物品闪光/名字画在晚层特效之后（PlayScn.pas:1347-1396）。
	s.renderGroundItemFlash(fStartX, fStartY, fEndX, fEndY, proj, groundItems)

	for _, ft := range s.floatingTexts {
		if s.text != nil {
			s.text.DrawText(ft.Text, ft.X, ft.Y, ft.Color[0], ft.Color[1], ft.Color[2], ft.Color[3], proj)
		}
	}
}

func (s *PlayScene) renderFrontWithActors(fStartX, fStartY, fEndX, fEndY int, view mapViewport, proj [16]float32, actors []*Actor, groundItems []*GroundItemInfo) {
	// 阶段 A：先绘制 48×32 地面层前景物件——它们始终在所有角色后面
	// （PlayScn.pas:1064-1108）。
	startX, startY, endX, endY := s.cam.ViewportTiles(0, 0)
	for y := max(startY, fStartY); y < min(endY, fEndY+1); y++ {
		for x := max(startX, fStartX); x < min(endX, fEndX+1); x++ {
			info := s.mapData.InfoAt(x, y)
			s.drawFrontSmall(info, x, y, view, proj)
		}
	}

	// 地面魔法特效画在高前景物件之前（Delphi m_GroundEffectList，
	// PlayScn.pas:1110-1118）。
	s.effects.RenderGround(s.gl, s.resources, proj)

	// 阶段 B：逐行 Y 排序——大型/混合前景物件、地图事件、
	// 地面物品和角色按行交错绘制（PlayScn.pas:1124-1249）。
	actorIdx := 0

	for y := fStartY; y <= fEndY; y++ {
		for x := fStartX; x <= fEndX; x++ {
			info := s.mapData.InfoAt(x, y)
			s.drawFrontLarge(info, x, y, view, proj)
		}

		s.events.RenderRow(s.gl, s.resources, proj, y)

		for _, gi := range groundItems {
			if gi.Y == y && gi.X >= fStartX && gi.X <= fEndX && s.groundItemVisible(gi) {
				s.drawGroundItemIcon(gi, proj)
			}
		}

		for actorIdx < len(actors) && actors[actorIdx].Ry <= y {
			a := actors[actorIdx]
			s.drawWorldActor(a, proj)
			actorIdx++
		}

		// 同行飞行物在角色之后（Delphi m_FlyList 逐行 Y 排序，
		// PlayScn.pas:1241-1245）。
		s.effects.RenderFlyRow(s.gl, s.resources, proj, y)
	}

	for ; actorIdx < len(actors); actorIdx++ {
		s.drawWorldActor(actors[actorIdx], proj)
	}

	// NPC 特效覆盖层（Delphi PlayScn.pas:1321-1326 DrawEff pass）
	for _, a := range actors {
		if a.Type == ActorNPC && a.NpcUseEffect {
			worldX := float32(float64(a.Rx*engine.TileWidth) + a.ShiftX)
			worldY := float32(float64(a.Ry*engine.TileHeight) + a.ShiftY)
			a.DrawNpcEffect(s.gl, s.resources, worldX, worldY, proj)
		}
	}

	// 阶段 C：覆盖层重绘和地面物品闪烁/名称
	// （PlayScn.pas:1290-1396）。
	if s.State.MySelf != nil && !s.State.MySelf.Death {
		my := s.State.MySelf
		wx := float32(float64(my.Rx*engine.TileWidth) + my.ShiftX)
		wy := float32(float64(my.Ry*engine.TileHeight) + my.ShiftY)
		log.Logf(log.LevelTrace, "Render", "play self redraw pos=(%.0f,%.0f) dir=%d", wx, wy, my.Dir)
		my.RedrawPass = true
		my.Draw(s.gl, s.resources, wx, wy, proj)
		my.RedrawPass = false
	}

	if s.focusActor != nil && s.focusActor != s.State.MySelf && !s.focusActor.Death {
		fa := s.focusActor
		fx := float32(float64(fa.Rx*engine.TileWidth) + fa.ShiftX)
		fy := float32(float64(fa.Ry*engine.TileHeight) + fa.ShiftY)
		fa.Draw(s.gl, s.resources, fx, fy, proj)
	}
}

// hideMonsterCorpse 保留倒地动画，只隐藏静止尸体和骨架。
func (s *PlayScene) hideMonsterCorpse(a *Actor) bool {
	return s.assistOptions.HideCorpses && a.Type == ActorMonster && a.Death &&
		(a.CurrentAction == 0 || a.CurrentAction == protocol.SMDeath || a.Skeleton)
}

// drawWorldActor 在地图逐行绘制和末行补绘时应用相同的尸体设置。
func (s *PlayScene) drawWorldActor(a *Actor, proj [16]float32) {
	if s.hideMonsterCorpse(a) {
		return
	}
	worldX := float32(float64(a.Rx*engine.TileWidth) + a.ShiftX)
	worldY := float32(float64(a.Ry*engine.TileHeight) + a.ShiftY)
	a.Draw(s.gl, s.resources, worldX, worldY, proj)
}

// renderGroundItemFlash 绘制可视范围内地面物品的闪光圈与名称。
// Delphi 中物品闪光画在 m_EffectList 之后（PlayScn.pas:1347-1396），
// 故从 renderFrontWithActors 移出，由 Render 在晚层特效之后调用。
// 小极品在普通掉落之后绘制，确保同格或邻格叠放时小极品名称始终压在最上层。
func (s *PlayScene) renderGroundItemFlash(fStartX, fStartY, fEndX, fEndY int, proj [16]float32, groundItems []*GroundItemInfo) {
	var bonusItems []*GroundItemInfo
	for _, gi := range groundItems {
		if gi.X < fStartX || gi.X > fEndX || gi.Y < fStartY || gi.Y > fEndY || !s.groundItemVisible(gi) {
			continue
		}
		if isLootBonusItem(gi.LootBonus) {
			bonusItems = append(bonusItems, gi)
			continue
		}
		s.drawGroundItemFlashName(gi, proj)
	}
	for _, gi := range bonusItems {
		s.drawGroundItemFlashName(gi, proj)
	}
}

func (s *PlayScene) drawGroundItemIcon(gi *GroundItemInfo, proj [16]float32) {
	// 格子中心（HALFX=24, HALFY=16）。
	cx := float32(gi.X*engine.TileWidth) + engine.TileWidth/2
	cy := float32(gi.Y*engine.TileHeight) + engine.TileHeight/2
	if s.resources.DnItems != nil && gi.Looks >= 0 && gi.Looks < s.resources.DnItems.Count {
		img := s.resources.DnItems.GetImage(gi.Looks)
		if img != nil && img.RGBA != nil {
			tex := s.resources.GetTexture(s.resources.DnItems, gi.Looks)
			if tex != 0 {
				// Delphi: ix + HALFX - w/2, iy + HALFY - h/2
				// （PlayScn.pas:1211-1219），按实际图尺寸居中。
				ix := cx - float32(img.Width)/2
				iy := cy - float32(img.Height)/2
				log.Logf(log.LevelTrace, "Render", "play ground item DnItems[%d] pos=(%.0f,%.0f) size=(%d,%d)", gi.Looks, ix, iy, img.Width, img.Height)
				s.gl.DrawQuad(tex, ix, iy, float32(img.Width), float32(img.Height), proj)
				return
			}
		}
	}
	// 占位方块同样以格子中心对齐。
	s.gl.DrawQuadColor(cx-8, cy-8, 16, 16, 0.9, 0.8, 0.2, 0.8, proj)
}

// groundItemNameColor 为小极品装备着品质色；普通掉落用调色板纯白（clWhite），
// 标绿 GeeM2 特殊物品和角色标记的优先拾取物品（调色板 250 纯绿）。
func (s *PlayScene) groundItemNameColor(name string, lootBonus uint16) [4]float32 {
	if color, ok := lootBonusNameColor(lootBonus); ok {
		return color
	}
	if s.assistItems.rules[name].Priority || name == "装备重生石" ||
		strings.HasPrefix(name, "金刚石") || strings.HasSuffix(name, "点荣誉值") {
		return [4]float32{0.0, 1.0, 0.0, 1}
	}
	return [4]float32{1, 1, 1, 1}
}

// groundItemNameVisible 判断地面物品名称是否应常驻显示。
// 开启「小极品单独展示」或「仅看小极品」时，小极品即使关闭全局物品名称仍常驻显名。
func (s *PlayScene) groundItemNameVisible(gi *GroundItemInfo) bool {
	if gi == nil || gi.Name == "" {
		return false
	}
	if isLootBonusItem(gi.LootBonus) && (s.assistItems.showLootBonus || s.assistItems.onlyLootBonus) {
		return true
	}
	return s.showAllItemNames
}

// drawGroundItemFlashName 绘制地面掉落物的闪光和名称。
func (s *PlayScene) drawGroundItemFlashName(gi *GroundItemInfo, proj [16]float32) {
	// 格子左上角与中心。
	tileX := float32(gi.X * engine.TileWidth)
	tileY := float32(gi.Y * engine.TileHeight)
	if s.resources.Prguse != nil {
		// 每物品独立相位：落地后每 5s 闪一次，10 步×20ms
		// （PlayScn.pas:1352-1368）。
		now := time.Now().UnixMilli()
		cycle := (now - gi.FlashTime) % 5000
		if cycle < 0 {
			cycle += 5000
		}
		if cycle < 200 {
			step := int(cycle / 20)
			flashIdx := 410 + step
			if fimg := s.resources.Prguse.GetImage(flashIdx); fimg != nil && fimg.RGBA != nil {
				if ftex := s.resources.GetTexture(s.resources.Prguse, flashIdx); ftex != 0 {
					// Delphi: DrawBlend(ix+ax, iy+ay)，(ax,ay) 为图自身热点
					// （PlayScn.pas:1366-1367）。
					fx := tileX + float32(fimg.HotX)
					fy := tileY + float32(fimg.HotY)
					log.Logf(log.LevelTrace, "Render", "play item flash Prguse[%d] pos=(%.0f,%.0f)", flashIdx, fx, fy)
					gl.BlendFunc(gl.SRC_ALPHA, gl.ONE)
					s.gl.DrawQuad(ftex, fx, fy, float32(fimg.Width), float32(fimg.Height), proj)
					gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
				}
			}
		}
	}
	// Delphi 仅在 ShowItem.boShowName 或 g_boShowAllItem 时画名字
	// （PlayScn.pas:1370-1391）；Go 无 ShowItem 配置表，取 Ctrl+Z 开关
	// （showAllItemNames，对应 g_boShowAllItem）作为最接近行为。
	// 悬停焦点物品不画名（PlayScn.pas:1371），其名字已在提示框显示。
	if gi.ID == s.focusItemID {
		return
	}
	if s.groundItemNameVisible(gi) && s.text != nil {
		nameW := float32(s.text.MeasureText(gi.Name))
		nameX := tileX + engine.TileWidth/2 - nameW/2
		// Delphi: iy + HALFY - TextHeight*2（PlayScn.pas:1383-1388），
		// 保留 12 像素宋体和暗色细边。
		nameY := tileY + engine.TileHeight/2 - 2*12
		log.Logf(log.LevelTrace, "Render", "play item name '%s' pos=(%.0f,%.0f)", gi.Name, nameX, nameY)
		color := s.groundItemNameColor(gi.Name, gi.LootBonus)
		// 白黑/GEE 引擎与原版 BoldTextOut 一致：品质色文字外加 1px 黑色镂空描边，
		// 保证浅色地面上的深色品质字依然清晰。
		s.text.DrawTextOutline(gi.Name, nameX, nameY, color[0], color[1], color[2], color[3], 0, 0, 0, 1, proj)
	}
}

// groundItemPixelHit 判断世界坐标是否命中物品图素的非透明像素
// （Delphi PlayScn.pas:1840-1870 s.Pixels[dx,dy]<>0）。图像不可用
// 时退化为格子命中。
func (s *PlayScene) groundItemPixelHit(gi *GroundItemInfo, wx, wy float64) bool {
	if s.resources.DnItems == nil || gi.Looks < 0 || gi.Looks >= s.resources.DnItems.Count {
		return true
	}
	img := s.resources.DnItems.GetImage(gi.Looks)
	if img == nil || img.RGBA == nil {
		return true
	}
	cx := float64(gi.X*engine.TileWidth) + float64(engine.TileWidth)/2
	cy := float64(gi.Y*engine.TileHeight) + float64(engine.TileHeight)/2
	px := int(wx - (cx - float64(img.Width)/2))
	py := int(wy - (cy - float64(img.Height)/2))
	if px < 0 || py < 0 || px >= img.Width || py >= img.Height {
		return false
	}
	return img.RGBA.RGBAAt(px, py).A > 0
}

// nameColorRGB 名字调色板索引转 RGB (249 红名 / 251 黄名, 其余白)。
func nameColorRGB(color int) (float32, float32, float32) {
	switch color {
	case 249:
		return 1, 0.2, 0.2
	case 251:
		return 1, 1, 0.2
	}
	return 1, 1, 1
}

type actorOpaqueKey struct {
	file  *wil.File
	index int
}

type actorOpaqueBounds struct {
	minX, minY int
	maxX, maxY int
	ok         bool
}

type actorLabelLayout struct {
	centerX     float32
	hpBarY      float32
	hpTextY     float32
	nameY       float32
	chatAnchorY float32
}

// scanOpaqueBounds 扫描精灵 RGBA 中的非透明像素范围，剔除大型 Boss 图片四周留白。
func scanOpaqueBounds(img *wil.Image) actorOpaqueBounds {
	if img == nil || img.RGBA == nil || img.Width <= 0 || img.Height <= 0 {
		return actorOpaqueBounds{}
	}
	minX, minY := img.Width, img.Height
	maxX, maxY := -1, -1
	pix := img.RGBA.Pix
	stride := img.RGBA.Stride
	for y := 0; y < img.Height; y++ {
		row := pix[y*stride : y*stride+img.Width*4]
		for x := 0; x < img.Width; x++ {
			if row[x*4+3] > 0 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return actorOpaqueBounds{}
	}
	return actorOpaqueBounds{minX: minX, minY: minY, maxX: maxX, maxY: maxY, ok: true}
}

func (a *Actor) labelStandFrame() int {
	if a.MonAction != nil {
		return a.MonAction.ActStand.Start
	}
	return HA.ActStand.Start
}

// actorStandVisualBounds 返回固定站姿帧相对格点原点的可见包围盒。
// 怪物会按 (WIL文件, 帧号) 缓存非透明像素边界，避免透明留白把名字和血条推偏。
func (s *PlayScene) actorStandVisualBounds(a *Actor) (hotX, hotY, w, h float64, ok bool) {
	standFrame := a.labelStandFrame()
	info, ok := a.bodyInfoAtFrame(s.resources, standFrame)
	if !ok || info.Width <= 0 || info.Height <= 0 {
		return 0, 0, 0, 0, false
	}
	if a.Type != ActorMonster {
		return float64(info.HotX), float64(info.HotY), float64(info.Width), float64(info.Height), true
	}
	monFile := a.getMonFile(s.resources)
	if monFile == nil {
		return float64(info.HotX), float64(info.HotY), float64(info.Width), float64(info.Height), true
	}
	key := actorOpaqueKey{file: monFile, index: GetMonOffset(a.Appearance) + standFrame}
	ob, cached := s.actorOpaqueCache[key]
	if !cached {
		if s.actorOpaqueCache == nil {
			s.actorOpaqueCache = make(map[actorOpaqueKey]actorOpaqueBounds)
		}
		ob = scanOpaqueBounds(a.bodyImageAtFrame(s.resources, standFrame))
		s.actorOpaqueCache[key] = ob
	}
	if !ob.ok {
		return float64(info.HotX), float64(info.HotY), float64(info.Width), float64(info.Height), true
	}
	return float64(info.HotX) + float64(ob.minX),
		float64(info.HotY) + float64(ob.minY),
		float64(ob.maxX - ob.minX + 1),
		float64(ob.maxY - ob.minY + 1),
		true
}

// computeActorLabelLayout 计算角色名称、血条、血量数字与聊天气泡的对齐坐标。
func computeActorLabelLayout(a *Actor, worldX, worldY float32, hasVis bool, visHotX, visHotY, visW, visH float64, textLineH, hpLineH float32, hasHP bool) actorLabelLayout {
	round32 := func(v float32) float32 { return float32(math.Round(float64(v))) }
	if textLineH <= 0 {
		textLineH = 12
	}
	if hpLineH < textLineH {
		hpLineH = textLineH
	}
	tileCenterX := worldX + float32(engine.TileWidth)/2
	// Delphi PlayScn 的 SayY 为格子原点加 32+16-95，随移动偏移。
	defaultSayY := worldY - 47

	if a.Type == ActorMonster {
		centerX := tileCenterX
		headTop := defaultSayY
		nameY := worldY - 24 - textLineH/2
		if hasVis && visW > 0 && visH > 0 {
			left, top, w, h := a.spriteBounds(visHotX, visHotY, visW, visH)
			// 怪物水平中心贴合可见身体中线，同时限制在格心 ±12px 内防止单侧长武器拉偏。
			visCenterX := worldX + float32(left+w/2)
			const maxCenterShift = 12
			centerX = max(tileCenterX-maxCenterShift, min(tileCenterX+maxCenterShift, visCenterX))
			headTop = worldY + float32(top)
			nameY = worldY + float32(top+h/2) - textLineH/2
		}
		layout := actorLabelLayout{centerX: round32(centerX), nameY: round32(nameY)}
		layout.placeMonsterBar(headTop, textLineH, hasHP)
		return layout
	}

	centerX := round32(tileCenterX)
	y := defaultSayY
	nameY := worldY - 24
	if hasVis && visH > 0 {
		_, top, _, h := a.spriteBounds(visHotX, visHotY, visW, visH)
		y = min(y, worldY+float32(top)-4)
		nameY = worldY + float32(top+h/2)
	}
	nameY = round32(nameY - textLineH/2)
	hpBarY := round32(y - 4)
	hpTextY := round32(hpBarY - hpLineH)
	chatAnchorY := round32(y)
	if hasHP {
		chatAnchorY = hpTextY
	}
	return actorLabelLayout{
		centerX:     centerX,
		hpBarY:      hpBarY,
		hpTextY:     hpTextY,
		nameY:       nameY,
		chatAnchorY: chatAnchorY,
	}
}

// placeMonsterBar 保持黑框底边与主体相距 4 像素，血量和气泡一同移动。
func (l *actorLabelLayout) placeMonsterBar(headTop, lineHeight float32, hasHP bool) {
	if lineHeight <= 0 {
		lineHeight = 12
	}
	l.hpBarY = float32(math.Round(float64(headTop))) - 9
	l.hpTextY = float32(math.Round(float64(l.hpBarY - lineHeight - 3)))
	l.chatAnchorY = l.hpBarY + 5
	if hasHP {
		l.nameY = max(l.nameY, l.hpBarY+7)
		l.chatAnchorY = l.hpTextY
	}
}

// monsterBodyTop 只看格心附近一格宽的像素，避免侧翼和高举的武器抬高血条。
// 选择连续实心像素最多的一段，跳过远离躯干的光点和细线。
func monsterBodyTop(img *wil.Image) (int, bool) {
	if img == nil || img.RGBA == nil {
		return 0, false
	}
	left := max(0, -int(img.HotX))
	right := min(img.Width, engine.TileWidth-int(img.HotX))
	const minPixels = 6
	if right-left < minPixels {
		return 0, false
	}
	var start, weight, bestTop, bestWeight int
	last := -4
	for y := 0; y < img.Height; y++ {
		row := img.RGBA.Pix[y*img.RGBA.Stride:][:img.Width*4]
		count := 0
		for x := left; x < right; x++ {
			if row[4*x+3] >= 64 {
				count++
			}
		}
		if count < minPixels {
			continue
		}
		// 容忍纹理内最多两行的透明间隔。
		if y-last > 3 {
			start, weight = y, 0
		}
		last = y
		weight += count
		if y-start >= 3 && weight > bestWeight {
			bestTop, bestWeight = start, weight
		}
	}
	return int(img.HotY) + bestTop, bestWeight > 0
}

type monsterTop struct {
	y  int
	ok bool
}

func (s *PlayScene) monsterFrameTop(file *wil.File, index int) (int, bool) {
	key := actorOpaqueKey{file: file, index: index}
	if top, cached := s.monsterTopCache[key]; cached {
		return top.y, top.ok
	}
	img := file.GetImage(index)
	if img == nil || img.RGBA == nil {
		return 0, false
	}
	y, ok := monsterBodyTop(img)
	if s.monsterTopCache == nil {
		s.monsterTopCache = make(map[actorOpaqueKey]monsterTop)
	}
	s.monsterTopCache[key] = monsterTop{y, ok}
	return y, ok
}

func (s *PlayScene) actorLabelLayout(a *Actor, worldX, worldY, textLineH, hpLineH float32, hasHP bool) actorLabelLayout {
	x, y, w, h, ok := s.actorStandVisualBounds(a)
	// 按原图可见尺寸判断大型怪物，小怪保留站姿定位，避免呼吸动画导致血条抖动。
	const largeMonsterSize = 80
	var frameTop int
	var followFrame bool
	if a.Type == ActorMonster && s.resources != nil && (!ok || max(w, h) >= largeMonsterSize) {
		if file := a.getMonFile(s.resources); file != nil {
			// 名称始终参考站姿主体中线，避免随攻击动画跳动。
			if ok {
				if top, found := s.monsterFrameTop(file, GetMonOffset(a.Appearance)+a.labelStandFrame()); found {
					h = y + h - float64(top)
					y = float64(top)
				}
			}
			if hasHP {
				frameTop, followFrame = s.monsterFrameTop(file, a.getTextureIndex())
			}
		}
	}
	layout := computeActorLabelLayout(a, worldX, worldY, ok, x, y, w, h, textLineH, hpLineH, hasHP)
	if followFrame && (!ok || float64(frameTop) != y) {
		_, offset, _, _ := a.spriteBounds(0, float64(frameTop), 0, 0)
		layout.placeMonsterBar(worldY+float32(offset), textLineH, true)
	}
	return layout
}

// drawActorLabels 在地图和光照之上绘制角色名称、血量和聊天气泡。
func (s *PlayScene) drawActorLabels(proj [16]float32, actors []*Actor) {
	textLineH := float32(12)
	hpLineH := float32(14)
	if s.text != nil {
		textLineH = float32(s.text.LineHeight())
		hpLineH = float32(max(14, s.text.LineHeight()))
	}
	var viewLeft, viewTop, viewRight, viewBottom float32
	hasView := s.cam != nil
	if hasView {
		const pad = 160
		viewLeft = float32(s.cam.X) - pad
		viewTop = float32(s.cam.Y) - pad
		viewRight = float32(s.cam.X+float64(s.cam.ViewW)/s.cam.Zoom) + pad
		viewBottom = float32(s.cam.Y+float64(s.cam.ViewH)/s.cam.Zoom) + pad
	}
	for _, a := range actors {
		if s.hideMonsterCorpse(a) {
			continue
		}
		worldX := float32(float64(a.Rx*engine.TileWidth) + a.ShiftX)
		worldY := float32(float64(a.Ry*engine.TileHeight) + a.ShiftY)
		if hasView && (worldX < viewLeft || worldX > viewRight || worldY < viewTop || worldY > viewBottom) {
			continue
		}
		if a.Death {
			s.drawChatBubble(a, worldX+engine.TileWidth/2, worldY-12, proj)
			continue
		}

		hp, maxHP := a.HP, a.MaxHP
		if a == s.State.MySelf {
			hp, maxHP = s.State.HP, s.State.MaxHP
		}
		layout := s.actorLabelLayout(a, worldX, worldY, textLineH, hpLineH, maxHP > 0)

		if maxHP > 0 {
			ratio := float32(clamp(hp, 0, maxHP)) / float32(maxHP)
			if a.Type == ActorMonster {
				// 沿用旧版黑底红条，内侧上沿提亮，保留一像素暗边。
				s.gl.DrawQuadColor(layout.centerX-21, layout.hpBarY-1, 42, 6, 0.05, 0.035, 0.03, 0.95, proj)
				if ratio > 0 {
					width := max(float32(1), 40*ratio)
					s.gl.DrawQuadColor(layout.centerX-20, layout.hpBarY, width, 4, 0.63, 0.14, 0.11, 1, proj)
					s.gl.DrawQuadColor(layout.centerX-20, layout.hpBarY, width, 1, 0.82, 0.32, 0.23, 1, proj)
				}
			} else {
				s.gl.DrawQuadColor(layout.centerX-20, layout.hpBarY, 40, 4, 0.1, 0, 0, 0.8, proj)
				if ratio > 0 {
					s.gl.DrawQuadColor(layout.centerX-20, layout.hpBarY, 40*ratio, 4, 0.8, 0, 0, 0.8, proj)
				}
			}
			if s.text != nil {
				label := a.hpLabelText(hp, maxHP)
				x := layout.centerX - s.text.RenderWidth(label)/2
				if a.Type == ActorMonster {
					s.text.DrawTextOutline(label, x, layout.hpTextY, 0.78, 0.76, 0.71, 1, 0, 0, 0, 0.9, proj)
				} else {
					s.text.DrawTextOutline(label, x, layout.hpTextY, 1, 1, 1, 1, 0, 0, 0, 1, proj)
				}
			}
		}
		if s.text != nil && a.UserName != "" && !s.assistOptions.HideNames {
			x := layout.centerX - s.text.RenderWidth(a.UserName)/2
			r, g, b := nameColorRGB(a.NameColor)
			// 普通怪物用灰白字，保留服务端指定的红名和黄名。
			if a.Type == ActorMonster && (a.NameColor == 0 || a.NameColor == 255) {
				r, g, b = 0.78, 0.81, 0.78
			}
			s.text.DrawTextOutline(a.UserName, x, layout.nameY, r, g, b, 1, 0, 0, 0, 1, proj)
		}
		s.drawChatBubble(a, layout.centerX, layout.chatAnchorY, proj)
	}
}

// drawChatBubble 把发言绘制在角色头顶的血量区域上方。
func (s *PlayScene) drawChatBubble(a *Actor, centerX, sayY float32, proj [16]float32) {
	if s.text == nil || a.SayLineCount == 0 {
		return
	}
	if time.Now().UnixMilli()-a.SayTime > 4000 {
		return
	}
	bubbleY := sayY - float32(a.SayLineCount)*16
	// Delphi SayX = tile 中心（+24），气泡逐行按中心轴居中
	// （PlayScn.pas:1232, DrawScrn.pas:338-344）。
	log.Logf(log.LevelTrace, "Render", "play chat bubble lines=%d centerX=%.0f bubbleY=%.0f", a.SayLineCount, centerX, bubbleY)
	for i := 0; i < a.SayLineCount && i < 5; i++ {
		if a.SayingArr[i] != "" {
			r, g, b := float32(1.0), float32(1.0), float32(1.0)
			if a.Death {
				r, g, b = 0.5, 0.5, 0.5
			}
			lineX := centerX - s.text.RenderWidth(a.SayingArr[i])/2
			s.text.DrawText(a.SayingArr[i], lineX, bubbleY+float32(i)*14, r, g, b, 0.9, proj)
		}
	}
}

// frontImageData 返回当前动画帧的前景纹理及混合标记。
func (s *PlayScene) frontImageData(info *mapformat.CellInfo) (mapTexture, bool, *wil.File, int) {
	if info.FrontLib < 0 {
		return mapTexture{}, false, nil, 0
	}
	area := int(info.FrontArea)
	loader := s.getObjectsLoader(area)
	if loader == nil {
		return mapTexture{}, false, nil, 0
	}

	idx := mapFrontFrame(info, s.animCounter)
	isBlend := info.FrontAniFrame&0x80 != 0
	return readMapTexture(s.objectsCaches[area], loader, idx), isBlend, loader, idx
}

// mapFrontFrame 计算当前地图动画与门状态对应的资源索引。
func mapFrontFrame(info *mapformat.CellInfo, animCounter int) int {
	idx := info.FrontImage
	ani := int(info.FrontAniFrame & 0x7F)
	if ani > 0 {
		// Delphi 原样使用 btAniTick（可为 0）：
		// fridx + (AniCount mod (ani + ani*anitick)) div (1+anitick)
		// （PlayScn.pas:1082）。钳制 tick≥1 会改变 tick=0 地图的动画序列。
		tick := int(info.FrontAniTick)
		cycleLen := ani + ani*tick
		if cycleLen > 0 {
			frame := (animCounter % cycleLen) / (1 + tick)
			idx += frame
		}
	}

	if info.FrontDoorOffset&0x80 != 0 {
		if info.FrontDoorIndex&0x7F != 0 {
			idx += int(info.FrontDoorOffset & 0x7F)
		}
	}

	return idx
}

// drawFrontSmall 只绘制 48×32（单格）前景物件。这些是地面装饰，
// 必须始终渲染在所有角色后面（PlayScn.pas:1064-1108）。
func (s *PlayScene) drawFrontSmall(info *mapformat.CellInfo, x, y int, view mapViewport, proj [16]float32) {
	// 单格物件的绘制范围与格子相同，可在读图前裁剪。
	wx, wy := float32(x*engine.TileWidth), float32(y*engine.TileHeight)
	if info.FrontAniFrame&0x80 != 0 || !view.intersects(wx, wy, mapTexture{width: engine.TileWidth, height: engine.TileHeight}) {
		return
	}
	tex, _, loader, idx := s.frontImageData(info)
	if tex.width != engine.TileWidth || tex.height != engine.TileHeight {
		return
	}
	tex = s.uploadMapTexture(s.objectsCaches[int(info.FrontArea)], loader, idx, tex)
	if tex.id == 0 {
		return
	}
	s.gl.DrawQuad(tex.id, wx, wy, float32(tex.width), float32(tex.height), proj)
}

// drawFrontLarge 绘制非 48×32 的前景物件（高楼、树木等）以及
// alpha 混合物件。它们与角色一起参与逐行 Y 排序
// （PlayScn.pas:1124-1178）。
func (s *PlayScene) drawFrontLarge(info *mapformat.CellInfo, x, y int, view mapViewport, proj [16]float32) {
	wx := float32(x * engine.TileWidth)
	bottom := float32((y + 1) * engine.TileHeight)
	// 普通前景从格子左边向右、从格子底边向上画。混合物件要读热点后再裁剪。
	if info.FrontAniFrame&0x80 == 0 && (wx >= view.right || bottom <= view.top) {
		return
	}
	tex, isBlend, loader, idx := s.frontImageData(info)
	if tex.width == 0 {
		return
	}
	if !isBlend && tex.width == 48 && tex.height == 32 {
		return
	}
	wx, wy := largeFrontPosition(wx, float32(y*engine.TileHeight), tex, isBlend)
	if !view.intersects(wx, wy, tex) {
		return
	}
	tex = s.uploadMapTexture(s.objectsCaches[int(info.FrontArea)], loader, idx, tex)
	if tex.id == 0 {
		return
	}
	if isBlend {
		gl.BlendFunc(gl.SRC_ALPHA, gl.ONE)
	}
	s.gl.DrawQuad(tex.id, wx, wy, float32(tex.width), float32(tex.height), proj)
	if isBlend {
		gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
	}
}

// largeFrontPosition 统一地图预加载和绘制的大型前景图像坐标。
func largeFrontPosition(wx, wy float32, tex mapTexture, blend bool) (float32, float32) {
	if blend {
		return wx + float32(tex.hotX) - 2, wy + float32(tex.hotY) - 68
	}
	return wx, wy + engine.TileHeight - float32(tex.height)
}

func (s *PlayScene) getTilesLoader(area int) (*wil.File, map[int]mapTexture) {
	if s.tilesCaches == nil {
		s.tilesCaches = make(map[int]map[int]mapTexture)
	}
	cache := s.tilesCaches[area]
	if cache == nil {
		if area == 0 && s.texCache != nil {
			cache = s.texCache
		} else {
			cache = make(map[int]mapTexture)
		}
		s.tilesCaches[area] = cache
	}
	return s.resources.GetTilesFile(area), cache
}

func (s *PlayScene) getSmTilesLoader(area int) (*wil.File, map[int]mapTexture) {
	if s.smTilesCaches == nil {
		s.smTilesCaches = make(map[int]map[int]mapTexture)
	}
	cache := s.smTilesCaches[area]
	if cache == nil {
		if area == 0 && s.smTexCache != nil {
			cache = s.smTexCache
		} else {
			cache = make(map[int]mapTexture)
		}
		s.smTilesCaches[area] = cache
	}
	return s.resources.GetSmTilesFile(area), cache
}

func (s *PlayScene) getObjectsLoader(area int) *wil.File {
	// 懒初始化该 area 的纹理缓存（调用方直接以 s.objectsCaches[area]
	// 作 getTex 参数，nil map 会 panic）。
	if s.objectsCaches == nil {
		s.objectsCaches = make(map[int]map[int]mapTexture)
	}
	if s.objectsCaches[area] == nil {
		s.objectsCaches[area] = make(map[int]mapTexture)
	}
	if s.objectsLoaders == nil {
		s.objectsLoaders = make(map[int]*wil.File)
	}
	if f, ok := s.objectsLoaders[area]; ok {
		return f
	}
	if s.resources == nil {
		return nil
	}
	f := s.resources.GetObjectsFile(area)
	s.objectsLoaders[area] = f
	return f
}

// readMapTexture 只读取并缓存地图图像头中的尺寸和热点，不解码画面外的前景物件像素。
func readMapTexture(cache map[int]mapTexture, file *wil.File, idx int) mapTexture {
	if tex, ok := cache[idx]; ok {
		return tex
	}
	if file == nil || idx < 0 || idx >= file.Count {
		return mapTexture{}
	}
	var tex mapTexture
	if info, ok := file.Info(idx); ok {
		tex = mapTexture{width: info.Width, height: info.Height, hotX: info.HotX, hotY: info.HotY}
	}
	cache[idx] = tex
	return tex
}

// uploadMapTexture 在首次实际绘制时解码并上传纹理，上传后立即释放 CPU 像素。
func (s *PlayScene) uploadMapTexture(cache map[int]mapTexture, file *wil.File, idx int, tex mapTexture) mapTexture {
	if tex.id != 0 || tex.width == 0 {
		return tex
	}
	img := file.GetImage(idx)
	if img == nil || img.RGBA == nil {
		cache[idx] = mapTexture{}
		return mapTexture{}
	}
	tex.id = s.gl.UploadTexture(img.RGBA)
	cache[idx] = tex
	file.ReleasePixels(idx)
	return tex
}

// getTex 为地砖层准备纹理和绘制所需的尺寸。
func (s *PlayScene) getTex(cache map[int]mapTexture, file *wil.File, idx int) mapTexture {
	return s.uploadMapTexture(cache, file, idx, readMapTexture(cache, file, idx))
}

func clamp(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func (s *PlayScene) CanWalk(x, y int) bool {
	if s.mapData == nil {
		return false
	}
	if x < 0 || x >= s.mapData.Width || y < 0 || y >= s.mapData.Height {
		return false
	}
	info := s.mapData.InfoAt(x, y)
	if info == nil {
		return false
	}
	if info.Collision {
		return false
	}
	if info.FrontDoorIndex&0x80 != 0 && info.FrontDoorOffset&0x80 == 0 {
		return false
	}
	// 圣幕随地图事件同步，服务端会阻挡走路和跑动。
	for _, ev := range s.events.events {
		if ev.EType == protocol.ETHolyCurtain && ev.X == x && ev.Y == y {
			return false
		}
	}
	for _, a := range s.State.Actors.All() {
		if a.Death || a.Burrowed || a.CurrY != y {
			continue
		}
		// 沙巴克城门关闭时挡住同一行的三格，朝向 7 表示开启。
		if a.Race == 99 && a.Appearance == 900 {
			if a.Dir != 7 && absInt(a.CurrX-x) <= 1 {
				return false
			}
			continue
		}
		if a.CurrX == x {
			return false
		}
	}
	return true
}

func (s *PlayScene) tryOpenDoor(x, y int) bool {
	if s.mapData == nil || s.sendOpenDoor == nil {
		return false
	}
	door := s.mapData.GetDoor(x, y)
	if door > 0 && !s.mapData.IsDoorOpen(x, y) {
		s.sendOpenDoor(door, x, y)
		return true
	}
	return false
}

func (s *PlayScene) ServerAcceptNextAction() bool {
	now := time.Now().UnixMilli()
	if now < s.actionFailLockUntil {
		return false
	}
	if !s.ActionLock {
		return true
	}
	if now-s.ActionLockTime > 10000 {
		s.ActionLock = false
		return true
	}
	return false
}

func (s *PlayScene) OnChar(char rune) {
	if s.showWorldMap {
		return
	}
	if s.ui.RouteChar(char) {
		return
	}
	// 聊天前缀（ClMain:1765-1783）：@ ! / 打开聊天并预设前缀。
	// '/' 有最近私聊对象时预填 "/名字 "（ClMain:1772-1777）。
	if !s.chatMode && (char == '@' || char == '!' || char == '/') {
		s.chatMode = true
		if char == '/' {
			s.chatInput = s.slashPrefill()
		} else {
			s.chatInput = string(char)
		}
		return
	}
	// 聊天输入接受任何可打印字符，包括中文（游戏为中文环境）；
	// 排除 127（DEL）。最大长度 70（PlayScn.pas:273）。
	if s.chatMode && char >= 32 && char != 127 {
		if utf8.RuneCountInString(s.chatInput) < 70 {
			s.chatInput += string(char)
		}
	}
}

func (s *PlayScene) OnKey(key int, action int) {
	// 修饰键跟踪需要 release 事件, 必须放在下面的 release 过滤之前
	// (否则 Ctrl/Alt/Shift 的 release 被丢, ctrlDown/altDown 永久卡 true)。
	// 按住修饰键时 GLFW 会产生 repeat(action=2), 不能当成释放。
	// 跟踪 Ctrl 键用于加点面板 ×10 加速。
	if key == 341 || key == 345 {
		s.ctrlDown = action != 0
		return
	}
	// 跟踪 Shift/Alt 键（Delphi 输入判定依赖）
	if key == 340 || key == 344 { // Left/Right Shift
		s.shiftDown = action != 0
		return
	}
	if key == 342 || key == 346 { // Left/Right Alt
		s.altDown = action != 0
		return
	}
	// Delphi VCL OnKeyDown 只收 press + OS 自动重复, 不收 release。
	// release 漏进 UI 会让 EditBox 退格一次删两字符、对话框 Enter
	// press+release 双触发 (丢金币等网络动作发两次)。
	if action == 0 || (key == combatAssistKey && action != 1) {
		return
	}
	// Esc 先取消模态操作，再一次关闭大地图和所有游戏面板。
	if key == keyEscape {
		if action != 1 {
			return
		}
		st := s.State
		opened := s.ui.Modal != nil || s.showWorldMap || s.showInspect || st.ShowBag || st.ShowEquip ||
			st.ShowGroupDlg || st.ShowPlusAbil || st.ShowFriend || st.ShowNpcDialog || st.ShowGuild || st.ShowShop || st.InDeal
		if modal := s.ui.Modal; modal != nil {
			s.ui.RouteKeyDown(key)
			if s.ui.Modal == modal {
				s.ui.CloseModal(modal)
			}
		}
		s.showWorldMap, s.showInspect = false, false
		st.ShowBag, st.ShowEquip, st.ShowGroupDlg, st.ShowPlusAbil = false, false, false, false
		st.ShowFriend, st.ShowNpcDialog, st.ShowGuild, st.ShowShop = false, false, false, false
		if st.InDeal {
			s.cancelDeal()
		}
		if opened {
			s.ui.ReleaseFocus()
			s.ui.ReleaseCapture()
			for _, win := range s.ui.Root.Children {
				if win.Kind == KindWindow && win != s.hudBottom {
					win.Hide()
				}
			}
		}
		if s.chatMode {
			s.chatInput = ""
			s.chatMode = false
			opened = true
		}
		if s.itemMove.Moving { // Go 扩展：Esc 取消手持物品
			s.itemMove.Cancel(s.State)
			return
		}
		if opened {
			return
		}
		s.clearSpellLock()
		s.lastHitTarget = nil
		if s.assistHunt.active {
			s.stopAssistHunt()
			return
		}
		if s.targetCret != nil || s.targetX >= 0 || s.leftHeld || s.rightHeld { // Esc 停止追击或移动
			s.leftHeld, s.rightHeld = false, false
			s.targetCret = nil
			s.targetX, s.targetY = -1, -1
			return
		}
		return
	}

	// 大地图放行腰带快捷键，沿用普通场景的按键和物品使用规则。
	beltKey := key >= '1' && key <= '6'
	if s.showWorldMap && !beltKey {
		if action == 1 && key == keyTab {
			s.showWorldMap = false
		}
		return
	}
	// UI（模态框 / 聚焦的编辑控件）优先接收按键。
	if s.ui.RouteKeyDown(key) {
		return
	}
	// 聊天退格: 接受 press+repeat (按住连删, 对齐 Delphi TEdit 手感)。
	// 其余热键必须仅 press 响应, 留在下面的 action==1 门后。
	if key == keyBackspace {
		if s.chatMode && s.chatInput != "" {
			runes := []rune(s.chatInput)
			s.chatInput = string(runes[:len(runes)-1])
		}
		return
	}

	if action == 1 {
		switch key {
		case keyR:
			if s.ctrlDown && s.sendRefreshBag != nil {
				s.sendRefreshBag()
			}
			return
		case keyEnter, keyKPEnter: // Enter（含小键盘; Delphi VK_RETURN 天然等价）
			if s.chatMode {
				if s.chatInput != "" && s.sendChat != nil {
					s.recordWhisper(s.chatInput)
					s.sendChat(s.chatInput)
				}
				s.chatInput = ""
				s.chatMode = false
			} else {
				s.enterChatMode()
			}
			return
		case 32: // 空格 — 打开聊天（ClMain:1741-1753）
			if !s.chatMode {
				s.enterChatMode()
			}
			return
		case 66: // B — 背包（ClMain:1675-1678，聊天时不响应）
			if !s.chatMode {
				s.State.ShowBag = !s.State.ShowBag
			}
			return
		case 67: // C — 状态面板第 0 页 toggle（ClMain:1668-1674）
			if !s.chatMode {
				s.State.StatePage = 0
				s.State.ShowEquip = !s.State.ShowEquip
			}
			return
		case 69: // E — 状态面板第 3 页 toggle（ClMain:1680-1685）
			if !s.chatMode {
				s.State.StatePage = 3
				s.State.ShowEquip = !s.State.ShowEquip
			}
			return
		case 71: // G（ClMain:1637-1661）
			if s.ctrlDown {
				// Ctrl+G — 与 focusActor 组队（ClMain:1638-1643）
				if s.focusActor != nil && s.focusActor.Type == ActorHuman && s.sendCreateGroup != nil {
					s.sendCreateGroup(s.focusActor.UserName)
				}
			} else if s.altDown {
				// Alt+G — 从组队移除 focusActor（ClMain:1645-1648）
				if s.focusActor != nil && s.focusActor.Type == ActorHuman && s.sendDelGroupMember != nil {
					s.sendDelGroupMember(s.focusActor.UserName)
				}
			} else if !s.chatMode {
				s.toggleGuild()
			}
			return
		case 72: // Ctrl+H — 切换攻击模式（ClMain:1517-1525）
			if s.ctrlDown {
				s.State.AttackMode = (s.State.AttackMode + 1) % 5
				if s.sendAttackMode != nil {
					s.sendAttackMode(s.State.AttackMode)
				}
				modes := []string{"和平", "组队", "行会", "全体", "PK"}
				s.AddChatMessage("[系统] 攻击模式: " + modes[s.State.AttackMode])
			}
			return
		case keyTab: // Tab — 查看当前地图全图。
			s.openWorldMap()
			return
		case 77: // M — 小地图三态切换（ClMain:1613-1628，聊天框打开时不响应）
			if !s.chatMode {
				s.toggleMinimap()
			}
			return
		case 78: // N — 属性加点，只开不 toggle（ClMain:1692-1695 → OpenAdjustAbility）
			if !s.chatMode {
				s.State.ShowPlusAbil = true
			}
			return
		case 83: // S — 组队对话框（ClMain:1663-1666，聊天时不响应）
			if !s.chatMode {
				s.State.ShowGroupDlg = !s.State.ShowGroupDlg
			}
			return
		case 86: // V — 好友对话框（ClMain:1687-1690，toggle；Go 扩展打开时拉列表）
			if !s.chatMode {
				s.toggleFriend()
			}
			return
		case 87: // W — 交易（ClMain:1629-1636，聊天时不响应）
			if !s.chatMode {
				s.tryDeal()
			}
			return
		case 90: // Z（ClMain:1564-1573）
			if s.ctrlDown {
				// Ctrl+Z — 切换显示所有地面物品名（ClMain:1564-1567，不门控）
				s.showAllItemNames = !s.showAllItemNames
				s.saveAssistSettings()
			} else if !s.chatMode {
				// Z — 拾取物品（裸 Z 聊天时不响应，ClMain:1568）
				s.pickupRequested = true
			}
			return
		case keyBackquote: // ` — 拾取物品（与 Z 一致，聊天时不响应）
			if !s.chatMode {
				s.pickupRequested = true
			}
			return
		case 65: // Ctrl+A — 休息（ClMain:1522-1526）
			if s.ctrlDown && s.sendChat != nil {
				s.sendChat("@Rest")
			}
			return
		case 88: // Alt+X — 登出（ClMain:1575-1593）
			if s.ctrlDown && s.altDown {
				s.toggleAssistHunt()
				return
			}
			if s.altDown {
				s.tryLogout()
			}
			return
		case 81: // Alt+Q — 退出游戏（ClMain:1594-1612）
			if s.altDown {
				s.tryExit()
			}
			return
		case 80: // Ctrl+P — 切换自动捡物（Delphi g_boAutoPuckUpItem；
			// 原版在 ShowItem 配置对话框，Go 闭环以快捷键替代）。
			if s.ctrlDown {
				s.autoPickup = !s.autoPickup
				s.saveAssistSettings()
				state := "关闭"
				if s.autoPickup {
					state = "开启"
				}
				s.AddChatMessage("[系统] 自动捡物: " + state)
			}
			return
		case 265: // 上箭头 — 聊天向上翻一行（ClMain:1699-1706）
			s.scrollChat(-1)
			return
		case 264: // 下箭头 — 聊天向下翻一行（ClMain:1707-1714）
			s.scrollChat(1)
			return
		case 266: // PageUp — 聊天向上翻页（ClMain:1715-1718）
			s.scrollChat(-ViewChatLine)
			return
		case 267: // PageDown — 聊天向下翻页（ClMain:1719-1722）
			s.scrollChat(ViewChatLine)
			return
		case 298: // F9 — 背包（ClMain:1488-1494）
			s.State.ShowBag = !s.State.ShowBag
			return
		case 299: // F10 — 状态面板第 0 页 toggle（ClMain:1491-1494）
			s.State.StatePage = 0
			s.State.ShowEquip = !s.State.ShowEquip
			return
		case 300: // F11 — 状态面板第 3 页 toggle（ClMain:1495-1498）
			s.State.StatePage = 3
			s.State.ShowEquip = !s.State.ShowEquip
			return
		case combatAssistKey:
			s.openCombatAssist()
			return
		}

		// F1..F8 释放绑定在该键上的魔法，提交鼠标位置供服务端选取施法目标。
		// Ctrl+F1..F8 为第二套键位，映射键符 'E'..'L'（ClMain.pas:1477-1487）。
		// Delphi KeyPreview 使聊天输入时 F 键依然生效，此处不门控。
		if key >= 290 && key <= 297 {
			now := time.Now().UnixMilli()
			interval := int64(protocol.SpellIntervalMillis)
			// 装备可能附带其他职业技能，按最快可用间隔发送，由服务端按技能判定。
			if s.State.magicInterval > 0 && s.State.taoistInterval > 0 {
				interval = min(s.State.magicInterval, s.State.taoistInterval)
				if s.State.Job == 0 {
					interval = min(interval, protocol.SpellIntervalMillis)
				}
			}
			if now-s.lastSpellTick >= interval {
				k := byte('1' + (key - 290))
				if s.ctrlDown {
					k = byte('E' + (key - 290))
				}
				for i := range s.State.Magics {
					if s.State.Magics[i].Key != k {
						continue
					}
					magID := int(s.State.Magics[i].MagID)
					if s.sendSpell != nil && s.cam != nil {
						wx, wy := s.cam.ScreenToWorld(s.mouseX, s.mouseY)
						tx, ty := s.cam.WorldToTile(wx, wy)
						// 火墙只取鼠标所在格，保留其他技能已锁定的目标。
						if magID == 22 {
							s.sendSpell(magID, tx, ty, 0)
							s.lastSpellTick = now
							return
						}
						var target *Actor
						if s.mouseY < MapSurfaceH && !s.ui.blocksWorldClick(int(s.mouseX), int(s.mouseY)) {
							if a := s.findTargetActor(wx, wy, true); a != nil && !a.Burrowed {
								if a.Type == ActorMonster || a.Type == ActorHuman {
									target = a
								}
							}
						}
						s.castHotkeySpell(magID, tx, ty, target)
						s.lastSpellTick = now
					}
					break
				}
			}
			return
		}

		// 数字 1-6 使用腰带物品。Delphi EatItem 仅接受 StdMode<=3
		//（药品类，ClMain.pas:1950）。
		if !s.chatMode && beltKey {
			s.useBeltSlot(key - '1')
			return
		}
	}
}

// checkNpcWalkAway 走离打开对话处 ≥8 格时自动关闭 NPC 对话/商店
// （ClMain.pas:1447-1452，g_nMDlgX/g_nMDlgY）。
func (s *PlayScene) checkNpcWalkAway() {
	if s.npcDlgX < 0 {
		return
	}
	if !(s.State.ShowNpcDialog || s.State.ShowShop) {
		s.npcDlgX, s.npcDlgY = -1, -1
		return
	}
	my := s.State.MySelf
	if my == nil {
		return
	}
	if absInt(my.CurrX-s.npcDlgX) >= 8 || absInt(my.CurrY-s.npcDlgY) >= 8 {
		s.State.ShowNpcDialog = false
		s.State.ShowShop = false
		s.npcDlgX, s.npcDlgY = -1, -1
	}
}

// enterChatMode 打开聊天输入。行会聊天模式时预填 "!~"
// （ClMain.pas:1741-1753，BoGuildChat 分支）。
func (s *PlayScene) enterChatMode() {
	s.chatMode = true
	if s.guildChatMode {
		s.chatInput = "!~"
	}
}

// slashPrefill '/' 进入聊天时的预填：有最近私聊对象（≥2 字符）则
// "/名字 "，否则仅 "/"（ClMain.pas:1772-1777）。
func (s *PlayScene) slashPrefill() string {
	if utf8.RuneCountInString(s.whisperName) >= 2 {
		return "/" + s.whisperName + " "
	}
	return "/"
}

// recordWhisper 发送 "/名字 ..." 私聊时记录对象
// （SendSay 尾部 GetValidStr3，ClMain.pas:3001-3004）。
func (s *PlayScene) recordWhisper(text string) {
	if len(text) < 2 || text[0] != '/' {
		return
	}
	name := text[1:]
	if i := strings.IndexByte(name, ' '); i >= 0 {
		name = name[:i]
	}
	if name != "" {
		s.whisperName = name
	}
}

// scrollChat 按 delta 行滚动聊天板，限制在缓冲区内
// （ClMain:1699-1722）。
func (s *PlayScene) scrollChat(delta int) {
	s.chatScroll += delta
	max := len(s.chatMessages) - ViewChatLine
	if max < 0 {
		max = 0
	}
	if s.chatScroll < 0 {
		s.chatScroll = 0
	}
	if s.chatScroll > max {
		s.chatScroll = max
	}
}

func dirOffset(dir int) (dx, dy int) {
	switch dir {
	case 0:
		return 0, -1
	case 1:
		return 1, -1
	case 2:
		return 1, 0
	case 3:
		return 1, 1
	case 4:
		return 0, 1
	case 5:
		return -1, 1
	case 6:
		return -1, 0
	case 7:
		return -1, -1
	}
	return 0, 0
}

func (s *PlayScene) OnMouseMove(x, y float64) {
	if s.showWorldMap {
		return
	}
	s.mouseX, s.mouseY = x, y
	// Delphi ClMain.pas:2083：控件消费移动时提示归控件自己的 MouseMove
	// 管理；但消费控件若不提供提示（如底板背景），离开提示控件后须清除
	// 残留提示——用户可见的"悬停提示不消失"即此路径缺失。
	if s.ui.RouteMouseMove(int(x), int(y)) {
		if !s.ui.HoverProvidesHint(int(x), int(y)) {
			s.tooltip.Clear()
		}
		return
	}

	// 悬停和点击使用同一个角色精灵热区。
	s.focusActor = nil
	s.hoverItemName = ""
	if y >= MapSurfaceH || s.cam == nil || s.State.MySelf == nil {
		s.tooltip.Clear()
		return
	}
	wx, wy := s.cam.ScreenToWorld(x, y)
	tx, ty := s.cam.WorldToTile(wx, wy)

	// 地面物品悬停提示：像素级命中检测（Delphi PlayScn.pas:1840-1870
	// s.Pixels[dx,dy]<>0；ClMain.pas:2098-2107），同格多物品名以 '\' 聚合。
	hoverItem := ""
	s.focusItemID = 0
	var hoverLoot uint16
	var hoverNames []string
	for _, gi := range s.sortedGroundItems() {
		if gi.X != tx || gi.Y != ty || !s.groundItemVisible(gi) {
			continue
		}
		if s.groundItemPixelHit(gi, wx, wy) {
			hoverNames = append(hoverNames, gi.Name)
			if s.focusItemID == 0 {
				s.focusItemID = gi.ID
				hoverLoot = gi.LootBonus
			}
		}
	}
	if len(hoverNames) > 0 {
		hoverItem = strings.Join(hoverNames, "\\")
		// 多件叠放时提示框共用一种颜色，统一使用普通字色。
		color := [4]float32{1, 1, 1, 1}
		if len(hoverNames) == 1 {
			color = s.groundItemNameColor(hoverItem, hoverLoot)
		}
		s.tooltip.Show(int(x), int(y), hoverItem, color, true)
	} else {
		// 空白区移动清除残留提示（含之前由 UI 按钮显示的提示，
		// Delphi ClMain.pas:2107）。
		s.tooltip.Clear()
	}
	s.hoverItemName = hoverItem

	s.focusActor = s.findTargetActor(wx, wy, true)
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func (s *PlayScene) OnMouse(x, y float64, button int, action int, mods int) {
	if s.showWorldMap {
		return
	}
	s.mouseX, s.mouseY = x, y
	ix, iy := int(x), int(y)

	if action == 0 { // 松开（ClMain:2384-2389）
		switch button {
		case 0:
			s.ui.RouteMouseUp(ix, iy, button)
			s.leftHeld = false
		case 1:
			// 右键按下未交给界面，因此抬起也不能触发界面按钮。
			s.rightHeld = false
		}
		return
	}

	if action != 1 {
		return
	}
	if s.assistHunt.active && (button == 0 || button == 1) &&
		y < MapSurfaceH && !s.ui.blocksWorldClick(ix, iy) {
		s.stopAssistHunt()
	}

	const (
		modShift = 0x0001
		modCtrl  = 0x0002
		modAlt   = 0x0004
	)

	// 右键（ClMain.pas:2200-2229）：Ctrl+右键 = 查看，否则移动。
	if button == 1 {
		if s.ui.blocksWorldClick(ix, iy) {
			// 允许在面板内放回手持物品，模态对话框仍独占输入。
			if s.ui.Modal == nil && s.itemMove.Moving {
				s.itemMove.Cancel(s.State)
			}
			return
		}
		if s.itemMove.Moving {
			s.itemMove.Cancel(s.State)
			return
		}
		if mods&modCtrl != 0 {
			s.tryInspect(x, y)
			return
		}
		// 无修饰键右键：循环重叠选择（ClMain:2201）
		if mods == 0 {
			s.dupSelection++
		}
		if y >= MapSurfaceH {
			return
		}
		if s.State.MySelf == nil || s.sendMove == nil || s.State.MySelf.Death {
			return
		}
		if s.cam == nil || s.mapData == nil {
			return
		}
		wx, wy := s.cam.ScreenToWorld(x, y)
		tx, ty := s.cam.WorldToTile(wx, wy)
		log.Logf(log.LevelDebug, "Mouse", "play right-click world=(%.1f,%.1f) tile=(%d,%d)", wx, wy, tx, ty)
		s.mouseDownTick = time.Now().UnixMilli()
		s.leftHeld, s.rightHeld = false, true
		s.stopLockedMelee()
		s.targetCret = nil
		s.autoDig = false
		s.targetX, s.targetY, s.targetRun = tx, ty, true
		s.stepMouseTarget()
		return
	}

	// 左键按下：双击合成（Delphi WM_LBUTTONDBLCLK）。
	dbl := false
	if button == 0 {
		now := time.Now().UnixMilli()
		if now-s.lastPressTick < 400 && absF(x-s.lastPressX) < 4 && absF(y-s.lastPressY) < 4 {
			dbl = true
			s.lastPressTick = 0
		} else {
			s.lastPressTick = now
			s.lastPressX, s.lastPressY = x, y
		}
	}
	if dbl && s.ui.blocksWorldClick(ix, iy) {
		s.ui.RouteDblClick(ix, iy)
		return
	}
	if s.ui.RouteMouseDown(ix, iy, button) {
		return
	}
	if y >= MapSurfaceH {
		return
	}
	if s.State.MySelf == nil || s.sendMove == nil {
		return
	}
	if s.State.MySelf.Death {
		return
	}
	// 左键（ClMain.pas:2246-2355）：完整决策树。
	if button == 0 {
		if s.cam == nil || s.mapData == nil {
			return
		}
		wx, wy := s.cam.ScreenToWorld(x, y)
		tx, ty := s.cam.WorldToTile(wx, wy)
		log.Logf(log.LevelDebug, "Mouse", "play left-click world=(%.1f,%.1f) tile=(%d,%d)", wx, wy, tx, ty)

		my := s.State.MySelf
		now := time.Now().UnixMilli()
		s.mouseDownTick = now
		s.leftHeld, s.rightHeld = false, false
		s.stopLockedMelee()
		s.targetCret = nil
		s.autoDig = false
		s.targetX, s.targetY = -1, -1

		// 1. 鹤嘴锄挖矿（ClMain:2252-2267）
		if w := s.State.UseItems[1]; w != nil && !my.OnHorse {
			if def := s.State.ItemDefs[int(w.WIndex)]; def != nil && def.Shape == 19 {
				target := s.findTargetActor(wx, wy, true)
				if target == nil {
					tdir := dirToward(my.CurrX, my.CurrY, tx, ty)
					fdx, fdy := dirOffset(tdir)
					nx, ny := my.CurrX+fdx, my.CurrY+fdy
					if !s.CanWalk(nx, ny) || mods&modShift != 0 {
						if my.IsIdle() && s.ServerAcceptNextAction() && s.canNextHit() {
							s.lastHitTick = now
							if s.sendAttack != nil {
								s.sendAttack(protocol.CMHit+1, tdir)
							}
						}
						s.autoDig = true
						return
					}
				}
			}
		}

		// 2. Alt+左键 → 屠宰（ClMain:2269-2283）
		if mods&modAlt != 0 && !my.OnHorse {
			tdir := dirToward(my.CurrX, my.CurrY, tx, ty)
			if my.IsIdle() && s.ServerAcceptNextAction() {
				var corpse *Actor
				for _, a := range s.State.Actors.All() {
					if a.Death && a.Type == ActorMonster && a.Race != 0 &&
						absInt(a.CurrX-tx) <= 1 && absInt(a.CurrY-ty) <= 1 {
						corpse = a
						break
					}
				}
				if corpse != nil && s.sendButch != nil {
					s.sendButch(corpse.RecogID)
				}
				my.UpdateMsg(protocol.CMSitdown, my.CurrX, my.CurrY, tdir, 0, 0, 0)
				s.sendMove(protocol.CMSitdown, tdir)
			}
			return
		}

		// 3. 查找目标 Actor（ClMain:2248, liveonly=TRUE）
		target := s.findTargetActor(wx, wy, true)

		if target != nil || mods&modShift != 0 {
			if target != nil {
				// 移动后可立即发起对话，同一 NPC 的连续点击间隔至少 300 毫秒。
				if target.Type == ActorNPC || target.Race == 50 {
					if s.sendNpcClick != nil && (target.RecogID != s.lastNpcClickID || now-s.lastNpcClickTick >= 300) {
						s.lastNpcClickID = target.RecogID
						s.lastNpcClickTick = now
						s.sendNpcClick(int(target.RecogID))
					}
					return
				}

				if !target.Death && !my.OnHorse {
					s.targetCret = target
					s.clearSpellLock()
					s.lastHitTarget = nil
					if s.shouldAttack(target) {
						s.attackTarget(target)
					}
				}
				return
			}

			// Shift+无目标 → 空砍（ClMain.pas:2316-2334）
			if my.OnHorse {
				return
			}
			tdir := dirToward(my.CurrX, my.CurrY, tx, ty)
			if my.IsIdle() && s.ServerAcceptNextAction() && s.canNextHit() {
				s.lastHitTick = now
				hitMsg := s.swingHitType(tdir)
				if s.sendAttack != nil {
					s.sendAttack(hitMsg, tdir)
				}
			}
			return
		}

		// 4. 无目标无 Shift：拾取或移动（ClMain:2336-2353）
		if tx == my.CurrX && ty == my.CurrY {
			// 点击自己格子 → 停止移动并拾取。
			s.pickupRequested = true
			return
		}

		s.leftHeld = true
		s.targetX, s.targetY, s.targetRun = tx, ty, mods&modCtrl != 0
		s.stepMouseTarget()
	}
}

// findTargetActor 查找点击命中的目标 Actor（PlayScn.pas:1755-1818）。
// wx, wy 为点击处的世界坐标；liveOnly=true 时仅返回存活 Actor（左键用）。
// dupSelection 用于重叠 Actor 时循环选择。
//
// 两段式（Delphi GetCharacter + GetAttackFocusCharacter）：先做像素级
// CheckSelect（点中透明像素不命中），整轮无命中再回退 CharWidth×CharHeight
// 包围盒（PlayScn.pas:1798-1812）。
func (s *PlayScene) findTargetActor(wx, wy float64, liveOnly bool) *Actor {
	my := s.State.MySelf
	// SortedByY 按 Ry 升序（渲染由后往前）；命中检测反序遍历，
	// 让绘制在最上层（Y 最大）的 Actor 优先被选中。
	actors := s.State.Actors.SortedByY()
	tx := int(math.Floor(wx / engine.TileWidth))
	ty := int(math.Floor(wy / engine.TileHeight))

	// 像素级 pass：Delphi 仅考虑 CurrY ∈ [ccy-1, ccy+8] 的角色（精灵自立足
	// 格向上延伸，最高约 8 格，PlayScn.pas:1762），横向同样按 ±8 格预裁剪，
	// 避免对远离鼠标的角色取图做像素检测。
	var pixelHits []*Actor
	for _, a := range slices.Backward(actors) {
		if my != nil && a.RecogID == my.RecogID {
			continue
		}
		if liveOnly && a.Death {
			continue
		}
		if a.CurrY < ty-1 || a.CurrY > ty+8 || absInt(a.CurrX-tx) > 8 {
			continue
		}
		if s.actorPixelHit(a, wx, wy) {
			pixelHits = append(pixelHits, a)
		}
	}
	if len(pixelHits) > 0 {
		return pixelHits[s.dupSelection%len(pixelHits)]
	}

	// 包围盒回退 pass。
	var candidates []*Actor
	for _, a := range slices.Backward(actors) {
		if my != nil && a.RecogID == my.RecogID {
			continue
		}
		if liveOnly && a.Death {
			continue
		}
		if a.CurrY < ty-2 || a.CurrY > ty+8 || absInt(a.CurrX-tx) > 8 {
			continue
		}
		if s.actorHitTest(a, wx, wy) {
			candidates = append(candidates, a)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	return candidates[s.dupSelection%len(candidates)]
}

// actorPixelHit 像素级命中（Delphi CheckSelect，Actor.pas:1947-1961）：
// 目标像素及其上下左右 4 邻域均非透明才算命中，缩放边界与绘制共用。
func (s *PlayScene) actorPixelHit(a *Actor, wx, wy float64) bool {
	img := a.GetBodyImage(s.resources)
	if img == nil || img.RGBA == nil {
		return false
	}
	worldX := float64(a.Rx*engine.TileWidth) + a.ShiftX
	worldY := float64(a.Ry*engine.TileHeight) + a.ShiftY
	left, top, _, _ := a.spriteBounds(float64(img.HotX), float64(img.HotY), float64(img.Width), float64(img.Height))
	spriteScale := a.spriteScale()
	px := int(math.Floor((wx - worldX - left) / spriteScale))
	py := int(math.Floor((wy - worldY - top) / spriteScale))
	opaque := func(x, y int) bool {
		if x < 0 || x >= img.Width || y < 0 || y >= img.Height {
			return false
		}
		return img.RGBA.Pix[y*img.RGBA.Stride+x*4+3] > 0
	}
	return opaque(px, py) &&
		opaque(px-1, py) && opaque(px+1, py) &&
		opaque(px, py-1) && opaque(px, py+1)
}

// actorHitTest 判断世界坐标 (wx, wy) 是否落在 Actor 精灵的包围盒内。
// 包围盒由当前帧 body 图的宽高与热点推算，大精灵按 Delphi 规则裁去透明边距。
func (s *PlayScene) actorHitTest(a *Actor, wx, wy float64) bool {
	worldX := float64(a.Rx*engine.TileWidth) + a.ShiftX
	worldY := float64(a.Ry*engine.TileHeight) + a.ShiftY

	var w, h, hotX, hotY float64
	if img := a.GetBodyImage(s.resources); img != nil {
		w = float64(img.Width)
		h = float64(img.Height)
		hotX = float64(img.HotX)
		hotY = float64(img.HotY)
	} else {
		// 取图失败时的兜底盒子（约一格宽、成人身高，居中落在格心）。
		w, h = engine.TileWidth, 70
		hotX, hotY = 0, float64(engine.TileHeight)/2-h
	}

	left, top, w, h := a.spriteBounds(hotX, hotY, w, h)
	left += worldX
	top += worldY
	right := left + w
	bottom := top + h

	// Delphi PlayScn.pas:1803-1806：超出 40×70 的原始精灵裁去居中边距，
	// 避免点中大片透明区域。
	spriteScale := a.spriteScale()
	centx := max(0, (w-40*spriteScale)/2)
	centy := max(0, (h-70*spriteScale)/2)

	return wx >= left+centx && wx <= right-centx && wy >= top+centy && wy <= bottom-centy
}

// shouldAttack 判断普通锁定和 Shift 强制攻击的目标资格（ClMain.pas:2303-2312、2419-2426）。
func (s *PlayScene) shouldAttack(a *Actor) bool {
	if a.Type == ActorNPC || a.Race == protocol.RCMerchant {
		return false
	}
	return (s.shiftDown && !s.chatMode) || a.NameColor == 249 ||
		(a.Race != 0 && a.Race != protocol.RCGuard && !strings.Contains(a.UserName, "("))
}

// stopLockedMelee 取消服务端的连续出刀。
func (s *PlayScene) stopLockedMelee() {
	if s.lockedMeleeTarget != 0 {
		s.sendLockedAttack(protocol.CMHit, 0, protocol.CancelLockedMelee)
		s.lockedMeleeTarget = 0
	}
}

// attackTarget 在攻击间隔和挥刀动画结束后，向锁定目标发起一次攻击。
func (s *PlayScene) attackTarget(a *Actor) {
	my := s.State.MySelf
	if s.sendLockedAttack == nil || !s.inMeleeRange(a) ||
		!my.IsIdle() || !s.ServerAcceptNextAction() || !s.canNextHit() {
		return
	}
	now := time.Now().UnixMilli()
	dir := dirToward(my.CurrX, my.CurrY, a.CurrX, a.CurrY)
	if s.gapThrust && !(s.assistOptions.CloseFire && s.canFireHit) && s.canLongHit && s.State.Job == 0 && s.sendMove != nil &&
		s.State.UseItems[protocol.UWeapon] != nil && a.Type == ActorMonster &&
		max(absInt(my.CurrX-a.CurrX), absInt(my.CurrY-a.CurrY)) == 1 {
		dx, dy := dirOffset(dir)
		x, y := my.CurrX-dx, my.CurrY-dy
		if (!s.assistHunt.active || huntContains(image.Pt(x, y), s.assistHunt.center, s.assistOptions.HuntRadius)) && s.CanWalk(x, y) {
			s.stopLockedMelee()
			s.tryMoveStep(x, y, false)
			return
		}
	}
	hitMsg := s.attackHitTypeForRange(dir, max(absInt(my.CurrX-a.CurrX), absInt(my.CurrY-a.CurrY)) <= 1)
	if s.sendLockedAttack(hitMsg, dir, a.RecogID) {
		s.lockedMeleeTarget = a.RecogID
		s.lastHitTick = now
		my.LockEndFrame = false
		my.ReadyAction(ActorMsg{Ident: hitMsg, X: my.CurrX, Y: my.CurrY, Dir: dir, MoveStart: now})
	}
}

// inMeleeRange 判断目标是否在一格近战范围或刺杀剑术的两格直线上。
func (s *PlayScene) inMeleeRange(a *Actor) bool {
	my := s.State.MySelf
	dx, dy := absInt(my.CurrX-a.CurrX), absInt(my.CurrY-a.CurrY)
	dist := max(dx, dy)
	return dist <= 1 || (s.canLongHit && s.State.UseItems[protocol.UWeapon] != nil &&
		!(s.assistOptions.CloseFire && s.canFireHit) &&
		dist == 2 && (dx == 0 || dy == 0 || dx == dy))
}

// attackHitType 命中目标时的特殊攻击优先级链（ClMain.pas:2139-2161）。
// 基础 = StdMode=6 武器 → CM_HEAVYHIT，否则 CM_HIT；链上命中则覆盖。
func (s *PlayScene) attackHitType(dir int) int {
	return s.attackHitTypeForRange(dir, true)
}

// attackHitTypeForRange 保留近身烈火直到锁定目标进入一格范围。
func (s *PlayScene) attackHitTypeForRange(dir int, adjacent bool) int {
	// 烈火蓄力时已扣除魔法值，出刀只检查蓄力标记和武器。
	if s.canFireHit && (!s.assistOptions.CloseFire || adjacent) && s.State.UseItems[protocol.UWeapon] != nil {
		return protocol.CMFireHit
	}
	// 攻杀剑术（一次性）
	if s.canPowerHit {
		s.canPowerHit = false
		return protocol.CMPowerHit
	}
	// 双龙斩（一次性，MP≥10）
	if s.canTwnHit && s.State.MP >= 10 {
		s.canTwnHit = false
		return protocol.CMTwinHit
	}
	// 智能半月仅在剑气能扫到额外怪物时选择半月。
	if s.canWideHit && s.State.MP >= 3 && (!s.smartWideHit || s.smartWideHitInRange(dir)) {
		return protocol.CMWideHit
	}
	// 十字斩（MP≥6，目标分支无范围检查）
	if s.canCrsHit && s.State.MP >= 6 {
		return protocol.CMCrsHit
	}
	// 学会刺杀且持武器时，普通出刀播放刺杀动画。
	if s.canLongHit && s.State.UseItems[protocol.UWeapon] != nil {
		return protocol.CMLongHit
	}
	// 基础：StdMode=6 的武器用重击
	if w := s.State.UseItems[1]; w != nil {
		if def := s.State.ItemDefs[int(w.WIndex)]; def != nil && def.StdMode == 6 {
			return protocol.CMHeavyHit
		}
	}
	return protocol.CMHit
}

// swingHitType 空砍（Shift+无目标）的选招（ClMain.pas:2321-2333）。
// 基础 = CM_HIT + Random(3)；随后按范围依次覆盖（后匹配者优先），
// 不含烈火/攻杀/双龙（这些仅目标分支可用）。
func (s *PlayScene) swingHitType(dir int) int {
	hitMsg := protocol.CMHit + rand.Intn(3)
	if s.canLongHit && s.State.UseItems[protocol.UWeapon] != nil {
		hitMsg = protocol.CMLongHit
	}
	if s.canWideHit && s.State.MP >= 3 &&
		((s.smartWideHit && s.smartWideHitInRange(dir)) || (!s.smartWideHit && s.targetInFrontSideRange(dir))) {
		hitMsg = protocol.CMWideHit
	}
	if s.canCrsHit && s.State.MP >= 6 && s.targetInFrontSideRange(dir) {
		hitMsg = protocol.CMCrsHit
	}
	return hitMsg
}

// findActorAtTile 返回指定格上的存活 Actor（Delphi FindActorXY，
// PlayScn.pas:2001-2013）。
func (s *PlayScene) findActorAtTile(x, y int) *Actor {
	for _, a := range s.State.Actors.All() {
		if a.CurrX == x && a.CurrY == y && !a.Death {
			return a
		}
	}
	return nil
}

// targetInFrontSideRange 半月弯刀/十字斩范围（Delphi 两函数实现相同，
// ClMain.pas:2018-2075）：正前 1 格与相邻三方向（dir+1/dir+2/dir-1）之一
// 各需一个存活目标。
func (s *PlayScene) targetInFrontSideRange(dir int) bool {
	my := s.State.MySelf
	dx, dy := dirOffset(dir)
	if s.findActorAtTile(my.CurrX+dx, my.CurrY+dy) == nil {
		return false
	}
	for _, off := range []int{1, 2, 7} {
		mdx, mdy := dirOffset((dir + off) % 8)
		if s.findActorAtTile(my.CurrX+mdx, my.CurrY+mdy) != nil {
			return true
		}
	}
	return false
}

// canNextHit 攻击速度限制（ClMain.pas:3414-3431）。
func (s *PlayScene) canNextHit() bool {
	now := time.Now().UnixMilli()
	// LevelFast = min(370, Level*14); LevelFast = min(800, LevelFast + m_nHitSpeed*60)。
	// m_nHitSpeed 为装备攻速修正（可正可负），非命中率 Hit。
	levelFast := min(s.State.Level*14, 370)
	levelFast = min(levelFast+s.State.HitSpeed*60, 800)
	nextHitTime := max(int64(1400-levelFast), int64(0))
	// Delphi g_boAttackSlow：HandWeight > MaxHandWeight 时触发
	// （Actor.pas:2642-2644），+1500ms（而非背包超重 ×2）。
	if s.State.HandWeight > s.State.MaxHandWeight {
		nextHitTime += 1500
	}
	return now-s.lastHitTick >= protocol.ScaleActionInterval(nextHitTime, s.State.attackSpeed)
}

func dirToward(fromX, fromY, toX, toY int) int {
	dx := toX - fromX
	dy := toY - fromY
	if dx == 0 && dy == 0 {
		return 0
	}
	if dy < 0 {
		if dx < 0 {
			return 7
		}
		if dx > 0 {
			return 1
		}
		return 0
	}
	if dy > 0 {
		if dx < 0 {
			return 5
		}
		if dx > 0 {
			return 3
		}
		return 4
	}
	if dx < 0 {
		return 6
	}
	return 2
}

// OnScroll 将滚轮交给光标下最前方的面板。被覆盖的窗口不响应。
func (s *PlayScene) OnScroll(offX, offY float64) {
	if s.showWorldMap {
		return
	}
	if (s.ui.Modal != nil && s.ui.Modal.Visible) || s.ui.Capture != nil {
		return
	}
	x, y := int(s.mouseX), int(s.mouseY)
	var hits []*UIControl
	root := s.ui.Root
	s.ui.debugCollectHits(root, x-root.Left, y-root.Top, &hits)
	if len(hits) == 0 {
		return
	}
	panel := hits[len(hits)-1]
	for panel.Parent != nil && panel.Parent != root {
		panel = panel.Parent
	}
	switch panel {
	case s.hudGroup:
		py := y - panel.AbsY()
		if py >= groupMembersY && py < groupMembersBottom {
			_, _, lastRow := s.groupMemberRows()
			s.groupTopRow = min(max(0, min(s.groupTopRow, lastRow)-int(offY)), lastRow)
		}
	case s.hudGuild:
		py := y - panel.AbsY()
		if py >= guildBodyY && py < guildBodyBottom {
			s.scrollGuildRows(-int(offY))
		}
	case s.hudMenu:
		if offY > 0 {
			s.turnShopPage(-1)
		} else if offY < 0 {
			s.turnShopPage(1)
		}
	case s.hudBottom, root:
		// 聊天记录绘制在底栏上，也可能位于底栏贴图的透明区域。
		if x >= chatBoardX && x <= chatBoardX+474 && y >= chatBoardTop && y < chatBoardTop+chatLineH*ViewChatLine {
			s.scrollChat(-int(offY))
		}
	}
}

// 聊天板常量（Delphi DrawScrn.pas）：
// BOXWIDTH=(SCREENWIDTH div 2-214)*2=372px 入缓冲即换行（:152）；
// 缓冲区上限 200 行，超出删头（:182）。
const (
	chatBoxWidth = 372
	chatMaxLines = 200
)

func (s *PlayScene) AddChatMessage(text string) {
	// 本地消息默认色：Delphi 本地提示为白字黑底（如声音开关，
	// FState:3813-3821）。
	s.AddChatMessageColor(text, [4]float32{1, 1, 1, 1}, [4]float32{0, 0, 0, 1})
}

// AddChatMessageColor 以指定前景/背景色追加聊天消息。
func (s *PlayScene) AddChatMessageColor(text string, fg, bg [4]float32) {
	lines := s.wrapChatText(text)
	// 锚定历史视窗（Delphi ChatBoardTop 为绝对顶行索引，新消息仅在
	// 处于底部时跟随，DrawScrn.pas:186-188）：上滚状态下新增 N 行则
	// chatScroll += N，保持可见内容不动。
	if s.chatScroll > 0 {
		s.chatScroll += len(lines)
	}
	now := time.Now().UnixMilli()
	for _, ln := range lines {
		s.chatMessages = append(s.chatMessages, ChatMessage{Text: ln, Time: now, Fg: fg, Bg: bg})
	}
	if extra := len(s.chatMessages) - chatMaxLines; extra > 0 {
		s.chatMessages = s.chatMessages[extra:]
		s.chatScroll -= extra
		if s.chatScroll < 0 {
			s.chatScroll = 0
		}
	}
	if max := len(s.chatMessages) - ViewChatLine; max >= 0 && s.chatScroll > max {
		s.chatScroll = max
	}
}

// addServerChat 网络聊天消息入口：颜色由服务端 Param 下发（低字节=前景、
// 高字节=背景调色板索引，ClMain.pas:4324-4334）。频道靠前缀区分的旧逻辑
// 已废弃——原版无前缀，颜色即频道。
func (s *PlayScene) addServerChat(text string, param uint16) {
	fg := s.chatPalette(byte(param))
	bg := s.chatPalette(byte(param >> 8))
	s.AddChatMessageColor(text, fg, bg)
}

// chatPalette 调色板索引→RGBA。Delphi GetRGB ≡ Prguse MainPalette
// （ClMain.pas:392-398,996）；资源未就绪时回退白字。
func (s *PlayScene) chatPalette(idx byte) [4]float32 {
	if s.resources != nil && s.resources.Prguse != nil {
		c := s.resources.Prguse.Palette[idx]
		return [4]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, 1}
	}
	return [4]float32{1, 1, 1, 1}
}

// wrapChatText 按 372px 拆行；字体未就绪时不换行。
func (s *PlayScene) wrapChatText(text string) []string {
	if s.text == nil || s.text.MeasureText(text) <= chatBoxWidth {
		return []string{text}
	}
	var lines []string
	var cur strings.Builder
	for _, r := range text {
		cur.WriteRune(r)
		if s.text.MeasureText(cur.String()) > chatBoxWidth {
			lines = append(lines, strings.TrimSuffix(cur.String(), string(r)))
			cur.Reset()
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return lines
}

// tryLogout Alt+X / 底栏登出按钮。Delphi（ClMain:1575-1593 +
// AppLogout:1167-1185）：先把三个战斗 tick 强置 now+10001，随后检查
// GetTickCount-tick > 10000。变量为 LongWord（MShare.pas:261,265,266），
// 无符号回绕使条件恒真（注释"强制退出"即此意）——检查永远通过，
// 任何状态下都弹确认框。
func (s *PlayScene) tryLogout() {
	if s.sendLogout == nil {
		return
	}
	ShowConfirm(s, "是否回到选角界面?", []ModalResult{MrOk, MrCancel}, DlgNormal, func(mr ModalResult) {
		if mr == MrOk && s.sendLogout != nil {
			s.sendLogout()
		}
	})
}

// tryExit Alt+Q / 底栏退出按钮。Delphi（ClMain:1594-1612 +
// AppExit:1187-1195）：与登出相同的恒过判定，弹确认框后退出。
func (s *PlayScene) tryExit() {
	if s.sendExit == nil {
		return
	}
	ShowConfirm(s, "你真的要退出游戏吗?", []ModalResult{MrOk, MrCancel}, DlgNormal, func(mr ModalResult) {
		if mr == MrOk && s.sendExit != nil {
			s.sendExit()
		}
	})
}

func (s *PlayScene) RenderUI(proj [16]float32) {
	if s.text == nil {
		return
	}

	// 底栏、HP/MP 球、按钮、腰带、聊天、背包、状态面板——全部由
	// 控件树（uihud.go / uibag.go / uistate.go）通过下方 s.ui.Paint 绘制。
	s.syncStateWindow()
	s.syncMerchantWindows()
	s.syncDealWindows()
	s.syncBagWindow()
	s.syncGuildWindows()
	s.syncAbilWindows()

	// UI 控件树（DWinCtl 移植）绘制在旧版手绘面板之上；
	// 旧版面板正逐步迁移到控件树中。
	s.ui.Paint(proj)

	// 左上角绿字系统消息（Delphi DrawScreenTop，DrawScrn.pas:392-415）：
	// UI 之后、提示框之前绘制，起点 (30,40)、行距 16px、绿色+黑描边；
	// 存在左上角锁定目标血量面板时下移到面板下方避免重叠。
	sx, sy := float32(30), float32(40)
	if s.targetHUDVisible() {
		sy = float32(targetHUDTop + targetHUDHeight + 8)
	}
	for _, m := range s.sysMsgs {
		s.text.DrawTextOutline(m.Text, sx, sy, 0, 0.5, 0, 1, 0, 0, 0, 1, proj)
		sy += 16
	}

	// 先画提示面板，再画光标上的手持物品——Delphi 绘制顺序
	// （ClMain.pas: DrawHint :1079, 手持物品 :1093）。
	s.tooltip.Render(s, proj)
	s.renderHeldItem(proj)
}

// renderHeldItem 在光标中心绘制拖拽的物品并显示名称标签
// （ClMain.pas:1093-1113）。
func (s *PlayScene) renderHeldItem(proj [16]float32) {
	if !s.itemMove.Moving {
		return
	}
	var looks int
	var name string
	if s.itemMove.Index == moveIdxBagGold || s.itemMove.Index == moveIdxDealGold {
		looks = ItemImgGold
		name = "Gold"
	} else {
		looks = int(s.itemMove.Item.Looks())
		if s.itemMove.Item.Def != nil {
			name = s.itemMove.Item.Def.Name
		}
	}
	if s.resources.Items != nil && looks >= 0 && looks < s.resources.Items.Count {
		img := s.resources.Items.GetImage(looks)
		tex := s.resources.GetTexture(s.resources.Items, looks)
		if img != nil && img.RGBA != nil && tex != 0 {
			s.gl.DrawQuad(tex, float32(s.mouseX)-float32(img.Width)/2,
				float32(s.mouseY)-float32(img.Height)/2,
				float32(img.Width), float32(img.Height), proj)
		}
	}
	if name != "" && s.text != nil {
		s.text.DrawText(name, float32(s.mouseX)+9, float32(s.mouseY)+3, 1, 1, 0, 1, proj)
	}
}

func (s *PlayScene) addFloatingText(tileX, tileY int, text string, r, g, b float32) {
	s.floatingTexts = append(s.floatingTexts, FloatingText{
		Text:      text,
		X:         float32(tileX*48 + 24),
		Y:         float32(tileY * 32),
		Color:     [4]float32{r, g, b, 1.0},
		StartTime: time.Now().UnixMilli(),
	})
}

// queueChangeFace — SMChangeFace 暂存变身请求（Delphi ClMain.pas:4268-4278）：
// Recog=旧对象ID，Param|Tag<<16=新对象ID，body 携带新外观（TCharDesc）。
func (s *PlayScene) queueChangeFace(oldRecog, newRecog int32, body string) {
	s.pendingFaces = append(s.pendingFaces, pendingChangeFace{
		oldRecog: oldRecog,
		newRecog: newRecog,
		body:     body,
		start:    time.Now().UnixMilli(),
	})
}

// processPendingChangeFace — Delphi PlayScn.pas:916-923（m_nWaitForRecogId）：
// 等旧 actor 当前动作结束后应用新外观；超过 5 秒强制应用。
func (s *PlayScene) processPendingChangeFace(now int64) {
	if len(s.pendingFaces) == 0 {
		return
	}
	remaining := s.pendingFaces[:0]
	for _, pf := range s.pendingFaces {
		actor := s.State.Actors.Get(pf.oldRecog)
		if actor == nil {
			continue
		}
		if !actor.IsIdle() && now-pf.start < 5000 {
			remaining = append(remaining, pf)
			continue
		}
		// 管理器按 RecogID 索引，换 ID 需重新注册
		s.State.Actors.Remove(pf.oldRecog)
		actor.RecogID = pf.newRecog
		s.State.Actors.Add(actor)
		actor.updateFeatureFromBody(pf.body)
	}
	s.pendingFaces = remaining
}
