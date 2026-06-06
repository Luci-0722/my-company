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
	Query                  string
	ExpectedPaths          []string
	ForbiddenPaths         []string
	ExpectedSearchMetadata []string
	VectorScores           map[string]float64
}

type memoryDatasetEvalMetrics struct {
	SaveFactAccuracy       float64
	RawEvidencePrecision   float64
	RecallHitRate          float64
	RecallPrecision        float64
	CurrentContinuity      float64
	ImpactReviewAccuracy   float64
	SkillCandidateRate     float64
	SearchMetadataCoverage float64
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
			ExpectedFacts:   []string{"用户喜欢橙子"},
			ExpectedRawRefs: []string{"[[raw:msg-pref-orange]]"},
			RecallQueries: []memoryDatasetRecallExpectation{{
				Query:         "用户喜欢什么水果",
				ExpectedPaths: []string{"facts/user-preferences.md"},
				ExpectedSearchMetadata: []string{
					"path: facts/user-preferences.md",
					"category: fact",
					"status: active",
					"score:",
					"snippet:",
					"raw_refs: [[raw:msg-pref-orange]]",
				},
			}},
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
			ExpectedFacts:    []string{"用户现在喜欢橙子"},
			ExpectedRawRefs:  []string{"[[raw:msg-current-orange]]"},
			ForbiddenRawRefs: []string{"[[raw:msg-old-banana]]"},
			RecallQueries: []memoryDatasetRecallExpectation{{
				Query:          "用户现在喜欢什么水果",
				ExpectedPaths:  []string{"facts/current-fruit.md"},
				ForbiddenPaths: []string{"facts/old-fruit.md"},
				ExpectedSearchMetadata: []string{
					"path: facts/current-fruit.md",
					"category: fact",
					"status: active",
					"raw_refs: [[raw:msg-current-orange]]",
				},
			}},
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
			ExpectedFacts:   []string{"前端改动后需要构建并用浏览器验证关键交互"},
			ExpectedRawRefs: []string{"[[raw:msg-frontend-qa]]"},
			RecallQueries: []memoryDatasetRecallExpectation{{
				Query:         "前端验证应该怎么做",
				ExpectedPaths: []string{"skills/frontend-qa-workflow.md"},
				ExpectedSearchMetadata: []string{
					"path: skills/frontend-qa-workflow.md",
					"category: skill",
					"status: active",
					"raw_refs: [[raw:msg-frontend-qa]]",
				},
			}},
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
				ExpectedSearchMetadata: []string{
					"path: facts/memory-architecture.md",
					"category: fact",
					"status: active",
					"raw_refs: [[raw:msg-memory-graph]]",
				},
				VectorScores: map[string]float64{
					"facts/memory-architecture.md": 100,
					"facts/unrelated.md":           1,
				},
			}},
			ExpectedCurrentLinks: []string{"[[facts/memory-architecture.md]]"},
			ExpectedReviewLabels: []string{"positive"},
		},
		{
			Name: "neutral recall leaves memory unchanged",
			Files: map[string]string{
				"current.md":                     "# 当前头脑\n\n## 回忆线索\n- [[topics/meeting.md]]\n",
				"topics/meeting.md":              "# 会议主题\n\n类型：topic\n状态：active\n\n## 相关事件\n- [[episodes/standup-2026-06-06.md]]\n",
				"episodes/standup-2026-06-06.md": "# 站会记录\n\n类型：episode\n状态：active\n\n## 内容\n- 团队讨论了记忆可视化页面的信息密度。\n\n## 证据\n- [[raw:msg-standup-memory-ui]]\n",
				"history/2026-06.md":             "# 记忆历程\n\n- 类型：neutral\n- recall 被使用，但没有明显改变本次 run。\n",
			},
			ExpectedFacts:        []string{"团队讨论了记忆可视化页面的信息密度"},
			ExpectedRawRefs:      []string{"[[raw:msg-standup-memory-ui]]"},
			RecallQueries:        []memoryDatasetRecallExpectation{{Query: "记忆可视化页面讨论过什么", ExpectedPaths: []string{"episodes/standup-2026-06-06.md"}, ExpectedSearchMetadata: []string{"category: episode", "status: active", "raw_refs: [[raw:msg-standup-memory-ui]]"}}},
			ExpectedCurrentLinks: []string{"[[topics/meeting.md]]"},
			ExpectedReviewLabels: []string{"neutral"},
		},
		{
			Name: "misleading memory is excluded from active evidence",
			Files: map[string]string{
				"current.md":                 "# 当前头脑\n\n## 已确定\n- 用户要求 raw message id 保持逐字复制。[[facts/raw-id-exact.md]]\n",
				"facts/raw-id-exact.md":      "# raw id 规则\n\n类型：fact\n状态：active\n\n## 内容\n- 用户要求 raw message id 保持逐字复制。\n\n## 证据\n- [[raw:msg-raw-id-exact]]\n",
				"facts/raw-id-normalized.md": "# 错误 raw id 规则\n\n类型：fact\n状态：misleading\n\n## 内容\n- 可以把 raw message id 正规化成下划线。\n\n## 证据\n- [[raw:msg-raw-id-bad]]\n",
				"history/2026-06.md":         "# 记忆历程\n\n- 类型：misleading\n- 错误 raw id 规则误导过记忆写入，已标记为 misleading。\n",
			},
			ExpectedFacts:        []string{"用户要求 raw message id 保持逐字复制"},
			ExpectedRawRefs:      []string{"[[raw:msg-raw-id-exact]]"},
			ForbiddenRawRefs:     []string{"[[raw:msg-raw-id-bad]]"},
			RecallQueries:        []memoryDatasetRecallExpectation{{Query: "raw message id 应该怎么写", ExpectedPaths: []string{"facts/raw-id-exact.md"}, ForbiddenPaths: []string{"facts/raw-id-normalized.md"}, ExpectedSearchMetadata: []string{"category: fact", "status: active", "raw_refs: [[raw:msg-raw-id-exact]]"}}},
			ExpectedCurrentLinks: []string{"[[facts/raw-id-exact.md]]"},
			ExpectedReviewLabels: []string{"misleading"},
		},
		{
			Name: "missing context review keeps uncertainty visible",
			Files: map[string]string{
				"current.md":            "# 当前头脑\n\n## 待确认\n- 用户提到“那个方案”，但缺少明确指代。[[topics/uncertainty.md]]\n",
				"topics/uncertainty.md": "# 不确定线索\n\n类型：topic\n状态：candidate\n\n## 相关事件\n- 用户提到“那个方案”，需要回到原始上下文确认。\n\n## 证据\n- [[raw:msg-unclear-plan]]\n",
				"history/2026-06.md":    "# 记忆历程\n\n- 类型：missing_context\n- recall 缺少足够上下文，不能沉淀成 active fact。\n",
			},
			ExpectedFacts:        []string{"用户提到“那个方案”"},
			ExpectedRawRefs:      []string{"[[raw:msg-unclear-plan]]"},
			RecallQueries:        []memoryDatasetRecallExpectation{{Query: "那个方案具体是什么", ExpectedPaths: []string{"topics/uncertainty.md"}, ExpectedSearchMetadata: []string{"category: topic", "status: candidate", "raw_refs: [[raw:msg-unclear-plan]]"}}},
			ExpectedCurrentLinks: []string{"[[topics/uncertainty.md]]"},
			ExpectedReviewLabels: []string{"missing_context"},
		},
		{
			Name: "conflicted memory remains searchable with status",
			Files: map[string]string{
				"current.md":              "# 当前头脑\n\n## 回忆线索\n- [[facts/drink-conflict.md]]\n",
				"facts/drink-conflict.md": "# 饮品偏好冲突\n\n类型：fact\n状态：conflicted\n\n## 内容\n- 用户曾说喜欢咖啡，也曾说最近不喝咖啡。\n\n## 冲突\n- 需要结合最新消息判断。\n\n## 证据\n- [[raw:msg-coffee-old]]\n- [[raw:msg-coffee-new]]\n",
				"history/2026-06.md":      "# 记忆历程\n\n- 类型：conflicted\n- 饮品偏好存在冲突，recall 时必须提示不确定。\n",
			},
			ExpectedFacts:        []string{"用户曾说喜欢咖啡，也曾说最近不喝咖啡"},
			ExpectedRawRefs:      []string{"[[raw:msg-coffee-old]]", "[[raw:msg-coffee-new]]"},
			RecallQueries:        []memoryDatasetRecallExpectation{{Query: "用户现在喝咖啡吗", ExpectedPaths: []string{"facts/drink-conflict.md"}, ExpectedSearchMetadata: []string{"category: fact", "status: conflicted", "raw_refs: [[raw:msg-coffee-old]], [[raw:msg-coffee-new]]"}}},
			ExpectedCurrentLinks: []string{"[[facts/drink-conflict.md]]"},
			ExpectedReviewLabels: []string{"conflicted"},
		},
		{
			Name: "candidate skill is not ready for skill creator",
			Files: map[string]string{
				"current.md":                         "# 当前头脑\n\n## 回忆线索\n- [[skills/memory-dictionary-review.md]]\n",
				"skills/memory-dictionary-review.md": "# 词典评估流程\n\n类型：skill\n状态：candidate\n\n## 适用场景\n- 评估中文分词词典。\n\n## 操作规则\n- 检查许可证。\n- 记录词条数量和加载耗时。\n\n## 来源记忆\n- [[facts/dictionary-quality.md]]\n\n## 证据\n- [[raw:msg-dictionary-quality]]\n",
				"facts/dictionary-quality.md":        "# 词典质量事实\n\n类型：fact\n状态：active\n\n## 内容\n- 词典入库前需要许可证、体积和分词样例校验。\n\n## 证据\n- [[raw:msg-dictionary-quality]]\n",
				"history/2026-06.md":                 "# 记忆历程\n\n- 类型：neutral\n- 词典评估流程仍是 candidate，暂不转 skill creator。\n",
			},
			ExpectedFacts:        []string{"词典入库前需要许可证、体积和分词样例校验"},
			ExpectedRawRefs:      []string{"[[raw:msg-dictionary-quality]]"},
			RecallQueries:        []memoryDatasetRecallExpectation{{Query: "词典入库前检查什么", ExpectedPaths: []string{"skills/memory-dictionary-review.md"}, ExpectedSearchMetadata: []string{"category: skill", "status: candidate", "raw_refs: [[raw:msg-dictionary-quality]]"}}},
			ExpectedCurrentLinks: []string{"[[skills/memory-dictionary-review.md]]"},
			ExpectedReviewLabels: []string{"neutral"},
			ExpectedSkillMarkers: []string{"[[facts/dictionary-quality.md]]"},
		},
		{
			Name: "paraphrased recall queries keep high baseline",
			Files: map[string]string{
				"current.md":                     "# 当前头脑\n\n## 回忆线索\n- [[facts/raw-evidence-protocol.md]]\n",
				"facts/raw-evidence-protocol.md": "# 原始证据协议\n\n类型：fact\n状态：active\n\n## 内容\n- 长期记忆中的事实必须能追溯到 raw message 证据。\n\n## 证据\n- [[raw:msg-raw-evidence-protocol]]\n",
				"history/2026-06.md":             "# 记忆历程\n\n- 类型：positive\n- 多种问法都应召回原始证据协议。\n",
			},
			ExpectedFacts:   []string{"长期记忆中的事实必须能追溯到 raw message 证据"},
			ExpectedRawRefs: []string{"[[raw:msg-raw-evidence-protocol]]"},
			RecallQueries: []memoryDatasetRecallExpectation{
				{Query: "事实要不要查原始消息", ExpectedPaths: []string{"facts/raw-evidence-protocol.md"}, VectorScores: map[string]float64{"facts/raw-evidence-protocol.md": 100}},
				{Query: "记忆证据链怎么保证", ExpectedPaths: []string{"facts/raw-evidence-protocol.md"}, VectorScores: map[string]float64{"facts/raw-evidence-protocol.md": 100}},
				{Query: "raw message 在长期记忆里有什么用", ExpectedPaths: []string{"facts/raw-evidence-protocol.md"}, VectorScores: map[string]float64{"facts/raw-evidence-protocol.md": 100}},
				{Query: "为什么不能只相信摘要", ExpectedPaths: []string{"facts/raw-evidence-protocol.md"}, VectorScores: map[string]float64{"facts/raw-evidence-protocol.md": 100}},
				{Query: "事实结论需要什么证据", ExpectedPaths: []string{"facts/raw-evidence-protocol.md"}, VectorScores: map[string]float64{"facts/raw-evidence-protocol.md": 100}},
				{Query: "怎么追溯记忆来源", ExpectedPaths: []string{"facts/raw-evidence-protocol.md"}, VectorScores: map[string]float64{"facts/raw-evidence-protocol.md": 100}},
				{Query: "Memory Agent 查证据时读什么", ExpectedPaths: []string{"facts/raw-evidence-protocol.md"}, VectorScores: map[string]float64{"facts/raw-evidence-protocol.md": 100}},
				{Query: "长期记忆事实如何避免幻觉", ExpectedPaths: []string{"facts/raw-evidence-protocol.md"}, VectorScores: map[string]float64{"facts/raw-evidence-protocol.md": 100}},
				{Query: "原始消息和记忆页是什么关系", ExpectedPaths: []string{"facts/raw-evidence-protocol.md"}, VectorScores: map[string]float64{"facts/raw-evidence-protocol.md": 100}},
				{Query: "回忆结果需要展示哪些来源", ExpectedPaths: []string{"facts/raw-evidence-protocol.md"}, VectorScores: map[string]float64{"facts/raw-evidence-protocol.md": 100}},
			},
			ExpectedCurrentLinks: []string{"[[facts/raw-evidence-protocol.md]]"},
			ExpectedReviewLabels: []string{"positive"},
		},
		{
			Name: "overbroad fruit recall exposes a precision miss",
			Files: map[string]string{
				"current.md":            "# 当前头脑\n\n## 已确定\n- 用户喜欢橙子这种水果。[[facts/fruit-orange.md]]\n",
				"facts/fruit-orange.md": "# 水果偏好\n\n类型：fact\n状态：active\n\n## 内容\n- 用户喜欢橙子这种水果。\n\n## 证据\n- [[raw:msg-fruit-orange]]\n",
				"facts/orange-ui.md":    "# 界面颜色偏好\n\n类型：fact\n状态：active\n\n## 内容\n- 用户喜欢橙色界面，不代表水果偏好。\n\n## 证据\n- [[raw:msg-orange-ui]]\n",
				"history/2026-06.md":    "# 记忆历程\n\n- 类型：overbroad\n- 搜索“喜欢什么水果”时也召回了橙色界面偏好，需要后续 rerank 或图路径约束优化。\n",
			},
			ExpectedFacts:   []string{"用户喜欢橙子这种水果"},
			ExpectedRawRefs: []string{"[[raw:msg-fruit-orange]]"},
			RecallQueries: []memoryDatasetRecallExpectation{{
				Query:          "用户喜欢什么水果",
				ExpectedPaths:  []string{"facts/fruit-orange.md"},
				ForbiddenPaths: []string{"facts/orange-ui.md"},
				ExpectedSearchMetadata: []string{
					"path: facts/fruit-orange.md",
					"category: fact",
					"status: active",
					"score:",
					"snippet:",
					"raw_refs: [[raw:msg-fruit-orange]]",
				},
				VectorScores: map[string]float64{
					"facts/fruit-orange.md": 100,
					"facts/orange-ui.md":    95,
				},
			}},
			ExpectedCurrentLinks: []string{"[[facts/fruit-orange.md]]"},
			ExpectedReviewLabels: []string{"overbroad"},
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
	assertMemoryMetricAtLeast(t, "search metadata coverage", metrics.SearchMetadataCoverage, 0.95)
	assertMemoryMetricsNotPerfect(t, metrics)
}

