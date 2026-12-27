// 本文件验证 WIL 图像解码与缓存。
package wil

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// testImg 描述一张合成图片的尺寸（像素索引用调色板 1，统一颜色）。
type testImg struct {
	w, h int16
}

const (
	testR = 0xAA
	testG = 0xBB
	testB = 0xCC
)

// buildPalette 构造 256 色调色板（原始字节序为 [B,G,R,x]）。
// 条目 0 会被 Load 强制置为透明；条目 1..255 统一为不透明测试色。
func buildPalette() []byte {
	pal := make([]byte, 256*4)
	for i := 1; i < 256; i++ {
		off := i * 4
		pal[off+0] = testB
		pal[off+1] = testG
		pal[off+2] = testR
		pal[off+3] = 0x00 // A 由 Load 强制为 255（条目 0 除外置 0）
	}
	return pal
}

// buildWil 按指定 btVersion 合成 .wil 文件字节流，返回 (数据, 各图偏移)。
func buildWil(btVersion int, imgs []testImg) ([]byte, []int32) {
	var buf bytes.Buffer
	w := func(v any) { binary.Write(&buf, binary.LittleEndian, v) }

	buf.WriteString("WMAGC") // 5 字节 magic，非 "#ILIB"
	title := make([]byte, 36)
	copy(title, "test")
	buf.Write(title)
	w(int32(len(imgs))) // imgCount
	w(int32(256))       // colorCount <= 256 → 8bpp 调色板路径
	w(int32(0))         // paletteSize（未使用）

	pal := buildPalette()
	if btVersion == 0 {
		w(int32(1)) // verFlag 非 0 → btVersion 0
		buf.Write(pal)
	} else {
		w(int32(0)) // verFlag 0 → btVersion 1，Load 回退 4 字节，palette 从此处读起
		buf.Write(pal[4:])
	}

	offsets := make([]int32, len(imgs))
	for i, im := range imgs {
		offsets[i] = int32(buf.Len())
		w(im.w)
		w(im.h)
		w(int16(0)) // hotX
		w(int16(0)) // hotY
		if btVersion == 0 {
			w(uint32(0)) // bits 字段仅 btVersion 0 存在
		}
		rowBytes := widthBytes(int(im.w), 8)
		buf.Write(bytes.Repeat([]byte{1}, rowBytes*int(im.h))) // 全部像素 = 调色板索引 1
	}
	return buf.Bytes(), offsets
}

// buildWix 按指定 btVersion 合成 .wix 索引字节流。
func buildWix(btVersion int, offsets []int32) []byte {
	var buf bytes.Buffer
	w := func(v any) { binary.Write(&buf, binary.LittleEndian, v) }

	buf.WriteString("WIMAG") // 5 字节 magic，非 "#INDX"
	buf.Write(make([]byte, 36))
	w(int32(len(offsets))) // indexCount
	if btVersion == 0 {
		w(int32(1)) // verFlag 独立字段；btVersion 1 时该槽位即 offsets[0]
	}
	for _, off := range offsets {
		w(off)
	}
	return buf.Bytes()
}

// writeTestWil 在临时目录写入一对 .wil/.wix，返回 .wil 路径。
func writeTestWil(t *testing.T, btVersion int, imgs []testImg) string {
	t.Helper()
	dir := t.TempDir()
	data, offsets := buildWil(btVersion, imgs)
	wilPath := filepath.Join(dir, "test.wil")
	if err := os.WriteFile(wilPath, data, 0o644); err != nil {
		t.Fatalf("write wil: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test.wix"), buildWix(btVersion, offsets), 0o644); err != nil {
		t.Fatalf("write wix: %v", err)
	}
	return wilPath
}

// resetCacheState 将全局缓存记账复位，避免测试间相互污染。
func resetCacheState(t *testing.T) {
	t.Helper()
	cacheMu.Lock()
	cacheLimit = DefaultCacheLimit
	cacheUsed = 0
	for el := cacheLRU.Front(); el != nil; {
		next := el.Next()
		el.Value.(*cacheEntry).elem = nil
		cacheLRU.Remove(el)
		el = next
	}
	cacheMu.Unlock()
}

func usedBytes() int64 {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	return cacheUsed
}

func setLimit(t *testing.T, n int64) {
	t.Helper()
	SetCacheLimit(n)
	t.Cleanup(func() { SetCacheLimit(DefaultCacheLimit) })
}

// loadTest 加载一个合成文件并注册关闭清理。
func loadTest(t *testing.T, btVersion int, imgs []testImg) *File {
	t.Helper()
	f, err := Load(writeTestWil(t, btVersion, imgs))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(f.Close)
	return f
}

