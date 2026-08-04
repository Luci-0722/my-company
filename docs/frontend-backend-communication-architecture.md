# 前后端通信架构

本文梳理 NoCode Go 当前前端、后端、运行时和外部渠道之间的通信方式。这里的“通信”包括浏览器到 Go 后端的 HTTP/SSE、后端内部事件发布、agent 之间的消息投递、工具审批轮询、微信渠道接入，以及静态资源交付。

## 总览

```mermaid
flowchart LR
  Browser["React 前端<br/>web/src"]
  Client["API Client<br/>web/src/api/client.ts"]
  HTTP["Go HTTP Server<br/>internal/api"]
  Gateway["消息网关<br/>internal/gateway"]
  Runtime["Agent Runtime<br/>internal/runtime"]
  EventBus["实时事件总线<br/>internal/events.MemoryBus"]
  Store["持久化 Store<br/>SQLite / JSON / Memory"]
  Notices["消息提醒服务<br/>internal/notices"]
  Permissions["权限审批服务<br/>internal/permissions"]
  Channels["外部渠道<br/>internal/channels"]
  Static["内嵌前端静态资源<br/>web/dist"]

  Browser --> Client
  Client -- "REST JSON" --> HTTP
  Client -- "SSE EventSource" --> HTTP
  HTTP --> Store
  HTTP --> Gateway
  HTTP --> Runtime
  HTTP --> Notices
  HTTP --> Permissions
  HTTP --> Channels
  Gateway --> Store
  Gateway --> Runtime
  Gateway --> Notices
  Runtime --> Store
  Runtime --> EventBus
  Runtime --> Notices
  EventBus --> HTTP
  Channels --> Gateway
  Channels --> Runtime
  HTTP --> Static
```

## 进程和服务入口

主进程入口在 `cmd/nocode/main.go`：

1. 加载配置和状态目录。
2. 创建 SQLite store：`state.db` 保存会话、消息、run、事件、员工、提醒、设置等状态。
3. 创建 `events.MemoryBus`，用于运行时事件的实时订阅。
4. 创建 `runtime.Runtime`，注入 LLM、工具、store、event bus、权限服务。
5. 创建 `api.Server`，注入 store、event bus、runtime、权限服务。
6. 注入内嵌前端资源 `web.Files()`。
7. 启动微信 poller。
8. 通过 `http.ListenAndServe(cfg.Addr(), server.Routes())` 对外提供 HTTP 服务。

发布版是前后端一体化二进制：Go 服务同时提供 API 和 `web/dist` 静态资源。

## 前端到后端

前端统一从 `web/src/api/client.ts` 访问后端。

### REST JSON

`request<T>()` 是 REST JSON 的统一封装：

- 默认带 `content-type: application/json`。
- 请求路径拼接 `VITE_NOCODE_API_BASE`，未配置时走同源。
- 非 2xx 响应会读取后端 `{ error }` 并抛出 `Error`。
- 成功响应按泛型解析 JSON。

主要 REST 分类：

| 分类 | 前端函数 | 后端路由 |
| --- | --- | --- |
| 会话 | `listConversations`、`createConversation`、`loadConversation`、`renameConversation`、`deleteConversation` | `/api/conversations...`、`/v1/conversations...` |
| 消息和运行 | `createMessage`、`createPendingInput`、`createRun`、`createSelfReviewRun`、`cancelRun` | `/api/conversations/{id}/messages`、`/runs`、`/self-review`、`/api/runs/{id}/cancel` |
| 设置 | `loadModelSettings`、`saveModelSettings`、`loadAgentSettings`、`loadTeamSettings`、`loadCompanySettings` 等 | `/api/settings/...` |
| 员工 | `listEmployees`、`updateEmployeeModel`、`fireEmployee` | `/api/employees...` |
| 权限 | `listPermissions`、`loadPermissionSummary`、`approvePermission`、`rejectPermission` | `/api/permissions...` |
| 项目工作区 | `loadProjectStatus`、`loadProjectFiles`、`saveProjectFile`、`runProjectTerminalCommand` | `/api/project-status`、`/api/project-files`、`/api/project-terminal/run` |
| 技能和工具 | `listSkills`、`listSkillMarket`、`purchaseSkill`、`listToolOptions` | `/api/skills`、`/api/skill-market`、`/api/tools` |
| 渠道 | `listChannels`、`connectWeixin`、`pollWeixinLogin` | `/api/channels...` |
| 提醒 | `loadMessageNoticeSummary`、`markMessageNoticesRead` | `/api/message-notices/summary`、`/api/message-notices/read` |

### SSE 实时事件

前端通过浏览器原生 `EventSource` 接收运行时事件：

