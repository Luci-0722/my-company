# Persistent Agent Inbox Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Upgrade the current runtime inbox from an in-memory running-agent buffer into a persistent queue that all async employee message injection uses.

**Architecture:** Add a `domain.AgentInboxMessage` persistence model and store drain/enqueue APIs. Runtime continues to consume an `AgentInbox` abstraction, while gateway writes async deliveries into inbox first and wakes runtime for trigger-style deliveries.

**Tech Stack:** Go domain/store/runtime/gateway packages, existing MemoryStore/JSONFileStore/SQLiteStore, existing `go test`, existing frontend build unaffected.

---

## File Structure

- `internal/domain/types.go`: add `AgentInboxMessage`, mode/source constants, and conversion helper to `domain.Message`.
- `internal/store/store.go`: add `EnqueueAgentInboxMessage` and `DrainAgentInboxMessages` to `Store`.
- `internal/store/memory.go`: store pending inbox messages in memory and atomically drain/delete available messages.
- `internal/store/jsonfile.go`: add `agent_inbox_messages.json`, load/save pending inbox rows, drain/delete under lock.
- `internal/store/sqlite.go`: add `agent_inbox_messages` table, enqueue insert, transaction-based drain/delete.
- `internal/store/*_test.go`: cover enqueue, available time filtering, order, and drain deletion.
- `internal/runtime/inbox.go`: change `AgentInbox` interface to context-aware `Add`/`Drain`; keep `MemoryAgentInbox`; add `StoreAgentInbox`.
- `internal/runtime/runtime.go`: call new `Inbox.Drain(ctx, ..., now)` and handle errors.
- `internal/runtime/runtime_test.go`: update tests to new inbox API and add StoreAgentInbox coverage through runtime.
- `internal/api/server.go`: default server inbox becomes `runtime.NewStoreAgentInbox(store)`; keep memory inbox only when no store is available.
- `internal/gateway/gateway.go`: change delivery to enqueue first, then wake/start runtime; idle trigger path no longer writes message directly before runtime starts.
- `internal/gateway/gateway_test.go`: update assertions for active/idle delivery paths and add inject-only coverage where the gateway supports it.

## Task 1: Add Domain Model And Store Contract

**Files:**
- Modify: `internal/domain/types.go`
- Modify: `internal/store/store.go`
- Test: `internal/store/memory_test.go`

- [ ] **Step 1: Write failing MemoryStore inbox tests**

Append these tests to `internal/store/memory_test.go`:

```go
func TestMemoryStoreDrainsAgentInboxMessagesAndDeletesThem(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	first := domain.AgentInboxMessage{
		ID:             "inbox-1",
		ConversationID: "conv-1",
		AgentID:        "agent-1",
		EmployeeID:     "0001",
		Role:           domain.RoleUser,
		Content:        "第一条",
		Source:         domain.AgentInboxSourceEmployeeMessage,
		Mode:           domain.AgentInboxModeTrigger,
		AvailableAt:    now.Add(-time.Minute),
		CreatedAt:      now.Add(-2 * time.Minute),
	}
	second := first
	second.ID = "inbox-2"
	second.Content = "第二条"
	second.CreatedAt = now.Add(-time.Minute)
	if err := st.EnqueueAgentInboxMessage(ctx, first); err != nil {
		t.Fatalf("enqueue first: %v", err)
	}
	if err := st.EnqueueAgentInboxMessage(ctx, second); err != nil {
		t.Fatalf("enqueue second: %v", err)
	}

	drained, err := st.DrainAgentInboxMessages(ctx, "conv-1", "agent-1", now)
	if err != nil {
		t.Fatalf("drain: %v", err)
	}
	if len(drained) != 2 || drained[0].ID != "inbox-1" || drained[1].ID != "inbox-2" {
		t.Fatalf("drained order = %#v", drained)
	}
	again, err := st.DrainAgentInboxMessages(ctx, "conv-1", "agent-1", now)
	if err != nil {
		t.Fatalf("drain again: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("drain should delete messages, got %#v", again)
	}
}

func TestMemoryStoreDrainAgentInboxMessagesSkipsFutureAndOtherAgents(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	ready := domain.AgentInboxMessage{ID: "ready", ConversationID: "conv-1", AgentID: "agent-1", Role: domain.RoleUser, Content: "可用", AvailableAt: now, CreatedAt: now}
	future := domain.AgentInboxMessage{ID: "future", ConversationID: "conv-1", AgentID: "agent-1", Role: domain.RoleUser, Content: "未来", AvailableAt: now.Add(time.Hour), CreatedAt: now}
	other := domain.AgentInboxMessage{ID: "other", ConversationID: "conv-1", AgentID: "agent-2", Role: domain.RoleUser, Content: "其他员工", AvailableAt: now, CreatedAt: now}
	for _, message := range []domain.AgentInboxMessage{future, other, ready} {
		if err := st.EnqueueAgentInboxMessage(ctx, message); err != nil {
			t.Fatalf("enqueue %s: %v", message.ID, err)
		}
	}

	drained, err := st.DrainAgentInboxMessages(ctx, "conv-1", "agent-1", now)
	if err != nil {
		t.Fatalf("drain: %v", err)
	}
	if len(drained) != 1 || drained[0].ID != "ready" {
		t.Fatalf("drained = %#v, want only ready", drained)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/store -run 'TestMemoryStoreDrain.*AgentInbox|TestMemoryStoreDrainsAgentInbox' -count=1
```

