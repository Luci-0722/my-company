package memory_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/memory"
)

func TestValidateMemoryGraphReportsEvidenceAndCurrentIssues(t *testing.T) {
	memoryPath := filepath.Join(t.TempDir(), "memory")
	writeMemoryTestFile(t, filepath.Join(memoryPath, "current.md"), "# 当前头脑\n\n## 当前任务\n\n## 回忆线索\n- [[facts/no-evidence.md]]\n")
	writeMemoryTestFile(t, filepath.Join(memoryPath, "facts", "no-evidence.md"), "# 无证据事实\n\n类型：fact\n状态：active\n\n## 内容\n- 用户喜欢橙子。\n")
	writeMemoryTestFile(t, filepath.Join(memoryPath, "skills", "floating.md"), "# 悬空技能\n\n类型：skill\n状态：active\n\n## 操作规则\n- 做事情。\n")

	report, err := memory.ValidateMemoryGraph(context.Background(), memoryPath)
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
	writeMemoryTestFile(t, filepath.Join(memoryPath, "facts", "old.md"), "# 旧事实\n\n类型：fact\n状态：superseded\n\n## 内容\n- 用户喜欢香蕉。\n\n## 证据\n- [[raw:msg-old]]\n")
	writeMemoryTestFile(t, filepath.Join(memoryPath, "facts", "conflict.md"), "# 冲突事实\n\n类型：fact\n状态：conflicted\n\n## 内容\n- 用户喜欢苹果。\n\n## 证据\n- [[raw:msg-conflict]]\n\n## 冲突\n")

	report, err := memory.ValidateMemoryGraph(context.Background(), memoryPath)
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
	if err := memory.EnsureGraph(context.Background(), filepath.Dir(memoryPath), time.Date(2026, 6, 4, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	report, err := memory.ValidateMemoryGraph(context.Background(), memoryPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Issues) != 0 {
		t.Fatalf("candidate templates should be valid: %#v", report)
	}
}

func memoryValidationReportContains(report memory.MemoryValidationReport, text string) bool {
	for _, issue := range report.Issues {
		if strings.Contains(issue, text) {
			return true
		}
	}
	return false
}
