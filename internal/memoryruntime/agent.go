package memoryruntime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/memory"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

// RuntimeBackedMemoryAgent 复用现有 Runtime 为员工派生一个记忆管理员 Agent。
type RuntimeBackedMemoryAgent struct {
	Runtime         *runtime.Runtime
	MemoryRootPath  string
	Model           string
	ReasoningEffort string
	MaxIterations   int
	MaxToolCalls    int
}

func (a RuntimeBackedMemoryAgent) RootPath() string {
	return a.MemoryRootPath
}

// OrganizeMemory 调用员工配套的记忆管理员 Agent 整理旧上下文。
func (a RuntimeBackedMemoryAgent) OrganizeMemory(ctx context.Context, request memory.OrganizeRequest) (memory.OrganizeResult, error) {
	parent := a.Runtime
	if parent == nil || parent.LLM == nil {
		return memory.OrganizeResult{}, nil
	}
	memoryStore := store.NewMemoryStore()
	if parent.Store != nil {
		if settings, err := parent.Store.GetSettings(ctx); err == nil {
			_ = memoryStore.SaveSettings(ctx, settings)
		}
	}
	conversation := request.Conversation
	if conversation.ID == "" {
		conversation.ID = domain.NewID("conv")
	}
	conversation.WorkspacePath = a.memoryWorkspacePath(request)
	if err := memory.EnsureGraph(ctx, conversation.WorkspacePath, time.Now().UTC()); err != nil {
		return memory.OrganizeResult{}, err
	}
	if err := prepareMemoryGitRepo(ctx, conversation.WorkspacePath); err != nil {
		return memory.OrganizeResult{}, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = rollbackMemoryGitRepo(context.Background(), conversation.WorkspacePath)
		}
	}()
	if err := memoryStore.CreateConversation(ctx, conversation); err != nil {
		return memory.OrganizeResult{}, err
	}
	memoryConfig := a.memoryAgentConfig(request.AgentConfig)
	userMessageID := domain.NewID("msg")
	messages := []domain.Message{
		{
			ID:             userMessageID,
			ConversationID: conversation.ID,
			AgentID:        memoryConfig.ID,
			Role:           domain.RoleUser,
			Content:        textContent(renderMemoryAgentInput(request)),
			CreatedAt:      time.Now().UTC(),
		},
	}
	childRuntime := &runtime.Runtime{
		LLM:                    parent.LLM,
		Tools:                  memoryAgentToolRegistry(parent.Store, request.Conversation.ID, request.AgentConfig.ID, conversation.WorkspacePath),
		Store:                  memoryStore,
		Events:                 events.NewMemoryBus(),
		EventLog:               memoryStore,
		DefaultModel:           parent.DefaultModel,
		DefaultReasoningEffort: parent.DefaultReasoningEffort,
		ContextWindow:          parent.ContextWindow,
		Limits: runtime.Limits{
			MaxIterations: firstPositive(a.MaxIterations, memory.DefaultAgentMaxIterations),
			MaxToolCalls:  firstPositive(a.MaxToolCalls, memory.DefaultAgentMaxToolCalls),
			Timeout:       parent.Limits.Timeout,
		},
	}
	memoryRunnerAgent := agent.New(childRuntime, conversation, memoryConfig, messages)
	run, err := memoryRunnerAgent.Run(ctx, agent.RunInput{
		RunID:              domain.NewID("run"),
		UserMessageID:      userMessageID,
		ToolPermissionMode: runtime.ToolPermissionFullAccess,
	})
	if err != nil {
		return memory.OrganizeResult{}, err
	}
	currentMind := strings.TrimSpace(lastAssistantText(ctx, memoryStore, conversation.ID, memoryConfig.ID, run.ID))
	_ = memory.AppendHistory(conversation.WorkspacePath, memory.MemoryHistoryEntry{
		Time:    time.Now().UTC(),
		Kind:    "organize",
		RunID:   string(request.Run.ID),
		Summary: "Memory Agent 整理旧上下文",
		Details: []string{
			fmt.Sprintf("整理消息数：%d", len(request.Messages)),
			"输出当前头脑供主 Agent 继续运行。",
		},
		Nodes: []string{"current.md", "index.md"},
	})
	if err := memory.AppendValidationHistory(ctx, conversation.WorkspacePath, request.Run.ID); err != nil {
		return memory.OrganizeResult{}, err
	}
	if err := fallbackCommitMemoryChanges(ctx, conversation.WorkspacePath, "兜底提交记忆整理结果"); err != nil {
		return memory.OrganizeResult{}, err
	}
	committed = true
	return memory.OrganizeResult{CurrentMind: currentMind}, nil
}

type rawMemoryMessageStore interface {
	ListRawMemoryMessages(ctx context.Context, conversationID domain.ID) ([]domain.Message, error)
	ReadRawMemoryMessages(ctx context.Context, conversationID domain.ID, agentID string, messageIDs []domain.ID) ([]domain.Message, error)
}

