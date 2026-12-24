// 本文件封装 OpenGL 纹理和四边形绘制。
package engine

import (
	"fmt"
	"image"
	"strings"
	"unsafe"

	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/guozi9999/marfago/internal/log"
)

// GLState 保存用于渲染的 OpenGL 资源。
type GLState struct {
	TextureShader *TextureShader
	ColorShader   *ColorShader
	VAO           uint32
	VBO           uint32
	WhiteTex      uint32

	// 当前视口（帧缓冲像素，由 SetViewport 更新）。
	ViewX, ViewY, ViewW, ViewH int32

	scissorStack [][4]int32

	// 渲染状态缓存：跳过连续绘制四边形时的重复 OpenGL/CGO 调用。
	stateValid  bool
	activeTex0  bool
	boundProg   uint32
	boundVAO    uint32
	boundTex    uint32
	hasProj     bool
	lastProj    [16]float32
	hasUV       bool
	lastUVScale [2]float32
	lastUVOff   [2]float32
	hasUseTex   bool
	lastUseTex  int32
	hasColor    bool
	lastColor   [4]float32
}

// NewGLState 初始化 OpenGL 资源。
func NewGLState() (*GLState, error) {
	texShader, err := NewTextureShader()
	if err != nil {
		return nil, err
	}
	colorShader, err := NewColorShader()
	if err != nil {
		return nil, err
	}

	// 单位四边形 VBO：每个顶点 pos(2) + uv(2)，共 6 个顶点
	vertices := []float32{
		0, 0, 0, 0,
		1, 0, 1, 0,
		1, 1, 1, 1,
		0, 0, 0, 0,
		1, 1, 1, 1,
		0, 1, 0, 1,
	}

	var vao, vbo uint32
	gl.GenVertexArrays(1, &vao)
	gl.GenBuffers(1, &vbo)

	gl.BindVertexArray(vao)
	gl.BindBuffer(gl.ARRAY_BUFFER, vbo)
	gl.BufferData(gl.ARRAY_BUFFER, len(vertices)*4, unsafe.Pointer(&vertices[0]), gl.STATIC_DRAW)

	// a_pos
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointerWithOffset(0, 2, gl.FLOAT, false, 4*4, 0)
	// a_uv
	gl.EnableVertexAttribArray(1)
	gl.VertexAttribPointerWithOffset(1, 2, gl.FLOAT, false, 4*4, 2*4)

	gl.BindVertexArray(0)

	// 白色 1x1 纹理
	var whiteTex uint32
	gl.GenTextures(1, &whiteTex)
	gl.BindTexture(gl.TEXTURE_2D, whiteTex)
	white := []byte{255, 255, 255, 255}
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 1, 1, 0, gl.RGBA, gl.UNSIGNED_BYTE, unsafe.Pointer(&white[0]))
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)

	return &GLState{
		TextureShader: texShader,
		ColorShader:   colorShader,
		VAO:           vao,
		VBO:           vbo,
		WhiteTex:      whiteTex,
	}, nil
}

// InvalidateState 清空缓存的 OpenGL 绑定状态；外部代码直接切换 shader/VAO/纹理后调用。
func (s *GLState) InvalidateState() {
	s.stateValid = false
	s.activeTex0 = false
	s.boundProg = 0
	s.boundVAO = 0
	s.boundTex = 0
	s.hasProj = false
	s.hasUV = false
	s.hasUseTex = false
	s.hasColor = false
}

var uploadCount int

// UploadTexture 将 *image.RGBA 上传为 OpenGL 纹理。
func (s *GLState) UploadTexture(img *image.RGBA) uint32 {
	var tex uint32
	gl.GenTextures(1, &tex)
	if !s.activeTex0 {
		gl.ActiveTexture(gl.TEXTURE0)
		s.activeTex0 = true
	}
	gl.BindTexture(gl.TEXTURE_2D, tex)
	s.boundTex = tex
	gl.PixelStorei(gl.UNPACK_ALIGNMENT, 1)
	w := int32(img.Bounds().Dx())
	h := int32(img.Bounds().Dy())
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8,
		w, h,
		0, gl.RGBA, gl.UNSIGNED_BYTE, unsafe.Pointer(&img.Pix[0]))
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
	uploadCount++
	if uploadCount <= 20 {
		// 采样首行和末行的 alpha 值
		iw := img.Bounds().Dx()
		ih := img.Bounds().Dy()
		var firstAlphas strings.Builder
		for x := 0; x < iw && x < 8; x++ {
			off := x * 4
			fmt.Fprintf(&firstAlphas, "%d ", img.Pix[off+3])
		}
		var lastAlphas strings.Builder
		if ih > 0 {
			lastRow := (ih - 1) * iw * 4
			for x := 0; x < iw && x < 8; x++ {
				off := lastRow + x*4
				fmt.Fprintf(&lastAlphas, "%d ", img.Pix[off+3])
			}
		}
		stride := img.Stride
		log.Logf(log.LevelInfo, "GL", "UploadTexture #%d tex=%d %dx%d stride=%d pixLen=%d firstRow_A=[%s] lastRow_A=[%s]",
			uploadCount, tex, w, h, stride, len(img.Pix), firstAlphas.String(), lastAlphas.String())
	}
	return tex
}

