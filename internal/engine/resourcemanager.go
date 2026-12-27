package engine

import (
	"container/list"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"sync"

	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/wil"
)

var texLogCount int

// maxCachedTextures 纹理缓存 LRU 上限（路线图 6.5：Delphi WIL.pas:45
// FreeOldMemorys/MaxMemorySize 的等价机制，防止长跑图内存只增不减）。
const maxCachedTextures = 8192

// Sprite 是已上传到 GPU 的 WIL 精灵及其布局元数据。
type Sprite struct {
	Tex    uint32
	Width  int
	Height int
	HotX   int16
	HotY   int16
}

// texKey 是纹理缓存的值类型键，避免热路径每帧用 fmt.Sprintf 拼接字符串。
type texKey struct {
	file  *wil.File
	index int
}

// texEntry 是纹理缓存 LRU 节点。
type texEntry struct {
	key    texKey
	sprite Sprite
}

// ResourceManager 管理 WIL 文件加载与纹理缓存。
type ResourceManager struct {
	dataDir string
	gl      *GLState

	// WIL 文件
	Tiles     *wil.File
	SmTiles   *wil.File
	Objects   [15]*wil.File
	Hum       *wil.File
	Hair      *wil.File
	Weapon    *wil.File
	Mon       [33]*wil.File
	Npc       *wil.File
	Magic     *wil.File
	Magic2    *wil.File
	Items     *wil.File
	StateItem *wil.File
	DnItems   *wil.File
	Prguse    *wil.File
	Prguse2   *wil.File
	Prguse3   *wil.File
	UI1       *wil.File // 15周年客户端 ui1.wzl：含 1024 版经典界面素材（2850 登录、2851 选角、4120 底栏等）
	ChrSel    *wil.File
	Mmap      *wil.File
	Effect    *wil.File
	Dragon    *wil.File
	Event     *wil.File
	HumEffect *wil.File
	MagIcon   *wil.File

	// 纹理缓存（LRU：长期未访问的纹理被淘汰释放显存）
	mu       sync.Mutex
	texCache map[texKey]*list.Element // (wil, index) -> LRU 节点
	texLRU   *list.List               // 头部最近使用

	// 懒加载的辅助 WIL（St<N>.wil 装备外观文件、magic6.wil 等）；nil 值用于缓存
	// 加载失败的结果。
	extraMu sync.Mutex
	extras  map[string]*wil.File
}

// NewResourceManager 创建一个新的资源管理器并加载所有 WIL 文件。
func NewResourceManager(dataDir string, gl *GLState) (*ResourceManager, error) {
	rm := &ResourceManager{
		dataDir:  dataDir,
		gl:       gl,
		texCache: make(map[texKey]*list.Element),
		texLRU:   list.New(),
	}

	if err := rm.loadAll(); err != nil {
		return nil, err
	}

	return rm, nil
}

// DataDir 返回数据目录路径。
func (rm *ResourceManager) DataDir() string {
	return rm.dataDir
}

func (rm *ResourceManager) loadAll() error {
	load := func(name string) (*wil.File, error) {
		path := filepath.Join(rm.dataDir, name)
		f, err := wil.Load(path)
		if err != nil {
			return nil, fmt.Errorf("load %s: %w", name, err)
		}
		return f, nil
	}

	var err error

	// 地图地砖
	rm.Tiles, err = load("Tiles.wil")
	if err != nil {
		return err
	}
	rm.SmTiles, err = load("SmTiles.wil")
	if err != nil {
		return err
	}

	// Objects（1-15）
	for i := range 15 {
		name := fmt.Sprintf("Objects%d.wil", i+1)
		if i == 0 {
			name = "Objects.wil"
		}
		rm.Objects[i], _ = load(name) // 可选，忽略错误
	}

	// 角色资源
	rm.Hum, err = load("Hum.wil")
	if err != nil {
		return err
	}
	rm.Hair, err = load("Hair.wil")
	if err != nil {
		return err
	}
	rm.Weapon, err = load("Weapon.wil")
	if err != nil {
		return err
	}

	// 怪物文件（Mon1-Mon33，可选；缺失的 Mon31/Mon32 为 nil，由外观选择逻辑回退）
	for i := range 33 {
		name := fmt.Sprintf("Mon%d.wil", i+1)
		rm.Mon[i], _ = load(name)
	}

	// NPC
	rm.Npc, err = load("Npc.wil")
	if err != nil {
		return err
	}

	// 魔法特效
	rm.Magic, _ = load("Magic.wil")
	rm.Magic2, _ = load("Magic2.wil")

	// 物品
	rm.Items, err = load("Items.wil")
	if err != nil {
		return err
	}
	rm.StateItem, err = load("StateItem.wil")
	if err != nil {
		return err
	}
	rm.DnItems, err = load("DnItems.wil")
	if err != nil {
		return err
	}

	// UI
	rm.Prguse, err = load("Prguse.wil")
	if err != nil {
		return err
	}
	rm.Prguse2, _ = load("Prguse2.wil")
	rm.Prguse3, _ = load("Prguse3.wil")
	rm.UI1, _ = load("ui1.wil")

	// 角色选择
	rm.ChrSel, err = load("ChrSel.wil")
	if err != nil {
		return err
	}

	// 小地图
	rm.Mmap, _ = load("mmap.wil")

	// 特效
	rm.Effect, _ = load("Effect.wil")
	rm.Dragon, _ = load("Dragon.wil")
	rm.Event, _ = load("Event.wil")
	rm.HumEffect, _ = load("HumEffect.wil")
	rm.MagIcon, _ = load("MagIcon.wil")

	return nil
}

