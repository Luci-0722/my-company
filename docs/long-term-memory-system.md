# 长期记忆系统总览

本文整理当前长期记忆系统的设计原理、数据结构、运行链路、搜索召回、治理规则、评价指标和对应代码位置，用于后续评审和继续迭代。

## 目标

长期记忆系统的目标不是把上下文简单压缩成一段摘要，而是为每个员工维护一本可追溯、可回忆、可治理的个人 Markdown 记忆书。

核心要求：

- 每个员工有独立的个人记忆，不做跨会话共享。
- 原始消息是最高优先级证据源，每条消息需要进入 SQLite 原始消息归档。
- Markdown 记忆不是平铺笔记，而是带链接的记忆图。
- 记忆按层级组织：当前头脑、主题、事件、事实、技能、证据。
- recall 是只读回忆，不能修改记忆。
- run 结束后评价 recall 对当前 run 的影响，并推动记忆治理。
- 前端需要能查看记忆文件、记忆历程、记忆图谱和 raw 证据。

## 总体架构

```mermaid
flowchart TD
    A["主 Agent run"] --> B["SQLite messages"]
    B --> C["raw_memory_messages 原始证据归档"]
    A --> D["DefaultContextManager.ModelMessages"]
    D --> E{"token 达到压缩阈值?"}
    E -- "否" --> F["原上下文进入模型"]
    E -- "是" --> G["DefaultContextCompressor"]
    G --> H["Memory Agent organize"]
    H --> I["memory/ Markdown 记忆图"]
    H --> J["<memory> 当前头脑消息"]
    J --> F
    F --> K["主 Agent 可调用 recall(query)"]
    K --> L["Memory Agent recall 只读回忆"]
    L --> I
    L --> C
    L --> M["recall result"]
    M --> N["run 内 recall 记录"]
    A --> O["FinishRunContext"]
    O --> P["Memory Agent impact review"]
    P --> I
    P --> Q["history 记录 + governance"]
```

架构分层：

- `internal/memory`：长期记忆的纯能力、算法和规则，不依赖 runtime。
- `internal/memoryruntime`：把 Memory Agent 接到现有 Runtime 上，复用已有 agent、tool、LLM、store 机制。
- `internal/runtime`：决定何时压缩、如何注入 `<memory>`、如何提供 `recall` 工具和 run 结束评价。
- `internal/store`：保存消息、raw message 归档、embedding cache。
- `internal/api` 与 `web/src/components/EmployeeManagementPanel.tsx`：给前端员工管理页展示记忆。

## 存储结构

### Markdown 记忆书

每个员工的记忆目录位于：

```text
~/.nocode/conversations/<conversation_id>/agents/<agent_id>/memory/
```

对应代码：

- `internal/memory/path.go`：计算员工记忆工作区路径。
- `internal/memory/graph.go`：创建 `memory/` 初始图结构。
- `internal/memoryruntime/agent.go`：organize 阶段使用该路径。
- `internal/memoryruntime/recall.go`：recall 阶段使用该路径。
- `internal/memoryruntime/review.go`：impact review 阶段使用该路径。

当前目录结构：

```text
memory/
  index.md
  current.md

  topics/
    people.md
    work.md
    preferences.md
    communication.md
    relationships.md
    project-rules.md
    memory-architecture.md

  episodes/

  facts/
    user-preferences.md
    project-rules.md
    collaboration-rules.md
    memory-current-head.md

  skills/
    chinese-comments-and-docs.md
    frontend-qa-workflow.md
    memory-graph-maintenance.md

  history/
    2026-06.md

  archive/
    dormant.md
    superseded.md
```

### 节点类型

