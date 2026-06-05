package runtime

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/memory"
	"nocode_go/internal/tools"
)

// RecallTool 让主 Agent 按自然语言 query 请求 Memory Agent 回忆相关记忆。
type RecallTool struct {
	Runtime *Runtime
}

func (t RecallTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           "recall",
		Description:    "向该员工的记忆管理员发起只读回忆请求，按 query 找回相关长期记忆、节点和证据。",
		PermissionMode: tools.PermissionReadonly,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "想回忆的问题或线索。",
				},
			},
			"required":             []string{"query"},
			"additionalProperties": false,
		},
	}
}

func (t RecallTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	query := strings.TrimSpace(memoryToolStringArg(exec.Call.Arguments, "query"))
	if query == "" {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "缺少 query。", IsError: true}, nil
	}
	if t.Runtime == nil || t.Runtime.Memory == nil {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前员工没有可用的记忆管理员。", IsError: true}, nil
	}
	result, err := t.Runtime.Memory.RecallMemory(ctx, memory.RecallRequest{
		Conversation:  exec.Conversation,
		AgentConfig:   exec.AgentConfig,
		Query:         query,
		WorkspacePath: exec.WorkspacePath,
	})
	if err != nil {
		return domain.ToolResult{}, err
	}
	content := strings.TrimSpace(result.Content)
	if content == "" {
		content = "没有回忆到相关记忆。"
	}
	t.Runtime.appendMemoryRecallRecord(exec.RunID, memory.RecallRecord{
		Query:     query,
		Result:    content,
		CreatedAt: time.Now().UTC(),
	})
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content}, nil
}

func memoryToolStringArg(arguments map[string]any, key string) string {
	value, ok := arguments[key]
	if !ok || value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

func (r *Runtime) appendMemoryRecallRecord(runID domain.ID, record memory.RecallRecord) {
	if r == nil || runID == "" {
		return
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = time.Now().UTC()
	}
	value, _ := r.runRecallRecords.LoadOrStore(runID, &memoryRecallRecordList{})
	list := value.(*memoryRecallRecordList)
	list.append(record)
}

func (r *Runtime) memoryRecallRecords(runID domain.ID) []memory.RecallRecord {
	if r == nil || runID == "" {
		return nil
	}
	value, ok := r.runRecallRecords.Load(runID)
	if !ok {
		return nil
	}
	list := value.(*memoryRecallRecordList)
	return list.records()
}

func (r *Runtime) reviewRecallImpact(ctx context.Context, state *domain.AgentState) error {
	if r == nil || r.Memory == nil || state == nil {
		return nil
	}
	records := r.memoryRecallRecords(state.Run.ID)
	if len(records) == 0 {
		return nil
	}
	return r.Memory.ReviewRecallImpact(ctx, memory.ImpactReviewRequest{
		Conversation:  state.Conversation,
		AgentConfig:   state.AgentConfig,
		Run:           state.Run,
		RecallRecords: records,
		Messages:      append([]domain.Message(nil), state.Messages...),
	})
}

type memoryRecallRecordList struct {
	mu    sync.Mutex
	items []memory.RecallRecord
}

func (l *memoryRecallRecordList) append(record memory.RecallRecord) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.items = append(l.items, record)
}

func (l *memoryRecallRecordList) records() []memory.RecallRecord {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]memory.RecallRecord(nil), l.items...)
}
