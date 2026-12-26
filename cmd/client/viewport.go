package main

// winW, winH 跟踪实际窗口像素尺寸，仅用于鼠标坐标缩放。
// 逻辑坐标始终使用 ScreenWidth/ScreenHeight。
var winW, winH = ScreenWidth, ScreenHeight
