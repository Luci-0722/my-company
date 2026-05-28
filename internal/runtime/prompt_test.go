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
				Name:        "陆总",
				Role:        "董事长",
				Description: "最终决策者。",
			},
		},
	}, domain.AgentConfig{
		SystemPrompt: "你是执行 Agent。",
	})

	for _, want := range []string{
		"# 用户身份",
		"- 称呼：陆总",
		"- 身份：董事长",
		"- 说明：最终决策者。",
		"不要把用户误认为团队里的某个 Agent",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("系统提示词缺少用户身份内容 %q:\n%s", want, prompt)
		}
	}
}

func TestRenderUserIdentitySkipsEmptyConfig(t *testing.T) {
	if got := renderUserIdentity(domain.UserIdentitySettings{}); got != "" {
		t.Fatalf("空用户身份不应该生成提示词段落: %q", got)
	}
}
