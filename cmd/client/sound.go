// 本文件管理客户端音效和背景音乐。
package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/speaker"
	"github.com/gopxl/beep/v2/wav"

	"github.com/guozi9999/marfago/internal/log"
)

const (
	speakerSampleRate = 44100
	speakerBufferSize = speakerSampleRate / 4 // 250ms
	maxPolyphony      = 32
)

var gSound *SoundEngine

type cachedWAV struct {
	buf    *beep.Buffer
	format beep.Format
}

// soundRequest 记录音效资源及当前场景的音效代次。
type soundRequest struct {
	path  string
	epoch uint64
}

// musicRequest 标识当前场景等待加载的背景音乐。
type musicRequest struct {
	path  string
	epoch uint64
	loop  bool
}

type SoundEngine struct {
	sfxMixer   *beep.Mixer
	musicMixer *beep.Mixer

	soundList []string
	cache     map[string]*cachedWAV
	wavDir    string
	requests  chan soundRequest
	done      chan struct{}
	epoch     atomic.Uint64

	musicRequests chan musicRequest
	musicDone     chan struct{}
	musicEpoch    atomic.Uint64
	mapTrack      beep.StreamSeekCloser // 受 speaker 锁保护

	sfxEnabled atomic.Bool
	bgmEnabled atomic.Bool

	dataDir   string
	activeSfx atomic.Int32
}

func NewSoundEngine(dataDir string) (*SoundEngine, error) {
	if err := speaker.Init(speakerSampleRate, speakerBufferSize); err != nil {
		return nil, err
	}

	se := &SoundEngine{
		sfxMixer:      &beep.Mixer{},
		musicMixer:    &beep.Mixer{},
		cache:         make(map[string]*cachedWAV),
		dataDir:       dataDir,
		requests:      make(chan soundRequest, maxPolyphony),
		done:          make(chan struct{}),
		musicRequests: make(chan musicRequest, 1),
		musicDone:     make(chan struct{}),
	}
	se.sfxMixer.KeepAlive(true)
	se.musicMixer.KeepAlive(true)
	se.sfxEnabled.Store(true)
	se.bgmEnabled.Store(true)

	speaker.Play(se.sfxMixer)
	speaker.Play(se.musicMixer)

	se.wavDir = filepath.Join(dataDir, "wav")
	lstPath := filepath.Join(se.wavDir, "sound.lst")
	se.soundList = loadSoundList(lstPath)
	if len(se.soundList) == 0 {
		se.wavDir = filepath.Join(filepath.Dir(dataDir), "Wav")
		lstPath = filepath.Join(se.wavDir, "sound.lst")
		se.soundList = loadSoundList(lstPath)
	}
	log.Logf(log.LevelInfo, "Sound", "loaded %d sound entries from %s", len(se.soundList), lstPath)
	go se.runSFX()
	go se.runMusic()

	return se, nil
}

// PlaySound 从游戏线程提交音效，在音频队列满时丢弃新请求。
func (se *SoundEngine) PlaySound(idx int) {
	if se == nil || !se.sfxEnabled.Load() {
		return
	}
	if idx < 0 || idx >= len(se.soundList) || se.soundList[idx] == "" {
		return
	}
	req := soundRequest{path: se.soundList[idx], epoch: se.epoch.Load()}
	select {
	case se.requests <- req:
	default:
	}
}

// runSFX 在游戏帧以外加载、解码并提交短音效。
func (se *SoundEngine) runSFX() {
	defer close(se.done)
	for req := range se.requests {
		if req.epoch != se.epoch.Load() || se.activeSfx.Load() >= maxPolyphony {
			continue
		}
		buf, format, err := se.getCachedWAV(se.resolvePath(req.path))
		if err != nil {
			continue
		}

		speaker.Lock()
		if req.epoch == se.epoch.Load() {
			var stream beep.Streamer = buf.Streamer(0, buf.Len())
			if format.SampleRate != speakerSampleRate {
				stream = beep.Resample(4, format.SampleRate, speakerSampleRate, stream)
			}
			se.activeSfx.Add(1)
			done := beep.Callback(func() { se.activeSfx.Add(-1) })
			se.sfxMixer.Add(beep.Seq(stream, done))
		}
		speaker.Unlock()
	}
}

// PlayBGM 播放登录、选角或死亡场景的循环音乐。
func (se *SoundEngine) PlayBGM(relPath string) {
	if se == nil || relPath == "" || !se.bgmEnabled.Load() {
		return
	}
	se.SilenceSound()
	se.queueMusic(relPath, true)
}

// PlayMapMusic 按新地图的音乐编号替换当前曲目。
func (se *SoundEngine) PlayMapMusic(musicID int) {
	if se == nil {
		return
	}
	se.StopMapMusic()
	if musicID >= 0 && se.bgmEnabled.Load() {
		se.queueMusic(filepath.Join("Music", strconv.Itoa(musicID)+".mp3"), false)
	}
}

// queueMusic 由游戏线程提交请求，最新场景替换尚未开始的旧请求。
func (se *SoundEngine) queueMusic(path string, loop bool) {
	select {
	case <-se.musicRequests:
	default:
	}
	se.musicRequests <- musicRequest{path: path, epoch: se.musicEpoch.Load(), loop: loop}
}