| 类型 | 目录 | 含义 | 是否直接进入主上下文 |
| --- | --- | --- | --- |
| `current` | `current.md` | 当前头脑，保留当前任务、已确定、待确认、短期痕迹、回忆线索 | 是，压缩后通过 `<memory>` 注入 |
| `index` | `index.md` | 记忆图入口和导航 | 否 |
| `topic` | `topics/` | 上层主题索引，例如人、工作、偏好、项目规则 | 否 |
| `episode` | `episodes/` | 发生过的一段事情，有时间、参与者、过程和结果 | 否 |
| `fact` | `facts/` | 沉淀事实、偏好、规则或经验 | 按 recall 进入 |
| `skill` | `skills/` | 可复用做法，未来可转成真正 skill | 按 recall 进入 |
| `history` | `history/` | organize、recall、impact review、validation、governance 过程记录 | 前端展示 |
| `archive` | `archive/` | dormant、superseded 等低活跃或过期索引 | 搜索默认过滤 |
| `raw` | SQLite | 原始消息证据，不是 Markdown 文件 | 按 id 精读 |

### 状态维度

状态由 Markdown 元数据行表示，例如：

```md
状态：active
```

当前支持的状态在 `internal/memory/governance.go`：

- `active`：当前可用记忆。
- `candidate`：候选记忆，证据不足或尚未沉淀。
- `conflicted`：存在冲突，但仍可搜索，需要提示不确定。
- `superseded`：已被新记忆取代，搜索默认过滤。
- `stale`：过期记忆，搜索默认过滤。
- `misleading`：误导性记忆，搜索默认过滤。
- `dormant`：低活跃休眠记忆，搜索默认过滤。

## 原始消息证据

SQLite 中有两张相关表：

- `messages`：当前会话消息视图。
- `raw_memory_messages`：长期记忆使用的原始消息归档。

表结构在 `internal/store/sqlite.go`：

```sql
CREATE TABLE IF NOT EXISTS raw_memory_messages (
  id TEXT PRIMARY KEY,
  conversation_id TEXT NOT NULL,
  agent_id TEXT NOT NULL,
  role TEXT NOT NULL,
  run_id TEXT NOT NULL,
  value_json TEXT NOT NULL,
  archived_at TEXT NOT NULL,
  created_at TEXT NOT NULL
)
```

写入链路：

- `SQLiteStore.AddMessage` 写入 `messages` 后调用 `archiveRawMemoryMessage`。
- `archiveRawMemoryMessage` 使用 `INSERT OR IGNORE` 写入 `raw_memory_messages`，同一个 message id 不重复覆盖。
- `MemoryStore` 测试实现用普通 `messages` 模拟 raw archive。

读取链路：

- `ListRawMemoryMessages(ctx, conversationID)`：列出某个会话的 raw archive。
- `ReadRawMemoryMessages(ctx, conversationID, agentID, messageIDs)`：按当前员工作用域精确读取 message id。
- Memory Agent 工具 `read_raw_messages` 只接受 `message_ids`，不让模型选择 `agent_id`。

注意点：

- `ReadRawMemoryMessages` 会按 `conversation_id + agent_id + message_id` 收口，符合个人记忆作用域。
- `ReplaceMessagesFrom` 当前会删除 cutoff 之后的 `raw_memory_messages` 再插入替代消息。这和“所有新增 message 必须严格保存”的最终目标存在语义张力，后续如果要做到真正不可变 raw archive，需要单独改这条链路。

## Memory Agent

Memory Agent 是每个员工配套的记忆管理员，不是新 runtime。它复用现有 `agent.New`、Runtime、LLM、tool registry。

对应代码：

- `internal/memory/service.go`：定义 `Service` 端口。
- `internal/memoryruntime/agent.go`：organize 模式。
- `internal/memoryruntime/recall.go`：只读 recall 模式。
- `internal/memoryruntime/review.go`：recall impact review 模式。
- `cmd/nocode/main.go`：把 `memoryruntime.RuntimeBackedMemoryAgent` 挂到 Runtime。

### organize 模式

触发点：

- `DefaultContextManager.ModelMessages` 每次模型调用前计算 token。
- token 达到 `contextWindow * TriggerTokenPercent` 时调用 `DefaultContextCompressor.Compress`。
- 当前默认触发比例是 `0.50`，在 `internal/runtime/context_manager.go`。
- `Compress` 当前只执行 `memoryAgentMessages`，auto compact 和 micro compact 已不在默认链路里。

