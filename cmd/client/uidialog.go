// 本文件实现游戏内模态消息框和输入框。
package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pyq0109/mirgo/internal/engine"
)

// DialogBox — 移植自 DMsgDlg (FState.pas:1938-2158)。非阻塞: 结果
// 通过回调返回 (Delphi 的阻塞消息循环 :2098-2117 在 GLFW 下无法运行)。
// 多按钮按原版顺序从右向左排列 (:2060-2083)，Enter/Esc 语义同
// DMsgDlgKeyDown (:2139-2158)。
type ModalResult int

const (
	MrNone ModalResult = iota
	MrOk
	MrYes
	MrNo
	MrCancel
)

// 对话框尺寸 (FState.pas:2002-2042): 小 [381], 标准 [360], 高 [380]。
const (
	DlgSmall  = 0
	DlgNormal = 1
	DlgTall   = 2
)

var dialogImages = map[int]int{DlgSmall: ImgModalSmall, DlgNormal: ImgModalNormal, DlgTall: ImgModalTall}

// dialogButtonLayout 给出各尺寸对话框的按钮锚点 (最右按钮左边缘, 顶部)
// (FState:2002-2042)。
var dialogButtonLayout = map[int]struct{ lx, ly int }{
	DlgSmall:  {0, 60}, // 单按钮居中，顶部留给正文
	DlgNormal: {324, 126},
	DlgTall:   {105, 305},
}

// dialogMsgLayout 给出各尺寸对话框的消息文本起点 (左上角, 相对窗口)
// (FState.pas:2010-2037)。
var dialogMsgLayout = map[int]struct{ lx, ly int }{
	DlgSmall:  {14, 14},
	DlgNormal: {39, 38},
	DlgTall:   {23, 20},
}

// dialogButtonOrder 是固定的从右向左排列顺序, 与调用方按钮集无关
// (FState:2060-2083: Cancel, No, Yes, Ok)。
var dialogButtonOrder = []ModalResult{MrCancel, MrNo, MrYes, MrOk}

var dialogButtonImages = map[ModalResult]int{
	MrOk:     ImgModalOk,     // 361 (+1 = 362 按下态)
	MrYes:    ImgModalYes,    // 363 (+1 = 364)
	MrNo:     ImgModalNo,     // 367 (+1 = 368)
	MrCancel: ImgModalCancel, // 365 (+1 = 366)
}

type DialogBox struct {
	scene    *PlayScene
	win      *UIControl
	msgLines []string
	buttons  []ModalResult
	edit     *EditBox // 输入模式下非 nil (Delphi mbAbort 对话框)
	onResult func(mr ModalResult, text string)
	done     bool
}

// complete 只允许执行一次。Delphi 的阻塞消息循环天然单次
// (FState.pas:2098-2117); Go 非阻塞实现里, onResult 携带网络动作
// (丢金币/交易改金/行会操作), 任何残余的双触发路径都会造成重复发送。
func (d *DialogBox) complete(mr ModalResult) {
	if d.done {
		return
	}
	d.done = true
	text := ""
	if d.edit != nil {
		text = d.edit.Text
	}
	d.scene.ui.CloseModal(d.win)
	if d.onResult != nil {
		d.onResult(mr, text)
	}
}

// handleKey 对应 DMsgDlgKeyDown (FState.pas:2139-2158): 仅有单个
// Ok/Yes 时 Enter 确认; 有 Cancel 时 Esc 取消。
func (d *DialogBox) handleKey(key int) bool {
	has := func(mr ModalResult) bool {
		for _, b := range d.buttons {
			if b == mr {
				return true
			}
		}
		return false
	}
	switch key {
	case keyEnter, keyKPEnter:
		if len(d.buttons) == 1 && has(MrOk) {
			d.complete(MrOk)
			return true
		}
		if len(d.buttons) == 1 && has(MrYes) {
			d.complete(MrYes)
			return true
		}
	case keyEscape:
		if has(MrCancel) {
			d.complete(MrCancel)
			return true
		}
	}
	return false
}

