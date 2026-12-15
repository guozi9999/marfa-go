//go:build windows

// 本文件按 800×600 客户端的文本焦点切换 Windows 输入法上下文。
package main

import (
	"syscall"
	"unsafe"

	"github.com/go-gl/glfw/v3.4/glfw"
)

var (
	immAssociateContextEx = syscall.NewLazyDLL("imm32.dll").NewProc("ImmAssociateContextEx")
	windowIMEEnabled      = true // GLFW 创建窗口时使用系统默认输入法上下文。
)

// setWindowIME 只在文本输入区激活时关联默认上下文，避免拼音吞掉游戏快捷键。
func setWindowIME(window *glfw.Window, enabled bool) {
	if windowIMEEnabled == enabled {
		return
	}
	const iaceDefault = 0x10
	var flags uintptr
	if enabled {
		flags = iaceDefault
	}
	ok, _, _ := immAssociateContextEx.Call(uintptr(unsafe.Pointer(window.GetWin32Window())), 0, flags)
	if ok != 0 {
		windowIMEEnabled = enabled
	}
}
