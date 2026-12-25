// 本文件实现地图查看器的菜单、图层和地图信息界面。
package main

import (
	"fmt"
	"os"
	"unsafe"

	"github.com/go-gl/glfw/v3.4/glfw"

	ig "github.com/AllenDang/cimgui-go/imgui"
	igglfw "github.com/AllenDang/cimgui-go/impl/glfw"
	igopengl3 "github.com/AllenDang/cimgui-go/impl/opengl3"

	mlog "github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/mapformat"
)

const rightPanelWidth = 380

// UIState 持有 UI 和主循环之间的共享状态。
type UIState struct {
	Map            *mapformat.MapData
	Renderer       *GLRenderer
	Cam            *Camera2D
	ShowBackground *bool
	ShowMiddle     *bool
	ShowForeground *bool
	ShowGrid       *bool
	ShowCollision  *bool
	MinimapTex     uint32

	menuHeight  float32
	menuOpen    bool
	minimapPos  ig.Vec2
	minimapSize ig.Vec2
}

// pointerTargetsMap 按鼠标事件发生位置判断归属，使用已绘制的小地图窗口边界。
func (s *UIState) pointerTargetsMap(x, y float64, width, height int) bool {
	if s.menuOpen || x < 0 || x >= float64(width-rightPanelWidth) || y < float64(s.menuHeight) || y >= float64(height) {
		return false
	}
	pos, size := s.minimapPos, s.minimapSize
	return x < float64(pos.X) || x >= float64(pos.X+size.X) || y < float64(pos.Y) || y >= float64(pos.Y+size.Y)
}

// toImGuiWindow 将 go-gl/glfw Window 转换为 cimgui-go 的 GLFWwindow 类型。
func toImGuiWindow(w *glfw.Window) *igglfw.GLFWwindow {
	return igglfw.NewGLFWwindowFromC(unsafe.Pointer(w.Handle()))
}

// Init 初始化 ImGui 并绑定 GLFW 窗口。
func Init(window *glfw.Window) {
	ig.CreateContext()
	ig.StyleColorsDark()
	loadChineseFont()

	imWin := toImGuiWindow(window)
	igglfw.InitForOpenGL(imWin, true)
	igopengl3.InitV("#version 330")
}

// loadChineseFont 加载系统中文字体（ImGui 1.92 按需栅格化，无需字符范围表），
// 找不到可用字体时回退默认字体。
func loadChineseFont() {
	candidates := []string{
		`C:\Windows\Fonts\msyh.ttc`,
		`C:\Windows\Fonts\simhei.ttf`,
		`C:\Windows\Fonts\simsun.ttc`,
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
	}
	fonts := ig.CurrentIO().Fonts()
	// cimgui-go 的字体接口不接受 nil FontConfig，必须显式创建。
	fontCfg := ig.NewFontConfig()
	defer fontCfg.Destroy()
	fontCfg.SetSizePixels(16)
	for _, path := range candidates {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if f := fonts.AddFontFromFileTTFV(path, 16, fontCfg, nil); f != nil {
			ig.CurrentStyle().SetFontSizeBase(16)
			return
		}
	}
	fonts.AddFontDefaultV(fontCfg)
}

// Shutdown 关闭 ImGui 后端并销毁上下文。
func Shutdown() {
	igopengl3.Shutdown()
	igglfw.Shutdown()
	ig.DestroyContext()
}

// SetGLFWCallbacks 转发 ImGui 输入，并向地图视口提供滚轮和快捷键事件。
func SetGLFWCallbacks(window *glfw.Window, onMapScroll func(*glfw.Window, float64) bool, onMapKey func(glfw.Key, glfw.Action), onMapClick func(*glfw.Window)) {
	imWin := toImGuiWindow(window)

	window.SetMouseButtonCallback(func(w *glfw.Window, button glfw.MouseButton, action glfw.Action, mods glfw.ModifierKey) {
		igglfw.MouseButtonCallback(imWin, int32(button), int32(action), int32(mods))
		if button == glfw.MouseButtonLeft && action == glfw.Press {
			onMapClick(w)
		}
	})

	window.SetCursorPosCallback(func(w *glfw.Window, xpos, ypos float64) {
		igglfw.CursorPosCallback(imWin, xpos, ypos)
	})

	window.SetScrollCallback(func(w *glfw.Window, xoff, yoff float64) {
		if !onMapScroll(w, yoff) {
			igglfw.ScrollCallback(imWin, xoff, yoff)
		}
	})

	window.SetKeyCallback(func(w *glfw.Window, key glfw.Key, scancode int, action glfw.Action, mods glfw.ModifierKey) {
		igglfw.KeyCallback(imWin, int32(key), int32(scancode), int32(action), int32(mods))
		onMapKey(key, action)
	})
}

