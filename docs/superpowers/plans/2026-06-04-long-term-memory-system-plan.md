# Long Term Memory System Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox syntax for tracking.

**Goal:** Build the long-term personal memory system described in `docs/superpowers/specs/2026-06-04-long-term-memory-system-design.md`, then evaluate and optimize it with repeatable datasets until memory save, recall, and review quality are high.

**Execution Status 2026-06-06:** 已按当前架构完成并通过评测。实际落地时做了包边界调整：记忆图、搜索、治理和评测主要在 `internal/memory`，Memory Agent runtime 适配在 `internal/memoryruntime`，普通 Agent recall 和 run 结束 review 接入点在 `internal/runtime`，原始消息持久化和 embedding cache 在 `internal/store`。最新完成状态以对应 spec 和测试为准：

- `docs/superpowers/specs/2026-06-04-long-term-memory-system-design.md`
- `docs/superpowers/specs/2026-06-05-memory-search-recall-todo.md`
- `docs/superpowers/specs/2026-06-06-memory-dictionary-evaluation.md`
- `go test ./...`
- `NOCODE_MEMORY_EVAL_REAL=1 go test ./internal/memoryruntime -run TestMemorySystemRealModelEvaluation -v`

**Architecture:** The runtime keeps immutable raw messages in SQLite, while each employee gets a Markdown memory graph under `~/.nocode/conversations/{conversation_id}/agents/{agent_id}/memory/`. Memory Agent writes graph pages and history, main agents call a readonly `recall` tool, and run completion performs recall impact review. Evaluation uses isolated temporary stores and optional real model credentials from environment variables.

**Tech Stack:** Go runtime, SQLite store, Markdown files, existing runtime tools (`read`, `write`, `edit`, `grep`), React/Vite frontend, optional OpenAI-compatible chat model and DashScope-compatible embedding API for evaluation and later hybrid search.

---

## File Structure

- Modify `internal/runtime/memory_agent.go`: Memory Agent prompts, raw message tool, input rendering, memory graph bootstrap, history writing helpers.
- Create `internal/runtime/memory_recall.go`: `recall` tool and readonly Memory Agent recall request path.
- Create `internal/runtime/memory_review.go`: Recall Impact Review request path and history entry model.
- Create `internal/runtime/memory_graph.go`: Markdown graph constants, bootstrap templates, link parsing helpers.
- Create `internal/runtime/memory_search.go`: first-pass Markdown search, BM25 scoring, embedding interface, hybrid scoring hooks.
- Create `internal/runtime/memory_eval_test.go`: deterministic dataset evaluation tests with fake model.
- Create `internal/runtime/memory_eval_real_test.go`: opt-in real model evaluation gated by environment variables.
- Modify `internal/runtime/context_manager.go`: call recall impact review from `FinishRunContext`.
- Modify `internal/runtime/runtime.go`: register `recall` for normal agents and preserve per-run recall records.
- Modify `internal/store/sqlite.go`: add exact raw message lookup if scanning all raw messages is not enough.
- Modify `internal/store/store.go` and `internal/store/memory.go`: optional interfaces for raw message lookup in tests.
- Modify `internal/api/handlers_employees.go`: return history files and future graph metadata for frontend memory page.
- Modify `web/src/components/EmployeeManagementPanel.tsx` or replace with a new company members component: left member list, right tabs.
- Create `web/src/components/CompanyMembersPanel.tsx`: unified company member details UI.
- Modify `web/src/api/client.ts` and `web/src/types/events.ts`: memory files, history entries, raw evidence payloads.
- Modify `web/src/styles/team-home.css`: unified members panel layout and memory tabs.

## Task 1: Raw Evidence Protocol

**Files:**
- Modify: `internal/runtime/memory_agent.go`
- Test: `internal/runtime/runtime_test.go`

- [x] **Step 1: Write failing tests**

Add or update tests in `internal/runtime/runtime_test.go`:

