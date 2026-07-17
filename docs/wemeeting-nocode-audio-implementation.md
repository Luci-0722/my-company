# WeMeeting + NoCode 会议听说实现方案

本文面向需要复现该能力的开发者，描述当前 NoCode 接入华为 WeMeeting 的“听”和“说”实现方案。它不是 WeMeeting SDK 对接方案，而是基于本机音频设备、虚拟声卡和 NoCode 工具体系实现的通用会议听说方案。

用户侧具体设备怎么选，见 [wemeeting-audio-routing.md](./wemeeting-audio-routing.md)。本文重点是代码实现边界。

## 目标

当前阶段实现四件事：

- Agent 能听到会议中其他人的声音。
- Agent 能听到本机用户的麦克风声音。
- Agent 能把文字回复合成为语音，并说进 WeMeeting。
- 本机用户能同时听到 WeMeeting 声音和 Agent 声音。

当前阶段不实现：

- WeMeeting 专用 API 或会议对象。
- 自动入会、会议成员识别、声纹保存。
- 实时会议感知和自动抢答。
- 人声分离。
- CoreAudio 驱动开发。

## 总体思路

把会议“听”和“说”解耦成两条本机音频链路：

```text
听：
WeMeeting / 用户麦克风
  -> 本机虚拟输入混音
  -> NoCode 录音输入设备
  -> 录音分段
  -> 语音转文字
  -> Agent 工具读取 transcript

说：
Agent 文本
  -> TTS 流式合成 PCM
  -> 本机输出设备
  -> WeMeeting 麦克风混音
  -> 会议中播放
```

核心原则：

- NoCode 不直接控制 WeMeeting。
- NoCode 只绑定本机输入设备和输出设备。
- WeMeeting 只需要在自己的音频设置里选择指定扬声器和麦克风。
- “听”和“说”使用不同虚拟设备，避免回声。

## 本机音频拓扑

当前推荐的稳定方案依赖：

- BlackHole 2ch：承载会议声音给 Agent 听。
- BlackHole 16ch：承载 Agent 声音进会议。
- Loopback：创建两个混音输入设备。
- macOS 音频 MIDI 设置：创建两个多输出设备。

最终设备关系：

| 设备 | 类型 | 成员或来源 | 用途 |
| --- | --- | --- | --- |
| `会议监听` | macOS 多输出设备 | `HUAWEI USB-C HEADSET` + `BlackHole 2ch` | WeMeeting 扬声器 |
| `NoCode Listen Mix` | Loopback 虚拟输入 | `BlackHole 2ch` + 用户麦克风 | NoCode 听输入 |
| `WeMeeting Mic Mix` | Loopback 虚拟输入 | `BlackHole 16ch` + 用户麦克风 | WeMeeting 麦克风 |
| `Agent发言` | macOS 多输出设备 | `HUAWEI USB-C HEADSET` + `BlackHole 16ch` | NoCode 说输出 |

最终应用选择：

| 配置位置 | 选择 |
| --- | --- |
| WeMeeting 扬声器 | `会议监听` |
| WeMeeting 麦克风 | `WeMeeting Mic Mix` |
| NoCode 听：录音输入设备 | `NoCode Listen Mix` |
| NoCode 说：语音输出设备 | `Agent发言`；在 NoCode 中可能显示为 `~:AMS2_StackedOutput:1` |

不能把 `BlackHole 2ch` 放进 `WeMeeting Mic Mix`，否则会议其他人的声音会回灌回会议。

不能把 `BlackHole 16ch` 放进 `NoCode Listen Mix`，否则 Agent 可能听到自己说话。

## NoCode 设置模型

新增全局音频路由设置：

```go
type AudioRoutingSettings struct {
    ListenInputDeviceID string `json:"listenInputDeviceId" yaml:"listenInputDeviceId"`
    SpeakOutputDeviceID string `json:"speakOutputDeviceId" yaml:"speakOutputDeviceId"`
}
```

当前代码位置：

- `internal/domain/settings.go`

配置含义：

- `listenInputDeviceId`：NoCode “听”工具使用的输入设备。
- `speakOutputDeviceId`：NoCode “说”工具使用的输出设备。

