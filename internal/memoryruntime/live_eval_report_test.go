package memoryruntime

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMemoryRuntimeLiveEvalReportPathResolvesFromRepositoryRoot(t *testing.T) {
	got := memoryRuntimeLiveEvalReportPath("docs/memory-evaluation/live.md")
	want := filepath.Join(memoryRuntimeRepositoryRoot(), "docs", "memory-evaluation", "live.md")
	if got != want {
		t.Fatalf("report path = %q, want %q", got, want)
	}
}

func TestMemoryRuntimeLiveEvalReportIncludesRecallOutputSnippets(t *testing.T) {
	summary := memoryRuntimeLiveEvalSummary{
		Results: []memoryRuntimeLiveEvalCaseResult{{
			Case: memoryRuntimeLiveEvalCase{
				Name: "橙色界面不能污染水果偏好召回",
				Tags: []string{"overbroad"},
			},
			RecallOutputs: []string{"## 回忆结果\n用户喜欢橙子。\n\n## 证据\n- [[raw:raw-orange-fruit]]"},
		}},
	}
	report := renderMemoryRuntimeLiveEvalReport(summary)
	for _, want := range []string{
		"#### Recall 输出 1",
		"用户喜欢橙子。",
		"[[raw:raw-orange-fruit]]",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q:\n%s", want, report)
		}
	}
}