```go
func TestMemoryAgentInputIncludesMessageIDsAndToolMetadata(t *testing.T) {
	request := MemoryAgentRequest{
		Conversation:  domain.Conversation{ID: "conv-1", WorkspacePath: "/tmp/work"},
		AgentConfig:   domain.AgentConfig{ID: "agent-1"},
		Run:           domain.Run{ID: "run-1"},
		WorkspacePath: "/tmp/work",
		Messages: []domain.Message{
			{ID: "msg-user", Role: domain.RoleUser, CreatedAt: fixedTime(), Content: textContent("用户说要图结构")},
			{ID: "msg-tool", Role: domain.RoleTool, CreatedAt: fixedTime(), ToolResult: &domain.ToolResult{ToolCallID: "call-read", Name: "read", Content: "工具结果"}, Content: textContent("工具结果")},
		},
	}
	input := renderMemoryAgentInput(request)
	for _, want := range []string{"message_id=msg-user", "role=user", "message_id=msg-tool", "role=tool", "tool_name=read", "tool_call_id=call-read"} {
		if !strings.Contains(input, want) {
			t.Fatalf("memory input missing %q:\n%s", want, input)
		}
	}
}

func TestReadRawMessagesToolReadsExactIDsInEmployeeScope(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "state.db")
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	rawStore, err := store.NewSQLiteStoreWithConfig(dbPath, configPath)
	if err != nil {
		t.Fatal(err)
	}
	defer rawStore.Close()
	conv := domain.Conversation{ID: "conv-1", CreatedAt: fixedTime(), UpdatedAt: fixedTime()}
	if err := rawStore.CreateConversation(ctx, conv); err != nil {
		t.Fatal(err)
	}
	addRawTestMessage(t, ctx, rawStore, "msg-a", conv.ID, "agent-1", domain.RoleUser, "要保留证据")
	addRawTestMessage(t, ctx, rawStore, "msg-b", conv.ID, "agent-2", domain.RoleUser, "其他员工消息")
	tool := rawMemoryMessagesTool{store: rawStore, conversationID: conv.ID, agentID: "agent-1"}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{ID: "call-1", Name: "read_raw_messages", Arguments: map[string]any{"message_ids": []any{"msg-a", "msg-b"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "message_id: msg-a") || !strings.Contains(result.Content, "要保留证据") {
		t.Fatalf("missing scoped message: %s", result.Content)
	}
	if strings.Contains(result.Content, "其他员工消息") {
		t.Fatalf("tool leaked other employee message: %s", result.Content)
	}
}
```

- [x] **Step 2: Run tests and verify failure**

Run:

```bash
go test ./internal/runtime -run 'TestMemoryAgentInputIncludesMessageIDsAndToolMetadata|TestReadRawMessagesToolReadsExactIDsInEmployeeScope'
```

Expected: compile or assertion failure because `rawMemoryMessagesTool` still accepts `agent_id` and `limit`, and input rendering is not multiline with tool metadata.

- [x] **Step 3: Implement raw evidence protocol**

Change `read_raw_messages` schema to:

```json
{
  "message_ids": {
    "type": "array",
    "items": { "type": "string" }
  }
}
```

Store `agentID` in `rawMemoryMessagesTool`, filter exact IDs to the current employee, and render each result with `message_id`, `conversation_id`, `agent_id`, `role`, `created_at`, optional `tool_name`, optional `tool_call_id`, assistant tool calls, and content.

- [x] **Step 4: Run tests and commit**

Run:

```bash
go test ./internal/runtime
git add internal/runtime/memory_agent.go internal/runtime/runtime_test.go
git commit -m "memory: use exact raw evidence ids"
```

## Task 2: Markdown Memory Graph Bootstrap and History

**Files:**
- Create: `internal/runtime/memory_graph.go`
- Modify: `internal/runtime/memory_agent.go`
- Test: `internal/runtime/runtime_test.go`

- [x] **Step 1: Write failing tests**

Add tests proving Memory Agent creates initial files under `memory/` when organizing:

```go
func TestRuntimeBackedMemoryAgentBootstrapsMemoryGraph(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	memoryHome := t.TempDir()
	client := &scriptedClient{streams: [][]llm.Chunk{{{Type: llm.ChunkText, Text: "## 当前头脑\n已整理。"}, {Type: llm.ChunkDone}}}}
	parent := &Runtime{LLM: client, Store: store.NewMemoryStore()}
	agent := RuntimeBackedMemoryAgent{Runtime: parent, MemoryRootPath: memoryHome}
	_, err := agent.OrganizeMemory(ctx, MemoryAgentRequest{
		Conversation: domain.Conversation{ID: "conv-1", WorkspacePath: workspace},
		AgentConfig:  domain.AgentConfig{ID: "agent-1", Name: "员工"},
		Run:          domain.Run{ID: "run-1"},
		Messages:     []domain.Message{{ID: "msg-1", Role: domain.RoleUser, Content: textContent("测试")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(memoryHome, "conversations", "conv-1", "agents", "agent-1", "memory")
	for _, path := range []string{"index.md", "current.md", "history"} {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			t.Fatalf("missing %s: %v", path, err)
		}
	}
}
```

- [x] **Step 2: Implement templates**

Create helpers:

```go
func ensureMemoryGraph(ctx context.Context, workspacePath string, now time.Time) error
func memoryGraphInitialFiles(now time.Time) map[string]string
func appendMemoryHistory(workspacePath string, entry MemoryHistoryEntry) error
```

