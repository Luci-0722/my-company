package runtime

import (
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestBuildAgentSystemPromptIncludesOwnerIdentity(t *testing.T) {
	prompt := buildAgentSystemPrompt(domain.Conversation{}, domain.AgentConfig{
		SystemPrompt: "你是执行 Agent。",
	}, domain.CompanySettings{
		Name: "星河软件",
		Owner: domain.OwnerProfile{
			Name:        "路总",
			Title:       "董事长",
			Description: "最终决策者。",
		},
	})

	for _, want := range []string{
		"# 用户身份",
		"- 称呼：路总",
		"- 身份：董事长",
		"- 说明：最终决策者。",
		"不要把用户误认为团队里的某个 Agent",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("系统提示词缺少用户身份内容 %q:\n%s", want, prompt)
		}
	}
}

func TestBuildAgentSystemPromptIncludesCompanyHierarchy(t *testing.T) {
	prompt := buildAgentSystemPrompt(domain.Conversation{}, domain.AgentConfig{
		SystemPrompt: "你是执行 Agent。",
	}, domain.CompanySettings{})

	for _, want := range []string{
		"# 公司层级",
		"董事长是公司的最高决策者",
		"team leader 是团队领导",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("系统提示词缺少公司层级内容 %q:\n%s", want, prompt)
		}
	}
}

func TestBuildAgentSystemPromptIncludesMessageChannelRules(t *testing.T) {
	prompt := buildAgentSystemPrompt(domain.Conversation{}, domain.AgentConfig{
		SystemPrompt: "你是执行 Agent。",
	}, domain.CompanySettings{})

	for _, want := range []string{
		"普通输出就是你和董事长的私聊",
		"需要某名员工看到、处理或回复时，必须用 send_message 私聊",
		"群聊默认不是员工的进度汇报渠道",
		"日常进度、任务状态、认领、提交、验收、完成通知和普通阶段结果",
		"群消息没有点名你、没有要求你回复，也不属于你的岗位职责",
		"不要再到群里发送“已私聊回复”之类的提醒",
		"任务认领、分派、状态、交付和验收只走看板",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("系统提示词缺少消息渠道规则 %q:\n%s", want, prompt)
		}
	}

	for _, unwanted := range []string{
		"需要团队成员和董事长都看到时，必须用 send_message 发到群聊",
		"在群聊里再发一条简短提醒",
	} {
		if strings.Contains(prompt, unwanted) {
			t.Fatalf("系统提示词仍包含过度鼓励群聊的规则 %q:\n%s", unwanted, prompt)
		}
	}
}

func TestBuildAgentSystemPromptIncludesCompanyIdentity(t *testing.T) {
	prompt := buildAgentSystemPrompt(domain.Conversation{}, domain.AgentConfig{
		SystemPrompt: "你是执行 Agent。",
	}, domain.CompanySettings{Name: "星河软件"})

	for _, want := range []string{
		"# 公司身份",
		"- 公司名称：星河软件",
		"理解业务上下文时，必须使用这个公司名称",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("系统提示词缺少公司身份内容 %q:\n%s", want, prompt)
		}
	}
}

func TestBuildAgentSystemPromptIncludesWorkspaceFileReferenceRulesOnce(t *testing.T) {
	prompt := buildAgentSystemPrompt(domain.Conversation{WorkspacePath: "/workspace/project"}, domain.AgentConfig{
		ID:           "001",
		SystemPrompt: "你是开发员工。",
	}, domain.CompanySettings{})

	for _, want := range []string{
		"不得猜测或虚构行号",
		"[issueToken（src/auth/token.ts:671）](nocode-file:src/auth/token.ts#L671)",
		"路径含空格时使用 URL 编码",
		"无法确认准确行号时，只写普通相对路径",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("系统提示词缺少代码引用规则 %q:\n%s", want, prompt)
		}
	}
	if strings.Count(prompt, "nocode-file:src/auth/token.ts#L671") != 1 {
		t.Fatalf("代码引用规则应只注入一次:\n%s", prompt)
	}
}

func TestRenderOwnerIdentitySkipsEmptyConfig(t *testing.T) {
	if got := renderOwnerIdentity(domain.OwnerProfile{}); got != "" {
		t.Fatalf("空用户身份不应该生成提示词段落: %q", got)
	}
}

func TestTeamBoardProtocolIsCapabilityConditional(t *testing.T) {
	without := buildAgentSystemPrompt(domain.Conversation{}, domain.AgentConfig{SystemPrompt: "执行", Toolbox: domain.AgentToolboxConfig{Tools: []string{"read"}}}, domain.CompanySettings{})
	if strings.Contains(without, "看板是任务状态唯一事实源") {
		t.Fatalf("无看板工具时不应注入协议: %s", without)
	}
	with := buildAgentSystemPrompt(domain.Conversation{}, domain.AgentConfig{SystemPrompt: "执行", Toolbox: domain.AgentToolboxConfig{ToolGroups: []string{"team_board_work"}}}, domain.CompanySettings{})
	for _, want := range []string{
		"看板是任务状态唯一事实源，消息不是任务状态",
		"先真实调用看板工具",
		"team_task_dependencies_update 调整依赖",
		"系统会通知当前负责人",
		"Agent 只能提交待验收",
		"需要同事立即注意时使用 send_message",
	} {
		if !strings.Contains(with, want) {
			t.Fatalf("看板协议缺少 %q:\n%s", want, with)
		}
	}
}