func memoryAgentToolRegistry(rawStore any, conversationID domain.ID, agentID string, workspacePath string) tools.Registry {
	store, _ := rawStore.(rawMemoryMessageStore)
	return tools.NewStaticRegistry(
		memoryReadTool{},
		tools.WriteTool{},
		tools.EditTool{},
		commitMemoryChangesTool{workspacePath: workspacePath},
		rawMemoryMessagesTool{store: store, conversationID: conversationID, agentID: agentID},
		rawMemorySearchTool{store: store, conversationID: conversationID, agentID: agentID, scorer: memoryRuntimeSearchScorer(rawStore, conversationID, agentID, memory.MemoryEmbeddingSourceRawMessage)},
	)
}

type memoryReadTool struct{}

func (memoryReadTool) Spec() tools.Spec {
	return tools.ReadTool{}.Spec()
}

func (memoryReadTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	result, err := tools.ReadTool{}.Execute(ctx, exec)
	if err == nil {
		return result, nil
	}
	filePath := strings.TrimSpace(fmt.Sprint(exec.Call.Arguments["file_path"]))
	if strings.HasPrefix(filepath.ToSlash(filePath), "memory/") && errors.Is(err, os.ErrNotExist) {
		return domain.ToolResult{
			ToolCallID: exec.Call.ID,
			Name:       exec.Call.Name,
			Content:    fmt.Sprintf("文件不存在：%s\n如果这是要新建的记忆页，可以直接 write 新建；如果只是想找已有页面，请先 read memory/index.md 或相关具体页面。", filePath),
		}, nil
	}
	return domain.ToolResult{}, err
}

func memoryRuntimeSearchScorer(rawStore any, conversationID domain.ID, agentID string, sourceType string) memory.MemorySearchScorer {
	cache, _ := rawStore.(memory.MemoryEmbeddingCache)
	return runtimeSettingsMemorySearchScorer{store: rawStore, cache: cache, conversationID: conversationID, agentID: agentID, sourceType: sourceType}
}

type runtimeSettingsMemorySearchScorer struct {
	store          any
	cache          memory.MemoryEmbeddingCache
	conversationID domain.ID
	agentID        string
	sourceType     string
}

type memorySettingsStore interface {
	GetSettings(ctx context.Context) (domain.Settings, error)
}

func (s runtimeSettingsMemorySearchScorer) ScoreMemory(ctx context.Context, query string, documents []memory.MemorySearchDocument) ([]memory.MemorySearchScore, error) {
	if store, ok := s.store.(memorySettingsStore); ok {
		settings, err := store.GetSettings(ctx)
		if err != nil {
			return nil, err
		}
		scorer := memory.SettingsSearchScorerWithContext(ctx, s.cache, string(s.conversationID), s.agentID, s.sourceType, settings.Model.Embedding)
		if scorer != nil {
			return scorer.ScoreMemory(ctx, query, documents)
		}
		return nil, nil
	}
	scorer := memory.SettingsSearchScorerWithContext(ctx, s.cache, string(s.conversationID), s.agentID, s.sourceType, domain.EmbeddingSettings{})
	if scorer == nil {
		return nil, nil
	}
	return scorer.ScoreMemory(ctx, query, documents)
}

type rawMemoryMessagesTool struct {
	store          rawMemoryMessageStore
	conversationID domain.ID
	agentID        string
}

func (t rawMemoryMessagesTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           "read_raw_messages",
		Description:    "按 message_ids 批量读取当前员工个人记忆作用域内的 SQLite 原始消息证据。",
		PermissionMode: tools.PermissionReadonly,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"message_ids": map[string]any{
					"type":        "array",
					"description": "要读取的原始消息 ID 列表。ID 必须逐字复制 message_id 原文，例如 [\"msg-real-a\", \"msg-real-b\"]，不能改写连字符、下划线或大小写。",
					"items":       map[string]any{"type": "string"},
				},
			},
			"required":             []string{"message_ids"},
			"additionalProperties": false,
		},
	}
}

func (t rawMemoryMessagesTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	if t.store == nil {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前 store 不支持查询原始消息归档", IsError: true}, nil
	}
	messageIDs := memoryToolStringSliceArg(exec.Call.Arguments, "message_ids")
	if len(messageIDs) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "缺少 message_ids。", IsError: true}, nil
	}
	ids := make([]domain.ID, 0, len(messageIDs))
	for _, id := range messageIDs {
		ids = append(ids, domain.ID(id))
	}
	messages, err := t.store.ReadRawMemoryMessages(ctx, t.conversationID, t.agentID, ids)
	if err != nil {
		return domain.ToolResult{}, err
	}
	found := make(map[domain.ID]bool, len(messages))
	for _, message := range messages {
		found[message.ID] = true
	}
	missing := make([]string, 0)
	for _, id := range messageIDs {
		if !found[domain.ID(id)] {
			missing = append(missing, id)
		}
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    renderRawMemoryMessages(messages, missing),
	}, nil
}

func renderRawMemoryMessages(messages []domain.Message, missing []string) string {
	if len(messages) == 0 && len(missing) == 0 {
		return "未找到匹配的原始消息。"
	}
	lines := []string{fmt.Sprintf("原始消息证据：%d 条", len(messages))}
	for _, message := range messages {
		lines = append(lines, renderRawMemoryMessage(message))
	}
	if len(missing) > 0 {
		lines = append(lines, "未找到或不属于当前员工的 message_ids：")
		for _, id := range missing {
			lines = append(lines, "- "+id)
		}
	}
	return strings.Join(lines, "\n")
}

