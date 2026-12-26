# Delphi 版声音系统实现

> 本文档描述参考实现的系统结构与行为。

## 一、架构总览

MIR2 客户端的声音系统是**双通道、分层门面**结构：全部 WAV 音效与循环 BGM 走 DirectSound 通道，MP3 地图音乐走 DirectShow 通道，两条通道互不相通，停止逻辑各自独立。

```
┌──────────────────────────────────────────────────────────────────────┐
│  触发层（游戏逻辑）                                                    │
│    TActor.SetSound / RunSound / RunActSound                           │
│    TPlayScene / TLoginScene / TSelectChrScene                         │
│    TFrmDlg UI 事件                                                    │
│    TfrmMain 消息分发 / DrawEffectHum                                  │
│    特化怪物子类                                                       │
│    魔法特效                                                           │
├──────────────────────────────────────────────────────────────────────┤
│  门面层                                                                │
│    PlaySound(idx)      按索引播一次性音效                              │
│    PlayBGM(wav)        循环播 WAV 背景乐                               │
│    PlayMp3(name,flag)  MP3 播放/停止                                   │
│    PlayMapMusic(flag)  按地图编号播 .\Music\<n>.mp3                    │
│    SilenceSound        g_Sound.Clear 全停（停不掉 MP3）                │
│    ItemClickSound / ItemUseSound   按物品 StdMode 发声                 │
│    g_SoundList         索引→文件表（.\wav\sound.lst）                  │
├──────────────────────────────┬───────────────────────────────────────┤
│  通道 A：DirectSound          │  通道 B：DirectShow                    │
│  TSoundEngine                │  TMPEG                                 │
│   - WAV 一次性音效（可叠加）  │   - 地图音乐 .\Music\<n>.mp3           │
│   - 循环 WAV BGM              │   - COM FilterGraph + RenderFile       │
│   - 全内存、无缓存、无上限    │   - 异步、不可循环、音量不可调         │
│  TDirectSoundBuffer          │  IGraphBuilder / IMediaControl         │
│  TDirectSound → DSound.dll   │  → quartz.dll                          │
├──────────────────────────────┴───────────────────────────────────────┤
│  WAV 解析         ：TWave / TWaveStream（RIFF 解析，全量进内存）       │
│           ：DirectShow COM 接口声明（纯 SDK 头，无业务逻辑）           │
└──────────────────────────────────────────────────────────────────────┘
```

### 核心设计原则

1. **双通道分离**：WAV（音效 + 场景 BGM）与 MP3（地图音乐）走完全不同的技术栈。`SilenceSound` 只能停 DirectSound 通道；停 MP3 必须显式 `PlayMp3('',False)`。
2. **全内存播放**：WAV 文件每次整段解析进堆内存再灌入次级缓冲，无流式播放——DelphiX 自带的 `TAudioStream` 流式设施存在但游戏未使用。
3. **无缓存、无复音上限**：`PlaySound` 每次调用都重新读盘、新建缓冲；同名音效重复调用直接叠加，没有"停旧播新"逻辑，也没有复音数量限制，回收靠 500ms 定时器。
4. **失败静默降级**：DirectSound 初始化失败时 `g_Sound := nil; MP3 := nil`，所有发声函数经 nil 守卫与空 `except` 静默失效——无声卡机器上游戏照常运行。
5. **惰性 COM**：`TMPEG.Create` 不建图（`Init` 被注释），每次 `Play` 重新初始化整个 FilterGraph。
6. **开关不持久化**：`g_boSound`/`g_boBGSound` 仅运行期变量，重启回到默认 `True`；且 `g_boBGSound` 没有任何运行期切换入口（见第八章）。

---

## 二、全局状态与初始化/销毁

### 2.1 全局变量

| 变量 | 类型 | 说明 |
| ------ | ------ | ------ |
| `g_DXSound` | `TDXSound` | DelphiX 声音组件（设备层，持有 `TDirectSound`） |
| `g_Sound` | `TSoundEngine` | 音效引擎（通道 A） |
| `g_boSound` | `Boolean` | 音效开关（注释「声音开关」） |
| `g_boBGSound` | `Boolean` | 背景音乐开关（注释「背景音乐开关」） |
| `g_nMapMusic` | `Integer` | 当前地图音乐编号（来自服务端） |
| `g_SoundList` | `TStringList` | 音效索引表（注释「声音列表」） |
| `MP3` | `TMPEG` | MP3 播放器（通道 B，窗体字段） |
| `BGMusicList` | `TStringList` | 地图 BGM 映射表（已废弃，见 6.3） |

### 2.2 初始化链

启动顺序：`Application.Initialize` → `CreateForm(TfrmMain)`→ `CreateForm(TFrmDlg)`→ `CreateForm(TfrmDlgConfig)`→ `InitObj`→ `Application.Run`。声音初始化全部发生在 `TfrmMain.FormCreate`中：

| 步骤 | 代码 |
| ------ | ------ |
| 创建组件 | `g_DXSound := TDXSound.Create(Self)` |
| 初始化 | `g_DXSound.Initialize` |
| 成功分支 | `if g_DXSound.Initialized then` `g_Sound := TSoundEngine.Create(g_DXSound.DSound)` |
| 创建 MP3 | `MP3 := TMPEG.Create(nil)`（纯音频模式，无视频宿主窗口） |
| 失败分支 | `g_Sound := nil; MP3 := nil`（注释「g_dxSound初始化失敗則置空」） |
| 默认开关 | `g_boSound := True; g_boBGSound := True` |
| 建表 | `g_SoundList := TStringList.Create; BGMusicList := TStringList.Create` |
| 载表 | `LoadSoundList('.\wav\sound.lst')` |
| 载入 BGM 表 | `LoadBGMusicList('.\wav\sound.lst')`（喂同一个文件，已废弃，见 6.3） |

要点：

- `g_DXSound` **不是 dfm 组件**——dfm 中无任何 DXSound/Sound/MP3 相关条目，全部为代码创建。
- `TCustomDXSound` 的 `AutoInitialize` 在 `Loaded` 时也会自动初始化，但主窗体又手动调了一次 `Initialize`——组件层的自动初始化吞 `EDirectSoundError`，而这里的手动调用配合 `Initialized` 属性检查走失败置空分支。
- `LoadSoundList` 先于任何场景创建（`DScreen` 等在之后才创建），保证登录场景 `PlayBGM` 时索引表已就绪。

### 2.3 销毁

`FormDestroy`（释放过程）中的释放顺序：

| 代码 |
| ------ |
| `g_Sound.Free` |
| `g_SoundList.Free` |
| `BGMusicList.Free` |
| `g_DXSound.Free` |

泄漏记录：`MP3`（`TMPEG`）在 `FormDestroy` 中**从未 Free**（该区间无 `MP3.Free`）；`BGMusicList.Objects` 里的 `^String` 堆指针从不 `Dispose`。两者随进程退出回收。

---

## 三、DirectSound 引擎

DelphiX 库的 DirectSound 封装，2599 行。游戏只使用其中 `TDirectSound` / `TDirectSoundBuffer` / `TSoundEngine` / `TCustomDXSound` 四个类，流式播放与波表集合设施完全未使用。

### 3.1 类清单

| 名称 | 职责 | 游戏使用 |
| ------ | ------ | ---------- |
| `EDirectSoundError` | DirectSound 通用异常 | ✓ |
| `EDirectSoundBufferError` | 缓冲区异常 | ✓ |
| `TDirectSound` | IDirectSound 设备封装，管理全部缓冲生命周期 | ✓ |
| `TDirectSoundBuffer` | 次级缓冲封装 | ✓ |
| `TAudioStream` | 流式播放（后台线程喂环形缓冲） | ✗ |
| `TAudioFileStream` | 文件版流式播放 | ✗ |
| `TSoundCaptureStream` | DirectSoundCapture 录音流 | ✗ |
| `TSoundEngine` | 一次性音效池（**游戏音效引擎**） | ✓ |
| `TCustomDXSound` / `TDXSound` | VCL 组件层：初始化/协作级/主缓冲/窗体挂钩 | ✓ |
| `TWaveCollectionItem` / `TWaveCollection` | 命名波表项（带复音池），DFM 序列化 | ✗ |
| `TCustomDXWaveList` / `TDXWaveList` | 波表组件 | ✗ |
| `TDXSoundDirectSound` | `TDirectSound` 私有子类，接线缓冲恢复回调 | ✓（内部） |

「未使用」经全目录 `findstr` 验证：`TAudioStream`/`TAudioFileStream`/`TSoundCaptureStream`/`TWaveCollection`/`TDXWaveList` 只出现在该单元自身。

### 3.2 TDirectSound — 设备层

**创建与销毁**

