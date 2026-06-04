package runtime

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/store"
)

func TestValidateMemoryGraphReportsEvidenceAndCurrentIssues(t *testing.T) {
	memoryPath := filepath.Join(t.TempDir(), "memory")
	writeRuntimeTestFile(t, filepath.Join(memoryPath, "current.md"), "# 当前头脑\n\n## 当前任务\n\n## 回忆线索\n- [[facts/no-evidence.md]]\n")
	writeRuntimeTestFile(t, filepath.Join(memoryPath, "facts", "no-evidence.md"), "# 无证据事实\n\n类型：fact\n状态：active\n\n## 内容\n- 用户喜欢橙子。\n")
	writeRuntimeTestFile(t, filepath.Join(memoryPath, "skills", "floating.md"), "# 悬空技能\n\n类型：skill\n状态：active\n\n## 操作规则\n- 做事情。\n")

	report, err := ValidateMemoryGraph(context.Background(), memoryPath)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"current.md 缺少 ## 已确定",
		"current.md 缺少 ## 待确认",
		"current.md 缺少 ## 短期工作痕迹",
		"facts/no-evidence.md active fact 缺少 raw 证据",
		"skills/floating.md active skill 缺少 fact 或 episode 来源",
	}
	for _, item := range want {
		if !memoryValidationReportContains(report, item) {
			t.Fatalf("validation report missing %q: %#v", item, report)
		}
	}
}

func TestValidateMemoryGraphReportsConflictAndSupersededWithoutExplanation(t *testing.T) {
	memoryPath := filepath.Join(t.TempDir(), "memory")
	writeRuntimeTestFile(t, filepath.Join(memoryPath, "facts", "old.md"), "# 旧事实\n\n类型：fact\n状态：superseded\n\n## 内容\n- 用户喜欢香蕉。\n\n## 证据\n- [[raw:msg-old]]\n")
	writeRuntimeTestFile(t, filepath.Join(memoryPath, "facts", "conflict.md"), "# 冲突事实\n\n类型：fact\n状态：conflicted\n\n## 内容\n- 用户喜欢苹果。\n\n## 证据\n- [[raw:msg-conflict]]\n\n## 冲突\n")

	report, err := ValidateMemoryGraph(context.Background(), memoryPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"facts/old.md superseded 记忆缺少 ## 取代说明",
		"facts/conflict.md conflicted 记忆缺少 ## 冲突说明",
	} {
		if !memoryValidationReportContains(report, want) {
			t.Fatalf("validation report missing %q: %#v", want, report)
		}
	}
}

func TestValidateMemoryGraphAcceptsCandidateTemplates(t *testing.T) {
	memoryPath := filepath.Join(t.TempDir(), "memory")
	if err := ensureMemoryGraph(context.Background(), filepath.Dir(memoryPath), time.Date(2026, 6, 4, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	report, err := ValidateMemoryGraph(context.Background(), memoryPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Issues) != 0 {
		t.Fatalf("candidate templates should be valid: %#v", report)
	}
}

func TestMemoryAgentRecordsValidationIssuesAfterOrganize(t *testing.T) {
	ctx := context.Background()
	memoryHome := t.TempDir()
	client := &scriptedClient{streams: [][]llm.Chunk{
		{
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
				ID:   "write-invalid-fact",
				Name: "write",
				Arguments: map[string]any{
					"file_path": "memory/facts/no-evidence.md",
					"content":   "# 无证据事实\n\n类型：fact\n状态：active\n\n## 内容\n- 用户喜欢橙子。\n",
				},
			}},
			{Type: llm.ChunkDone},
		},
		{
			{Type: llm.ChunkText, Text: "## 当前头脑\n已整理。"},
			{Type: llm.ChunkDone},
		},
	}}
	parent := &Runtime{LLM: client, Store: store.NewMemoryStore(), Limits: Limits{MaxIterations: 4, MaxToolCalls: 8}}
	memoryAgent := RuntimeBackedMemoryAgent{Runtime: parent, MemoryRootPath: memoryHome, MaxIterations: 4, MaxToolCalls: 8}
	parent.MemoryAgent = memoryAgent
	_, err := memoryAgent.OrganizeMemory(ctx, MemoryAgentRequest{
		Conversation: domain.Conversation{ID: "conv-validate", WorkspacePath: t.TempDir()},
		AgentConfig:  domain.AgentConfig{ID: "agent-validate", Name: "校验员工"},
		Run:          domain.Run{ID: "run-validate"},
		Messages:     []domain.Message{{ID: "msg-validate", Role: domain.RoleUser, Content: textContent("用户喜欢橙子")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	history := readMemoryEvalFile(t, filepath.Join(memoryHome, "conversations", "conv-validate", "agents", "agent-validate", "memory", "history", time.Now().UTC().Format("2006-01")+".md"))
	if !strings.Contains(history, "validation") || !strings.Contains(history, "facts/no-evidence.md active fact 缺少 raw 证据") {
		t.Fatalf("history missing validation issue:\n%s", history)
	}
}

func memoryValidationReportContains(report MemoryValidationReport, text string) bool {
	for _, issue := range report.Issues {
		if strings.Contains(issue, text) {
			return true
		}
	}
	return false
}
