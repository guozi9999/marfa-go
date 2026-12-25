// 本文件实现盛大 WZL/WZX 压缩图库格式的加载与解码（用于十周年客户端的 Tiles8/Tiles10/Objects30 等资源）。
package wil

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/guozi9999/marfago/internal/log"
)

const (
	wzlHeaderSize    = 64 // TWZLImageHeader: Title[44] + IndexCount(4) + Reserved[16]
	wzxHeaderSize    = 48 // TWZXIndexHeader: Title[44] + IndexCount(4)
	wzlImageInfoSize = 16 // TWZLImageInfo: Enc1,Enc2,Type1,Type2 + W,H,Px,Py + Len(4)
)

// defaultWzlPaletteARGB 是热血传奇 8 位 WZL 使用的标准默认 256 色调色板（0xAARRGGBB）。
// 索引 0 作为透明色键，加载后强制 A=0。
var defaultWzlPaletteARGB = [256]uint32{
	0xFF000000, 0xFF800000, 0xFF008000, 0xFF808000, 0xFF000080, 0xFF800080, 0xFF008080, 0xFFC0C0C0,
	0xFF5583A7, 0xFF9DB8E8, 0xFF7B73E3, 0xFF2D2B49, 0xFF5A5292, 0xFF635B9A, 0xFF423A69, 0xFF1D1848,
	0xFF181040, 0xFF291848, 0xFF100838, 0xFFF27951, 0xFFE1676F, 0xFFFF5A5A, 0xFFFF3131, 0xFFD65A52,
	0xFF941000, 0xFF942918, 0xFF390800, 0xFF731000, 0xFFB51800, 0xFFBD6362, 0xFF421800, 0xFFFFAA99,
	0xFF5A3100, 0xFF733929, 0xFFA54A41, 0xFF947B73, 0xFFBD5231, 0xFF522100, 0xFF7B3118, 0xFF2D1800,
	0xFF8C4A41, 0xFF942900, 0xFFBD3100, 0xFFC67352, 0xFF6B3108, 0xFFC66B22, 0xFFCE4A00, 0xFFA56339,
	0xFF5A5218, 0xFF2A1400, 0xFF150800, 0xFF3A1400, 0xFF080000, 0xFF290000, 0xFF4A0000, 0xFF9D0000,
	0xFFDC0000, 0xFFDE0000, 0xFFFB0000, 0xFF9C7342, 0xFF946B2A, 0xFF734A29, 0xFF523118, 0xFF8C4A28,
	0xFF884351, 0xFF4A2100, 0xFF211800, 0xFFD6945A, 0xFFC66B01, 0xFFEF6B00, 0xFFFF7700, 0xFFA59464,
	0xFF423121, 0xFF181038, 0xFF291838, 0xFF211000, 0xFF392918, 0xFF8C6359, 0xFF422910, 0xFF6B4218,
	0xFF7B4A18, 0xFF944A00, 0xFF8C847B, 0xFF6B635A, 0xFF4A4239, 0xFF292118, 0xFF463B39, 0xFFB5A594,
	0xFF7B6B5A, 0xFFCEB194, 0xFFA58C73, 0xFF8C735A, 0xFFB59473, 0xFFD6A573, 0xFFEFBD8A, 0xFFEFC68C,
	0xFF7B6342, 0xFF6B5649, 0xFFBD944A, 0xFF633A00, 0xFFD6C67D, 0xFF524229, 0xFF946318, 0xFFEFD6AD,
	0xFFA58C63, 0xFF635B4A, 0xFFBDA56B, 0xFF5A6318, 0xFFBD8C11, 0xFF353129, 0xFF948473, 0xFF7B6B4A,
	0xFFA58C5A, 0xFF5A6B29, 0xFF9C7B29, 0xFF423110, 0xFFEFC551, 0xFF181000, 0xFF292100, 0xFF9C6B00,
	0xFF94846A, 0xFF524218, 0xFF6B5A49, 0xFF7B6321, 0xFF9C7B11, 0xFFDEA500, 0xFF5A7329, 0xFF312910,
	0xFFCEBD6B, 0xFF635B39, 0xFF94845A, 0xFFC6A559, 0xFF109458, 0xFF42946A, 0xFF318C72, 0xFF108C79,
	0xFF081800, 0xFF081808, 0xFF082910, 0xFF184239, 0xFFA5B5AD, 0xFF6B7373, 0xFF182929, 0xFF18425A,
	0xFF31424A, 0xFF63C69E, 0xFF44DFBF, 0xFF8CD69F, 0xFF736B59, 0xFFF7DE39, 0xFFF7EF7C, 0xFFF7E700,
	0xFF6B6B5A, 0xFF5A9465, 0xFF39B56F, 0xFF4A9C6E, 0xFF318475, 0xFF31524B, 0xFFDEDEC6, 0xFFBDBDA5,
	0xFF8C8C74, 0xFFF7F7DE, 0xFF000818, 0xFF081839, 0xFF081039, 0xFF081800, 0xFF082900, 0xFF005535,
	0xFF007E5E, 0xFF10293A, 0xFF10394B, 0xFF10525C, 0xFF215A65, 0xFF10313A, 0xFF104254, 0xFF315264,
	0xFF182151, 0xFF4A5A5B, 0xFF526B75, 0xFF29394B, 0xFF104A5E, 0xFF292941, 0xFF4A4A59, 0xFF292938,
	0xFF4A4A49, 0xFF7B7B52, 0xFF9C9C7A, 0xFF5A7369, 0xFF424234, 0xFF393900, 0xFF595900, 0xFFCA352C,
	0xFF6B7321, 0xFF293100, 0xFF313900, 0xFF313908, 0xFF424A00, 0xFF526308, 0xFF5A7B39, 0xFF314A18,
	0xFF182100, 0xFF183100, 0xFF183910, 0xFF638C5A, 0xFF6BC67A, 0xFF63BD5A, 0xFF63C55A, 0xFF5AA44A,
	0xFF4A8C39, 0xFF63CE6A, 0xFF63DE6A, 0xFF528C3A, 0xFF317329, 0xFF63CE7A, 0xFF52C65A, 0xFF10F780,
	0xFF182918, 0xFF4A884A, 0xFF4AE74A, 0xFF005C00, 0xFF008A00, 0xFF009600, 0xFF00E000, 0xFF00F000,
	0xFF00FD00, 0xFF4A5A74, 0xFF637B95, 0xFF7B94B6, 0xFF6B7B9E, 0xFF7786DF, 0xFFC6C6CE, 0xFF9494AC,
	0xFF9C94A6, 0xFF313159, 0xFF292144, 0xFF180834, 0xFF4A4242, 0xFF524A7B, 0xFF635B73, 0xFFCEB5A7,
	0xFF8C7B6C, 0xFF77213C, 0xFFDDAB3F, 0xFFF0B43A, 0xFFDF00FF, 0xFFE3170D, 0xFFFFFBF0, 0xFFA0A0A4,
	0xFF808080, 0xFFFF0000, 0xFF00FF00, 0xFFFFFF00, 0xFF0000FF, 0xFFFF00FF, 0xFF00FFFF, 0xFFFFFFFF,
}

