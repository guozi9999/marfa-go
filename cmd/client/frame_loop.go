// 本文件控制游戏客户端的帧循环与帧率上限。
package main

import (
	"runtime"
	"time"

	"github.com/go-gl/glfw/v3.4/glfw"
)

// runClientFrames 处理输入、更新和绘制。
// 窗口已启用垂直同步（SwapInterval(1)）：在 60Hz 显示器上 SwapBuffers 自身就会阻塞约
// 16.6ms，此时不再额外休眠，避免微小相位漂移跨过下一次 VSync 窗口掉到 30 FPS。
// 仅当高刷屏或驱动关闭垂直同步导致单帧明显快于 60Hz（<14ms）时，才将剩余时间拆成
// 短休眠保底锁到 60 FPS。
func runClientFrames(window *glfw.Window, update func(dt float64), render func()) {
	const (
		frameInterval  = 1.0 / 60.0
		vsyncThreshold = 0.014 // 超过 14ms 说明已受 60Hz 垂直同步节流，不再补眠
	)
	previousFrame := glfw.GetTime()
	for !window.ShouldClose() {
		frameStart := glfw.GetTime()
		dt := frameStart - previousFrame
		previousFrame = frameStart

		glfw.PollEvents()
		update(dt)
		render()
		window.SwapBuffers()

		if glfw.GetTime()-frameStart >= vsyncThreshold {
			continue
		}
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