Templates must create `index.md`, `current.md`, `topics/`, `episodes/`, `facts/`, `skills/`, `history/`, `archive/`.

- [x] **Step 3: Run tests and commit**

Run:

```bash
go test ./internal/runtime
git add internal/runtime/memory_graph.go internal/runtime/memory_agent.go internal/runtime/runtime_test.go
git commit -m "memory: bootstrap markdown graph"
```

## Task 3: Recall Tool

**Files:**
- Create: `internal/runtime/memory_recall.go`
- Modify: `internal/runtime/runtime.go`
- Modify: `cmd/nocode/main.go`
- Test: `internal/runtime/runtime_test.go`

- [x] **Step 1: Write failing tests**

Add tests that a normal agent sees `recall` and that invoking it runs a readonly Memory Agent with query text.

- [x] **Step 2: Implement recall API**

Add:

```go
type MemoryRecallRequest struct {
	Conversation  domain.Conversation
	AgentConfig   domain.AgentConfig
	Query         string
	WorkspacePath string
}

type MemoryRecallResult struct {
	Content string
}
```

Extend `MemoryAgent` with recall through an optional interface:

```go
type RecallMemoryAgent interface {
	RecallMemory(ctx context.Context, request MemoryRecallRequest) (MemoryRecallResult, error)
}
```

Register `recall` for normal agents when runtime has a recall-capable Memory Agent.

- [x] **Step 3: Enforce readonly recall**

The recall child runtime must expose only `read`, `grep`, and `read_raw_messages`. It must not expose `write` or `edit`.

- [x] **Step 4: Run tests and commit**

Run:

```bash
go test ./internal/runtime
git add internal/runtime/memory_recall.go internal/runtime/runtime.go cmd/nocode/main.go internal/runtime/runtime_test.go
git commit -m "memory: add recall tool"
```

## Task 4: Recall Records and Impact Review

**Files:**
- Create: `internal/runtime/memory_review.go`
- Modify: `internal/runtime/context_manager.go`
- Modify: `internal/runtime/runtime.go`
- Test: `internal/runtime/runtime_test.go`

- [x] **Step 1: Record recall events in memory state**

Store per-run recall records in `domain.AgentState` or runtime-local state with query, result summary, related nodes, raw evidence ids, and timestamp.

- [x] **Step 2: Write failing finish-run tests**

Add a test where a run uses recall, finishes, and `FinishRunContext` calls Memory Agent impact review. Expected history includes `impact review`.

- [x] **Step 3: Implement review request**

Add:

```go
type MemoryImpactReviewRequest struct {
	Conversation domain.Conversation
	AgentConfig  domain.AgentConfig
	Run          domain.Run
	RecallRecords []MemoryRecallRecord
	Messages    []domain.Message
}
```

Memory Agent review prompt must classify `positive`, `neutral`, `stale`, `misleading`, `conflicted`, `overbroad`, or `missing_context`, then append history.

- [x] **Step 4: Run tests and commit**

Run:

```bash
go test ./internal/runtime
git add internal/runtime/memory_review.go internal/runtime/context_manager.go internal/runtime/runtime.go internal/runtime/runtime_test.go
git commit -m "memory: review recall impact"
```

## Task 5: Frontend Company Members Memory UI

**Files:**
- Create: `web/src/components/CompanyMembersPanel.tsx`
- Modify: `web/src/App.tsx`
- Modify: `web/src/components/EmployeeManagementPanel.tsx`
- Modify: `web/src/api/client.ts`
- Modify: `web/src/types/events.ts`
- Modify: `web/src/styles/team-home.css`
- Modify: `internal/api/handlers_employees.go`
- Test: `internal/api/server_test.go`

- [x] **Step 1: Extend API payload**

Return memory files and history entries in the employee memory endpoint.

- [x] **Step 2: Build unified panel**

Left side lists employees grouped by team. Right side has tabs: 基本信息, 聊天, 记忆. Memory tab has 记忆历程 and 全部记忆.

- [x] **Step 3: Wire existing entrances**

`公司通讯` opens the unified panel on 聊天. `员工管理` opens the same panel on 基本信息.

- [x] **Step 4: Validate rendered UI**

Run:

```bash
npm --prefix web run build
go test ./internal/api
```

Then use browser validation on `http://127.0.0.1:5173/`.

- [x] **Step 5: Commit**

```bash
git add web/src internal/api
git commit -m "web: unify company member memory view"
```

## Task 6: Deterministic Evaluation Harness

**Files:**
- Create: `internal/runtime/memory_eval_test.go`
- Create: `internal/runtime/memory_eval_dataset_test.go`

- [x] **Step 1: Define dataset schema**

Use Go structs:

```go
type MemoryEvalCase struct {
	Name string
	Messages []domain.Message
	ExpectedFacts []string
	RecallQueries []MemoryEvalRecallExpectation
	ReviewExpectations []string
}
```

- [x] **Step 2: Build baseline dataset**

Cases must cover preference changes, project rules, tool evidence, conflicting memories, stale memories, overbroad memories, and skill candidates.

- [x] **Step 3: Implement metrics**

Metrics:

- save fact accuracy
- raw evidence precision
- recall hit rate
- recall precision
- current continuity
- impact review accuracy

- [x] **Step 4: Gate deterministic tests**

Fake model scripts must pass high thresholds without external APIs.

- [x] **Step 5: Commit**

```bash
go test ./internal/runtime -run MemoryEval
git add internal/runtime/*eval*test.go
git commit -m "memory: add deterministic evaluation harness"
```

## Task 7: Real Model Evaluation

**Files:**
- Create: `internal/runtime/memory_eval_real_test.go`
- Create: `internal/runtime/memory_eval_env.go`

- [x] **Step 1: Add opt-in environment variables**

Use only environment variables:

```text
NOCODE_MEMORY_EVAL_REAL=1
NOCODE_MEMORY_EVAL_LLM_BASE_URL
NOCODE_MEMORY_EVAL_LLM_API_KEY
NOCODE_MEMORY_EVAL_LLM_MODEL
NOCODE_MEMORY_EVAL_EMBED_BASE_URL
NOCODE_MEMORY_EVAL_EMBED_API_KEY
NOCODE_MEMORY_EVAL_EMBED_MODEL
```

- [x] **Step 2: Implement skip behavior**

If `NOCODE_MEMORY_EVAL_REAL` is not `1`, tests must call `t.Skip`.

- [x] **Step 3: Run only when explicitly requested**

Command:

```bash
NOCODE_MEMORY_EVAL_REAL=1 go test ./internal/runtime -run TestRealMemoryEvaluation -count=1
```

- [x] **Step 4: Commit**

```bash
git add internal/runtime/memory_eval_real_test.go internal/runtime/memory_eval_env.go
git commit -m "memory: add opt-in real model evaluation"
```

## Task 8: Hybrid Search and Memory Governance

**Files:**
- Create: `internal/runtime/memory_search.go`
- Create: `internal/runtime/memory_search_test.go`
- Create: `internal/runtime/memory_governance.go`
- Create: `internal/runtime/memory_governance_test.go`

- [x] **Step 1: Implement BM25 over Markdown pages**

Tokenize Markdown pages and score query matches.

- [x] **Step 2: Add embedding interface**

Embedding provider reads environment variables, caches embeddings in test-local temp storage, and is optional.

- [x] **Step 3: Combine hybrid score**

Hybrid score combines BM25, vector similarity, recency, feedback score, and archive penalty.

- [x] **Step 4: Implement governance**

Rules:

- repeated positive feedback raises score
- repeated neutral feedback lowers score
- stale or misleading marks node as archive candidate
- old unused memories become dormant
- no physical deletion in first version

- [x] **Step 5: Commit**

```bash
go test ./internal/runtime -run 'MemorySearch|MemoryGovernance'
git add internal/runtime/memory_search.go internal/runtime/memory_search_test.go internal/runtime/memory_governance.go internal/runtime/memory_governance_test.go
git commit -m "memory: add hybrid search governance"
```

## Task 9: Iterative Evaluation Loop

**Files:**
- Modify: `internal/runtime/memory_eval_dataset_test.go`
- Modify: memory implementation files based on failures

- [x] **Step 1: Run baseline eval**

```bash
go test ./internal/runtime -run MemoryEval -count=1
```

- [x] **Step 2: Add hard cases**

Add datasets for ambiguous preferences, contradicted tool evidence, old project rules, misleading recall, multi-hop topic to skill recall, and noisy messages.

- [x] **Step 3: Optimize based on failing metric**

Make one focused implementation change per failing metric and commit it separately.

- [x] **Step 4: Repeat until metrics are excellent**

Minimum deterministic gate:

- save fact accuracy >= 0.95
- raw evidence precision >= 0.98
- recall hit rate >= 0.95
- recall precision >= 0.90
- current continuity >= 0.95
- impact review accuracy >= 0.90

Real model evaluation should report metrics and artifacts, but not block ordinary `go test ./...` unless explicitly enabled.

## Verification

Run after each completed implementation slice:

```bash
go test ./internal/runtime
go test ./internal/api
npm --prefix web run build
go test ./...
git diff --check
```

Do not commit generated `dist/`, `web/dist/`, `web/node_modules/`, real API keys, or real evaluation transcripts containing secrets.
