// 本文件运行 WIL 查看器，处理窗口尺寸与渲染循环。
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"

	mlog "github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/wil"
)

const (
	windowW = 1600
	windowH = 1000
)

func init() {
	runtime.LockOSThread()
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "用法: wilviewer <资源目录>")
		os.Exit(1)
	}

	dataDir := os.Args[1]
	mlog.Logf(mlog.LevelInfo, "Main", "启动参数: datadir=%s", dataDir)

	// 验证目录是否存在
	info, err := os.Stat(dataDir)
	if err != nil || !info.IsDir() {
		mlog.Logf(mlog.LevelError, "Main", "目录无效: %s, err=%v", dataDir, err)
		log.Fatalf("目录无效: %s", dataDir)
	}
	mlog.Logf(mlog.LevelInfo, "Main", "数据目录: %s", dataDir)

	// 缩略图网格每帧对全部索引调 GetImage，有限预算会造成每帧重解码抖动
	wil.SetCacheLimit(0)

	// 初始化 GLFW
	if err := glfw.Init(); err != nil {
		mlog.Logf(mlog.LevelError, "Main", "GLFW 初始化失败: %v", err)
		log.Fatal(err)
	}
	defer glfw.Terminate()
	mlog.Logf(mlog.LevelDebug, "Main", "GLFW 初始化成功")

	glfw.WindowHint(glfw.ContextVersionMajor, 3)
	glfw.WindowHint(glfw.ContextVersionMinor, 3)
	glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
	glfw.WindowHint(glfw.OpenGLForwardCompatible, glfw.True)

	if runtime.GOOS == "windows" {
		glfw.WindowHint(glfw.Visible, glfw.False)
	}
	window, err := glfw.CreateWindow(windowW, windowH, "WIL Viewer - "+filepath.Base(dataDir), nil, nil)
	if err != nil {
		mlog.Logf(mlog.LevelError, "Main", "窗口创建失败: %v", err)
		log.Fatal(err)
	}
	const minWidth, minHeight = leftPanelWidth + rightPanelWidth + minGridWidth, 420
	window.SetSizeLimits(minWidth, minHeight, glfw.DontCare, glfw.DontCare)
	if runtime.GOOS == "windows" {
		// 先按工作区安置整个外框，避免窗口级联时裁掉右栏或底部。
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
	mlog.Logf(mlog.LevelDebug, "Main", "窗口创建成功: %dx%d", windowW, windowH)

	// 初始化 OpenGL
	if err := gl.Init(); err != nil {
		mlog.Logf(mlog.LevelError, "Main", "OpenGL 初始化失败: %v", err)
		log.Fatal(err)
	}
	gl.Enable(gl.BLEND)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
	gl.ClearColor(0.1, 0.1, 0.1, 1.0)
	mlog.Logf(mlog.LevelDebug, "Main", "OpenGL 初始化成功")

	// 初始化 ImGui
	Init(window)
	defer Shutdown()
	mlog.Logf(mlog.LevelDebug, "Main", "ImGui 初始化成功")

	// 创建 WIL 渲染器（尚未加载文件）
	wilRenderer := NewWILRenderer(nil)
	defer wilRenderer.Destroy()
	mlog.Logf(mlog.LevelDebug, "Main", "WIL 渲染器创建成功")

	// 创建 UI 状态
	uiState := &UIState{
		DataDir:      dataDir,
		WILFile:      nil,
		Renderer:     wilRenderer,
		CurrentIdx:   0,
		GridScrollTo: -1,
	}

	// 设置 GLFW 回调：按鼠标位置分流滚轮，方向键用于切换图像。
	SetGLFWCallbacks(window, uiState, func(w *glfw.Window, key glfw.Key, action glfw.Action) {
		if action != glfw.Press {
			return
		}
		if uiState.WILFile == nil {
			return
		}
		switch key {
		case glfw.KeyRight:
			if uiState.CurrentIdx < uiState.WILFile.Count-1 {
				uiState.CurrentIdx++
				uiState.GridScrollTo = uiState.CurrentIdx
				mlog.Logf(mlog.LevelTrace, "Nav", "右箭头: idx=%d", uiState.CurrentIdx)
			}
		case glfw.KeyLeft:
			if uiState.CurrentIdx > 0 {
				uiState.CurrentIdx--
				uiState.GridScrollTo = uiState.CurrentIdx
				mlog.Logf(mlog.LevelTrace, "Nav", "左箭头: idx=%d", uiState.CurrentIdx)
			}
		}
	})

	// 窗口大小变化回调
	window.SetFramebufferSizeCallback(func(w *glfw.Window, width, height int) {
		mlog.Logf(mlog.LevelDebug, "Main", "窗口大小变更: %dx%d", width, height)
	})

	mlog.Logf(mlog.LevelInfo, "Main", "WIL 查看器启动完成")
	mlog.Logf(mlog.LevelInfo, "Main", "操作: ESC=退出, 左右箭头=切换图像")

	// 主循环
	for !window.ShouldClose() {
		glfw.PollEvents()

		glfwWi, glfwHi := window.GetSize()
		fbW, fbH := window.GetFramebufferSize()
		if fbW == 0 || fbH == 0 {
			uiState.previewWheel = uiState.previewWheel[:0]
			glfw.WaitEvents()
			continue
		}
		glfwW := int32(glfwWi)
		glfwH := int32(glfwHi)
		io := IO()

		// 键盘输入（仅在 ImGui 不拦截时处理）
		if !io.WantCaptureKeyboard() {
			if window.GetKey(glfw.KeyEscape) == glfw.Press {
				mlog.Logf(mlog.LevelInfo, "Main", "用户按下 ESC，退出")
				window.SetShouldClose(true)
			}
		}

		// 清除整个窗口
		gl.Viewport(0, 0, int32(fbW), int32(fbH))
		gl.ClearColor(0.1, 0.1, 0.1, 1.0)
		gl.Clear(gl.COLOR_BUFFER_BIT)

		// ImGui 帧
		BeginFrame()

		RenderLeftPanel(uiState, glfwW, glfwH)
		RenderGridPanel(uiState, glfwW, glfwH)
		RenderInfoPanel(uiState, glfwW, glfwH)
		RenderPreviewPanel(uiState, glfwW, glfwH)

		EndFrame()

		window.SwapBuffers()
	}

	mlog.Logf(mlog.LevelInfo, "Main", "退出完成")
}
