package domain

import "testing"

func TestApplyPluginCapabilitiesUsesEmployeeOverride(t *testing.T) {
	settings := PluginSettings{
		Installations: []PluginInstallation{{
			ID: "fixture-plugin", Enabled: true,
			Skills: []string{"fixture-plugin:workflow"}, MCPServers: []string{"fixture-plugin__service"},
			MCPToolNames: []string{"fixture-plugin__service__status"},
		}},
		Grants: []PluginGrant{{PluginID: "fixture-plugin", SubjectType: PluginSubjectPosition, SubjectID: "engineer", Enabled: true}},
	}

	inherited := ApplyPluginCapabilities(AgentToolboxConfig{
		ToolGroups: []string{"all"},
		Tools:      []string{"fixture-plugin__service__status"},
	}, settings, "engineer", "E001")
	assertPluginString(t, inherited.Skills, "fixture-plugin:workflow")
	assertPluginString(t, inherited.Tools, "fixture-plugin__service__status")
	assertPluginStringAbsent(t, inherited.DisabledTools, "fixture-plugin__service__status")

	settings.Grants = append(settings.Grants, PluginGrant{PluginID: "fixture-plugin", SubjectType: PluginSubjectEmployee, SubjectID: "E001", Enabled: false})
	disabled := ApplyPluginCapabilities(AgentToolboxConfig{}, settings, "engineer", "E001")
	assertPluginString(t, disabled.DisabledTools, "fixture-plugin__service__status")
	assertPluginStringAbsent(t, disabled.Skills, "fixture-plugin:workflow")

	settings.Grants[1].Enabled = true
	direct := ApplyPluginCapabilities(AgentToolboxConfig{}, settings, "other", "E001")
	assertPluginString(t, direct.Skills, "fixture-plugin:workflow")
}

func assertPluginStringAbsent(t *testing.T, values []string, unexpected string) {
	t.Helper()
	for _, value := range values {
		if value == unexpected {
			t.Fatalf("%q 不应出现在 %#v 中", unexpected, values)
		}
	}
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
