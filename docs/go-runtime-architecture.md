# Go Runtime 架构

## 目标

构建一个小而清晰的 Go agent runtime，不依赖 LangChain 或 LangGraph。核心 runtime 自己负责 agent loop、消息协议、工具执行、权限流、事件生成和持久化边界。

## 非目标

第一阶段不追求兼容旧 Python 后端或旧 Web 前端协议。这个仓库作为新项目推进，优先保证 Go 代码结构、领域模型和 runtime 内核足够干净。

## 边界

核心包不应该依赖 HTTP、SSE、SQLite 或具体 OpenAI SDK 细节。这些都属于适配层。

```text
HTTP/SSE API
  -> Runtime
    -> LLM Client
    -> Tool Registry
    -> Event Publisher
    -> Store
```

## 第一条运行链路

```text
加载 conversation 和 messages
  -> 创建 run
  -> 发布 run.started
  -> 流式调用模型
  -> 发布 assistant.delta
  -> 如果模型请求工具，并行执行同一轮 tool_calls
  -> 按模型返回的 tool_calls 顺序追加 tool result
  -> 继续模型循环直到没有工具调用
  -> 持久化 assistant message
  -> 发布 assistant.completed
  -> 发布 run.completed
```

## 初始包结构

```text
internal/domain   稳定领域类型。
internal/runtime  Agent runtime 入口和 loop。
internal/llm      模型适配器接口。
internal/tools    工具接口和注册表。
internal/events   事件发布和回放契约。
internal/store    持久化契约。
internal/api      HTTP API 和 SSE 输出。
internal/permissions 工具授权边界。
```

`internal/api/server.go` 只保留 Server 状态和构造函数；HTTP 路由集中放在 `routes.go`，具体处理函数按职责拆到 `handlers_*.go`，避免兼容接口继续增长时把入口文件变成巨型文件。

## 模型适配

`internal/llm` 是 runtime 的模型边界。当前实现包含：

- `llm.FakeClient`：仅用于 runtime 单元测试，不作为主进程默认模型。
- `llm/openai.Client`：使用 OpenAI Chat Completions streaming 实现文本流和 function tool calls。
- `llm/configured.Client`：主进程使用的模型路由器，每次请求按持久化 settings 中的 `provider/model` 解析 provider、base URL 和 API key，再调用真实 OpenAI-compatible 接口。

虽然 OpenAI 官方已经提供更高层的 Responses API，但当前 runtime 自己掌控 agent loop 和工具回填，因此先使用更底层、行为更透明的 Chat Completions streaming 适配器。后续可以并行增加 Responses 适配器，不影响 runtime 内核。

主进程不再提供 fake 模型成功路径。没有配置 API key 或 provider 不存在时，run 会明确失败并把错误展示给前端。OpenAI、DeepSeek、GLM/智谱等 OpenAI-compatible provider 都通过前端保存的 provider 配置访问；`baseUrl` 会先裁剪到供应商基地址，再拼接 `/chat/completions`。

OpenAI-compatible streaming 适配器会识别供应商扩展字段 `reasoning_content`，将其作为 `assistant.thinking` 推给前端，并保存在 assistant 消息上。后续工具回填或多轮对话会把该字段带回模型，满足 DeepSeek thinking 模式对推理内容回传的要求。

启动时如果 Go JSON 状态仍是全新默认模型配置，后端会尝试导入 Python NoCode 的 `.nocode/config.yaml`，读取 `providers`、`default_model`、`temperature` 和 `max_tokens`。默认发现顺序是当前项目 `.nocode/config.yaml`、相邻的 `../nocode_agent/.nocode/config.yaml`，以及用户目录 `$HOME/.nocode/config.yaml`。导入只发生在默认空配置上，避免覆盖已经在 Go 前端里保存过的设置。

## 内建工具

第一批内建工具包含：

