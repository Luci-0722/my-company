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
	// 插件工具只能通过插件授权获得。先统一禁用已安装插件声明的工具，
	// 防止员工旧配置、手工配置或通配工具组绕过插件授权。
	for _, installation := range settings.Installations {
		result.DisabledTools = appendUniqueStrings(result.DisabledTools, installation.MCPToolNames...)
	}
	for _, installation := range settings.Installations {
		if !installation.Enabled || !pluginGranted(settings.Grants, installation.ID, positionID, employeeID) {
			continue
		}
		result.DisabledTools = removeStrings(result.DisabledTools, installation.MCPToolNames...)
		result.Tools = appendUniqueStrings(result.Tools, installation.MCPToolNames...)
		result.Skills = appendUniqueStrings(result.Skills, installation.Skills...)
		result.MCPServers = appendUniqueStrings(result.MCPServers, installation.MCPServers...)
	}
	return result
}

func removeStrings(base []string, values ...string) []string {
	removed := make(map[string]bool, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			removed[value] = true
		}
	}
	result := make([]string, 0, len(base))
	for _, value := range base {
		if !removed[strings.TrimSpace(value)] {
			result = append(result, value)
		}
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
