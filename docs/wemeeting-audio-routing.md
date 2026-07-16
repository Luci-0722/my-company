# WeMeeting 与 NoCode 双向音频路由

本文记录一套稳定的本机音频路由配置，用于让 NoCode Agent 参与华为 WeMeeting 会议：

- Agent 能听到会议中其他人的声音。
- Agent 能听到本机用户的麦克风声音。
- Agent 能在 WeMeeting 中说话。
- 本机用户能听到 WeMeeting 声音和 Agent 声音。

## 最终设备选择

| 配置位置 | 应选择的设备 |
| --- | --- |
| WeMeeting 扬声器 | `会议监听` |
| WeMeeting 麦克风 | `WeMeeting Mic Mix` |
| NoCode 听：录音输入设备 | `NoCode Listen Mix` |
| NoCode 说：语音输出设备 | `~:AMS2_StackedOutput:1`，即 macOS 中的 `Agent发言` |

说明：`~:AMS2_StackedOutput:1` 是 macOS 多输出设备在 NoCode 中暴露出来的底层 UID 名称。当前机器上它对应“音频 MIDI 设置”里的 `Agent发言`。

## 设备职责

### `会议监听`

类型：macOS “音频 MIDI 设置”里的多输出设备。

成员：

- `HUAWEI USB-C HEADSET`
- `BlackHole 2ch`

用途：

- WeMeeting 的扬声器选择它。
- 会议声音会同时进入耳机和 `BlackHole 2ch`。
- 用户能听到会议声音，Agent 也能通过 `BlackHole 2ch` 听到会议声音。

### `NoCode Listen Mix`

类型：Loopback 虚拟输入设备。

Sources：

- `BlackHole 2ch`
- `HUAWEI USB-C HEADSET` 麦克风

用途：

- NoCode 的“听：录音输入设备”选择它。
- Agent 能同时听到会议中其他人的声音和本机用户的声音。

禁止：

- 不要加入 `BlackHole 16ch`，否则 Agent 可能听到自己说话。

### `WeMeeting Mic Mix`

类型：Loopback 虚拟输入设备。

Sources：

- `BlackHole 16ch`
- `HUAWEI USB-C HEADSET` 麦克风

用途：

- WeMeeting 的麦克风选择它。
- WeMeeting 中其他人能同时听到 Agent 和本机用户。

禁止：

- 不要加入 `BlackHole 2ch`，否则会把会议其他人的声音回灌回会议，产生回声。

### `Agent发言`

类型：macOS “音频 MIDI 设置”里的多输出设备。

成员：

- `HUAWEI USB-C HEADSET`
- `BlackHole 16ch`

用途：

- NoCode 的“说：语音输出设备”选择它。
- Agent 说话会同时进入耳机和 `BlackHole 16ch`。
- 用户能听到 Agent，WeMeeting 也能通过 `WeMeeting Mic Mix` 收到 Agent 的声音。

## 音频流向

### Agent 听会议其他人

```text
WeMeeting 扬声器
  -> 会议监听
  -> BlackHole 2ch
  -> NoCode Listen Mix
  -> NoCode 听工具
```

### Agent 听本机用户

```text
HUAWEI USB-C HEADSET 麦克风
  -> NoCode Listen Mix
  -> NoCode 听工具
```

### Agent 在会议里说话

```text
NoCode 说工具
  -> Agent发言
  -> BlackHole 16ch
  -> WeMeeting Mic Mix
  -> WeMeeting 麦克风
```

### 本机用户听 Agent

```text
NoCode 说工具
  -> Agent发言
  -> HUAWEI USB-C HEADSET
```

### 本机用户听会议

```text
WeMeeting 扬声器
  -> 会议监听
  -> HUAWEI USB-C HEADSET
```

## 配置步骤

### 1. 创建 `会议监听`

在 macOS “音频 MIDI 设置”中：

1. 左下角点 `+`。
2. 选择“创建多输出设备”。
3. 命名为 `会议监听`。
4. 勾选 `HUAWEI USB-C HEADSET` 和 `BlackHole 2ch`。
5. 主设备选择 `HUAWEI USB-C HEADSET`。
6. 如果有“漂移校正”，给 `BlackHole 2ch` 勾上。

### 2. 创建 `Agent发言`

在 macOS “音频 MIDI 设置”中：

1. 左下角点 `+`。
2. 选择“创建多输出设备”。
3. 命名为 `Agent发言`。
4. 勾选 `HUAWEI USB-C HEADSET` 和 `BlackHole 16ch`。
5. 主设备选择 `HUAWEI USB-C HEADSET`。
6. 如果有“漂移校正”，给 `BlackHole 16ch` 勾上。

