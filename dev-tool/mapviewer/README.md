# mapviewer — 地图查看器

基于 OpenGL 3.3 + GLFW + ImGui 的地图查看器，用于查看 `.map` 文件的三层地图渲染、碰撞、网格和小地图。

## 用法

在仓库根目录执行：

```bash
go run -tags x11 ./dev-tool/mapviewer <地图文件> [资源目录]
```

- `<地图文件>`：`.map` 文件路径，例如 `asset/client/Map/0.map`
- `[资源目录]`：包含 `Tiles.wil`、`SmTiles.wil`、`Objects.wil` 的目录，默认 `asset/client/Data`

Linux 下必须带 `-tags x11`；Windows 下加不加均可。需要 CGO、C 编译器及 OpenGL/GLFW 系统依赖（见仓库根目录 README）。

## 操作

| 操作 | 功能 |
| --- | --- |
| 中键拖拽 | 平移地图 |
| 滚轮 | 以光标为中心缩放 |
| W/A/S/D 或方向键 | 移动视角 |
| `G` | 切换网格（光标需在地图视口内） |
| `PageDown` / `]` | 同目录下一张 `.map`（按文件名排序） |
| `PageUp` / `[` | 同目录上一张 `.map` |
| 左键点击 | 锁定/解锁格子 |
| `ESC` | 退出 |

右侧面板提供背景 / 中层 / 前景 / 碰撞 / 网格图层开关、地图尺寸和悬停 / 锁定格子的信息；小地图窗口支持点击跳转。

## 文件结构

| 文件 | 说明 |
| --- | --- |
| `main.go` | 窗口创建、输入处理与主循环 |
| `camera.go` | 相机平移、缩放与坐标换算 |
| `glstate.go` | OpenGL 状态与正交投影（本工具自有的 Y-down 投影） |
| `shader.go` | 着色器 |
| `renderer.go` | 三层地图渲染、区域与格子高亮 |
| `minimap.go` | 小地图 FBO 渲染 |
| `ui.go` | ImGui 菜单、右栏与小地图窗口 |

## 构建与测试

```bash
go build -tags x11 -o mapviewer.exe ./dev-tool/mapviewer
go test -tags x11 ./dev-tool/mapviewer -count=1
```
