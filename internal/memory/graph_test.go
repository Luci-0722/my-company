package memory_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/memory"
)

func TestEnsureGraphStartsWithMinimalFlexibleSkeleton(t *testing.T) {
	workspace := t.TempDir()
	when := time.Date(2026, 6, 5, 12, 0, 0, 0, time.UTC)
	if err := memory.EnsureGraph(t.Context(), workspace, when); err != nil {
		t.Fatal(err)
	}

	memoryPath := filepath.Join(workspace, "memory")
	for _, dir := range []string{"topics", "episodes", "facts", "skills", "history", "archive"} {
		info, err := os.Stat(filepath.Join(memoryPath, dir))
		if err != nil {
			t.Fatalf("初始记忆目录缺少 %s: %v", dir, err)
		}
		if !info.IsDir() {
			t.Fatalf("%s 应该是目录", dir)
		}
	}

	for _, path := range []string{
		"facts/user-preferences.md",
		"facts/project-rules.md",
		"facts/collaboration-rules.md",
		"facts/memory-current-head.md",
		"skills/chinese-comments-and-docs.md",
		"skills/frontend-qa-workflow.md",
		"skills/memory-graph-maintenance.md",
	} {
		if _, err := os.Stat(filepath.Join(memoryPath, filepath.FromSlash(path))); !os.IsNotExist(err) {
			t.Fatalf("初始记忆图不应预创建空模板页 %s，err=%v", path, err)
		}
	}

	indexContent, err := os.ReadFile(filepath.Join(memoryPath, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"[[facts/user-preferences.md]]", "[[skills/frontend-qa-workflow.md]]"} {
		if strings.Contains(string(indexContent), forbidden) {
			t.Fatalf("index.md 不应链接空模板页 %s:\n%s", forbidden, string(indexContent))
		}
	}
}

func TestAppendMemoryHistorySplitsLargeMonthlyFileByDay(t *testing.T) {
	workspace := t.TempDir()
	when := time.Date(2026, 6, 5, 12, 0, 0, 0, time.UTC)
	historyDir := filepath.Join(workspace, "memory", "history")
	if err := os.MkdirAll(historyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	monthlyPath := filepath.Join(historyDir, "2026-06.md")
	if err := os.WriteFile(monthlyPath, []byte("# 2026-06 记忆历程\n\n"+strings.Repeat("x", 300*1024)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := memory.AppendHistory(workspace, memory.MemoryHistoryEntry{
		Time:    when,
		Kind:    "organize",
		Summary: "大文件拆分验证",
	}); err != nil {
		t.Fatal(err)
	}
	dailyContent, err := os.ReadFile(filepath.Join(historyDir, "2026-06-05.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(dailyContent), "大文件拆分验证") {
		t.Fatalf("daily history content = %q", string(dailyContent))
	}
	monthlyContent, err := os.ReadFile(monthlyPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(monthlyContent), "大文件拆分验证") {
		t.Fatalf("monthly file should not receive new entry after split")
	}
}