- `Create(GUID: PGUID)`：先建 `FBufferList := TList.Create`，再 `DXDirectSoundCreate(GUID, FIDSound, nil)`；返回非 `DS_OK` 抛 `EDirectSoundError.CreateFmt(SCannotInitialized, [SDirectSound])`。
- `DirectSoundCreate` 从 `DSound.dll` **运行时动态加载**（通过 `DXDirectSoundCreate`），非静态链接——无 DSound.dll 的机器上在异常路径降级。
- `Destroy`：`while BufferCount > 0 do Buffers[BufferCount-1].Free`——设备负责销毁挂在它上面的所有缓冲；最后 `FIDSound := nil`释放 COM 接口。

**缓冲注册表 FBufferList**

每个 `TDirectSoundBuffer.Create` 把自己 `Add` 进所属设备的 `FBufferList`，`Destroy` 时 `Remove`。这是「设备 → 缓冲」的所有权登记，**不是音效缓存**。

**属性与异常守卫**

- `BufferCount` / `Buffers[]`：，getter。
- `IDSound` getter：，`Self = nil` 安全。
- `ISound` getter：——若接口为 nil **抛异常** `SNotMade 'IDirectSound'`。所有缓冲操作都走 `ISound`，「设备不可用还去用」以异常暴露，再由上层空 `except` 吞掉。

**缓冲丢失自动恢复**

- `CheckBuffer(Buffer)`：当某缓冲 `DXResult = DSERR_BUFFERLOST`且不在恢复过程中（`FInRestoreBuffer` 防重入），调虚方法 `DoRestoreBuffer`。
- 基类 `DoRestoreBuffer` 为空；子类 `TDXSoundDirectSound.DoRestoreBuffer` 转发到组件 `FDXSound.Restore`，触发 `dsntRestore` 通知链。
- 触发点在 `TDirectSoundBuffer.Check`，由基类 `TDirectX` 在每次 API 调用后回调。

### 3.3 TDirectSoundBuffer — 次级缓冲

**创建参数（SetSize）**

- `dwSize := SizeOf(TDSBufferDesc)`
- `dwFlags := DSBCAPS_CTRLDEFAULT`——默认带 CTRLVOLUME / CTRLPAN / CTRLFREQUENCY 控制权限
- 若 `DSound.FStickyFocus` 追加 `DSBCAPS_STICKYFOCUS`；否则若 `DSound.FGlobalFocus` 追加 `DSBCAPS_GLOBALFOCUS`。**游戏默认两者都不加**（组件 `Options := []`，见 3.5），意味着窗口失焦时声音自动静音（`DSSCL_NORMAL` 标准行为）。
- `dwBufferBytes := Size`，`lpwfxFormat := @Format`
- `CreateBuffer` 失败抛 `EDirectSoundBufferError(SCannotMade)`
- `CreateBuffer`：先 `IDSBuffer := nil` 释放旧接口，成功创建后才挂上

**加载数据**

- `LoadFromFile`（`fmOpenRead`）→ `LoadFromStream`。
- `LoadFromStream`：new `TWave` → `Wave.LoadFromStream` → `LoadFromWave`。
- `LoadFromWave`→ `LoadFromMemory(Wave.Format^, Wave.Data, Wave.Size)`。
- `LoadFromMemory`：`SetSize` 建缓冲后 `Lock(0, Size, ...)`，把整块 PCM `Move` 进去（支持环绕双段 Data1/Data2），`finally UnLock`；Lock 失败清空接口并抛 `SCannotLock`。

**播放控制**

- `Play(Loop: Boolean)`：`Loop = True` → `IBuffer.Play(0, 0, DSBPLAY_LOOPING)`，否则标志 0。循环 BGM 即靠这个标志位。
- `Stop`→ `IBuffer.Stop`。
- `Playing` getter：`(Status and (DSBSTATUS_PLAYING or DSBSTATUS_LOOPING)) <> 0`。
- `Position` getter/setter（/）：只操作播放游标。
- `Volume`（/）、`Pan`（/）、`Frequency`（/）——全部直通 `IBuffer`，无本地缓存。取值范围为 DirectSound 标准 `DSBVOLUME_MIN..DSBVOLUME_MAX`（定义在）。**游戏代码从不设置这三个属性**——音量跟随系统默认。
- `Restore`：只恢复缓冲内存，**不重填数据**；数据重填由上层负责（游戏靠「下次重放」自然恢复）。

**Lock 单层限制**

`FLockAudioPtr1/2` 声明为 `array[0..0]`，`Lock` 内 `if FLockCount > High(FLockAudioPtr1) then Exit`——同一缓冲同时只允许一层 Lock，第二层直接返回 `False`。底层 `IBuffer.Lock(..., 0)` 不带 `DSBLOCK_ENTIREBUFFER`。`UnLock``FLockCount = 0` 时直接退出。

**其他**

- `SetIDSBuffer`：挂接口时自动 `GetCaps`+ 两次 `GetFormat`（先取尺寸，再取内容），本地缓存 `FFormat/FFormatSize/FCaps`，`FLockCount` 清零。
- `Assign`：源是 `TWave` 则 `LoadFromWave`；源是另一缓冲则 `DuplicateSoundBuffer`（`TWaveCollectionItem` 复音池机制，游戏不用）。

### 3.4 TSoundEngine — 游戏音效引擎

声明：私有 `FDSound`/`FEffectList`/`FEnabled`/`FTimer`，公开 `Clear`/`EffectFile`/`EffectStream`/`EffectWave`，属性 `EffectCount`/`Effects[]`/`Enabled`。

**构造**

- `FDSound := ADSound`——只持有引用**不拥有**，设备生命周期由 `TCustomDXSound` 管。
- `FEnabled := True`。
- `FEffectList := TList.Create`——活动缓冲列表。
- `FTimer := TTimer.Create(nil)`，`Interval := 500`，`OnTimer := TimerEvent`。`TTimer` 默认 `Enabled = True`，引擎一建立就开始 500ms 轮询回收。

**EffectFile 完整语义**

函数接收文件名以及 `Loop`、`Wait` 两个布尔参数。

- 每次调用 `TFileStream.Create(Filename, fmOpenRead)`→ `EffectStream`→ finally 关流。**无任何缓存：每次都读盘**。
- `EffectStream`：new `TWave` → `Wave.LoadFromStream`（整文件进内存，见第四章）→ `EffectWave`。
- `EffectWave(Wave; Loop, Wait)`是真正的分支点：
 - `if not FEnabled then Exit`——引擎级静音开关。
 - **Wait = True（同步分支）**：建临时缓冲 → `LoadFromWave` → `Play(False)` → `while Buffer.Playing do Sleep(1)` 阻塞直到播完 → finally 释放。不进 `FEffectList`。**游戏从不使用这个分支**（SoundUtil 全部传 `Wait = FALSE`）。
 - **Wait = False（异步分支，游戏路径）**：new `TDirectSoundBuffer`→ `LoadFromWave`→ `Play(Loop)`→ 成功后 `FEffectList.Add(Buffer)`。异常时 `Buffer.Free; raise`，由 SoundUtil 空 `except` 吞掉。

**重复播放时旧缓冲如何处理：不处理，直接叠加。** 每次 `EffectFile` 都创建全新缓冲，旧缓冲若仍在播放则继续播。没有「同名停旧」逻辑，没有复音上限。回收靠 `TimerEvent`：每 500ms 倒序遍历 `FEffectList`，`not Playing` 的 `Free` + `Delete`——播完的短音效最多滞留 500ms。密集调用（连续攻击音效）会使缓冲数瞬时膨胀，仅受 DirectSound 驱动本身限制。对比：DelphiX 自带的 `TWaveCollectionItem` 有 `MaxPlayingCount` 复音池（达上限轮转复用最老缓冲），游戏没有采用。

**Clear**：倒序 `Effects[i].Free` 后 `FEffectList.Clear`。Free 缓冲即停止发声，所以 `Clear` = **立即掐断所有音效与循环 WAV BGM**（`SilenceSound` 的实现基础）。析构 `Destroy` 先 `Clear` 再释放 Timer/列表。

**SetEnabled**：无论开/关都先 Clear 全部缓冲，然后 `FEnabled := Value; FTimer.Enabled := Value`。关引擎 = 静音 + 停止回收轮询。游戏不直接操作 `Enabled`（静音走 `g_boSound` 守卫）。

### 3.5 TCustomDXSound / TDXSound — 组件层

**默认值**：`FAutoInitialize := True`，`Options := []`（即无 `soGlobalFocus`/`soStickyFocus`/`soExclusive`）。

**Initialize** 流程：

1. 先 `Finalize`。
2. 沿 `Owner` 链向上找 `TCustomForm`，找不到抛 `EDXSoundError(SNoForm)`。
3. `NotifyEventList(dsntInitializing)` + `DoInitializing`。
4. `FDSound := TDXSoundDirectSound.Create(Driver)`，回接 `FDXSound := Self`。
5. `FDSound.FGlobalFocus := soGlobalFocus in FNowOptions`。
6. 创建主缓冲 `FPrimary`——描述符 `dwFlags = DSBCAPS_PRIMARYBUFFER`，失败抛 `EDXSoundError(SCannotMade, SDirectSoundPrimaryBuffer)`。
7. `SetForm(TCustomForm(Component))`——协作级在此设置。
8. 任何异常 → `Finalize; raise`。
9. 成功后 `dsntInitialize` 通知 + `DoInitialize`，最后 `Restore`。