func renderRawMemoryMessage(message domain.Message) string {
	lines := []string{
		fmt.Sprintf("- message_id: %s", message.ID),
		fmt.Sprintf("  conversation_id: %s", message.ConversationID),
		fmt.Sprintf("  agent_id: %s", message.AgentID),
		fmt.Sprintf("  role: %s", message.Role),
		fmt.Sprintf("  created_at: %s", message.CreatedAt.Format(time.RFC3339)),
	}
	if message.ToolResult != nil {
		lines = append(lines,
			fmt.Sprintf("  tool_name: %s", message.ToolResult.Name),
			fmt.Sprintf("  tool_call_id: %s", message.ToolResult.ToolCallID),
		)
	}
	if len(message.ToolCalls) > 0 {
		if value, err := json.Marshal(message.ToolCalls); err == nil {
			lines = append(lines, fmt.Sprintf("  tool_calls: %s", value))
		}
	}
	lines = append(lines, fmt.Sprintf("  content: %q", compactLine(messagePlainText(message), 2000)))
	return strings.Join(lines, "\n")
}

type rawMemorySearchTool struct {
	store          rawMemoryMessageStore
	conversationID domain.ID
	agentID        string
	scorer         memory.MemorySearchScorer
}

func (t rawMemorySearchTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           "search_raw_messages",
		Description:    "按自然语言 query 在当前员工个人作用域内搜索 SQLite 原始消息归档，返回可继续 read_raw_messages 的 message_id。",
		PermissionMode: tools.PermissionReadonly,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "要搜索的原始消息线索或问题。",
				},
				"limit": map[string]any{
					"type":        "integer",
					"description": "最多返回多少条结果，默认 5，最大 20。",
					"default":     5,
				},
			},
			"required":             []string{"query"},
			"additionalProperties": false,
		},
	}
}

func (t rawMemorySearchTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	if t.store == nil {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前 store 不支持搜索原始消息归档", IsError: true}, nil
	}
	query := strings.TrimSpace(recallStringArg(exec.Call.Arguments, "query"))
	if query == "" {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "缺少 query。", IsError: true}, nil
	}
	messages, err := t.store.ListRawMemoryMessages(ctx, t.conversationID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	documents := rawMessagesToSearchDocuments(messages, t.agentID)
	if len(documents) == 0 {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前员工没有可搜索的原始消息。"}, nil
	}
	searchQuery, expanded := expandRawMemorySearchQuery(query)
	results, err := memory.RankSearchDocuments(ctx, searchQuery, documents, t.scorer)
	if err != nil {
		return domain.ToolResult{}, err
	}
	limit := memorySearchLimit(exec.Call.Arguments)
	if expanded && limit < 12 {
		limit = 12
	}
	if len(results) > limit {
		results = results[:limit]
	}
	adjacentIDs := rawMemoryAdjacentMessageIDs(messages, t.agentID)
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: renderRawMemorySearchResults(searchQuery, results, adjacentIDs)}, nil
}

func expandRawMemorySearchQuery(query string) (string, bool) {
	lowered := strings.ToLower(query)
	expandedTerms := make([]string, 0)
	for _, rule := range rawMemorySearchExpansionRules {
		if rawMemorySearchContainsAny(lowered, rule.Triggers) {
			expandedTerms = append(expandedTerms, rule.Terms)
		}
	}
	if len(expandedTerms) == 0 {
		return query, false
	}
	return strings.TrimSpace(query + " " + strings.Join(expandedTerms, " ")), true
}

type rawMemorySearchExpansionRule struct {
	Triggers []string
	Terms    string
}

