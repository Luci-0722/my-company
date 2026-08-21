package domain

import "strings"

// ApplyPluginCapabilities 把员工当前有效的插件能力合并进工具箱。
func ApplyPluginCapabilities(toolbox AgentToolboxConfig, settings PluginSettings, positionID string, employeeID string) AgentToolboxConfig {
	result := AgentToolboxConfig{
		ToolGroups:    append([]string(nil), toolbox.ToolGroups...),
		Tools:         append([]string(nil), toolbox.Tools...),
		DisabledTools: append([]string(nil), toolbox.DisabledTools...),
		Skills:        append([]string(nil), toolbox.Skills...),
		MCPServers:    append([]string(nil), toolbox.MCPServers...),
	}
	for _, installation := range settings.Installations {
		if !installation.Enabled || !pluginGranted(settings.Grants, installation.ID, positionID, employeeID) {
			continue
		}
		result.ToolGroups = appendUniqueStrings(result.ToolGroups, installation.ToolGroups...)
		result.Tools = appendUniqueStrings(result.Tools, installation.Tools...)
		result.Tools = appendUniqueStrings(result.Tools, installation.MCPToolNames...)
		result.Skills = appendUniqueStrings(result.Skills, installation.Skills...)
		result.MCPServers = appendUniqueStrings(result.MCPServers, installation.MCPServers...)
	}
	return result
}

func pluginGranted(grants []PluginGrant, pluginID string, positionID string, employeeID string) bool {
	pluginID = strings.TrimSpace(pluginID)
	positionID = strings.TrimSpace(positionID)
	employeeID = strings.TrimSpace(employeeID)
	var positionGrant *bool
	for _, grant := range grants {
		if strings.TrimSpace(grant.PluginID) != pluginID {
			continue
		}
		subjectID := strings.TrimSpace(grant.SubjectID)
		switch strings.TrimSpace(grant.SubjectType) {
		case PluginSubjectEmployee:
			if subjectID == employeeID && employeeID != "" {
				return grant.Enabled
			}
		case PluginSubjectPosition:
			if subjectID == positionID && positionID != "" {
				value := grant.Enabled
				positionGrant = &value
			}
		}
	}
	return positionGrant != nil && *positionGrant
}

func appendUniqueStrings(base []string, values ...string) []string {
	seen := make(map[string]bool, len(base)+len(values))
	for _, value := range base {
		value = strings.TrimSpace(value)
		if value != "" {
			seen[value] = true
		}
	}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		base = append(base, value)
	}
	return base
}