输入内容：

- 被切出的 older messages。
- 每条消息渲染 `message_id`、`role`、`created_at`、tool result、tool calls、文本片段。
- 代码在 `renderMemoryAgentInput` 和 `renderMemoryAgentInputMessage`。

处理方式：

- Memory Agent 使用 `read`、`write`、`edit`、`search_raw_messages`、`read_raw_messages`。
- 它修改 `memory/` 下 Markdown 记忆书。
- 完成后返回一段当前头脑摘要。

输出进入主 Agent：

```text
role=user
content=<memory>
当前记忆：
...Memory Agent 输出...
</memory>
```

这段消息由 `internal/runtime/memory_context.go` 注入。

### recall 模式

主 Agent 可调用工具：

```json
{
  "query": "用户对长期记忆系统的设计偏好是什么？"
}
```

对应代码：

- `internal/runtime/memory_recall.go`：主 Agent 的 `recall` 工具。
- `internal/memoryruntime/recall.go`：派生只读 Memory Agent。

recall 工具特点：

- 只接受 `query`。
- 不暴露 `depth`、`limit`、`agent_id`。
- recall 模式只能用 `read`、`grep`、`search_memory`、`search_raw_messages`、`read_raw_messages`。
- 不能调用 `write` 或 `edit`。
- 返回固定 Markdown 结构：`回忆结果`、`相关节点`、`证据`、`不确定`。

recall 推荐路径：

```text
memory/current.md
-> memory/index.md
-> topics/
-> facts / episodes / skills
-> [[raw:msg_xxx]]
```

`search_memory` 只是候选生成器。Memory Agent 拿到结果后必须 read 关键页面，涉及事实必须查 raw evidence。

### impact review 模式

run 结束后执行：

- `DefaultContextManager.FinishRunContext`
- `Runtime.reviewRecallImpact`
- `MemoryAgent.ReviewRecallImpact`

输入：

- 本次 run 的 recall 记录。
- run 内消息。
- 员工和会话信息。

输出：

- Memory Agent 可以修正 Markdown 记忆图。
- 必须把评价写入 `memory/history/`。
- 然后执行 `ApplyMemoryGovernance` 和 `ValidateMemoryGraph`。

评价类型：

- `positive`：召回内容对 run 有帮助。
- `neutral`：召回了，但影响不明显。
- `stale`：记忆过期。
- `misleading`：记忆误导了 Agent。
- `conflicted`：记忆之间或记忆与新证据冲突。
- `overbroad`：记忆太泛，召回过宽。
- `missing_context`：记忆不一定错，但缺上下文。

## 记忆搜索

`search_memory` 的实现位于 `internal/memory/search.go`。

### 文档来源

`LoadSearchDocuments(ctx, memoryPath)` 扫描 `memory/` 下所有 `.md` 文件：

- 跳过目录。
- 跳过非 Markdown。
- 跳过超过 `1 MB` 的文件。
- 记录 `Path`、`Content`、`ModifiedAt`。
- 按路径排序，保证稳定性。

文档结构：

```go
type MemorySearchDocument struct {
    Path       string
    Content    string
    ModifiedAt time.Time
}
```

### 分词 Analyzer

代码在 `internal/memory/memory_analyzer.go`。

当前 Analyzer 是：

```text
GSE 基础分词
+ 项目领域词典 domain.txt
+ 代码符号正则 token
+ CJK 2-gram 兜底
```

作用：

- GSE 负责中文基础分词。
- `internal/resources/memory_dict/domain.txt` 保护领域词，比如 `Memory Agent`、`current.md`、`raw message`、`recall`。
- 正则提取英文、路径、函数名、message_id、工具名。
- CJK 2-gram 防止词典漏词导致完全搜不到。
- 单 token 最高重复 `20` 次，避免模板或长文档刷分。

词典决策记录在：

- `docs/superpowers/specs/2026-06-06-memory-dictionary-evaluation.md`

### BM25

