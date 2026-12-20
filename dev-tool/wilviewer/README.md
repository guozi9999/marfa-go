# wilviewer — WIL 资源查看器

基于 OpenGL 3.3 + GLFW + ImGui 的 `.wil` / `.wix` 图像资源查看器，提供缩略图网格、单张预览和 PNG 导出。

## 用法

在仓库根目录执行：

```bash
go run -tags x11 ./dev-tool/wilviewer <资源目录>
```

- `<资源目录>`：包含 `.wil` / `.wix` 文件的目录，例如 `asset/client/Data`

Linux 下必须带 `-tags x11`；Windows 下加不加均可。需要 CGO、C 编译器及 OpenGL/GLFW 系统依赖（见仓库根目录 README）。

## 功能

- 左栏列出目录中的 WIL 文件，按文件类型着色分类（动画 / 静态 / 混合 / 未知）
- 中栏缩略图网格浏览全部图像
- 右栏显示标题、图像数、当前索引、尺寸、热点，并提供 `<<` `<` `>` `>>` 导航
- `Export PNG` 导出当前图像，`Export All` 导出全部图像
- 预览区支持滚轮缩放、中键拖拽平移；左右方向键切换图像；`ESC` 退出

启动时调用 `wil.SetCacheLimit(0)` 关闭 WIL 字节预算淘汰，避免缩略图网格每帧重解码抖动；浏览大目录时内存占用会相应升高。

## 文件结构

| 文件 | 说明 |
| --- | --- |
| `main.go` | 窗口创建、输入处理与主循环 |
| `renderer.go` | WIL 纹理加载与绘制 |
| `ui.go` | 左栏文件列表、缩略图网格、信息栏、预览与导出 |

## 构建与测试

```bash
go build -tags x11 -o wilviewer.exe ./dev-tool/wilviewer
go test -tags x11 ./dev-tool/wilviewer -count=1
```