- `echo`：原样返回文本，用于验证工具链路。
- `list_dir`：列出工作区内目录，支持 `recursive` 和 `max_entries`。
- `read`：兼容 Python 后端工具名，读取工作区内文本文件并返回带行号的范围。
- `read_file`：Go 早期工具名，读取工作区内文本文件，并限制输出长度。
- `write`：兼容 Python 后端工具名，覆盖写入工作区内文本文件，权限模式为 `ask`。
- `write_file`：Go 早期工具名，写入工作区内文本文件，权限模式为 `ask`。
- `edit`：兼容 Python 后端工具名，基于精确文本匹配编辑文件，权限模式为 `ask`。
- `glob`：兼容 Python 后端工具名，在工作区内执行 glob 搜索，按修改时间降序返回路径。
- `grep`：兼容 Python 后端工具名，优先调用跨平台的 `ripgrep`/`rg` 在工作区内搜索文本，支持 `content`、`files_with_matches` 和 `count` 输出模式；如果本机没有安装 `rg`，会回退到 Go 内置搜索实现。Windows 下会把 `rg` 返回的反斜杠路径规范化为 `/`。
- `bash`：兼容 Python 后端工具名，在工作区执行 shell 命令，权限模式为 `ask`。
- `shell`：Go 早期工具名，在工作区执行 shell 命令，权限模式为 `ask`。
- `web_search`：兼容 Python 后端工具名，通过 DuckDuckGo HTML 搜索返回结果摘要。
- `web_fetch`：兼容 Python 后端工具名，抓取网页并清理为纯文本。
- `todo_write`：兼容 Python 后端工具名，更新当前 run 的待办列表。
- `todo_read`：兼容 Python 后端工具名，读取当前 run 的待办列表。

所有文件路径都会被限制在 workspace 内，防止工具越过工作区边界。

## 权限系统

工具通过 `PermissionMode` 声明默认风险级别：

- `none`：无需授权。
- `readonly`：只读工具，默认允许。
- `ask`：高风险工具，执行前必须经过 `permissions.Service`。

runtime 在执行 `ask` 工具前会先发布 `tool.permission_required` 事件，事件内包含 `permissionId`，然后调用权限服务阻塞等待审批结果。HTTP API 暴露待审批列表、批准和拒绝操作。

前端发送 run 时可以携带 `tool_permission_mode`。`default` 会保留人工审批；`full_access` 仅对本次 run 生效，会自动允许 `ask` 工具，适合用户明确希望 Agent 完全访问工作区的场景。

同一轮模型返回的多个工具调用会并行执行，`tool.started` 会按模型返回顺序发布。工具执行完成后，runtime 会按原始 `tool_calls` 顺序写入 tool result 消息，再继续下一轮模型调用，避免并行完成顺序破坏模型协议上下文。

## 环境变量

```text
NOCODE_HOST              HTTP 监听地址，默认 127.0.0.1
NOCODE_PORT              HTTP 监听端口，默认 8765
NOCODE_MODEL             默认模型，格式 provider/model，默认 openai/gpt-5.4
NOCODE_CONFIG_PATH       Python NoCode .nocode/config.yaml 路径，默认自动发现
NOCODE_STATE_PATH        JSON 状态文件路径，默认 .nocode/state.json
NOCODE_MAX_ITERATIONS    单次 run 最大模型轮次，默认不限制
NOCODE_MAX_TOOL_CALLS    单次 run 最大工具调用数，默认不限制
NOCODE_RUN_TIMEOUT       单次 run 超时时间，默认不限制
NOCODE_API_KEY           通用模型 API key fallback
OPENAI_API_KEY           OpenAI API key
DEEPSEEK_API_KEY         DeepSeek API key
ZHIPU_API_KEY            GLM/智谱 API key
DASHSCOPE_API_KEY        DashScope API key
BAILIAN_API_KEY          百炼 API key
ANTHROPIC_API_KEY        Anthropic API key
```

## 本地启动

开发时可以在 Go 项目根目录执行：

```bash
go run ./cmd/nocode
```

服务会启动 Go 后端并使用已构建的内嵌前端。默认访问地址是 `http://127.0.0.1:8765/`。

常用覆盖项：

```bash
NOCODE_PORT=18765 go run ./cmd/nocode
NOCODE_CONFIG_PATH=/path/to/.nocode/config.yaml go run ./cmd/nocode
```

## 初始 HTTP 契约

第一版 API 同时提供两层：

- `/v1`：Go runtime 的新契约。
- `/api`：旧 Python Web 前端兼容契约，用于逐步替换后端时保持现有 React 前端可运行。

```text
GET  /health
GET  /v1/conversations
POST /v1/conversations
GET  /v1/conversations/{conversationId}
POST /v1/conversations/{conversationId}/messages
POST /v1/runs
GET  /v1/runs/{runId}/state
GET  /v1/runs/{runId}/events
GET  /v1/runs/{runId}/events?stream=false
POST /v1/runs/{runId}/cancel
GET  /v1/permissions
POST /v1/permissions/{permissionId}/approve
POST /v1/permissions/{permissionId}/reject
```

权限审批也暴露旧前端兼容 REST 入口：

```text
GET  /api/permissions
POST /api/permissions/{permissionId}/approve
POST /api/permissions/{permissionId}/reject
```

当工具进入人工审批时，run 状态会切换为 `waiting_permission`；审批完成后恢复 `running` 并继续执行。