// BeginFrame 开始新的 ImGui 帧。
func BeginFrame() {
	igopengl3.NewFrame()
	igglfw.NewFrame()
	ig.NewFrame()
}

// EndFrame 完成并渲染 ImGui 绘制数据。
func EndFrame() {
	ig.Render()
	igopengl3.RenderDrawData(ig.CurrentDrawData())
}

// IO 返回当前 ImGui IO。
func IO() *ig.IO {
	return ig.CurrentIO()
}

// RenderMenuBar 渲染顶部菜单栏并返回菜单弹出状态。
func RenderMenuBar(shouldClose *bool) bool {
	if !ig.BeginMainMenuBar() {
		return false
	}
	open := ig.BeginMenu("文件")
	if open {
		if ig.MenuItemBool("退出") {
			*shouldClose = true
		}
		ig.EndMenu()
	}
	ig.EndMainMenuBar()
	return open
}

// FrameHeight 返回当前 ImGui 帧高度（菜单栏高度）。
func FrameHeight() float32 {
	return ig.FrameHeight()
}

// RenderRightPanel 渲染地图信息 / 格子信息 / 图层开关面板。
// 对应 C++ RenderRightPanel。
func RenderRightPanel(state *UIState, glfwW, glfwH int32, menuH float32, mouseTileX, mouseTileY, lockedTileX, lockedTileY int, tileLocked bool) {
	ig.SetNextWindowPosV(ig.NewVec2(float32(glfwW-rightPanelWidth), menuH), ig.CondAlways, ig.NewVec2(0, 0))
	ig.SetNextWindowSizeV(ig.NewVec2(rightPanelWidth, float32(glfwH)-menuH), ig.CondAlways)

	ig.BeginV("地图信息", nil, ig.WindowFlagsNoMove|ig.WindowFlagsNoResize)

	if state.Map == nil {
		ig.Text("请通过命令行打开 .map 文件：")
		ig.Text("  mapviewer <地图文件> [资源目录]")
		ig.Separator()
		ig.Text("操作：")
		ig.BulletText("中键拖拽：平移")
		ig.BulletText("WASD/方向键：移动")
		ig.BulletText("滚轮：以光标为中心缩放")
		ig.BulletText("G：切换网格")
		ig.BulletText("左键：锁定格子")
		ig.End()
		return
	}

	m := state.Map
	hdr := &m.Header
	title := string(hdr.Title[:hdr.TitleLen])

	ig.Text(fmt.Sprintf("标题：%s", title))
	ig.Text("格式：标准（12 字节/格）")
	ig.Separator()
	ig.Text(fmt.Sprintf("尺寸：%d x %d", hdr.Width, hdr.Height))
	ig.Text(fmt.Sprintf("格子数：%d", int(hdr.Width)*int(hdr.Height)))
	ig.Separator()
	ig.Text("图层显示")
	ig.Checkbox("背景层", state.ShowBackground)
	ig.Checkbox("中间层", state.ShowMiddle)
	ig.Checkbox("前景层", state.ShowForeground)
	ig.Checkbox("碰撞", state.ShowCollision)
	ig.Checkbox("网格 (G)", state.ShowGrid)

	ig.Separator()
	ig.Text("操作")
	ig.BulletText("中键拖拽：平移")
	ig.BulletText("WASD/方向键：移动")
	ig.BulletText("滚轮：以光标为中心缩放")
	ig.BulletText("PageUp/PageDown 或 [ / ]：切换地图")

	ig.Separator()
	ig.Text("格子信息")

	// 如果已锁定格子则使用锁定的，否则使用鼠标悬停的
	var tileX, tileY int
	if tileLocked {
		tileX, tileY = lockedTileX, lockedTileY
		ig.TextColored(ig.NewVec4(1, 0.5, 0.5, 1), "[已锁定] 点击解锁")
	} else {
		tileX, tileY = mouseTileX, mouseTileY
	}

	tileValid := tileX >= 0 && tileX < m.Width && tileY >= 0 && tileY < m.Height

	if tileValid {
		ig.Text(fmt.Sprintf("坐标：(%d, %d)", tileX, tileY))
	} else {
		ig.Text("坐标：(-, -)")
	}
	ig.Separator()

	// 背景层
	ig.TextColored(ig.NewVec4(0.5, 1, 0.5, 1), "背景层")
	if tileValid {
		info := m.InfoAt(tileX, tileY)
		tilesName := "Tiles"
		if info.BackArea > 0 {
			tilesName = fmt.Sprintf("Tiles%d", info.BackArea+1)
		}
		ig.Text(fmt.Sprintf("  图库：%d (%s)，图像：%d", info.BackLib, tilesName, info.BackImage))
		if info.Collision {
			ig.Text("  碰撞：是")
		} else {
			ig.Text("  碰撞：否")
		}
	} else {
		ig.Text("  图库：-，图像：-")
		ig.Text("  碰撞：-")
	}

	// 中间层
	ig.TextColored(ig.NewVec4(1, 1, 0.5, 1), "中间层")
	if tileValid {
		info := m.InfoAt(tileX, tileY)
		smName := "SmTiles"
		if info.MiddleArea > 0 {
			smName = fmt.Sprintf("SmTiles%d", info.MiddleArea+1)
		}
		ig.Text(fmt.Sprintf("  图库：%d (%s)，图像：%d", info.MiddleLib, smName, info.MiddleImage))
	} else {
		ig.Text("  图库：-，图像：-")
	}

	// 前景层
	ig.TextColored(ig.NewVec4(0.5, 0.8, 1, 1), "前景层")
	if tileValid {
		info := m.InfoAt(tileX, tileY)
		ig.Text(fmt.Sprintf("  图库：%d，图像：%d", info.FrontLib, info.FrontImage))
	} else {
		ig.Text("  图库：-，图像：-")
	}

	// 动画信息
	ig.TextColored(ig.NewVec4(1, 0.6, 0.3, 1), "动画")
	if tileValid {
		info := m.InfoAt(tileX, tileY)
		if info.FrontLib >= 0 {
			areaName := "Objects.wil"
			if info.FrontArea > 0 {
				areaName = fmt.Sprintf("Objects%d.wil", info.FrontArea+1)
			}
			ig.Text(fmt.Sprintf("  区域：%d (%s)", info.FrontArea, areaName))

			isBlend := info.FrontAniFrame&0x80 != 0
			aniFrames := info.FrontAniFrame & 0x7F
			blendStr := "否"
			if isBlend {
				blendStr = "是"
			}
			ig.Text(fmt.Sprintf("  动画帧：0x%02X（混合=%s，帧数=%d）", info.FrontAniFrame, blendStr, aniFrames))
			ig.Text(fmt.Sprintf("  动画间隔：%d", info.FrontAniTick))

			doorOpen := info.FrontDoorOffset&0x80 != 0
			hasDoor := info.FrontDoorIndex&0x7F != 0
			doorOpenStr := "否"
			if doorOpen {
				doorOpenStr = "是"
			}
			hasDoorStr := "否"
			if hasDoor {
				hasDoorStr = "是"
			}
			ig.Text(fmt.Sprintf("  门偏移：0x%02X（开启=%s）", info.FrontDoorOffset, doorOpenStr))
			ig.Text(fmt.Sprintf("  门索引：0x%02X（有门=%s）", info.FrontDoorIndex, hasDoorStr))
		} else {
			ig.TextDisabled("  无前景物件")
		}
	} else {
		ig.TextDisabled("  无前景物件")
	}

	ig.Separator()
	if tileValid {
		info := m.InfoAt(tileX, tileY)
		ig.Text(fmt.Sprintf("门：%d", info.Door))
		ig.Text(fmt.Sprintf("光照：%d", info.Light))
	} else {
		ig.Text("门：-")
		ig.Text("光照：-")
	}

	ig.Separator()
	ig.Text(fmt.Sprintf("缩放：%.0f%%", state.Cam.Zoom*100))
	ig.Text(fmt.Sprintf("相机：(%.0f, %.0f)", state.Cam.X, state.Cam.Y))

	ig.End()
}