func defaultWzlPalette() [256]color.RGBA {
	var pal [256]color.RGBA
	for i, argb := range defaultWzlPaletteARGB {
		pal[i] = color.RGBA{
			R: byte(argb >> 16),
			G: byte(argb >> 8),
			B: byte(argb),
			A: 255,
		}
	}
	pal[0].A = 0
	return pal
}

// loadWZL 加载盛大 .wzl/.wzx 压缩图库。
func loadWZL(wzlPath string) (*File, error) {
	f, err := os.Open(wzlPath)
	if err != nil {
		if resolved := resolveInsensitive(wzlPath, ".wzl"); resolved != "" {
			f, err = os.Open(resolved)
			if err != nil {
				return nil, fmt.Errorf("open %s: %w", wzlPath, err)
			}
			wzlPath = resolved
		} else {
			return nil, fmt.Errorf("open %s: %w", wzlPath, err)
		}
	}

	var hdr [wzlHeaderSize]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		f.Close()
		return nil, fmt.Errorf("read wzl header %s: %w", wzlPath, err)
	}

	imgCount := int(binary.LittleEndian.Uint32(hdr[44:48]))
	if imgCount <= 0 || imgCount > 200000 {
		f.Close()
		return nil, fmt.Errorf("invalid wzl image count: %d", imgCount)
	}

	wzxPath := strings.TrimSuffix(wzlPath, filepath.Ext(wzlPath)) + ".wzx"
	if _, err := os.Stat(wzxPath); err != nil {
		if resolved := resolveInsensitive(wzlPath, ".wzx"); resolved != "" {
			wzxPath = resolved
		}
	}
	offsets, err := loadWzx(wzxPath, imgCount)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("load wzx: %w", err)
	}

	wf := &File{
		Title:   strings.TrimRight(string(hdr[:44]), "\x00"),
		Count:   imgCount,
		Images:  make([]*Image, imgCount),
		Palette: defaultWzlPalette(),
		isWZL:   true,
		file:    f,
		offsets: offsets,
		path:    wzlPath,
	}
	log.Logf(log.LevelTrace, "WIL", "已加载 WZL %s：%d 张图片（懒加载）", filepath.Base(wzlPath), wf.Count)
	return wf, nil
}