- `openRunEvents(runId, after)`：连接 `/api/runs/{runId}/events?after={n}`。
- `openConversationEvents(conversationId, after)`：连接 `/api/conversations/{conversationId}/events?after={n}`。

当前主 UI 使用会话级 SSE。`App.tsx` 在选中会话后：

1. `loadConversation(conversationId)` 拉取会话、消息、历史 runs。
2. 根据历史 messages/runs 回放出时间线。
3. `connectConversationEvents(conversationId, conversationEventCount(payload.runs))` 从已知事件数量之后开始订阅增量事件。
4. SSE 事件进入 `applyEvent()`，更新聊天时间线、运行状态、上下文 token、文件变更、消息投递状态等 UI。

SSE 每条消息格式由后端 `writeSSE()` 输出：

```text
event: run.completed
data: {"type":"run.completed","runId":"...","conversationId":"..."}
```

## 后端 HTTP 路由层

后端路由集中在 `internal/api/routes.go`，统一包一层 `withCORS()`。

路由分组：

- `registerCoreRoutes`：新 Go runtime 的 `/v1` 基础 API。
- `registerPermissionRoutes`：权限审批 API，提供 `/v1` 和 `/api` 两套路径。
- `registerSettingsRoutes`：设置、工具、员工、项目文件、提醒等 `/api` 路由。
- `registerChannelRoutes`：微信等外部渠道配置和轮询。
- `registerCompatConversationRoutes`：当前前端主要使用的 `/api/conversations`、`/api/runs` 兼容路由。
- `registerStaticRoutes`：前端静态资源。

当前前端主要使用 `/api` 路径；`/v1` 是新 runtime 的基础接口，部分能力与 `/api` 并存。

## 会话、消息和 run 的通信链路

### 用户给员工发消息

```mermaid
sequenceDiagram
  participant UI as React UI
  participant API as API Server
  participant GW as gateway.Service
  participant Store as Store
  participant RT as Runtime
  participant SSE as MemoryBus/SSE

  UI->>API: POST /api/conversations/{id}/messages
  API->>GW: DeliverUserMessage(...)
  GW->>Store: AddMessage(user)
  GW->>API: 返回 message + run
  GW->>RT: StartRun(runID, input)
  RT->>Store: CreateRun / UpdateRun / AddMessage
  RT->>Store: AppendEvent(可回放事件)
  RT->>SSE: Publish(event)
  SSE-->>UI: EventSource 增量事件
```

关键点：

- HTTP 响应只返回“用户消息已落库、run 已排队/启动”的结果。
- agent 的流式输出、工具调用、文件修改、run 结束等都通过 SSE 继续推给前端。
- 前端断线重连时可用 `after` 参数跳过已回放事件。

### 给运行中的员工追加输入

如果目标员工已有运行中的 run，前端调用：

- `POST /api/conversations/{id}/pending-inputs`

后端不会立即启动新 run，而是把用户输入加入 `runtime.MemoryAgentInbox`。runtime 在安全点读取 inbox 并把追加输入纳入当前上下文。

### 取消 run

前端调用：

- `POST /api/runs/{runId}/cancel`

后端从 `Server.runCancels` 找到对应 `context.CancelFunc` 并取消运行。runtime 进入取消流程后发布 `run.cancelled` 事件；如果进程重启导致 cancel func 丢失，当前兼容接口会返回已持久化 run 的当前状态。

## 运行时事件流

事件结构定义在 `domain.Event`：

- `ID`
- `Type`
- `RunID`
- `ConversationID`
- `Payload`
- `CreatedAt`

runtime 通过 `Runtime.publish()` 创建事件：

1. 从 `runConversationIDs` 找到 run 所属会话。
2. 对需要回放的事件调用 `EventLog.AppendEvent()` 持久化。
3. 调用 `events.MemoryBus.Publish()` 推给实时订阅者。

`MemoryBus` 有两类订阅：

- `Subscribe(runID)`：单 run 订阅。
- `SubscribeConversation(conversationID)`：会话级订阅。

会话级 SSE 在建立连接时先调用 `conversationEvents()` 从 store 中按会话聚合所有 run 事件并按时间排序，然后再订阅后续实时事件。

## Agent 之间和公司通讯

agent 之间的消息不是前端直接发 HTTP 给另一个 agent，而是运行时工具调用进入 `gateway.Service`：

- `SendMessageTool` 注入到 runtime 的工具注册表。
- agent 调用工具后，gateway 根据目标执行投递：
  - 私聊：`DeliverAgentMessage`
  - 群聊：`DeliverGroupMessage`
  - 公司通讯：`deliverCompanyMessage`

gateway 的职责：

