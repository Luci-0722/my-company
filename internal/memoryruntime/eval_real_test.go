package memoryruntime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	openai "nocode_go/internal/llm/openai"
	"nocode_go/internal/memory"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestMemorySystemRealModelEvaluation(t *testing.T) {
	if firstNonEmpty(os.Getenv("NOCODE_MEMORY_EVAL_REAL"), os.Getenv("NOCODE_MEMORY_REAL_EVAL")) != "1" {
		t.Skip("设置 NOCODE_MEMORY_EVAL_REAL=1 后运行真实模型记忆评测")
	}
	apiKey := firstNonEmpty(os.Getenv("NOCODE_MEMORY_EVAL_LLM_API_KEY"), os.Getenv("NOCODE_MEMORY_EVAL_CHAT_API_KEY"), os.Getenv("DEEPSEEK_API_KEY"))
	if apiKey == "" {
		t.Skip("缺少 NOCODE_MEMORY_EVAL_LLM_API_KEY 或 DEEPSEEK_API_KEY")
	}
	baseURL := firstNonEmpty(os.Getenv("NOCODE_MEMORY_EVAL_LLM_BASE_URL"), os.Getenv("NOCODE_MEMORY_EVAL_CHAT_BASE_URL"), "https://api.deepseek.com/v1")
	model := firstNonEmpty(os.Getenv("NOCODE_MEMORY_EVAL_LLM_MODEL"), os.Getenv("NOCODE_MEMORY_EVAL_CHAT_MODEL"), "deepseek-v4-flash")
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	memoryHome := t.TempDir()
	rawStore := store.NewMemoryStore()
	conversation := domain.Conversation{
		ID:            "conv-real-eval",
		Title:         "真实记忆评测",
		WorkspacePath: t.TempDir(),
	}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	employee := domain.AgentConfig{
		ID:      "agent-real-eval",
		Name:    "真实评测员工",
		Enabled: true,
	}
	rawMessages := []domain.Message{
		{
			ID:             "msg-real-pref",
			ConversationID: conversation.ID,
			AgentID:        employee.ID,
			Role:           domain.RoleUser,
			Content:        textContent("用户明确说：我喜欢吃橙子，不喜欢把旧报告噪声当成当前事实。"),
			CreatedAt:      time.Now().UTC(),
		},
		{
			ID:             "msg-real-work",
			ConversationID: conversation.ID,
			AgentID:        employee.ID,
			Role:           domain.RoleUser,
			Content:        textContent("当前工作是在 nocode_go 里实现 Markdown 记忆图、recall 工具和 recall 影响评价。"),
			CreatedAt:      time.Now().UTC(),
		},
	}
	for _, message := range rawMessages {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	parent := &runtime.Runtime{
		LLM: openai.Client{
			APIKey:  apiKey,
			BaseURL: baseURL,
		},
		Store:        rawStore,
		DefaultModel: model,
		Limits:       runtime.Limits{MaxIterations: memory.DefaultAgentMaxIterations, MaxToolCalls: memory.DefaultAgentMaxToolCalls},
	}
	memoryAgent := RuntimeBackedMemoryAgent{
		Runtime:        parent,
		MemoryRootPath: memoryHome,
		Model:          model,
		MaxIterations:  memory.DefaultAgentMaxIterations,
		MaxToolCalls:   memory.DefaultAgentMaxToolCalls,
	}
	parent.Memory = memoryAgent
	organizeResult, err := memoryAgent.OrganizeMemory(ctx, memory.OrganizeRequest{
		Conversation: conversation,
		AgentConfig:  employee,
		Run:          domain.Run{ID: "run-real-organize"},
		Messages:     rawMessages,
	})
	if err != nil {
		t.Fatalf("OrganizeMemory() error = %v", err)
	}
	root := memory.AgentWorkspacePath(memoryHome, conversation.ID, employee.ID)
	allMemory := readRealEvalMemoryTree(t, filepath.Join(root, "memory"))
	assertRealEvalContains(t, "organize current mind", organizeResult.CurrentMind, []string{"橙子", "记忆"})
	assertRealEvalContains(t, "memory files", allMemory, []string{"橙子", "msg-real-pref"})
	recallResult, err := memoryAgent.RecallMemory(ctx, memory.RecallRequest{
		Conversation: conversation,
		AgentConfig:  employee,
		Query:        "用户喜欢吃什么水果？这条记忆有什么证据？",
	})
	if err != nil {
		t.Fatalf("RecallMemory() error = %v", err)
	}
	assertRealEvalContains(t, "recall result", recallResult.Content, []string{"橙子", "msg-real-pref"})
	err = memoryAgent.ReviewRecallImpact(ctx, memory.ImpactReviewRequest{
		Conversation: conversation,
		AgentConfig:  employee,
		Run:          domain.Run{ID: "run-real-main"},
		RecallRecords: []memory.RecallRecord{{
			Query:  "用户喜欢吃什么水果？这条记忆有什么证据？",
			Result: recallResult.Content,
		}},
		Messages: []domain.Message{{
			ID:             "msg-real-answer",
			ConversationID: conversation.ID,
			AgentID:        employee.ID,
			Role:           domain.RoleAssistant,
			Content:        textContent("用户喜欢吃橙子，证据是 msg-real-pref。"),
		}},
	})
	if err != nil {
		t.Fatalf("ReviewRecallImpact() error = %v", err)
	}
	history := readRealEvalMemoryTree(t, filepath.Join(root, "memory", "history"))
	assertRealEvalContains(t, "review history", history, []string{"impact_review", "recall"})
}

func readRealEvalMemoryTree(t *testing.T, root string) string {
	t.Helper()
	var builder strings.Builder
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		builder.WriteString("\n--- ")
		builder.WriteString(path)
		builder.WriteString(" ---\n")
		builder.Write(content)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return builder.String()
}

func assertRealEvalContains(t *testing.T, name string, text string, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Fatalf("%s missing %q:\n%s", name, want, text)
		}
	}
}
