# 董事长助理桌面宠物设计

## 背景

nocode 当前已经有董事长办公室、董事长助理档案、公司级会话和像素办公室角色系统。用户希望把董事长助理从网页场景里扩展成类似 Codex 桌面宠物的系统级悬浮角色：它不属于应用内浮层，而是浮在 macOS 和 Windows 桌面上的独立小窗口。

第一版目标是做一个跨平台桌宠客户端，让董事长助理可以在桌面上提示待处理事项、展示消息摘要，并支持快速回复到董事长办公室会话。完整聊天、团队管理和配置仍由 nocode 主界面负责，桌宠只承担轻量提醒和入口职责。

## 范围

第一版实现以下能力：

1. 新增独立桌宠进程 `nocode-pet`，支持 macOS Apple Silicon 和 Windows x64。
2. 桌宠窗口为透明、无边框、置顶、固定尺寸的小窗口，默认出现在当前主屏右下区域。
3. 窗口包含董事长助理像素人物、可收起消息卡、回复输入框和回复按钮。
4. 桌宠通过本地 HTTP/SSE 连接 nocode 主程序，读取助理概览、订阅状态变化，并把快速回复发送到董事长办公室会话。
5. 桌宠位置持久化；启动时如果保存位置超出屏幕，自动钳制回可见区域，避免半截出屏。
6. 助理人物使用独立 PNG 资产，不复用普通员工工位图，不用程序补丁改脸。
7. 发布产物新增 `dist/darwin-arm64/nocode-pet` 和 `dist/windows-amd64/nocode-pet.exe`。

以下能力不放入第一版：

1. 不做应用内悬浮层。
2. 不做 Linux 桌宠。
3. 不做全量会话时间线阅读；桌宠只显示最新摘要和提醒。
4. 不做复杂宠物市场、换装或第三方宠物包。
5. 不做系统级点击穿透作为必需能力；第一版允许窗口区域接收鼠标，用于拖动、收起和回复。

## 体验设计

桌宠默认有两种形态：

1. 展开态：左上方显示白色消息卡，右下方显示董事长助理像素人物。消息卡包含标题、摘要、单行回复输入框和“回复”按钮，旁边有收起按钮。
2. 收起态：只显示像素人物和一个小提醒徽标。点击人物或徽标恢复展开态。

桌宠状态由后端概览驱动：

| 状态 | 触发条件 | 表现 |
| --- | --- | --- |
| 空闲 | 没有待处理提醒，助理没有运行中任务 | 人物轻微待机动画，消息卡可收起 |
| 有提醒 | 有未读消息、团队汇报或运行失败事项 | 消息卡展开，标题使用面向用户的中文提醒 |
| 思考中 | 董事长助理会话有运行中的 thinking 事件 | 人物旁显示省略号或小气泡特效 |
| 工作中 | 董事长助理会话有运行中回复 | 人物使用工作中状态图或非侵入状态特效 |
| 出错 | 快速回复发送失败或 SSE 断开 | 可关闭中文错误弹窗，不显示后端内部错误名或调试路径 |

点击行为：

1. 点击人物：打开或聚焦 nocode 主界面，并定位到董事长办公室会话。
2. 点击收起按钮：隐藏消息卡，只保留人物。
3. 点击回复按钮：把输入框内容发送到董事长助理会话，发送成功后清空输入框。
4. 拖动人物或消息卡空白区域：移动整个桌宠窗口，并保存位置。

## 架构

整体采用主程序加 sidecar 的结构：

```text
nocode 主程序
  ├─ SQLite 状态、会话、消息、运行事件
  ├─ 现有 Web 主界面
  └─ 桌宠 API / SSE

nocode-pet 桌宠进程
  ├─ 透明置顶窗口
  ├─ 像素人物和消息卡 UI
  ├─ 本地 API 客户端
  └─ 位置与展开状态本地持久化
```

桌宠客户端优先采用 Wails v3，因为它与 Go 项目贴合，并提供跨平台 WebView 窗口能力。窗口配置使用无边框、置顶、禁用调整大小和透明背景。桌宠前端可以复用现有 Web 技术栈的 React/CSS，但作为独立构建入口，不依赖 nocode 主界面的路由和全局状态。

如果 Wails v3 的透明窗口在本机验证失败，则退回到“无边框置顶小窗口 + 背景色尽量透明”的可运行原型，再针对 macOS 和 Windows 分别补平台窗口参数。该退路不改变系统级桌宠目标。

## 后端接口

新增桌宠专用接口，避免桌宠直接拼装完整主界面的数据结构。

### `GET /api/desktop-pet/overview`

返回当前桌宠所需的最小状态：