// showDialog 构建并显示模态框。inputMode 添加居中编辑框
// (Delphi EdDlgEdit, :2086-2095); 结果文本随 MrOk 返回。
func showDialog(scene *PlayScene, size int, msg string, buttons []ModalResult, inputMode bool, onResult func(ModalResult, string)) *DialogBox {
	if _, ok := dialogImages[size]; !ok {
		size = DlgNormal
	}
	if (size == DlgSmall && inputMode) || (size == DlgTall && len(buttons) >= 3) {
		size = DlgNormal
	}
	d := &DialogBox{scene: scene, buttons: buttons, onResult: onResult}
	win := NewUIControl("DMsgDlg", KindWindow)
	win.Floating = true // DMessageDlg 设置 Floating := TRUE (:2045)
	lineHeight := 14
	if scene.text != nil {
		lineHeight = max(lineHeight, scene.text.LineHeight())
	}
	for {
		// 按当前资源的底图宽度换行，左右保留相同边距。
		switch size {
		case DlgSmall:
			win.Width, win.Height = 188, 105
		case DlgTall:
			win.Width, win.Height = 256, 359
		default:
			win.Width, win.Height = 452, 179
		}
		win.SetImgIndex(scene.resources.Prguse, dialogImages[size])
		ml := dialogMsgLayout[size]
		d.msgLines = wrapDialogText(scene.text, msg, win.Width-2*ml.lx)
		if size != DlgSmall || (len(buttons) <= 1 && ml.ly+len(d.msgLines)*lineHeight+4 <= dialogButtonLayout[size].ly) {
			break
		}
		// 小框容不下正文和按钮时使用标准框，避免正文侵入按钮区。
		size = DlgNormal
	}
	img := dialogImages[size]
	ml := dialogMsgLayout[size]
	textBottom := dialogButtonLayout[size].ly
	if inputMode {
		textBottom = min(textBottom, win.Height/2-20)
	}
	var visibleLines func() []string
	win.OnKeyDown = func(c *UIControl, key int) { d.handleKey(key) }
	win.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		scene.ui.BlitImage(scene.resources.Prguse, img, c.AbsX(), c.AbsY(), proj)
		if scene.text == nil {
			return
		}
		y := c.AbsY() + ml.ly
		for _, ln := range visibleLines() {
			scene.text.DrawTextOutline(ln, float32(c.AbsX()+ml.lx), float32(y),
				1, 1, 1, 1, 0, 0, 0, 1, proj)
			y += lineHeight
		}
	}
	d.win = win

	// 按钮: 固定 Cancel→No→Yes→Ok 排列顺序, 从对应尺寸锚点起
	// 从右向左, 步长 110px (FState:2060-2083)。
	layout := dialogButtonLayout[size]
	ordered := make([]ModalResult, 0, len(buttons))
	for _, mr := range dialogButtonOrder {
		for _, b := range buttons {
			if b == mr {
				ordered = append(ordered, mr)
				break
			}
		}
	}
	lx, ly := layout.lx, layout.ly
	step := 110
	if size == DlgTall && len(ordered) > 1 {
		step = (win.Width - 80) / (len(ordered) - 1)
		lx = win.Width - 80
	}
	for _, mr := range ordered {
		btnImg := dialogButtonImages[mr]
		btn := NewUIControl("DMsgDlgBtn", KindButton)
		btn.Width, btn.Height = 80, 34
		btn.SetImgIndex(scene.resources.Prguse, btnImg)
		btn.Left = lx
		btn.Top = ly
		if size == DlgSmall {
			btn.Left = (win.Width - btn.Width) / 2
		}
		btn.FaceIndex = btnImg
		result := mr
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			idx := c.FaceIndex
			if c.Downed {
				idx++ // 弹起/按下图片对惯例 (DWinCtl TDButton)
			}
			scene.ui.BlitImage(scene.resources.Prguse, idx, c.AbsX(), c.AbsY(), proj)
		}
		btn.OnClick = func(c *UIControl, x, y int) { d.complete(result) }
		win.AddChild(btn)
		lx -= step
	}

	if inputMode {
		// 宽度 = 窗口宽 - 170, 水平居中 (x=85), 垂直居中偏上 10px,
		// 相对窗口定位 (FState.pas:2089-2094)。
		edit := NewEditBox(scene.gl, scene.text, "EdDlgEdit", win.Width-170, 20)
		edit.MaxLen = 30 // 对应 EdDlgEdit.MaxLength := 30 (:662)
		edit.Ctrl.Left = (win.Width - edit.Ctrl.Width) / 2
		edit.Ctrl.Top = win.Height/2 - edit.Ctrl.Height/2 - 10
		edit.OnEnter = func(text string) { d.complete(MrOk) }
		edit.OnEsc = func() {
			for _, b := range d.buttons {
				if b == MrCancel {
					d.complete(MrCancel)
					return
				}
			}
		}
		win.AddChild(edit.Ctrl)
		d.edit = edit
	}

	// 居中并显示 (FState.pas:2050-2051)。
	win.Left = (ScreenWidth - win.Width) / 2
	win.Top = (ScreenHeight - win.Height) / 2

	visibleLines = addDialogPages(win, scene.gl, scene.text, d.msgLines, ml.ly, textBottom, lineHeight)
	scene.ui.ShowModal(win)
	if d.edit != nil {
		scene.ui.SetFocus(d.edit.Ctrl)
	}
	return d
}