`POST /v1/runs` 会立即返回 `runId`，runtime 在后台执行。客户端随后通过 `/v1/runs/{runId}/events` 订阅 SSE；服务端会先回放已有事件，再推送后续事件。

事件会写入持久化 store。服务重启后，客户端仍可以通过 `GET /v1/runs/{runId}/events?stream=false` 获取历史事件，也可以重新连接 SSE 获取已有事件回放。

旧前端创建会话时会校验 `agent_type`：`main` 永远可用，其他类型必须能从工作区、用户或内置 agent 定义中发现。

## 旧前端兼容层

当前已覆盖旧前端主链路：

```text
GET    /api/conversations
POST   /api/conversations
GET    /api/conversations/{conversationId}
PATCH  /api/conversations/{conversationId}
DELETE /api/conversations/{conversationId}
POST   /api/conversations/{conversationId}/messages
POST   /api/conversations/{conversationId}/runs
POST   /api/runs/{runId}/cancel
GET    /api/runs/{runId}/events?after=0
```

兼容层会把 Go domain payload 转成旧前端需要的字段，例如 `threadId`、`agentType`、`workspacePath`、扁平化的 `assistant.delta.text` 和 `tool.completed.resultSummary`。

SSE 推送使用兼容后的事件名和 payload。比如 runtime 内部的 `tool.failed` 会以旧前端已监听的 `tool.completed` 事件推送，并通过 `resultSummary` 标记错误，避免前端工具卡片停留在运行态。

`write_file` 成功后会发布 `file.changed`，包含 `toolCallId`、`changeType`、`summary` 和 unified diff 预览，供旧前端文件变更面板展示。

以下 settings 接口已经接入 JSON store 持久化：

```text
GET/PUT /api/settings/model
GET/PUT /api/settings/proxy
GET/PUT /api/settings/mcp
```

保存模型设置后，新的默认模型会同步到 runtime 后续 run。模型 API key 只用于判断 `apiKeyConfigured`，兼容层响应不会回显明文 key。

保存 MCP 设置后，Go 后端会加载已启用的 stdio、HTTP 和 SSE MCP server，执行 `initialize` 和 `tools/list`，并把远端工具按 `{server}__{tool}` 名称加入 runtime 工具表。模型调用 MCP 工具时，后端会通过 stdio framing、HTTP JSON-RPC 或 SSE endpoint + message event 执行 `tools/call`。

以下模型列表接口已经接入 OpenAI-compatible、Anthropic 和本地 Ollama 风格探测：

```text
GET  /api/settings/models
POST /api/settings/models/fetch
```

`POST /api/settings/models/fetch` 会根据 `base_url` 调用供应商模型列表接口，并返回旧前端 `ModelOption` 结构。`GET /api/settings/models` 会优先返回当前默认模型；如果已保存 `baseUrl`，会尝试拉取远端模型并静默忽略拉取失败。

以下目录发现接口已经接入真实扫描：

```text
GET /api/skills
GET /api/agent-options
```

`/api/skills` 会扫描工作区向上的 `.nocode/skills/*/SKILL.md`、`~/.nocode/skills/*/SKILL.md` 和可选内置 `bundled_skills`。响应包含 `name`、`label`、`description`、`source`、`sourceLabel`、`userInvocable`、`disableModelInvocation`。

`/api/agent-options` 会返回默认 `main`，并扫描可选内置 `bundled_agents`、`~/.nocode/agents/**/*.md` 和工作区向上的 `.nocode/agents/**/*.md`。Agent markdown 需要 frontmatter 中的 `name` 和 `description`，正文为空的定义会被忽略。运行时也会读取 `when_not_to_use`、`allowed_tools` 和 `disallowedTools`，用于控制子代理工具边界。

当会话 `agentType` 不是 `main` 时，runtime 会查找对应 agent 定义，并把 markdown 正文作为 root agent system prompt 注入模型请求。

Runtime 内建 `delegate_agent` 工具，主模型可以传入 `agent_type` 和 `task` 启动一个子代理模型调用。执行过程会发布旧前端已支持的 `subagent.started`、`subagent.thinking`、`subagent.delta`、`subagent.tool_started`、`subagent.tool_completed`、`subagent.completed` 或 `subagent.cancelled` 事件，并把子代理总结作为工具结果返回主 agent。Go 子代理内部也会运行一个小型 agent loop：模型只能调用 `none` 或 `readonly` 工具，工具结果回填给子代理模型继续推理；`ask`/高风险工具不会暴露给子代理，即便模型强行请求也会被 runtime 拒绝。