Expected: build fails because `domain.AgentInboxMessage`, inbox constants, and store methods are undefined.

- [ ] **Step 3: Add domain model**

Add this near other domain message types in `internal/domain/types.go`:

```go
// AgentInboxMode 描述 inbox 消息投递后是否需要主动触发 runtime。
type AgentInboxMode string

const (
	// AgentInboxModeInjectOnly 表示只入队，等待目标员工下次运行时注入。
	AgentInboxModeInjectOnly AgentInboxMode = "inject_only"
	// AgentInboxModeTrigger 表示入队后主动触发目标员工 runtime。
	AgentInboxModeTrigger AgentInboxMode = "trigger"
)

// AgentInboxSource 描述 inbox 消息来源。
type AgentInboxSource string

const (
	AgentInboxSourceEmployeeMessage AgentInboxSource = "employee_message"
	AgentInboxSourceCompanyMessage  AgentInboxSource = "company_message"
	AgentInboxSourceProfileChange   AgentInboxSource = "profile_change"
	AgentInboxSourceSchedule        AgentInboxSource = "schedule"
)

// AgentInboxMessage 是等待注入员工 runtime 上下文的持久化队列消息。
type AgentInboxMessage struct {
	ID             ID                `json:"id"`
	ConversationID ID                `json:"conversationId"`
	AgentID        string            `json:"agentId"`
	EmployeeID     ID                `json:"employeeId,omitempty"`
	Role           Role              `json:"role"`
	Content        string            `json:"content"`
	Source         AgentInboxSource  `json:"source,omitempty"`
	Mode           AgentInboxMode    `json:"mode,omitempty"`
	AvailableAt    time.Time         `json:"availableAt"`
	CreatedAt      time.Time         `json:"createdAt"`
	Metadata       map[string]any    `json:"metadata,omitempty"`
}

// ToMessage 把 inbox 队列项转换为 runtime 可注入的会话消息。
func (m AgentInboxMessage) ToMessage() Message {
	return Message{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		AgentID:        m.AgentID,
		Role:           m.Role,
		Content:        []ContentBlock{{Type: ContentText, Text: m.Content}},
		CreatedAt:      m.CreatedAt,
	}
}
```

- [ ] **Step 4: Add store interface methods**

Add to `internal/store/store.go` after message methods:

```go
// EnqueueAgentInboxMessage 持久化一条等待注入员工上下文的 inbox 消息。
EnqueueAgentInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error
// DrainAgentInboxMessages 取出并删除某个员工当前可用的 inbox 消息。
DrainAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) ([]domain.AgentInboxMessage, error)
```

- [ ] **Step 5: Implement MemoryStore inbox**

Add `agentInbox map[domain.ID]domain.AgentInboxMessage` to `MemoryStore`, initialize it in `NewMemoryStore`, then add:

```go
func (s *MemoryStore) EnqueueAgentInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if message.ID == "" {
		message.ID = domain.NewID("inbox")
	}
	if message.CreatedAt.IsZero() {
		message.CreatedAt = time.Now().UTC()
	}
	if message.AvailableAt.IsZero() {
		message.AvailableAt = message.CreatedAt
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.agentInbox[message.ID]; ok {
		return ErrAlreadyExists
	}
	s.agentInbox[message.ID] = message
	return nil
}

func (s *MemoryStore) DrainAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) ([]domain.AgentInboxMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var drained []domain.AgentInboxMessage
	for id, message := range s.agentInbox {
		if message.ConversationID != conversationID || message.AgentID != agentID {
			continue
		}
		if message.AvailableAt.After(now) {
			continue
		}
		drained = append(drained, message)
		delete(s.agentInbox, id)
	}
	sort.Slice(drained, func(i, j int) bool {
		if drained[i].CreatedAt.Equal(drained[j].CreatedAt) {
			return drained[i].ID < drained[j].ID
		}
		return drained[i].CreatedAt.Before(drained[j].CreatedAt)
	})
	return drained, nil
}
```

Import `sort` in `internal/store/memory.go`.

- [ ] **Step 6: Run memory store tests**

Run:

```bash
go test ./internal/store -run 'TestMemoryStoreDrain.*AgentInbox|TestMemoryStoreDrainsAgentInbox' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/domain/types.go internal/store/store.go internal/store/memory.go internal/store/memory_test.go
git commit -m "feat: add agent inbox store contract"
```

## Task 2: Add JSONFileStore And SQLiteStore Persistence

**Files:**
- Modify: `internal/store/jsonfile.go`
- Modify: `internal/store/jsonfile_test.go`
- Modify: `internal/store/sqlite.go`
- Modify: `internal/store/sqlite_test.go`

- [ ] **Step 1: Write JSONFileStore persistence test**

Append to `internal/store/jsonfile_test.go`:

```go
func TestJSONFileStorePersistsAndDrainsAgentInboxMessages(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	st, err := NewJSONFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	message := domain.AgentInboxMessage{
		ID:             "inbox-json",
		ConversationID: "conv-json",
		AgentID:        "agent-json",
		Role:           domain.RoleUser,
		Content:        "持久消息",
		Source:         domain.AgentInboxSourceCompanyMessage,
		Mode:           domain.AgentInboxModeTrigger,
		AvailableAt:    now,
		CreatedAt:      now,
	}
	if err := st.EnqueueAgentInboxMessage(ctx, message); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	reopened, err := NewJSONFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	drained, err := reopened.DrainAgentInboxMessages(ctx, "conv-json", "agent-json", now)
	if err != nil {
		t.Fatalf("drain: %v", err)
	}
	if len(drained) != 1 || drained[0].Content != "持久消息" {
		t.Fatalf("drained = %#v", drained)
	}
	again, err := NewJSONFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	empty, err := again.DrainAgentInboxMessages(ctx, "conv-json", "agent-json", now)
	if err != nil {
		t.Fatalf("drain after delete: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("drained message should be deleted, got %#v", empty)
	}
}
```

- [ ] **Step 2: Write SQLite persistence test**

Append to `internal/store/sqlite_test.go`:

```go
func TestSQLiteStorePersistsAndDrainsAgentInboxMessages(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "state.db")
	st, err := NewSQLiteStoreWithConfig(dbPath, "")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	message := domain.AgentInboxMessage{
		ID:             "inbox-sqlite",
		ConversationID: "conv-sqlite",
		AgentID:        "agent-sqlite",
		Role:           domain.RoleUser,
		Content:        "SQLite 消息",
		AvailableAt:    now,
		CreatedAt:      now,
	}
	if err := st.EnqueueAgentInboxMessage(ctx, message); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewSQLiteStoreWithConfig(dbPath, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	drained, err := reopened.DrainAgentInboxMessages(ctx, "conv-sqlite", "agent-sqlite", now)
	if err != nil {
		t.Fatalf("drain: %v", err)
	}
	if len(drained) != 1 || drained[0].Content != "SQLite 消息" {
		t.Fatalf("drained = %#v", drained)
	}
	empty, err := reopened.DrainAgentInboxMessages(ctx, "conv-sqlite", "agent-sqlite", now)
	if err != nil {
		t.Fatalf("drain after delete: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("drained message should be deleted, got %#v", empty)
	}
}
```

- [ ] **Step 3: Run tests to verify they fail**

Run:

```bash
go test ./internal/store -run 'TestJSONFileStorePersistsAndDrainsAgentInboxMessages|TestSQLiteStorePersistsAndDrainsAgentInboxMessages' -count=1
```

Expected: JSON/SQLite store tests fail because persistence is not implemented.

- [ ] **Step 4: Implement JSONFileStore inbox file**

In `internal/store/jsonfile.go`:

Add constant:

```go
agentInboxFile = "agent_inbox_messages.json"
```

