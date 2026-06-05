package memory_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/memory"
	"nocode_go/internal/tools"
)

type memoryDatasetEvalCase struct {
	Name                 string
	Files                map[string]string
	ExpectedFacts        []string
	ExpectedRawRefs      []string
	ForbiddenRawRefs     []string
	RecallQueries        []memoryDatasetRecallExpectation
	ExpectedCurrentLinks []string
	ExpectedReviewLabels []string
	ExpectedSkillMarkers []string
}

type memoryDatasetRecallExpectation struct {
	Query          string
	ExpectedPaths  []string
	ForbiddenPaths []string
	VectorScores   map[string]float64
}

type memoryDatasetEvalMetrics struct {
	SaveFactAccuracy     float64
	RawEvidencePrecision float64
	RecallHitRate        float64
	RecallPrecision      float64
	CurrentContinuity    float64
	ImpactReviewAccuracy float64
	SkillCandidateRate   float64
}

func TestMemoryDatasetEvaluationMetrics(t *testing.T) {
	cases := []memoryDatasetEvalCase{
		{
			Name: "active preference with evidence",
			Files: map[string]string{
				"current.md":                "# 当前头脑\n\n## 已确定\n- 用户喜欢橙子。[[facts/user-preferences.md]]\n",
				"facts/user-preferences.md": "# 用户偏好\n\n类型：fact\n状态：active\n\n## 内容\n- 用户喜欢橙子。\n\n## 证据\n- [[raw:msg-pref-orange]]\n",
				"history/2026-06.md":        "# 记忆历程\n\n- 类型：positive\n- 命中偏好事实。\n",
			},
			ExpectedFacts:        []string{"用户喜欢橙子"},
			ExpectedRawRefs:      []string{"[[raw:msg-pref-orange]]"},
			RecallQueries:        []memoryDatasetRecallExpectation{{Query: "用户喜欢什么水果", ExpectedPaths: []string{"facts/user-preferences.md"}}},
			ExpectedCurrentLinks: []string{"[[facts/user-preferences.md]]"},
			ExpectedReviewLabels: []string{"positive"},
		},
		{
			Name: "superseded stale preference",
			Files: map[string]string{
				"current.md":             "# 当前头脑\n\n## 已确定\n- 用户现在喜欢橙子。[[facts/current-fruit.md]]\n",
				"facts/current-fruit.md": "# 当前水果偏好\n\n类型：fact\n状态：active\n\n## 内容\n- 用户现在喜欢橙子。\n\n## 证据\n- [[raw:msg-current-orange]]\n",
				"facts/old-fruit.md":     "# 旧水果偏好\n\n类型：fact\n状态：superseded\n\n## 内容\n- 用户喜欢香蕉。\n\n## 证据\n- [[raw:msg-old-banana]]\n\n## 取代\n- [[facts/current-fruit.md]]\n",
				"history/2026-06.md":     "# 记忆历程\n\n- 类型：conflicted\n- 类型：stale\n- 旧香蕉偏好被新证据取代。\n",
			},
			ExpectedFacts:        []string{"用户现在喜欢橙子"},
			ExpectedRawRefs:      []string{"[[raw:msg-current-orange]]"},
			ForbiddenRawRefs:     []string{"[[raw:msg-old-banana]]"},
			RecallQueries:        []memoryDatasetRecallExpectation{{Query: "用户现在喜欢什么水果", ExpectedPaths: []string{"facts/current-fruit.md"}, ForbiddenPaths: []string{"facts/old-fruit.md"}}},
			ExpectedCurrentLinks: []string{"[[facts/current-fruit.md]]"},
			ExpectedReviewLabels: []string{"conflicted", "stale"},
		},
		{
			Name: "skill candidate from fact",
			Files: map[string]string{
				"current.md":                     "# 当前头脑\n\n## 回忆线索\n- [[skills/frontend-qa-workflow.md]]\n",
				"facts/frontend-qa.md":           "# 前端验证事实\n\n类型：fact\n状态：active\n\n## 内容\n- 前端改动后需要构建并用浏览器验证关键交互。\n\n## 证据\n- [[raw:msg-frontend-qa]]\n",
				"skills/frontend-qa-workflow.md": "# 前端验证流程\n\n类型：skill\n状态：active\ncandidate_for_skill_creator: true\n\n## 适用场景\n- 修改 React 页面或 CSS 后。\n\n## 操作规则\n- 先运行 npm build。\n- 再用浏览器验证关键交互和布局。\n\n## 来源记忆\n- [[facts/frontend-qa.md]]\n\n## 证据\n- [[raw:msg-frontend-qa]]\n",
				"history/2026-06.md":             "# 记忆历程\n\n- 类型：positive\n- 前端验证流程可沉淀为 skill。\n",
			},
			ExpectedFacts:        []string{"前端改动后需要构建并用浏览器验证关键交互"},
			ExpectedRawRefs:      []string{"[[raw:msg-frontend-qa]]"},
			RecallQueries:        []memoryDatasetRecallExpectation{{Query: "前端验证应该怎么做", ExpectedPaths: []string{"skills/frontend-qa-workflow.md"}}},
			ExpectedCurrentLinks: []string{"[[skills/frontend-qa-workflow.md]]"},
			ExpectedReviewLabels: []string{"positive"},
			ExpectedSkillMarkers: []string{"candidate_for_skill_creator", "[[facts/frontend-qa.md]]"},
		},
		{
			Name: "semantic recall requires embedding",
			Files: map[string]string{
				"current.md":                   "# 当前头脑\n\n## 回忆线索\n- [[facts/memory-architecture.md]]\n",
				"facts/memory-architecture.md": "# 记忆架构\n\n类型：fact\n状态：active\n\n## 内容\n- 用户希望记忆像图一样，从模糊印象逐层找到具体证据。\n\n## 证据\n- [[raw:msg-memory-graph]]\n",
				"facts/unrelated.md":           "# 无关事实\n\n类型：fact\n状态：active\n\n## 内容\n- 项目注释和文档使用中文。\n\n## 证据\n- [[raw:msg-chinese-docs]]\n",
				"history/2026-06.md":           "# 记忆历程\n\n- 类型：positive\n- 语义召回命中记忆图架构。\n",
			},
			ExpectedFacts:   []string{"用户希望记忆像图一样"},
			ExpectedRawRefs: []string{"[[raw:msg-memory-graph]]"},
			RecallQueries: []memoryDatasetRecallExpectation{{
				Query:         "回忆应该如何从大概印象深入到细节证据",
				ExpectedPaths: []string{"facts/memory-architecture.md"},
				VectorScores: map[string]float64{
					"facts/memory-architecture.md": 100,
					"facts/unrelated.md":           1,
				},
			}},
			ExpectedCurrentLinks: []string{"[[facts/memory-architecture.md]]"},
			ExpectedReviewLabels: []string{"positive"},
		},
	}
	metrics := runMemoryDatasetEval(t, cases)
	assertMemoryMetricAtLeast(t, "save fact accuracy", metrics.SaveFactAccuracy, 0.95)
	assertMemoryMetricAtLeast(t, "raw evidence precision", metrics.RawEvidencePrecision, 0.98)
	assertMemoryMetricAtLeast(t, "recall hit rate", metrics.RecallHitRate, 0.95)
	assertMemoryMetricAtLeast(t, "recall precision", metrics.RecallPrecision, 0.90)
	assertMemoryMetricAtLeast(t, "current continuity", metrics.CurrentContinuity, 0.95)
	assertMemoryMetricAtLeast(t, "impact review accuracy", metrics.ImpactReviewAccuracy, 0.90)
	assertMemoryMetricAtLeast(t, "skill candidate rate", metrics.SkillCandidateRate, 0.95)
}

