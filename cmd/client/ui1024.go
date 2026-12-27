package main

import (
	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/wil"
)

// 15 周年客户端 ui1.wzl 中的 1024×768 经典界面素材编号。
const (
	ui1024BarImage  = 4120 // 1024×250 底栏
	ui1024LoginBg   = 2850 // 1024×768 登录背景
	ui1024SelectBg  = 2851 // 1024×768 选角背景
	ui1024BarHeight = 250
	ui1024Scale     = float32(1.28) // 选角立绘/特效相对 800×600 布局的缩放
)

// selButtonDef 描述选角界面按钮的按下叠加贴图；常态按钮烘焙在背景图中。
type selButtonDef struct {
	wil  *wil.File // nil 表示使用 Prguse
	img  int
	x, y float32
}

type selTextPos struct {
	nameX, nameY, levelX, levelY, jobX, jobY float32
}

var (
	// ui1024 为 true 时使用 15 周年客户端 ui1.wzl 的 1024 版经典界面素材铺满逻辑视口；
	// 否则保持十周年 800×600 界面在 1024×768 逻辑视口中居中。
	ui1024 bool

	// 底栏 HUD 布局（相对 DBottom 左上角）。
	bottomBarWil *wil.File
	bottomBarImg = ImgBottomBar
	bottomBarH   = BottomBarImageH
	beltLefts    = [6]int{285, 328, 371, 414, 457, 500}
	beltTop      = 59
	beltSlotW    = 32
	beltSlotH    = 29
	stateDrawX   = [4]int{643, 682, 722, 764}
	stateDrawY   = [4]int{61, 41, 21, 11}
	botLogoutX   = 530
	botExitX     = 560
	dayIconX     = 748
	stripX       = 666
	levelTextX   = 681
	expTextX     = 704
	weightTextX  = 704
	expHintX     = 667
	chatBoardX   = ClassicLeft + 208
	chatBoardW   = 474
	chatWrapW    = 372
	chatInputW   = 386

	// 选角界面布局。
	selOX, selOY = float32(ClassicLeft), float32(ClassicTop)
	selBgWil     *wil.File // nil 表示使用 Prguse[ImgSelBg]
	selBgImg     = ImgSelBg
	// 800 模式的按钮命中矩形（相对逻辑视口绝对坐标）。
	selButtonAreas800 = []loginArea{
		{selOX + 134, selOY + 454, 76, 33},
		{selOX + 685, selOY + 454, 76, 33},
		{selOX + 385, selOY + 456, 44, 21},
		{selOX + 348, selOY + 486, 120, 20},
		{selOX + 347, selOY + 506, 120, 21},
		{selOX + 379, selOY + 547, 56, 20},
	}
	selButtonAreas = selButtonAreas800
	selButtons     = []selButtonDef{
		{nil, ImgSelSelect1, selOX + 134, selOY + 454},
		{nil, ImgSelSelect2, selOX + 685, selOY + 454},
		{nil, ImgSelStart, selOX + 385, selOY + 456},
		{nil, ImgSelNewChr, selOX + 348, selOY + 486},
		{nil, ImgSelErase, selOX + 347, selOY + 506},
		{nil, ImgSelExit, selOX + 379, selOY + 547},
	}
	selTextPositions = [2]selTextPos{
		{114, 492, 115, 523, 114, 553},
		{665, 492, 669, 523, 665, 553},
	}
	selCreateLefts   = [2]int{469, 87} // createIndex 0/1，相对界面层原点
	selErrX, selErrY = float32(250), float32(400)

	// 登录界面布局。
	loginOX, loginOY = float32(ClassicLeft), float32(ClassicTop)
	loginBgWil       *wil.File // nil 表示 ChrSel[22]
	loginBgImg       = 22
	doorBaseFrame    = 23
	doorFrameCount   = 10
	doorX, doorY     = float32(152), float32(96)
	doorScaleX       = float32(1)
	doorScaleY       = float32(1)
)

