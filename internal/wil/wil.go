package wil

import (
	"container/list"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/guozi9999/marfago/internal/log"
)

// DefaultCacheLimit 是全局解码缓存的默认像素字节预算（所有 *File 共享）。
const DefaultCacheLimit int64 = 128 << 20

// 全局解码缓存：所有 *File 共享一条 LRU 与字节预算。
// 早期实现按文件各自淘汰，一旦某个文件（如远景地图物件）占满预算，
// 其他文件（人物、武器、魔法）每插入一张新图都只能淘汰自己的条目，
// 同屏精灵逐帧互相挤出并重新解码，表现为走动/放技能时偶发卡顿。
//
// 锁顺序：File.mu → cacheMu。淘汰其他文件条目时先在 cacheMu 下出队，
// 释放 cacheMu 后再获取目标文件的 File.mu，二者从不反序嵌套。
var (
	cacheMu    sync.Mutex
	cacheUsed  int64
	cacheLimit int64 = DefaultCacheLimit
	cacheLRU         = list.New() // 头部最近使用，Value 为 *cacheEntry
)

// cacheEntry 是全局 LRU 中的一张已解码图片。
type cacheEntry struct {
	file  *File
	idx   int
	bytes int64
	elem  *list.Element // 受 cacheMu 保护；nil 表示已出队（淘汰或释放）
}

// SetCacheLimit 设置全局解码缓存的像素字节预算；n <= 0 表示不淘汰。
// 只调整阈值，不立即触发裁剪（避免与文件锁形成反序死锁）；
// 实际淘汰发生在后续 GetImage 插入新图时。
func SetCacheLimit(n int64) {
	cacheMu.Lock()
	cacheLimit = n
	cacheMu.Unlock()
}

func widthBytes(w, bpp int) int {
	return (((w * bpp) + 31) / 32) * 4
}

type Image struct {
	Width  int
	Height int
	HotX   int16
	HotY   int16
	RGBA   *image.RGBA

	cachedBytes int64       // 入账时的像素字节数；RGBA 被释放后置 0
	entry       *cacheEntry // 全局 LRU 节点，受所属 File.mu 保护；壳/空图为 nil
}

// ImageInfo 是图片头中的尺寸与热点，读取时不解码像素。
type ImageInfo struct {
	Width  int
	Height int
	HotX   int16
	HotY   int16
}

// 图片头缓存状态。
const (
	infoUnknown uint8 = iota
	infoValid
	infoInvalid
)

type imageHeader struct {
	w, h, hotX, hotY int16
	state            uint8
}

type File struct {
	Title      string
	Count      int
	Images     []*Image
	Palette    [256]color.RGBA
	btVersion  int
	colorCount int
	isWZL      bool

	mu      sync.Mutex
	file    *os.File
	offsets []int32
	path    string
	headers []imageHeader // Info 懒加载的图片头缓存，受 mu 保护
}

// resolveInsensitive 在 target 所在目录中查找基名（不含扩展名）大小写不敏感匹配、
// 且扩展名为 ext（不敏感）的文件，返回完整路径；未找到返回 ""。
func resolveInsensitive(target, ext string) string {
	dir := filepath.Dir(target)
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(target), filepath.Ext(target)))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.EqualFold(filepath.Ext(name), ext) {
			nameBase := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
			if nameBase == base {
				return filepath.Join(dir, name)
			}
		}
	}
	return ""
}