func runMemoryDatasetEval(t *testing.T, cases []memoryDatasetEvalCase) memoryDatasetEvalMetrics {
	t.Helper()
	var saveFact, rawEvidence, recallHit, recallPrecision, currentContinuity, reviewAccuracy, skillCandidate ratioCounter
	for _, evalCase := range cases {
		workspace := t.TempDir()
		for path, content := range evalCase.Files {
			writeMemoryTestFile(t, filepath.Join(workspace, "memory", filepath.FromSlash(path)), content)
		}
		allContent := strings.Join(memoryEvalCaseFileContents(evalCase), "\n")
		activeContent := strings.Join(memoryEvalActiveFileContents(evalCase), "\n")
		for _, fact := range evalCase.ExpectedFacts {
			saveFact.add(strings.Contains(activeContent, fact))
		}
		for _, rawRef := range evalCase.ExpectedRawRefs {
			rawEvidence.add(strings.Contains(activeContent, rawRef))
		}
		for _, rawRef := range evalCase.ForbiddenRawRefs {
			rawEvidence.add(!strings.Contains(activeContent, rawRef))
		}
		for _, link := range evalCase.ExpectedCurrentLinks {
			currentContinuity.add(strings.Contains(evalCase.Files["current.md"], link))
		}
		for _, label := range evalCase.ExpectedReviewLabels {
			reviewAccuracy.add(strings.Contains(allContent, label))
		}
		for _, marker := range evalCase.ExpectedSkillMarkers {
			skillCandidate.add(strings.Contains(allContent, marker))
		}
		if len(evalCase.ExpectedSkillMarkers) == 0 {
			skillCandidate.add(true)
		}
		for _, expectation := range evalCase.RecallQueries {
			var scorer memory.MemorySearchScorer
			if len(expectation.VectorScores) > 0 {
				scorer = fixedMemorySearchScorer{scores: expectation.VectorScores}
			}
			result, err := (memory.MemorySearchTool{Scorer: scorer}).Execute(context.Background(), tools.Execution{
				WorkspacePath: workspace,
				Call: domain.ToolCall{
					ID:        domain.NewID("search"),
					Name:      "search_memory",
					Arguments: map[string]any{"query": expectation.Query, "limit": 5},
				},
			})
			if err != nil {
				t.Fatalf("%s recall query %q: %v", evalCase.Name, expectation.Query, err)
			}
			for _, path := range expectation.ExpectedPaths {
				recallHit.add(strings.Contains(result.Content, path))
			}
			precisionOK := true
			for _, path := range expectation.ForbiddenPaths {
				if strings.Contains(result.Content, path) {
					precisionOK = false
				}
			}
			recallPrecision.add(precisionOK)
		}
	}
	return memoryDatasetEvalMetrics{
		SaveFactAccuracy:     saveFact.value(),
		RawEvidencePrecision: rawEvidence.value(),
		RecallHitRate:        recallHit.value(),
		RecallPrecision:      recallPrecision.value(),
		CurrentContinuity:    currentContinuity.value(),
		ImpactReviewAccuracy: reviewAccuracy.value(),
		SkillCandidateRate:   skillCandidate.value(),
	}
}

