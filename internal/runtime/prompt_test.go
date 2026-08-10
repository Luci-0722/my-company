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
		"需要团队成员和董事长都看到时，必须用 send_message 发到群聊",
		"如果董事长在群聊发消息，而你必须用普通输出私下回复董事长",
		"在群聊里再发一条简短提醒",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("系统提示词缺少消息渠道规则 %q:\n%s", want, prompt)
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
		"Agent 只能提交待验收",
		"需要同事立即注意时使用 send_message",
	} {
		if !strings.Contains(with, want) {
			t.Fatalf("看板协议缺少 %q:\n%s", want, with)
		}
	}
}