func TestLoadAndDecodePixels(t *testing.T) {
	resetCacheState(t)
	for _, bt := range []int{0, 1} {
		f := loadTest(t, bt, []testImg{{w: 5, h: 5}})
		img := f.GetImage(0)
		if img == nil || img.RGBA == nil {
			t.Fatalf("btVersion %d: GetImage returned nil image", bt)
		}
		if img.Width != 5 || img.Height != 5 {
			t.Fatalf("btVersion %d: dims = %dx%d, want 5x5", bt, img.Width, img.Height)
		}
		// 像素应为调色板 1 的颜色（R,G,B,A）
		pix := img.RGBA.Pix
		if pix[0] != testR || pix[1] != testG || pix[2] != testB || pix[3] != 0xFF {
			t.Fatalf("btVersion %d: pixel = %v, want [%#x %#x %#x ff]", bt, pix[:4], testR, testG, testB)
		}
		if got := int64(len(pix)); img.cachedBytes != got {
			t.Fatalf("btVersion %d: cachedBytes = %d, want %d", bt, img.cachedBytes, got)
		}
	}
}

func TestCacheHitSamePointer(t *testing.T) {
	resetCacheState(t)
	f := loadTest(t, 0, []testImg{{w: 4, h: 4}})
	first := f.GetImage(0)
	second := f.GetImage(0)
	if first != second {
		t.Fatal("cache miss: GetImage returned a different pointer on second call")
	}
	if got := usedBytes(); got != int64(len(first.RGBA.Pix)) {
		t.Fatalf("cacheUsed = %d, want %d (no double accounting)", got, len(first.RGBA.Pix))
	}
}

func TestLRUEvictionOrder(t *testing.T) {
	resetCacheState(t)
	// 三张 5x5（各 100 字节），预算容得下两张。
	setLimit(t, 250)
	f := loadTest(t, 0, []testImg{{5, 5}, {5, 5}, {5, 5}})

	f.GetImage(0) // LRU: [0]
	f.GetImage(1) // LRU: [1,0]
	f.GetImage(0) // 命中提升 → LRU: [0,1]
	f.GetImage(2) // 超额，应淘汰最久未用的 1，而非刚提升的 0

	if f.Images[1] != nil {
		t.Fatal("image 1 (least recently used) should have been evicted")
	}
	if f.Images[0] == nil || f.Images[2] == nil {
		t.Fatal("images 0 and 2 should remain cached")
	}
	if got := usedBytes(); got != 200 {
		t.Fatalf("cacheUsed = %d, want 200", got)
	}
}

func TestProtectJustInserted(t *testing.T) {
	resetCacheState(t)
	// 单图（256 字节）大于预算（100），刚插入的图不能被当轮淘汰。
	setLimit(t, 100)
	f := loadTest(t, 0, []testImg{{8, 8}})

	img := f.GetImage(0)
	if img == nil || img.RGBA == nil {
		t.Fatal("just-inserted oversized image must not be evicted in its own pass")
	}
	if f.Images[0] == nil {
		t.Fatal("image 0 should still be cached")
	}
}

func TestShellEntriesNotEvicted(t *testing.T) {
	resetCacheState(t)
	// 预算容一张半。图 0 释放成壳后，再加载图 1、2 触发淘汰：
	// 淘汰应跳过 0 字节壳（图 0），淘汰最久未用的有像素条目（图 1）。
	setLimit(t, 150)
	f := loadTest(t, 0, []testImg{{5, 5}, {5, 5}, {5, 5}})

	img0 := f.GetImage(0) // LRU: [0]
	f.ReleasePixels(0)    // 壳，cacheUsed=0
	f.GetImage(1)         // LRU: [1,0]，cacheUsed=100
	f.GetImage(2)         // cacheUsed=200>150 → 跳过壳 0，淘汰图 1

	if f.Images[0] != img0 {
		t.Fatal("shell entry 0 should be retained (metadata preserved)")
	}
	if img0.RGBA != nil {
		t.Fatal("shell entry 0 should have nil RGBA")
	}
	if img0.Width != 5 || img0.Height != 5 {
		t.Fatal("shell entry should preserve dimensions")
	}
	if f.Images[1] != nil {
		t.Fatal("image 1 (oldest with pixels) should have been evicted")
	}
	if f.Images[2] == nil || f.Images[2].RGBA == nil {
		t.Fatal("image 2 should be cached")
	}
}

