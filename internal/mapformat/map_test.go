package mapformat

import (
	"encoding/binary"
	"os"
	"testing"
)

func TestParseHeader(t *testing.T) {
	// 用一个已知地图文件测试（相对于项目根目录）
	path := "../../asset/server/Map/0102.map"
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("map file not found:", path)
	}

	m, err := Parse(path)
	if err != nil {
		t.Fatal("parse failed:", err)
	}

	if m.Width == 0 || m.Height == 0 {
		t.Fatalf("invalid dimensions: %dx%d", m.Width, m.Height)
	}

	if len(m.Cells) != m.Width*m.Height {
		t.Fatalf("cell count mismatch: got %d, want %d", len(m.Cells), m.Width*m.Height)
	}

	t.Logf("Map: %dx%d, cells=%d", m.Width, m.Height, len(m.Cells))
}

func TestParseColumnMajor(t *testing.T) {
	path := "../../asset/server/Map/0102.map"
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("map file not found:", path)
	}

	m, err := Parse(path)
	if err != nil {
		t.Fatal("parse failed:", err)
	}

	// 验证 At() 对所有格子都有效
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			cell := m.At(x, y)
			if cell == nil {
				t.Fatalf("nil cell at (%d,%d)", x, y)
			}
		}
	}
}

func TestIsCollision(t *testing.T) {
	path := "../../asset/server/Map/0102.map"
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("map file not found:", path)
	}

	m, err := Parse(path)
	if err != nil {
		t.Fatal("parse failed:", err)
	}

	// 仅验证不会 panic
	collisionCount := 0
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			if m.IsCollision(x, y) {
				collisionCount++
			}
		}
	}
	t.Logf("Collision cells: %d/%d", collisionCount, len(m.Cells))
}

func TestCellInfos(t *testing.T) {
	path := "../../asset/server/Map/0102.map"
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("map file not found:", path)
	}

	m, err := Parse(path)
	if err != nil {
		t.Fatal("parse failed:", err)
	}

	if len(m.CellInfos) != len(m.Cells) {
		t.Fatalf("CellInfos length mismatch: got %d, want %d", len(m.CellInfos), len(m.Cells))
	}

	// 统计各层数量
	backCount, midCount, frontCount := 0, 0, 0
	for i := range m.CellInfos {
		info := &m.CellInfos[i]
		if info.BackLib >= 0 {
			backCount++
		}
		if info.MiddleLib >= 0 {
			midCount++
		}
		if info.FrontLib >= 0 {
			frontCount++
		}
	}
	t.Logf("CellInfos: back=%d mid=%d front=%d total=%d", backCount, midCount, frontCount, len(m.CellInfos))
}

func buildStandardMap(w, h, cSize int, writeCell func(col, row int, dst []byte)) []byte {
	buf := make([]byte, headerSize+w*h*cSize)
	binary.LittleEndian.PutUint16(buf[0:2], uint16(w))
	binary.LittleEndian.PutUint16(buf[2:4], uint16(h))
	buf[4] = 0x0F
	copy(buf[5:20], "Legend of mir\r\n")
	for col := range w {
		for row := range h {
			off := headerSize + (col*h+row)*cSize
			writeCell(col, row, buf[off:off+cSize])
		}
	}
	return buf
}

func TestParseShanda36ByteMap(t *testing.T) {
	// 模拟 hsdk3.map 的 36 字节盛大格式：偶数格 BackArea=7（Tiles8），前景 FrontArea=29（Objects30）
	data := buildStandardMap(4, 4, 36, func(col, row int, dst []byte) {
		if col == 2 && row == 0 {
			binary.LittleEndian.PutUint16(dst[0:2], 0x8006) // collision + tile 6 (0-based 5)
			binary.LittleEndian.PutUint16(dst[2:4], 12)     // mid 12 (0-based 11)
			binary.LittleEndian.PutUint16(dst[4:6], 301)    // front 301 (0-based 300)
			dst[10] = 29                                    // Objects30
			dst[12] = 7                                     // Tiles8
			dst[13] = 3                                     // SmTiles4
		}
	})

	m, err := ParseBytes(data)
	if err != nil {
		t.Fatalf("ParseBytes failed: %v", err)
	}
	if m.CellSize != 36 {
		t.Fatalf("CellSize = %d, want 36", m.CellSize)
	}
	info := m.InfoAt(2, 0)
	if !info.Collision {
		t.Fatal("expected Collision=true")
	}
	if info.BackLib != LibTiles || info.BackImage != 5 || info.BackArea != 7 {
		t.Fatalf("unexpected back info: lib=%d img=%d area=%d", info.BackLib, info.BackImage, info.BackArea)
	}
	if info.MiddleLib != LibSmTiles || info.MiddleImage != 11 || info.MiddleArea != 3 {
		t.Fatalf("unexpected middle info: lib=%d img=%d area=%d", info.MiddleLib, info.MiddleImage, info.MiddleArea)
	}
	if info.FrontLib != LibObjects || info.FrontImage != 300 || info.FrontArea != 29 {
		t.Fatalf("unexpected front info: lib=%d img=%d area=%d", info.FrontLib, info.FrontImage, info.FrontArea)
	}
}