func Load(wilPath string) (*File, error) {
	if strings.EqualFold(filepath.Ext(wilPath), ".wzl") {
		return loadWZL(wilPath)
	}

	f, err := os.Open(wilPath)
	if err != nil {
		if resolved := resolveInsensitive(wilPath, ".wil"); resolved != "" {
			f, err = os.Open(resolved)
			if err != nil {
				return nil, fmt.Errorf("open %s: %w", wilPath, err)
			}
			wilPath = resolved
		} else if wzlResolved := resolveInsensitive(wilPath, ".wzl"); wzlResolved != "" {
			return loadWZL(wzlResolved)
		} else {
			return nil, fmt.Errorf("open %s: %w", wilPath, err)
		}
	}

	magic := make([]byte, 5)
	if _, err := f.Read(magic); err != nil {
		f.Close()
		return nil, fmt.Errorf("read magic: %w", err)
	}

	wf := &File{file: f, path: wilPath}
	isILib := string(magic) == "#ILIB"

	if isILib {
		if _, err := f.Seek(40, io.SeekStart); err != nil {
			f.Close()
			return nil, err
		}
		var verFlag int32
		binary.Read(f, binary.LittleEndian, &verFlag)
		if verFlag == 0 {
			wf.btVersion = 0
		} else {
			wf.btVersion = 1
		}
		var imgCount, colorCount, paletteSize int32
		binary.Read(f, binary.LittleEndian, &imgCount)
		binary.Read(f, binary.LittleEndian, &colorCount)
		binary.Read(f, binary.LittleEndian, &paletteSize)
		wf.Count = int(imgCount)
		wf.colorCount = int(colorCount)
		wf.Title = "#ILIB"
	} else {
		title := make([]byte, 36)
		if _, err := f.Read(title); err != nil {
			f.Close()
			return nil, err
		}
		wf.Title = strings.TrimRight(string(magic)+string(title), "\x00")

		var imgCount, colorCount, paletteSize, verFlag int32
		binary.Read(f, binary.LittleEndian, &imgCount)
		binary.Read(f, binary.LittleEndian, &colorCount)
		binary.Read(f, binary.LittleEndian, &paletteSize)
		binary.Read(f, binary.LittleEndian, &verFlag)
		wf.Count = int(imgCount)
		wf.colorCount = int(colorCount)
		if verFlag == 0 {
			wf.btVersion = 1
			f.Seek(-4, io.SeekCurrent)
		} else {
			wf.btVersion = 0
		}
	}

	if wf.Count <= 0 || wf.Count > 100000 {
		f.Close()
		return nil, fmt.Errorf("invalid image count: %d", wf.Count)
	}

	palData := make([]byte, 256*4)
	if _, err := f.Read(palData); err != nil {
		f.Close()
		return nil, fmt.Errorf("read palette: %w", err)
	}
	for i := range 256 {
		off := i * 4
		wf.Palette[i] = color.RGBA{
			R: palData[off+2],
			G: palData[off+1],
			B: palData[off+0],
			A: 255,
		}
	}
	wf.Palette[0].A = 0
	log.Logf(log.LevelInfo, "WIL", "%s palette[0] RGB=(%d,%d,%d)", filepath.Base(wilPath), wf.Palette[0].R, wf.Palette[0].G, wf.Palette[0].B)

	wixPath := strings.TrimSuffix(wilPath, filepath.Ext(wilPath)) + ".wix"
	if _, err := os.Stat(wixPath); err != nil {
		dir := filepath.Dir(wilPath)
		wilBase := strings.ToLower(strings.TrimSuffix(filepath.Base(wilPath), filepath.Ext(wilPath)))
		var matches []string
		for _, pat := range []string{"*.wix", "*.WIX"} {
			if m, _ := filepath.Glob(filepath.Join(dir, pat)); m != nil {
				matches = append(matches, m...)
			}
		}
		for _, m := range matches {
			mBase := strings.TrimRight(strings.ToLower(strings.TrimSuffix(filepath.Base(m), filepath.Ext(m))), ".")
			if mBase == wilBase {
				wixPath = m
				break
			}
		}
	}
	offsets, err := loadWix(wixPath, wf.Count, wf.btVersion)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("load wix: %w", err)
	}

	wf.offsets = offsets
	wf.Images = make([]*Image, wf.Count)

	log.Logf(log.LevelTrace, "WIL", "已加载 %s：%d 张图片（懒加载）", filepath.Base(wilPath), wf.Count)
	return wf, nil
}

func (wf *File) BtVersion() int  { return wf.btVersion }
func (wf *File) ColorCount() int { return wf.colorCount }

// Path 返回加载来源的 .wil 文件路径 (调试 inspector 用)。
func (wf *File) Path() string { return wf.path }