**协作级（SetForm）**

- 先对窗体子类化 `TControlSubClass.Create(FForm, FormWndProc)`，`WM_CREATE` 时重建挂钩。
- 级别：`soExclusive in FNowOptions` → `DSSCL_EXCLUSIVE`，否则 **`DSSCL_NORMAL`**（游戏走此分支）。
- `FDSound.ISound.SetCooperativeLevel(FForm.Handle, Level)`，结果存入 `DXResult`（不抛异常）。

**SetOptions**：`InitOptions = [soExclusive]`——Exclusive 只能在初始化前设定，运行期改 Options 时 `NowOptions` 保留已生效的 Exclusive；`GlobalFocus`/`StickyFocus` 运行期可改，写入 `FDSound.FGlobalFocus/FStickyFocus`，影响**之后**新建的缓冲。

**Loaded 的异常吞噬**：`AutoInitialize` 且非设计期时自动 `Initialize`，但 `on E: EDirectSoundError do ;` **静默吞掉**，其他异常重抛。这是「无声卡机器上游戏照常启动」的第一道机制（第二道是主窗体的 `Initialized` 检查）。

**Finalize**：释放子类化→ `DoFinalize`→ `dsntFinalize`→ 释放 `FPrimary` 与 `FDSound`。

### 3.6 未使用的 DelphiX 流式/波表设施（备查）

- **TAudioStream**：环形缓冲大小 `FBufferLength(ms) * nAvgBytesPerSec div 1000`，默认 `FBufferLength := 1000`ms；缓冲标志比音效引擎多 `DSBCAPS_GETCURRENTPOSITION2`；后台线程 `TAudioStreamNotify``WaitForSingleObject` 轮询，`FSleepTime := Min(BufferLength div 4, 1000 div 20)`（≤50ms），醒来 `Synchronize(Update)` 回主线程填缓冲；尾部静音填充 8bit 用 `$80`、16bit 用 `0`。
- **TWaveCollectionItem**：`MaxPlayingCount` 复音池，达上限 `FBufferList.Move(0, Count-1)` 轮转最老缓冲。

这两套设施是流式 BGM / 复音上限的设计参考，但 Delphi 原版并未使用。
Go 已自行实现：`cmd/client/sound.go` 用 gopxl/beep 做解码缓存 + `maxPolyphony=32` 复音上限，
sfx/music 双 mixer 分离（sound.go）。

### 3.7 异常路径总表

| 场景 | 行为 |
| ------ | ------ |
| `DirectSoundCreate` 失败 | 抛 `EDirectSoundError` |
| 组件 AutoInitialize 时上述异常 | **静默吞噬** |
| `Initialize` 失败 | `Finalize` 后重抛 |
| 找不到宿主 Form | 抛 `EDXSoundError(SNoForm)` |
| 主缓冲创建失败 | 抛 `EDXSoundError` |
| 设备 nil 时使用 `ISound` | 抛 `EDirectSoundError(SNotMade)` |
| 缓冲 nil 时使用 `IBuffer` | 抛 `EDirectSoundBufferError(SNotMade)` |
| 次级缓冲创建失败 | 抛 `EDirectSoundBufferError(SCannotMade)` |
| Lock 失败（LoadFromMemory） | 抛 `EDirectSoundBufferError(SCannotLock)` |
| `DSERR_BUFFERLOST` | 自动 `DoRestoreBuffer` → 组件 `Restore` |
| 游戏层 PlaySound/PlayBGM/PlayMp3 | 外层 `try/except` 空块吞噬 |

### 3.8 关键常量

| 常量/值 | 说明 |
| --------- | ------ |
| 回收定时器间隔 **500ms** | `TSoundEngine` 缓冲回收轮询 |
| Wait 模式轮询 `Sleep(1)` | 同步分支（游戏未用） |
| `DSBCAPS_PRIMARYBUFFER` | 主缓冲标志 |
| `DSBCAPS_CTRLDEFAULT` | 次级缓冲默认标志 |
| `DSSCL_NORMAL` | 协作级（Options 无 Exclusive） |
| 捕获格式枚举表（未用） | 采样率 `{8000,11025,22050,33075,44100,48000,96000}`、位深 `{8,16,24,32}`、声道 `{1,2}` |

---

## 四、WAV 加载

726 行。核心是 `TWave`——整文件 PCM 内存容器；配套 `TWaveStream` 做 RIFF 解析。

### 4.1 类清单

| 名称 | 职责 | 游戏使用 |
| ------ | ------ | ---------- |
| `EWaveError` | 通用异常 | ✓ |
| `TWave` | PCM 内存容器（`TPersistent`，可 DFM 序列化） | ✓ |
| `TCustomDXWave` / `TDXWave` | 包装组件 | ✗ |
| `EWaveStreamError` | 流解析异常 | ✓ |
| `TCustomWaveStream` | 抽象波流（`TStream` 派生） | ✓（内部） |
| `TCustomWaveStream2` | 自带格式内存的波流基类 | ✓（内部） |
| `TWaveObjectStream` | 以 `TWave` 对象为后端的流适配器 | ✓（内部） |
| `TWaveStream` | RIFF 解析/写入器（读写任意 `TStream`） | ✓ |
| `TWaveFileStream` | 文件版（`TFileStream` 包装） | ✗ |
| `MakePCMWaveFormatEx` | 构造 PCM 格式头 | ✗ |

### 4.2 TWave — 全量内存加载

- **LoadFromFile**：`TFileStream.Create(FileName, fmOpenRead or fmShareDenyWrite)`→ `LoadFromStream`。
- **LoadFromStream**：先 `Clear`；建 `TWaveStream` 并 `Open(False)`（读模式）；拷格式（`FormatSize` + `Move`）；`Size := WaveStream.Size` 分配 `FData` 后 `ReadBuffer(FData^, Size)`——**整段 PCM 一次读入堆内存**。
- **内存分配粒度**：`WavePoolSize = 8096`，`SetSize` 按池对齐 `ReAllocMem`（`(Value + WavePoolSize - 1) div WavePoolSize`）。
- **Clear**：`FreeMem(FData, 0)` / `FreeMem(FFormat, 0)` 后清零。
- **Assign**：源为 nil 则 Clear；为 `TWave` 则深拷 Data/Format。
- **DFM 序列化**：`DefineProperties` 注册二进制属性 `'WAVE'`——游戏不使用。

### 4.3 TWaveStream — RIFF 解析

**OpenReadMode**

- FourCC 常量手写为小端整数：`ID_RIFF` / `ID_WAVE` / `ID_FMT` / `ID_FACT` / `ID_DATA`，形如 `Ord('R') + Ord('I')*$100 + ...`。
- 文件头 `TWaveFileHeader = packed record FType, Size, RType`（12 字节）；块头 `TWaveChunkHeader = packed record CType, Size`（8 字节）。
- 校验：`FType <> ID_RIFF or RType <> ID_WAVE` → 抛 `EWaveStreamError(SInvalidWave)`。
- 块遍历循环：
 - `ID_FMT`：`FormatSize := WC.Size` 后原样 `ReadBuffer`——fmt 块按原始字节数照抄，**解析层不限 PCM**，理论可携带任何 `wFormatTag`。
 - `ID_DATA`：只记录 `FSize` 与 `FDataPosition` 然后 `Seek` 跳过——数据延迟到 `TWave.LoadFromStream` 的 `ReadBuffer` 阶段读取（`ReadWave` 定位 `FDataPosition + Position` 后从底层流读）。
 - **未知块按 `WC.Size` 跳过**——LIST/INFO 等元数据块无害。
 - 循环终止于全零块（`while WC.CType <> 0`，每轮末 `FillChar(WC, 0)` 后读下一块）。
- 已打开再 `Open` 抛 `SStreamOpend`。

### 4.4 格式与写路径

- 配套工具 `MakePCMWaveFormatEx`只产生 `WAVE_FORMAT_PCM`，`nBlockAlign := nChannels * (wBitsPerSample div 8)`，`nAvgBytesPerSec := nBlockAlign * nSamplesPerSec`，`cbSize := 0`——8/16bit、任意声道/采样率均可表达。实际游戏中 `sound.lst` 指向的 WAV 均为标准 PCM。
- 写路径 `OpenWriteMode`/ `CloseWriteMode`回填 RIFF/data 头——游戏不使用。

---

## 五、MP3 播放（+）

### 5.1 TMPEG — DirectShow FilterGraph 封装

 仅 114 行。`TMPEG` 基于 **DirectShow（COM Filter Graph）**，非 MCI、非 ActiveX 控件。

**字段**