func loadWzx(wzxPath string, expectedCount int) ([]int32, error) {
	f, err := os.Open(wzxPath)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", wzxPath, err)
	}
	defer f.Close()

	var hdr [wzxHeaderSize]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return nil, fmt.Errorf("read wzx header: %w", err)
	}

	rest, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read wzx offsets: %w", err)
	}

	offsets := make([]int32, expectedCount)
	avail := len(rest) / 4
	n := min(avail, expectedCount)
	for i := range n {
		offsets[i] = int32(binary.LittleEndian.Uint32(rest[i*4 : i*4+4]))
	}
	return offsets, nil
}

func wzlBitDepth(enc1 byte) int {
	switch enc1 {
	case 3:
		return 8
	case 5:
		return 16
	case 6:
		return 24
	case 7, 9:
		return 32
	default:
		return 0
	}
}

func (wf *File) infoWZL(file *os.File, idx int) imageHeader {
	off := int64(wf.offsets[idx])
	if off <= 0 {
		return imageHeader{state: infoInvalid}
	}
	var buf [wzlImageInfoSize]byte
	h := imageHeader{state: infoInvalid}
	if err := readFullAt(file, buf[:], off); err != nil {
		return h
	}
	if wzlBitDepth(buf[0]) == 0 {
		return h
	}
	h.w = int16(binary.LittleEndian.Uint16(buf[4:6]))
	h.h = int16(binary.LittleEndian.Uint16(buf[6:8]))
	h.hotX = int16(binary.LittleEndian.Uint16(buf[8:10]))
	h.hotY = int16(binary.LittleEndian.Uint16(buf[10:12]))
	if validDims(int(h.w), int(h.h)) {
		h.state = infoValid
	}
	return h
}

