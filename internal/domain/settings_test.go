package domain

import "testing"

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