BM25 在 `bm25MemorySearchScores`。

它主要看三件事：

- query 里的 token 在当前文档出现了几次，叫 `tf`。
- token 在多少文档中出现，越少越稀有，叫 `idf`。
- 文档长度，长文档天然更容易出现词，所以要做长度归一。

当前超参数：

```go
const k1 = 1.5
const b = 0.75
```

含义：

- `k1` 控制词频收益上限，词出现很多次也不会无限加分。
- `b` 控制文档长度惩罚，`0` 表示不惩罚长度，`1` 表示完全按长度归一。

另外还有精确匹配 boost：

- query 完整出现在内容中：`+6`。
- query 完整出现在路径中：`+3`。

### embedding 语义评分

代码在 `internal/memory/embedding.go`。

接口：

```go
type MemoryEmbeddingClient interface {
    Embed(ctx context.Context, input []string) ([][]float64, error)
}
```

当前实现支持 OpenAI-compatible embeddings API，默认 base URL 是：

```text
https://dashscope.aliyuncs.com/compatible-mode/v1
```

默认模型：

```text
text-embedding-v4
```

语义评分流程：

- query 生成 query embedding。
- Markdown 文档生成 document embedding。
- 使用 cosine similarity。
- 相似度乘以 `20` 后作为外部分数。

### embedding cache

SQLite 表：

```sql
CREATE TABLE IF NOT EXISTS memory_embedding_cache (
  conversation_id TEXT NOT NULL,
  agent_id TEXT NOT NULL,
  source_type TEXT NOT NULL,
  source_key TEXT NOT NULL,
  content_hash TEXT NOT NULL,
  model TEXT NOT NULL,
  dimensions INTEGER NOT NULL,
  vector_json TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (conversation_id, agent_id, source_type, source_key, content_hash, model, dimensions)
)
```

字段含义：

- `conversation_id`：会话作用域。
- `agent_id`：员工个人作用域。
- `source_type`：向量来源，当前有 `query`、`markdown`、`raw_message`。
- `source_key`：来源键，Markdown 是文件路径，raw message 是 message id，query 是 normalized query。
- `content_hash`：内容 hash，内容变化就失效。
- `model`：embedding 模型名，模型变化就失效。
- `dimensions`：向量维度，维度变化就失效。
- `vector_json`：向量本体。
- `updated_at`：缓存更新时间。

缓存逻辑：

- 先按完整 key 查缓存。
- 命中则复用。
- 未命中才批量请求 embedding。
- 写入时用 `ON CONFLICT ... DO UPDATE`。

### 分数融合

`RankSearchDocuments` 会融合：

- BM25 分数。
- embedding 外部分数。
- governance 分数。

融合方式是 Reciprocal Rank Fusion：

```go
score += 100 / (60 + rank)
```

RRF 的好处是不同评分体系不需要硬调到同一数值尺度，只看各自排序名次。

### governance 搜索加权

`memorySearchGovernanceScore` 根据记忆状态和活跃度调整搜索：

- `archive`、`history` 默认不参与搜索。
- `current`、`index` 固定可搜。
- `dormant`、`superseded`、`stale`、`misleading` 默认不可搜。
- `conflicted` 可搜但扣分。
- `active` 加分。
- `candidate` 少量加分。
- 正反馈加分，中性和负反馈扣分。
- 根据 `最后回忆` 或文件修改时间套遗忘曲线。

### search_memory 返回字段

返回格式由 `renderMemorySearchResults` 生成：

```text
- path: facts/user-preferences.md
  category: fact
  status: active
  score: 3.21
  raw_refs: [[raw:msg-pref-orange]]
  snippet: "..."
```

字段含义：

- `path`：命中的记忆文件路径。
- `category`：节点类型，例如 `fact`、`topic`、`episode`、`skill`。
- `status`：记忆状态，例如 `active`、`candidate`、`conflicted`。
- `score`：融合后的排序分数。
- `raw_refs`：页面中出现的 raw evidence 链接。
- `snippet`：围绕 query 命中的 Markdown 片段。

