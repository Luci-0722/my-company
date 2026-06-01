# Agent 岗位面试题库

本文用于维护围绕本项目的 Agent 开发、架构和工程化面试题。目标不是背答案，而是把面试官可能追问的问题、当前项目可展示的证据、以及后续要补齐的 TODO 放在一起，方便持续更新。

## 项目定位

推荐把本项目介绍为：

```text
一个可视化、多 Agent、本地代码执行与协作的 Agent OS / Agent 游戏化工作台。
```

不要只说“像素办公室游戏”。更准确的表达是：前端用像素办公室降低 Agent 协作的理解成本，后端核心是 Go 实现的本地 Agent Runtime，包含模型调用、工具调用、权限审批、事件流、持久化、多 Agent 通信和本地项目操作能力。

## 高频问题和建议回答

### 1. 这个项目解决什么问题？

**问题意图**

面试官想判断项目是否只是聊天壳，还是有清晰的 Agent 工程价值。

**建议回答**

这个项目解决的是“本地项目里的多 Agent 协作如何可视化、可控、可回放”的问题。传统 Agent 产品常见问题是过程黑盒、工具调用不可见、权限风险高、长任务中断后难恢复。本项目把 Agent 放进一个像素办公室：用户是老板，Agent 是员工，员工可以被招聘、分工、群聊、私聊，并且能真实读写本地项目、执行命令、调用网页和 MCP 工具。

工程上，后端不是简单转发模型 API，而是自己实现 Agent loop、工具注册、权限服务、事件流和存储边界；前端则把聊天、文件修改、权限审批、运行状态和员工状态集中展示。

**项目证据**

- `internal/runtime` 负责 Agent loop、工具执行、权限、事件和上下文处理。
- `internal/tools` 提供文件、shell、网页、待办和员工通信等工具。
- `internal/permissions` 提供高风险工具审批边界。
- `web/src/components` 承载办公室、聊天、设置、权限和文件修改等界面。

**TODO**

- 补齐 Trace Viewer，让每次 run 能完整回放。
- 补齐 Eval 报告，用数据证明 Agent 能力，而不是只靠演示。

### 2. 为什么不用 LangChain 或 LangGraph？

**问题意图**

面试官想看你是否理解 Agent runtime 的核心机制，而不是只会拼框架。

**建议回答**

这个项目选择自研 runtime，是因为目标是展示和控制 Agent 执行链路：模型输入如何组装、工具调用如何回填、权限等待如何阻塞和恢复、事件如何持久化、前端如何订阅并回放。这些能力如果完全交给上层框架，调试和产品化边界会更难掌控。

项目不是否定 LangChain / LangGraph。它们适合快速编排和生态集成；但这个项目更像一个本地 Agent OS，需要对工具安全、事件语义、权限审批、消息路由和 UI 状态有更细粒度的控制。因此核心 loop 自己实现，MCP 和外部工具作为扩展生态接入。

**项目证据**

- `docs/go-runtime-architecture.md` 说明核心包不依赖 HTTP、SSE、SQLite 或具体模型 SDK。
- `internal/llm` 是模型边界，当前接 OpenAI-compatible Chat Completions streaming。
- `internal/runtime/runtime.go` 自己处理模型轮次、工具结果回填、run 状态和错误。

**TODO**

- 增加更正式的架构图，展示 HTTP/SSE、runtime、store、event bus、tool registry、permissions 的边界。
- 后续可并行增加 Responses API 适配器，但不改变 runtime 内核。

### 3. Agent loop 是怎么跑的？

**问题意图**

这是 Agent 开发岗位的基础问题，会看你是否能讲清一次 run 的完整生命周期。

**建议回答**

一次 run 从用户消息开始。后端加载 conversation、agent 配置和消息历史，创建 run，发布 `run.started`，然后进入模型循环。每轮模型调用会流式返回文本和 tool calls；如果没有 tool calls，就持久化 assistant 消息并结束 run；如果有 tool calls，就执行工具，按模型返回的 tool call 顺序把结果写回消息历史，再进入下一轮模型调用，直到完成、失败、取消或达到限制。