### 3. 创建 `NoCode Listen Mix`

在 Loopback 中：

1. 新建虚拟设备，命名为 `NoCode Listen Mix`。
2. 添加 Source：`BlackHole 2ch`。
3. 添加 Source：`HUAWEI USB-C HEADSET` 麦克风。
4. 把两个 Source 都连到 Output Channels 1 和 2。

### 4. 创建 `WeMeeting Mic Mix`

在 Loopback 中：

1. 新建虚拟设备，命名为 `WeMeeting Mic Mix`。
2. 添加 Source：`BlackHole 16ch`。
3. 添加 Source：`HUAWEI USB-C HEADSET` 麦克风。
4. 把两个 Source 都连到 Output Channels 1 和 2。

### 5. 配置 WeMeeting

在 WeMeeting 音频设置中：

- 麦克风选择 `WeMeeting Mic Mix`。
- 扬声器选择 `会议监听`。

如果 WeMeeting 看不到 `WeMeeting Mic Mix`：

1. 完全退出 WeMeeting。
2. 确认 Loopback 中 `WeMeeting Mic Mix` 已开启。
3. 重新打开 WeMeeting。
4. 再进入音频设置刷新设备列表。

### 6. 配置 NoCode

在 NoCode 语音设置中：

- “听：录音输入设备”选择 `NoCode Listen Mix`。
- “说：语音输出设备”选择 `~:AMS2_StackedOutput:1`。

如果 NoCode 下拉框中看不到 `Agent发言`，这是正常现象。macOS 多输出设备可能会显示为 `~:AMS2_StackedOutput:0`、`~:AMS2_StackedOutput:1` 这类底层名称。当前配置中：

- `~:AMS2_StackedOutput:0` 对应 `会议监听`。
- `~:AMS2_StackedOutput:1` 对应 `Agent发言`。

## 常见问题

### Agent 听不到本机用户

先看 Loopback 的 `NoCode Listen Mix`：

- `HUAWEI USB-C HEADSET` 麦克风卡片的电平条应随说话跳动。
- `NoCode Listen Mix` 左侧设备电平也应随说话跳动。

如果 Loopback 有电平但 NoCode 仍听不到，检查 macOS 麦克风权限：

- NoCode 应有麦克风权限。
- 启动 NoCode 的终端或宿主 App 应有麦克风权限。
- 使用 ffmpeg 录音时，ffmpeg 或其宿主进程也需要麦克风权限。

### WeMeeting 麦克风列表看不到 `WeMeeting Mic Mix`

`WeMeeting Mic Mix` 是 Loopback 虚拟输入设备。若 macOS 能看到但 WeMeeting 看不到，通常是 WeMeeting 设备列表缓存：

1. 完全退出 WeMeeting。
2. 重新打开 WeMeeting。
3. 再打开音频设置。

不要临时选择 `NoCode Listen Mix` 作为 WeMeeting 麦克风，因为它包含 `BlackHole 2ch`，会把会议声音回灌回会议。

### 用户听不到 Agent

检查 NoCode 的“说：语音输出设备”：

- 应选择 `~:AMS2_StackedOutput:1`。
- 不要只选择 `BlackHole 16ch`。

只选择 `BlackHole 16ch` 时，Agent 能进 WeMeeting，但用户耳机听不到 Agent。

### 会议里别人听不到 Agent

检查两处：

- `Agent发言` 是否包含 `BlackHole 16ch`。
- `WeMeeting Mic Mix` 是否包含 `BlackHole 16ch`。

如果 `WeMeeting Mic Mix` 没有 `BlackHole 16ch`，Agent 的声音不会进入 WeMeeting 麦克风。

### 出现回声

重点检查 `WeMeeting Mic Mix`：

- 里面不能有 `BlackHole 2ch`。
- `BlackHole 2ch` 只用于把会议声音送给 Agent 听。
- `BlackHole 16ch` 只用于把 Agent 声音送进会议。

## 可选简化方案

Loopback 可以直接选择正在运行的 `Huawei Cloud Meeting` 应用作为 Source。理论上可以把 `NoCode Listen Mix` 配成：

- `Huawei Cloud Meeting`
- `HUAWEI USB-C HEADSET` 麦克风

这样可能不再需要 `会议监听` 和 `BlackHole 2ch`。但该方案依赖 Loopback 对会议 App 音频的捕获稳定性，会议软件升级、权限变化或音频设备切换后可能失效。

当前推荐继续使用本文的 BlackHole + Loopback 稳定方案。
