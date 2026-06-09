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
