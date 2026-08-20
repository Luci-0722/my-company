package domain

import (
	"strings"
	"testing"
)

func TestAgentUserVisibleKeepsExecutiveAssistantOutOfTeamEntrances(t *testing.T) {
	if AgentUserVisible(AgentConfig{ID: "005", BuiltIn: true, BuiltInKey: "005", Enabled: true}) {
		t.Fatal("历史配置缺少 userVisible 时，董事长助理仍不应出现在普通团队入口")
	}
	if AgentUserVisible(AgentConfig{ID: "005", BuiltIn: true, Enabled: true}) {
		t.Fatal("历史配置缺少 builtInKey 时，内置董事长助理仍不应出现在普通团队入口")
	}
	if !AgentUserVisible(AgentConfig{ID: "007", Enabled: true}) {
		t.Fatal("普通自定义岗位缺少 userVisible 时应默认可见")
	}
}

func TestAgentRecruitableByTeamLeaderExcludesSystemRoles(t *testing.T) {
	tests := []struct {
		name  string
		agent AgentConfig
		want  bool
	}{
		{name: "负责人", agent: AgentConfig{ID: "001", Enabled: true}, want: false},
		{name: "改名后的负责人", agent: AgentConfig{ID: "custom-leader", BuiltInKey: "001", Enabled: true}, want: false},
		{name: "董事长助理", agent: AgentConfig{ID: "005", Enabled: true}, want: false},
		{name: "普通岗位", agent: AgentConfig{ID: "004", Enabled: true}, want: true},
		{name: "自定义岗位", agent: AgentConfig{ID: "custom-expert", Enabled: true}, want: true},
		{name: "停用岗位", agent: AgentConfig{ID: "004", Enabled: false}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := AgentRecruitableByTeamLeader(test.agent); got != test.want {
				t.Fatalf("AgentRecruitableByTeamLeader() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestAssistantPersonalityDescriptionKeepsGeneratedProfile(t *testing.T) {
	description := AssistantPersonalityDescription(AssistantPersonality{
		Summary:       "冷静可靠。",
		Traits:        []string{"细致", " 克制 "},
		SpeakingStyle: "先说结论。",
		WorkStyle:     "整理风险。",
		Quirks:        []string{"给事项编号"},
		Boundaries:    []string{"不替董事长决策"},
	})
	for _, want := range []string{
		"冷静可靠。",
		"性格特质：细致、克制",
		"说话方式：先说结论。",
		"工作方式：整理风险。",
		"个人习惯：给事项编号",
		"行为边界：不替董事长决策",
	} {
		if !strings.Contains(description, want) {
			t.Fatalf("性格描述缺少 %q:\n%s", want, description)
		}
	}
}