该设置是全局的，当前不按员工、会话或会议单独区分。所有员工共用本机同一套听说设备。

## 设备枚举与稳定 ID

当前代码位置：

- `internal/audioio/devices.go`

输入设备枚举：

- 通过 FFmpeg AVFoundation：
  ```bash
  ffmpeg -hide_banner -f avfoundation -list_devices true -i ""
  ```
- 设备 ID 格式：
  ```text
  avfoundation:<url-escaped-name>:<同名序号>
  ```
- 解析时重新枚举当前 AVFoundation 设备列表，再把持久化 ID 映射为当前索引，例如 `:7`。

输出设备枚举：

- 通过 FFmpeg AudioToolbox：
  ```bash
  ffmpeg -hide_banner \
    -f lavfi -i anullsrc=r=24000:cl=mono \
    -t 0.001 \
    -f audiotoolbox -list_devices true -
  ```
- 设备 ID 格式：
  ```text
  audiotoolbox:<url-escaped-coreaudio-uid>
  ```
- 解析时按 CoreAudio UID 重新查找当前 AudioToolbox 索引。

设备不可用规则：

- 已配置设备不存在时必须报错，不能自动换成其他设备。
- 未配置设备时才使用系统默认输入或输出。
- 输出设备需要先做一次 0.001 秒空音频播放探测，确保 FFmpeg 当前能打开它。

FFmpeg 查找顺序：

1. 显式传入配置。
2. `NOCODE_FFMPEG_PATH`。
3. `PATH`。
4. `/opt/homebrew/bin/ffmpeg`。

## 后端 API

当前代码位置：

- `internal/api/handlers_audio_routing.go`
- `internal/api/routes.go`
- `web/src/api/client.ts`

接口：

```text
GET /api/audio/devices
GET /api/settings/audio-routing
PUT /api/settings/audio-routing
```

`GET /api/audio/devices` 返回：

```json
{
  "devices": {
    "inputs": [
      { "id": "avfoundation:NoCode+Listen+Mix:0", "name": "NoCode Listen Mix" }
    ],
    "outputs": [
      { "id": "audiotoolbox:~%3AAMS2_StackedOutput%3A1", "name": "~:AMS2_StackedOutput:1" }
    ]
  }
}
```

`PUT /api/settings/audio-routing` 请求体使用 snake_case：

```json
{
  "listen_input_device_id": "avfoundation:NoCode+Listen+Mix:0",
  "speak_output_device_id": "audiotoolbox:~%3AAMS2_StackedOutput%3A1"
}
```

响应体使用 camelCase：

```json
{
  "settings": {
    "listenInputDeviceId": "avfoundation:NoCode+Listen+Mix:0",
    "speakOutputDeviceId": "audiotoolbox:~%3AAMS2_StackedOutput%3A1"
  }
}
```

保存前必须调用设备解析：

- `ResolveInput` 校验听输入。
- `ResolveOutput` 校验说输出。

错误文案需要面向用户，不暴露绝对路径、FFmpeg 参数或底层外部服务原始错误。

## 前端设置页

当前代码位置：

- `web/src/components/SettingsPanel.tsx`
- `web/src/api/client.ts`
- `web/src/types/events.ts`
- `web/src/styles/settings.css`

在语音设置中增加：

- “听：录音输入设备”
- “说：语音输出设备”
- “刷新设备”按钮

行为：

- 页面加载时调用 `GET /api/audio/devices` 和 `GET /api/settings/audio-routing`。
- 修改后通过 `PUT /api/settings/audio-routing` 保存。
- 如果已配置设备当前不可用，select 中保留一个“已配置设备当前不可用”的选项，避免用户看不到当前坏配置。
- 如果听和说选择同名设备，显示回声风险警告。

## 工具组：听

当前工具组：

```text
audio_recording
```

显示名称：

```text
听
```

当前工具：

```text
start_audio_recording
audio_recording_status
stop_audio_recording
read_audio_transcript
```

当前代码位置：

- `internal/toolcatalog/catalog.go`
- `internal/tools/audio_recording.go`
- `internal/recording/service.go`
- `internal/recording/ffmpeg.go`
- `internal/speech/dashscope.go`
- `internal/store/*`

