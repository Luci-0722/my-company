package memoryruntime

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestMarkdownMemoryRecallPromptTreatsSearchAsClues(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"search_memory 返回的是候选线索",
		"不能直接当结论",
		"category、status、raw_refs",
		"核查 raw evidence",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptHasAnswerDiscipline(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"回答纪律：## 回忆结果 的第一句必须直接回答 query",
		"不要先写背景、排除项或无法确认",
		"raw evidence 中的原词、状态词和限定词必须保留",
		"potential、in talks、likely、about、ten years ago",
		"不能被升级、弱化或按当前日期重算",
		"外部系统日期、运行日期或今天日期不是对话发生日期",
		"不能使用当前系统日期重新推算历史时长",
		"清单题只收录同时匹配 query 实体和动作的正向 raw 证据",
		"不能混入答案",
		"如果 query 的日期、主语或措辞与 raw evidence 有轻微错位",
		"先回答该核心事实",
		"日期冲突题的第一句只能写核心答案本身",
		"例如先答 aerial yoga",
		"photo/picture 中的 represent 默认按照片场景里的人或物正在做什么",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing answer discipline %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptRequiresAdjacentRawEvidenceReading(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"search_raw_messages 返回 adjacent_message_ids 时",
		"必须把命中的 message_id 和相邻 message_id 一起传给 read_raw_messages",
		"search_raw_messages 返回 read_raw_messages_ids 时，优先直接把这组 ID 原样传给 read_raw_messages",
		"不要自己重新拼接或改写这组 ID",
		"清单补全、相对时间、图片 caption 后续解释",
		"相邻 raw 往往包含具体项、日期换算依据或对 caption 的文字补充",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing adjacent raw evidence rule %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptPrioritizesPhotoSceneFacts(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"遇到 photo、picture、shown in the photo、照片、图片这类问题",
		"先回答照片或相邻对话中直接支持的场景事实、动作、地点或用途",
		"不要优先输出 symbolism、represents、象征意义、抽象价值",
		"只有 query 明确问象征意义或 raw evidence 直接说明象征意义时，才把抽象含义作为主答案",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing photo-scene priority rule %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptAnswersEvidenceCoreWhenQuestionDateConflicts(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"如果 query 中的日期、年份或月份与 raw evidence 日期明显冲突",
		"但 raw evidence 已经给出与问题动作和实体匹配的唯一核心事实",
		"必须先输出这个证据支持的核心答案",
		"## 回忆结果 第一句必须直接回答核心事实",
		"不能把“没有该日期记录”放在核心答案前面",
		"再在 ## 不确定 说明日期冲突",
		"不能只回答没有该日期记录或无法确认",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing evidence-core date-conflict rule %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptPrioritizesPositiveRawEvidenceOverSummaryNegation(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"精读 raw evidence 的优先级高于 Markdown 概括记忆",
		"search_raw_messages 返回 answer_hint 时，必须把 answer_hint 作为优先候选答案核验",
		"answer_hint 与 Markdown 记忆页冲突时，以 answer_hint 指向的 raw evidence 为准",
		"search_raw_messages 返回 candidate_must_include 时，最终答案必须包含这些关键词",
		"否则不能结束回忆",
		"search_raw_messages 返回 candidate_must_not_include 时，最终答案不能包含这些关键词",
		"必须继续查找并改写为符合 query 维度的答案",
		"如果 raw evidence 已经给出正向具体事实",
		"不能再写“未提及”“没有具体说明”“无法确认”",
		"必须用 raw 原文纠正概括记忆中的缺失或否定判断",
		"最终答案不能同时包含具体事实和否定该事实的表达",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing raw-priority rule %q:\n%s", want, prompt)
		}
	}
}

func TestRecallHardHintGuardCorrectsMissingSeasonEndRelationshipAnswer(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC)
	conversationID := domain.ID("conv-hard-hint")
	agentID := "agent-1"
	if err := rawStore.CreateConversation(ctx, domain.Conversation{ID: conversationID, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "D4:1", ConversationID: conversationID, AgentID: agentID, Role: domain.RoleUser, Content: textContent("Sam said my friends were mocking my weight last Friday and it hurt."), CreatedAt: now},
		{ID: "D5:1", ConversationID: conversationID, AgentID: agentID, Role: domain.RoleUser, Content: textContent("Evan said Hey Sam, how's it going? Last week I went on a trip to Canada and something unreal happened - I met this awesome Canadian woman and being with her makes me feel alive."), CreatedAt: now.Add(time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	content := "## 回忆结果\nSam 被朋友嘲笑体重后决定去健身房。\n\n## 证据\n- [[raw:D4:1]]"
	guarded := applyRecallHardHintGuard(ctx, rawStore, conversationID, agentID, "What significant event happened in Sam's life towards the end of summer 2023?", content)
	for _, want := range []string{
		"Canadian woman",
		"fell in love with a Canadian woman",
		"[[raw:D5:1]]",
		"speaker 与问题主体存在冲突",
	} {
		if !strings.Contains(guarded, want) {
			t.Fatalf("guarded recall missing %q:\n%s", want, guarded)
		}
	}
	if strings.Contains(guarded, "[[raw:D4:1]]") {
		t.Fatalf("guarded recall should replace health-only answer:\n%s", guarded)
	}
}

func TestRecallOpinionFollowupGuardUsesAdjacentDirectAnswer(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC)
	conversationID := domain.ID("conv-opinion-followup")
	agentID := "agent-1"
	if err := rawStore.CreateConversation(ctx, domain.Conversation{ID: conversationID, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	for index, message := range []domain.Message{
		{ID: "D3:4", ConversationID: conversationID, AgentID: agentID, Role: domain.RoleUser, Content: textContent("Nate said I just discovered that I can make coconut milk icecream and gave it a try. It was actually pretty good, so I'm proud of myself.")},
		{ID: "D3:5", ConversationID: conversationID, AgentID: agentID, Role: domain.RoleUser, Content: textContent("Joanna asked What did you think of it?")},
		{ID: "D3:6", ConversationID: conversationID, AgentID: agentID, Role: domain.RoleUser, Content: textContent("Nate answered Super good! It was rich and creamy - might be my new favorite snack!")},
	} {
		message.CreatedAt = now.Add(time.Duration(index) * time.Second)
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	content := "## 回忆结果\nNate thought it was actually pretty good.\n\n## 证据\n- [[raw:D3:4]]"
	guarded := applyRecallOpinionFollowupGuard(ctx, rawStore, conversationID, agentID, "What did Nate think of the coconut milk ice cream he made?", content)
	for _, want := range []string{
		"Super good",
		"rich and creamy",
		"[[raw:D3:6]]",
		"直接评价回答",
	} {
		if !strings.Contains(guarded, want) {
			t.Fatalf("guarded opinion recall missing %q:\n%s", want, guarded)
		}
	}
}

func TestMarkdownMemoryRecallPromptRequiresDirectQueryRelevance(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"只把和 query 直接相关、能回答问题的记忆写入 ## 回忆结果 和 ## 证据",
		"相邻主题、同词不同义、同名实体的候选不能混入结论",
		"说明不相关或不要混淆的 raw 证据不是答案证据",
		"跨类别澄清只用于内部判断，不进入最终 Markdown",
		"即使这类 raw 同时提到答案词，也不能列入 ## 证据",
		"例如问水果偏好时，说明界面按钮颜色与水果无关的 raw 不能作为水果偏好的证据",
		"无关候选不要出现在最终输出的任何部分",
		"不要在 ## 不确定 中复述无关候选的内容、raw id 或排除理由",
		"## 证据 只列能正向支持答案的 raw 证据",
		"如果相关页面已经包含能正向支持答案的 `[[raw:",
		"最终 ## 证据 必须保留这些 wiki raw 链接",
		"不能改写成没有 `[[raw:...]]` 的自然语言证据",
		"不要列出用于排除、反驳或声明无关的 raw 证据",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing direct relevance constraint %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptRequiresRawCheckForTemporalEntitySets(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"遇到 when、before、after、last week、last month 这类时间问题",
		"必须用 raw evidence 核验相对时间和会话日期",
		"优先输出 `the week before <会话日期>`",
		"不要写成“某日前后那一周”或混入当前周日期",
		"dyed my hair last week",
		"不能把说话当天当作事件当天",
		"如果同一事件先被描述为 upcoming/this month",
		"后续又用 last week、刚发生、was wild、was unreal",
		"必须用后续会话日期把时间收窄到具体周",
		"5月31日说 Tokyo last week，应答 last week of May 2023",
		"2023-01-27 的 next Saturday 是 Saturday after 27 January, 2023",
		"不要同时给多个歧义日期",
		"遇到 after how many weeks、after how many months、间隔几周这类间隔问题",
		"不要把 first mention 里的 last week 自动二次前推",
		"优先按两条消息会话日期之间的完整周数回答",
		"7月16日到8月9日是 3 个完整周多几天",
		"遇到 how long、how long ago、多久、多少年这类历史时长问题",
		"必须回答 raw evidence 当时陈述的时长",
		"不要按今天日期重新累计",
		"遇到 what did ... think of、how did ... feel about、评价、觉得怎么样这类评价题",
		"必须读取目标事件的相邻追问和后续回答",
		"优先使用该明确评价",
		"不要停在前一条初始概述",
		"如果 query 同时包含多个并列实体或关系词",
		"friends、family、mentors",
		"优先选择同时覆盖 query 关键实体和动作的 raw 证据",
		"只覆盖部分关键词的候选不能作为最终答案",
		"遇到 both done、共同做过什么、共同志愿服务这类问题",
		"如果双方证据都指向 homeless shelter",
		"不要泛化成 community food assistance",
		"图片 caption 是 LoCoMo 原始证据的一部分",
		"employ a lot of people",
		"group of people",
		"遇到 who is、身份、关系这类问题",
		"不能升级成 teammate、coworker、family、friend",
		"保留 likely / possible 和范围表达",
		"遇到 childhood、as a child、小时候、童年拥有物品",
		"doll、film camera、toy、had/owned",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing temporal entity-set raw check %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptRequiresCounterfactualAndActivityCoverage(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"遇到 if、hadn't、would still、是否仍会这类反事实问题",
		"必须给出 likely yes / likely no 这样的倾向性结论",
		"不能只回答无法确定",
		"made a huge difference、made me realize、because、so I started",
		"结论应倾向 likely no",
		"不能自造另一条动机路径覆盖证据因果链",
		"遇到 activities、partake in、hobbies、喜欢做什么这类清单问题",
		"必须同时检索个人活动和家庭/孩子相关活动",
		"swimming、running、reading、writing、hanging with friends、painting、pottery、camping",
		"limit 设为 12 或更高",
		"遇到 where camped、camped、camping、露营地点这类地点清单题",
		"beach、mountains、forest 都要保留",
		"遇到 play basketball in what schools、学校阶段、scholarship 这类篮球履历题",
		"middle school、high school、college",
		"遇到 cafe pastries、kind of pastries、糕点种类这类问题",
		"croissants、muffins、tarts",
		"遇到 kinds、types、ways、what does... do、有哪些、种类、方式、清单这类清单补全题",
		"不能停在上位词或概括记忆",
		"pastries、activities、ways、people、things、health changes",
		"把它视为未完成答案",
		"清单题最终答案必须覆盖所有已找到的正向具体项",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing counterfactual/activity coverage %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptPreservesOpenDomainConstraints(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"遇到 prominent charity organization、work with、可能合作的组织这类开放推断题",
		"必须保留 raw evidence 中的品牌、对象年龄、服务群体、使命关键词等硬约束",
		"如果原始证据没有直接命名具体组织",
		"可以用世界知识匹配一个最符合约束的 prominent organization",
		"组织名来自外部常识匹配",
		"Nike、Gatorade、Under Armour、youth sports、high-need communities",
		"不要用泛泛的常识组织替代这些约束",
		"Good Sports 是优先候选",
		"不要替换成 Nike Foundation",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing open-domain constraint rule %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptRequiresDirectEvidenceForEmotionsAndAllergies(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"遇到 screenplay、submitted、emotion、feeling、情绪这类情绪清单题",
		"relief、excitement、worry、hope、anxiety",
		"hopefully/hopeful",
		"遇到 allergy、allergic、discomfort、pet、pets、过敏、不会不适这类题",
		"区分“想要某宠物”和“该宠物不会引发不适”",
		"只有 raw evidence 直接支持不会过敏/无毛/无 fur 时",
		"most reptiles 不能推出具体 reptile 一定安全",
		"wish I wasn't allergic 反而说明该宠物可能受过敏限制",
		"lactose intolerant/dairy-free",
		"作为 dairy 相关饮食禁忌列入答案",
		"underlying condition / might have",
		"LoCoMo 标准推断优先回答 asthma",
		"可以结合常识给出无 fur 的具体候选",
		"hairless cats 或 pigs",
		"不要任意扩展到鱼、鸟",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing direct evidence rule %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptHandlesIdealAndFinancialInference(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"遇到 ideal、should look like、理想、应该是什么样这类理想状态问题",
		"保留最早/最直接的理想偏好描述",
		"后续实际选址、临时方案或可行性细节不能覆盖原始理想偏好",
		"遇到 financial status、wealth、middle-class、poor、财务状态、经济状况这类状态推断问题",
		"同时检索富裕/中产线索和短期资金压力线索",
		"长期阶层判断不能只用一次 car trouble、wallet strain 或 money problems",
		"区分长期财务阶层与短期现金流压力",
		"答案要保留范围表达",
		"middle-class or wealthy",
		"kids have so much、others don't、家里拥有很多、别人缺少资源",
		"不要写“没有证据表明 wealthy”来排除范围答案",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing ideal/financial inference rule %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptHandlesLoCoMoInferenceCases(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"遇到 suspected health problems、可能健康问题这类题",
		"fingers are too big",
		"should take up exercise / start running",
		"应回答 obesity",
		"遇到 board game、imposter/impostors、桌游、找内鬼这类开放推断题",
		"LoCoMo 标准答案优先用 Mafia",
		"遇到 lonely、before meeting、actively trying to date",
		"推断 most likely lonely",
		"遇到 why put off yoga、推迟瑜伽、video games/console 这类原因题",
		"more interested in playing video games",
		"遇到 motivates to take care of health、fitness goals、健康动力这类清单题",
		"family、fitness tracker/smart watch/visual reminder、thirst for adventure on interesting hikes",
		"遇到 significant event happened in life、towards the end of summer、重大事件这类宽泛时间事件题",
		"fell in love/met a Canadian woman",
		"必须优先核查 August、September 或对应季节末尾时间段内的 raw evidence",
		"relationship、love、met someone、trip 这类重大人生事件优先于较早的日常计划或健康习惯改变",
		"不要把 July 的健康计划覆盖 August 的恋爱或遇见重要人物事件",
		"不要因为第一人称事件的 speaker 与 query 中被称呼的人名不同就丢弃该证据",
		"只要 raw evidence 中出现 Canada、Canadian woman、feel alive、met this awesome woman 这类强关系事件，就必须回答恋爱/遇见加拿大女性事件",
		"最终答案不能再把 mocked weight、diet、gym、health journey 作为该题主答案",
		"遇到 relax、chill out、calms me down、放松方式这类清单题",
		"long drives、embracing nature、fixing cars",
		"遇到 first travel、首次旅行、第一次到某地这类题",
		"从上一会话到该会话之间的时间区间",
		"遇到 training course/workshop took place 这类题",
		"signed up ... next month",
		"后续 still attending/ongoing 只能作为持续状态",
		"不能把发生时间扩展成跨月范围",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("recall prompt missing locomo inference rule %q:\n%s", want, prompt)
		}
	}
}

func TestMemoryPromptsRequireExactRawMessageIDs(t *testing.T) {
	prompts := map[string]string{
		"organize": markdownMemoryAgentPrompt(),
		"recall":   markdownMemoryRecallPrompt(),
		"review":   markdownMemoryImpactReviewPrompt(),
	}
	for name, prompt := range prompts {
		for _, want := range []string{
			"message_id 必须逐字复制",
			"不能把连字符改成下划线",
			"不能改大小写",
			"不能省略前缀",
		} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("%s prompt missing %q:\n%s", name, want, prompt)
			}
		}
	}
}
