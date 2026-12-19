// 本文件把客户端输入区域和预编辑文本连接到平台输入法。
package main

import "github.com/guozi9999/marfago/internal/engine"

// IME 桥接。GLFW 无原生 IME API, 文本输入分两层:
//   - 已提交字符: 所有平台经 char 回调送达 (X11 走 XIM, Wayland 走
//     text-input-v3, Windows 走 WM_CHAR);
//   - 预编辑串与候选窗定位: 仅 Windows 平台层支持 (IMM32,
//     internal/engine/ime_windows.go), 其他平台 imePreedit 恒为空。

// mainWindow 在 main() 里设置, 供桥接函数访问引擎窗口。
var mainWindow *engine.Window

// imePreedit 是当前预编辑 (组合中) 文本, imePreeditCursor 是其光标
// 偏移 (rune)。由主循环每帧从引擎窗口刷新。
var imePreedit string
var imePreeditCursor int

// imeRefresh 读取平台当前的预编辑状态。
func imeRefresh() {
	if mainWindow == nil {
		return
	}
	imePreedit, imePreeditCursor = mainWindow.Preedit()
}

// notifyTextInputRect 向平台层通告当前输入框位置, 用于候选窗/组合窗
// 定位。输入为逻辑 800×600 坐标, 内部换算为窗口像素。
func notifyTextInputRect(x, y, w, h int) {
	textInputRect = [4]int{x, y, w, h}
}

var textInputRect [4]int // 本帧最上层活动输入区的逻辑坐标。

// applyTextInputRect 在绘制完成后提交最上层输入区，没有活动输入区时传空矩形。
func applyTextInputRect(window *engine.Window) {
	x, y, w, h := textInputRect[0], textInputRect[1], textInputRect[2], textInputRect[3]
	textInputRect = [4]int{}
	if window == nil || winW <= 0 || winH <= 0 {
		return
	}
	left, top := x*winW/ScreenWidth, y*winH/ScreenHeight
	window.SetTextInputRect(left, top, (x+w)*winW/ScreenWidth-left, (y+h)*winH/ScreenHeight-top)
}
