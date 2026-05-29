package runtime

import (
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestBuildAgentSystemPromptIncludesOwnerIdentity(t *testing.T) {
	prompt := buildAgentSystemPrompt(domain.Conversation{}, domain.AgentConfig{
		SystemPrompt: "你是执行 Agent。",
	}, domain.OwnerProfile{
		Name:        "路总",
		Title:       "董事长",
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
}

func TestRenderOwnerIdentitySkipsEmptyConfig(t *testing.T) {
	if got := renderOwnerIdentity(domain.OwnerProfile{}); got != "" {
		t.Fatalf("空用户身份不应该生成提示词段落: %q", got)
	}
}