// GetImage 返回解码后的图片，命中缓存时不做任何 I/O。
// 解码在文件锁外进行（ReadAt 可并发），后台预热协程解码时不会阻塞
// 渲染线程对同一文件其他图片的访问。
func (wf *File) GetImage(idx int) *Image {
	if idx < 0 || idx >= wf.Count {
		return nil
	}

	wf.mu.Lock()
	if img := wf.Images[idx]; img != nil {
		if e := img.entry; e != nil {
			cacheTouch(e)
		}
		wf.mu.Unlock()
		return img
	}
	file := wf.file
	wf.mu.Unlock()

	if file == nil {
		log.Logf(log.LevelWarn, "WIL", "image %d: file closed", idx)
		return &Image{}
	}
	img := wf.decodeImage(file, idx)

	wf.mu.Lock()
	if wf.file == nil {
		// 解码期间文件被关闭：不入缓存，也不记账。
		wf.mu.Unlock()
		return img
	}
	if cur := wf.Images[idx]; cur != nil {
		// 其他协程已抢先解码同一张图，沿用已缓存的结果。
		if e := cur.entry; e != nil {
			cacheTouch(e)
		}
		wf.mu.Unlock()
		return cur
	}
	wf.Images[idx] = img
	var victims []*cacheEntry
	if img.RGBA != nil {
		img.cachedBytes = int64(len(img.RGBA.Pix))
		img.entry = &cacheEntry{file: wf, idx: idx, bytes: img.cachedBytes}
		victims = cacheAdmit(img.entry)
	}
	wf.mu.Unlock()

	for _, v := range victims {
		v.file.dropEvicted(v)
	}
	return img
}

// cacheTouch 将条目提升到全局 LRU 头部。调用方持有条目所属 File.mu。
func cacheTouch(e *cacheEntry) {
	cacheMu.Lock()
	if e.elem != nil {
		cacheLRU.MoveToFront(e.elem)
	}
	cacheMu.Unlock()
}

// cacheAdmit 将新条目入账并从全局 LRU 尾部出队超额条目（可来自任意文件），
// 返回待清理的条目。刚插入的条目受保护：预算小于单图时容忍瞬时超额，
// 避免刚解码的图当轮被逐导致每帧重解码。调用方持有 e.file.mu。
func cacheAdmit(e *cacheEntry) []*cacheEntry {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	e.elem = cacheLRU.PushFront(e)
	cacheUsed += e.bytes
	var victims []*cacheEntry
	for cacheLimit > 0 && cacheUsed > cacheLimit {
		back := cacheLRU.Back()
		if back == nil || back == e.elem {
			break
		}
		v := back.Value.(*cacheEntry)
		cacheLRU.Remove(back)
		v.elem = nil
		cacheUsed -= v.bytes
		victims = append(victims, v)
	}
	return victims
}

// cacheRemove 将条目从全局 LRU 移除并退还字节。幂等。
func cacheRemove(e *cacheEntry) {
	cacheMu.Lock()
	if e.elem != nil {
		cacheLRU.Remove(e.elem)
		e.elem = nil
		cacheUsed -= e.bytes
	}
	cacheMu.Unlock()
}

// dropEvicted 清除已被全局 LRU 出队的缓存图片；若期间该图已被释放成壳
// 或替换，则保持不动。不得在持有 cacheMu 时调用。
func (wf *File) dropEvicted(v *cacheEntry) {
	wf.mu.Lock()
	if img := wf.Images[v.idx]; img != nil && img.entry == v {
		img.entry = nil
		wf.Images[v.idx] = nil
	}
	wf.mu.Unlock()
}

// ReleasePixels 释放缓存图像的像素数据（调用方已把像素拷入 GPU 纹理后使用），
// 保留提供 Width/Height 等元数据的壳条目，腾出的字节归还全局预算。幂等。
func (wf *File) ReleasePixels(idx int) {
	wf.mu.Lock()
	defer wf.mu.Unlock()
	if idx < 0 || idx >= wf.Count {
		return
	}
	img := wf.Images[idx]
	if img == nil || img.RGBA == nil {
		return
	}
	img.RGBA = nil
	img.cachedBytes = 0
	if e := img.entry; e != nil {
		img.entry = nil
		cacheRemove(e)
	}
}