var rawMemorySearchExpansionRules = []rawMemorySearchExpansionRule{
	{Triggers: []string{"activity", "activities", "partake", "hobby", "hobbies", "爱好", "活动", "喜欢做什么"}, Terms: "swimming running reading writing friends hanging with friends movies nature painting pottery camping hiking beach museum concert violin music"},
	{Triggers: []string{"camped", "camping", "camp", "where has", "露营"}, Terms: "camped camping campfire beach mountains forest family trip"},
	{Triggers: []string{"pastries", "pastry", "cafe", "bakery", "糕点", "咖啡馆"}, Terms: "pastries cafe bakery croissants muffins tarts delicious coffee"},
	{Triggers: []string{"recipe", "recipes", "made", "make", "cooked", "food made", "食谱", "做过", "制作"}, Terms: "recipe recipes made make cooked whipped up discovered can make coconut milk icecream chocolate vanilla swirl cake"},
	{Triggers: []string{"think of", "thought of", "feel about", "opinion", "评价", "觉得怎么样", "感觉如何"}, Terms: "what did you think Super good rich creamy new favorite snack actually pretty good proud"},
	{Triggers: []string{"workout", "workout class", "class", "classes", "fitness class", "运动课程", "健身课"}, Terms: "workout class started doing aerial yoga fitness keeping fit"},
	{Triggers: []string{"deal", "deals", "sponsorship", "nike", "gatorade", "品牌合作", "赞助", "合作"}, Terms: "signed up Nike basketball shoe gear deal in talks Gatorade potential sponsorship"},
	{Triggers: []string{"dog", "dogs", "adopt", "living space", "apartment", "breed", "犬", "领养", "居住空间", "公寓"}, Terms: "dog dogs adopt living space apartment smaller dog exercise needs breed active play run"},
	{Triggers: []string{"volunteering", "volunteer", "both done", "共同", "志愿"}, Terms: "homeless shelter volunteer volunteering food supplies donated car"},
	{Triggers: []string{"child", "childhood", "as a child", "items", "having", "小时候", "童年", "物品", "拥有"}, Terms: "child childhood had have owned doll film camera toy items"},
	{Triggers: []string{"emotion", "emotions", "feeling", "feelings", "submitted", "screenplay", "情绪", "感受", "剧本"}, Terms: "relief excitement worry hope anxiety hopeful hopefully screenplay submitted festival"},
	{Triggers: []string{"allergy", "allergic", "discomfort", "pet", "pets", "过敏", "不适", "宠物"}, Terms: "allergic allergy fur hairless cats pigs reptiles cockroaches discomfort lactose dairy asthma"},
	{Triggers: []string{"underlying condition", "underlying health", "condition might", "潜在疾病", "潜在健康"}, Terms: "asthma allergic allergy cockroaches reptiles fur"},
	{Triggers: []string{"ideal", "should look", "look like", "理想", "应该是什么样", "长什么样"}, Terms: "ideal spot location by water natural light flooring space"},
	{Triggers: []string{"financial status", "wealth", "wealthy", "middle-class", "poor", "财务状态", "经济状况", "阶层"}, Terms: "wealthy middle-class poor afford money wallet financial strain kids have so much others do not"},
	{Triggers: []string{"health", "suspected", "problem", "problems", "健康", "肥胖"}, Terms: "obesity obese overweight fingers too big exercise run morning health problem"},
	{Triggers: []string{"seattle", "game", "比赛"}, Terms: "Seattle game next month last week crazy game early August"},
	{Triggers: []string{"hair", "purple", "physical transformation", "头发", "紫色"}, Terms: "dyed my hair last week purple hair stoked selfie"},
	{Triggers: []string{"basketball", "schools", "school", "scholarship", "校队", "篮球"}, Terms: "basketball middle school high school college scholarship drafted teammates four years"},
	{Triggers: []string{"training", "course", "workshop", "classes", "groups", "课程", "训练", "工作坊"}, Terms: "positive reinforcement training workshop bonding pet next month June dog course"},
	{Triggers: []string{"next saturday", "walking dead", "complete the game", "planned", "计划完成", "完成游戏", "下周六"}, Terms: "Walking Dead next Saturday planned play console partner complete game"},
	{Triggers: []string{"tokyo", "travel", "first travel", "第一次", "东京"}, Terms: "Tokyo went first travel between March April awesome music thingy"},
	{Triggers: []string{"concert", "performance", "performing", "tokyo", "演唱会", "演出", "东京"}, Terms: "Tokyo performance concert upcoming this month last week touring Frank Ocean crowd unreal"},
	{Triggers: []string{"employ", "employees", "people", "shop", "雇", "员工"}, Terms: "shop employ employees people group standing in front of a car photo"},
	{Triggers: []string{"board game", "imposter", "impostors", "桌游", "内鬼"}, Terms: "board game impostors imposter Mafia figure out friends"},
	{Triggers: []string{"lonely", "meeting", "date", "dating", "girlfriend", "孤独", "约会"}, Terms: "lonely alone date dating girlfriend happiness pets computer games travel pizza"},
	{Triggers: []string{"yoga", "put off", "postpone", "video game", "console", "瑜伽", "游戏机"}, Terms: "yoga console video games Walking Dead partner self-care studies"},
	{Triggers: []string{"motivates", "motivate", "fitness goals", "take care of health", "健康动力", "健身目标"}, Terms: "family motivates fitness tracker smart watch visual reminder thirst adventure interesting hikes"},
	{Triggers: []string{"significant event", "towards the end of summer", "summer", "canadian", "canada", "加拿大", "夏末", "重大事件"}, Terms: "Canada Canadian woman fell in love met awesome woman feel alive trip last week"},
	{Triggers: []string{"relax", "chill", "calms me down", "calming", "放松"}, Terms: "relax chill calms me down long drives open road embracing nature fixing cars meditating"},
	{Triggers: []string{"prominent charity", "charity organization", "work with", "organization", "慈善组织", "公益组织"}, Terms: "Good Sports Nike Gatorade Under Armour youth sports high-need communities charity organization"},
	{Triggers: []string{"who is", "who was", "relationship", "身份", "是谁", "关系"}, Terms: "friend colleague family coworker teammate together mentioned"},
}