// initUILayout 根据已加载资源选择界面布局，必须在创建场景之前调用。
func initUILayout(res *engine.ResourceManager) {
	ui1024 = res != nil && res.HasUI1024()
	// 15 周年 ChrSel.wzl 的开门帧从 24 开始，共 9 帧。
	if res != nil && res.ChrSel != nil {
		if img := res.ChrSel.GetImage(23); img == nil || img.Width == 0 {
			if img2 := res.ChrSel.GetImage(24); img2 != nil && img2.Width > 0 {
				doorBaseFrame = 24
				doorFrameCount = 9
			}
		}
	}
	if !ui1024 {
		return
	}
	// 底栏：ui1.wzl[4120] 1024×250，聊天区加宽，右侧信息区右移。
	bottomBarWil = res.UI1
	bottomBarImg = ui1024BarImage
	bottomBarH = ui1024BarHeight
	beltLefts = [6]int{409, 452, 496, 539, 582, 627}
	beltTop = 56
	beltSlotW, beltSlotH = 33, 32
	stateDrawX = [4]int{864, 904, 944, 984}
	stateDrawY = [4]int{61, 41, 21, 11}
	botLogoutX, botExitX = 756, 786
	dayIconX = 969
	stripX = 889
	levelTextX = 904
	expTextX = 927
	weightTextX = 927
	expHintX = 890
	chatBoardX = 208
	chatBoardW = 612
	chatWrapW = 596
	chatInputW = 612

	// 选角：ui1.wzl[2851] 1024×768 背景 + 2852..2865 按钮按下贴图。
	selOX, selOY = 0, 0
	selBgWil = res.UI1
	selBgImg = ui1024SelectBg
	selButtonAreas = []loginArea{
		{175, 588, 102, 45}, // 左选择
		{886, 585, 102, 46}, // 右选择
		{475, 588, 88, 41},  // 开始
		{448, 637, 145, 25}, // 创建人物
		{448, 694, 145, 25}, // 删除人物
		{487, 723, 67, 24},  // 退出
	}
	selButtons = []selButtonDef{
		{res.UI1, 2854, 175, 588},
		{res.UI1, 2856, 886, 585},
		{res.UI1, 2852, 475, 588},
		{res.UI1, 2858, 448, 637},
		{res.UI1, 2862, 448, 694},
		{res.UI1, 2864, 487, 723},
	}
	// 坐标取 ui1.wzl[2851] 背景图烘焙的输入框内部（左对齐，垂直居中）：
	// 左框 名字 x150..277/y639..659、等级 x151..213/y676..696、职业 x151..262/y714..735；
	// 右框 名字 x862..989/y642..663、等级 x863..925/y680..699、职业 x863..975/y718..738。
	selTextPositions = [2]selTextPos{
		{155, 642, 155, 679, 155, 718},
		{867, 646, 867, 683, 867, 721},
	}
	selCreateLefts = [2]int{600, 111}
	selErrX, selErrY = 350, 470

	// 登录：ui1.wzl[2850] 1024×768 背景，开门帧按背景构图映射并缩放。
	loginOX, loginOY = 0, 0
	loginBgWil = res.UI1
	loginBgImg = ui1024LoginBg
	doorX, doorY = 239.5, 168
	doorScaleX, doorScaleY = 1.06, 1
}

// 界面层原点与尺寸：800 模式为居中的 800×600 区域，1024 模式铺满 1024×768。
func uiLeft() int {
	if ui1024 {
		return 0
	}
	return ClassicLeft
}

func uiTop() int {
	if ui1024 {
		return 0
	}
	return ClassicTop
}

func uiWidth() int {
	if ui1024 {
		return ScreenWidth
	}
	return ClassicWidth
}

func uiHeight() int {
	if ui1024 {
		return ScreenHeight
	}
	return ClassicHeight
}

// uiScale 返回选角立绘与特效相对 800×600 布局的缩放比例。
func uiScale() float32 {
	if ui1024 {
		return ui1024Scale
	}
	return 1
}