权限：

| 工具 | 权限 |
| --- | --- |
| `start_audio_recording` | `PermissionAsk` |
| `stop_audio_recording` | `PermissionAsk` |
| `audio_recording_status` | `PermissionReadonly` |
| `read_audio_transcript` | `PermissionReadonly` |

### 听工具执行流程

`start_audio_recording`：

1. 读取 `settings.AudioRouting.ListenInputDeviceID`。
2. 未配置时使用默认输入 `:0`。
3. 已配置时通过 `audioio.Catalog.ResolveInput` 解析为当前 AVFoundation specifier，例如 `:7`。
4. 调用 `recording.Service.Start`。
5. `recording.Service` 创建录音目录和分段目录。
6. `FFmpegRecorder` 启动 FFmpeg 分段录音。
7. 返回 `recording_id`，后台继续消费音频分段。

FFmpeg 录音参数：

```text
-f avfoundation
-i :<当前输入索引>
-ac 1
-ar 16000
-f segment
-segment_time 5
-reset_timestamps 1
segments/%06d.wav
```

分段转写：

1. `FFmpegRecorder` 轮询分段目录。
2. 每发现一个非空 WAV 文件，发出 `RecordedSegment`。
3. `recording.Service.consumeSegments` 读取分段。
4. `DashScopeTranscriber` 调用阿里百炼 Paraformer。
5. 转写结果保存为 `AudioRecordingSegment`。
6. Agent 之后通过 `read_audio_transcript` 分页读取。

自动停止：

- `start_audio_recording` 支持 `auto_stop_after_minutes`。
- 默认 30 分钟。
- 当前 runtime 不因录音保持常驻。

当前限制：

- 它是“录音工具”，不是实时会议感知。
- 有人叫 Agent 时，Agent 不会天然收到事件。
- Agent 必须主动调用读取工具，才能看到已落盘 transcript。

## 工具组：说

当前工具组：

```text
audio_speaking
```

显示名称：

```text
说
```

当前工具：

```text
speak_text
```

当前代码位置：

- `internal/toolcatalog/catalog.go`
- `internal/tools/speak_text.go`
- `internal/speaking/service.go`
- `internal/speech/tts.go`

权限：

```text
PermissionNone
```

是否允许员工发言，由员工工具箱是否启用“说”工具组决定。

### speak_text 参数

```json
{
  "text": "要说的话"
}
```

规则：

- `text` 必填。
- 去除首尾空白后不能为空。
- 最多 500 个 Unicode 字符。
- 不允许工具调用时指定设备、音色、模型或播放模式。

### 说工具执行流程

1. 校验 `text`。
2. 读取现有 TTS 配置：
   - API Key
   - Workspace ID
   - Endpoint
   - Model
   - Voice
   - Language
   - Instructions
3. 不检查旧的默认播报 `enabled`。
4. 不读取旧的 `playbackMode`、`voiceInputMode`、`voiceSendMode`。
5. 读取 `settings.AudioRouting.SpeakOutputDeviceID`。
6. 通过 `audioio.Catalog.ResolveOutput` 解析为当前 AudioToolbox 输出索引。
7. 使用 `QwenTTSSynthesizer` 流式生成 24kHz 单声道 PCM。
8. `speaking.FFmpegPlayer` 启动 FFmpeg AudioToolbox 播放进程。
9. 将 TTS PCM 分片实时写入 FFmpeg stdin。
10. 关闭 stdin，等待 FFmpeg 播放完成。
11. 工具返回成功。

FFmpeg 播放参数：

```text
-f s16le
-ar 24000
-ac 1
-i pipe:0
-f audiotoolbox
-audio_device_index <当前输出索引>
-
```

串行化：

- `speaking.Service` 内部使用单槽 channel。
- 所有 `speak_text` 调用全局串行播放。
- 后续调用等待当前播放完成，避免多名员工声音混在一起。

取消：

- 工具上下文取消时，TTS 和 FFmpeg 进程应随上下文结束。

边界：

