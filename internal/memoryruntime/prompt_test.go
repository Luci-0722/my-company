package memoryruntime

import (
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/memory"
)

func TestMarkdownMemoryAgentPromptAllowsMemoryGraphToGrowNaturally(t *testing.T) {
	prompt := markdownMemoryAgentPrompt()
	for _, want := range []string{
		"目录可以按记忆自然生长",
		"不要因为预设目录强行写入无关模板页",
		"优先更新最相关的已有页面；没有合适页面时再新建",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Agent prompt 缺少自然生长约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryAgentPromptAvoidsDirectoryAndPhantomTemplateReads(t *testing.T) {
	prompt := markdownMemoryAgentPrompt()
	for _, want := range []string{
		"read 只能读取具体 .md 文件，不能读取 memory/facts、memory/skills 这类目录",
		"初始 facts/ 和 skills/ 可能为空；不要尝试读取不存在的预设模板页",
		"新建页面不需要先 read 这个尚不存在的目标文件",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Agent prompt 缺少目录读取约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryAgentPromptHasShortInputQuickPath(t *testing.T) {
	prompt := markdownMemoryAgentPrompt()
	for _, want := range []string{
		"短上下文 quick path",
		"当输入只有 1-3 条消息",
		"最多读取 memory/index.md 和 memory/current.md",
		"最多新建或修改 1 个事实、主题或技能页面",
		"quick path 不能降低页面结构要求",
		"技能页面仍必须写 `类型：skill` 和 `## 操作规则`",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Agent prompt 缺少短上下文 quick path 约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryAgentPromptRequiresBatchOrganizationForLongInput(t *testing.T) {
	prompt := markdownMemoryAgentPrompt()
	for _, want := range []string{
		"长上下文 batch path",
		"不要按每条 raw message 或每个 session 单独新建页面",
		"先归并主题，再批量 write/edit 少数高价值页面",
		"优先在同一次工具调用中完成同一页面的完整内容",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Agent prompt 缺少长上下文批量整理约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryAgentPromptSeparatesExplicitlyUnrelatedCategories(t *testing.T) {
	prompt := markdownMemoryAgentPrompt()
	for _, want := range []string{
		"如果输入明确说明两条记忆互相无关或不能混淆",
		"必须拆到不同事实页或不同语义小节",
		"不要把无关类别的 raw 证据写进回答类别的证据块",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Agent prompt 缺少跨类别隔离约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryAgentPromptKeepsCurrentMindSynced(t *testing.T) {
	prompt := markdownMemoryAgentPrompt()
	for _, want := range []string{
		"当输入直接产生新的 active fact 或 active skill 后，必须同步更新 memory/current.md",
		"把最新事实的短摘要放进 `## 已确定` 或 `## 回忆线索`",
		"current.md 不必展开完整证据",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Agent prompt 缺少 current 同步约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryAgentPromptRequiresRawRefsOnActivePages(t *testing.T) {
	prompt := markdownMemoryAgentPrompt()
	for _, want := range []string{
		"active fact 或 active skill 的页面正文必须直接包含对应 raw 证据链接",
		"不能只把 raw 证据写在 memory/current.md、index、topic 或最终返回摘要里",
		"用户或人物对 ideal、preference、status、goal、constraint 的直接短句",
		"后续实际方案、临时状态或执行细节不能覆盖这些原始偏好和状态线索",
		"人物对资源差异、家庭拥有很多、别人缺少资源、自己需要帮助他人的比较性陈述",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Agent prompt 缺少 active 页面 raw 证据约束 %q:\n%s", want, prompt)
		}
	}
}

func TestRenderMemoryAgentInputIncludesMessageCount(t *testing.T) {
	got := renderMemoryAgentInput(memory.OrganizeRequest{
		Conversation: domain.Conversation{ID: "conv-test"},
		AgentConfig:  domain.AgentConfig{ID: "agent-test"},
		Run:          domain.Run{ID: "run-test"},
		Messages: []domain.Message{
			{ID: "msg-a", Role: domain.RoleUser, Content: textContent("alpha")},
			{ID: "msg-empty", Role: domain.RoleUser, Content: textContent("   ")},
			{ID: "msg-b", Role: domain.RoleAssistant, Content: textContent("beta")},
		},
	})
	if !strings.Contains(got, "message_count: 2") {
		t.Fatalf("memory agent input missing non-empty message_count:\n%s", got)
	}
}

func TestMarkdownMemoryRecallPromptRequiresRawWikiEvidence(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"## 证据 必须逐条列出 `[[raw:<message_id原文>]]`",
		"不能只写 message_id 普通文本",
		"如果无法核验证据，必须写入 ## 不确定",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Recall prompt 缺少证据输出约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptPreservesOriginalTerms(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"如果 query 或 raw evidence 使用英文人名、日期、术语或职业方向",
		"最终答案必须保留原始英文关键词",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Recall prompt 缺少原文术语保留约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptRequiresMultiEvidenceSynthesis(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"遇到 multi-hop、likely、would、career、education、fields、plan 这类需要推断的问题",
		"不能只复述最直接的一条证据",
		"必须合并所有已找到的正向证据",
		"把显式事实和合理派生字段都写入 ## 回忆结果",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Recall prompt 缺少多证据推断约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptMapsCareerEducationFields(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"career 或 education 问题中，如果证据同时出现 continue education、counseling、mental health",
		"应把 Psychology / mental health",
		"counseling certification / counseling training",
		"标明哪些是原文事实，哪些是由职业路径合理派生",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Recall prompt 缺少职业教育字段映射约束 %q:\n%s", want, prompt)
		}
	}
}

func TestMarkdownMemoryRecallPromptHandlesEducationFieldMisspellings(t *testing.T) {
	prompt := markdownMemoryRecallPrompt()
	for _, want := range []string{
		"field、fields、pursue、edu、educaton、education",
		"只要 raw evidence 支持 mental health 或 counseling",
		"必须在答案中保留 Psychology / mental health",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("Memory Recall prompt 缺少教育字段拼写和上位学科约束 %q:\n%s", want, prompt)
		}
	}
}