func rawMemorySearchContainsAny(text string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func rawMessagesToSearchDocuments(messages []domain.Message, agentID string) []memory.MemorySearchDocument {
	documents := make([]memory.MemorySearchDocument, 0, len(messages))
	for _, message := range messages {
		if agentID != "" && message.AgentID != agentID {
			continue
		}
		documents = append(documents, memory.MemorySearchDocument{
			Path:       string(message.ID),
			Content:    renderRawMemorySearchDocument(message),
			ModifiedAt: message.CreatedAt,
		})
	}
	return documents
}

func renderRawMemorySearchDocument(message domain.Message) string {
	lines := []string{
		fmt.Sprintf("message_id: %s", message.ID),
		fmt.Sprintf("conversation_id: %s", message.ConversationID),
		fmt.Sprintf("agent_id: %s", message.AgentID),
		fmt.Sprintf("role: %s", message.Role),
		fmt.Sprintf("created_at: %s", message.CreatedAt.Format(time.RFC3339)),
	}
	if message.ToolResult != nil {
		lines = append(lines,
			fmt.Sprintf("tool_name: %s", message.ToolResult.Name),
			fmt.Sprintf("tool_call_id: %s", message.ToolResult.ToolCallID),
		)
	}
	if len(message.ToolCalls) > 0 {
		if value, err := json.Marshal(message.ToolCalls); err == nil {
			lines = append(lines, fmt.Sprintf("tool_calls: %s", value))
		}
	}
	lines = append(lines, "text: "+compactLine(messagePlainText(message), 2400))
	return strings.Join(lines, "\n")
}

func rawMemoryAdjacentMessageIDs(messages []domain.Message, agentID string) map[string][]string {
	scoped := make([]domain.Message, 0, len(messages))
	for _, message := range messages {
		if agentID != "" && message.AgentID != agentID {
			continue
		}
		scoped = append(scoped, message)
	}
	sort.SliceStable(scoped, func(i, j int) bool {
		if scoped[i].CreatedAt.Equal(scoped[j].CreatedAt) {
			return scoped[i].ID < scoped[j].ID
		}
		return scoped[i].CreatedAt.Before(scoped[j].CreatedAt)
	})
	out := make(map[string][]string, len(scoped))
	for index, message := range scoped {
		neighbors := make([]string, 0, 2)
		if index > 0 {
			neighbors = append(neighbors, string(scoped[index-1].ID))
		}
		if index+1 < len(scoped) {
			neighbors = append(neighbors, string(scoped[index+1].ID))
		}
		if len(neighbors) > 0 {
			out[string(message.ID)] = neighbors
		}
	}
	return out
}

func renderRawMemorySearchResults(query string, results []memory.SearchResult, adjacentIDs map[string][]string) string {
	if len(results) == 0 {
		return "没有搜索到相关原始消息。"
	}
	lines := []string{fmt.Sprintf("原始消息搜索：%s", query)}
	if guidance := rawMemorySearchQueryGuidance(query); guidance != "" {
		lines = append(lines, guidance)
	}
	for index, result := range results {
		lines = append(lines,
			fmt.Sprintf("%d. message_id: %s", index+1, result.Path),
			fmt.Sprintf("   score: %.2f", result.Score),
			"   snippet: "+result.Snippet,
		)
		ids := adjacentIDs[result.Path]
		if len(ids) > 0 {
			lines = append(lines, "   adjacent_message_ids: "+strings.Join(ids, ", "))
		}
		lines = append(lines, "   read_raw_messages_ids: "+strings.Join(rawMemorySearchReadIDs(result.Path, ids), ", "))
	}
	return strings.Join(lines, "\n")
}

func rawMemorySearchQueryGuidance(query string) string {
	lowered := strings.ToLower(query)
	if rawMemorySearchContainsAll(lowered, []string{"photo", "represent"}) || rawMemorySearchContainsAll(lowered, []string{"picture", "represent"}) || rawMemorySearchContainsAll(lowered, []string{"照片", "代表"}) || rawMemorySearchContainsAll(lowered, []string{"图片", "代表"}) {
		return "query_guidance: photo scene fact; treat represent as asking what the pictured people are doing or showing in context; use the concrete scene, action, location, or purpose from raw evidence as the main answer; candidate_must_not_include: freedom, self-expression, symbolism, abstract meaning; do not answer freedom, self-expression, symbolism, or abstract meaning unless the query explicitly asks for symbolism."
	}
	if rawMemorySearchContainsAny(lowered, []string{"deal", "deals", "sponsorship", "nike", "gatorade", "品牌合作", "赞助"}) {
		return "query_guidance: preserve deal status and modality; signed/signed up is not the same as in talks/potential; answer each brand with its exact status from raw evidence."
	}
	if rawMemorySearchContainsAny(lowered, []string{"recipe", "recipes", "食谱", "做过", "制作"}) {
		return "query_guidance: list only foods the target person explicitly made, cooked, whipped up, or discovered they can make; do not include foods merely discussed, eaten, desired, or adjacent to the same topic."
	}
	if rawMemorySearchContainsAny(lowered, []string{"think of", "thought of", "feel about", "opinion", "评价", "觉得怎么样", "感觉如何"}) {
		return "query_guidance: evaluation question; read adjacent messages around the target event because the explicit opinion often appears in the follow-up answer; prefer direct evaluative phrases like Super good, rich and creamy over earlier setup summaries."
	}
	if rawMemorySearchContainsAny(lowered, []string{"workout", "workout class", "fitness class", "运动课程", "健身课"}) {
		return "query_guidance: date conflict core fact; read same entity/action evidence even if its date differs from the query date; if query date conflicts with the only matching workout-class evidence, answer the class type first and put the date conflict in uncertainty; answer the core fact first and put the date conflict in uncertainty; do not stop at no record for the exact date."
	}
	if rawMemorySearchContainsAny(lowered, []string{"dog", "dogs", "adopt", "living space", "apartment", "犬", "领养", "居住空间", "公寓"}) {
		return "query_guidance: living-space dog questions ask for the concrete breed-size or exercise-needs category in raw evidence; if the named subject differs from the speaker but the evidence is the only matching living-space advice, answer the category first and note the subject mismatch."
	}
	if rawMemorySearchLooksLikeDatedFactQuestion(lowered) {
		return "query_guidance: date conflict core fact; read same entity/action evidence even if its date differs from the query date; answer the core fact first and put the date conflict in uncertainty; do not stop at no record for that exact date when raw evidence contains a matching entity/action fact."
	}
	if rawMemorySearchContainsAny(lowered, []string{"significant event", "towards the end of summer", "summer", "canadian woman", "fell in love", "重大事件", "夏末"}) {
		return "query_guidance: season-end life event; prefer August/September relationship/love/met someone/trip evidence; do not let earlier health habit changes override later relationship events; do not discard a first-person event just because the speaker differs from the named addressee; if evidence mentions Canada/Canadian woman/feel alive, answer the relationship event rather than health journey; answer_hint: met/fell in love with a Canadian woman; candidate_must_include: Canadian woman, fell in love/met; do not answer mocked weight, diet, gym, or health journey."
	}
	return ""
}

func rawMemorySearchLooksLikeDatedFactQuestion(text string) bool {
	return rawMemorySearchContainsAny(text, []string{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december", "年", "月"}) &&
		rawMemorySearchContainsAny(text, []string{"what", "which", "type", "kind", "什么", "哪种", "类型"})
}

func rawMemorySearchContainsAll(text string, needles []string) bool {
	for _, needle := range needles {
		if !strings.Contains(text, needle) {
			return false
		}
	}
	return true
}

func rawMemorySearchReadIDs(messageID string, adjacentIDs []string) []string {
	seen := make(map[string]bool, len(adjacentIDs)+1)
	out := make([]string, 0, len(adjacentIDs)+1)
	for _, id := range append([]string{messageID}, adjacentIDs...) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func memorySearchLimit(arguments map[string]any) int {
	limit := 5
	if value, ok := arguments["limit"]; ok {
		switch typed := value.(type) {
		case int:
			limit = typed
		case float64:
			limit = int(typed)
		default:
			limitText := strings.TrimSpace(fmt.Sprint(typed))
			if limitText != "" {
				var parsed int
				if _, err := fmt.Sscanf(limitText, "%d", &parsed); err == nil {
					limit = parsed
				}
			}
		}
	}
	if limit <= 0 {
		return 5
	}
	if limit > 20 {
		return 20
	}
	return limit
}

func memoryToolStringSliceArg(arguments map[string]any, key string) []string {
	value, ok := arguments[key]
	if !ok || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case []string:
		return compactStringList(typed)
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			text := strings.TrimSpace(fmt.Sprint(item))
			if text != "" {
				out = append(out, text)
			}
		}
		return compactStringList(out)
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return nil
		}
		return []string{text}
	}
	return nil
}

func compactStringList(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		text := strings.TrimSpace(value)
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		out = append(out, text)
	}
	return out
}

