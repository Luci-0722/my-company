package memory_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/memory"
)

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
