package runtime

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

func TestMemorySearchFiltersArchivedStatuses(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	writeRuntimeTestFile(t, filepath.Join(workspace, "memory", "facts", "active.md"), "# 活跃偏好\n\n状态：active\n\n用户喜欢橙子。\n")
	writeRuntimeTestFile(t, filepath.Join(workspace, "memory", "facts", "dormant.md"), "# 休眠偏好\n\n状态：dormant\n\n用户喜欢苹果。\n")
	writeRuntimeTestFile(t, filepath.Join(workspace, "memory", "facts", "superseded.md"), "# 旧偏好\n\n状态：superseded\n\n用户喜欢香蕉。\n")
	result, err := (MemorySearchTool{}).Execute(ctx, tools.Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "search-governance",
			Name:      "search_memory",
			Arguments: map[string]any{"query": "用户喜欢什么", "limit": 5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "facts/active.md") {
		t.Fatalf("active memory missing: %s", result.Content)
	}
	if strings.Contains(result.Content, "facts/dormant.md") || strings.Contains(result.Content, "facts/superseded.md") {
		t.Fatalf("archived statuses should be filtered: %s", result.Content)
	}
}

func TestApplyMemoryGovernanceArchivesDormantMemories(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	memoryPath := filepath.Join(workspace, "memory")
	oldTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 6, 4, 0, 0, 0, 0, time.UTC)
	targetPath := filepath.Join(memoryPath, "facts", "old.md")
	writeRuntimeTestFile(t, targetPath, "# 旧偏好\n\n状态：active\n中性反馈：3\n最后回忆：2025-01-01T00:00:00Z\n\n用户曾经喜欢西瓜。\n")
	if err := os.Chtimes(targetPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	report, err := ApplyMemoryGovernance(ctx, memoryPath, MemoryGovernanceConfig{
		Now:          now,
		DormantAfter: 90 * 24 * time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Archived) != 1 || report.Archived[0] != "facts/old.md" {
		t.Fatalf("report = %#v", report)
	}
	content := readMemoryEvalFile(t, targetPath)
	if !strings.Contains(content, "状态：dormant") {
		t.Fatalf("memory was not marked dormant:\n%s", content)
	}
	archive := readMemoryEvalFile(t, filepath.Join(memoryPath, "archive", "dormant.md"))
	if !strings.Contains(archive, "[[facts/old.md]]") {
		t.Fatalf("archive missing link:\n%s", archive)
	}
}

func TestApplyMemoryGovernanceKeepsPositiveMemories(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	memoryPath := filepath.Join(workspace, "memory")
	targetPath := filepath.Join(memoryPath, "facts", "important.md")
	writeRuntimeTestFile(t, targetPath, "# 重要偏好\n\n状态：active\n正反馈：5\n最后回忆：2025-01-01T00:00:00Z\n\n用户喜欢可追溯证据。\n")
	report, err := ApplyMemoryGovernance(ctx, memoryPath, MemoryGovernanceConfig{
		Now:             time.Date(2026, 6, 4, 0, 0, 0, 0, time.UTC),
		DormantAfter:    90 * 24 * time.Hour,
		ArchiveFeedback: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Archived) != 0 {
		t.Fatalf("positive memory should not be archived: %#v", report)
	}
	content := readMemoryEvalFile(t, targetPath)
	if strings.Contains(content, "状态：dormant") {
		t.Fatalf("positive memory was marked dormant:\n%s", content)
	}
}