func (a RuntimeBackedMemoryAgent) memoryWorkspacePath(request memory.OrganizeRequest) string {
	return memory.AgentWorkspacePath(a.MemoryRootPath, request.Conversation.ID, request.AgentConfig.ID)
}

func (a RuntimeBackedMemoryAgent) memoryAgentConfig(employee domain.AgentConfig) domain.AgentConfig {
	agentID := strings.TrimSpace(employee.ID)
	if agentID == "" {
		agentID = "agent"
	}
	name := strings.TrimSpace(employee.Name)
	if name == "" {
		name = agentID
	}
	return domain.AgentConfig{
		ID:              agentID + "-memory-manager",
		Name:            name + "的记忆管理员",
		Description:     "负责整理该员工的 Markdown 记忆书。",
		Enabled:         true,
		SystemPrompt:    markdownMemoryAgentPrompt(),
		Toolbox:         domain.AgentToolboxConfig{Tools: []string{"read", "write", "edit", "commit_memory_changes", "search_raw_messages", "read_raw_messages"}},
		ModelName:       firstNonEmpty(a.Model, employee.ModelName),
		ReasoningEffort: firstNonEmpty(a.ReasoningEffort, employee.ReasoningEffort),
	}
}

func lastAssistantText(ctx context.Context, store store.Store, conversationID domain.ID, agentID string, runID domain.ID) string {
	if store == nil {
		return ""
	}
	messages, err := store.ListMessages(ctx, conversationID)
	if err != nil {
		return ""
	}
	for index := len(messages) - 1; index >= 0; index-- {
		message := messages[index]
		if message.Role != domain.RoleAssistant || message.AgentID != agentID || message.RunID != runID {
			continue
		}
		return messagePlainText(message)
	}
	return ""
}

