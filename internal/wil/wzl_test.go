// 本文件验证 WZL/WZX 压缩图库的自动回退加载、元信息读取与多色深解码。
package wil

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func zlibCompress(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatalf("zlib write: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zlib close: %v", err)
	}
	return buf.Bytes()
}

func TestLoadWZLFallbackAndDecode(t *testing.T) {
	dir := t.TempDir()

	// 构造 3 个条目：
	// 0: 8-bit 2x2 zlib 压缩图（索引 1 = 0x80,0x00,0x00，索引 0 = 透明）
	// 1: 空图（offset=0）
	// 2: 16-bit RGB565 2x1 zlib 压缩图（纯红 0xF800, 透明 0x0000）
	var wzl bytes.Buffer
	wzlHdr := make([]byte, wzlHeaderSize)
	copy(wzlHdr, "www.shandagames.com")
	binary.LittleEndian.PutUint32(wzlHdr[44:48], 3)
	wzl.Write(wzlHdr)

	offsets := make([]int32, 3)

	// Image 0: 8-bit 2x2 (4-byte padded rows, bottom-to-top)
	offsets[0] = int32(wzl.Len())
	row0 := []byte{1, 0, 0, 0} // bottom row: pixel(0,1)=idx1, pixel(1,1)=idx0(transparent)
	row1 := []byte{0, 1, 0, 0} // top row:    pixel(0,0)=idx0, pixel(1,0)=idx1
	comp0 := zlibCompress(t, append(row0, row1...))
	var info0 [wzlImageInfoSize]byte
	info0[0] = 3 // 8bpp
	binary.LittleEndian.PutUint16(info0[4:6], 2)
	binary.LittleEndian.PutUint16(info0[6:8], 2)
	hotX := int16(-4)
	hotY := int16(12)
	binary.LittleEndian.PutUint16(info0[8:10], uint16(hotX))
	binary.LittleEndian.PutUint16(info0[10:12], uint16(hotY))
	binary.LittleEndian.PutUint32(info0[12:16], uint32(len(comp0)))
	wzl.Write(info0[:])
	wzl.Write(comp0)

	// Image 1: empty
	offsets[1] = 0

	// Image 2: 16-bit RGB565 2x1
	offsets[2] = int32(wzl.Len())
	raw2 := make([]byte, 4)
	binary.LittleEndian.PutUint16(raw2[0:2], 0xF800) // red
	binary.LittleEndian.PutUint16(raw2[2:4], 0x0000) // transparent
	comp2 := zlibCompress(t, raw2)
	var info2 [wzlImageInfoSize]byte
	info2[0] = 5 // 16bpp
	binary.LittleEndian.PutUint16(info2[4:6], 2)
	binary.LittleEndian.PutUint16(info2[6:8], 1)
	binary.LittleEndian.PutUint32(info2[12:16], uint32(len(comp2)))
	wzl.Write(info2[:])
	wzl.Write(comp2)

	var wzx bytes.Buffer
	wzxHdr := make([]byte, wzxHeaderSize)
	copy(wzxHdr, "www.shandagames.com")
	binary.LittleEndian.PutUint32(wzxHdr[44:48], 3)
	wzx.Write(wzxHdr)
	for _, off := range offsets {
		binary.Write(&wzx, binary.LittleEndian, off)
	}

	if err := os.WriteFile(filepath.Join(dir, "Tiles8.wzl"), wzl.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Tiles8.wzx"), wzx.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// 请求 .wil 路径时应自动回退到同目录的 .wzl/.wzx
	wf, err := Load(filepath.Join(dir, "Tiles8.wil"))
	if err != nil {
		t.Fatalf("Load fallback to wzl failed: %v", err)
	}
	defer wf.Close()

	if wf.Count != 3 {
		t.Fatalf("Count = %d, want 3", wf.Count)
	}

	// 验证 Info 读取不解码像素且热点正确
	meta0, ok := wf.Info(0)
	if !ok || meta0.Width != 2 || meta0.Height != 2 || meta0.HotX != -4 || meta0.HotY != 12 {
		t.Fatalf("unexpected Info(0): %+v ok=%v", meta0, ok)
	}
	if _, ok := wf.Info(1); ok {
		t.Fatal("expected empty image Info(1) ok=false")
	}

	// 验证 8bpp 解码（行倒序 + 0 透明 + 调色板 1 为 0x80,0x00,0x00）
	img0 := wf.GetImage(0)
	if img0 == nil || img0.RGBA == nil {
		t.Fatal("expected decoded img0")
	}
	if a := img0.RGBA.RGBAAt(0, 0).A; a != 0 {
		t.Fatalf("pixel (0,0) alpha = %d, want 0", a)
	}
	if c := img0.RGBA.RGBAAt(1, 0); c.R != 0x80 || c.G != 0 || c.B != 0 || c.A != 255 {
		t.Fatalf("pixel (1,0) = %+v, want (128,0,0,255)", c)
	}
	if c := img0.RGBA.RGBAAt(0, 1); c.R != 0x80 || c.G != 0 || c.B != 0 || c.A != 255 {
		t.Fatalf("pixel (0,1) = %+v, want (128,0,0,255)", c)
	}

	// 验证 16bpp 解码
	img2 := wf.GetImage(2)
	if img2 == nil || img2.RGBA == nil {
		t.Fatal("expected decoded img2")
	}
	if c := img2.RGBA.RGBAAt(0, 0); c.R != 0xF8 || c.G != 0 || c.B != 0 || c.A != 255 {
		t.Fatalf("16bpp pixel (0,0) = %+v, want (248,0,0,255)", c)
	}
	if a := img2.RGBA.RGBAAt(1, 0).A; a != 0 {
		t.Fatalf("16bpp transparent pixel alpha = %d, want 0", a)
	}
}
