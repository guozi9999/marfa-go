// 本文件实现 WIL 查看器的文件列表、缩略图和预览界面。
package main

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unsafe"

	"github.com/go-gl/glfw/v3.4/glfw"

	ig "github.com/AllenDang/cimgui-go/imgui"
	igglfw "github.com/AllenDang/cimgui-go/impl/glfw"
	igopengl3 "github.com/AllenDang/cimgui-go/impl/opengl3"

	mlog "github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/wil"
)

const (
	leftPanelWidth  = 250
	rightPanelWidth = 320
	thumbnailSize   = 64
	minGridWidth    = thumbnailSize + 64 // 为一列缩略图、内边距和滚动条留宽
	minInfoHeight   = 285                // 小窗口也能显示导航和导出按钮
)

// previewWheelEvent 保存滚轮发生时的窗口内坐标和滚动量。
type previewWheelEvent struct {
	x, y  float32
	delta float64
}

// UIState 持有 UI 和主循环之间的共享状态。
type UIState struct {
	DataDir        string // 根资源目录
	WILFile        *wil.File
	CurrentWILName string // 当前打开的 .wil 文件名
	Renderer       *WILRenderer
	CurrentIdx     int

	// 网格状态
	GridScrollTo int     // 滚动到网格中此图片索引（-1 = 不滚动）
	gridCols     int     // 上一帧列数
	gridWheel    float32 // 尚未应用的网格滚轮量

	// Preview 状态
	PreviewScale float64 // 预览缩放（屏幕像素/图像像素），0 = 自适应
	PreviewPanX  float32 // 图像平移偏移（屏幕像素）
	PreviewPanY  float32

	exportStatus string // 保留最近一次导出反馈
	exportFailed bool

	previewWIL             string  // 缩放/平移重置检测
	previewIdx             int     // 缩放/平移重置检测
	panDragging            bool    // 中键拖拽进行中
	previewMin, previewMax ig.Vec2 // 上一帧绘制的预览内容区
	previewWheel           []previewWheelEvent
}

// toImGuiWindow 将 go-gl/glfw Window 转换为 cimgui-go 的 GLFWwindow 类型。
func toImGuiWindow(w *glfw.Window) *igglfw.GLFWwindow {
	return igglfw.NewGLFWwindowFromC(unsafe.Pointer(w.Handle()))
}

// Init 初始化 ImGui 并绑定 GLFW 窗口。
func Init(window *glfw.Window) {
	ig.CreateContext()
	loadChineseFont()

	ig.StyleColorsDark()
	ig.CurrentStyle().ScaleAllSizes(1.5)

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
	fontCfg.SetSizePixels(20)
	for _, path := range candidates {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if f := fonts.AddFontFromFileTTFV(path, 20, fontCfg, nil); f != nil {
			ig.CurrentStyle().SetFontSizeBase(20)
			return
		}
	}
	// 加载更大的默认字体
	fonts.AddFontDefaultV(fontCfg)
}

// Shutdown 关闭 ImGui 后端并销毁上下文。
func Shutdown() {
	igopengl3.Shutdown()
	igglfw.Shutdown()
	ig.DestroyContext()
}

// queuePreviewWheel 按事件发生的位置分流预览滚轮。
func (state *UIState) queuePreviewWheel(x, y, delta float64) bool {
	if delta == 0 || x < float64(state.previewMin.X) || x >= float64(state.previewMax.X) ||
		y < float64(state.previewMin.Y) || y >= float64(state.previewMax.Y) {
		return false
	}
	state.previewWheel = append(state.previewWheel, previewWheelEvent{x: float32(x), y: float32(y), delta: delta})
	return true
}

// queueWheel 按滚轮当时的指针位置分派垂直滚动，避免使用 ImGui 上一帧的悬停窗口。
func (state *UIState) queueWheel(x, y, delta float64, width, height int) bool {
	if state.queuePreviewWheel(x, y, delta) {
		return true
	}
	if delta == 0 || state.WILFile == nil || x < leftPanelWidth || x >= float64(width-rightPanelWidth) || y < 0 || y >= float64(height) {
		return false
	}
	state.gridWheel += float32(delta)
	return true
}