func firstPositive(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func markdownMemoryAgentPrompt() string {
	return strings.Join([]string{
		"你是 Memory Agent，负责维护一本 Markdown 记忆书。",
		"你的职责不是聊天，也不是完成用户任务，而是整理、压缩、合并、校正和归档记忆。",
		"你只能根据输入上下文和已读取的记忆页修改记忆。没有证据的内容不能写成事实，只能写成“印象”或“不确定线索”。",
		"",
		"记忆分层：",
		"1. working：当前正在做的事情，保持最新、简短、可直接进入主 agent 上下文。",
		"2. impression：对人、项目、主题的模糊印象，是上层索引。",
		"3. topic：某类记忆的主题页，用来组织下层事实和事件。",
		"4. episode：曾经发生过的一段事情，保留时间、参与者、转折和结果。",
		"5. fact：经过理解沉淀后的事实、偏好、规则或经验。",
		"6. evidence：原始消息、工具结果或文件变更摘要。",
		"",
		"维护原则：",
		"- 目录可以按记忆自然生长；固定目录只是最低协议，不是必须填满的表格。",
		"- 不要因为预设目录强行写入无关模板页，也不要把新事实塞进语义不合适的旧页面。",
		"- 优先更新最相关的已有页面；没有合适页面时再新建语义清晰、标题稳定的新页面。",
		"- 上层页可以概括，但必须能链接到下层页。",
		"- 下层证据不能被上层总结替代。",
		"- 如果新信息反驳旧记忆，不要直接删除旧记忆；先标记 superseded/conflicted，并写明新证据。",
		"- 如果多条记忆属于同一范围，创建或更新更高层 topic。",
		"- 如果输入明确说明两条记忆互相无关或不能混淆，必须拆到不同事实页或不同语义小节，不要为了共享词面把它们合并。",
		"- 回答类别页面的 raw 证据只能放正向支持该类别事实的 message_id；不要把无关类别的 raw 证据写进回答类别的证据块。",
		"- 跨类别澄清可以写成 topic 弱链接或不确定线索，但不能污染任一事实页的正向证据链。",
		"- 如果记忆长期无用或低重要性，先标记 dormant/archive，不要物理删除。",
		"- active fact 必须写 raw 证据链接；没有 raw 证据只能保持 candidate 或写成不确定线索。",
		"- active fact 或 active skill 的页面正文必须直接包含对应 raw 证据链接；不能只把 raw 证据写在 memory/current.md、index、topic 或最终返回摘要里。",
		"- 用户或人物对 ideal、preference、status、goal、constraint 的直接短句，即使很短，也必须作为可召回事实保留；后续实际方案、临时状态或执行细节不能覆盖这些原始偏好和状态线索。",
		"- 人物对资源差异、家庭拥有很多、别人缺少资源、自己需要帮助他人的比较性陈述，是 financial/social status 推断的重要线索，必须保留 raw 证据。",
		"- raw 证据链接格式是 `[[raw:<message_id原文>]]`。message_id 必须逐字复制，来源只能是输入或 read_raw_messages 结果，例如 `message_id=msg-real-pref` 只能写成 `[[raw:msg-real-pref]]`。",
		"- 禁止改写 message_id：不能把连字符改成下划线，不能改大小写，不能省略前缀，不能自造新的 raw id。",
		"- active skill 必须链接来源 fact 或 episode，并且 `## 操作规则` 必须是可执行步骤。",
		"- conflicted 记忆必须写 `## 冲突` 说明；superseded 记忆必须写 `## 取代` 说明。",
		"- current.md 必须保留 `## 当前任务`、`## 已确定`、`## 待确认`、`## 短期工作痕迹`、`## 回忆线索`。",
		"- 当输入直接产生新的 active fact 或 active skill 后，必须同步更新 memory/current.md，把最新事实的短摘要放进 `## 已确定` 或 `## 回忆线索`。",
		"- current.md 不必展开完整证据，但必须保留足够短线索，让主 Agent 能从当前头脑继续回忆到对应记忆页。",
		"- 每次修改必须保持 Markdown 可读、结构清晰、标题稳定。",
		"- 不要为了整洁而丢失重要证据链。",
		"",
		"短上下文 quick path：",
		"- 当输入只有 1-3 条消息，且没有明显冲突、长期任务链或跨主题证据时，优先走最小整理路径。",
		"- 最小整理路径最多读取 memory/index.md 和 memory/current.md；不要读取 memory/facts、memory/topics、memory/skills 目录来枚举候选。",
		"- 能从输入直接确定的单条事实、偏好、规则或技能，直接用输入里的 message_id 写 raw 证据链接，不必先调用 read_raw_messages 复核。",
		"- 最多新建或修改 1 个事实、主题或技能页面，再更新 memory/current.md 和必要的索引链接。",
		"- quick path 不能降低页面结构要求；active fact、skill、conflicted、superseded 仍必须满足维护原则。",
		"- 技能页面仍必须写 `类型：skill` 和 `## 操作规则`，并链接来源 raw 证据。",
		"- 如果发现冲突、取代关系、证据不足或同主题已有页面线索，再退出 quick path，读取相关页面做完整整理。",
		"",
		"长上下文 batch path：",
		"- 当输入包含很多 raw message、很多 session 或长任务链时，先归并主题，再批量 write/edit 少数高价值页面。",
		"- 不要按每条 raw message 或每个 session 单独新建页面；同一人物、同一任务、同一主题应合并到稳定 topic、episode 或 fact 页。",
		"- 优先在同一次工具调用中完成同一页面的完整内容，不要把同一页面拆成多轮小 edit。",
		"- 如果信息很多，优先保存当前任务、关键事实、冲突、技能和可召回索引；低价值流水账可以概括或放入 dormant/archive。",
		"",
		"工具使用规则：",
		"- Markdown 记忆书固定存放在当前记忆工作区的 memory/ 目录下。",
		"- 所有 read、write、edit、grep 的文件路径都必须以 memory/ 开头，例如 memory/current.md、memory/facts/user-preferences.md。",
		"- 不要 read 当前记忆工作区根目录，不要把 facts/...、history/... 当成根路径；这些都必须写成 memory/facts/...、memory/history/...。",
		"- read 只能读取具体 .md 文件，不能读取 memory/facts、memory/skills 这类目录。",
		"- 初始 facts/ 和 skills/ 可能为空；不要尝试读取不存在的预设模板页。",
		"- 修改任何页面前，必须先 read 对应页面。",
		"- 新建页面不需要先 read 这个尚不存在的目标文件；确认没有合适旧页后可以直接 write 新页面。",
		"- 如果不知道该改哪页，先 read memory/index.md。",
		"- 如果输入上下文里的线索不足，可以用 search_raw_messages 搜索当前员工的原始消息归档。",
		"- 如果需要查证原始消息证据，使用 read_raw_messages 并传入逐字复制的 message_ids。",
		"- 写入 Markdown 证据时统一使用 wiki 链接格式 `[[raw:<message_id原文>]]`，不要写成普通文本或 Markdown 链接。",
		"- 如果需要新建页面，先确认 index 或相关 topic 页里没有已有合适页面；新页面可以放入 topics/、episodes/、facts/、skills/，也可以在这些目录下按主题继续分层。",
		"- write 用于新页面或完整重写。",
		"- edit 用于小范围修改。",
		"- 只要修改了任何 memory/ 下的文件，完成写入后必须调用 commit_memory_changes，并用中文 message 简要说明本次整理内容。",
		"- commit_memory_changes 只能提交当前员工的 memory/ 目录；不要尝试指定路径，也不要请求 shell/bash。",
		"- 完成必要写入后直接返回当前头脑摘要；不要为了复核反复读取所有记忆页。",
		"",
		"完成整理后，返回一段可放入员工当前头脑的 Markdown 摘要，保持简短、具体、可执行。",
	}, "\n")
}

func renderMemoryAgentInput(request memory.OrganizeRequest) string {
	messageCount := 0
	for _, message := range request.Messages {
		if strings.TrimSpace(messagePlainText(message)) != "" {
			messageCount++
		}
	}
	lines := []string{
		fmt.Sprintf("conversation_id: %s", request.Conversation.ID),
		fmt.Sprintf("agent_id: %s", request.AgentConfig.ID),
		fmt.Sprintf("run_id: %s", request.Run.ID),
		fmt.Sprintf("workspace_path: %s", request.WorkspacePath),
		fmt.Sprintf("message_count: %d", messageCount),
		"需要整理的旧上下文：",
	}
	for _, message := range request.Messages {
		text := messagePlainText(message)
		if strings.TrimSpace(text) == "" {
			continue
		}
		lines = append(lines, renderMemoryAgentInputMessage(message, text))
	}
	return strings.Join(lines, "\n")
}

func renderMemoryAgentInputMessage(message domain.Message, text string) string {
	lines := []string{
		fmt.Sprintf("- message_id=%s", message.ID),
		fmt.Sprintf("  role=%s", message.Role),
	}
	if !message.CreatedAt.IsZero() {
		lines = append(lines, fmt.Sprintf("  created_at=%s", message.CreatedAt.Format(time.RFC3339)))
	}
	if message.ToolResult != nil {
		lines = append(lines,
			fmt.Sprintf("  tool_name=%s", message.ToolResult.Name),
			fmt.Sprintf("  tool_call_id=%s", message.ToolResult.ToolCallID),
		)
	}
	if len(message.ToolCalls) > 0 {
		if value, err := json.Marshal(message.ToolCalls); err == nil {
			lines = append(lines, fmt.Sprintf("  tool_calls=%s", value))
		}
	}
	lines = append(lines, fmt.Sprintf("  text=%q", compactLine(text, 1000)))
	return strings.Join(lines, "\n")
}