## 原始消息搜索

`search_raw_messages` 在 `internal/memoryruntime/agent.go`。

定位：

- 不是主索引。
- 不是替代 Markdown 记忆图。
- 它是补证据工具，用于记忆图缺线索或需要从 raw archive 找原始 message id 时。

实现方式：

- 从 `ListRawMemoryMessages(conversationID)` 取当前会话 raw archive。
- `rawMessagesToSearchDocuments` 只保留当前 `agentID` 的消息。
- 把 raw message 渲染成 `MemorySearchDocument`。
- 复用 `memory.RankSearchDocuments` 做 BM25 + embedding + governance 排序。
- 返回 `message_id`、`score`、`snippet`。

正常使用顺序：

```text
read current/index/topic/fact
-> search_memory 找 Markdown 节点
-> read 关键 Markdown 页面
-> read_raw_messages 精读 raw 证据
-> 只有图里没有线索时才 search_raw_messages
```

## 记忆治理与遗忘

治理代码在 `internal/memory/governance.go`。

遗忘曲线：

```go
retention = pow(0.5, age / halfLife)
```

默认配置：

- `RecallHalfLife`：30 天。
- `DormantAfter`：120 天。
- `ArchiveFeedback`：默认 0。

自动归档逻辑：

- 只处理 `current/index/history/archive` 之外的节点。
- 只处理空状态、`active`、`candidate`、`conflicted`。
- 如果太久没被回忆，且反馈分不够，就把状态标成 `dormant`。
- 同时写入 `archive/dormant.md`。
- 第一版不物理删除记忆。

反馈分：

```text
positive - neutral - negative * 2
```

这套治理目前偏保守：先 dormant/archive，不直接删文件。

## 结构校验

校验代码在 `internal/memory/validation.go`。

规则：

- `current.md` 必须有：
  - `## 当前任务`
  - `## 已确定`
  - `## 待确认`
  - `## 短期工作痕迹`
  - `## 回忆线索`
- `current.md` 的回忆线索如果非空，必须包含 `[[...]]` 链接。
- active 或 conflicted fact 必须有 `[[raw:...]]` 证据。
- active 或 conflicted skill 必须链接 `facts/` 或 `episodes/` 来源。
- active 或 conflicted skill 必须有 `## 操作规则` bullet。
- `conflicted` 必须有 `## 冲突`。
- `superseded` 必须有 `## 取代`。

触发点：

- organize 完成后调用 `AppendValidationHistory`。
- impact review 完成后调用 `AppendValidationHistory`。

## 记忆历程

`history/` 由 `internal/memory/graph.go` 维护。

入口：

- `AppendHistory`
- `AppendValidationHistory`

写入内容：

- 时间。
- 类型。
- run id。
- 摘要。
- 详情。
- 相关节点。
- raw evidence。

类型示例：

- `organize`
- `recall`
- `impact_review`
- `governance`
- `validation`

history 文件按月写入：

```text
memory/history/2026-06.md
```

如果月文件超过 `256 KB`，自动切到按天文件。

## 前端可视化

后端 API：

- `GET /api/employees/:id/memory`
- `GET /api/employees/:id/memory/raw/:message_id`

代码：

- `internal/api/handlers_employees.go`
- `web/src/api/client.ts`
- `web/src/types/events.ts`
- `web/src/components/EmployeeManagementPanel.tsx`
- `web/src/styles/team-home.css`

前端展示：

- 左侧员工/群聊列表。
- 右侧页签：基本信息、聊天、记忆信息。
- 记忆信息下有：
  - 记忆历程。
  - 全部记忆。
  - 记忆图谱。
- 全部记忆左侧是文件列表，右侧是 Markdown 内容。
- 记忆历程按 history 文件解析时间线。
- raw evidence 可按 `raw:message_id` 展开读取原始消息。

图谱构建：

- 后端读取所有 Markdown 文件。
- 解析 `[[...]]` wiki link。
- 普通链接变成 memory edge。
- `[[raw:...]]` 变成 raw edge。
- 节点按路径和 category 生成。