| 字段 | 说明 |
| ------ | ------ |
| `g_pGraphBuilder: IGraphBuilder` | 图构建器 |
| `g_pMediaControl: IMediaControl` | 运行控制（注释「运行控制」） |
| `g_pMediaSeeking: IMediaSeeking` | 定位（取得但从未使用） |
| `g_pAudioControl: IBasicAudio` | 音量/平衡（取得但从未调用） |
| `g_pVideoWindow: IVideoWindow` | 视频宿主窗口（游戏传 nil，纯音频） |
| `boInit` / `boPlay` | 初始化/播放状态标志 |
| `MovieWindow: TWinControl` | 视频宿主控件（游戏为 nil） |

**Create — 惰性初始化**

只置字段、五个接口全部 nil，`Init` 调用被注释（`//boInit:=Init;`），`boInit := False`。构造不碰 COM。

**Init — 建图（私有）**

1. `CoInitialize(nil)`
2. `CoCreateInstance(CLSID_FilterGraph, nil, CLSCTX_INPROC, IID_IGraphBuilder, g_pGraphBuilder)`——quartz.dll 的 FilterGraph 对象
3. 连续 `QueryInterface` 取 `IMediaControl`/ `IMediaSeeking`/ `IBasicAudio`/ `IVideoWindow`
4. 任一步 `failed` 短路返回 `False`——**已创建的接口不回滚**（Init 失败路径有小泄漏）；成功 `Result := true`

**Play — 每次重建图**

- **每次 Play 都重新 `Init`**（`boInit := Init`）——每次播放新建 COM 图；Play 前不自清理，依赖调用方先 `Stop`（`SoundUtil.PlayMp3` 正是这样做的，见 6.3）。
- 文件名 ANSI → 宽字符：`MultiByteToWideChar(CP_ACP, 0, ...)`。
- `g_pGraphBuilder.RenderFile(@wfile, nil)`——**由 DirectShow 按扩展名自动挑选源/解码/渲染滤镜**（对 `.mp3` 即 MPEG 音频解码器 + DirectSound 渲染器），失败 `exit`。
- 仅当 `MovieWindow <> nil` 才挂视频窗口：`put_Owner(Handle)`、`put_windowstyle(WS_CHILD or WS_Clipsiblings)`、`SetWindowposition(0, 0, W, H)`。游戏传入 `TMPEG.Create(nil)`，**纯音频模式**。
- 音量设置被注释： `//g_pAudioControl.put_Volume(VOLUME_FULL);`——**音量不可调**，随系统默认。
- `g_pMediaControl.run`后立即返回——**异步播放**（DirectShow 在自有线程推流）。
- **Bug**：`Result := False`后成功路径从未置 True（只设 `boPlay`），函数永远返回 `False`。调用方（`SoundUtil.PlayMp3`）不检查返回值，无实际影响。
- **无循环**：没有 `IMediaEvent` / `EC_COMPLETE` 处理，播完即停。地图 MP3 BGM 因此只播一遍——切图时由新的 `PlayMapMusic` 再触发。

**Pause**：`g_pMediaControl.Pause` **无 Assigned 检查**——未初始化调用会访问违例。游戏从未调用 `Pause`。

**Stop**：`boInit` 为 `False` 直接退出；否则 `g_pMediaControl.Stop` + `Close`。

**Close**：再 Stop 一次，五个接口逐个置 nil（COM 引用计数归零即拆图），**无条件** `CoUninitialize`，`boInit := False`。`CoInitialize`/`CoUninitialize` 的配对依赖「Play 过才 Stop」的调用习惯（`Create` 不做 `CoInitialize`）。

**Destroy** → `Close`。但游戏的 `MP3` 对象从不 Free，析构路径实际不走。

### 5.2 DirectShow SDK 头

5906 行的纯接口翻译单元，源自 Hiroyuki Hori 的 DirectX 头移植（对应 DirectX Media SDK 5.1 的 strmif.h 等），文件头注释为 `" DirectShow (DirectX Media SDK 5.1)"`。`uses Windows, ActiveX, DirectX, MMSystem`。**无任何业务逻辑**，图构建全在 `TMPEG` 的 `RenderFile` 一行里完成。

DirectShow SDK 接口引用的条目：

| 条目 | 说明 |
| ------ | ------ |
| `IID_IMediaSeeking` | 接口 GUID |
| `IID_IGraphBuilder` | 接口 GUID |
| `IMediaSeeking` | 定位接口 |
| `IGraphBuilder` | 通过 `RenderFile` 建图 |
| `IMediaControl` | `Run`/`Pause`/`Stop` 控制播放 |
| `IBasicAudio` | `put_Volume`、`put_Balance` |
| `IVideoWindow` | `put_Owner`、`SetWindowPosition` |
| `CLSID_FilterGraph` | FilterGraph 对象 GUID |

Go 侧 MP3 播放已用 gopxl/beep 的 mp3 解码器实现（`cmd/client/sound.go`），未走 DirectShow COM。保留的语义：异步、不可循环、与 WAV 通道停止逻辑分离。

---

## 六、门面层

325 行。游戏逻辑层与两条音频通道之间的唯一接口。

### 6.1 函数清单

| 名称 | 职责 |
| ------ | ------ |
| `CurVolume` (var) | **死变量**：全客户端无读写点 |
| `SoundInfo` (record) | **死类型**：`Idx` + `Name`，无引用 |
| `LoadSoundList` | 音效索引表加载（稀疏索引） |
| `LoadBGMusicList` | 地图 BGM 映射表加载（**已废弃**，见 6.3） |
| `PlaySound` | 按索引播一次性音效 |
| `PlayMapMusic` | 按地图编号播 `.\Music\<n>.mp3` |
| `PlayBGM` | 循环播 WAV（登录/选角/死亡 BGM） |
| `PlayMp3` | TMPEG 播放/停止门面 |
| `SilenceSound` | `g_Sound.Clear` 全停（停不掉 MP3） |
| `ItemClickSound` | 按物品 StdMode 播点击音 |
| `ItemUseSound` | 按 StdMode 播使用音 |

依赖：interface uses `DXDraws, DirectX, DXClass, Grobal2, ExtCtrls, HUtil32, EdCode, Actor, DXSounds`；implementation uses `ClMain, MShare`（取 `g_Sound`/`MP3`/`g_SoundList` 等全局量）。

### 6.2 LoadSoundList — 索引表文件格式

文件 `.\wav\sound.lst`（由程序启动时传入），行格式 `索引: 相对路径`：

```
; 注释行（行首）
1: wav\walk-ground-l.wav
2: wav\walk-ground-r.wav
50: wav\hit-short.wav
```

解析规则：

- 文件不存在整体跳过（`FileExists` 门控）——缺文件不报错。
- 空行跳过；**注释符 `;`**：行首为 `;` 则 `continue`。
- **分隔符**：`GetValidStr3(str, data, [':', ' ', #9])`——冒号、空格、Tab 均可分隔；第一个 token 作索引号，剩余部分为文件名。`Str_ToInt(data, 0)` 非法数字回退 0。
- **稀疏索引处理**：仅当 `n > idx`（idx 为已见最大索引）才接受；先循环补空串 `for k := 0 to n - g_SoundList.Count - 1 do g_SoundList.Add('')`，再 `Add(str)` 使文件名恰好落在下标 n，`idx := n`。
- **隐含约束：索引必须严格递增出现**，乱序或重复索引的行被静默丢弃（`n > idx` 不成立）。缺口用 `''` 占位，`PlaySound` 会跳过空位。

### 6.3 六个播放函数的精确行为

**PlaySound(idx)— 一次性音效**

五重门控后播放：

1. `(g_Sound <> nil) and g_boSound`
2. `(idx >= 0) and (idx < g_SoundList.Count)`
3. `g_SoundList[idx] <> ''`（稀疏空位跳过）
4. `FileExists(g_SoundList[idx])`（缺文件跳过）
5. `g_Sound.EffectFile(name, FALSE, FALSE)`= 非循环、异步

外层 `try/except` 空块吞异常。

**PlayBGM(wavname)— WAV 循环背景乐**

- `Result := nil` 恒返回 nil（注释 `//Jacky`）——签名虽返回 `TDirectSoundBuffer` 但从不赋值，**接口退化残留**。
- `g_boBGSound` 门控。
- **先 `SilenceSound`**——停掉一切现有音效/音乐，再 `g_Sound.EffectFile(wavname, TRUE, FALSE)`（`Loop = TRUE`）。
- 实现含义：BGM 是一个**常驻内存的循环次级缓冲**（整个 WAV 解码驻留），不是流式；切 BGM 时靠 `Clear` 打断上一首。全库仅 3 个调用点：登录场景（`bmg_intro`）、选角场景（`bmg_select`）、玩家死亡（`bmg_gameover`）。

**PlayMp3(wavname, boFlag)— MP3 门面**

- `MP3 = nil`（初始化失败时）则全函数无效。
- `boFlag = False` → `MP3.Stop` 后退出——**停止语义复用同一入口**。
- `g_boBGSound` 门控；空文件名/缺文件跳过。
- 播放前先 `MP3.Stop` 再 `MP3.Play(wavname)`——补偿 `TMPEG.Play` 不自清理（见 5.1）。异常吞掉。