// HasUI1024 判断资源中是否包含 15 周年客户端的 1024×768 经典界面素材。
func (rm *ResourceManager) HasUI1024() bool {
	if rm == nil || rm.UI1 == nil {
		return false
	}
	login, ok1 := rm.UI1.Info(2850)
	sel, ok2 := rm.UI1.Info(2851)
	bar, ok3 := rm.UI1.Info(4120)
	return ok1 && ok2 && ok3 &&
		login.Width == 1024 && login.Height == 768 &&
		sel.Width == 1024 && sel.Height == 768 &&
		bar.Width == 1024 && bar.Height == 250
}

// GetTexture 返回给定 WIL 文件和图像索引对应的缓存纹理。
func (rm *ResourceManager) GetTexture(f *wil.File, index int) uint32 {
	sp, ok := rm.GetSprite(f, index)
	if !ok {
		return 0
	}
	return sp.Tex
}

// GetSprite 返回给定 WIL 文件和图像索引对应的 GPU 纹理及尺寸/热点。
// 命中缓存时直接返回，不再访问 WIL 像素缓存，避免 CPU 缓存淘汰后反复重解码。
func (rm *ResourceManager) GetSprite(f *wil.File, index int) (Sprite, bool) {
	if f == nil || index < 0 || index >= f.Count {
		return Sprite{}, false
	}

	key := texKey{file: f, index: index}

	rm.mu.Lock()
	if el, ok := rm.texCache[key]; ok {
		if el != rm.texLRU.Front() {
			rm.texLRU.MoveToFront(el)
		}
		sp := el.Value.(*texEntry).sprite
		rm.mu.Unlock()
		return sp, true
	}
	rm.mu.Unlock()

	img := f.GetImage(index)
	if img == nil || img.RGBA == nil {
		log.Logf(log.LevelWarn, "GL", "GetTexture MISS file=%s idx=%d img=%v rgba=%v", f.Title, index, img != nil, img != nil && img.RGBA != nil)
		return Sprite{}, false
	}

	tex := rm.gl.UploadTexture(img.RGBA)
	sp := Sprite{
		Tex:    tex,
		Width:  img.Width,
		Height: img.Height,
		HotX:   img.HotX,
		HotY:   img.HotY,
	}
	texLogCount++
	if texLogCount <= 30 {
		iw := img.Width
		midRow := img.Height / 2
		var midSample strings.Builder
		if midRow < img.Height {
			rowOff := midRow * iw * 4
			for x := 0; x < iw && x < 8; x++ {
				off := rowOff + x*4
				fmt.Fprintf(&midSample, "(%d,%d,%d,%d) ", img.RGBA.Pix[off], img.RGBA.Pix[off+1], img.RGBA.Pix[off+2], img.RGBA.Pix[off+3])
			}
		}
		log.Logf(log.LevelInfo, "GL", "GetTexture #%d file=%s idx=%d %dx%d tex=%d midRow_RGBA=[%s]",
			texLogCount, f.Title, index, img.Width, img.Height, tex, midSample.String())
	}

	// 纯绘制图层（技能特效、武器、头发、翅膀等，不做 CPU 像素级鼠标拾取）
	// 上传 GPU 后立即释放 CPU 像素，不挤占 128 MiB 解码预算也不增加 GC 压力。
	if rm.dropCPUAfterUpload(f) {
		f.DropImage(index)
	}

	rm.mu.Lock()
	if rm.texCache == nil {
		rm.texCache = make(map[texKey]*list.Element)
		rm.texLRU = list.New()
	}
	// 并发竞态：另一路径可能已插入同一 key
	if el, ok := rm.texCache[key]; ok {
		existing := el.Value.(*texEntry).sprite
		rm.mu.Unlock()
		rm.gl.DeleteTexture(tex)
		return existing, true
	}
	el := rm.texLRU.PushFront(&texEntry{key: key, sprite: sp})
	rm.texCache[key] = el
	// LRU 淘汰：超出上限删除最久未访问的纹理（释放显存）
	for rm.texLRU.Len() > maxCachedTextures {
		back := rm.texLRU.Back()
		if back == nil {
			break
		}
		evicted := back.Value.(*texEntry)
		rm.texLRU.Remove(back)
		delete(rm.texCache, evicted.key)
		rm.gl.DeleteTexture(evicted.sprite.Tex)
	}
	rm.mu.Unlock()

	return sp, true
}

