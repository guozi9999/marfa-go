// 单行输入框处理字符、焦点和可见文本的绘制。
package main

import (
	"time"
	"unicode/utf8"

	"github.com/guozi9999/marfago/internal/engine"
)

// EditBox — 单行文本输入控件, 移植自 Delphi TEdit 用法
// (EdDlgEdit FState.pas:656-667, 聊天 EdChat PlayScn.pas:427-440)。
// 通过 UIManager 获取焦点; 处理字符输入及 Backspace/Enter/Esc。
type EditBox struct {
	Ctrl    *UIControl
	gl      *engine.GLState
	text    *engine.TextRenderer
	Text    string
	MaxLen  int  // 字符数
	Masked  bool // true 时显示 *** 代替明文
	OnEnter func(text string)
	OnEsc   func()
}

func NewEditBox(gl *engine.GLState, text *engine.TextRenderer, name string, w, h int) *EditBox {
	e := &EditBox{gl: gl, text: text, MaxLen: 80}
	e.Ctrl = NewUIControl(name, KindControl)
	e.Ctrl.Width = w
	e.Ctrl.Height = h
	e.Ctrl.EnableFocus = true
	e.Ctrl.OnChar = func(c *UIControl, ch rune) {
		if ch < 32 || ch == 127 {
			return
		}
		if utf8.RuneCountInString(e.Text) >= e.MaxLen {
			return
		}
		e.Text += string(ch)
	}
	e.Ctrl.OnKeyDown = func(c *UIControl, key int) {
		switch key {
		case keyBackspace:
			if len(e.Text) > 0 {
				_, size := utf8.DecodeLastRuneInString(e.Text)
				e.Text = e.Text[:len(e.Text)-size]
			}
		case keyEnter, keyKPEnter:
			if e.OnEnter != nil {
				e.OnEnter(e.Text)
			}
		case keyEscape:
			if e.OnEsc != nil {
				e.OnEsc()
			}
		}
	}
	e.Ctrl.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		e.paint(proj)
	}
	return e
}

func (e *EditBox) Clear() { e.Text = "" }

func (e *EditBox) paint(proj [16]float32) {
	if e.gl == nil || e.text == nil {
		return
	}
	x, y := float32(e.Ctrl.AbsX()), float32(e.Ctrl.AbsY())
	w, h := float32(e.Ctrl.Width), float32(e.Ctrl.Height)
	e.gl.DrawQuadColor(x, y, w, h, 0, 0, 0, 0.6, proj)

	display := e.Text
	if e.Masked {
		runes := []rune(display)
		masked := make([]rune, len(runes))
		for i := range runes {
			masked[i] = '*'
		}
		display = string(masked)
	}
	focused := gActiveUI != nil && gActiveUI.Focused == e.Ctrl
	if focused {
		// 向 IME 平台层通告输入框位置 (候选窗/组合窗定位)。
		notifyTextInputRect(int(x), int(y), int(w), int(h))
	}
	// 输入内容保留完整值，绘制时只显示靠近行末光标的部分。
	preedit := ""
	limit := e.Ctrl.Width - 8
	if focused {
		preedit = imePreedit
		limit -= e.text.MeasureText("|")
	}
	display, preedit = visibleInputTail(display, preedit, limit, e.text.MeasureChar)

	ty := y + (h-float32(e.text.LineHeight()))/2
	e.text.DrawText(display, x+4, ty, 1, 1, 1, 1, proj)
	cursorX := x + 4 + float32(e.text.MeasureText(display))
	if preedit != "" {
		// 用暖色标记 Windows 输入法尚未提交的组合文本。
		e.text.DrawText(preedit, cursorX, ty, 1, 1, 0.6, 1, proj)
		cursorX += float32(e.text.MeasureText(preedit))
	}
	if focused && time.Now().UnixMilli()%1000 < 500 {
		e.text.DrawText("|", cursorX, ty, 1, 1, 1, 1, proj)
	}
}

// visibleInputTail 按同一宽度预算保留输入与预编辑的行尾，并保留各自的绘制颜色。
func visibleInputTail(text, preedit string, width int, measure func(rune) int) (string, string) {
	start := editVisibleStart(text+preedit, width, measure)
	if start <= len(text) {
		return text[start:], preedit
	}
	return "", preedit[start-len(text):]
}

// editVisibleStart 返回能放入可用宽度的最长行尾文本起点，保持 UTF-8 边界。
func editVisibleStart(text string, width int, measure func(rune) int) int {
	start := len(text)
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:start])
		width -= measure(r)
		if width < 0 {
			break
		}
		start -= size
	}
	return start
}