func TestReleasePixels(t *testing.T) {
	resetCacheState(t)
	f := loadTest(t, 0, []testImg{{5, 5}})
	img := f.GetImage(0)
	size := int64(len(img.RGBA.Pix))
	if usedBytes() != size {
		t.Fatalf("cacheUsed = %d, want %d", usedBytes(), size)
	}

	f.ReleasePixels(0)
	if usedBytes() != 0 {
		t.Fatalf("after release, cacheUsed = %d, want 0", usedBytes())
	}
	if f.Images[0] == nil {
		t.Fatal("entry should remain as a shell")
	}
	if f.Images[0].RGBA != nil {
		t.Fatal("RGBA should be nil after release")
	}
	// 幂等
	f.ReleasePixels(0)
	if usedBytes() != 0 {
		t.Fatalf("double release changed cacheUsed to %d", usedBytes())
	}
	// 释放后 GetImage 命中壳，不重新解码
	if got := f.GetImage(0); got != img {
		t.Fatal("GetImage after release should return the same shell pointer")
	}
}

func TestUnlimitedMode(t *testing.T) {
	resetCacheState(t)
	setLimit(t, 0) // 不淘汰
	imgs := make([]testImg, 8)
	for i := range imgs {
		imgs[i] = testImg{8, 8} // 各 256 字节，共 2048
	}
	f := loadTest(t, 0, imgs)
	for i := range imgs {
		f.GetImage(i)
	}
	for i := range imgs {
		if f.Images[i] == nil || f.Images[i].RGBA == nil {
			t.Fatalf("image %d should be cached in unlimited mode", i)
		}
	}
	if got := usedBytes(); got != 8*256 {
		t.Fatalf("cacheUsed = %d, want %d", got, 8*256)
	}
}

func TestCloseRefundsBytes(t *testing.T) {
	resetCacheState(t)
	path := writeTestWil(t, 0, []testImg{{5, 5}, {5, 5}})
	f, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	f.GetImage(0)
	f.GetImage(1)
	if usedBytes() != 200 {
		t.Fatalf("cacheUsed = %d, want 200", usedBytes())
	}

	f.Close()
	if usedBytes() != 0 {
		t.Fatalf("after Close, cacheUsed = %d, want 0", usedBytes())
	}
	for i, img := range f.Images {
		if img != nil {
			t.Fatalf("image %d should be cleared after Close", i)
		}
	}
	// Close 幂等
	f.Close()
	if usedBytes() != 0 {
		t.Fatalf("double Close changed cacheUsed to %d", usedBytes())
	}
	// Close 后 GetImage 返回空哨兵且不影响记账
	if got := f.GetImage(0); got == nil || got.RGBA != nil {
		t.Fatal("GetImage after Close should return an empty sentinel")
	}
	if usedBytes() != 0 {
		t.Fatalf("sentinel after Close changed cacheUsed to %d", usedBytes())
	}
}

// TestCrossFileEvictionNoThrash 复现卡顿根因：地图物件文件占满共享预算后，
// 人物/技能文件每插入一张新图都只能淘汰自己的条目，导致同屏精灵逐帧
// 互相挤出、每帧重新解码。全局 LRU 应优先淘汰其他文件中最久未用的图。
func TestCrossFileEvictionNoThrash(t *testing.T) {
	resetCacheState(t)
	// 每张 5x5 = 100 字节，预算容纳 4 张。
	setLimit(t, 400)
	objects := loadTest(t, 0, []testImg{{5, 5}, {5, 5}, {5, 5}, {5, 5}})
	hum := loadTest(t, 0, []testImg{{5, 5}, {5, 5}})

	// 地图物件先占满预算。
	for i := range 4 {
		objects.GetImage(i)
	}
	// 人物两帧交替绘制若干帧：首次解码后应稳定命中缓存。
	first := [2]*Image{hum.GetImage(0), hum.GetImage(1)}
	for frame := range 10 {
		for i := range 2 {
			if got := hum.GetImage(i); got != first[i] {
				t.Fatalf("frame %d: hum image %d was re-decoded (cache thrash)", frame, i)
			}
		}
	}
	if got := usedBytes(); got > 400 {
		t.Fatalf("cacheUsed = %d, want <= 400", got)
	}
	// 被挤出的是地图物件里最久未用的两张。
	if objects.Images[0] != nil || objects.Images[1] != nil {
		t.Fatal("oldest object images should have been evicted")
	}
	if objects.Images[2] == nil || objects.Images[3] == nil {
		t.Fatal("recent object images should remain cached")
	}
}