项目支持最大模型轮次、最大工具调用数、总超时和模型重试等限制，避免 Agent 无限循环。工具执行中如果遇到需要审批的工具，会把 run 切到等待权限状态，用户批准后继续。

**项目证据**

- `domain.RunStatus` 定义了 queued、running、waiting_permission、completed、cancelled、failed 等状态。
- `runtime.Limits` 定义了最大轮次、最大工具次数、超时和模型重试。
- `docs/go-runtime-architecture.md` 有第一条运行链路说明。

**TODO**

- Trace Viewer 中补齐每轮 LLM call 的开始、完成、失败事件。
- 在 run trace 中展示本轮工具数量、耗时、错误和 token 消耗。

### 4. 同一轮多个工具调用怎么处理？

**问题意图**

面试官会关注并发执行和模型协议一致性。

**建议回答**

同一轮模型返回多个 tool calls 时，可以并行执行工具来降低总耗时。但消息回填必须按模型原始 tool calls 顺序写入，否则会破坏模型上下文里的 tool_call_id 对应关系，也可能导致下一轮模型理解错误。

因此项目的原则是：执行可以并行，事件可以按开始或完成时间发布，但最终追加到消息历史里的 tool result 要按模型返回顺序稳定排序。

**项目证据**

- `docs/go-runtime-architecture.md` 明确记录“并行执行同一轮 tool_calls，按模型返回的 tool_calls 顺序追加 tool result”。

**TODO**

- Trace Viewer 展示“执行完成顺序”和“回填顺序”，方便解释并发工具调用。
- 为并行工具失败、部分成功、权限等待增加测试用例。

### 5. 工具系统怎么设计？

**问题意图**

面试官会判断你是否有工具抽象、schema、权限和执行上下文意识。

**建议回答**

每个工具实现统一的 `Tool` 接口，暴露 `Spec()` 和 `Execute()`。`Spec` 包含名称、描述、JSON Schema 参数和权限模式；模型只看到工具规格，runtime 负责把模型 tool call 解析成具体工具执行。执行上下文里包含当前 conversation、agent、workspace、runID、代理设置、store 和事件发布函数。

内建工具包括文件读取、写入、编辑、glob、grep、bash、网页搜索、网页抓取、待办列表、员工招聘和消息通信。MCP 工具会按 server 名称加前缀注册进同一套工具表。

**项目证据**

- `internal/tools/tool.go` 定义 `Tool`、`Spec` 和 `Execution`。
- `internal/tools/builtin.go` 注册内建工具。
- `docs/go-runtime-architecture.md` 记录内建工具列表。

**TODO**

- 给工具增加风险等级和审计字段。
- 为 MCP 工具增加 UI 测试调用、schema 展示和岗位授权。

### 6. 权限审批怎么做？full access 是否安全？

**问题意图**

这是生产 Agent 系统的关键问题。面试官会看你是否区分“能跑”和“安全地跑”。

**建议回答**

工具通过 `PermissionMode` 声明默认风险：`none`、`readonly`、`ask`。读文件、grep 这类只读工具默认允许；写文件和 bash 这类高风险工具默认需要人工审批。runtime 在执行 `ask` 工具前创建 permission request，发布权限等待事件，并阻塞等待用户批准或拒绝。

`full_access` 只对本次 run 生效，用于用户明确授权 Agent 完全操作当前工作区的场景。它提高效率，但不应该绕过审计。后续要补齐的方向是：即使 full access，也记录工具调用、风险等级、命令摘要和敏感路径命中情况。

**项目证据**

- `internal/tools/tool.go` 定义权限模式。
- `internal/permissions/service.go` 有人工审批服务。
- 前端支持本轮 `tool_permission_mode`。

**TODO**

- 将权限 pending 状态持久化，避免服务重启后审批丢失。
- 增加 bash 风险分级：只读、写文件、网络、删除、凭据相关。
- 审批弹窗展示中文风险原因，而不是只展示原始命令。
- full access 模式也记录审计日志。

### 7. 文件工具如何保证不越过 workspace？

**问题意图**

面试官在验证安全边界，尤其会问绝对路径、`../`、软链接和 HOME 目录访问。

**建议回答**

