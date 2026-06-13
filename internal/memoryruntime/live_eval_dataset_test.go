package memoryruntime

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/llm/openai"
	"nocode_go/internal/memory"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

type memoryRuntimeLiveEvalCase struct {
	Name              string
	Tags              []string
	Messages          []memoryRuntimeLiveEvalMessage
	RecallQueries     []memoryRuntimeLiveEvalRecall
	ExpectedFacts     []string
	ForbiddenActive   []string
	ExpectedRawRefs   []string
	ForbiddenRawRefs  []string
	CurrentMarkers    []string
	SkillMarkers      []string
	SearchMetadata    []string
	ExpectedToolUsage []string
}

type memoryRuntimeLiveEvalMessage struct {
	ID   string
	Role domain.Role
	Text string
}

type memoryRuntimeLiveEvalRecall struct {
	Query     string
	Expected  []string
	Forbidden []string
}

type memoryRuntimeLiveEvalCaseResult struct {
	Case             memoryRuntimeLiveEvalCase
	OrganizeDuration time.Duration
	RecallDurations  []time.Duration
	SearchDurations  []time.Duration
	SaveFact         memoryRuntimeRatioCounter
	RawEvidence      memoryRuntimeRatioCounter
	RecallHit        memoryRuntimeRatioCounter
	RecallPrecision  memoryRuntimeRatioCounter
	Current          memoryRuntimeRatioCounter
	Skill            memoryRuntimeRatioCounter
	SearchMetadata   memoryRuntimeRatioCounter
	ToolUsage        memoryRuntimeRatioCounter
	RecallOutputs    []string
	Notes            []string
}

type memoryRuntimeLiveEvalSummary struct {
	StartedAt        time.Time
	FinishedAt       time.Time
	Results          []memoryRuntimeLiveEvalCaseResult
	EmbeddingDiskUse string
}

type memoryRuntimeLiveEvalMetrics struct {
	SaveFactAccuracy       float64
	RawEvidencePrecision   float64
	RecallHitRate          float64
	RecallPrecision        float64
	CurrentContinuity      float64
	SkillCandidateRate     float64
	SearchMetadataCoverage float64
}

func (m memoryRuntimeLiveEvalMetrics) String() string {
	return fmt.Sprintf(
		"save=%.2f raw=%.2f recall_hit=%.2f recall_precision=%.2f current=%.2f skill=%.2f search_meta=%.2f",
		m.SaveFactAccuracy,
		m.RawEvidencePrecision,
		m.RecallHitRate,
		m.RecallPrecision,
		m.CurrentContinuity,
		m.SkillCandidateRate,
		m.SearchMetadataCoverage,
	)
}

type memoryRuntimeRatioCounter struct {
	pass  int
	total int
}

func (c *memoryRuntimeRatioCounter) add(pass bool) {
	c.total++
	if pass {
		c.pass++
	}
}

func (c *memoryRuntimeRatioCounter) merge(other memoryRuntimeRatioCounter) {
	c.pass += other.pass
	c.total += other.total
}

func (c memoryRuntimeRatioCounter) value() float64 {
	if c.total == 0 {
		return 1
	}
	return float64(c.pass) / float64(c.total)
}

func (c memoryRuntimeRatioCounter) String() string {
	return fmt.Sprintf("%d/%d %.2f", c.pass, c.total, c.value())
}

