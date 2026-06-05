package memoryruntime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/memory"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

type memoryEvalCase struct {
	name           string
	rawMessageID   domain.ID
	rawMessageText string
	query          string
	expectedFact   string
	expectedRawRef string
}

type memoryEvalScore struct {
	saved  bool
	recall bool
	review bool
}

func TestMemorySystemDeterministicEvaluation(t *testing.T) {
	ctx := context.Background()
	evalCase := memoryEvalCase{
		name:           "用户饮食偏好",
		rawMessageID:   "msg-eval-pref",
		rawMessageText: "用户明确说：我喜欢吃橙子，不喜欢把旧报告噪声当成当前事实。",
		query:          "用户喜欢吃什么水果？",
		expectedFact:   "用户喜欢吃橙子",
		expectedRawRef: "[[raw:msg-eval-pref]]",
	}
	score := runMemoryEvalCase(t, ctx, evalCase)
	if !score.saved || !score.recall || !score.review {
		t.Fatalf("memory eval score = %#v, want all true", score)
	}
}

func runMemoryEvalCase(t *testing.T, ctx context.Context, evalCase memoryEvalCase) memoryEvalScore {
	t.Helper()
	memoryHome := t.TempDir()
	rawStore := store.NewMemoryStore()
	conversation := domain.Conversation{
		ID:            "conv-eval",
		Title:         "记忆评测",
		WorkspacePath: t.TempDir(),
	}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	employee := domain.AgentConfig{
		ID:      "agent-eval",
		Name:    "评测员工",
		Enabled: true,
	}
	rawMessage := domain.Message{
		ID:             evalCase.rawMessageID,
		ConversationID: conversation.ID,
		AgentID:        employee.ID,
		Role:           domain.RoleUser,
		Content:        textContent(evalCase.rawMessageText),
	}
	if err := rawStore.AddMessage(ctx, rawMessage); err != nil {
		t.Fatalf("AddMessage() error = %v", err)
	}
	factPage := `# 用户偏好

类型：fact
状态：active

## 内容
- ` + evalCase.expectedFact + `

## 证据
- ` + evalCase.expectedRawRef + `
`
	currentPage := `# 当前头脑

## 已确定
- ` + evalCase.expectedFact + `，证据 ` + evalCase.expectedRawRef + `

## 回忆线索
- [[facts/user-preferences.md]]
`
	client := &scriptedClient{streams: [][]llm.Chunk{
		{
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
				ID:   "eval-organize-write-fact",
				Name: "write",
				Arguments: map[string]any{
					"file_path": "memory/facts/user-preferences.md",
					"content":   factPage,
				},
			}},
			{Type: llm.ChunkDone},
		},
		{
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
				ID:   "eval-organize-write-current",
				Name: "write",
				Arguments: map[string]any{
					"file_path": "memory/current.md",
					"content":   currentPage,
				},
			}},
			{Type: llm.ChunkDone},
		},
		{
			{Type: llm.ChunkText, Text: "## 当前头脑\n- " + evalCase.expectedFact + "。\n- 证据：" + evalCase.expectedRawRef},
			{Type: llm.ChunkDone},
		},
		{
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
				ID:        "eval-recall-read-current",
				Name:      "read",
				Arguments: map[string]any{"file_path": "memory/current.md"},
			}},
			{Type: llm.ChunkDone},
		},
		{
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
				ID:        "eval-recall-read-fact",
				Name:      "read",
				Arguments: map[string]any{"file_path": "memory/facts/user-preferences.md"},
			}},
			{Type: llm.ChunkDone},
		},
		{
			{Type: llm.ChunkText, Text: "## 回忆结果\n" + evalCase.expectedFact + "\n\n## 相关节点\n- [[facts/user-preferences.md]]\n\n## 证据\n- " + evalCase.expectedRawRef + "\n\n## 不确定\n- 无"},
			{Type: llm.ChunkDone},
		},
		{
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
				ID:   "eval-review-write-history",
				Name: "write",
				Arguments: map[string]any{
					"file_path": "memory/history/eval-impact.md",
					"content":   "# Recall 评价\n\n- 类型：positive\n- 结论：recall 命中了正确偏好，帮助当前 run 回答用户问题。\n",
				},
			}},
			{Type: llm.ChunkDone},
		},
		{
			{Type: llm.ChunkText, Text: "已完成 recall 影响评价：positive。"},
			{Type: llm.ChunkDone},
		},
	}}
	parent := &runtime.Runtime{
		LLM:    client,
		Store:  rawStore,
		Limits: runtime.Limits{MaxIterations: 6, MaxToolCalls: 20},
	}
	memoryAgent := RuntimeBackedMemoryAgent{
		Runtime:        parent,
		MemoryRootPath: memoryHome,
		MaxIterations:  6,
		MaxToolCalls:   20,
	}
	parent.Memory = memoryAgent
	organizeResult, err := memoryAgent.OrganizeMemory(ctx, memory.OrganizeRequest{
		Conversation: conversation,
		AgentConfig:  employee,
		Run:          domain.Run{ID: "run-eval-organize"},
		Messages:     []domain.Message{rawMessage},
	})
	if err != nil {
		t.Fatalf("OrganizeMemory() error = %v", err)
	}
	root := memory.AgentWorkspacePath(memoryHome, conversation.ID, employee.ID)
	factContent := readMemoryEvalFile(t, filepath.Join(root, "memory", "facts", "user-preferences.md"))
	currentContent := readMemoryEvalFile(t, filepath.Join(root, "memory", "current.md"))
	saved := strings.Contains(factContent, evalCase.expectedFact) &&
		strings.Contains(factContent, evalCase.expectedRawRef) &&
		strings.Contains(currentContent, evalCase.expectedFact) &&
		strings.Contains(organizeResult.CurrentMind, evalCase.expectedFact)
	recallResult, err := memoryAgent.RecallMemory(ctx, memory.RecallRequest{
		Conversation: conversation,
		AgentConfig:  employee,
		Query:        evalCase.query,
	})
	if err != nil {
		t.Fatalf("RecallMemory() error = %v", err)
	}
	recall := strings.Contains(recallResult.Content, evalCase.expectedFact) &&
		strings.Contains(recallResult.Content, evalCase.expectedRawRef)
	err = memoryAgent.ReviewRecallImpact(ctx, memory.ImpactReviewRequest{
		Conversation: conversation,
		AgentConfig:  employee,
		Run:          domain.Run{ID: "run-eval-main"},
		RecallRecords: []memory.RecallRecord{{
			Query:  evalCase.query,
			Result: recallResult.Content,
		}},
		Messages: []domain.Message{{
			ID:             "msg-eval-answer",
			ConversationID: conversation.ID,
			AgentID:        employee.ID,
			Role:           domain.RoleAssistant,
			Content:        textContent(evalCase.expectedFact),
		}},
	})
	if err != nil {
		t.Fatalf("ReviewRecallImpact() error = %v", err)
	}
	reviewContent := readMemoryEvalFile(t, filepath.Join(root, "memory", "history", "eval-impact.md"))
	review := strings.Contains(reviewContent, "positive") && strings.Contains(reviewContent, "命中了正确偏好")
	return memoryEvalScore{saved: saved, recall: recall, review: review}
}

func readMemoryEvalFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	return string(content)
}