func (wf *File) decodeWZLImage(file *os.File, idx int) *Image {
	off := int64(wf.offsets[idx])
	if off <= 0 {
		return &Image{}
	}

	var hdr [wzlImageInfoSize]byte
	if err := readFullAt(file, hdr[:], off); err != nil {
		log.Logf(log.LevelWarn, "WIL", "wzl image %d: read header at offset %d: %v", idx, off, err)
		return &Image{}
	}

	enc1 := hdr[0]
	enc2 := hdr[1]
	bpp := wzlBitDepth(enc1)
	w := int(int16(binary.LittleEndian.Uint16(hdr[4:6])))
	h := int(int16(binary.LittleEndian.Uint16(hdr[6:8])))
	hotX := int16(binary.LittleEndian.Uint16(hdr[8:10]))
	hotY := int16(binary.LittleEndian.Uint16(hdr[10:12]))
	compLen := int(binary.LittleEndian.Uint32(hdr[12:16]))

	if bpp == 0 || !validDims(w, h) {
		return &Image{Width: w, Height: h, HotX: hotX, HotY: hotY}
	}

	bytesPerPixel := bpp / 8
	tightRow := w * bytesPerPixel
	paddedRow := widthBytes(w, bpp)
	dataOff := off + wzlImageInfoSize

	var raw []byte
	if compLen > 0 {
		comp := make([]byte, compLen)
		if err := readFullAt(file, comp, dataOff); err != nil {
			log.Logf(log.LevelWarn, "WIL", "wzl image %d: read %d compressed bytes: %v", idx, compLen, err)
			return &Image{}
		}
		zr, err := zlib.NewReader(bytes.NewReader(comp))
		if err != nil {
			log.Logf(log.LevelWarn, "WIL", "wzl image %d: zlib open: %v", idx, err)
			return &Image{}
		}
		raw, err = io.ReadAll(zr)
		zr.Close()
		if err != nil && len(raw) < tightRow*h {
			log.Logf(log.LevelWarn, "WIL", "wzl image %d: zlib read: %v", idx, err)
			return &Image{}
		}
	} else {
		// m_Len == 0 表示未压缩原始像素数据（WIL.pas:1665-1678）
		raw = make([]byte, paddedRow*h)
		if err := readFullAt(file, raw, dataOff); err != nil {
			raw = make([]byte, tightRow*h)
			if err2 := readFullAt(file, raw, dataOff); err2 != nil {
				return &Image{}
			}
		}
	}

	rowBytes := tightRow
	if len(raw) >= paddedRow*h {
		rowBytes = paddedRow
	} else if len(raw) < tightRow*h {
		return &Image{}
	}

	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	pix := rgba.Pix
	stride := w * 4

	switch bpp {
	case 8:
		var pal [256][4]byte
		for i, c := range wf.Palette {
			pal[i] = [4]byte{c.R, c.G, c.B, c.A}
		}
		for y := range h {
			src := raw[y*rowBytes : y*rowBytes+w]
			dst := pix[(h-1-y)*stride : (h-y)*stride]
			for x, p := range src {
				copy(dst[x*4:x*4+4], pal[p][:])
			}
		}
	case 16:
		for y := range h {
			src := raw[y*rowBytes : y*rowBytes+w*2]
			dst := pix[(h-1-y)*stride : (h-y)*stride]
			for x := range w {
				v := uint16(src[x*2]) | uint16(src[x*2+1])<<8
				if v == 0 {
					continue
				}
				d := dst[x*4 : x*4+4 : x*4+4]
				d[0] = byte((v >> 11) << 3)
				d[1] = byte(((v >> 5) & 0x3F) << 2)
				d[2] = byte((v & 0x1F) << 3)
				d[3] = 255
			}
		}
	case 24:
		for y := range h {
			src := raw[y*rowBytes : y*rowBytes+w*3]
			dst := pix[(h-1-y)*stride : (h-y)*stride]
			for x := range w {
				b, g, r := src[x*3], src[x*3+1], src[x*3+2]
				if r == 0 && g == 0 && b == 0 {
					continue
				}
				d := dst[x*4 : x*4+4 : x*4+4]
				d[0], d[1], d[2], d[3] = r, g, b, 255
			}
		}
	case 32:
		hasAlpha := enc2 == 9
		for y := range h {
			src := raw[y*rowBytes : y*rowBytes+w*4]
			dst := pix[(h-1-y)*stride : (h-y)*stride]
			for x := range w {
				b, g, r, a := src[x*4], src[x*4+1], src[x*4+2], src[x*4+3]
				if !hasAlpha {
					if r == 0 && g == 0 && b == 0 {
						continue
					}
					a = 255
				}
				d := dst[x*4 : x*4+4 : x*4+4]
				d[0], d[1], d[2], d[3] = r, g, b, a
			}
		}
	}

	return &Image{
		Width:  w,
		Height: h,
		HotX:   hotX,
		HotY:   hotY,
		RGBA:   rgba,
	}
}