Add field to `jsonState`:

```go
AgentInbox map[domain.ID]domain.AgentInboxMessage
```

Initialize in `newJSONState()`:

```go
AgentInbox: make(map[domain.ID]domain.AgentInboxMessage),
```

Call `s.loadAgentInbox()` from `load()`.

Add:

```go
func (s *JSONFileStore) loadAgentInbox() error {
	if s.path == "" {
		return nil
	}
	var messages []domain.AgentInboxMessage
	if err := readOptionalJSON(filepath.Join(s.path, agentInboxFile), &messages); err != nil {
		return err
	}
	for _, message := range messages {
		if message.ID != "" {
			s.state.AgentInbox[message.ID] = message
		}
	}
	return nil
}

func (s *JSONFileStore) saveAgentInboxLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(s.path, 0755); err != nil {
		return err
	}
	messages := make([]domain.AgentInboxMessage, 0, len(s.state.AgentInbox))
	for _, message := range s.state.AgentInbox {
		messages = append(messages, message)
	}
	sort.Slice(messages, func(i, j int) bool {
		if messages[i].CreatedAt.Equal(messages[j].CreatedAt) {
			return messages[i].ID < messages[j].ID
		}
		return messages[i].CreatedAt.Before(messages[j].CreatedAt)
	})
	return writeJSON(filepath.Join(s.path, agentInboxFile), messages)
}
```

Add enqueue/drain methods mirroring MemoryStore and calling `saveAgentInboxLocked()`.

- [ ] **Step 5: Implement SQLite inbox table**

In `internal/store/sqlite.go` init statements add:

```sql
CREATE TABLE IF NOT EXISTS agent_inbox_messages (
    id TEXT PRIMARY KEY,
    conversation_id TEXT NOT NULL,
    agent_id TEXT NOT NULL,
    employee_id TEXT NOT NULL,
    available_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    value_json TEXT NOT NULL
)
```

Add index:

```sql
CREATE INDEX IF NOT EXISTS idx_agent_inbox_ready ON agent_inbox_messages(conversation_id, agent_id, available_at, created_at, id)
```

Add methods:

```go
func (s *SQLiteStore) EnqueueAgentInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if message.ID == "" {
		message.ID = domain.NewID("inbox")
	}
	if message.CreatedAt.IsZero() {
		message.CreatedAt = time.Now().UTC()
	}
	if message.AvailableAt.IsZero() {
		message.AvailableAt = message.CreatedAt
	}
	value, err := marshalJSON(message)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO agent_inbox_messages(id, conversation_id, agent_id, employee_id, available_at, created_at, value_json) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		message.ID, message.ConversationID, message.AgentID, message.EmployeeID, timeString(message.AvailableAt), timeString(message.CreatedAt), value)
	return err
}

func (s *SQLiteStore) DrainAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) ([]domain.AgentInboxMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id, value_json FROM agent_inbox_messages WHERE conversation_id = ? AND agent_id = ? AND available_at <= ? ORDER BY created_at, id`,
		conversationID, agentID, timeString(now))
	if err != nil {
		return nil, err
	}
	var ids []domain.ID
	var messages []domain.AgentInboxMessage
	for rows.Next() {
		var id domain.ID
		var value string
		if err := rows.Scan(&id, &value); err != nil {
			rows.Close()
			return nil, err
		}
		var message domain.AgentInboxMessage
		if err := json.Unmarshal([]byte(value), &message); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM agent_inbox_messages WHERE id = ?`, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return messages, nil
}
```

- [ ] **Step 6: Run store persistence tests**

Run:

```bash
go test ./internal/store -run 'AgentInboxMessages' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/store/jsonfile.go internal/store/jsonfile_test.go internal/store/sqlite.go internal/store/sqlite_test.go
git commit -m "feat: persist agent inbox messages"
```

## Task 3: Upgrade Runtime Inbox Abstraction

**Files:**
- Modify: `internal/runtime/inbox.go`
- Modify: `internal/runtime/runtime.go`
- Modify: `internal/runtime/runtime_test.go`
- Modify: `internal/api/server.go`

- [ ] **Step 1: Write StoreAgentInbox runtime test**

Add to `internal/runtime/runtime_test.go`:

```go
func TestRunDrainsPersistentInboxMessages(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, st)
	now := time.Now().UTC()
	if err := st.EnqueueAgentInboxMessage(ctx, domain.AgentInboxMessage{
		ID:             "inbox-runtime",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content:        "来自持久 inbox",
		AvailableAt:    now.Add(-time.Minute),
		CreatedAt:      now.Add(-time.Minute),
	}); err != nil {
		t.Fatalf("enqueue inbox: %v", err)
	}
	client := &scriptedClient{streams: [][]llm.Chunk{
		{{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{ID: "tool-1", Name: "echo", Arguments: map[string]any{"text": "ok"}}}, {Type: llm.ChunkDone}},
		{{Type: llm.ChunkText, Text: "已处理持久 inbox"}, {Type: llm.ChunkDone}},
	}}
	rt := Runtime{
		LLM:    client,
		Tools:  tools.NewStaticRegistry(echoTool{}),
		Store:  st,
		Events: bus,
		Inbox:  NewStoreAgentInbox(st),
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}
	run, err := rt.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s", run.Status)
	}
	messages, err := st.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) < 4 || messages[3].Content[0].Text != "来自持久 inbox" {
		t.Fatalf("messages = %#v", messages)
	}
	remaining, err := st.DrainAgentInboxMessages(ctx, conversation.ID, "main", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("persistent inbox should be deleted after runtime drain: %#v", remaining)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/runtime -run TestRunDrainsPersistentInboxMessages -count=1
```

Expected: build fails because `NewStoreAgentInbox` and new `AgentInbox` signature are not implemented.

- [ ] **Step 3: Update runtime inbox interface**

Replace `internal/runtime/inbox.go` with context-aware interface and implementations:

```go
type AgentInbox interface {
	Add(ctx context.Context, message domain.Message) error
	Drain(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) ([]domain.Message, error)
}
```

Keep `MemoryAgentInbox` by wrapping old behavior under the new signatures. Add:

```go
type agentInboxStore interface {
	EnqueueAgentInboxMessage(ctx context.Context, message domain.AgentInboxMessage) error
	DrainAgentInboxMessages(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) ([]domain.AgentInboxMessage, error)
}

type StoreAgentInbox struct {
	store agentInboxStore
}

func NewStoreAgentInbox(store agentInboxStore) *StoreAgentInbox {
	return &StoreAgentInbox{store: store}
}

func (p *StoreAgentInbox) Add(ctx context.Context, message domain.Message) error {
	if p == nil || p.store == nil {
		return nil
	}
	return p.store.EnqueueAgentInboxMessage(ctx, domain.AgentInboxMessage{
		ID:             message.ID,
		ConversationID: message.ConversationID,
		AgentID:        message.AgentID,
		Role:           message.Role,
		Content:        firstTextContent(message.Content),
		Source:         domain.AgentInboxSourceEmployeeMessage,
		Mode:           domain.AgentInboxModeTrigger,
		AvailableAt:    message.CreatedAt,
		CreatedAt:      message.CreatedAt,
	})
}

func (p *StoreAgentInbox) Drain(ctx context.Context, conversationID domain.ID, agentID string, now time.Time) ([]domain.Message, error) {
	if p == nil || p.store == nil {
		return nil, nil
	}
	items, err := p.store.DrainAgentInboxMessages(ctx, conversationID, agentID, now)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Message, 0, len(items))
	for _, item := range items {
		out = append(out, item.ToMessage())
	}
	return out, nil
}
```

Add a private `firstTextContent` helper that joins text content blocks with newline. Preserve JSON notice payloads because current agent message notices are text content.

- [ ] **Step 4: Update runtime drain call**

In `internal/runtime/runtime.go`, change:

```go
messages := r.Inbox.Drain(state.Conversation.ID, state.AgentConfig.ID)
```

to:

```go
messages, err := r.Inbox.Drain(ctx, state.Conversation.ID, state.AgentConfig.ID, time.Now().UTC())
if err != nil {
	return 0, err
}
```

- [ ] **Step 5: Update tests for new inbox API**

Change test setup calls:

```go
if err := inbox.Add(ctx, domain.Message{...}); err != nil {
	t.Fatal(err)
}
```

Change direct drains:

```go
queued, err := inbox.Drain(ctx, conversation.ID, "general-1", time.Now().UTC())
if err != nil {
	t.Fatal(err)
}
```

- [ ] **Step 6: Use StoreAgentInbox in server**

In `internal/api/server.go`, change `newAgentInbox` to return store-backed inbox when a store exists:

```go
func newAgentInbox(rt *runtime.Runtime, st store.Store) runtime.AgentInbox {
	inbox := runtime.NewStoreAgentInbox(st)
	if rt != nil {
		rt.Inbox = inbox
	}
	return inbox
}
```

Update call site:

```go
inbox := newAgentInbox(rt, store)
```

If the concrete type field on `Server` currently requires `*runtime.MemoryAgentInbox`, change it to `runtime.AgentInbox`.

- [ ] **Step 7: Run runtime and API tests**

Run:

```bash
go test ./internal/runtime ./internal/api -run 'Inbox|TestRunDrainsPersistentInboxMessages|TestRunAppendsPendingUserInputAfterTools|TestRunOnlyDrainsPendingInputForCurrentAgent' -count=1
```

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add internal/runtime/inbox.go internal/runtime/runtime.go internal/runtime/runtime_test.go internal/api/server.go
git commit -m "feat: use persistent runtime inbox"
```

## Task 4: Route Gateway Deliveries Through Inbox

**Files:**
- Modify: `internal/gateway/gateway.go`
- Modify: `internal/gateway/gateway_test.go`
- Modify: `internal/tools/agent_gateway_test.go` only if interface fallout appears

- [ ] **Step 1: Update active-agent gateway tests for new API**

In `internal/gateway/gateway_test.go`, update direct `inbox.Drain` calls to the context-aware signature:

```go
queued, err := inbox.Drain(ctx, conversation.ID, "general-1", time.Now().UTC())
if err != nil {
	t.Fatal(err)
}
```

- [ ] **Step 2: Add idle delivery inbox-first test**

Add:

```go
func TestDeliverAgentMessageToIdleAgentQueuesBeforeStartingRun(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	started := make(chan runtime.RunInput, 1)
	service.StartRun = func(_ domain.ID, input runtime.RunInput) {
		started <- input
	}

	_, runID, err := service.DeliverAgentMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "general-1", "请处理", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if runID == "" {
		t.Fatal("idle trigger delivery should start a run")
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 0 {
		t.Fatalf("idle delivery should not write message before runtime drain, messages=%#v", messages)
	}
	queued, err := inbox.Drain(ctx, conversation.ID, "general-1", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(queued) != 1 || queued[0].Content[0].Text != "请处理" {
		t.Fatalf("queued = %#v", queued)
	}
	select {
	case input := <-started:
		if input.AgentID != "general-1" {
			t.Fatalf("started input = %#v", input)
		}
	case <-time.After(time.Second):
		t.Fatal("idle delivery did not start runtime")
	}
}
```

- [ ] **Step 3: Run gateway test to verify it fails**

Run:

```bash
go test ./internal/gateway -run 'TestDeliverAgentMessageToIdleAgentQueuesBeforeStartingRun|TestDeliverAgentMessageQueuesForRunningAgent' -count=1
```

Expected: new idle test fails because current idle path writes directly to messages before runtime drain.

- [ ] **Step 4: Change `deliverToAgentWithRunID` to inbox-first**

In `internal/gateway/gateway.go`, ensure `s.Inbox` is required for async delivery. Replace the direct idle path `Store.AddMessage` before runtime with:

```go
if s.Inbox == nil {
	return "", fmt.Errorf("missing agent inbox")
}
if err := s.Inbox.Add(ctx, message); err != nil {
	return "", err
}
```

For active agents, keep returning `""` run ID after enqueue. For idle agents, create/start run as before, but use the queued message ID as `RunInput.MessageID`.

Do not call `Store.AddMessage` in gateway for inbox-routed deliveries; runtime drain owns that write.

- [ ] **Step 5: Simplify `scheduleIdleInboxWake`**

Change `scheduleIdleInboxWake` so it only starts a run when messages exist, without manually writing drained messages. With persistent inbox, prefer a lightweight check by draining only in runtime. If no peek API exists, keep this method only for active-run completion wake and start a run with a synthetic `MessageID` from the first queued message returned by `Drain`, then immediately re-enqueue those messages is too complex. For the first implementation, remove the manual wake call for active agents and rely on trigger deliveries to start runs when target is idle. Keep active-running messages for runtime safety point only.

Concretely:

```go
// Remove s.scheduleIdleInboxWake(...) from the active-run branch.
```

Then remove or leave `scheduleIdleInboxWake` unused. If left unused, delete it in this task.

- [ ] **Step 6: Run gateway tests**

Run:

```bash
go test ./internal/gateway -count=1
```

Expected: PASS after updating tests that assumed direct idle writes.

- [ ] **Step 7: Commit**

```bash
git add internal/gateway/gateway.go internal/gateway/gateway_test.go internal/tools/agent_gateway_test.go
git commit -m "refactor: route gateway messages through inbox"
```

## Task 5: Add Inject-Only Entry Point

**Files:**
- Modify: `internal/gateway/gateway.go`
- Modify: `internal/gateway/gateway_test.go`

- [ ] **Step 1: Add inject-only service method test**

Add to `internal/gateway/gateway_test.go`:

```go
func TestInjectAgentMessageQueuesWithoutStartingRun(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(runID domain.ID, input runtime.RunInput) {
		t.Fatalf("inject-only should not start run: %s %#v", runID, input)
	}

	messageID, err := service.InjectAgentMessage(ctx, conversation.ID, "general-1", "下次运行时提醒", map[string]any{"source": "profile_change"})
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" {
		t.Fatal("messageID is empty")
	}
	queued, err := inbox.Drain(ctx, conversation.ID, "general-1", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(queued) != 1 || queued[0].Content[0].Text != "下次运行时提醒" {
		t.Fatalf("queued = %#v", queued)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
go test ./internal/gateway -run TestInjectAgentMessageQueuesWithoutStartingRun -count=1
```

Expected: build fails because `InjectAgentMessage` does not exist.

- [ ] **Step 3: Implement `InjectAgentMessage`**

Add to `internal/gateway/gateway.go`:

```go
func (s *Service) InjectAgentMessage(ctx context.Context, conversationID domain.ID, agentID string, content string, metadata map[string]any) (domain.ID, error) {
	if s.Inbox == nil {
		return "", fmt.Errorf("missing agent inbox")
	}
	conversation, err := s.Store.GetConversation(ctx, conversationID)
	if err != nil {
		return "", err
	}
	if !conversationHasAgent(conversation, agentID) {
		return "", fmt.Errorf("target agent %s not found", agentID)
	}
	now := time.Now().UTC()
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		AgentID:        agentID,
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: content}},
		CreatedAt:      now,
	}
	if err := s.Inbox.Add(ctx, message); err != nil {
		return "", err
	}
	return message.ID, nil
}
```

If there is already a helper equivalent to `conversationHasAgent`, reuse it. Otherwise add a private helper in `gateway.go`.

- [ ] **Step 4: Run inject-only test**

Run:

```bash
go test ./internal/gateway -run TestInjectAgentMessageQueuesWithoutStartingRun -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/gateway/gateway.go internal/gateway/gateway_test.go
git commit -m "feat: add inject-only agent inbox delivery"
```

## Task 6: Full Verification

**Files:**
- No planned source edits unless verification exposes a regression.

- [ ] **Step 1: Run focused backend suites**

Run:

```bash
go test ./internal/store ./internal/runtime ./internal/gateway ./internal/api ./internal/tools -count=1
```

Expected: PASS.

- [ ] **Step 2: Run full backend suite**

Run:

```bash
go test ./...
```

Expected: PASS except known unrelated failures from untracked `tmp/` packages if they still exist in the worktree. If `tmp/workstation-regenerated/...` fails with duplicate `main`, record it as unrelated and do not delete user files.

- [ ] **Step 3: Run frontend build**

Run:

```bash
npm --prefix web run build
```

Expected: PASS. Vite may warn about chunks over 500 kB; that warning is not caused by inbox work.

- [ ] **Step 4: Check staged scope**

Run:

```bash
git status --short
git diff --check
```

Expected: only inbox-related files are modified by this work; no whitespace errors.

- [ ] **Step 5: Final commit if verification required fixes**

If verification required small fixes, commit them:

```bash
git add internal/domain internal/store internal/runtime internal/gateway internal/api internal/tools
git commit -m "test: verify persistent agent inbox"
```

If no fixes were needed after Task 5, do not create an empty commit.

## Self-Review

- Spec coverage: tasks cover persistent queue model, drain deletion, trigger and inject-only modes, runtime drain, gateway unification, store persistence, and verification.
- Placeholder scan: no placeholder steps remain; every code-changing step has concrete code or exact replacement behavior.
- Type consistency: `domain.AgentInboxMessage`, `AgentInboxMode`, `AgentInboxSource`, `AgentInbox.Add`, `AgentInbox.Drain`, and store method names are consistent across tasks.