**PlayMapMusic(boFlag)— 地图音乐**

- `g_nMapMusic < 0` 或 `not boFlag` → `PlayMp3('', False)` 停止后退出。
- 否则拼 `sFileName := '.\Music\' + IntToStr(g_nMapMusic) + '.mp3'`→ `PlayMp3(sFileName, boFlag)`。
- `g_nMapMusic` 来自网络消息（见 9.1）。
- 函数内两段被注释的旧逻辑：早期按 `BGMusicList` 随机/按图名匹配——**已被编号方案取代**。

**LoadBGMusicList— 事实上废弃**

- 格式为 `mapName: fileName`（两 token），`New(pFileName)` 堆指针存入 `BGMusicList.AddObject(sMapName, TObject(pFileName))`——这些 `^String` 从不 `Dispose`（**泄漏**）。
- 废弃证据：① `PlayMapMusic` 中对 `BGMusicList` 的引用全被注释；② 启动代码把**同一个文件 `.\wav\sound.lst`** 喂给 `LoadBGMusicList`，其数字索引行会被解析成 `mapName = '1'` 之类的垃圾项。

**SilenceSound**

`g_Sound.Clear`——释放 `FEffectList` 全部缓冲 = 所有音效与 WAV BGM 立停；**不影响 MP3**（MP3 走 DirectShow 独立通道）。调用点：登录场景关闭、选角场景关闭、游戏场景关闭。

**双通道停止语义（Go 重制已保留的边界）**：`CloseScene` 的 `SilenceSound` 只停 DirectSound 通道；地图 MP3 的停止靠切图时 `PlayMapMusic(True)` 内部先 `Stop` 再 `Play`，或 `g_nMapMusic < 0` 时显式 `PlayMp3('', False)`。Go 以独立的 sfxMixer/musicMixer 维持同样的双通道分离（sound.go）。

### 6.4 ItemClickSound / ItemUseSound — 物品音效映射

**ItemClickSound(std: TStdItem)**，按 `std.StdMode` 分支：

| StdMode | 音效 |
| --------- | ------ |
| 0, 31 | `s_click_drug`（108） |
| 5, 6 | `s_click_weapon`（111） |
| 10, 11 | `s_click_armor`（112） |
| 22, 23 | `s_click_ring`（113） |
| 24, 26 | 按物品名分流（见下） |
| 19, 20, 21 | `s_click_necklace`（115） |
| 15 | `s_click_helmet`（116） |
| 其余 | `s_itmclick`（118） |

**StdMode 24/26 分支**（GBK 注释经 `Get-Content -Encoding Default` 还原）：

按物品名子串分类：物品名包含「手镯」或「手套」时播放护腕/手套类音（117），否则播放手镯类音（114）。

即物品名含**「手镯」或「手套」**→ 护腕/手套类音（117），否则 → 手镯类音（114）。典型的「按中文名子串分类」实现，与 GBK 编码和物品命名强耦合。

**ItemUseSound(stdmode)**：`0 → s_click_drug`（108）；`1, 2 → s_eat_drug`（107，吃药声）；其余无声。调用点：`EatItem`（吃背包物品）、`EatItem`（吃手持物品 `g_EatingItem`）。

### 6.5 死代码一览

| 条目 | 状态 |
| ------ | ------ |
| `CurVolume` | 全库无读写点 |
| `SoundInfo` record | 全库无引用 |
| `bmg_field = 'wav\Field2.wav'` | 定义但全库无调用点 |
| `s_intro_theme = 102` | 无调用点，且与 `s_main_theme = 102`同值冲突 |
| `LoadBGMusicList` | 废弃但仍被调用（见 6.3） |
| `OpenSoundOption` | 与 `DOptionClick` 逻辑重复，无调用方 |

---

## 七、音效索引常量全表

### 7.1 BGM 路径常量

| 常量 | 值 | 用途 |
| ------ | ----- | ------ |
| `bmg_intro` | `wav\log-in-long2.wav` | 登录场景 BGM |
| `bmg_select` | `wav\sellect-loop2.wav`（原文拼写如此） | 选角场景 BGM |
| `bmg_field` | `wav\Field2.wav` | **无调用点**（死常量） |
| `bmg_gameover` | `wav\game over2.wav`（路径含空格） | 玩家死亡 BGM |

### 7.2 音效索引常量

**脚步声 1-32**（8 种地表 × 走/跑 × 左/右脚）：

| 地表 | 走左/走右 | 跑左/跑右 |
| ------ | ----------- | ----------- |
| ground（土） | 1 / 2 | 3 / 4 |
| stone（石） | 5 / 6 | 7 / 8 |
| lawn（草） | 9 / 10 | 11 / 12 |
| rough（粗糙） | 13 / 14 | 15 / 16 |
| wood（木） | 17 / 18 | 19 / 20 |
| cave（洞） | 21 / 22 | 23 / 24 |
| room（房） | 25 / 26 | 27 / 28 |
| water（水） | 29 / 30 | 31 / 32 |

常量布局刻意成对/成组：`+1` = 右脚，`+2` = 跑（同侧），`SetSound` 只赋「走左」基值，运行时推导其余三态（见 9.2）。

**击打声 50-57（`s_hit_*`）**：short 50、wooden 51、sword 52、do 53、axe 54、club 55、long 56、fist 57。

**受击武器声 60-65（`s_struck_*`）**：short 60、wooden 61、sword 62、do 63、axe 64、club 65。

**受击肉体声 70-73（`s_struck_body_*`）**：sword 70、axe 71、longstick 72、fist 73。

**受击护甲声 80-83（`s_struck_armor_*`）**：sword 80、axe 81、longstick 82、fist 83。

**石矿声**：`s_strike_stone` 91、`s_drop_stonepiece` 92（调用点已注释）。

**系统/UI 声 100-110**：

| 常量 | 值 | 说明 |
| ------ | ----- | ------ |
| `s_rock_door_open` | 100 | 登录石门 |
| `s_meltstone` | 101 | 选角解冻 |
| `s_intro_theme` | 102 | **死常量，与下冲突** |
| `s_main_theme` | 102 | 游戏主题曲（定时器已停用，见 9.1） |
| `s_norm_button_click` | 103 | 普通按钮 |
| `s_rock_button_click` | 104 | 石质按钮 |
| `s_glass_button_click` | 105 | 玻璃按钮 |
| `s_money` | 106 | 金币变化 |
| `s_eat_drug` | 107 | 吃药 |
| `s_click_drug` | 108 | 点击药品 |
| `s_spacemove_out` | 109 | 瞬移离场 |
| `s_spacemove_in` | 110 | 瞬移入场 |

**物品点击声 111-118**：weapon 111、armor 112、ring 113、armring 114、necklace 115、helmet 116、grobes 117、itmclick 118。

**特殊攻击声 130-137**：`s_yedo_man` 130、`s_yedo_woman` 131（攻杀配音）、`s_longhit` 132（攻杀剑术）、`s_widehit` 133（半月）、`s_rush_l`/`s_rush_r` 134/135、`s_firehit_ready` 136、`s_firehit` 137（烈火/逐日/双龙）。

**人声 138-145**：`s_man_struck` 138、`s_wom_struck` 139、`s_man_die` 144、`s_wom_die` 145（140-143 未定义）。

### 7.3 游戏代码硬编码索引（无常量定义）

| 索引 | 对应事件 |
| ------ | ---------- |
| 48 | SM_716 人形特效 nType=3 |
| 146-152 | NPC（appearance=52）出土，`Random(7) + 146` 随机 |
| 2276 | TBanyaGuardMon race=72 mt13 魔法 |
| 2396 | TBanyaGuardMon race=78 mt13（目标=自身） |
| 8201 | TFireDragon 出场/启动 |
| 8202 | TFireDragon 近战 |
| 8203 | TFireDragon 远程火球 |
| 8206 | TFireDragon 攻击特效 |
| 8207 | SM_716 nType=6（NewMagic 73 mtThunder） |
| 8208 | 火龙吐息类特效创建（bt80=1） |
| 8222 | TDragonStatue 龙柱雷电 |
| 8226 | SM_716 nType=7（NewMagic 74 mtThunder） |
| 8301 | SM_716 nType=4（NewMagic 70 mtThunder） |
| 8302 | SM_716 nType=5（NewMagic 71+72 mtThunder） |
| 10012 | TBanyaGuardMon race=71 mtFly 魔法 |
| 10112 | TBanyaGuardMon race=70/81 mtThunder 魔法 |
| `10000 + Serial*10 + {0,1,2}` | 魔法起始/飞行/爆炸声（按 MagicSerial，见 9.3） |
| `200 + Appearance*10 + {0..6}` | 怪物出现/普通/攻击/武器/惨叫/死亡/死亡2（见 9.3） |

这些索引全部指向 `sound.lst` 中的条目——索引表是稀疏的，缺口处 `PlaySound` 静默跳过，因此缺失资源不会报错。

---

## 八、配置与开关