// ShowConfirm 显示消息框; cb 接收所选按钮。
func ShowConfirm(scene *PlayScene, msg string, buttons []ModalResult, size int, cb func(ModalResult)) {
	showDialog(scene, size, msg, buttons, false, func(mr ModalResult, _ string) {
		if cb != nil {
			cb(mr)
		}
	})
}

// ShowInput 显示数字/文本输入框 (Delphi mbAbort 对话框)。取消时
// cb 收到 ok=false。
func ShowInput(scene *PlayScene, msg string, cb func(ok bool, text string)) {
	showDialog(scene, DlgNormal, msg, []ModalResult{MrOk, MrCancel}, true, func(mr ModalResult, text string) {
		if cb != nil {
			cb(mr == MrOk, text)
		}
	})
}

// addDialogPages 为超出正文区的文本添加页码导航，并返回当前可绘制行。
func addDialogPages(win *UIControl, gl *engine.GLState, text *engine.TextRenderer, lines []string, top, bottom, lineHeight int) func() []string {
	if len(lines)*lineHeight <= bottom-top-4 {
		return func() []string { return lines }
	}
	const navHeight = 16
	rows := max(1, (bottom-top-navHeight-6)/lineHeight)
	pages := (len(lines) + rows - 1) / rows
	page := 0
	for i, label := range []string{"上页", "下页"} {
		delta := 2*i - 1
		btn := NewUIControl("DMessagePage", KindButton)
		btn.Left, btn.Top = win.Width/2-59+i*76, bottom-navHeight-2
		btn.Width, btn.Height = 42, navHeight
		btn.OnClick = func(c *UIControl, x, y int) { page = max(0, min(page+delta, pages-1)) }
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			x, y := float32(c.AbsX()), float32(c.AbsY())
			gl.DrawQuadColor(x, y, float32(c.Width), float32(c.Height), 0.25, 0.21, 0.17, 1, proj)
			if text != nil {
				text.DrawText(label, x+float32(c.Width-text.MeasureText(label))/2, y+2, 1, 1, 0.85, 1, proj)
				if delta < 0 {
					counter := fmt.Sprintf("%d/%d", page+1, pages)
					text.DrawText(counter, x+59-float32(text.MeasureText(counter))/2, y+2, 1, 1, 0.85, 1, proj)
				}
			}
		}
		win.AddChild(btn)
	}
	return func() []string { return lines[page*rows : min((page+1)*rows, len(lines))] }
}

// wrapDialogText 按 '\' 分割 msg (Delphi 硬换行, :2317-2323) 并在
// maxWidth 像素处折行。
func wrapDialogText(text *engine.TextRenderer, msg string, maxWidth int) []string {
	measure := func(line string) int { return utf8.RuneCountInString(line) * 12 }
	if text != nil {
		measure = text.MeasureText
	}
	var out []string
	for _, segment := range strings.Split(msg, "\\") {
		start := 0
		for offset := 0; offset < len(segment); {
			_, size := utf8.DecodeRuneInString(segment[offset:])
			end := offset + size
			if offset > start && measure(segment[start:end]) > maxWidth {
				out = append(out, segment[start:offset])
				start = offset
			}
			offset = end
		}
		out = append(out, segment[start:])
	}
	return out
}