```json
{
  "assistantGenerated": true,
  "assistantAgentId": "assistant-1",
  "assistantName": "许清禾",
  "assistantTitle": "董事长助理",
  "assistantAppearance": "assistant-01",
  "conversationId": "company-1",
  "status": "idle",
  "headline": "暂无待处理事项",
  "summary": "需要时我会在这里提醒你。",
  "unreadCount": 0,
  "openURL": "http://127.0.0.1:8080/?conversation=company-1"
}
```

字段说明：

- `status` 只允许 `idle`、`attention`、`thinking`、`working`、`error`。
- `headline` 和 `summary` 必须是面向玩家的中文文案。
- 如果还没有生成董事长助理，返回 `assistantGenerated=false`，桌宠显示“请先在主界面生成董事长助理”。

### `POST /api/desktop-pet/reply`

请求：

```json
{
  "text": "帮我看下今天有什么需要处理"
}
```

行为：

1. 校验董事长助理和公司级会话存在。
2. 以董事长身份向董事长办公室会话追加用户消息。
3. 启动助理 run。
4. 返回新的消息和运行 ID。

错误处理：

- 空输入返回面向用户的中文错误。
- 未生成助理返回“请先在主界面生成董事长助理”。
- 后端内部错误不把 `Error:` 前缀、内部错误名、绝对路径或调试细节传给桌宠。

### `GET /api/desktop-pet/events`

使用 SSE 推送桌宠状态变化。第一版可以复用现有事件总线，服务端把 run started、assistant thinking、assistant delta、assistant completed、message notice 等事件归并成桌宠状态事件。

事件示例：

```json
{
  "type": "desktop_pet.updated",
  "overview": {
    "status": "working",
    "headline": "许清禾正在整理回复",
    "summary": "正在处理你的快速回复。",
    "unreadCount": 0
  }
}
```

## 资产规范

新增资产放在 `web/public/assets/desktop-pet/`：

```text
assistant-01-idle.png
assistant-01-thinking.png
assistant-01-working.png
assistant-01-attention.png
```

资产要求：

1. 单张 PNG，推荐 512x512 或 640x640 透明画布。
2. 主体居中，四周至少 30px 透明安全边距。
3. 参考 `web/public/assets/office-sprites/office-character-style-reference.png` 的高质量像素插画风格。
4. 同一角色所有状态必须保持同一个人，包括发型、年龄感、服装和桌面摆件。
5. 如果某个状态图暂缺，前端只能回落到该助理自己的 idle 图，并叠加 Zz、气泡或徽标等非侵入特效。
6. 入库前运行边界校验，确认非透明像素没有贴到画布四边。

## 配置与启动

第一版采用显式启动，不默认随 nocode 主程序自动拉起：

```bash
nocode-pet --server http://127.0.0.1:8080
```

后续可以在主界面设置里增加“启动桌面宠物”按钮，或者在发布包里提供脚本同时启动 `nocode` 和 `nocode-pet`。

桌宠本地状态保存：

```json
{
  "windowX": 1260,
  "windowY": 620,
  "collapsed": false,
  "serverURL": "http://127.0.0.1:8080"
}
```

状态文件放在 nocode 状态目录下的 `desktop-pet.json`。不做旧配置迁移。

## 测试

后端测试：

1. `GET /api/desktop-pet/overview` 在未生成助理时返回可用中文提示。
2. `GET /api/desktop-pet/overview` 在已生成助理和公司会话时返回正确助理、会话和状态。
3. `POST /api/desktop-pet/reply` 拒绝空输入并返回中文错误。
4. `POST /api/desktop-pet/reply` 能向董事长办公室会话追加消息并启动 run。
5. 桌宠错误响应不泄露内部调试细节。

客户端测试：

1. 状态归一化只产生允许的五种状态。
2. 保存位置超出屏幕时会钳制回可见区域。
3. 状态图缺失时回落到同一助理自己的 idle 图。
4. 回复成功后清空输入框，失败时显示可关闭中文错误弹窗。

集成验证：

1. `go test ./...`
2. `npm --prefix web run build`
3. 编译 `dist/darwin-arm64/nocode` 和 `dist/windows-amd64/nocode.exe`。
4. 编译 `dist/darwin-arm64/nocode-pet` 和 `dist/windows-amd64/nocode-pet.exe`。
5. 本机运行 `nocode-pet --server http://127.0.0.1:<port>`，确认窗口不是应用内浮层，且可显示、拖动、收起和回复。

## 风险

1. Wails v3 透明窗口在 macOS 和 Windows 上细节不同，需要原型验证。
2. Windows 置顶窗口可能被全屏应用或系统策略覆盖，第一版只承诺普通桌面窗口之上。
3. 桌宠进程需要发现 nocode 主程序地址；第一版用显式 `--server` 参数降低复杂度。
4. 新增桌宠资产需要保持像素办公室角色质量，不能用程序色块或简单改色凑数。
