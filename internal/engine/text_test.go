package engine

import (
	"image"
	"os"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

func TestFontLoading(t *testing.T) {
	// 尝试查找字体。
	var fontPath string
	for _, p := range fontSearchPaths {
		if _, err := os.Stat(p); err == nil {
			fontPath = p
			break
		}
	}
	if fontPath == "" {
		t.Skip("No system fonts found")
	}

	fontData, err := os.ReadFile(fontPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	// 先尝试单字体解析（TTF），再尝试字体集合解析（TTC）。
	f, err := opentype.Parse(fontData)
	if err != nil {
		col, colErr := opentype.ParseCollection(fontData)
		if colErr != nil {
			t.Fatalf("Parse: single=%v, collection=%v", err, colErr)
		}
		f, err = col.Font(0)
		if err != nil {
			t.Fatalf("Font(0): %v", err)
		}
	}

	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    16,
		DPI:     96,
		Hinting: font.HintingFull,
	})
	if err != nil {
		t.Fatalf("NewFace: %v", err)
	}

	metrics := face.Metrics()
	t.Logf("Font: %s", fontPath)
	t.Logf("Ascent: %d, Descent: %d, Height: %d",
		metrics.Ascent.Ceil(), metrics.Descent.Ceil(),
		(metrics.Ascent + metrics.Descent).Ceil())

	// 测试光栅化中文字符。
	testCases := []struct {
		name string
		text string
	}{
		{"ASCII", "Hello"},
		{"Chinese", "账号密码"},
		{"Mixed", "test测试"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			for _, ch := range tc.text {
				advance, ok := face.GlyphAdvance(ch)
				if !ok {
					t.Logf("GlyphAdvance(%c): not found", ch)
					continue
				}

				bounds, _, ok := face.GlyphBounds(ch)
				if !ok {
					t.Logf("GlyphBounds(%c): not found", ch)
					continue
				}

				minX := bounds.Min.X.Floor()
				maxX := bounds.Max.X.Ceil()
				minY := bounds.Min.Y.Floor()
				maxY := bounds.Max.Y.Ceil()
				gw := maxX - minX
				gh := maxY - minY

				if gw > 0 && gh > 0 {
					img := image.NewRGBA(image.Rect(0, 0, gw, gh))
					d := &font.Drawer{
						Dst:  img,
						Src:  image.White,
						Face: face,
						Dot:  fixed.P(-minX, -minY),
					}
					d.DrawString(string(ch))

					// 统计非透明像素。
					pixels := 0
					for y := range gh {
						for x := range gw {
							if img.RGBAAt(x, y).A > 0 {
								pixels++
							}
						}
					}
					t.Logf("  '%c': advance=%d, size=%dx%d, pixels=%d",
						ch, advance.Ceil(), gw, gh, pixels)
				}
			}
		})
	}
}

func TestTextRendererRenderWidth(t *testing.T) {
	tr := &TextRenderer{
		scale: 1.25,
		cache: map[rune]*glyphEntry{
			'1': {advance: 6, padv: 8},
			'0': {advance: 6, padv: 8},
			'/': {advance: 6, padv: 8},
		},
	}
	if got := tr.MeasureText("100/100"); got != 42 {
		t.Fatalf("MeasureText = %d, want 42", got)
	}
	// 物理总步进 7*8=56，按 1.25 缩放后实际逻辑绘制宽度应为 44.8。
	if got := tr.RenderWidth("100/100"); got != 44.8 {
		t.Fatalf("RenderWidth(scale=1.25) = %v, want 44.8", got)
	}
	tr.scale = 1
	if got := tr.RenderWidth("100/100"); got != 42 {
		t.Fatalf("RenderWidth(scale=1) = %v, want 42", got)
	}
}
