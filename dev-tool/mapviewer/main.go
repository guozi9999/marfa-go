// 本文件运行地图查看器并协调地图视口与 ImGui 面板。
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/wil"
)

// mapWheelEvent 记录主视口滚轮事件发生时的光标位置。
type mapWheelEvent struct {
	x, y, delta float64
}

const (
	windowW = 1280
	windowH = 800
)

func init() {
	runtime.LockOSThread()
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "用法: mapviewer <地图文件> [资源目录]")
		os.Exit(1)
	}

	mapPath := os.Args[1]
	dataDir := "asset/client/Data"
	if len(os.Args) >= 3 {
		dataDir = os.Args[2]
	}

	// 同目录地图列表，用于 PageUp/PageDown 切换
	mapFiles, mapIndex := collectMapFiles(mapPath)

	// 解析地图文件
	m, err := mapformat.Parse(mapPath)
	if err != nil {
		log.Fatalf("解析地图失败: %v", err)
	}
	fmt.Printf("地图: %dx%d, 标题: %s\n", m.Width, m.Height, string(m.Header.Title[:m.Header.TitleLen]))

	// 加载 WIL 资源文件
	fmt.Println("加载 Tiles.wil ...")
	tiles, err := wil.Load(filepath.Join(dataDir, "Tiles.wil"))
	if err != nil {
		log.Fatalf("加载 Tiles.wil 失败: %v", err)
	}
	fmt.Println("加载 SmTiles.wil ...")
	smTiles, err := wil.Load(filepath.Join(dataDir, "SmTiles.wil"))
	if err != nil {
		log.Fatalf("加载 SmTiles.wil 失败: %v", err)
	}
	fmt.Println("加载 Objects.wil ...")
	objects, err := wil.Load(filepath.Join(dataDir, "Objects.wil"))
	if err != nil {
		log.Fatalf("加载 Objects.wil 失败: %v", err)
	}
	fmt.Printf("Tiles: %d, SmTiles: %d, Objects: %d\n", tiles.Count, smTiles.Count, objects.Count)

	// 初始化 GLFW
	if err := glfw.Init(); err != nil {
		log.Fatal(err)
	}
	defer glfw.Terminate()

	glfw.WindowHint(glfw.ContextVersionMajor, 3)
	glfw.WindowHint(glfw.ContextVersionMinor, 3)
	glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
	glfw.WindowHint(glfw.OpenGLForwardCompatible, glfw.True)

	if runtime.GOOS == "windows" {
		glfw.WindowHint(glfw.Visible, glfw.False)
	}
	window, err := glfw.CreateWindow(windowW, windowH, "Map Viewer - "+filepath.Base(mapPath), nil, nil)
	if err != nil {
		log.Fatal(err)
	}
	minWidth, minHeight := RightPanelWidth()+320, 360
	window.SetSizeLimits(minWidth, minHeight, glfw.DontCare, glfw.DontCare)
	if runtime.GOOS == "windows" {
		// 先把整个外框放进工作区，避免高 DPI 的标题栏和任务栏裁住地图底边。
		x, y, workW, workH := glfw.GetPrimaryMonitor().GetWorkarea()
		left, top, right, bottom := window.GetFrameSize()
		width := max(minWidth, min(windowW, workW-left-right))
		height := max(minHeight, min(windowH, workH-top-bottom))
		window.SetSize(width, height)
		window.SetPos(x+left+max(0, (workW-width-left-right)/2), y+top+max(0, (workH-height-top-bottom)/2))
		window.Show()
	}
	window.MakeContextCurrent()
	glfw.SwapInterval(1)

	// 初始化 OpenGL
	if err := gl.Init(); err != nil {
		log.Fatal(err)
	}
	gl.Enable(gl.BLEND)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
	gl.ClearColor(0.1, 0.1, 0.1, 1.0)

	// 初始化 ImGui
	Init(window)
	defer Shutdown()

	// 创建渲染器
	glState, err := NewGLState()
	if err != nil {
		log.Fatal(err)
	}

	rightW := float64(RightPanelWidth())
	width, height := window.GetSize()
	cam := NewCamera(width-int(rightW), height)
	cam.CenterOnContent(float64(m.Width)*TileWidth, float64(m.Height)*TileHeight)

	ren := NewGLRenderer(tiles, smTiles, objects, dataDir, glState)
	minimap := NewMinimap(m)

	// 显示状态
	showBack := true
	showMid := true
	showFront := true
	showCollision := false
	showGrid := false

	uiState := &UIState{
		Map:            m,
		Renderer:       ren,
		Cam:            cam,
		ShowBackground: &showBack,
		ShowMiddle:     &showMid,
		ShowForeground: &showFront,
		ShowGrid:       &showGrid,
		ShowCollision:  &showCollision,
	}

	// 拖拽状态
	dragging := false
	var lastX, lastY float64

	// 格子锁定状态
	lockedTileX, lockedTileY := -1, -1
	tileLocked := false

	// 切换同目录地图（PageDown/] 下一张，PageUp/[ 上一张）。
	switchDelta := 0
	switchMap := func(delta int) {
		if len(mapFiles) < 2 {
			return
		}
		mapIndex = (mapIndex + delta + len(mapFiles)) % len(mapFiles)
		newMap, err := mapformat.Parse(mapFiles[mapIndex])
		if err != nil {
			fmt.Printf("解析地图失败 %s: %v\n", mapFiles[mapIndex], err)
			return
		}
		m = newMap
		minimap.Destroy()
		minimap = NewMinimap(m)
		cam.CenterOnContent(float64(m.Width)*TileWidth, float64(m.Height)*TileHeight)
		cam.ClampToBounds(m.Width, m.Height)
		uiState.Map = m
		tileLocked = false
		lockedTileX, lockedTileY = -1, -1
		window.SetTitle("Map Viewer - " + filepath.Base(mapFiles[mapIndex]))
		fmt.Printf("地图 [%d/%d]: %s (%dx%d)\n", mapIndex+1, len(mapFiles), filepath.Base(mapFiles[mapIndex]), m.Width, m.Height)
	}

	var wheelEvents []mapWheelEvent
	var tileClicks [][2]float64
	SetGLFWCallbacks(window, func(w *glfw.Window, delta float64) bool {
		x, y := w.GetCursorPos()
		width, height := w.GetSize()
		if delta == 0 || !uiState.pointerTargetsMap(x, y, width, height) {
			return false
		}
		wheelEvents = append(wheelEvents, mapWheelEvent{x: x, y: y, delta: delta})
		return true
	}, func(key glfw.Key, action glfw.Action) {
		if action != glfw.Press || uiState.menuOpen {
			return
		}
		switch key {
		case glfw.KeyG:
			x, y := window.GetCursorPos()
			width, height := window.GetSize()
			// 地图视口拥有快捷键，右栏和菜单保留给 ImGui 输入处理。
			if uiState.pointerTargetsMap(x, y, width, height) {
				showGrid = !showGrid
			}
		case glfw.KeyPageDown, glfw.KeyRightBracket:
			switchDelta = 1
		case glfw.KeyPageUp, glfw.KeyLeftBracket:
			switchDelta = -1
		}
	}, func(w *glfw.Window) {
		x, y := w.GetCursorPos()
		width, height := w.GetSize()
		if uiState.pointerTargetsMap(x, y, width, height) {
			tileClicks = append(tileClicks, [2]float64{x, y})
		}
	})

	fmt.Println("地图查看器已启动。")
	fmt.Println("操作: 中键拖拽=平移, 滚轮=缩放, WASD=移动, G=网格, 左键=锁定格子, PageUp/PageDown 或 [ / ]=上一张/下一张, ESC=退出。")

	// 主循环
	for !window.ShouldClose() {
		glfw.PollEvents()
		if switchDelta != 0 {
			switchMap(switchDelta)
			switchDelta = 0
		}

		glfwW, glfwH := window.GetSize()
		fbW, fbH := window.GetFramebufferSize()
		if fbW == 0 || fbH == 0 {
			wheelEvents = wheelEvents[:0]
			tileClicks = tileClicks[:0]
			glfw.WaitEvents()
			continue
		}
		mapW := max(1, glfwW-int(rightW))
		cam.SetViewport(mapW, glfwH)
		// 先更新 ImGui 的鼠标归属，再处理同一帧的地图输入。
		BeginFrame()
		io := IO()
		for _, event := range wheelEvents {
			factor := 0.9
			if event.delta > 0 {
				factor = 1.1
			}
			cam.ZoomAt(factor, event.x, event.y)
			cam.ClampToBounds(m.Width, m.Height)
		}
		wheelEvents = wheelEvents[:0]

		// 键盘输入（仅在 ImGui 不拦截时处理）
		if !io.WantCaptureKeyboard() {
			speed := 8.0 / cam.Zoom
			moved := false

			if window.GetKey(glfw.KeyW) == glfw.Press || window.GetKey(glfw.KeyUp) == glfw.Press {
				cam.Pan(0, -speed)
				moved = true
			}
			if window.GetKey(glfw.KeyS) == glfw.Press || window.GetKey(glfw.KeyDown) == glfw.Press {
				cam.Pan(0, speed)
				moved = true
			}
			if window.GetKey(glfw.KeyA) == glfw.Press || window.GetKey(glfw.KeyLeft) == glfw.Press {
				cam.Pan(speed, 0)
				moved = true
			}
			if window.GetKey(glfw.KeyD) == glfw.Press || window.GetKey(glfw.KeyRight) == glfw.Press {
				cam.Pan(-speed, 0)
				moved = true
			}

			if window.GetKey(glfw.KeyEscape) == glfw.Press {
				window.SetShouldClose(true)
			}

			if moved {
				cam.ClampToBounds(m.Width, m.Height)
			}
		}

		// 鼠标输入（仅在 ImGui 不拦截时处理）
		mouseTileX, mouseTileY := -1, -1
		if !io.WantCaptureMouse() {
			cx, cy := window.GetCursorPos()

			// 悬停格子
			wx, wy := cam.ScreenToWorld(cx, cy)
			tx, ty := cam.WorldToTile(wx, wy)
			if tx >= 0 && tx < m.Width && ty >= 0 && ty < m.Height {
				mouseTileX, mouseTileY = tx, ty
			}

			// 中键拖拽
			if window.GetMouseButton(glfw.MouseButtonMiddle) == glfw.Press {
				if !dragging {
					dragging = true
					lastX, lastY = cx, cy
				} else {
					dx := cx - lastX
					dy := cy - lastY
					cam.Pan(dx, dy)
					cam.ClampToBounds(m.Width, m.Height)
					lastX, lastY = cx, cy
				}
			} else {
				dragging = false
			}

		}

		// 按下事件可能在两帧之间完成，使用其光标坐标锁定格子。
		for _, point := range tileClicks {
			wx, wy := cam.ScreenToWorld(point[0], point[1])
			tx, ty := cam.WorldToTile(wx, wy)
			if tx < 0 || ty < 0 || tx >= m.Width || ty >= m.Height {
				continue
			}
			if tileLocked && lockedTileX == tx && lockedTileY == ty {
				tileLocked = false
			} else {
				tileLocked = true
				lockedTileX, lockedTileY = tx, ty
			}
		}
		tileClicks = tileClicks[:0]

		// 更新渲染器高亮状态
		ren.HighlightX, ren.HighlightY = mouseTileX, mouseTileY
		if tileLocked {
			ren.LockedX, ren.LockedY = lockedTileX, lockedTileY
		} else {
			ren.LockedX, ren.LockedY = -1, -1
		}

		// 渲染地图（自定义 OpenGL）
		mapVpW := int32(mapW * fbW / glfwW)
		gl.Viewport(0, 0, mapVpW, int32(fbH))
		gl.ClearColor(0.1, 0.1, 0.1, 1.0)
		gl.Clear(gl.COLOR_BUFFER_BIT)
		ren.Render(m, cam, showBack, showMid, showFront, showCollision, showGrid)

		// 渲染小地图到 FBO
		minimap.Render(cam, m.Width, m.Height, glState)
		uiState.MinimapTex = minimap.FBOTex

		uiState.menuHeight = FrameHeight()
		shouldClose := false
		uiState.menuOpen = RenderMenuBar(&shouldClose)
		if shouldClose {
			window.SetShouldClose(true)
		}

		RenderRightPanel(uiState, int32(glfwW), int32(glfwH), uiState.menuHeight, mouseTileX, mouseTileY, lockedTileX, lockedTileY, tileLocked)
		RenderMinimapWindow(uiState)

		EndFrame()

		window.SwapBuffers()
	}

	// 退出前清理 GL 资源
	ren.Destroy()
	minimap.Destroy()
	glState.Destroy()
}

// collectMapFiles 列出 mapPath 同目录下的全部 .map 文件（按文件名不区分大小写排序），
// 并返回 mapPath 在列表中的下标。
func collectMapFiles(mapPath string) ([]string, int) {
	dir := filepath.Dir(mapPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{mapPath}, 0
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".map") {
			names = append(names, entry.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})
	files := make([]string, 0, len(names))
	index := -1
	base := filepath.Base(mapPath)
	for _, name := range names {
		files = append(files, filepath.Join(dir, name))
		if index < 0 && strings.EqualFold(name, base) {
			index = len(files) - 1
		}
	}
	if index < 0 {
		files = append([]string{mapPath}, files...)
		index = 0
	}
	return files, index
}