// DeleteTexture 删除一个 OpenGL 纹理。
func (s *GLState) DeleteTexture(id uint32) {
	if id != 0 {
		if s.boundTex == id {
			s.boundTex = 0
		}
		gl.DeleteTextures(1, &id)
	}
}

// SetViewport 设置 GL 视口并记录下来（用于裁剪计算）。
func (s *GLState) SetViewport(x, y, w, h int32) {
	s.ViewX, s.ViewY, s.ViewW, s.ViewH = x, y, w, h
	gl.Viewport(x, y, w, h)
	s.InvalidateState()
}

// PushScissor 启用一个裁剪矩形。坐标相对于当前视口自上而下。
// 在帧缓冲被缩放（HiDPI）时仍按逻辑 800x600 绘制 UI 的调用方，
// 必须自行把逻辑像素换算为视口像素：pix = logical * ViewW / 800。
func (s *GLState) PushScissor(x, y, w, h int32) {
	s.scissorStack = append(s.scissorStack, [4]int32{x, y, w, h})
	gl.Enable(gl.SCISSOR_TEST)
	gl.Scissor(s.ViewX+x, s.ViewY+s.ViewH-y-h, w, h)
}

// PopScissor 恢复上一个裁剪矩形，或禁用裁剪。
func (s *GLState) PopScissor() {
	if len(s.scissorStack) == 0 {
		gl.Disable(gl.SCISSOR_TEST)
		return
	}
	s.scissorStack = s.scissorStack[:len(s.scissorStack)-1]
	if len(s.scissorStack) == 0 {
		gl.Disable(gl.SCISSOR_TEST)
		return
	}
	r := s.scissorStack[len(s.scissorStack)-1]
	gl.Scissor(s.ViewX+r[0], s.ViewY+s.ViewH-r[1]-r[3], r[2], r[3])
}

func (s *GLState) bindTexture(texID uint32) {
	target := texID
	if target == 0 {
		target = s.WhiteTex
	}
	if !s.activeTex0 {
		gl.ActiveTexture(gl.TEXTURE0)
		s.activeTex0 = true
	}
	if !s.stateValid || s.boundTex != target {
		gl.BindTexture(gl.TEXTURE_2D, target)
		s.boundTex = target
	}
}

func (s *GLState) setModel(x, y, w, h float32, proj [16]float32) {
	if !s.stateValid || s.boundProg != s.TextureShader.ID {
		gl.UseProgram(s.TextureShader.ID)
		s.boundProg = s.TextureShader.ID
		s.hasProj = false
		s.hasUV = false
		s.hasUseTex = false
		s.hasColor = false
	}
	if !s.stateValid || s.boundVAO != s.VAO {
		gl.BindVertexArray(s.VAO)
		s.boundVAO = s.VAO
	}
	s.stateValid = true
	if !s.hasProj || s.lastProj != proj {
		gl.UniformMatrix4fv(s.TextureShader.ProjLoc, 1, false, &proj[0])
		s.lastProj = proj
		s.hasProj = true
	}
	model := [16]float32{
		w, 0, 0, 0,
		0, h, 0, 0,
		0, 0, 1, 0,
		x, y, 0, 1,
	}
	gl.UniformMatrix4fv(s.TextureShader.ModelLoc, 1, false, &model[0])
}

func (s *GLState) setQuadParams(uvSX, uvSY, uvOX, uvOY float32, useTex int32, r, g, b, a float32) {
	uvScale := [2]float32{uvSX, uvSY}
	uvOff := [2]float32{uvOX, uvOY}
	if !s.hasUV || s.lastUVScale != uvScale || s.lastUVOff != uvOff {
		gl.Uniform2f(s.TextureShader.UVScaleLoc, uvSX, uvSY)
		gl.Uniform2f(s.TextureShader.UVOffLoc, uvOX, uvOY)
		s.lastUVScale = uvScale
		s.lastUVOff = uvOff
		s.hasUV = true
	}
	if !s.hasUseTex || s.lastUseTex != useTex {
		gl.Uniform1i(s.TextureShader.UseTexLoc, useTex)
		s.lastUseTex = useTex
		s.hasUseTex = true
	}
	col := [4]float32{r, g, b, a}
	if !s.hasColor || s.lastColor != col {
		gl.Uniform4f(s.TextureShader.ColorLoc, r, g, b, a)
		s.lastColor = col
		s.hasColor = true
	}
}

