# wildiag — WIL 单图诊断工具

命令行工具，读取 `.wil` / `.wix` 中指定索引的图像，打印尺寸与热点坐标并导出为 PNG，用于排查资源索引、偏移或尺寸问题。

## 用法

在仓库根目录执行：

```bash
go run ./dev-tool/wildiag <wil 文件路径> <图像索引> [输出 PNG 路径]
```

- `<wil 文件路径>`：`.wil` 文件路径，例如 `asset/client/Data/Prguse.wil`
- `<图像索引>`：从 0 开始的图像索引
- `[输出 PNG 路径]`：省略时输出到当前目录的 `diag_<索引>.png`

示例：

```bash
go run ./dev-tool/wildiag asset/client/Data/Prguse.wil 380 prguse_380.png
```

输出示例：

```text
Image 380: 256x359 HotX=0 HotY=0
saved to prguse_380.png
```

## 说明

- 只依赖 `internal/wil`，不依赖 OpenGL / GLFW，无需 `-tags x11`
- 图像为空时会打印提示并退出

## 构建

```bash
go build -o wildiag.exe ./dev-tool/wildiag
```