// KeyHandler 是键盘事件的回调（在 ImGui 处理之后调用）。
type KeyHandler func(window *glfw.Window, key glfw.Key, action glfw.Action)

// SetGLFWCallbacks 设置 GLFW 回调并转发给 ImGui。
func SetGLFWCallbacks(window *glfw.Window, state *UIState, keyHandler KeyHandler) {
	imWin := toImGuiWindow(window)

	window.SetMouseButtonCallback(func(w *glfw.Window, button glfw.MouseButton, action glfw.Action, mods glfw.ModifierKey) {
		igglfw.MouseButtonCallback(imWin, int32(button), int32(action), int32(mods))
	})

	window.SetCursorPosCallback(func(w *glfw.Window, xpos, ypos float64) {
		igglfw.CursorPosCallback(imWin, xpos, ypos)
	})

	window.SetScrollCallback(func(w *glfw.Window, xoff, yoff float64) {
		x, y := w.GetCursorPos()
		width, height := w.GetSize()
		if !state.queueWheel(x, y, yoff, width, height) {
			igglfw.ScrollCallback(imWin, xoff, yoff)
		}
	})

	window.SetKeyCallback(func(w *glfw.Window, key glfw.Key, scancode int, action glfw.Action, mods glfw.ModifierKey) {
		igglfw.KeyCallback(imWin, int32(key), int32(scancode), int32(action), int32(mods))
		if keyHandler != nil {
			keyHandler(w, key, action)
		}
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

// RenderLeftPanel 渲染左侧目录树面板。
func RenderLeftPanel(state *UIState, glfwW, glfwH int32) {
	ig.SetNextWindowPosV(ig.NewVec2(0, 0), ig.CondAlways, ig.NewVec2(0, 0))
	ig.SetNextWindowSizeV(ig.NewVec2(leftPanelWidth, float32(glfwH)), ig.CondAlways)

	ig.BeginV("文件", nil, ig.WindowFlagsNoMove|ig.WindowFlagsNoResize|ig.WindowFlagsNoCollapse)

	if state.DataDir == "" {
		ig.Text("未指定资源目录")
		ig.End()
		return
	}

	ig.Text(filepath.Base(state.DataDir))
	ig.Separator()

	entries, err := os.ReadDir(state.DataDir)
	if err != nil {
		ig.Text("读取目录失败：")
		ig.Text(err.Error())
		ig.End()
		return
	}

	// 收集并排序 .wil 文件名
	var wilFiles []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(strings.ToLower(name), ".wil") {
			wilFiles = append(wilFiles, name)
		}
	}
	sort.Strings(wilFiles)

	blue := color.RGBA{R: 102, G: 179, B: 255, A: 255}   // 动画
	green := color.RGBA{R: 102, G: 255, B: 102, A: 255}  // 静态
	yellow := color.RGBA{R: 255, G: 255, B: 102, A: 255} // 混合

	ig.BeginChildStr("filetree")
	for _, name := range wilFiles {
		selected := strings.EqualFold(state.CurrentWILName, name)
		cat := wilCategory(name)
		var c color.RGBA
		switch cat {
		case "anim":
			c = blue
		case "static":
			c = green
		case "mixed":
			c = yellow
		default:
			c = color.RGBA{R: 255, G: 255, B: 255, A: 255}
		}
		ig.PushStyleColorVec4(ig.ColText, ig.NewVec4(float32(c.R)/255, float32(c.G)/255, float32(c.B)/255, float32(c.A)/255))
		if ig.SelectableBoolV(name, selected, 0, ig.NewVec2(0, 0)) {
			wilPath := filepath.Join(state.DataDir, name)
			mlog.Logf(mlog.LevelInfo, "UI", "选择文件: %s (分类=%s)", name, cat)
			newFile, err := wil.Load(wilPath)
			if err != nil {
				mlog.Logf(mlog.LevelError, "UI", "加载失败: %s, err=%v", wilPath, err)
				ig.PopStyleColor()
				continue
			}
			mlog.Logf(mlog.LevelInfo, "UI", "加载成功: title=%s, images=%d", newFile.Title, newFile.Count)
			state.WILFile = newFile
			state.CurrentWILName = name
			state.CurrentIdx = 0
			state.GridScrollTo = 0
			state.exportStatus = ""
			state.Renderer.SetWILFile(newFile)
		}
		ig.PopStyleColor()
	}
	ig.EndChild()

	ig.End()
}

// RenderGridPanel 渲染中间的纹理缩略图网格。
func RenderGridPanel(state *UIState, glfwW, glfwH int32) {
	wheel := state.gridWheel
	state.gridWheel = 0
	gridX := float32(leftPanelWidth)
	gridW := float32(glfwW) - gridX - float32(rightPanelWidth)
	gridH := float32(glfwH)

	ig.SetNextWindowPosV(ig.NewVec2(gridX, 0), ig.CondAlways, ig.NewVec2(0, 0))
	ig.SetNextWindowSizeV(ig.NewVec2(gridW, gridH), ig.CondAlways)

	ig.BeginV("缩略图", nil, ig.WindowFlagsNoMove|ig.WindowFlagsNoResize|ig.WindowFlagsNoScrollbar|ig.WindowFlagsNoTitleBar)

	if state.WILFile == nil {
		ig.TextWrapped("请在左侧面板选择一个 .wil 文件")
		ig.End()
		return
	}

	wf := state.WILFile

	ig.BeginChildStrV("gridscroll", ig.NewVec2(0, 0), 0, ig.WindowFlagsAlwaysVerticalScrollbar|ig.WindowFlagsNoScrollWithMouse)
	if wheel != 0 {
		// 保留 ImGui 默认每格约五行的滚动速度。后续的选中项定位可覆盖这个滚动目标。
		ig.SetScrollYFloat(ig.ScrollY() - wheel*5*ig.TextLineHeight())
	}

	// 根据子窗口的实际可用宽度计算列数
	// 按钮宽度 = thumbnailSize + 2*FramePadding.X; 步长 = 按钮宽度 + ItemSpacing.X
	availW := ig.ContentRegionAvail().X
	style := ig.CurrentStyle()
	framePadX := int(style.FramePadding().X)
	itemSpacingX := int(style.ItemSpacing().X)
	buttonW := thumbnailSize + framePadX*2
	cols := max(1, (int(availW)+itemSpacingX)/(buttonW+itemSpacingX))
	if state.gridCols != cols {
		state.gridCols = cols
		state.GridScrollTo = state.CurrentIdx
	}

	selectedIdx := state.CurrentIdx
	for i := 0; i < wf.Count; i++ {
		// 每个索引占一格，空图也保留位置，让行列与键盘导航使用同一坐标。
		if i%cols != 0 {
			ig.SameLine()
		}
		img := wf.GetImage(i)
		var tex uint32
		if img != nil && img.RGBA != nil {
			tex = state.Renderer.GetOrCreateTexture(i)
		}

		if i == selectedIdx {
			ig.PushStyleColorVec4(ig.ColBorder, ig.NewVec4(0.2, 0.6, 1.0, 1.0))
			ig.PushStyleVarFloat(ig.StyleVarFrameBorderSize, 2.0)
		}
		ig.PushIDInt(int32(i))
		framePad := style.FramePadding()
		pressed := ig.ButtonV("##thumb", ig.NewVec2(thumbnailSize+2*framePad.X, thumbnailSize+2*framePad.Y))
		if tex != 0 && ig.IsItemVisible() {
			// 在固定的按钮内部等比摆放，透明边缘也属于同一命中格。
			base := ig.ItemRectMin()
			w, h := fitThumbnail(img.Width, img.Height)
			x := base.X + framePad.X + (thumbnailSize-w)/2
			y := base.Y + framePad.Y + (thumbnailSize-h)/2
			ref := ig.NewTextureRefTextureID(ig.TextureID(tex))
			ig.WindowDrawList().AddImage(*ref, ig.NewVec2(x, y), ig.NewVec2(x+w, y+h))
		}
		if ig.IsItemHovered() {
			if tex != 0 {
				ig.SetTooltip(fmt.Sprintf("#%d  %dx%d", i, img.Width, img.Height))
			} else {
				ig.SetTooltip(fmt.Sprintf("#%d  空图像", i))
			}
		}
		if pressed {
			state.CurrentIdx = i
			mlog.Logf(mlog.LevelDebug, "Grid", "选中图像: idx=%d", i)
		}
		if i == state.GridScrollTo {
			ig.SetScrollHereYV(0.5)
		}
		ig.PopID()
		if i == selectedIdx {
			ig.PopStyleVar()
			ig.PopStyleColor()
		}
	}
	state.GridScrollTo = -1

	ig.EndChild()
	ig.End()
}

// fitThumbnail 将图像等比缩放到缩略图的正方形内容区。
func fitThumbnail(width, height int) (float32, float32) {
	scale := float32(thumbnailSize) / float32(max(width, height))
	return float32(width) * scale, float32(height) * scale
}

// RenderInfoPanel 渲染右上方的文件信息和控制面板。
func RenderInfoPanel(state *UIState, glfwW, glfwH int32) {
	infoH := max(minInfoHeight, float32(glfwH)*0.4)
	ig.SetNextWindowPosV(ig.NewVec2(float32(glfwW-rightPanelWidth), 0), ig.CondAlways, ig.NewVec2(0, 0))
	ig.SetNextWindowSizeV(ig.NewVec2(rightPanelWidth, infoH), ig.CondAlways)

	ig.BeginV("文件信息", nil, ig.WindowFlagsNoMove|ig.WindowFlagsNoResize|ig.WindowFlagsNoCollapse)
	ig.PushTextWrapPos()

	if state.WILFile == nil {
		ig.Text("请在左侧面板")
		ig.Text("选择一个 .wil 文件")
		ig.Separator()
		ig.Text("操作：")
		ig.BulletText("左右方向键：切换图像")
		ig.BulletText("滚轮：缩放预览")
		ig.BulletText("中键拖拽：平移")
		ig.BulletText("ESC：退出")
		ig.PopTextWrapPos()
		ig.End()
		return
	}

	wf := state.WILFile

	// 文件信息
	ig.Text(fmt.Sprintf("标题：%s", wf.Title))
	ig.Text(fmt.Sprintf("图像数：%d", wf.Count))
	ig.Separator()

	// 空图索引同样可以浏览，信息区明确显示空图状态。
	ig.Text(fmt.Sprintf("索引：%d", state.CurrentIdx))
	img := wf.GetImage(state.CurrentIdx)
	hasImage := img != nil && img.RGBA != nil
	if hasImage {
		ig.Text(fmt.Sprintf("尺寸：%d x %d", img.Width, img.Height))
		ig.Text(fmt.Sprintf("热点：(%d, %d)", img.HotX, img.HotY))
	} else {
		ig.Text("空图像")
		ig.Text(" ")
	}
	ig.Separator()

	// 导航

	if ig.Button("<<") {
		if state.CurrentIdx > 0 {
			state.CurrentIdx = 0
			state.GridScrollTo = 0
		}
	}
	ig.SameLine()
	if ig.Button("<") {
		if state.CurrentIdx > 0 {
			state.CurrentIdx--
			state.GridScrollTo = state.CurrentIdx
		}
	}
	ig.SameLine()
	lastIndex := strconv.Itoa(wf.Count - 1)
	ig.Text(fmt.Sprintf("%*d / %s", len(lastIndex), state.CurrentIdx, lastIndex))
	ig.SameLine()
	if ig.Button(">") {
		if state.CurrentIdx < wf.Count-1 {
			state.CurrentIdx++
			state.GridScrollTo = state.CurrentIdx
		}
	}
	ig.SameLine()
	if ig.Button(">>") {
		if state.CurrentIdx < wf.Count-1 {
			state.CurrentIdx = wf.Count - 1
			state.GridScrollTo = state.CurrentIdx
		}
	}
	ig.Separator()

	// 导出反馈放到按钮下一行，并保留到下一次导出或切换文件。
	ig.BeginDisabledV(!hasImage)
	if ig.Button("导出 PNG") {
		dir := filepath.Join(state.DataDir, "export")
		path := filepath.Join(dir, formatIdx(state.CurrentIdx)+".png")
		err := os.MkdirAll(dir, 0755)
		if err == nil {
			err = state.Renderer.ExportPNG(state.CurrentIdx, path)
		}
		state.exportFailed = err != nil
		if err != nil {
			state.exportStatus = "导出失败：" + err.Error()
		} else {
			state.exportStatus = "已导出：" + path
		}
	}
	ig.EndDisabled()
	ig.SameLine()
	if ig.Button("导出全部") {
		dir := filepath.Join(state.DataDir, "export")
		n := 0
		err := os.MkdirAll(dir, 0755)
		if err == nil {
			n, err = state.Renderer.ExportAllPNG(dir)
		}
		state.exportFailed = err != nil
		if err != nil {
			state.exportStatus = "导出失败：" + err.Error()
		} else {
			state.exportStatus = fmt.Sprintf("已导出 %d 张图像", n)
		}
	}
	if state.exportStatus != "" {
		statusColor := ig.NewVec4(0.3, 1, 0.3, 1)
		if state.exportFailed {
			statusColor = ig.NewVec4(1, 0.3, 0.3, 1)
		}
		ig.PushStyleColorVec4(ig.ColText, statusColor)
		ig.TextUnformatted(state.exportStatus)
		ig.PopStyleColor()
	}

	ig.PopTextWrapPos()
	ig.End()
}

const (
	previewMinScale = 0.02 // 缩放下限 2%
	previewMaxScale = 64.0 // 缩放上限 6400%
	previewZoomStep = 1.25 // 每格滚轮的缩放系数
)

// RenderPreviewPanel 渲染右下方的图像预览面板。
// 支持滚轮缩放（以鼠标位置为锚点）和中键拖拽平移；切换图片或文件时重置。
func RenderPreviewPanel(state *UIState, glfwW, glfwH int32) {
	wheelEvents := state.previewWheel
	state.previewWheel = state.previewWheel[:0]
	state.previewMin, state.previewMax = ig.Vec2{}, ig.Vec2{}
	infoH := max(minInfoHeight, float32(glfwH)*0.4)
	previewH := float32(glfwH) - infoH

	ig.SetNextWindowPosV(ig.NewVec2(float32(glfwW-rightPanelWidth), infoH), ig.CondAlways, ig.NewVec2(0, 0))
	ig.SetNextWindowSizeV(ig.NewVec2(rightPanelWidth, previewH), ig.CondAlways)

	// NoScrollbar：缩放/平移后图像超出内容区，不能出现滚动条（否则会抢占滚轮事件）
	ig.BeginV("预览", nil, ig.WindowFlagsNoMove|ig.WindowFlagsNoResize|ig.WindowFlagsNoCollapse|ig.WindowFlagsNoScrollbar|ig.WindowFlagsNoScrollWithMouse)

	if state.WILFile == nil {
		ig.End()
		return
	}

	// 切换文件或图片时重置缩放/平移
	if state.previewWIL != state.CurrentWILName || state.previewIdx != state.CurrentIdx {
		state.previewWIL = state.CurrentWILName
		state.previewIdx = state.CurrentIdx
		state.PreviewScale = 0
		state.PreviewPanX = 0
		state.PreviewPanY = 0
		state.panDragging = false
	}

	wf := state.WILFile

	// 将选中图像显示为 ImGui Image
	if state.CurrentIdx >= 0 && state.CurrentIdx < wf.Count {
		img := wf.GetImage(state.CurrentIdx)
		if img != nil && img.RGBA != nil {
			tex := state.Renderer.GetOrCreateTexture(state.CurrentIdx)
			if tex != 0 {
				avail := ig.ContentRegionAvail()
				contentMin := ig.CursorScreenPos()
				imgW := float32(img.Width)
				imgH := float32(img.Height)

				// 自适应缩放（保持宽高比，上限 4 倍）作为基准
				fitScale := math.Min(float64(avail.X)/float64(imgW), float64(avail.Y)/float64(imgH))
				if fitScale > 4.0 {
					fitScale = 4.0
				}
				scale := state.PreviewScale
				if scale <= 0 {
					scale = fitScale
				}

				contentMax := ig.NewVec2(contentMin.X+avail.X, contentMin.Y+avail.Y)
				state.previewMin, state.previewMax = contentMin, contentMax
				hovered := ig.IsWindowHovered() && ig.IsMouseHoveringRectV(contentMin, contentMax, true)
				// 只接受从预览内容区按下的拖动，移出面板后仍可继续。
				if ig.IsMouseClickedBool(ig.MouseButtonMiddle) {
					state.panDragging = hovered
				} else if !ig.IsMouseDown(ig.MouseButtonMiddle) {
					state.panDragging = false
				}
				if state.panDragging {
					d := ig.MouseDragDeltaV(ig.MouseButtonMiddle, 0)
					state.PreviewPanX += d.X
					state.PreviewPanY += d.Y
					ig.ResetMouseDragDeltaV(ig.MouseButtonMiddle)
				}

				drawW := float32(float64(imgW) * scale)
				drawH := float32(float64(imgH) * scale)
				originX := contentMin.X + (avail.X-drawW)/2 + state.PreviewPanX
				originY := contentMin.Y + (avail.Y-drawH)/2 + state.PreviewPanY

				// 滚轮缩放，锚定鼠标位置：保持鼠标下的图像点不动
				for _, event := range wheelEvents {
					factor := math.Pow(previewZoomStep, event.delta)
					newScale := scale * factor
					if newScale < previewMinScale {
						newScale = previewMinScale
					} else if newScale > previewMaxScale {
						newScale = previewMaxScale
					}
					factor = newScale / scale
					newDrawW := float32(float64(imgW) * newScale)
					newDrawH := float32(float64(imgH) * newScale)
					state.PreviewPanX = event.x - (event.x-originX)*float32(factor) - contentMin.X - (avail.X-newDrawW)/2
					state.PreviewPanY = event.y - (event.y-originY)*float32(factor) - contentMin.Y - (avail.Y-newDrawH)/2
					scale, state.PreviewScale = newScale, newScale
					drawW, drawH = newDrawW, newDrawH
					originX = contentMin.X + (avail.X-drawW)/2 + state.PreviewPanX
					originY = contentMin.Y + (avail.Y-drawH)/2 + state.PreviewPanY
				}

				// 预览图独立于 ImGui 布局绘制，放大和平移不会改变内容尺寸。
				draw := ig.WindowDrawList()
				draw.PushClipRectV(contentMin, contentMax, true)
				texRef := ig.NewTextureRefTextureID(ig.TextureID(tex))
				draw.AddImage(*texRef, ig.NewVec2(originX, originY), ig.NewVec2(originX+drawW, originY+drawH))
				draw.PopClipRect()
			}
		}
	}

	ig.End()
}

// wilCategory 根据文件名为 WIL 文件分类。
func wilCategory(name string) string {
	base := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	switch {
	case base == "hum" || base == "humeffect" || base == "hair" || base == "weapon":
		return "anim"
	case base == "npc" || base == "dragon":
		return "anim"
	case base == "magic" || base == "magic2":
		return "anim"
	case base == "effect" || base == "event":
		return "anim"
	case strings.HasPrefix(base, "mon"):
		return "anim"
	case base == "items" || base == "stateitem" || base == "dnitems":
		return "static"
	case base == "prguse" || base == "prguse2" || base == "prguse3":
		return "static"
	case base == "chrsel" || base == "mmap" || base == "magicon":
		return "static"
	case base == "tiles" || base == "smtiles":
		return "static"
	case strings.HasPrefix(base, "objects"):
		return "mixed"
	default:
		return "unknown"
	}
}