// runMusic 在后台准备音乐，只提交仍属于当前场景的结果。
func (se *SoundEngine) runMusic() {
	defer close(se.musicDone)
	for req := range se.musicRequests {
		if req.epoch != se.musicEpoch.Load() {
			continue
		}
		stream, track := se.loadMusic(req)
		if stream == nil {
			continue
		}
		speaker.Lock()
		if req.epoch == se.musicEpoch.Load() && se.bgmEnabled.Load() {
			se.mapTrack = track
			if track != nil {
				stream = beep.Seq(stream, beep.Callback(func() {
					track.Close()
					se.mapTrack = nil
				}))
			}
			se.musicMixer.Add(stream)
		} else if track != nil {
			track.Close()
		}
		speaker.Unlock()
	}
}

// loadMusic 从内存循环播放场景 WAV，或打开地图 MP3 流。
func (se *SoundEngine) loadMusic(req musicRequest) (beep.Streamer, beep.StreamSeekCloser) {
	path := se.resolvePath(req.path)
	if !req.loop {
		f, err := os.Open(path)
		if err != nil {
			return nil, nil
		}
		track, format, err := mp3.Decode(f)
		if err != nil {
			f.Close()
			return nil, nil
		}
		if format.SampleRate != speakerSampleRate {
			return beep.Resample(4, format.SampleRate, speakerSampleRate, track), track
		}
		return track, track
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	track, format, err := wav.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, nil
	}
	loop, err := beep.Loop2(track)
	if err != nil {
		return nil, nil
	}
	if format.SampleRate != speakerSampleRate {
		return beep.Resample(4, format.SampleRate, speakerSampleRate, loop), nil
	}
	return loop, nil
}

// stopMusicLocked 停止播放并使已提交的后台加载请求失效。
func (se *SoundEngine) stopMusicLocked() {
	se.musicEpoch.Add(1)
	se.musicMixer.Clear()
	if se.mapTrack != nil {
		se.mapTrack.Close()
		se.mapTrack = nil
	}
}

func (se *SoundEngine) StopMapMusic() {
	if se == nil {
		return
	}
	speaker.Lock()
	se.stopMusicLocked()
	speaker.Unlock()
}

func (se *SoundEngine) SilenceSound() {
	if se == nil {
		return
	}
	speaker.Lock()
	se.epoch.Add(1)
	se.sfxMixer.Clear()
	se.activeSfx.Store(0)
	se.stopMusicLocked()
	speaker.Unlock()
}

func (se *SoundEngine) ToggleSFX() bool {
	if se == nil {
		return false
	}
	on := !se.sfxEnabled.Load()
	se.sfxEnabled.Store(on)
	if !on {
		speaker.Lock()
		se.epoch.Add(1)
		se.sfxMixer.Clear()
		se.activeSfx.Store(0)
		speaker.Unlock()
	}
	return on
}

func (se *SoundEngine) ToggleBGM() bool {
	if se == nil {
		return false
	}
	on := !se.bgmEnabled.Load()
	se.bgmEnabled.Store(on)
	if !on {
		se.StopMapMusic()
	}
	return on
}

func (se *SoundEngine) SFXEnabled() bool {
	if se == nil {
		return false
	}
	return se.sfxEnabled.Load()
}

func (se *SoundEngine) BGMEnabled() bool {
	if se == nil {
		return false
	}
	return se.bgmEnabled.Load()
}

func (se *SoundEngine) Close() {
	if se == nil {
		return
	}
	se.SilenceSound()
	close(se.requests)
	close(se.musicRequests)
	<-se.done
	<-se.musicDone
	speaker.Close()
}

func (se *SoundEngine) resolvePath(rel string) string {
	rel = strings.ReplaceAll(rel, "\\", string(filepath.Separator))
	if dir, name := filepath.Split(rel); strings.EqualFold(filepath.Clean(dir), "wav") {
		return filepath.Join(se.wavDir, name)
	}
	return filepath.Join(se.dataDir, rel)
}

func (se *SoundEngine) getCachedWAV(path string) (*beep.Buffer, beep.Format, error) {
	if c, ok := se.cache[path]; ok {
		return c.buf, c.format, nil
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, beep.Format{}, err
	}
	streamer, format, err := wav.Decode(f)
	if err != nil {
		f.Close()
		return nil, beep.Format{}, err
	}

	buf := beep.NewBuffer(format)
	buf.Append(streamer)
	streamer.Close()

	se.cache[path] = &cachedWAV{buf: buf, format: format}

	return buf, format, nil
}

// loadSoundList 解析 sound.lst（Delphi SoundUtil:151-178）。
// 格式：索引: 相对路径，; 注释行，索引严格递增，稀疏缺口用空串占位。
func loadSoundList(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var list []string
	maxIdx := -1
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		idxStr, filePart, found := splitSoundLine(line)
		if !found {
			continue
		}
		n, err := strconv.Atoi(idxStr)
		if err != nil {
			n = 0
		}
		if n <= maxIdx {
			continue
		}
		for len(list) <= n {
			list = append(list, "")
		}
		list[n] = strings.TrimSpace(filePart)
		maxIdx = n
	}
	if err := scanner.Err(); err != nil {
		return nil
	}
	return list
}

func splitSoundLine(line string) (idx, file string, ok bool) {
	for i, ch := range line {
		if ch == ':' || ch == ' ' || ch == '\t' {
			idx = strings.TrimSpace(line[:i])
			file = strings.TrimSpace(line[i+1:])
			if idx != "" && file != "" {
				return idx, file, true
			}
			// 冒号后面可能有空格，继续找下一个分隔符
			if ch == ':' {
				file = strings.TrimSpace(line[i+1:])
				if file != "" {
					return idx, file, true
				}
			}
			return "", "", false
		}
	}
	return "", "", false
}