### 8.1 开关变量与持久化

`g_boSound` / `g_boBGSound` 默认均为 `True`，且**均不持久化**：

- `FormCreate` 读取的 `Lmir.ini`只含 `FullScreen`（`ReadBool('Setup','FullScreen')`）、字体、服务器地址等键，**无任何声音键**。
- 全库无声音开关的 `GetBoolean` / `WriteBool` 调用——两个开关仅运行期生效，重启回到默认 `True`。

守卫位置：

| 开关 | 守卫 |
| ------ | ------ |
| `g_boSound` | `PlaySound` 内 `if (g_Sound <> nil) and g_boSound` |
| `g_boBGSound` | `PlayBGM` 内 `if not g_boBGSound then exit` |
| `g_boBGSound` | `PlayMp3` 内 `if not g_boBGSound then exit` |

### 8.2 切换入口

**g_boSound 的唯一实际切换入口是 `TFrmDlg.DOptionClick`**：

切换逻辑：把音效开关取反；开启时在聊天栏提示「[音乐打开]」，关闭时提示「[音乐关闭]」。

两个触发路径：

| 路径 | 说明 |
| ------ | ------ |
| 底栏选项按钮 | `DMyStateClick` 分发：`if Sender = DOption then DOptionClick` |
| F12 快捷键 | `Ctrl+Alt+F12` 打开调试对话框；否则 `FrmDlg.DOptionClick` |

另有：关闭选项面板时若 `DConfigDlg.Visible` 也调 `DOptionClick`。

**g_boBGSound 除默认赋值与两处读取外，全库无任何写入点**——背景音乐开关恒为 `True`，没有 UI 可关闭它。注意 `DOptionClick` 的聊天提示文字是「音乐打开/关闭」，实际控制的却是音效开关 `g_boSound`。

### 8.3 配置对话框与声音无关（考证）

`TfrmDlgConfig`是通过 `Ctrl+Alt+F12` 打开的开发期调试对话框，只含窗口位置 SpinEdit、`CheckBoxDrawTileMap`（`/`）、`CheckBoxDrawDropItem`（`/`）、测试坐标、SpellTime/HitTime 等渲染调试项；`Open`与 `FormCreate`均不涉及 `g_boSound` / `g_boBGSound`。声音选项 UI 实际在游戏内底栏的 `DOption` 按钮上。

---

## 九、触发点全景

### 9.1 场景 BGM 与场景音效

| 场景/事件 | 行为 |
| ----------- | ------ |
| Logo 场景 | `OpenScene`/`CloseScene`/`PlayScene` 均为空过程——首屏静音 |
| 登录场景开 | `TLoginScene.OpenScene`末尾：`PlayBGM(bmg_intro)` |
| 登录场景关 | `CloseScene`：`SilenceSound` |
| 登录成功石门 | `OpenLoginDoor`：`m_boNowOpening := TRUE` 后 `PlaySound(s_rock_door_open)` |
| 选角场景开 | `OpenScene`：`SoundTimer.Enabled := TRUE; Interval := 1`——1ms 延迟一次性触发 |
| 选角 BGM | `SoundOnTimer`：`PlayBGM(bmg_select)` 后立即禁用定时器（38 秒循环方案被注释） |
| 选角场景关 | `CloseScene`：`SilenceSound` |
| 选角色槽 1/2 | 选中有效角色解冻动画：`PlaySound(s_meltstone)` |
| 玩家死亡 BGM | `RunSound` 的 `SM_NOWDEATH` 分支：先 `PlaySound(m_nDieSound)`，再 `if Self = g_MySelf then PlayBGM(bmg_gameover)`（注释显示原条件为 `m_btRace = RC_USERHUMAN`，已改为只判本机玩家） |
| 地图音乐 | `SM_MAPDESCRIPTION`（= 54，注释「地图描述,地图音乐」）→ `ClientGetMapDescription`：`g_nMapMusic := Msg.Recog` → `PlayMapMusic(True)` |
| 游戏场景关 | `CloseScene`：`SilenceSound`（有效；停不掉 MP3） |
| 主题曲定时器 | `SoundOnTimer`：`PlaySound(s_main_theme)` 并设 `Interval := 46*1000`——**死逻辑**：`OpenScene` 中的启用代码两行均被注释（`//MainSoundTimer.Interval := 1000; //MainSoundTimer.Enabled := TRUE;`），`CloseScene` 的停用同样被注释。46 秒循环主题曲运行时永不触发，游戏内 BGM 完全依赖 MP3 通道 |

全库 `PlayBGM` 调用点仅 3 处（登录场景、选角场景、玩家死亡分支）。

**场景 BGM 切换时序**：登录场景 `OpenScene` 播 `bmg_intro` 循环 WAV → 登录成功石门音效 → `CloseScene` `SilenceSound` 全停 → 选角场景 1ms 定时器播 `bmg_select` → 进入游戏 `CloseScene` 再停 → 服务端下发 `SM_MAPDESCRIPTION` 触发 `.\Music\<n>.mp3` → 玩家死亡叠播 `bmg_gameover`（`PlayBGM` 内部先 `SilenceSound`，会打断一切音效但停不掉 MP3）。

### 9.2 脚步声 — SetSound 地表映射

脚步声不在 PlayScn 层计算，而在 `TActor.SetSound`中按地图格数据动态赋值。

**触发条件**：`m_btRace = 0`（人形）且 `self = g_MySelf`（仅本机玩家有脚步声）且当前动作为 `SM_WALK` / `SM_BACKSTEP` / `SM_RUN` / `SM_HORSERUN` / `SM_RUSH` / `SM_RUSHKUNG` 之一。

**坐标取样**：

坐标取样：将本机玩家坐标减去地图左上角偏移得到局部坐标，并对 2 向下取整对齐到地砖格；取该格的背景图索引（屏蔽最高位翻转标志）与贴图单元号，合成全局地砖索引 `单元号 * 10000 + 背景索引 - 1`。

**地表映射表（case bidx）**：

| bidx 区间 | 地表 | 赋值 |
| ----------- | ------ | ------ |
| 330..349, 450..454, 550..554, 750..754, 950..954, 1250..1254, 1400..1424, 1455..1474, 1500..1524, 1550..1574 | 草地 | `s_walk_lawn_l`（9） |
| 250..254, 1005..1009, 1050..1054, 1060..1064, 1450..1454, 1650..1654 | 草丛地面 | `s_walk_rough_l`（13） |
| 605..609, 650..654, 660..664, 2000..2049, 3025..3049, 2400..2424, 4625..4649, 4675..4678 | 石头 | `s_walk_stone_l`（5） |
| 1825..1924, 2150..2174, 3075..3099, 3325..3349, 3375..3399 | 洞穴 | `s_walk_cave_l`（21） |
| 3230, 3231, 3246, 3277 | 木头 | `s_walk_wood_l`（17） |
| 3780..3799 | 桥 | `s_walk_wood_l`（17） |
| 3825..4434 | 木地板特例 | `(bidx-3825) mod 25 = 0` → 木（17），否则土（1） |
| 2075..2099, 2125..2149 | 房间 | `s_walk_room_l`（25） |
| 1800..1824 | 水 | `s_walk_water_l`（29） |
| 其余 | 土 | `s_walk_ground_l`（1） |

**覆盖规则（case 之后依次执行，后写覆盖先写）**：

| 条件 | 覆盖为 |
| ------ | -------- |
| `bidx ∈ 825..1349` 且 `((bidx-825) div 25) mod 2 = 0` | 石头（5） |
| `bidx ∈ 1375..1799` 且 `((bidx-1375) div 25) mod 2 = 0` | 洞穴（21） |
| `bidx ∈ {1385, 1386, 1391, 1392}` | 木头（17） |

**中层图与前景图修正**：

- 中层图 `wMidImg and $7FFF - 1`：`0..115` → 土，`120..124` → 草。
- 前景图 `wFrImg and $7FFF - 1`：
 - `221..289, 583..658, 1183..1206, 7163..7295, 7404..7414` → 石头
 - `3125..3267, 3757..3948, 6030..6999` → 木头
 - `3316..3589` → 房间

**跑步偏移**：`SM_RUN` 或 `SM_HORSERUN` 时 `m_nFootStepSound := m_nFootStepSound + 2`（walk→run 常量偏移）。

**播放时机（帧驱动）**：走/跑动作期间按动画帧偏移发声：

播放时机：动画帧偏移为 1 时播放左脚声，为 4 时播放右脚声（基值加 1 即右脚）。

即 `SetSound` 只赋「左脚 walk」基值，`+1` 推导右脚、`+2` 推导跑步，四个变体共用一个字段。此播放点对所有 Actor 生效（不限 `g_MySelf`），但赋值仅限本机玩家，其他角色 `m_nFootStepSound` 保持 -1，`PlaySound(1)` 被范围检查拦下。

### 9.3 战斗声音 — SetSound 计算 + RunSound/RunActSound 播放

**声音字段声明**：