项目设计目标是所有文件工具都限制在 workspace 内。正确做法是：先解析 workspace 的绝对路径，再解析目标路径，之后用 `filepath.Rel` 或等价方式确认目标仍在 workspace 下；对软链接还需要明确策略，必要时使用 `EvalSymlinks`。对于敏感文件，例如 `.env`、SSH key、token 配置，即使在 workspace 内也应做风险提示或拦截。

当前项目已有工作区路径解析和文档约束，但这块仍需要做一次严格安全审计，补齐绝对路径逃逸、`../`、软链接和敏感文件测试。

**项目证据**

- `docs/go-runtime-architecture.md` 说明文件路径应限制在 workspace 内。
- `internal/tools/builtin.go` 有路径解析 helper。

**TODO**

- 审计并修复所有文件工具的路径边界。
- 增加 `../`、绝对路径、软链接、HOME 敏感文件的单元测试。
- 对 `.env`、SSH key、token/config 凭据增加风险拦截或审批升级。

### 8. 事件流和 Trace Viewer 有什么区别？

**问题意图**

面试官想看你是否区分实时推送、持久化日志和调试视图。

**建议回答**

事件流是底层事实记录，负责把 run 过程中的模型输出、工具状态、权限等待、文件变化和 run 状态推给前端，也可以持久化回放。Trace Viewer 是面向调试和面试展示的上层视图，会把原始事件整理成可理解的时间线：LLM turn、tool call、permission gate、retry、final answer，并聚合 token、耗时、错误和最终状态。

也就是说，event 是数据源，trace 是解释层。

**项目证据**

- `internal/events` 和 store 的 `AppendEvent` / `ListRunEvents` 支持事件持久化和回放。
- 前端已有聊天和工具卡片，但还没有专门的运行详情页。

**TODO**

- 新增 `GET /api/runs/{runId}/trace`。
- 新增前端“运行详情 / Trace”面板。
- 支持从聊天消息、文件修改卡片、权限弹窗跳转到对应 trace 节点。

### 9. 长任务中服务重启怎么办？

**问题意图**

这是 Durable Execution 问题。面试官会看你是否理解内存状态和持久化状态的区别。

**建议回答**

当前项目已经持久化 conversation、messages、runs 和 events，服务重启后可以回放历史事件。但严格的 Durable Run 还需要继续补齐：运行中当前 agent、模型轮次、已完成 tool call、待执行 tool call、等待中的 permission ID、上下文压缩状态、run 快照都需要持久化。

对于正在执行的 shell 命令，如果进程被杀，通常不能无损恢复，只能标记为中断，并允许用户从失败点重试或复制为新任务。权限等待这类状态则应该可以恢复，因为它本质是一个持久化审批请求。

**项目证据**

- store 已有 run 和 event 持久化接口。
- `internal/permissions.InteractiveService` 当前 pending 请求仍在内存中。

**TODO**

- 增加 `POST /api/runs/{runId}/resume`。
- 增加 `POST /api/runs/{runId}/retry-from`。
- 服务启动时扫描未完成 run，标记为可恢复或已中断。
- 权限审批请求持久化。

### 10. 持久化怎么做？

**问题意图**

面试官想确认你是否把内存态、配置态、运行态、事件态分清楚，以及存储设计是否能支撑回放、恢复和性能。

**建议回答**

项目把持久化放在 `store.Store` 抽象后面，runtime、API 和业务用例只依赖接口，不直接依赖 SQLite 或 JSON 文件。这样核心 Agent loop 不需要关心底层存储实现，只通过 `CreateRun`、`UpdateRun`、`AddMessage`、`AppendEvent`、`SaveSettings` 等接口写入状态。

当前主运行态推荐使用本地 SQLite：`state.db` 保存 conversation、message、run、event、employee、message notice 等运行数据；模型、代理、MCP、渠道等全局配置仍保存到 `config.yaml`。SQLite 表里会保留常用查询字段，例如 conversation_id、run_id、status、created_at，同时把完整领域对象以 JSON 保存到 `value_json`，这样既方便按索引查询，也能降低频繁改表结构的成本。

