//go:build !windows

// 本文件保留非 Windows 平台由 GLFW 管理输入法的行为。
package main

import "github.com/go-gl/glfw/v3.4/glfw"

// setWindowIME 在非 Windows 平台不切换输入法上下文。
func setWindowIME(_ *glfw.Window, _ bool) {}