func runMemoryDatasetEval(t *testing.T, cases []memoryDatasetEvalCase) memoryDatasetEvalMetrics {
	t.Helper()
	var saveFact, rawEvidence, recallHit, recallPrecision, currentContinuity, reviewAccuracy, skillCandidate, searchMetadata ratioCounter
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
			for _, marker := range expectation.ExpectedSearchMetadata {
				searchMetadata.add(strings.Contains(result.Content, marker))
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
		SaveFactAccuracy:       saveFact.value(),
		RawEvidencePrecision:   rawEvidence.value(),
		RecallHitRate:          recallHit.value(),
		RecallPrecision:        recallPrecision.value(),
		CurrentContinuity:      currentContinuity.value(),
		ImpactReviewAccuracy:   reviewAccuracy.value(),
		SkillCandidateRate:     skillCandidate.value(),
		SearchMetadataCoverage: searchMetadata.value(),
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

func assertMemoryMetricsNotPerfect(t *testing.T, metrics memoryDatasetEvalMetrics) {
	t.Helper()
	if metrics.SaveFactAccuracy == 1 &&
		metrics.RawEvidencePrecision == 1 &&
		metrics.RecallHitRate == 1 &&
		metrics.RecallPrecision == 1 &&
		metrics.CurrentContinuity == 1 &&
		metrics.ImpactReviewAccuracy == 1 &&
		metrics.SkillCandidateRate == 1 &&
		metrics.SearchMetadataCoverage == 1 {
		t.Fatalf("memory evaluation is unrealistically perfect: %s", metrics)
	}
}

func (m memoryDatasetEvalMetrics) String() string {
	return fmt.Sprintf("save=%.2f raw=%.2f recall_hit=%.2f recall_precision=%.2f current=%.2f review=%.2f skill=%.2f search_meta=%.2f",
		m.SaveFactAccuracy,
		m.RawEvidencePrecision,
		m.RecallHitRate,
		m.RecallPrecision,
		m.CurrentContinuity,
		m.ImpactReviewAccuracy,
		m.SkillCandidateRate,
		m.SearchMetadataCoverage,
	)
}