历史上项目也有 JSONFileStore：配置写 YAML，会话状态按 workspace 和 conversation 拆成 `conversation.json`、`messages.json`、`runs.json`、`events.json`。这个实现适合开发和理解数据结构，但高频事件追加会重写 JSON 文件，性能不适合长流式输出。因此后续默认运行态改成 SQLite，并且流式 `assistant.delta` / `assistant.thinking` 只实时推给前端，不再高频落盘；最终 assistant 消息和关键 run/event 仍会持久化。

需要强调的是：持久化事件不等于 Durable Execution。现在已经能恢复历史会话、消息、run 状态和事件回放，但正在执行的工具、内存中的审批请求、cancel func、运行快照还没有完整持久化，所以服务重启后可以“看见历史”，但还不能对所有中断 run 做无损续跑。

**项目证据**

- `internal/store/store.go` 定义统一持久化接口。
- `internal/store/sqlite.go` 用本地 SQLite 保存 conversations、messages、runs、events、employees、message_notices。
- `internal/store/jsonfile.go` 保留目录型 JSON store，实现配置 YAML 和会话 JSON 文件落盘。
- `docs/frontend-backend-communication-architecture.md` 记录默认 SQLite store 和 SSE/event 的关系。
- `docs/agent-runtime-performance-report.md` 记录 SQLite 事件追加相比 JSON 的性能收益。

**TODO**

- 给面试演示准备一张存储结构图：`config.yaml`、`state.db`、主要表、runtime 写入路径。
- 增加 `run_snapshot` / `approval_requests` 等持久化模型，支撑 Durable Run。
- 为 SQLite schema 增加更明确的版本记录和显式升级策略；继续遵守不做旧数据自动迁移的项目约束。
- 在 Trace Viewer 中基于 `events` 和 `runs` 聚合出可查询的 run trace。
- 补充一条端到端测试：创建会话、跑 run、重启 store、验证 messages/runs/events/notices 可恢复。

### 11. 为什么用 SQLite，而不是继续用 JSON 或上 Postgres？

**问题意图**

面试官想看你是否能根据产品形态选择存储，而不是盲目追求复杂技术栈。

**建议回答**

这个项目是本地优先的单机 Agent 工作台，用户下载一个可执行程序就能跑，不希望额外部署数据库服务。SQLite 很适合这个场景：它是进程内嵌入式数据库，只有一个本地 `state.db` 文件，没有服务端运维成本，同时支持事务、索引、WAL 和 SQL 查询。

最开始用 JSON store 的好处是简单透明，方便开发时直接看 `conversation.json`、`messages.json`、`runs.json`、`events.json`。但 Agent runtime 有一个明显特点：事件很多，尤其是模型流式输出、工具状态、权限等待、文件变化。JSON 文件存储在追加事件时容易反复读写整个会话文件，长任务下性能和内存分配都不理想。项目后面做过性能报告，SQLite 事件追加相比 JSON 明显更快，也更稳定。

不用 Postgres 的原因是当前产品不是多人在线 SaaS，而是本地单用户工作台。引入 Postgres 会增加安装、配置、升级和备份复杂度，反而伤害“下载即用”的体验。后续如果要做团队版或云端多用户版，可以保留 `store.Store` 接口，把底层实现替换成 Postgres；但现阶段 SQLite 是功能、性能和部署复杂度之间最均衡的选择。

**项目证据**

- `README.md` 说明项目本地优先，状态保存在用户 HOME 下。
- `internal/store/sqlite.go` 使用本地 SQLite 文件保存运行态。
- `internal/store/jsonfile.go` 保留 JSON store，证明存储层不是和 runtime 强耦合。
- `docs/agent-runtime-performance-report.md` 记录 JSON 事件追加和 SQLite 事件追加的性能差异。

**TODO**

- 在文档里补一张 JSON store 到 SQLite store 的演进图。
- 在面试演示中准备一句关键结论：SQLite 不是为了炫技，而是为了本地部署和高频事件追加。
- 如果未来做云端版，新增 PostgresStore，但保持 runtime 只依赖 `store.Store` 接口。

### 12. 多 Agent 协作现在做到什么程度？

**问题意图**

面试官会判断多 Agent 是真实协作，还是多个角色 prompt 的包装。