| 字段 | 注释含义 |
| ------ | ---------- |
| `m_nMagicStruckSound` | 被魔法打中的声音（服务端下发，1 以上生效） |
| `m_boRunSound` | 是否需要播放音效（一次性门控） |
| `m_nFootStepSound` | 脚步声（CM_WALK/CM_RUN） |
| `m_nStruckSound` | 被打声音（SM_STRUCK） |
| `m_nStruckWeaponSound` | 按攻击者武器分的被打声 |
| `m_nAppearSound` | 出场声（偏移 0） |
| `m_nNormalSound` | 平时声（偏移 1） |
| `m_nAttackSound` | 攻击声（偏移 2） |
| `m_nWeaponSound` | 武器声（偏移 3） |
| `m_nScreamSound` | 惨叫（偏移 4） |
| `m_nDieSound` | 死亡（偏移 5，SM_DEATHNOW） |
| `m_nDie2Sound` | 死亡 2（偏移 6） |
| `m_nMagicStartSound` | 魔法起始 |
| `m_nMagicFireSound` | 魔法飞行 |
| `m_nMagicExplosionSound` | 魔法爆炸 |

**构造默认值（`TActor.Create`）**：`Normal`/`FootStep`/`Attack`/`Weapon`/`StruckWeapon`/`Scream`/`Die`/`Die2` 全部 `-1`；唯独 `m_nStruckSound := s_struck_body_longstick`（默认受击声）。`THumActor.Create`与 `TNpcActor.Create`均不设置声音字段——人/怪差异不在构造期硬编码，而在 `SetSound` 运行期按 `m_btRace` 分支计算。

#### 人形分支（m_btRace = 0）

**惨叫/死亡按性别**：`m_btSex = 0`（男）→ `s_man_struck`（138）/ `s_man_die`（144）；否则（女）→ `s_wom_struck`（139）/ `s_wom_die`（145）。

**挥击声按武器**：动作为 `SM_THROW`/`SM_HIT`/`SM_HIT+1`/`SM_HIT+2`/`SM_POWERHIT`/`SM_LONGHIT`/`SM_WIDEHIT`/`SM_FIREHIT`/`SM_CRSHIT`/`SM_TWINHIT` 时，按 `m_btWeapon div 2`：

| `m_btWeapon div 2` | 赋值 |
| -------------------- | ------ |
| 6, 20 | `s_hit_short`（50） |
| 1 | `s_hit_wooden`（51） |
| 2, 13, 9, 5, 14, 22 | `s_hit_sword`（52） |
| 4, 17, 10, 15, 16, 23 | `s_hit_do`（53） |
| 3, 7, 11 | `s_hit_axe`（54） |
| 24 | `s_hit_club`（55） |
| 8, 12, 18, 21 | `s_hit_long`（56） |
| 其余 | `s_hit_fist`（57） |

**受击声按攻击者武器 + 自身护甲**：`SM_STRUCK` 时，若 `m_nMagicStruckSound >= 1`（服务端下发的魔法受击声）则跳过普通受击声；否则经 `PlayScene.FindActor(m_nHiterCode)` 找攻击者，`attackweapon := hiter.m_btWeapon div 2`，**仅当攻击者是人形**（`hiter.m_btRace = 0`）时按自身 `m_btDress div 2` 分支：

- `= 3`（穿护甲）：武器 6/1/2/4/5/9/10/13/14/15/16/17 → `s_struck_armor_sword`（80）；3/7/11 → `s_struck_armor_axe`（81）；8/12/18 → `s_struck_armor_longstick`（82）；其余 → `s_struck_armor_fist`（83）。
- 其余（肉体）：同武器分组 → `s_struck_body_*`（70-73）。

**受击武器声**：`SM_STRUCK` 且攻击者是人形时，`attackweapon := hiter.m_btWeapon div 2`后再 `case attackweapon div 2`（**双重 div**）：6/20→`s_struck_short`（60）、1→`s_struck_wooden`（61）、2/13/9/5/14/22→`s_struck_sword`（62）、4/17/10/15/16/23→`s_struck_do`（63）、3/7/11→`s_struck_axe`（64）、24→`s_struck_club`（65）、8/12/18/21→`s_struck_wooden`（原为 `s_struck_long` 已改，行内注释 `//long`）；**else 分支被注释**（`//else struckweaponsound := s_struck_fist;`），其他武器保持 -1 不发声。

**魔法三段声**：`m_boUseMagic` 且 `m_CurMagic.MagicSerial > 0` 时：

三段音效索引由 `10000 + MagicSerial * 10` 依次加 0（起始）、加 1（飞行）、加 2（爆炸）得到。

#### 怪物分支（m_btRace <> 0）

**受击声**：`SM_STRUCK` 时按攻击者武器 → `s_struck_body_*` 肉体声（怪物无护甲概念；分组与人形略有差异：3/11 → axe，无 7）。

**外观公式**：`m_btRace = 50`（NPC 类）跳过；否则按 `m_wAppearance`：

各音效索引以 `200 + m_wAppearance * 10` 为基值，依次加 0 出现、1 平时、2 攻击、3 武器、4 惨叫、5 死亡、6 死亡2。

即每种怪物外观占用 10 个连续音效索引（实际用 7 个），`sound.lst` 按此约定排布；缺口由 `PlaySound` 静默跳过。

#### 播放时机

**RunSound— 动作起始一次性**：置 `m_boRunSound := TRUE` 并调 `SetSound`后按动作分发：

| 动作 | 播放 |
| ------ | ------ |
| `SM_STRUCK` | `m_nStruckWeaponSound` + `m_nStruckSound` + `m_nScreamSound`（各 `>= 0` 门控） |
| `SM_NOWDEATH` | `m_nDieSound`；若 `Self = g_MySelf` 追加 `PlayBGM(bmg_gameover)` |
| `SM_THROW`/`SM_HIT`/`SM_FLYAXE`/`SM_LIGHTING`/`SM_DIGDOWN` | `m_nAttackSound`（`>= 0` 门控） |
| `SM_ALIVE`/`SM_DIGUP` | `m_nAppearSound` |
| `SM_SPELL` | `m_nMagicStartSound` |

**RunActSound(frame)— 帧驱动**：以 `m_boRunSound` 为门控，播放后立即清 `FALSE`（一次动作只发一轮声）。

人形（`m_btRace = 0`）：

| 动作 | 帧 | 播放 |
| ------ | ----- | ------ |
| `SM_THROW`/`SM_HIT`/`SM_HIT+1`/`SM_HIT+2` | frame = 2 | `m_nWeaponSound` |
| `SM_POWERHIT`（攻杀） | frame = 2 | `m_nWeaponSound` + 按性别 `s_yedo_man`/`s_yedo_woman` |
| `SM_LONGHIT`（攻杀剑术） | frame = 2 | `m_nWeaponSound` + `s_longhit`（132） |
| `SM_WIDEHIT`（半月） | frame = 2 | `m_nWeaponSound` + `s_widehit`（133） |
| `SM_FIREHIT`（烈火） | frame = 2 | `m_nWeaponSound` + `s_firehit`（137） |
| `SM_CRSHIT`（逐日，注释 Damian） | frame = 2 | `m_nWeaponSound` + `s_firehit` |
| `SM_TWINHIT`（双龙，注释 Damian） | frame = 2 | `m_nWeaponSound` + `s_firehit` |

怪物（`m_btRace <> 0` 且 ≠ 50）：

| 条件 | 播放 |
| ------ | ------ |
| `SM_WALK`/`SM_TURN`，frame = 1 且 `Random(8) = 1` | `m_nNormalSound`（1/8 概率平时声） |
| `SM_HIT`，frame = 3 且 `m_nAttackSound >= 0` | `m_nWeaponSound` |
| `m_wAppearance = 80`（石头怪类）`SM_NOWDEATH`，frame = 2 | `m_nDie2Sound` |

**魔法飞行/爆炸**：`TActor.Run` 中施法飞行帧播 `m_nMagicFireSound`、爆炸帧播 `m_nMagicExplosionSound`；`THumActor.Run` 有一组重复实现。爆炸声另由魔法特效回取施法者字段播放（见 9.4）。

### 9.4 怪物/魔法硬编码音效

**（特化怪物子类）**：

| 索引 | 上下文 |
| ------ | -------- |
| 10112 | `TBanyaGuardMon.Run``SM_LIGHTING` 帧偏移 4，`m_btRace = 70` 或 81，`NewMagic mtThunder` |
| 10012 | 同过程，`m_btRace = 71`，`NewMagic mtFly` |
| 2276 | 同过程，`m_btRace = 72`，`NewMagic mt13` |
| 2396 | 同过程，`m_btRace = 78`，`NewMagic mt13`（目标=自身） |
| 8222 | `TDragonStatue.Run``SM_LIGHTING` 且 frame = 4，`NewMagic 74 mtThunder` |
| 8206 | `TFireDragon.AttackEff`生成 `mtThunder` 后 |
| 8201 | `TFireDragon.Run``m_boRunSound` 为真时一次性出场声 |
| 8202 | `TFireDragon.Run` `SM_HIT` 时 `AttackEff` 后 |
| 8203 | `TFireDragon.Run` 动作 81/82/83 帧偏移 4，`NewMagic mtFly` |

