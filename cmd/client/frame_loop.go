// 本文件控制游戏客户端的帧循环与帧率上限。
package main

import (
	"runtime"
	"time"

	"github.com/go-gl/glfw/v3.4/glfw"
)

// runClientFrames 处理输入、更新和绘制。垂直同步较快返回时，将剩余等待拆成短休眠，
// 在接近帧截止时间时让出处理器，减少一次休眠跨过下一帧的情况。
func runClientFrames(window *glfw.Window, update func(dt float64), render func()) {
	const frameInterval = 1.0 / 60.0
	previousFrame := glfw.GetTime()
	for !window.ShouldClose() {
		frameStart := glfw.GetTime()
		dt := frameStart - previousFrame
		previousFrame = frameStart

		glfw.PollEvents()
		update(dt)
		render()
		window.SwapBuffers()

		for elapsed := glfw.GetTime() - frameStart; elapsed < frameInterval; elapsed = glfw.GetTime() - frameStart {
			remaining := time.Duration((frameInterval - elapsed) * float64(time.Second))
			if remaining > 2*time.Millisecond {
				time.Sleep(min(remaining-time.Millisecond, 3*time.Millisecond))
			} else {
				runtime.Gosched()
			}
		}
	}
}