// RenderMinimapWindow 在独立 ImGui 窗口中渲染小地图。
// 对应 C++ 小地图窗口，支持点击导航。
func RenderMinimapWindow(state *UIState) {
	state.minimapSize = ig.Vec2{}
	if state.Map == nil || state.MinimapTex == 0 {
		return
	}
	m := state.Map
	if m.Width <= 128 && m.Height <= 128 {
		return
	}

	ig.SetNextWindowSizeV(ig.NewVec2(220, 240), ig.CondFirstUseEver)
	visible := ig.BeginV("小地图", nil, ig.WindowFlagsNoScrollbar)
	defer ig.End()
	state.minimapPos, state.minimapSize = ig.WindowPos(), ig.WindowSize()
	if !visible {
		return
	}

	// 贴图与点击区域使用同一个显示尺寸，缩小窗口时仍能访问整张地图。
	avail := ig.ContentRegionAvail()
	side := min(avail.X, avail.Y)
	if side <= 0 {
		return
	}
	imgMin := ig.CursorScreenPos()
	imgMin.X += (avail.X - side) / 2
	imgMin.Y += (avail.Y - side) / 2
	ig.SetCursorScreenPos(imgMin)
	imgSize := ig.NewVec2(side, side)
	texRef := ig.NewTextureRefTextureID(ig.TextureID(state.MinimapTex))
	ig.ImageWithBgV(*texRef, imgSize, ig.NewVec2(0, 0), ig.NewVec2(1, 1), ig.NewVec4(0, 0, 0, 0), ig.NewVec4(1, 1, 1, 1))

	// InvisibleButton 捕获小地图图片上的鼠标事件
	ig.SetCursorScreenPos(imgMin)
	ig.InvisibleButtonV("##minimap_btn", imgSize, ig.ButtonFlagsNone)

	mapW := float32(m.Width * TileWidth)
	mapH := float32(m.Height * TileHeight)
	viewW := float32(float64(state.Cam.ViewW) / state.Cam.Zoom)
	viewH := float32(float64(state.Cam.ViewH) / state.Cam.Zoom)

	mousePos := ig.CurrentIO().MousePos()
	mmMx := mousePos.X - imgMin.X
	mmMy := mousePos.Y - imgMin.Y

	minimapToWorld := func(px, py float32) {
		worldX := (px / side) * mapW
		worldY := (py / side) * mapH
		camX := float64(worldX - viewW/2)
		camY := float64(worldY - viewH/2)
		mlog.Logf(mlog.LevelTrace, "minimap", "导航: click=(%.1f, %.1f) world=(%.1f, %.1f) camRaw=(%.1f, %.1f)", px, py, worldX, worldY, camX, camY)
		if camX < 0 {
			camX = 0
		}
		if camY < 0 {
			camY = 0
		}
		if camX+float64(viewW) > float64(mapW) {
			camX = float64(mapW) - float64(viewW)
		}
		if camY+float64(viewH) > float64(mapH) {
			camY = float64(mapH) - float64(viewH)
		}
		state.Cam.X = camX
		state.Cam.Y = camY
		mlog.Logf(mlog.LevelTrace, "minimap", "导航结果: cam=(%.1f, %.1f)", camX, camY)
	}

	if ig.IsItemActivated() {
		// 点击视口矩形外 = 跳转，内部 = 开始拖拽
		vx := float32(state.Cam.X) / mapW * side
		vy := float32(state.Cam.Y) / mapH * side
		vw := viewW / mapW * side
		vh := viewH / mapH * side
		mlog.Logf(mlog.LevelDebug, "minimap", "点击: mmPos=(%.1f, %.1f) vpRect=(%.1f, %.1f)-(%.1f, %.1f) size=(%.1f, %.1f)", mmMx, mmMy, vx, vy, vx+vw, vy+vh, vw, vh)
		inRect := mmMx >= vx && mmMx <= vx+vw && mmMy >= vy && mmMy <= vy+vh
		mlog.Logf(mlog.LevelDebug, "minimap", "点击 inRect=%v", inRect)
		if !inRect {
			minimapToWorld(mmMx, mmMy)
		}
	}

	if ig.IsItemActive() {
		minimapToWorld(mmMx, mmMy)
	}

}

// RightPanelWidth 返回右侧面板宽度，用于视口计算。
func RightPanelWidth() int {
	return rightPanelWidth
}