// TestInfoDoesNotDecodePixels 验证只读图头取尺寸，不解码像素、不占预算。
func TestInfoDoesNotDecodePixels(t *testing.T) {
	resetCacheState(t)
	for _, bt := range []int{0, 1} {
		before := usedBytes()
		f := loadTest(t, bt, []testImg{{w: 7, h: 3}, {w: 0, h: 0}})
		info, ok := f.Info(0)
		if !ok || info.Width != 7 || info.Height != 3 {
			t.Fatalf("btVersion %d: Info = %+v ok=%v, want 7x3", bt, info, ok)
		}
		if f.Images[0] != nil {
			t.Fatalf("btVersion %d: Info must not decode pixels", bt)
		}
		if got := usedBytes(); got != before {
			t.Fatalf("btVersion %d: cacheUsed = %d, want %d", bt, got, before)
		}
		if _, ok := f.Info(1); ok {
			t.Fatalf("btVersion %d: empty image should report ok=false", bt)
		}
		if _, ok := f.Info(5); ok {
			t.Fatalf("btVersion %d: out-of-range index should report ok=false", bt)
		}
		// 已解码图片与 Info 结果一致。
		img := f.GetImage(0)
		if info2, _ := f.Info(0); info2.Width != img.Width || info2.Height != img.Height {
			t.Fatalf("btVersion %d: Info mismatch with decoded image", bt)
		}
	}
}

func TestDropImageAllowsRedecode(t *testing.T) {
	resetCacheState(t)
	f := loadTest(t, 0, []testImg{{w: 6, h: 6}})
	first := f.GetImage(0)
	if first == nil || first.RGBA == nil {
		t.Fatal("initial decode failed")
	}
	if usedBytes() == 0 {
		t.Fatal("cacheUsed should be > 0 after decode")
	}
	f.DropImage(0)
	if usedBytes() != 0 {
		t.Fatalf("after DropImage, cacheUsed = %d, want 0", usedBytes())
	}
	if f.Images[0] != nil {
		t.Fatal("DropImage should clear Images[0]")
	}
	// 幂等
	f.DropImage(0)
	// 再次获取时应可重新解码出完整像素（区别于 ReleasePixels 留壳）
	second := f.GetImage(0)
	if second == nil || second.RGBA == nil || second.Width != 6 || second.Height != 6 {
		t.Fatalf("GetImage after DropImage failed to re-decode: %+v", second)
	}
}

// 并发烟囱测试：确认记账锁路径无数据竞争（配合 -race 运行）。
func TestConcurrentGetImage(t *testing.T) {
	resetCacheState(t)
	f := loadTest(t, 0, []testImg{{4, 4}, {5, 5}, {6, 6}, {7, 7}})
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for j := range 200 {
				f.GetImage(j % 4)
			}
		})
	}
	wg.Wait()
}

// TestDecodePackedSinglePixel 验证文件末尾无行填充的 8 位单像素记录。
func TestDecodePackedSinglePixel(t *testing.T) {
	path := writeTestWil(t, 1, []testImg{{w: 5, h: 5}, {w: 1, h: 1}})
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, info.Size()-3); err != nil {
		t.Fatal(err)
	}
	wf, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wf.Close()
	img := wf.GetImage(1)
	if img == nil || img.RGBA == nil || img.Width != 1 || img.Height != 1 {
		t.Fatalf("末尾单像素图未解码: %+v", img)
	}
	pixel := img.RGBA.RGBAAt(0, 0)
	if pixel.R != testR || pixel.G != testG || pixel.B != testB || pixel.A != 255 {
		t.Fatalf("单像素图调色板颜色错误: %+v", pixel)
	}
}

// WZL 没有内嵌调色板，必须与官方 WIL 内嵌的标准 256 色调色板一致，
// 否则 15 周年 WZL 资源整体偏蓝紫（旧表 142 项蓝通道偏高）。
func TestDefaultWzlPaletteMatchesOfficial(t *testing.T) {
	pal := defaultWzlPalette()
	if pal[0].A != 0 {
		t.Fatalf("调色板 0 号应为透明色键: %+v", pal[0])
	}
	cases := []struct {
		idx     int
		r, g, b byte
	}{
		{10, 123, 115, 115}, // 旧表误为蓝 227
		{15, 29, 24, 24},    // 旧表误为蓝 72
		{70, 255, 119, 0},   // 小极品属性橙
		{241, 119, 34, 204}, // 小极品技能紫
		{249, 255, 0, 0},    // 红
		{250, 0, 255, 0},    // 绿
		{251, 255, 255, 0},  // 黄
		{255, 255, 255, 255},
	}
	for _, c := range cases {
		p := pal[c.idx]
		if p.R != c.r || p.G != c.g || p.B != c.b {
			t.Fatalf("调色板[%d] = (%d,%d,%d)，期望 (%d,%d,%d)", c.idx, p.R, p.G, p.B, c.r, c.g, c.b)
		}
	}
}