- 不调用浏览器播报队列。
- 不发布 `speech.audio.*` 事件。
- 不触发办公室自动播报。
- 不因为 Agent 调用 `speak_text` 而自动播放完整回复。
- 只复用 TTS 合成配置和 `QwenTTSSynthesizer` 实现。

## 工具目录

当前代码位置：

- `internal/toolcatalog/catalog.go`

工具组：

```go
{ID: "audio_recording", Name: "听", Description: "通过语音设置中选定的输入设备录音，并读取分段转写内容。"}
{ID: "audio_speaking", Name: "说", Description: "把指定文字合成为语音，并播放到语音设置中选定的输出设备。"}
```

工具：

```go
start_audio_recording
audio_recording_status
stop_audio_recording
read_audio_transcript
speak_text
```

## WeMeeting 路由方案

推荐使用四个逻辑设备：

```text
会议监听
NoCode Listen Mix
WeMeeting Mic Mix
Agent发言
```

完整流向：

```text
会议中其他人
  -> WeMeeting 扬声器
  -> 会议监听
  -> BlackHole 2ch
  -> NoCode Listen Mix
  -> NoCode 听工具

本机用户
  -> HUAWEI USB-C HEADSET 麦克风
  -> NoCode Listen Mix
  -> NoCode 听工具

Agent
  -> speak_text
  -> Agent发言
  -> BlackHole 16ch
  -> WeMeeting Mic Mix
  -> WeMeeting 麦克风

Agent
  -> speak_text
  -> Agent发言
  -> HUAWEI USB-C HEADSET
  -> 本机用户听到 Agent
```

如果不需要“用户和 Agent 同时作为 WeMeeting 麦克风输入”，可以简化为：

- WeMeeting 麦克风直接选 `BlackHole 16ch`。
- NoCode 说输出直接选 `BlackHole 16ch`。

但此时会议里只能听到 Agent，听不到本机用户麦克风。

## 权限与安全

macOS 需要授权：

- NoCode 或启动 NoCode 的宿主进程需要麦克风权限。
- FFmpeg 由 NoCode 启动时，通常权限落在 NoCode 或终端宿主上。
- Loopback 的 ARK 插件需要系统音频权限和麦克风权限。

不要在错误信息中暴露：

- 绝对路径。
- FFmpeg 完整参数。
- 外部服务原始错误。
- API Key。

错误应转换为面向用户的中文，例如：

- `没有找到 FFmpeg，请先安装或配置 FFmpeg`
- `已选择的录音输入设备当前不可用，请在语音设置中重新选择`
- `已选择的语音输出设备当前不可用，请在语音设置中重新选择`
- `文字转语音失败，请稍后重试`

## 配置项与环境变量

语音识别：

- `settings.Transcription.APIKey`
- `settings.Transcription.WorkspaceID`
- `settings.Transcription.Endpoint`
- `settings.Transcription.Model`
- 可用环境变量覆盖：
  - `NOCODE_TRANSCRIPTION_API_KEY`
  - `NOCODE_TRANSCRIPTION_WORKSPACE_ID`

语音合成：

- `settings.TextToSpeech.APIKey`
- `settings.TextToSpeech.WorkspaceID`
- `settings.TextToSpeech.Endpoint`
- `settings.TextToSpeech.Model`
- `settings.TextToSpeech.Voice`
- `settings.TextToSpeech.Language`
- `settings.TextToSpeech.Instructions`
- 可用环境变量覆盖：
  - `NOCODE_TTS_API_KEY`
  - `NOCODE_TTS_WORKSPACE_ID`
  - `NOCODE_TTS_ENDPOINT`
  - `NOCODE_TTS_MODEL`
  - `NOCODE_TTS_VOICE`
  - `NOCODE_TTS_LANGUAGE`

FFmpeg：

- `NOCODE_FFMPEG_PATH`

## 实现检查清单

后端：

- 增加 `AudioRoutingSettings`。
- 实现输入/输出设备枚举。
- 输入设备使用 AVFoundation 名称和同名序号生成 ID。
- 输出设备使用 CoreAudio UID 生成 ID。
- 实现 `GET /api/audio/devices`。
- 实现 `GET /api/settings/audio-routing`。
- 实现 `PUT /api/settings/audio-routing`。
- 保存配置前校验设备存在。
- 已配置设备失效时报错，不自动换设备。
- 录音工具从全局 `listenInputDeviceId` 解析输入设备。
- 说话工具从全局 `speakOutputDeviceId` 解析输出设备。
- 说话工具与旧浏览器播报系统解耦。
- 说话工具全局串行播放。