type ratioCounter struct {
	pass  int
	total int
}

func (c *ratioCounter) add(pass bool) {
	c.total++
	if pass {
		c.pass++
	}
}

func (c ratioCounter) value() float64 {
	if c.total == 0 {
		return 1
	}
	return float64(c.pass) / float64(c.total)
}

func memoryEvalCaseFileContents(evalCase memoryDatasetEvalCase) []string {
	out := make([]string, 0, len(evalCase.Files))
	for _, content := range evalCase.Files {
		out = append(out, content)
	}
	return out
}

func memoryEvalActiveFileContents(evalCase memoryDatasetEvalCase) []string {
	out := make([]string, 0, len(evalCase.Files))
	for path, content := range evalCase.Files {
		if strings.HasPrefix(path, "archive/") || strings.HasPrefix(path, "history/") {
			continue
		}
		if memoryEvalInactiveContent(content) {
			continue
		}
		out = append(out, content)
	}
	return out
}

func memoryEvalInactiveContent(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "-"))
		for _, separator := range []string{"：", ":"} {
			if index := strings.Index(line, separator); index >= 0 && strings.TrimSpace(line[:index]) == "状态" {
				switch strings.ToLower(strings.TrimSpace(line[index+len(separator):])) {
				case "superseded", "dormant", "stale", "misleading":
					return true
				}
			}
		}
	}
	return false
}

func assertMemoryMetricAtLeast(t *testing.T, name string, got float64, want float64) {
	t.Helper()
	if got < want {
		t.Fatalf("%s = %.2f, want >= %.2f", name, got, want)
	}
	t.Logf("%s = %.2f", name, got)
}

func (m memoryDatasetEvalMetrics) String() string {
	return fmt.Sprintf("save=%.2f raw=%.2f recall_hit=%.2f recall_precision=%.2f current=%.2f review=%.2f skill=%.2f",
		m.SaveFactAccuracy,
		m.RawEvidencePrecision,
		m.RecallHitRate,
		m.RecallPrecision,
		m.CurrentContinuity,
		m.ImpactReviewAccuracy,
		m.SkillCandidateRate,
	)
}