// DropImage 从解码缓存移除一张图片并退还字节预算，但允许之后重新解码。
// 适用于已上传 GPU 且不需要 CPU 侧像素拾取的特效/装备图层：即使 GPU 纹理
// 以后被 LRU 淘汰，下次绘制仍可从文件重新解码，不会变成空壳。幂等。
func (wf *File) DropImage(idx int) {
	wf.mu.Lock()
	defer wf.mu.Unlock()
	if idx < 0 || idx >= wf.Count {
		return
	}
	img := wf.Images[idx]
	if img == nil {
		return
	}
	if e := img.entry; e != nil {
		img.entry = nil
		cacheRemove(e)
	}
	wf.Images[idx] = nil
}

// Info 返回图片尺寸与热点，只读取图片头、不解码像素也不占用解码缓存。
// 用于地图远景物件裁剪等只需尺寸的场景。ok=false 表示图片为空或尺寸非法。
func (wf *File) Info(idx int) (ImageInfo, bool) {
	if idx < 0 || idx >= wf.Count {
		return ImageInfo{}, false
	}
	wf.mu.Lock()
	if img := wf.Images[idx]; img != nil {
		wf.mu.Unlock()
		info := ImageInfo{Width: img.Width, Height: img.Height, HotX: img.HotX, HotY: img.HotY}
		return info, validDims(img.Width, img.Height)
	}
	if wf.headers != nil {
		if h := wf.headers[idx]; h.state != infoUnknown {
			wf.mu.Unlock()
			return h.info(), h.state == infoValid
		}
	}
	file := wf.file
	wf.mu.Unlock()
	if file == nil {
		return ImageInfo{}, false
	}

	var h imageHeader
	if wf.isWZL {
		h = wf.infoWZL(file, idx)
	} else {
		var buf [8]byte
		h = imageHeader{state: infoInvalid}
		if n, err := file.ReadAt(buf[:], int64(wf.offsets[idx])); n == len(buf) || err == nil {
			h.w = int16(binary.LittleEndian.Uint16(buf[0:]))
			h.h = int16(binary.LittleEndian.Uint16(buf[2:]))
			h.hotX = int16(binary.LittleEndian.Uint16(buf[4:]))
			h.hotY = int16(binary.LittleEndian.Uint16(buf[6:]))
			if validDims(int(h.w), int(h.h)) {
				h.state = infoValid
			}
		}
	}

	wf.mu.Lock()
	if wf.file != nil {
		if wf.headers == nil {
			wf.headers = make([]imageHeader, wf.Count)
		}
		wf.headers[idx] = h
	}
	wf.mu.Unlock()
	return h.info(), h.state == infoValid
}

func (h imageHeader) info() ImageInfo {
	return ImageInfo{Width: int(h.w), Height: int(h.h), HotX: h.hotX, HotY: h.hotY}
}

func validDims(w, h int) bool {
	return w > 0 && h > 0 && w <= 4096 && h <= 4096
}

// readFullAt 从 off 处读满 buf；读满时忽略伴随的 io.EOF。
func readFullAt(f *os.File, buf []byte, off int64) error {
	n, err := f.ReadAt(buf, off)
	if n == len(buf) {
		return nil
	}
	if err == nil {
		err = io.ErrUnexpectedEOF
	}
	return err
}