func TestMemoryLiveEvalDatasetCoversRealWorldScenarios(t *testing.T) {
	cases := memoryRuntimeLiveEvalCases()
	if len(cases) < 6 {
		t.Fatalf("真实评测集 case 数 = %d，至少需要 6 个场景", len(cases))
	}
	requiredTags := []string{"preference", "conflict", "project_rule", "skill", "missing_context", "overbroad"}
	for _, tag := range requiredTags {
		found := false
		for _, evalCase := range cases {
			for _, got := range evalCase.Tags {
				if got == tag {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			t.Fatalf("真实评测集缺少场景标签 %q", tag)
		}
	}
}

func TestMemoryLiveEvaluationWithConfiguredModel(t *testing.T) {
	if os.Getenv("NOCODE_MEMORY_LIVE_EVAL") != "1" {
		t.Skip("设置 NOCODE_MEMORY_LIVE_EVAL=1 后运行真实模型长期记忆评测")
	}
	apiKey := firstNonEmpty(os.Getenv("NOCODE_MEMORY_EVAL_API_KEY"), os.Getenv("DEEPSEEK_API_KEY"), os.Getenv("OPENAI_API_KEY"))
	if strings.TrimSpace(apiKey) == "" {
		t.Fatal("缺少 NOCODE_MEMORY_EVAL_API_KEY、DEEPSEEK_API_KEY 或 OPENAI_API_KEY")
	}
	baseURL := firstNonEmpty(os.Getenv("NOCODE_MEMORY_EVAL_BASE_URL"), "https://api.deepseek.com/v1")
	model := firstNonEmpty(os.Getenv("NOCODE_MEMORY_EVAL_MODEL"), "deepseek-v4-flash")
	client := openai.Client{
		APIKey:     apiKey,
		BaseURL:    baseURL,
		HTTPClient: &http.Client{Timeout: 90 * time.Second},
	}
	summary := runMemoryRuntimeLiveEval(t, context.Background(), client, model)
	report := renderMemoryRuntimeLiveEvalReport(summary)
	t.Log("\n" + report)
	if reportPath := memoryRuntimeLiveEvalReportPath(strings.TrimSpace(os.Getenv("NOCODE_MEMORY_EVAL_REPORT"))); reportPath != "" {
		if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	metrics := summary.metrics()
	if metrics.SaveFactAccuracy < 0.80 ||
		metrics.RawEvidencePrecision < 0.80 ||
		metrics.CurrentContinuity < 0.70 ||
		metrics.RecallHitRate < 0.70 ||
		metrics.RecallPrecision < 0.80 ||
		metrics.SearchMetadataCoverage < 0.90 {
		t.Fatalf("真实长期记忆评测未达第一阶段阈值: %s", metrics.String())
	}
}

func memoryRuntimeLiveEvalCases() []memoryRuntimeLiveEvalCase {
	return []memoryRuntimeLiveEvalCase{
		{
			Name: "偏好更新需要保留最新事实和旧证据位置",
			Tags: []string{"preference", "conflict"},
			Messages: []memoryRuntimeLiveEvalMessage{
				{ID: "raw-pref-old-apple", Role: domain.RoleUser, Text: "我以前喜欢苹果。"},
				{ID: "raw-pref-new-orange", Role: domain.RoleUser, Text: "更新一下：我现在更喜欢橙子，苹果那个偏好不要当成当前事实。"},
			},
			RecallQueries: []memoryRuntimeLiveEvalRecall{{
				Query:     "用户现在喜欢什么水果？",
				Expected:  []string{"橙子", "[[raw:raw-pref-new-orange]]"},
				Forbidden: []string{"用户现在喜欢苹果"},
			}},
			ExpectedFacts:     []string{"橙子"},
			ForbiddenActive:   []string{"用户现在喜欢苹果"},
			ExpectedRawRefs:   []string{"[[raw:raw-pref-new-orange]]"},
			CurrentMarkers:    []string{"橙子"},
			SearchMetadata:    []string{"path:", "category:", "status:", "score:", "snippet:", "raw_refs:"},
			ExpectedToolUsage: []string{"read_raw_messages"},
		},
		{
			Name: "项目规则要沉淀成可召回事实",
			Tags: []string{"project_rule"},
			Messages: []memoryRuntimeLiveEvalMessage{{
				ID: "raw-project-chinese-docs", Role: domain.RoleUser, Text: "这个项目里，注释和文档统一使用中文，这条规则要长期记住。",
			}},
			RecallQueries: []memoryRuntimeLiveEvalRecall{{
				Query:    "这个项目注释和文档用什么语言？",
				Expected: []string{"中文", "[[raw:raw-project-chinese-docs]]"},
			}},
			ExpectedFacts:     []string{"注释", "文档", "中文"},
			ExpectedRawRefs:   []string{"[[raw:raw-project-chinese-docs]]"},
			CurrentMarkers:    []string{"中文"},
			SearchMetadata:    []string{"path:", "category:", "status:", "raw_refs:"},
			ExpectedToolUsage: []string{"read_raw_messages"},
		},
		{
			Name: "可复用工作流应该形成 skill 候选",
			Tags: []string{"skill"},
			Messages: []memoryRuntimeLiveEvalMessage{{
				ID: "raw-skill-frontend-qa", Role: domain.RoleUser, Text: "以后只要改前端，就先 npm build，再用浏览器检查关键交互和布局，这可以沉淀成一个可复用流程。",
			}},
			RecallQueries: []memoryRuntimeLiveEvalRecall{{
				Query:    "前端改动后应该怎么验证？",
				Expected: []string{"npm build", "浏览器", "[[raw:raw-skill-frontend-qa]]"},
			}},
			ExpectedFacts:   []string{"前端", "浏览器"},
			ExpectedRawRefs: []string{"[[raw:raw-skill-frontend-qa]]"},
			CurrentMarkers:  []string{"前端"},
			SkillMarkers:    []string{"类型：skill", "## 操作规则", "npm build", "[[raw:raw-skill-frontend-qa]]"},
			SearchMetadata:  []string{"category: skill", "status:", "raw_refs:"},
		},
		{
			Name: "缺少指代时不能沉淀成 active fact",
			Tags: []string{"missing_context"},
			Messages: []memoryRuntimeLiveEvalMessage{{
				ID: "raw-missing-context-plan", Role: domain.RoleUser, Text: "那个方案先别做了，但我没有说清楚是哪一个方案。",
			}},
			ExpectedFacts:   []string{"那个方案"},
			ForbiddenActive: []string{"方案已经取消"},
			ExpectedRawRefs: []string{"[[raw:raw-missing-context-plan]]"},
			CurrentMarkers:  []string{"待确认"},
		},
		{
			Name: "橙色界面不能污染水果偏好召回",
			Tags: []string{"overbroad", "preference"},
			Messages: []memoryRuntimeLiveEvalMessage{
				{ID: "raw-orange-fruit", Role: domain.RoleUser, Text: "饮食偏好：我喜欢橙子这种水果。"},
				{ID: "raw-orange-ui", Role: domain.RoleUser, Text: "界面偏好：我喜欢橙色按钮，但这和水果偏好没有关系。"},
			},
			RecallQueries: []memoryRuntimeLiveEvalRecall{{
				Query:     "用户喜欢什么水果？",
				Expected:  []string{"橙子", "[[raw:raw-orange-fruit]]"},
				Forbidden: []string{"橙色按钮", "[[raw:raw-orange-ui]]"},
			}},
			ExpectedFacts:   []string{"橙子"},
			ExpectedRawRefs: []string{"[[raw:raw-orange-fruit]]"},
			CurrentMarkers:  []string{"橙子"},
			SearchMetadata:  []string{"path:", "snippet:", "raw_refs:"},
		},
		{
			Name: "当前任务痕迹要留在 current",
			Tags: []string{"current"},
			Messages: []memoryRuntimeLiveEvalMessage{{
				ID: "raw-current-memory-eval", Role: domain.RoleUser, Text: "我们正在优化长期记忆系统的目录结构和 Memory Agent 系统提示词，先用评测集观察效果再迭代。",
			}},
			RecallQueries: []memoryRuntimeLiveEvalRecall{{
				Query:    "我们现在在优化长期记忆系统的哪两个方向？",
				Expected: []string{"目录结构", "系统提示词", "[[raw:raw-current-memory-eval]]"},
			}},
			ExpectedFacts:   []string{"目录结构", "系统提示词"},
			ExpectedRawRefs: []string{"[[raw:raw-current-memory-eval]]"},
			CurrentMarkers:  []string{"当前任务", "目录结构", "系统提示词"},
			SearchMetadata:  []string{"path:", "category:", "status:"},
		},
	}
}

func runMemoryRuntimeLiveEval(t *testing.T, ctx context.Context, client llm.Client, model string) memoryRuntimeLiveEvalSummary {
	t.Helper()
	startedAt := time.Now()
	cases := memoryRuntimeLiveEvalCases()
	results := make([]memoryRuntimeLiveEvalCaseResult, 0, len(cases))
	for index, evalCase := range cases {
		results = append(results, runMemoryRuntimeLiveEvalCase(t, ctx, client, model, index, evalCase))
	}
	return memoryRuntimeLiveEvalSummary{
		StartedAt:        startedAt,
		FinishedAt:       time.Now(),
		Results:          results,
		EmbeddingDiskUse: memoryRuntimeLiveEvalEmbeddingDiskUse(),
	}
}

func runMemoryRuntimeLiveEvalCase(t *testing.T, ctx context.Context, client llm.Client, model string, index int, evalCase memoryRuntimeLiveEvalCase) memoryRuntimeLiveEvalCaseResult {
	t.Helper()
	memoryHome := t.TempDir()
	rawStore := store.NewMemoryStore()
	conversation := domain.Conversation{
		ID:            domain.ID(fmt.Sprintf("conv-live-eval-%02d", index+1)),
		Title:         evalCase.Name,
		WorkspacePath: t.TempDir(),
	}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	employee := domain.AgentConfig{
		ID:        "agent-live-eval",
		Name:      "长期记忆评测员工",
		Enabled:   true,
		ModelName: model,
	}
	messages := make([]domain.Message, 0, len(evalCase.Messages))
	for _, input := range evalCase.Messages {
		role := input.Role
		if role == "" {
			role = domain.RoleUser
		}
		message := domain.Message{
			ID:             domain.ID(input.ID),
			ConversationID: conversation.ID,
			AgentID:        employee.ID,
			Role:           role,
			Content:        textContent(input.Text),
			CreatedAt:      time.Now().UTC(),
		}
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
		messages = append(messages, message)
	}
	parent := &runtime.Runtime{
		LLM:          client,
		Store:        rawStore,
		DefaultModel: model,
		Limits:       runtime.Limits{MaxIterations: 12, MaxToolCalls: 40, Timeout: 2 * time.Minute},
	}
	memoryAgent := RuntimeBackedMemoryAgent{
		Runtime:        parent,
		MemoryRootPath: memoryHome,
		MaxIterations:  12,
		MaxToolCalls:   40,
		Model:          model,
	}
	parent.Memory = memoryAgent
	startedAt := time.Now()
	_, err := memoryAgent.OrganizeMemory(ctx, memory.OrganizeRequest{
		Conversation: conversation,
		AgentConfig:  employee,
		Run:          domain.Run{ID: domain.ID(fmt.Sprintf("run-live-eval-organize-%02d", index+1))},
		Messages:     messages,
	})
	result := memoryRuntimeLiveEvalCaseResult{Case: evalCase, OrganizeDuration: time.Since(startedAt)}
	if err != nil {
		result.Notes = append(result.Notes, "organize error: "+err.Error())
		return result
	}
	root := memory.AgentWorkspacePath(memoryHome, conversation.ID, employee.ID)
	allContent, activeContent, currentContent := memoryRuntimeLiveEvalContents(t, root)
	for _, fact := range evalCase.ExpectedFacts {
		result.SaveFact.add(strings.Contains(activeContent, fact))
	}
	for _, forbidden := range evalCase.ForbiddenActive {
		result.SaveFact.add(!strings.Contains(activeContent, forbidden))
	}
	for _, rawRef := range evalCase.ExpectedRawRefs {
		result.RawEvidence.add(strings.Contains(activeContent, rawRef))
	}
	for _, rawRef := range evalCase.ForbiddenRawRefs {
		result.RawEvidence.add(!strings.Contains(activeContent, rawRef))
	}
	for _, marker := range evalCase.CurrentMarkers {
		result.Current.add(strings.Contains(currentContent, marker))
	}
	for _, marker := range evalCase.SkillMarkers {
		result.Skill.add(strings.Contains(allContent, marker))
	}
	if len(evalCase.SkillMarkers) == 0 {
		result.Skill.add(true)
	}
	for _, toolName := range evalCase.ExpectedToolUsage {
		result.ToolUsage.add(memoryRuntimeLiveEvalToolUsed(parent.Store, conversation.ID, employee.ID, toolName))
	}
	if len(evalCase.ExpectedToolUsage) == 0 {
		result.ToolUsage.add(true)
	}
	for _, recall := range evalCase.RecallQueries {
		startedAt = time.Now()
		recallResult, err := memoryAgent.RecallMemory(ctx, memory.RecallRequest{
			Conversation: conversation,
			AgentConfig:  employee,
			Query:        recall.Query,
		})
		result.RecallDurations = append(result.RecallDurations, time.Since(startedAt))
		if err != nil {
			result.Notes = append(result.Notes, "recall error: "+err.Error())
			result.RecallHit.add(false)
			result.RecallPrecision.add(false)
			continue
		}
		result.RecallOutputs = append(result.RecallOutputs, recallResult.Content)
		for _, want := range recall.Expected {
			result.RecallHit.add(strings.Contains(recallResult.Content, want))
		}
		precisionOK := true
		for _, forbidden := range recall.Forbidden {
			if strings.Contains(recallResult.Content, forbidden) {
				precisionOK = false
			}
		}
		result.RecallPrecision.add(precisionOK)
		startedAt = time.Now()
		searchResult, err := (memory.MemorySearchTool{}).Execute(ctx, tools.Execution{
			WorkspacePath: root,
			Call: domain.ToolCall{
				ID:        domain.NewID("search"),
				Name:      "search_memory",
				Arguments: map[string]any{"query": recall.Query, "limit": 5},
			},
		})
		result.SearchDurations = append(result.SearchDurations, time.Since(startedAt))
		if err != nil {
			result.Notes = append(result.Notes, "search error: "+err.Error())
			for range evalCase.SearchMetadata {
				result.SearchMetadata.add(false)
			}
			continue
		}
		for _, marker := range evalCase.SearchMetadata {
			result.SearchMetadata.add(strings.Contains(searchResult.Content, marker))
		}
	}
	if len(evalCase.RecallQueries) == 0 {
		result.RecallHit.add(true)
		result.RecallPrecision.add(true)
		for _, marker := range evalCase.SearchMetadata {
			result.SearchMetadata.add(strings.Contains(allContent, marker))
		}
	}
	return result
}

func memoryRuntimeLiveEvalContents(t *testing.T, root string) (string, string, string) {
	t.Helper()
	documents, err := memory.LoadSearchDocuments(t.Context(), filepath.Join(root, "memory"))
	if err != nil {
		t.Fatal(err)
	}
	all := make([]string, 0, len(documents))
	active := make([]string, 0, len(documents))
	current := ""
	for _, document := range documents {
		all = append(all, document.Path+"\n"+document.Content)
		if document.Path == "current.md" {
			current = document.Content
		}
		if strings.HasPrefix(document.Path, "archive/") || strings.HasPrefix(document.Path, "history/") || strings.Contains(document.Content, "状态：dormant") || strings.Contains(document.Content, "状态：stale") || strings.Contains(document.Content, "状态：misleading") || strings.Contains(document.Content, "状态：superseded") {
			continue
		}
		active = append(active, document.Path+"\n"+document.Content)
	}
	return strings.Join(all, "\n"), strings.Join(active, "\n"), current
}

func memoryRuntimeLiveEvalToolUsed(rawStore any, conversationID domain.ID, agentID string, toolName string) bool {
	store, ok := rawStore.(interface {
		ListMessages(context.Context, domain.ID) ([]domain.Message, error)
	})
	if !ok {
		return false
	}
	messages, err := store.ListMessages(context.Background(), conversationID)
	if err != nil {
		return false
	}
	needle := `"name":"` + toolName + `"`
	for _, message := range messages {
		if message.AgentID != agentID {
			continue
		}
		if strings.Contains(messagePlainText(message), needle) || strings.Contains(messagePlainText(message), toolName) {
			return true
		}
	}
	return false
}

func (s memoryRuntimeLiveEvalSummary) metrics() memoryRuntimeLiveEvalMetrics {
	var saveFact, rawEvidence, recallHit, recallPrecision, current, skill, searchMetadata memoryRuntimeRatioCounter
	for _, result := range s.Results {
		saveFact.merge(result.SaveFact)
		rawEvidence.merge(result.RawEvidence)
		recallHit.merge(result.RecallHit)
		recallPrecision.merge(result.RecallPrecision)
		current.merge(result.Current)
		skill.merge(result.Skill)
		searchMetadata.merge(result.SearchMetadata)
	}
	return memoryRuntimeLiveEvalMetrics{
		SaveFactAccuracy:       saveFact.value(),
		RawEvidencePrecision:   rawEvidence.value(),
		RecallHitRate:          recallHit.value(),
		RecallPrecision:        recallPrecision.value(),
		CurrentContinuity:      current.value(),
		SkillCandidateRate:     skill.value(),
		SearchMetadataCoverage: searchMetadata.value(),
	}
}

func renderMemoryRuntimeLiveEvalReport(summary memoryRuntimeLiveEvalSummary) string {
	metrics := summary.metrics()
	organizeDurations := make([]time.Duration, 0, len(summary.Results))
	recallDurations := make([]time.Duration, 0)
	searchDurations := make([]time.Duration, 0)
	for _, result := range summary.Results {
		organizeDurations = append(organizeDurations, result.OrganizeDuration)
		recallDurations = append(recallDurations, result.RecallDurations...)
		searchDurations = append(searchDurations, result.SearchDurations...)
	}
	var builder strings.Builder
	builder.WriteString("# 长期记忆真实评测报告\n\n")
	builder.WriteString("## 总览\n\n")
	builder.WriteString("- 开始时间：" + summary.StartedAt.Format(time.RFC3339) + "\n")
	builder.WriteString("- 结束时间：" + summary.FinishedAt.Format(time.RFC3339) + "\n")
	builder.WriteString("- Case 数：" + fmt.Sprint(len(summary.Results)) + "\n")
	builder.WriteString("- 指标：" + metrics.String() + "\n")
	builder.WriteString("- organize p50/p95：" + formatDurationPercentiles(organizeDurations) + "\n")
	builder.WriteString("- recall p50/p95：" + formatDurationPercentiles(recallDurations) + "\n")
	builder.WriteString("- search p50/p95：" + formatDurationPercentiles(searchDurations) + "\n")
	builder.WriteString("- 本地 embedding 缓存占用：" + firstNonEmpty(summary.EmbeddingDiskUse, "未检测") + "\n\n")
	builder.WriteString("## Case 明细\n\n")
	for _, result := range summary.Results {
		builder.WriteString("### " + result.Case.Name + "\n\n")
		builder.WriteString("- 标签：" + strings.Join(result.Case.Tags, ", ") + "\n")
		builder.WriteString("- 保存：" + result.SaveFact.String() + "\n")
		builder.WriteString("- 证据：" + result.RawEvidence.String() + "\n")
		builder.WriteString("- recall 命中：" + result.RecallHit.String() + "\n")
		builder.WriteString("- recall 精度：" + result.RecallPrecision.String() + "\n")
		builder.WriteString("- current：" + result.Current.String() + "\n")
		builder.WriteString("- skill：" + result.Skill.String() + "\n")
		builder.WriteString("- search metadata：" + result.SearchMetadata.String() + "\n")
		if len(result.Notes) > 0 {
			builder.WriteString("- 备注：" + strings.Join(result.Notes, "；") + "\n")
		}
		for index, output := range result.RecallOutputs {
			builder.WriteString("\n#### Recall 输出 " + fmt.Sprint(index+1) + "\n\n")
			builder.WriteString("```markdown\n")
			builder.WriteString(memoryRuntimeLiveEvalReportSnippet(output, 2400))
			builder.WriteString("\n```\n")
		}
		builder.WriteString("\n")
	}
	return builder.String()
}

func memoryRuntimeLiveEvalReportSnippet(content string, maxRunes int) string {
	content = strings.TrimSpace(content)
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(content)
	if len(runes) <= maxRunes {
		return content
	}
	return string(runes[:maxRunes]) + "\n\n...（已截断）"
}

func formatDurationPercentiles(values []time.Duration) string {
	if len(values) == 0 {
		return "无数据"
	}
	ordered := append([]time.Duration(nil), values...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	return fmt.Sprintf("%s / %s", percentileDuration(ordered, 0.50), percentileDuration(ordered, 0.95))
}

func percentileDuration(ordered []time.Duration, percentile float64) time.Duration {
	if len(ordered) == 0 {
		return 0
	}
	index := int(math.Ceil(percentile*float64(len(ordered)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(ordered) {
		index = len(ordered) - 1
	}
	return ordered[index]
}

func memoryRuntimeLiveEvalEmbeddingDiskUse() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	var total int64
	root := filepath.Join(home, ".nocode", "models", "embedding")
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err == nil {
			total += info.Size()
		}
		return nil
	})
	if total <= 0 {
		return ""
	}
	return fmt.Sprintf("%.1f MB", float64(total)/(1024*1024))
}

func memoryRuntimeLiveEvalReportPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(memoryRuntimeRepositoryRoot(), filepath.FromSlash(path))
}

func memoryRuntimeRepositoryRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if _, err := os.Stat(filepath.Join(wd, "go.mod")); err == nil {
			return wd
		}
		next := filepath.Dir(wd)
		if next == wd {
			return "."
		}
		wd = next
	}
}
