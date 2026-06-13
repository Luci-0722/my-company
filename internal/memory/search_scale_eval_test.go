package memory_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/memory"
	"nocode_go/internal/tools"
)

type memorySearchScaleEvaluationReport struct {
	Cases    []memorySearchScaleEvaluationCase
	Markdown string
}

type memorySearchScaleEvaluationCase struct {
	DocumentCount int
	Iterations    int
	HitRate       float64
	ColdSearch    time.Duration
	P50           time.Duration
	P95           time.Duration
}

func TestMemorySearchScaleEvaluationSmoke(t *testing.T) {
	report := runMemorySearchScaleEvaluation(t, []int{25}, 2)
	if len(report.Cases) != 1 {
		t.Fatalf("case count = %d", len(report.Cases))
	}
	result := report.Cases[0]
	if result.DocumentCount != 25 {
		t.Fatalf("document count = %d", result.DocumentCount)
	}
	if result.HitRate != 1 {
		t.Fatalf("hit rate = %.2f", result.HitRate)
	}
	for _, want := range []string{"search p50", "search p95", "25 个 Markdown 记忆页"} {
		if !strings.Contains(report.Markdown, want) {
			t.Fatalf("report missing %q:\n%s", want, report.Markdown)
		}
	}
}

func TestMemorySearchScaleEvaluationReport(t *testing.T) {
	if os.Getenv("NOCODE_MEMORY_SEARCH_SCALE_EVAL") != "1" {
		t.Skip("set NOCODE_MEMORY_SEARCH_SCALE_EVAL=1 to write the search scale evaluation report")
	}
	report := runMemorySearchScaleEvaluation(t, []int{100, 1000}, 20)
	path := os.Getenv("NOCODE_MEMORY_SEARCH_SCALE_REPORT")
	if strings.TrimSpace(path) == "" {
		path = filepath.Join(memoryTestRepoRoot(t), "docs", "memory-evaluation", "2026-06-14-search-scale.md")
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(memoryTestRepoRoot(t), path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(report.Markdown), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + report.Markdown)
}

func memoryTestRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found while resolving repository root")
		}
		dir = parent
	}
}

func runMemorySearchScaleEvaluation(t *testing.T, documentCounts []int, iterations int) memorySearchScaleEvaluationReport {
	t.Helper()
	if iterations <= 0 {
		t.Fatal("iterations must be positive")
	}
	report := memorySearchScaleEvaluationReport{
		Cases: make([]memorySearchScaleEvaluationCase, 0, len(documentCounts)),
	}
	for _, documentCount := range documentCounts {
		workspace := t.TempDir()
		writeMemorySearchScaleDataset(t, filepath.Join(workspace, "memory"), documentCount)
		caseResult := runMemorySearchScaleCase(t, workspace, documentCount, iterations)
		report.Cases = append(report.Cases, caseResult)
	}
	report.Markdown = renderMemorySearchScaleReport(report.Cases)
	return report
}

func writeMemorySearchScaleDataset(t *testing.T, memoryPath string, documentCount int) {
	t.Helper()
	if documentCount < 1 {
		t.Fatal("document count must be positive")
	}
	targetPath := filepath.Join(memoryPath, "facts", "memory-eval-target.md")
	writeMemoryTestFile(t, targetPath, strings.Join([]string{
		"# 长期记忆评测目标",
		"",
		"类型：fact",
		"状态：active",
		"",
		"长期记忆系统当前重点是优化目录结构和 Memory Agent 系统提示词，并使用评测集循环观察效果。",
		"",
		"## 证据",
		"- [[raw:raw-search-scale-target]]",
	}, "\n"))
	for index := 1; index < documentCount; index++ {
		path := filepath.Join(memoryPath, "facts", fmt.Sprintf("noise-%04d.md", index))
		content := fmt.Sprintf(`# 干扰记忆 %04d

类型：fact
状态：active

这是第 %04d 条干扰记忆，内容围绕普通项目记录、会议纪要、界面样式、员工偏好和临时任务。
它会重复一些常见词：用户、项目、记录、偏好、任务、总结，但不包含目标查询里的完整组合。

## 证据
- [[raw:raw-noise-%04d]]
`, index, index, index)
		writeMemoryTestFile(t, path, content)
	}
}

func runMemorySearchScaleCase(t *testing.T, workspace string, documentCount int, iterations int) memorySearchScaleEvaluationCase {
	t.Helper()
	query := "长期记忆系统目录结构 Memory Agent 系统提示词 评测集"
	durations := make([]time.Duration, 0, iterations)
	hits := 0
	var cold time.Duration
	for index := 0; index < iterations; index++ {
		startedAt := time.Now()
		result, err := (memory.MemorySearchTool{}).Execute(context.Background(), tools.Execution{
			WorkspacePath: workspace,
			Call: domain.ToolCall{
				ID:        domain.NewID("search-scale"),
				Name:      "search_memory",
				Arguments: map[string]any{"query": query, "limit": 5},
			},
		})
		elapsed := time.Since(startedAt)
		if err != nil {
			t.Fatal(err)
		}
		if index == 0 {
			cold = elapsed
		}
		durations = append(durations, elapsed)
		if strings.Contains(result.Content, "facts/memory-eval-target.md") &&
			strings.Contains(result.Content, "[[raw:raw-search-scale-target]]") {
			hits++
		}
	}
	return memorySearchScaleEvaluationCase{
		DocumentCount: documentCount,
		Iterations:    iterations,
		HitRate:       float64(hits) / float64(iterations),
		ColdSearch:    cold,
		P50:           percentileDuration(durations, 0.50),
		P95:           percentileDuration(durations, 0.95),
	}
}

func percentileDuration(values []time.Duration, percentile float64) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]time.Duration(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	if percentile <= 0 {
		return sorted[0]
	}
	if percentile >= 1 {
		return sorted[len(sorted)-1]
	}
	index := int(float64(len(sorted)-1) * percentile)
	return sorted[index]
}

func renderMemorySearchScaleReport(cases []memorySearchScaleEvaluationCase) string {
	lines := []string{
		"# 记忆搜索规模性能评测",
		"",
		"## 方法",
		"",
		"- 生成确定性的 Markdown 记忆页集合，其中 1 个目标 fact 页和其余干扰页。",
		"- 使用真实 `search_memory` 工具路径，覆盖目录扫描、Markdown 读取、BM25 排序、治理过滤和结果渲染。",
		"- 当前评测不接入外部 embedding scorer，结果代表本地 BM25 + analyzer + governance 的基线性能。",
		"",
		"## 结果",
		"",
		"| 记忆页数 | 迭代次数 | 命中率 | 冷启动 search | search p50 | search p95 |",
		"| --- | ---: | ---: | ---: | ---: | ---: |",
	}
	for _, item := range cases {
		lines = append(lines, fmt.Sprintf(
			"| %d 个 Markdown 记忆页 | %d | %.2f | %s | %s | %s |",
			item.DocumentCount,
			item.Iterations,
			item.HitRate,
			item.ColdSearch.Round(time.Microsecond),
			item.P50.Round(time.Microsecond),
			item.P95.Round(time.Microsecond),
		))
	}
	lines = append(lines,
		"",
		"## 结论",
		"",
		"- 该报告用于补齐 100/1000 个 Markdown 记忆页下的检索延迟指标。",
		"- 如果后续接入 embedding scorer，应单独增加包含 embedding cache 命中率的规模评测。",
	)
	return strings.Join(lines, "\n") + "\n"
}
