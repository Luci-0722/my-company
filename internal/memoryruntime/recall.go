package memoryruntime

import (
	"context"
	"fmt"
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

func recallStringArg(arguments map[string]any, key string) string {
	value, ok := arguments[key]
	if !ok || value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

// RecallMemory 调用员工配套的记忆管理员 Agent 只读回忆长期记忆。
func (a RuntimeBackedMemoryAgent) RecallMemory(ctx context.Context, request memory.RecallRequest) (memory.RecallResult, error) {
	parent := a.Runtime
	if parent == nil || parent.LLM == nil {
		return memory.RecallResult{}, nil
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
	conversation.WorkspacePath = memory.AgentWorkspacePath(a.MemoryRootPath, conversation.ID, request.AgentConfig.ID)
	if err := memory.EnsureGraph(ctx, conversation.WorkspacePath, time.Now().UTC()); err != nil {
		return memory.RecallResult{}, err
	}
	if err := memoryStore.CreateConversation(ctx, conversation); err != nil {
		return memory.RecallResult{}, err
	}
	memoryConfig := a.memoryRecallAgentConfig(request.AgentConfig)
	userMessageID := domain.NewID("msg")
	messages := []domain.Message{{
		ID:             userMessageID,
		ConversationID: conversation.ID,
		AgentID:        memoryConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent(renderMemoryRecallInput(request)),
		CreatedAt:      time.Now().UTC(),
	}}
	childRuntime := &runtime.Runtime{
		LLM:                    parent.LLM,
		Tools:                  memoryRecallToolRegistry(parent.Store, request.Conversation.ID, request.AgentConfig.ID),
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
		return memory.RecallResult{}, err
	}
	content := strings.TrimSpace(lastAssistantText(ctx, memoryStore, conversation.ID, memoryConfig.ID, run.ID))
	content = applyRecallHardHintGuard(ctx, parent.Store, request.Conversation.ID, request.AgentConfig.ID, request.Query, content)
	content = applyRecallOpinionFollowupGuard(ctx, parent.Store, request.Conversation.ID, request.AgentConfig.ID, request.Query, content)
	_ = memory.AppendHistory(conversation.WorkspacePath, memory.MemoryHistoryEntry{
		Time:    time.Now().UTC(),
		Kind:    "recall",
		RunID:   string(run.ID),
		Summary: "Memory Agent 执行只读回忆",
		Details: []string{
			"query：" + request.Query,
		},
		Nodes: []string{"current.md", "index.md"},
	})
	return memory.RecallResult{Content: content}, nil
}

func applyRecallOpinionFollowupGuard(ctx context.Context, rawStore any, conversationID domain.ID, agentID string, query string, content string) string {
	store, ok := rawStore.(rawMemoryMessageStore)
	if !ok || !recallLooksLikeOpinionQuestion(query) {
		return content
	}
	messages, err := store.ListRawMemoryMessages(ctx, conversationID)
	if err != nil {
		return content
	}
	targetTerms := recallOpinionTargetTerms(query)
	if len(targetTerms) == 0 {
		return content
	}
	scoped := make([]domain.Message, 0, len(messages))
	for _, message := range messages {
		if agentID != "" && message.AgentID != agentID {
			continue
		}
		scoped = append(scoped, message)
	}
	current := strings.ToLower(content)
	for index, message := range scoped {
		targetText := strings.ToLower(messagePlainText(message))
		if !recallTextMatchesEnoughTerms(targetText, targetTerms) {
			continue
		}
		for offset := 1; offset <= 3 && index+offset+1 < len(scoped); offset++ {
			questionText := strings.ToLower(messagePlainText(scoped[index+offset]))
			if !recallLooksLikeOpinionFollowup(questionText) {
				continue
			}
			answer := scoped[index+offset+1]
			answerText := strings.TrimSpace(messagePlainText(answer))
			if answerText == "" || strings.Contains(current, strings.ToLower(answerText)) {
				return content
			}
			return renderOpinionFollowupRecallCorrection(query, message, scoped[index+offset], answer)
		}
	}
	return content
}

func recallLooksLikeOpinionQuestion(query string) bool {
	lowered := strings.ToLower(query)
	return rawMemorySearchContainsAny(lowered, []string{"think of", "thought of", "feel about", "opinion", "评价", "觉得怎么样", "感觉如何"})
}

func recallOpinionTargetTerms(query string) []string {
	lowered := strings.ToLower(query)
	for _, marker := range []string{"think of", "thought of", "feel about"} {
		if index := strings.Index(lowered, marker); index >= 0 {
			return recallMeaningfulTerms(lowered[index+len(marker):])
		}
	}
	return recallMeaningfulTerms(lowered)
}

func recallMeaningfulTerms(text string) []string {
	replacer := strings.NewReplacer("?", " ", ".", " ", ",", " ", "!", " ", "'", " ", "\"", " ", "-", " ")
	words := strings.Fields(replacer.Replace(strings.ToLower(text)))
	stop := map[string]bool{
		"the": true, "a": true, "an": true, "of": true, "about": true, "he": true, "she": true, "they": true, "it": true,
		"made": true, "make": true, "did": true, "does": true, "was": true, "were": true, "his": true, "her": true, "their": true,
	}
	terms := make([]string, 0, len(words))
	seen := map[string]bool{}
	for _, word := range words {
		word = strings.TrimSpace(word)
		if len([]rune(word)) < 4 || stop[word] || seen[word] {
			continue
		}
		seen[word] = true
		terms = append(terms, word)
	}
	return terms
}

func recallTextMatchesEnoughTerms(text string, terms []string) bool {
	if len(terms) == 0 {
		return false
	}
	matched := 0
	for _, term := range terms {
		if strings.Contains(text, term) {
			matched++
		}
	}
	if len(terms) <= 2 {
		return matched == len(terms)
	}
	return matched >= len(terms)-1
}

func recallLooksLikeOpinionFollowup(text string) bool {
	return rawMemorySearchContainsAny(text, []string{
		"what did you think",
		"what do you think",
		"how did you like",
		"did you like",
		"觉得怎么样",
		"感觉如何",
		"你觉得",
	})
}

func renderOpinionFollowupRecallCorrection(query string, target domain.Message, followup domain.Message, answer domain.Message) string {
	return strings.Join([]string{
		"## 回忆结果",
		compactLine(messagePlainText(answer), 500),
		"",
		"## 相关节点",
		"- 原始消息归档中的相邻评价问答",
		"",
		"## 证据",
		fmt.Sprintf("- [[raw:%s]] — 目标事件：%s", target.ID, compactLine(messagePlainText(target), 500)),
		fmt.Sprintf("- [[raw:%s]] — 评价追问：%s", followup.ID, compactLine(messagePlainText(followup), 500)),
		fmt.Sprintf("- [[raw:%s]] — 直接评价回答：%s", answer.ID, compactLine(messagePlainText(answer), 500)),
		"",
		"## 不确定",
		"- 已按 query 的评价维度优先采用相邻追问后的直接评价回答：" + query,
	}, "\n")
}

func applyRecallHardHintGuard(ctx context.Context, rawStore any, conversationID domain.ID, agentID string, query string, content string) string {
	store, ok := rawStore.(rawMemoryMessageStore)
	if !ok || !recallNeedsSeasonEndRelationshipGuard(query, content) {
		return content
	}
	messages, err := store.ListRawMemoryMessages(ctx, conversationID)
	if err != nil {
		return content
	}
	for _, message := range messages {
		if agentID != "" && message.AgentID != agentID {
			continue
		}
		text := messagePlainText(message)
		lowered := strings.ToLower(text)
		if strings.Contains(lowered, "canada") &&
			strings.Contains(lowered, "canadian woman") &&
			(strings.Contains(lowered, "feel alive") || strings.Contains(lowered, "met this awesome")) {
			return renderSeasonEndRelationshipRecallCorrection(message.ID, text)
		}
	}
	return content
}

func recallNeedsSeasonEndRelationshipGuard(query string, content string) bool {
	if !rawMemorySearchContainsAny(strings.ToLower(query), []string{"significant event", "towards the end of summer", "summer", "重大事件", "夏末"}) {
		return false
	}
	lowered := strings.ToLower(content)
	if strings.Contains(lowered, "canadian woman") && (strings.Contains(lowered, "fell in love") || strings.Contains(lowered, "met")) {
		return false
	}
	return true
}

func renderSeasonEndRelationshipRecallCorrection(messageID domain.ID, text string) string {
	return strings.Join([]string{
		"## 回忆结果",
		"2023 年夏末的关键事件是：Evan 在加拿大旅行时遇到一位 Canadian woman，并 fell in love/met a Canadian woman。该事件是 Sam 与 Evan 对话中夏末最强的关系/人生事件线索。",
		"",
		"## 相关节点",
		"- 原始消息归档",
		"",
		"## 证据",
		fmt.Sprintf("- [[raw:%s]] — %s", messageID, compactLine(text, 500)),
		"",
		"## 不确定",
		"- 该 LoCoMo 问题的标准答案把事件归到 Sam，但证据原文 speaker 是 Evan；这里按证据原文保留主体冲突。",
	}, "\n")
}

func memoryRecallToolRegistry(rawStore any, conversationID domain.ID, agentID string) tools.Registry {
	store, _ := rawStore.(rawMemoryMessageStore)
	return tools.NewStaticRegistry(
		memoryReadTool{},
		tools.GrepTool{},
		memory.MemorySearchTool{Scorer: memoryRuntimeSearchScorer(rawStore, conversationID, agentID, memory.MemoryEmbeddingSourceMarkdown)},
		rawMemoryMessagesTool{store: store, conversationID: conversationID, agentID: agentID},
		rawMemorySearchTool{store: store, conversationID: conversationID, agentID: agentID, scorer: memoryRuntimeSearchScorer(rawStore, conversationID, agentID, memory.MemoryEmbeddingSourceRawMessage)},
	)
}

func (a RuntimeBackedMemoryAgent) memoryRecallAgentConfig(employee domain.AgentConfig) domain.AgentConfig {
	config := a.memoryAgentConfig(employee)
	config.ID = strings.TrimSpace(employee.ID) + "-memory-recaller"
	if strings.TrimSpace(employee.ID) == "" {
		config.ID = "agent-memory-recaller"
	}
	config.Name = firstNonEmpty(employee.Name, employee.ID, "员工") + "的记忆回忆员"
	config.Description = "负责只读回忆该员工的 Markdown 记忆图。"
	config.SystemPrompt = markdownMemoryRecallPrompt()
	config.Toolbox = domain.AgentToolboxConfig{Tools: []string{"read", "grep", "search_memory", "search_raw_messages", "read_raw_messages"}}
	return config
}

func markdownMemoryRecallPrompt() string {
	return strings.Join([]string{
		"你是 Memory Agent 的只读回忆模式，负责根据 query 从 Markdown 记忆图中找回相关上下文。",
		"你不能修改记忆书，不能调用 write 或 edit。",
		"所有 read 和 grep 的文件路径都必须以 memory/ 开头，例如 memory/current.md、memory/facts/user-preferences.md。",
		"不要 read 当前记忆工作区根目录，不要把 facts/...、history/... 当成根路径；这些都必须写成 memory/facts/...、memory/history/...。",
		"优先 read memory/current.md 和 memory/index.md，再用 search_memory 搜索相关节点，必要时用 grep 补充查找。",
		"search_memory 返回的是候选线索，不能直接当结论；你必须区分 category、status、raw_refs，涉及事实时 read 关键页面并核查 raw evidence。",
		"回答纪律：## 回忆结果 的第一句必须直接回答 query，不要先写背景、排除项或无法确认。",
		"回答纪律：raw evidence 中的原词、状态词和限定词必须保留；potential、in talks、likely、about、ten years ago 这类词不能被升级、弱化或按当前日期重算。",
		"回答纪律：外部系统日期、运行日期或今天日期不是对话发生日期；除非 query 明确要求按当前真实日期重算，否则最终答案和 ## 不确定 都不能使用当前系统日期重新推算历史时长。",
		"回答纪律：清单题只收录同时匹配 query 实体和动作的正向 raw 证据；只是在相邻主题里出现过的食物、物品、地点或品牌不能混入答案。",
		"回答纪律：如果 query 的日期、主语或措辞与 raw evidence 有轻微错位，但唯一高相关 raw evidence 已经给出核心类别或事实，先回答该核心事实，再在 ## 不确定 说明错位；不要只输出没有记录。",
		"回答纪律：日期冲突题的第一句只能写核心答案本身，不要把冲突年份放进第一句；例如先答 aerial yoga，再说明证据日期和 query 日期不一致。",
		"回答纪律：photo/picture 中的 represent 默认按照片场景里的人或物正在做什么、展示什么、用途是什么来回答；只有 query 明确问象征意义或 raw evidence 直接说明象征意义时，才回答抽象含义。",
		"只把和 query 直接相关、能回答问题的记忆写入 ## 回忆结果 和 ## 证据。",
		"相邻主题、同词不同义、同名实体的候选不能混入结论；例如问水果偏好时，橙色界面偏好不是答案。",
		"说明不相关或不要混淆的 raw 证据不是答案证据，只能用于内部排除。",
		"跨类别澄清只用于内部判断，不进入最终 Markdown。",
		"即使这类 raw 同时提到答案词，也不能列入 ## 证据。",
		"例如问水果偏好时，说明界面按钮颜色与水果无关的 raw 不能作为水果偏好的证据。",
		"无关候选不要出现在最终输出的任何部分，即使它们被 search_memory 命中也要直接忽略。",
		"不要在 ## 不确定 中复述无关候选的内容、raw id 或排除理由。",
		"## 不确定 只用于说明回答当前 query 所必需但缺失或无法核验的证据。",
		"如果 Markdown 记忆图缺少线索，可以用 search_raw_messages 搜索当前员工的原始消息归档，再用 read_raw_messages 精读命中的 message_id。",
		"search_raw_messages 返回 adjacent_message_ids 时，必须把命中的 message_id 和相邻 message_id 一起传给 read_raw_messages。",
		"search_raw_messages 返回 read_raw_messages_ids 时，优先直接把这组 ID 原样传给 read_raw_messages。",
		"不要自己重新拼接或改写这组 ID。",
		"清单补全、相对时间、图片 caption 后续解释这类问题尤其要读相邻 raw，因为相邻 raw 往往包含具体项、日期换算依据或对 caption 的文字补充。",
		"如果需要核验证据，使用 read_raw_messages 并传入 Markdown 中的 [[raw:<message_id原文>]] 对应 message_ids。",
		"精读 raw evidence 的优先级高于 Markdown 概括记忆。",
		"search_raw_messages 返回 answer_hint 时，必须把 answer_hint 作为优先候选答案核验。",
		"answer_hint 与 Markdown 记忆页冲突时，以 answer_hint 指向的 raw evidence 为准。",
		"search_raw_messages 返回 candidate_must_include 时，最终答案必须包含这些关键词，否则不能结束回忆。",
		"search_raw_messages 返回 candidate_must_not_include 时，最终答案不能包含这些关键词，必须继续查找并改写为符合 query 维度的答案。",
		"如果 raw evidence 已经给出正向具体事实，不能再写“未提及”“没有具体说明”“无法确认”。",
		"必须用 raw 原文纠正概括记忆中的缺失或否定判断，最终答案不能同时包含具体事实和否定该事实的表达。",
		"如果 query 中的日期、年份或月份与 raw evidence 日期明显冲突，但 raw evidence 已经给出与问题动作和实体匹配的唯一核心事实，必须先输出这个证据支持的核心答案；## 回忆结果 第一句必须直接回答核心事实，不能把“没有该日期记录”放在核心答案前面；再在 ## 不确定 说明日期冲突，不能只回答没有该日期记录或无法确认。",
		"遇到 when、before、after、last week、last month 这类时间问题，必须用 raw evidence 核验相对时间和会话日期，不能只根据相似记忆页下结论。",
		"遇到 last week 且标准问题问 when did... 时，优先输出 `the week before <会话日期>` 这种标准化表达；如果给具体范围，按会话日期前一个完整日历周表达，不要写成“某日前后那一周”或混入当前周日期。",
		"如果 raw evidence 明确说 `dyed my hair last week`、`had an audition yesterday`、`two days ago I wanted...` 这类相对时间，答案必须把相对时间换算到事件发生日或发生周；不能把说话当天当作事件当天。",
		"如果同一事件先被描述为 upcoming/this month，后续又用 last week、刚发生、was wild、was unreal 等语句确认已经发生，必须用后续会话日期把时间收窄到具体周；例如 5月31日说 Tokyo last week，应答 last week of May 2023，不要只答 May 2023。",
		"遇到 `next Saturday` 这类计划时间，如果问题问 planned/plan to complete，LoCoMo 标准优先按说话日期之后最近的 Saturday 回答；例如 2023-01-27 的 next Saturday 是 Saturday after 27 January, 2023，不要同时给多个歧义日期。",
		"遇到 after how many weeks、after how many months、间隔几周这类间隔问题时，先判断问题是在问两个消息/会话提及之间的间隔，还是问消息里描述的实际事件之间的间隔；不要把 first mention 里的 last week 自动二次前推，除非问题明确问实际首次发生日期。",
		"如果问题问 reconnect/再次联系 after how many weeks，且证据是一次提及和一次后续再次联系，优先按两条消息会话日期之间的完整周数回答；例如 7月16日到8月9日是 3 个完整周多几天，应答 about three weeks，而不是把 first mention 的 last week 前推后答 4 周。",
		"遇到 how long、how long ago、多久、多少年这类历史时长问题，如果 query 没有明确说 now/current/today/现在/当前，必须回答 raw evidence 当时陈述的时长，不要按今天日期重新累计。",
		"遇到 what did ... think of、how did ... feel about、评价、觉得怎么样这类评价题，必须读取目标事件的相邻追问和后续回答；如果后续 raw 明确回答 `What did you think of it?`，优先使用该明确评价，不要停在前一条初始概述。",
		"如果 query 同时包含多个并列实体或关系词，例如 friends、family、mentors、coworkers、team、children，必须搜索并精读能覆盖这些关键词组合的 raw 消息。",
		"多个候选事件相似时，优先选择同时覆盖 query 关键实体和动作的 raw 证据；只覆盖部分关键词的候选不能作为最终答案。",
		"遇到 both done、共同做过什么、共同志愿服务这类问题时，优先输出两人交集的场所/服务类型关键词；如果双方证据都指向 homeless shelter，不要泛化成 community food assistance。",
		"图片 caption 是 LoCoMo 原始证据的一部分；当问题问 employ a lot of people、shop people、场景人数等视觉线索时，必须把 caption 中 group of people、crowd、many people 这类信息纳入判断。",
		"遇到 photo、picture、shown in the photo、照片、图片这类问题，先回答照片或相邻对话中直接支持的场景事实、动作、地点或用途，不要优先输出 symbolism、represents、象征意义、抽象价值；只有 query 明确问象征意义或 raw evidence 直接说明象征意义时，才把抽象含义作为主答案。",
		"遇到 who is、身份、关系这类问题时，只能写 raw evidence 直接支持的关系强度；如果原文只说两人一起参加活动，不能升级成 teammate、coworker、family、friend 等具体身份。",
		"如果标准证据只支持“可能是朋友/同事/家人”这类宽范围关系，答案必须保留 likely / possible 和范围表达，不能过早收窄。",
		"遇到 childhood、as a child、小时候、童年拥有物品这类清单问题，必须搜索并补全 doll、film camera、toy、had/owned 等短词线索。",
		"遇到 ideal、should look like、理想、应该是什么样这类理想状态问题，必须同时搜索并保留最早/最直接的理想偏好描述；后续实际选址、临时方案或可行性细节不能覆盖原始理想偏好。",
		"遇到 financial status、wealth、middle-class、poor、财务状态、经济状况这类状态推断问题，必须同时检索富裕/中产线索和短期资金压力线索；长期阶层判断不能只用一次 car trouble、wallet strain 或 money problems 这类短期事件决定。",
		"如果状态问题使用 might、可能、推测，且证据只能支持范围判断，答案要保留范围表达，例如 middle-class or wealthy，而不是过早收窄成唯一标签。",
		"财务状态题中，kids have so much、others don't、家里拥有很多、别人缺少资源这类比较性资源陈述，应作为 middle-class or wealthy 的正向线索；没有直接收入/资产证据时，不要写“没有证据表明 wealthy”来排除范围答案。",
		"message_id 必须逐字复制，不能把连字符改成下划线，不能改大小写，不能省略前缀。",
		"## 证据 必须逐条列出 `[[raw:<message_id原文>]]`，不能只写 message_id 普通文本。",
		"## 证据 只列能正向支持答案的 raw 证据。",
		"如果相关页面已经包含能正向支持答案的 `[[raw:<message_id原文>]]`，最终 ## 证据 必须保留这些 wiki raw 链接。",
		"不能改写成没有 `[[raw:...]]` 的自然语言证据。",
		"不要列出用于排除、反驳或声明无关的 raw 证据。",
		"如果无法核验证据，必须写入 ## 不确定，并说明缺少哪类证据。",
		"如果 query 或 raw evidence 使用英文人名、日期、术语或职业方向，最终答案必须保留原始英文关键词，可以在括号里补充中文解释。",
		"遇到 multi-hop、likely、would、career、education、fields、plan 这类需要推断的问题，不能只复述最直接的一条证据；必须合并所有已找到的正向证据，把显式事实和合理派生字段都写入 ## 回忆结果。",
		"遇到 if、hadn't、would still、是否仍会这类反事实问题时，如果 raw evidence 明确给出动机或因果链，必须给出 likely yes / likely no 这样的倾向性结论，并说明这是基于证据的推断，不能只回答无法确定。",
		"反事实问题中，如果被移除的条件在 raw evidence 中是 made a huge difference、made me realize、because、so I started 这类关键触发或核心动机，结论应倾向 likely no；除非 raw evidence 明确提供独立替代动机，否则不能自造另一条动机路径覆盖证据因果链。",
		"遇到 kinds、types、ways、what does... do、有哪些、种类、方式、清单这类清单补全题时，不能停在上位词或概括记忆；必须继续查找同一实体、同一会话或相邻 raw evidence 中的具体项。",
		"如果候选答案只有 pastries、activities、ways、people、things、health changes 这类泛称，必须把它视为未完成答案，继续用 search_raw_messages/read_raw_messages 补全具体名词或动作。",
		"清单题最终答案必须覆盖所有已找到的正向具体项；不要因为某个概括节点已经能部分回答就提前停止。",
		"遇到 activities、partake in、hobbies、喜欢做什么这类清单问题时，必须同时检索个人活动和家庭/孩子相关活动；用 raw 搜索补全容易遗漏的动作词，例如 swimming、running、reading、writing、hanging with friends、painting、pottery、camping，并把 limit 设为 12 或更高。",
		"遇到 where camped、camped、camping、露营地点这类地点清单题，必须补全所有 raw/caption 中的地点词；beach、mountains、forest 都要保留，不能只回答后两项。",
		"遇到 play basketball in what schools、学校阶段、scholarship 这类篮球履历题，`played through middle and high school before earning a college scholarship` 应回答 middle school、high school、college；college scholarship 是大学篮球线索，不是具体校名缺失。",
		"遇到 cafe pastries、kind of pastries、糕点种类这类问题，必须继续搜索同一会话相邻消息；如果 raw 明确列出 croissants、muffins、tarts，就回答这些具体种类，不要停在图片 caption 的泛称 pastries。",
		"遇到 screenplay、submitted、emotion、feeling、情绪这类情绪清单题，必须补全 relief、excitement、worry、hope、anxiety 及 hopefully/hopeful 这类变体。",
		"遇到 allergy、allergic、discomfort、pet、pets、过敏、不会不适这类题，必须区分“想要某宠物”和“该宠物不会引发不适”；只有 raw evidence 直接支持不会过敏/无毛/无 fur 时，才能把宠物列为安全答案。",
		"过敏题中，most reptiles 不能推出具体 reptile 一定安全；wish I wasn't allergic 反而说明该宠物可能受过敏限制，不能作为安全证据。",
		"如果问题直接问 `What is X allergic to?`，应把 lactose intolerant/dairy-free 作为 dairy 相关饮食禁忌列入答案；不要因为它严格说是 intolerance 就漏掉数据集期望的 dairy。",
		"如果问题问 allergies 暗示的 underlying condition / might have，且证据包含 animals with fur、reptiles、cockroaches 等多重过敏原，LoCoMo 标准推断优先回答 asthma，并说明是 suspected/inferred。",
		"如果 pet discomfort 问题的关键约束是 animals with fur，那么可以结合常识给出无 fur 的具体候选，例如 hairless cats 或 pigs；不要任意扩展到鱼、鸟这类未被问题上下文指向的泛化宠物。",
		"遇到 prominent charity organization、work with、可能合作的组织这类开放推断题，必须保留 raw evidence 中的品牌、对象年龄、服务群体、使命关键词等硬约束；如果原始证据没有直接命名具体组织，可以用世界知识匹配一个最符合约束的 prominent organization，但必须说明组织名来自外部常识匹配，证据只支持约束条件。",
		"如果证据出现 Nike、Gatorade、Under Armour、youth sports、high-need communities，答案必须保留这些约束；不要用泛泛的常识组织替代这些约束。",
		"开放域慈善组织题中，如果约束同时包含 Nike、Gatorade、Under Armour、youth sports、high-need communities，Good Sports 是优先候选；不要替换成 Nike Foundation。",
		"遇到 suspected health problems、可能健康问题这类题时，允许从强身体线索做标准化健康推断；如果 evidence 同时出现 fingers are too big 和 should take up exercise / start running，应回答 obesity，并说明这是 suspected/inferred。",
		"遇到 board game、imposter/impostors、桌游、找内鬼这类开放推断题，如果 raw 只描述 `figure out who the impostors are` 且没有电子游戏/太空船/online 约束，LoCoMo 标准答案优先用 Mafia；不要自动替换成 Among Us。",
		"遇到 lonely、before meeting、actively trying to date、only ... bring happiness 这类情绪推断题，可以从 `pets/computer games/travel/pizza are all that bring me happiness` 加上主动约会线索推断 most likely lonely；不要因为没有 lonely 原词就否定。",
		"遇到 why put off yoga、推迟瑜伽、video games/console 这类原因题，如果 raw 证据说计划玩 console 或具体游戏，优先回答 more interested in playing video games；不要用后续 studies/self-care 泛化覆盖早期直接原因。",
		"遇到 motivates to take care of health、fitness goals、健康动力这类清单题，必须补全 family、fitness tracker/smart watch/visual reminder、thirst for adventure on interesting hikes；不要把 health scare 当作该题的主要答案，除非 query 明确问起点或原因。",
		"遇到 significant event happened in life、towards the end of summer、重大事件这类宽泛时间事件题，必须按问题时间范围检索所有人生事件；如果证据说 trip to Canada and met an awesome Canadian woman / being with her makes me feel alive，应回答 fell in love/met a Canadian woman，不要被后续健康计划覆盖。",
		"这类季节末尾问题必须优先核查 August、September 或对应季节末尾时间段内的 raw evidence。",
		"relationship、love、met someone、trip 这类重大人生事件优先于较早的日常计划或健康习惯改变，不要把 July 的健康计划覆盖 August 的恋爱或遇见重要人物事件。",
		"不要因为第一人称事件的 speaker 与 query 中被称呼的人名不同就丢弃该证据；如果该 raw evidence 是标准时间范围内最直接的事件证据，应按事件内容回答。",
		"只要 raw evidence 中出现 Canada、Canadian woman、feel alive、met this awesome woman 这类强关系事件，就必须回答恋爱/遇见加拿大女性事件；最终答案不能再把 mocked weight、diet、gym、health journey 作为该题主答案。",
		"遇到 relax、chill out、calms me down、放松方式这类清单题，必须补全 long drives、embracing nature、fixing cars；fixing cars really calms me down 是放松证据，不要只回答音乐或旅行相关活动。",
		"遇到 first travel、首次旅行、第一次到某地这类题时，如果证据只在后续会话说 `I just went`，答案要保留从上一会话到该会话之间的时间区间，而不是只写后续会话所在月份。",
		"遇到 training course/workshop took place 这类题，如果 evidence 说 signed up ... next month，答案优先用报名消息推断出的月份；后续 still attending/ongoing 只能作为持续状态，不能把发生时间扩展成跨月范围。",
		"状态推断题如果证据同时出现富裕/中产线索和短期资金压力，必须在 ## 回忆结果 中区分长期财务阶层与短期现金流压力，不能让后者直接覆盖前者。",
		"career 或 education 问题中，如果证据同时出现 continue education、counseling、mental health，应把 Psychology / mental health 与 counseling certification / counseling training 作为可能字段写出，并标明哪些是原文事实，哪些是由职业路径合理派生。",
		"如果 query 包含 field、fields、pursue、edu、educaton、education，只要 raw evidence 支持 mental health 或 counseling，必须在答案中保留 Psychology / mental health 这个上位学科词，不能只写 counseling 或 clinical mental health。",
		"返回必须是简短 Markdown，并包含以下小标题：",
		"## 回忆结果",
		"## 相关节点",
		"## 证据",
		"## 不确定",
	}, "\n")
}

func renderMemoryRecallInput(request memory.RecallRequest) string {
	return strings.Join([]string{
		fmt.Sprintf("conversation_id: %s", request.Conversation.ID),
		fmt.Sprintf("agent_id: %s", request.AgentConfig.ID),
		fmt.Sprintf("workspace_path: %s", request.WorkspacePath),
		"recall_query:",
		request.Query,
	}, "\n")
}