// decodeImage 用 ReadAt 读取并解码一张图片（不依赖共享文件偏移，可并发调用）。
// 像素按行倒序直接写入目标位置，省去额外的上下翻转。
func (wf *File) decodeImage(file *os.File, idx int) *Image {
	if wf.isWZL {
		return wf.decodeWZLImage(file, idx)
	}
	off := int64(wf.offsets[idx])
	headerSize := 8
	if wf.btVersion == 0 {
		headerSize = 12 // 额外的 4 字节 bits 字段
	}
	var hdr [12]byte
	if err := readFullAt(file, hdr[:headerSize], off); err != nil {
		log.Logf(log.LevelWarn, "WIL", "image %d: read header at offset %d: %v", idx, off, err)
		return &Image{}
	}
	w := int(int16(binary.LittleEndian.Uint16(hdr[0:])))
	h := int(int16(binary.LittleEndian.Uint16(hdr[2:])))
	hotX := int16(binary.LittleEndian.Uint16(hdr[4:]))
	hotY := int16(binary.LittleEndian.Uint16(hdr[6:]))

	if !validDims(w, h) {
		log.Logf(log.LevelWarn, "WIL", "image %d: bad dimensions %dx%d", idx, w, h)
		return &Image{Width: w, Height: h, HotX: hotX, HotY: hotY}
	}

	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	pix := rgba.Pix
	stride := w * 4
	dataOff := off + int64(headerSize)

	if wf.colorCount > 256 {
		rowBytes := widthBytes(w, 16)
		raw := make([]byte, rowBytes*h)
		if err := readFullAt(file, raw, dataOff); err != nil {
			log.Logf(log.LevelWarn, "WIL", "image %d: read %d bytes failed: %v", idx, len(raw), err)
			return &Image{}
		}
		for y := range h {
			src := raw[y*rowBytes : y*rowBytes+w*2]
			dst := pix[(h-1-y)*stride : (h-y)*stride]
			for x := range w {
				v := uint16(src[x*2]) | uint16(src[x*2+1])<<8
				if v == 0 {
					continue // NewRGBA 已清零，即全透明
				}
				d := dst[x*4 : x*4+4 : x*4+4]
				d[0] = byte((v >> 11) << 3)
				d[1] = byte(((v >> 5) & 0x3F) << 2)
				d[2] = byte((v & 0x1F) << 3)
				d[3] = 255
			}
		}
	} else {
		rowBytes := widthBytes(w, 8)
		if w == 1 && h == 1 {
			// ChrSel 等资源的单像素占位图只有一个索引字节，无行填充。
			// 对于有填充的占位图，也只需读取第一个字节。
			rowBytes = 1
		}
		raw := make([]byte, rowBytes*h)
		if err := readFullAt(file, raw, dataOff); err != nil {
			log.Logf(log.LevelWarn, "WIL", "image %d: read %d bytes failed: %v", idx, len(raw), err)
			return &Image{}
		}
		// 调色板预先打包成 4 字节，逐像素整块拷贝。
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
	}

	return &Image{
		Width:  w,
		Height: h,
		HotX:   hotX,
		HotY:   hotY,
		RGBA:   rgba,
	}
}

func (wf *File) Close() {
	wf.mu.Lock()
	defer wf.mu.Unlock()
	if wf.file != nil {
		wf.file.Close()
		wf.file = nil
	}
	for i, img := range wf.Images {
		if img != nil && img.entry != nil {
			cacheRemove(img.entry)
			img.entry = nil
		}
		wf.Images[i] = nil
	}
	wf.headers = nil
}

func loadWix(wixPath string, expectedCount int, btVersion int) ([]int32, error) {
	f, err := os.Open(wixPath)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", wixPath, err)
	}
	defer f.Close()

	magic := make([]byte, 5)
	if _, err := f.Read(magic); err != nil {
		return nil, err
	}

	isILib := string(magic) == "#INDX"
	if isILib {
		f.Seek(44, io.SeekStart)
	} else {
		title := make([]byte, 36)
		f.Read(title)
	}

	var indexCount int32
	binary.Read(f, binary.LittleEndian, &indexCount)
	if !isILib {
		var verFlag int32
		binary.Read(f, binary.LittleEndian, &verFlag)
		if btVersion == 1 {
			f.Seek(-4, io.SeekCurrent)
		}
	}

	if int(indexCount) != expectedCount {
		return nil, fmt.Errorf("index count mismatch: wix=%d, wil=%d", indexCount, expectedCount)
	}

	offsets := make([]int32, indexCount)
	if err := binary.Read(f, binary.LittleEndian, offsets); err != nil {
		return nil, fmt.Errorf("read offsets: %w", err)
	}

	return offsets, nil
}