## 评价指标

长期记忆评测在 `internal/memory/eval_dataset_test.go`。

当前指标：

| 指标 | 含义 | 当前阈值 |
| --- | --- | --- |
| `SaveFactAccuracy` | active 记忆中是否保存了预期事实 | `>= 0.95` |
| `RawEvidencePrecision` | active 记忆中是否有正确 raw refs，且排除 forbidden raw refs | `>= 0.98` |
| `RecallHitRate` | search_memory 是否命中应召回路径 | `>= 0.95` |
| `RecallPrecision` | search_memory 是否避免 forbidden path | `>= 0.90` |
| `CurrentContinuity` | current.md 是否保留必要记忆链接 | `>= 0.95` |
| `ImpactReviewAccuracy` | history 是否包含预期 review label | `>= 0.90` |
| `SkillCandidateRate` | skill 是否保留 candidate/source 等标记 | `>= 0.95` |
| `SearchMetadataCoverage` | search_memory 返回是否包含 path/category/status/score/snippet/raw_refs 等元数据 | `>= 0.95` |

当前评测场景：

- active preference with evidence：active fact + raw evidence。
- superseded stale preference：旧偏好被取代，旧 raw 不应在 active 证据里。
- skill candidate from fact：skill 必须来自 fact。
- semantic recall requires embedding：语义召回依赖 embedding 分数。
- neutral recall leaves memory unchanged：recall 没明显影响。
- misleading memory is excluded from active evidence：误导记忆不能作为 active 证据。
- missing context review keeps uncertainty visible：缺上下文只能保留不确定线索。
- conflicted memory remains searchable with status：冲突记忆可搜但必须带状态。
- candidate skill is not ready for skill creator：candidate skill 不直接转正式 skill。
- paraphrased recall queries keep high baseline：多种问法能召回同一证据协议。
- overbroad fruit recall exposes a precision miss：故意暴露过宽召回。

最近一次评测结果：

```text
save fact accuracy = 1.00
raw evidence precision = 1.00
recall hit rate = 1.00
recall precision = 0.95
current continuity = 1.00
impact review accuracy = 1.00
skill candidate rate = 1.00
search metadata coverage = 1.00
```

这里 `recall precision = 0.95` 是刻意保留的真实缺陷场景，避免评测集全 1。对应场景是“用户喜欢橙子水果”和“用户喜欢橙色界面”会在“喜欢什么水果”查询下发生过宽召回，后续可用图路径约束或 reranker 优化。

## 测试覆盖

关键测试文件：

- `internal/memory/eval_dataset_test.go`：长期记忆综合指标。
- `internal/memory/search_tool_test.go`：search_memory 工具输出和搜索行为。
- `internal/memory/search_metrics_test.go`：搜索指标。
- `internal/memory/memory_analyzer_test.go`：GSE、领域词典、CJK 兜底。
- `internal/memory/embedding_test.go`：embedding scorer 和缓存行为。
- `internal/memory/governance_test.go`：遗忘曲线和归档治理。
- `internal/memory/validation_test.go`：结构校验。
- `internal/memory/graph_test.go`：初始图和 history。
- `internal/memory/skill_test.go`：skill 节点规则。
- `internal/memoryruntime/recall_test.go`：recall agent 工具和输入输出。
- `internal/memoryruntime/raw_tools_test.go`：raw message 工具。
- `internal/memoryruntime/eval_test.go`：memory runtime 评测。
- `internal/store/sqlite_test.go`：raw archive 和 embedding cache 的 SQLite 行为。
- `internal/runtime/runtime_test.go`：上下文压缩触发、Memory Agent 注入、context manager 链路。

## 当前实现边界

已经完成：