Go 后端自带 Python 版迁移过来的内置子代理：`Explore`、`Plan`、`general-purpose` 和 `verification`。`agent_type` 查找支持大小写不敏感匹配，因此模型传 `Explore` 或 `explore` 都会解析到内置探索代理，除非项目或用户级 agent 定义覆盖了同名 ID。

Runtime 会在模型请求前扫描当前 workspace 的可调用技能，并注入一条 system 消息列出技能摘要。内建工具 `invoke_skill` 会按技能名加载 `SKILL.md` 正文，返回 `[skill: name]`、可选 allowed tools 提示、调用参数和技能内容。`/api/skills` 与 runtime 都会过滤 `user_invocable=false` 或 `disable_model_invocation=true` 的技能。

模型适配器会请求流式 usage，runtime 收到 token 统计后会发布 `runtime.token_usage` 事件，payload 使用旧前端已有字段：`input_tokens`、`output_tokens`、`cache_read_input_tokens`、`context_window`、`tokens_left`、`tokens_left_percent`。

模型调用失败会按 runtime 限制进行轻量重试，并发布旧前端已有的 `run.retrying` 事件，包含 `message`、`attempt`、`maxRetries` 和 `delay`。

Runtime 已接入 Python 版 Layer 1 microcompact 策略：模型调用前会按上下文窗口百分比估算消息规模，裁剪旧的可压缩工具结果内容，保留最近工具结果完整，并在收益不足或没有可裁剪内容时停用当前 runtime 实例的微压缩。裁剪只影响发送给模型的上下文，不改变前端事件协议。

Runtime 也接入了 auto-compact 的事件和模型上下文替换链路：达到阈值时会发布 `runtime.auto_compact_start`，把早期消息压成启发式摘要并保留最近消息，然后发布 `runtime.auto_compact_done`，payload 包含 `strategy`、`pre_tokens`、`post_tokens` 和 `files_restored`。当前 Go 版先使用本地启发式摘要，后续可继续替换为 Python 版的 LLM 总结和 Session Memory 策略。

以下工作区接口已经接入真实实现：

```text
GET  /api/workspace-options
POST /api/workspace-options/pick-directory
```

`/api/workspace-options` 会返回当前工作目录和历史会话里出现过的 workspacePath。`pick-directory` 在 macOS 下通过系统目录选择器返回绝对路径；非 macOS 环境返回 `null`。

以下通道接口已经接入可持久的连接状态：

```text
GET  /api/channels
POST /api/channels/weixin/connect
POST /api/channels/weixin/disconnect
POST /api/channels/weixin/poll-login
```

Go 版当前支持两种微信连接方式：传入 `bot_token` 时直接置为 connected；未传 token 时会调用 iLink `get_bot_qrcode` 获取二维码，前端继续通过 `poll-login` 调用 iLink `get_qrcode_status` 轮询，确认后把返回的 bot token 保存到 JSON store。渠道 API 响应会剥离内部 `session`，不会向前端回显 bot token。

通道状态中已经加入 Python 版 `ChannelStore` 对应的两类持久数据：`bindings` 保存外部聊天和本地 conversation 的绑定，`seenMessages` 保存已处理的外部消息 id 用于去重。后续微信消息轮询接入时，会基于这两个结构把外部消息稳定路由到同一个本地会话，并避免重复触发 run。

微信 iLink `getupdates` 协议已经接入客户端边界：后端会携带 bot token 和 `get_updates_buf` POST 到 `/ilink/bot/getupdates`，解析用户文本消息，过滤机器人消息，并识别 `errcode=-14` 的登录失效状态。游标会继续保存在微信连接 session 中，供后续轮询循环复用。

通道路由器已经接入 Go runtime：解析后的 `ChannelMessage` 会先用 `seenMessages` 去重；未绑定的外部聊天会创建本地 conversation 并写入 `bindings`；随后写入 user message 并异步启动 runtime run。重复外部聊天会复用同一个本地 conversation。

微信轮询服务已经接入主进程和设置接口：服务启动时如果 JSON store 中已有 bot token，会自动恢复 `getupdates` 监听；微信 connect 或二维码确认登录后会启动轮询；disconnect 会停止轮询。每轮成功拉取后会保存 `get_updates_buf` 游标，登录失效时会把微信连接状态改回 disconnected。

微信出站回复已经接入 runtime：入站消息路由时会把最近一次 `context_token` 保存到 `bindings`；assistant 最终消息持久化后，runtime 会调用出站 hook，按 conversation 查找通道绑定，并通过 iLink `/ilink/bot/sendmessage` 把文本回复发回微信。出站投递失败不会把本地 run 判失败，行为与 Python 版一致。