**建议回答**

当前项目已经有团队、员工、岗位、招聘、群聊、私聊和消息路由。员工有不同岗位、权限角色、模型配置和像素形象；员工之间可以广播消息，也可以按姓名定向沟通。这让多 Agent 不只是多个 system prompt，而是有会话参与者、通信边界和团队管理的概念。

但现在主要还是自由协作。后续要把它升级成确定性 workflow，例如“老板提交需求 -> 计划员工拆解 -> 工程员工修改 -> Review 员工审查 -> QA 员工测试 -> 老板验收”。每个节点要有输入输出、成功条件、失败分支和人工审批点。

**项目证据**

- `internal/domain` 定义员工、团队、会话参与者和权限角色。
- `internal/tools` 有招聘和消息通信工具。
- 前端有团队主页、员工管理和像素办公室。

**TODO**

- 增加 workflow 定义模型。
- workflow run 状态持久化。
- 前端用看板或流程图展示节点状态。
- 支持节点失败后返工到指定节点。

### 13. 怎么评估 Agent 做得好不好？

**问题意图**

Agent 岗位会非常关注 eval。没有 eval 的项目容易被认为只是 demo。

**建议回答**

应该用一套本地 coding eval 任务集评估。每个任务包含初始仓库或 fixture、用户需求、期望修改点、评分脚本、超时和工具权限策略。运行后记录是否成功、是否通过测试、耗时、token 成本、工具调用次数和失败原因分类。

这个项目目前还缺正式 eval，但已经在 TODO 中把它列为高优先级。补齐后，可以比较不同模型、不同 agent prompt、不同工具策略对成功率和成本的影响。

**项目证据**

- `docs/agent-job-readiness-todo.md` 已列出 Coding Agent Eval 方向。

**TODO**

- 新增 `evals/` 目录。
- 第一批至少 20 个可重复运行的 coding eval 任务。
- 一条命令跑完整评测并输出 JSON/Markdown 报告。
- 前端增加“员工绩效评测”页面。

### 14. 上下文窗口和 token 成本怎么处理？

**问题意图**

面试官会看你是否考虑长上下文、工具结果膨胀和成本控制。

**建议回答**

项目里已经有 microcompact 和 autocompact 的方向：工具结果可以在模型调用前裁剪，长对话可以做自动摘要压缩。后续 trace 中应展示 prompt token、completion token、上下文窗口占用和压缩事件，让用户知道为什么压缩、压缩前后省了多少上下文。

成本控制不只是截断文本，还要在工具层限制输出大小，例如 grep、read、bash 输出都应该有限制，并把截断信息反馈给模型。

**项目证据**

- `runtime.Run` 中有 token ledger、microcompact、autocompact 相关结构。
- 文件读取和工具输出已有大小限制。

**TODO**

- Trace Viewer 展示 token 和上下文窗口占用。
- 在办公室状态中提示“上下文接近上限”。
- 评测报告中记录 token 成本和压缩次数。

### 15. MCP 在项目里扮演什么角色？

**问题意图**

面试官想知道你是否理解工具生态和标准协议。

**建议回答**

MCP 是项目的外部工具生态入口。内建工具解决基础文件、shell、网页和通信能力；MCP 让用户可以接入第三方工具或本地服务。后端加载已启用的 MCP server，执行 initialize 和 tools/list，把远端工具按 `{server}__{tool}` 的名称加入 runtime 工具表，模型调用时再转成 MCP `tools/call`。

现在 MCP 更像配置能力，后续要补管理台：展示工具清单、input schema、连接诊断、测试调用和岗位授权。

**项目证据**

- 设置接口已保存 MCP 配置。
- runtime 可以把 MCP 工具加入工具表。

**TODO**

- 前端支持新增、编辑、启用、禁用 MCP server。
- 后端支持列出 MCP server 工具清单和 input schema。
- 支持 UI 中测试一次 MCP 工具调用。
- 支持给不同岗位配置可用 MCP 工具。

### 16. 你怎么处理模型供应商差异？

**问题意图**

面试官会看模型适配层是否清晰，以及是否了解 OpenAI-compatible 生态的差异。

**建议回答**

