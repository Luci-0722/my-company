package domain

import "testing"

func TestApplyPluginCapabilitiesUsesEmployeeOverride(t *testing.T) {
	settings := PluginSettings{
		Installations: []PluginInstallation{{
			ID: "developer-tools", Enabled: true, ToolGroups: []string{"workspace_read"},
			Skills: []string{"developer-tools:code-change"}, MCPServers: []string{"developer-tools__git"},
			MCPToolNames: []string{"developer-tools__git__status"},
		}},
		Grants: []PluginGrant{{PluginID: "developer-tools", SubjectType: PluginSubjectPosition, SubjectID: "engineer", Enabled: true}},
	}

	inherited := ApplyPluginCapabilities(AgentToolboxConfig{}, settings, "engineer", "E001")
	assertPluginString(t, inherited.ToolGroups, "workspace_read")
	assertPluginString(t, inherited.Skills, "developer-tools:code-change")
	assertPluginString(t, inherited.Tools, "developer-tools__git__status")

	settings.Grants = append(settings.Grants, PluginGrant{PluginID: "developer-tools", SubjectType: PluginSubjectEmployee, SubjectID: "E001", Enabled: false})
	disabled := ApplyPluginCapabilities(AgentToolboxConfig{}, settings, "engineer", "E001")
	if len(disabled.ToolGroups)+len(disabled.Skills)+len(disabled.Tools) != 0 {
		t.Fatalf("员工关闭授权后仍获得插件能力: %#v", disabled)
	}

	settings.Grants[1].Enabled = true
	direct := ApplyPluginCapabilities(AgentToolboxConfig{}, settings, "other", "E001")
	assertPluginString(t, direct.Skills, "developer-tools:code-change")
}

func assertPluginString(t *testing.T, values []string, expected string) {
	t.Helper()
	for _, value := range values {
		if value == expected {
			return
		}
	}
	t.Fatalf("%q 不在 %#v 中", expected, values)
}
