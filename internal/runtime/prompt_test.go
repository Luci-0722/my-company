package runtime

import (
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestBuildAgentSystemPromptIncludesUserIdentity(t *testing.T) {
	prompt := buildAgentSystemPrompt(domain.Conversation{
		Team: domain.ConversationTeam{
			UserIdentity: domain.UserIdentitySettings{
				Name:        "旧团队身份",
				Role:        "产品负责人",
				Description: "旧说明。",
			},
		},
	}, domain.AgentConfig{
		SystemPrompt: "你是执行 Agent。",
	}, domain.UserIdentitySettings{
		Name:        "路总",
		Role:        "董事长",
		Description: "最终决策者。",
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
	if strings.Contains(prompt, "旧团队身份") || strings.Contains(prompt, "产品负责人") || strings.Contains(prompt, "旧说明") {
		t.Fatalf("系统提示词不应该使用团队旧身份:\n%s", prompt)
	}
}

func TestRenderUserIdentitySkipsEmptyConfig(t *testing.T) {
	if got := renderUserIdentity(domain.UserIdentitySettings{}); got != "" {
		t.Fatalf("空用户身份不应该生成提示词段落: %q", got)
	}
}