- Memory Agent 从 runtime 中解耦成 `memory.Service` 端口。
- 每个员工独立 Markdown 记忆书。
- 上下文 50% token 阈值触发 Memory Agent 整理。
- `<memory>` 作为 `user` 角色消息注入主 Agent。
- `recall(query)` 工具。
- recall impact review。
- Markdown 图初始化、history、validation、governance。
- BM25 + GSE + 领域词典 + CJK 兜底。
- embedding scorer 和 SQLite cache。
- raw message 按 message id 精读。
- raw message 搜索作为补证据工具。
- 前端员工记忆可视化。
- 长期记忆评测集不再全 1。

未完成或待打磨：

- `search_memory` 当前仍是候选生成器，过宽召回需要继续靠评测推动优化。
- `MemoryReranker` 只是扩展接口，默认没有启用模型 rerank。
- raw archive 仍受到 `ReplaceMessagesFrom` 影响，尚未做到绝对不可变。
- Memory Agent 对 Markdown 的写入质量仍取决于模型，需要更多真实 run 测试。
- `current.md` 的质量目前依赖 prompt，没有结构化 schema 约束。
- governance 目前只做 dormant/archive，不做物理删除。
- 反馈字段如 `正反馈`、`中性反馈`、`负反馈`、`最后回忆` 的自动维护还可以继续增强。
- 前端图谱是基于 wiki link 的静态图，还不是可交互的深度 recall 调试器。

## 关键代码索引

| 模块 | 文件 | 作用 |
| --- | --- | --- |
| 记忆端口 | `internal/memory/service.go` | `Service`、organize、recall、impact review 请求结构 |
| 路径 | `internal/memory/path.go` | 员工记忆工作区路径 |
| 图结构 | `internal/memory/graph.go` | 初始化 memory 目录、history 写入 |
| 搜索 | `internal/memory/search.go` | search_memory、BM25、RRF、snippet、metadata |
| 分词 | `internal/memory/memory_analyzer.go` | GSE、领域词典、CJK 兜底 |
| embedding | `internal/memory/embedding.go` | OpenAI-compatible embedding、cache、cosine |
| 治理 | `internal/memory/governance.go` | 状态、遗忘曲线、dormant/archive |
| 校验 | `internal/memory/validation.go` | current/fact/skill/conflict/superseded 校验 |
| skill | `internal/memory/skill.go` | skill 相关规则 |
| organize agent | `internal/memoryruntime/agent.go` | 派生记忆管理员，整理旧上下文 |
| recall agent | `internal/memoryruntime/recall.go` | 只读回忆 |
| impact review | `internal/memoryruntime/review.go` | run 结束评价和治理 |
| context manager | `internal/runtime/context_manager.go` | token 阈值和模型消息视图 |
| compressor | `internal/runtime/context_compressor.go` | 当前只调用 Memory Agent 压缩 |
| memory 注入 | `internal/runtime/memory_context.go` | older/recent 切分和 `<memory>` 注入 |
| recall 工具 | `internal/runtime/memory_recall.go` | 主 Agent 调用 recall |
| SQLite | `internal/store/sqlite.go` | raw messages、embedding cache |
| API | `internal/api/handlers_employees.go` | 员工记忆和 raw 证据接口 |
| 前端 | `web/src/components/EmployeeManagementPanel.tsx` | 员工详情、记忆页签、图谱和 raw 展示 |
| 样式 | `web/src/styles/team-home.css` | 员工管理与记忆可视化样式 |
| 类型 | `web/src/types/events.ts` | EmployeeMemory 类型 |
| API client | `web/src/api/client.ts` | 前端请求封装 |

## 后续建议

下一步最值得做的不是继续堆规则，而是把真实数据集做起来：

- 设计 20 到 50 个多轮 run 场景，覆盖偏好变化、冲突、技能沉淀、任务延续、误召回、缺证据。
- 每个场景同时检查 Markdown 图、raw evidence、recall 输出、impact review。
- 对 overbroad 场景比较三种方案：只 BM25、BM25 + embedding、BM25 + embedding + 图路径约束。
- 如果 Memory Agent 自己筛选仍不稳定，再启用 `MemoryReranker` 对 TopN 候选做模型重排。
- 对 raw archive 不可变性单独设计修复，避免 ReplaceMessagesFrom 破坏证据源。
