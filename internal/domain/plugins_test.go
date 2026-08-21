package domain

import "testing"

func TestApplyPluginCapabilitiesAppliesEnabledPluginsCompanyWide(t *testing.T) {
	settings := PluginSettings{
		Installations: []PluginInstallation{{
			ID: "fixture-plugin", Enabled: true,
			Skills: []string{"fixture-plugin:workflow"}, MCPServers: []string{"fixture-plugin__service"},
			MCPToolNames: []string{"fixture-plugin__service__status"},
		}},
	}

	effective := ApplyPluginCapabilities(AgentToolboxConfig{
		ToolGroups: []string{"all"},
		Tools:      []string{"fixture-plugin__service__status"},
	}, settings)
	assertPluginString(t, effective.Skills, "fixture-plugin:workflow")
	assertPluginString(t, effective.Tools, "fixture-plugin__service__status")
	assertPluginString(t, effective.MCPServers, "fixture-plugin__service")
	assertPluginStringAbsent(t, effective.DisabledTools, "fixture-plugin__service__status")

	settings.Installations[0].Enabled = false
	disabled := ApplyPluginCapabilities(AgentToolboxConfig{}, settings)
	assertPluginString(t, disabled.DisabledTools, "fixture-plugin__service__status")
	assertPluginStringAbsent(t, disabled.Skills, "fixture-plugin:workflow")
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