// dropCPUAfterUpload 判断该 WIL 文件上传 GPU 后是否可直接回收 CPU 像素。
// 保留 Hum/Mon/Npc/Dragon/Effect/DnItems/Prguse*/Items 等需要像素级拾取的文件。
func (rm *ResourceManager) dropCPUAfterUpload(f *wil.File) bool {
	if f == rm.Magic || f == rm.Magic2 || f == rm.Event ||
		f == rm.HumEffect || f == rm.Weapon || f == rm.Hair || f == rm.Mmap {
		return true
	}
	return f != nil && strings.EqualFold(filepath.Base(f.Path()), "magic6.wil")
}

// GetImage 返回给定 WIL 文件和索引对应的原始图像。
func (rm *ResourceManager) GetImage(f *wil.File, index int) *image.RGBA {
	if f == nil || index < 0 || index >= f.Count {
		return nil
	}
	img := f.GetImage(index)
	if img == nil {
		return nil
	}
	return img.RGBA
}

// GetExtraWil 按文件名懒加载一个辅助 WIL/WZL（如 "St1.wil"、"Tiles8.wil"、"Objects30.wil"）。
// 文件不存在时返回 nil（并缓存失败结果避免重复 I/O）。
func (rm *ResourceManager) GetExtraWil(name string) *wil.File {
	if rm == nil {
		return nil
	}
	rm.extraMu.Lock()
	defer rm.extraMu.Unlock()
	if rm.extras == nil {
		rm.extras = make(map[string]*wil.File)
	}
	if f, ok := rm.extras[name]; ok {
		return f
	}
	f, err := wil.Load(filepath.Join(rm.dataDir, name))
	if err != nil {
		rm.extras[name] = nil
		return nil
	}
	rm.extras[name] = f
	return f
}

// GetTilesFile 返回背景层 area 对应的地砖图库（0 → Tiles.wil/wzl，N → Tiles{N+1}.wil/wzl）。
func (rm *ResourceManager) GetTilesFile(area int) *wil.File {
	if rm == nil || area < 0 {
		return nil
	}
	if area == 0 {
		return rm.Tiles
	}
	return rm.GetExtraWil(fmt.Sprintf("Tiles%d.wil", area+1))
}

// GetSmTilesFile 返回中间层 area 对应的小地砖图库（0 → SmTiles.wil/wzl，N → SmTiles{N+1}.wil/wzl）。
func (rm *ResourceManager) GetSmTilesFile(area int) *wil.File {
	if rm == nil || area < 0 {
		return nil
	}
	if area == 0 {
		return rm.SmTiles
	}
	return rm.GetExtraWil(fmt.Sprintf("SmTiles%d.wil", area+1))
}

// GetObjectsFile 返回前景层 area 对应的物件图库（0 → Objects.wil/wzl，N → Objects{N+1}.wil/wzl）。
func (rm *ResourceManager) GetObjectsFile(area int) *wil.File {
	if rm == nil || area < 0 {
		return nil
	}
	if area < len(rm.Objects) {
		return rm.Objects[area]
	}
	return rm.GetExtraWil(fmt.Sprintf("Objects%d.wil", area+1))
}

// ClearCache 清空纹理缓存。
func (rm *ResourceManager) ClearCache() {
	rm.mu.Lock()
	for _, el := range rm.texCache {
		rm.gl.DeleteTexture(el.Value.(*texEntry).sprite.Tex)
	}
	rm.texCache = make(map[texKey]*list.Element)
	if rm.texLRU != nil {
		rm.texLRU.Init()
	}
	rm.mu.Unlock()
}

// Destroy 释放所有资源。
func (rm *ResourceManager) Destroy() {
	rm.ClearCache()
	rm.closeAllWils()
}

func (rm *ResourceManager) closeAllWils() {
	files := []*wil.File{
		rm.Tiles, rm.SmTiles, rm.Hum, rm.Hair, rm.Weapon, rm.Npc,
		rm.Magic, rm.Magic2, rm.Items, rm.StateItem, rm.DnItems,
		rm.Prguse, rm.Prguse2, rm.Prguse3, rm.ChrSel, rm.Mmap,
		rm.Effect, rm.Dragon, rm.Event, rm.HumEffect, rm.MagIcon,
	}
	for _, f := range files {
		if f != nil {
			f.Close()
		}
	}
	for _, f := range rm.Objects {
		if f != nil {
			f.Close()
		}
	}
	for _, f := range rm.Mon {
		if f != nil {
			f.Close()
		}
	}
	rm.extraMu.Lock()
	for _, f := range rm.extras {
		if f != nil {
			f.Close()
		}
	}
	rm.extras = nil
	rm.extraMu.Unlock()
}