1. 校验来源和目标员工。
2. 写入目标会话消息。
3. 发布 `agent.message_delivered` 事件。
4. 必要时启动目标 agent 的 run。
5. 创建 `MessageNotice` 未读提醒。

因此，员工之间通信的实时反馈仍然走 SSE；未读红点走 `MessageNotice` 汇总接口。

## 消息提醒通信

消息提醒不是 SSE 事件流的一部分，而是单独的持久化未读账本。

后端：

- `runtime` 在 run 完成、失败、取消时调用 `notices.Service.RunFinished()`。
- `gateway` 在私聊、群聊、公司通讯投递后调用 `notices.Service`。
- `store` 持久化 `MessageNotice`。

前端：

- 初始加载时调用 `GET /api/message-notices/summary`。
- 收到 run 终态或消息投递 SSE 后刷新 summary。
- 用户点开公司通讯、团队管理、员工私聊或群聊时调用 `POST /api/message-notices/read` 标记已读。

设计边界：

- event：运行过程流水，用于回放。
- notice：未读状态账本，用于红点和已读。

## 权限审批通信

权限审批采用“内存控制、持久化记录”的边界。`permissions.InteractiveService` 在内存中保存当前待决请求和 Run 的唤醒通道，store 保存申请快照、最终状态、处理原因和时间。重启不会恢复旧 Run，只会把遗留待审批记录标记为已失效。

前端审批中心使用：

- `GET /api/permissions?state=pending`：待审批。
- `GET /api/permissions?state=handled`：已处理，按处理时间倒序。
- `GET /api/permissions/summary`：全公司待审批数量。

用户决策：

- `POST /api/permissions/{id}/approve`
- `POST /api/permissions/{id}/reject`

审批中心打开、操作完成和页面重新可见时立即刷新；页面可见时低频刷新汇总数量。Composer 不再逐条展示批准、拒绝卡片，只显示待审批数量并跳转到同一个审批中心。

## 项目文件和终端通信

项目文件和终端不是 WebSocket，也不是 SSE：

- 文件树：`GET /api/project-files?workspace_path=...&path=...`
- 新建：`POST /api/project-files`
- 保存：`PUT /api/project-files`
- 删除：`DELETE /api/project-files`
- 终端命令：`POST /api/project-terminal/run`

这些接口都是同步 REST 调用。终端命令当前返回一次性输出，不提供持续流式终端。

## 外部渠道通信

微信渠道在后端内部运行：

1. `channels.NewWeixinPoller(...)` 周期性轮询外部微信服务。
2. `channels.Router` 把外部消息路由到会话和 agent。
3. router 必要时通过 `StartTrackedRun` 启动 runtime。
4. runtime 的 outbound hook 可把 assistant 回复投递回外部渠道。

前端只通过 REST 管理渠道状态：

- 连接：`POST /api/channels/weixin/connect`
- 断开：`POST /api/channels/weixin/disconnect`
- 登录轮询：`POST /api/channels/weixin/poll-login`
- 渠道列表：`GET /api/channels`
- 渠道设置：`GET/PUT /api/channels/settings`

## 静态资源通信

发布构建后，`web/dist` 被 `web/assets.go` 通过 `go:embed` 编入二进制。后端 `registerStaticRoutes` 负责：

- 返回前端入口 HTML。
- 返回 JS/CSS/图片等静态资源。
- 支持单页应用路由 fallback。

开发模式下可用 Vite dev server；前端通过 `VITE_NOCODE_API_BASE` 指向 Go 后端。

## 当前通信特征和约束

- 前端到后端没有 WebSocket，实时更新使用 SSE。
- SSE 是单向的：后端推事件给前端；前端发命令仍用 REST。
- event bus 是内存实时分发，事件回放依赖 store 里的 event log。
- run cancel handler 保存在进程内，进程重启后只能读取 run 持久化状态，不能恢复原 cancel func。
- 权限控制通道和活跃 Run 仍是内存态；权限申请与处理历史已经持久化，重启后旧请求只会失效，不会恢复执行。
- 当前前端主要走 `/api` 兼容路由，`/v1` 路由存在但未完全替代 `/api`。

## 后续整理建议

1. 明确 `/api` 和 `/v1` 的长期边界，避免新功能同时加两套但语义不一致。
2. 给 SSE 事件契约单独建版本化文档，尤其是 `agent.message_delivered` 和 run 终态事件。
3. 如果后续要恢复审批，应新增持久化 `ApprovalRequest`，不要复用 `MessageNotice`。
4. 如果终端需要实时输出，再单独引入 terminal SSE 或 WebSocket，不要混进 run event stream。
5. 对前端 `client.ts` 做领域拆分，例如 conversations、settings、workspace、notices、channels，降低单文件耦合。