**魔法特效**：

| 索引 | 上下文 |
| ------ | -------- |
| 8208 | `TMagicEff.Create` 的 `bt80 = 1`（火龙吐息类标志）；注意有两处相同的 `if id = 81`（第二个应为 id = 82，是 bug，导致 82 的起点坐标调整失效） |
| `TActor(MagOwner).m_nMagicExplosionSound` | `TMagicEff.Shift`飞行命中（`crash` 且 `TargetActor <> nil`）转固定爆炸帧时，回取施法者的爆炸声字段 |
| 同上 | `TBujaukGroundEffect.Run`到达目标距离阈值转固定效果时 |

`m_nMagicExplosionSound` 由施法者 `SetSound` 按当前魔法计算为 `10000 + Serial*10 + 2`——魔法爆炸声的最终来源仍是魔法序号公式，magiceff 只是经 `MagOwner` 回取。

** DrawEffectHum（SM_716 人形特效）**：消息 `SM_716`分发于，调 `DrawEffectHum(Msg.Series, Msg.Param, Msg.Tag)`：

| nType | 索引 | 伴随效果 |
| ------- | ------ | ---------- |
| 3 | 48 | `g_WMagic2Images` 690 特效 |
| 4 | 8301 | `NewMagic 70 mtThunder` |
| 5 | 8302 | `NewMagic 71 + 72 mtThunder` |
| 6 | 8207 | `NewMagic 73 mtThunder` |
| 7 | 8226 | `NewMagic 74 mtThunder` |

**其他硬编码点**：

| 索引 | 上下文 |
| ------ | -------- |
| `Random(7) + 146`（146-152 随机） | `TNpcActor.CalcActorFrame` `SM_DIGUP` 分支且 `m_wAppearance = 52`，NPC 出土 |
| `s_strike_stone`（91） | `THumActor.RunFrameAction` 在 `SM_HEAVYHIT` 且 frame = 5 且 `m_boDigFragment` 时触发，挖矿碎石；`s_drop_stonepiece`（92）被注释 |

### 9.5 UI 音效

**按钮点击声机制（TClickSound）**：

1. 枚举 `TClickSound = (csNone, csStone, csGlass, csNorm)`；事件类型 `TOnClickSound = procedure(Sender; ClickSound: TClickSound) of object`。
2. `TDButton` 持有 `FClickSound`与 `FOnClickSound`，构造默认 `csNone`。
3. `TDButton.MouseUp`：鼠标在控件区域内抬起（`InRange`）时，**先**触发 `FOnClickSound(self, FClickSound)`，**再**触发 `FOnClick`——声音先于点击逻辑。
4. 处理函数 `TFrmDlg.DLoginNewClickSound`：`csNorm` → `s_norm_button_click`（103）、`csStone` → `s_rock_button_click`（104）、`csGlass` → `s_glass_button_click`（105）、`csNone` 无声。
5. 绑定在界面窗体定义而非代码——各 `TDButton`/`TDWindow` 在 dfm 中声明 `ClickCount = csXxx` 与 `OnClickSound = DLoginNewClickSound`（如 `DMyBag`/`DOption` 为 csGlass，`DLoginOk`/`DscStart` 为 csStone，`DCloseBag` 为 csNorm）。

**ItemClickSound 调用点**：

| 所属 UI 操作 |
| -------------- |
| `DSWWeaponClick`：移动物品放入装备槽 `g_UseItems[n]` |
| `DSWWeaponClick`：穿戴（`SendTakeOnItem`） |
| `DSWWeaponClick`：点装备槽脱下 |
| `DBelt1Click`：腰带格拾取（手持物品版本已注释） |
| `DItemGridGridSelect`：背包格拾取（已注释） |
| `DSellDlgSpotClick`：卖出窗拾取/放入 |
| `DDGridGridSelect`：交易窗格取/放 |

**UI 层 PlaySound 调用点**：

| 声音 | 场景 |
| ------ | ------ |
| `s_money`（106） | `DGoldClick`：点金币显示 |
| `s_glass_button_click`（105） | `DMenuDlgClick`：NPC 商店菜单 |
| `s_glass_button_click`（105） | `DMerchantDlgClick`：NPC 对话窗 |
| `s_money`（106） | `DDGoldClick`：交易窗金币调整 |

### 9.6 其他触发点

| 声音 | 场景 |
| ------ | ------ |
| `ItemUseSound(StdMode)` | `EatItem`吃背包物品（`SendEat` 后） |
| `ItemUseSound(StdMode)` | `EatItem` 吃手持物品 `g_EatingItem` |
| `s_money`（106） | `SM_GOLDCHANGED`金币增减 |
| `s_money`（106） | `SM_DEALREMOTECHGGOLD`（注释「对方金币改变时播放声音」） |
| `s_spacemove_out`（109） | `SM_SPACEMOVE_HIDE` / `SM_SPACEMOVE_HIDE2`：瞬移离场（配 `TScrollHideEffect`） |
| `s_spacemove_in`（110） | `SM_SPACEMOVE_SHOW` / `SM_SPACEMOVE_SHOW2`：瞬移入场（配 `TCharEffect`） |

其余文件经 `findstr PlaySound PlayBGM PlayMp3 PlayMapMusic SilenceSound ItemClickSound ItemUseSound EffectFile` 全量核查其余文件 **均无发声调用**——第九/十章清单即全集。

---

## 十、资源文件与目录

| 资源 | 路径 | 格式/约定 |
| ------ | ------ | ----------- |
| 音效索引表 | `.\wav\sound.lst` | 文本；`索引: 相对路径`；`;` 注释；索引严格递增 |
| WAV 音效/BGM | `wav\` 目录（索引表内相对路径） | 标准 PCM WAV（RIFF/fmt/data）；整段进内存 |
| 场景 BGM | `wav\log-in-long2.wav`、`wav\sellect-loop2.wav`、`wav\game over2.wav` | 循环 WAV（`DSBPLAY_LOOPING`）；注意 `game over2.wav` 含空格、`sellect` 为原文拼写 |
| 地图音乐 | `.\Music\<编号>.mp3` | 编号来自 `SM_MAPDESCRIPTION` 的 `Msg.Recog` |

所有路径相对客户端工作目录；文件缺失经 `FileExists` 门控静默跳过，无声卡经 nil 守卫静默降级。

---

## 十一、审查发现的实现瑕疵

| # | 瑕疵 | 影响 |
| --- | ------ | ------ |
| 1 | `TMPEG.Play` 返回值恒 `False` | 调用方无法判断播放成功（当前调用方不检查，无实害） |
| 2 | `TMPEG.Pause` 无 Assigned 防护 | 未初始化调用将访问违例（游戏未调 Pause） |
| 3 | `TMPEG.Init` 失败不回滚已建接口 | 失败路径 COM 接口小泄漏 |
| 4 | `TMPEG.Close` 无条件 `CoUninitialize` | Init/Uninit 配对依赖「Play 过才 Stop」的调用习惯 |
| 5 | `MP3` 对象从不释放 | 进程退出前 DirectShow 图资源不回收 |
| 6 | `PlayBGM` 返回值恒 nil（签名残留） | 返回 `TDirectSoundBuffer` 但从不赋值，误导性接口 |
| 7 | `s_intro_theme` 与 `s_main_theme` 同为 102 | 常量语义冲突（前者无调用点，无实害） |
| 8 | `LoadBGMusicList` 废弃但仍被调用且泄漏 | 喂入 `sound.lst` 产生垃圾表项；`^String` 堆指针从不 Dispose |
| 9 | 音效无缓存、无复音上限、每次读盘 | 密集发声时磁盘 I/O 与缓冲数瞬时膨胀 |
| 10 | 单缓冲仅支持一层 Lock | 限制流式扩展（游戏未触及） |
| 11 | `sound.lst` 索引必须升序书写 | 乱序/重复行静默丢弃，配置错误难发现 |
| 12 | `g_boBGSound` 无切换入口、开关不持久化 | 玩家无法关闭 BGM；音效设置重启即失 |
| 13 | `magiceff` 重复 `if id = 81` | id = 82 的起点坐标调整失效（应为 82 误写 81） |
| 14 | 死代码：`CurVolume`/`SoundInfo`/`bmg_field`/`OpenSoundOption` | — |
| 15 | 游戏主题曲定时器死逻辑 | 46 秒循环 `s_main_theme` 永不触发，游戏内 BGM 全靠 MP3 通道 |
| 16 | `ItemClickSound` 按中文物品名子串判断类别 | 与 GBK 编码及物品命名强耦合（「手镯」「手套」） |

---

> 注：原有"十二、附录：发声调用点完整清单"（约 113 行）与 §七 7.3 硬编码索引表、
> §九 触发点全景逐条重复，已删除。调用点汇总以 §七/§九 为准。