项目把模型访问隔离在 `internal/llm`。主进程使用 configured client，根据设置中的 provider、base URL、API key 和 model 路由到真实接口。当前优先接 OpenAI-compatible Chat Completions streaming，因为它足够透明，便于自己控制 agent loop 和工具回填。

供应商差异通过适配器消化，例如 DeepSeek 这类 reasoning 模型会返回扩展字段 `reasoning_content`，项目把它作为 assistant thinking 事件推给前端，并保存到消息上，后续工具回填和多轮对话可以继续带回模型。

**项目证据**

- `internal/llm/openai` 是 OpenAI-compatible 适配。
- `internal/llm/configured` 是模型路由器。
- `docs/go-runtime-architecture.md` 记录 reasoning content 的处理方式。

**TODO**

- Trace 中记录 provider、model、reasoning effort。
- 增加 Responses API 或其他供应商原生 API 适配器。
- 对不同供应商的工具调用、流式输出和错误格式增加兼容测试。

### 17. 前端像素办公室和 Agent 状态有什么关系？

**问题意图**

面试官会判断游戏化是否只是装饰。

**建议回答**

像素办公室的价值不是装饰，而是把 Agent 系统的状态可视化。员工状态应该真实映射 Agent 执行状态，例如规划中、调工具、等权限、跑测试、失败重试、完成。办公室事件也应该映射工程事件，例如测试失败、上下文接近上限、工具被拒绝、成本超预算、workflow 阻塞。

当前前端已经有员工形象和工作状态，但工程事件和办公室反馈还需要更强绑定。后续要让用户不看日志也能知道系统卡在哪里。

**项目证据**

- `web/src/components/PixelOfficeScene.tsx` 和 `web/src/components/pixel-office/officeScene.ts` 承载办公室展示。
- `docs/agent-job-readiness-todo.md` 已记录游戏化增强方向。

**TODO**

- 员工状态真实映射 runtime 状态。
- 办公室事件映射测试失败、权限等待、上下文上限、成本超预算等工程事件。
- 员工成长使用 eval 指标驱动。

## 面试展示顺序建议

1. 先用 30 秒讲定位：这是本地 Agent Runtime + 可视化多 Agent 工作台。
2. 再用 1 分钟讲架构：HTTP/SSE -> session/agent -> runtime -> LLM/tools/store/events/permissions。
3. 演示一条任务：提交需求、Agent 读文件、改文件、等待审批、完成并展示 diff。
4. 主动指出短板：Trace、Durable Run、Eval、Policy Engine 正在补。
5. 最后强调工程取舍：自研 runtime 是为了可观测、可控、安全和可恢复。

## 待完善总表

| 优先级 | 方向 | 当前缺口 | 面试价值 |
| --- | --- | --- | --- |
| P0 | Trace Viewer | 事件已有，但缺统一 trace API 和运行详情页 | 最直观展示 Agent 执行过程 |
| P0 | 工具安全 / Policy Engine | 权限有基础，但缺风险分级、敏感路径、审计日志 | 证明能做生产级 Agent |
| P1 | Coding Agent Eval | 缺任务集、评分脚本和报告 | 用数据证明能力提升 |
| P1 | Durable Run | run/event 可持久化，但执行快照和权限等待不可恢复 | 回答长任务可靠性 |
| P2 | MCP 管理台 | 有配置和加载，缺工具清单、测试调用和岗位授权 | 展示工具生态能力 |
| P2 | 多 Agent Workflow | 有自由协作，缺确定性流程和失败分支 | 展示多 Agent 编排能力 |
| P3 | 游戏化工程反馈 | 办公室状态和工程事件绑定不够强 | 让产品特色服务工程可解释性 |

## 后续维护规则

1. 每次遇到新的面试问题，按“问题意图、建议回答、项目证据、TODO”四段补充。
2. 如果某个 TODO 已完成，要把回答从“计划做”改成“已经实现”，并补上文件路径或演示方式。
3. 避免只写概念答案；每个答案都尽量绑定到项目代码、文档或可演示功能。
4. 和 `docs/agent-job-readiness-todo.md` 保持一致：本文负责面试问答，TODO 文档负责建设路线图。