前端：

- 语音设置显示听输入选择。
- 语音设置显示说输出选择。
- 提供刷新设备按钮。
- 已配置设备失效时保留当前值并提示。
- 听/说同名设备时提示回声风险。

本机音频：

- 安装 BlackHole 2ch。
- 安装 BlackHole 16ch。
- 安装 Loopback 或其他等价混音工具。
- 创建 `会议监听`。
- 创建 `Agent发言`。
- 创建 `NoCode Listen Mix`。
- 创建 `WeMeeting Mic Mix`。

测试：

- NoCode 能枚举中文、空格、重名设备。
- 输出设备 UID 在索引变化后仍能解析。
- 已绑定设备失效时不会自动切到其他设备。
- `start_audio_recording` 使用指定输入设备。
- 分段录音为 16kHz 单声道 WAV。
- 默认分段时间为 5 秒。
- `read_audio_transcript` 能分页读取转写。
- `speak_text` 在默认播报关闭时仍可播放。
- `playbackMode` 不影响 `speak_text`。
- `speak_text` 不产生浏览器语音事件。
- 两个并发 `speak_text` 调用串行执行。
- 工具取消时能终止合成和输出。
- 空文本和超过 500 字文本在 TTS 前被拒绝。
- WeMeeting 中其他人的声音能进入 NoCode transcript。
- 本机用户麦克风声音能进入 NoCode transcript。
- Agent 声音能进入 WeMeeting。
- 本机用户能听到 Agent。
- 不出现会议声音回灌。

## 当前已知限制

### 录音不是实时感知

当前“听”是录音工具，不是常驻实时感知：

```text
Agent 主动调用 start_audio_recording
  -> 后台录音
  -> 分段转写落盘
  -> Agent 主动调用 read_audio_transcript
```

如果会议里有人叫 Agent，但 Agent 没有主动读取 transcript，它不会自动回应。

下一阶段应另做独立服务，例如 `MeetingRealtimeListenerService`：

- 常驻监听 `NoCode Listen Mix`。
- 使用流式 ASR 或 Realtime API。
- 维护最近 30-60 秒 transcript buffer。
- 命中唤醒词、点名或明确指令后，主动投递消息给 Agent。
- Agent 回复后仍可走当前 `speak_text` 或直接走实时语音输出。

不要把分段录音时间从 5 秒改成 1 秒来冒充实时感知。那仍然是录音工具，延迟和触发语义都不对。

### Loopback 试用版会加噪音

Loopback 未授权时会给经过 Loopback 虚拟设备的音频叠加噪音。正式会议需要购买许可证，或改用免费但更复杂的 BlackHole + FFmpeg/SoX 实时混音方案。

### 当前只面向 macOS

当前实现使用：

- AVFoundation 输入。
- AudioToolbox 输出。
- macOS 多输出设备。
- BlackHole / Loopback。

第一版不覆盖 Windows 和 Linux。

## 可替代方案

### Loopback 直接抓 WeMeeting App

Loopback 可以把正在运行的 `Huawei Cloud Meeting` 作为 Source。理论上 `NoCode Listen Mix` 可以改成：

- `Huawei Cloud Meeting`
- 用户麦克风

这样可能不再需要 `会议监听` 和 `BlackHole 2ch`。

但该方案依赖 Loopback 对会议 App 音频捕获的稳定性，会议软件升级、权限变化或音频设备切换后可能失效。当前推荐使用 BlackHole 总线方案。

### 未来使用 Realtime API 做 Live 会议 Agent

如果目标是 ChatGPT Live 体验，应新增实时会议感知链路：

```text
NoCode Listen Mix
  -> Realtime session
  -> 模型实时理解
  -> 根据唤醒规则决定是否回应
  -> Agent发言
  -> WeMeeting Mic Mix
```

该方案不是当前录音工具的增强，而是新的后台实时能力。