// DrawQuad 在 (x, y) 处绘制尺寸为 (w, h) 的带纹理四边形。
func (s *GLState) DrawQuad(texID uint32, x, y, w, h float32, proj [16]float32) {
	s.setModel(x, y, w, h, proj)
	s.setQuadParams(1, 1, 0, 0, 1, 1, 1, 1, 1)
	s.bindTexture(texID)
	gl.DrawArrays(gl.TRIANGLES, 0, 6)
}

// DrawQuadTint 绘制带颜色着色的带纹理四边形（frag_color = texture * color）。
func (s *GLState) DrawQuadTint(texID uint32, x, y, w, h float32, r, g, b, a float32, proj [16]float32) {
	s.drawTextureQuad(texID, x, y, w, h, r, g, b, a, 1, proj)
}

// DrawQuadGray 绘制灰度纹理，保留原始像素透明度。
func (s *GLState) DrawQuadGray(texID uint32, x, y, w, h, a float32, proj [16]float32) {
	s.drawTextureQuad(texID, x, y, w, h, 1, 1, 1, a, 2, proj)
}

// drawTextureQuad 以指定采样模式绘制整张纹理。
func (s *GLState) drawTextureQuad(texID uint32, x, y, w, h float32, r, g, b, a float32, textureMode int32, proj [16]float32) {
	s.setModel(x, y, w, h, proj)
	s.setQuadParams(1, 1, 0, 0, textureMode, r, g, b, a)
	s.bindTexture(texID)
	gl.DrawArrays(gl.TRIANGLES, 0, 6)
}

// DrawQuadSub 将一张 texW×texH 纹理中的子矩形（sx, sy, sw, sh，单位为纹理像素）
// 绘制到目标四边形 (x, y, w, h)，并带着色。
// 用于裁剪的进度条（HP/MP 球、经验/负重）和部分精灵。
func (s *GLState) DrawQuadSub(texID uint32, texW, texH float32, sx, sy, sw, sh, x, y, w, h float32, r, g, b, a float32, proj [16]float32) {
	if texW <= 0 || texH <= 0 {
		return
	}
	s.setModel(x, y, w, h, proj)
	s.setQuadParams(sw/texW, sh/texH, sx/texW, sy/texH, 1, r, g, b, a)
	s.bindTexture(texID)
	gl.DrawArrays(gl.TRIANGLES, 0, 6)
}

// DrawQuadColor 绘制一个纯色四边形（无纹理）。
func (s *GLState) DrawQuadColor(x, y, w, h float32, r, g, b, a float32, proj [16]float32) {
	s.setModel(x, y, w, h, proj)
	s.setQuadParams(1, 1, 0, 0, 0, r, g, b, a)
	s.bindTexture(s.WhiteTex)
	gl.DrawArrays(gl.TRIANGLES, 0, 6)
}

// DrawQuadAdditive 以叠加混合（src+dst）绘制带纹理四边形，
// 对应 Delphi 用于选中发光效果的 DrawBlend(...,1)。
func (s *GLState) DrawQuadAdditive(texID uint32, x, y, w, h float32, proj [16]float32) {
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE)
	s.setModel(x, y, w, h, proj)
	s.setQuadParams(1, 1, 0, 0, 1, 1, 1, 1, 1)
	s.bindTexture(texID)
	gl.DrawArrays(gl.TRIANGLES, 0, 6)
	gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
}

// OrthoProj 根据宽高计算正交投影矩阵（Y 轴向下）。
func OrthoProj(width, height float32) [16]float32 {
	return [16]float32{
		2 / width, 0, 0, 0,
		0, -2 / height, 0, 0,
		0, 0, -1, 0,
		-1, 1, 0, 1,
	}
}

// OrthoProj4 根据 left/right/bottom/top 计算正交投影矩阵。
// 与 mapviewer 的 OrthoProj 函数一致。
func OrthoProj4(left, right, bottom, top float32) [16]float32 {
	return [16]float32{
		2 / (right - left), 0, 0, 0,
		0, 2 / (top - bottom), 0, 0,
		0, 0, -1, 0,
		-(right + left) / (right - left), -(top + bottom) / (top - bottom), 0, 1,
	}
}

// Destroy 释放 GLState 持有的所有 GL 资源。
func (s *GLState) Destroy() {
	gl.DeleteTextures(1, &s.WhiteTex)
	gl.DeleteBuffers(1, &s.VBO)
	gl.DeleteVertexArrays(1, &s.VAO)
	gl.DeleteProgram(s.TextureShader.ID)
	gl.DeleteProgram(s.ColorShader.ID)
}