func TestParseShanda14ByteMap(t *testing.T) {
	// 模拟 nanm.map 的 14 字节盛大格式
	data := buildStandardMap(2, 2, 14, func(col, row int, dst []byte) {
		if col == 0 && row == 0 {
			binary.LittleEndian.PutUint16(dst[0:2], 10)
			dst[12] = 6 // Tiles7
			dst[13] = 2 // SmTiles3
		}
	})

	m, err := ParseBytes(data)
	if err != nil {
		t.Fatalf("ParseBytes failed: %v", err)
	}
	if m.CellSize != 14 {
		t.Fatalf("CellSize = %d, want 14", m.CellSize)
	}
	info := m.InfoAt(0, 0)
	if info.BackImage != 9 || info.BackArea != 6 {
		t.Fatalf("unexpected back: img=%d area=%d", info.BackImage, info.BackArea)
	}
	if info.MiddleLib != -1 || info.MiddleArea != 0 {
		t.Fatalf("empty middle should not set area: lib=%d area=%d", info.MiddleLib, info.MiddleArea)
	}
}

func TestParseWemade2010Map(t *testing.T) {
	const (
		w, h = 2, 2
		xor  = uint16(0xAA38)
	)
	data := make([]byte, 54+w*h*15)
	data[0] = 0x10
	copy(data[1:17], "Map 2010 Ver 1.0")
	binary.LittleEndian.PutUint16(data[21:23], uint16(w)^xor)
	binary.LittleEndian.PutUint16(data[23:25], xor)
	binary.LittleEndian.PutUint16(data[25:27], uint16(h)^xor)

	// cell (col=1, row=0) -> index 1*2+0 = 2
	off := 54 + (1*h+0)*15
	binary.LittleEndian.PutUint16(data[off+0:off+2], uint16(42)^xor)
	binary.LittleEndian.PutUint16(data[off+2:off+4], uint16(0x2000)^xor) // walk block flag
	binary.LittleEndian.PutUint16(data[off+4:off+6], uint16(7)^xor)
	binary.LittleEndian.PutUint16(data[off+6:off+8], uint16(100)^xor)
	data[off+12] = 5 // FrontArea

	m, err := ParseBytes(data)
	if err != nil {
		t.Fatalf("ParseBytes wemade 2010 failed: %v", err)
	}
	info := m.InfoAt(1, 0)
	if !info.Collision {
		t.Fatal("expected Collision=true from BkImgNot 0x2000 flag")
	}
	if info.BackImage != 41 || info.MiddleImage != 6 || info.FrontImage != 99 || info.FrontArea != 5 {
		t.Fatalf("unexpected wemade 2010 cell: %+v", info)
	}
}

func TestParseAntiHackMap(t *testing.T) {
	const (
		w, h = 2, 2
		xor  = uint16(0x1234)
	)
	data := make([]byte, 64+w*h*12)
	data[0] = 0x15
	copy(data[1:22], "Mir2 AntiHack Map V1 ")
	data[19] = 0x31 // '1'
	binary.LittleEndian.PutUint16(data[31:33], uint16(w)^xor)
	binary.LittleEndian.PutUint16(data[33:35], xor)
	binary.LittleEndian.PutUint16(data[35:37], uint16(h)^xor)

	off := 64 + (0*h+1)*12 // col=0, row=1
	binary.LittleEndian.PutUint16(data[off+0:off+2], uint16(15)^xor)
	binary.LittleEndian.PutUint16(data[off+2:off+4], uint16(20)^xor)
	binary.LittleEndian.PutUint16(data[off+4:off+6], uint16(0x8000|33)^xor)
	data[off+10] = 9

	m, err := ParseBytes(data)
	if err != nil {
		t.Fatalf("ParseBytes antihack failed: %v", err)
	}
	info := m.InfoAt(0, 1)
	if !info.Collision || info.BackImage != 14 || info.MiddleImage != 19 || info.FrontImage != 32 || info.FrontArea != 9 {
		t.Fatalf("unexpected antihack cell: %+v", info)
	}
}
