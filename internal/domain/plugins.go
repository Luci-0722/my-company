package domain

import "strings"

// ApplyPluginCapabilities 把公司已启用插件的能力合并进员工工具箱。
func ApplyPluginCapabilities(toolbox AgentToolboxConfig, settings PluginSettings) AgentToolboxConfig {
	result := AgentToolboxConfig{
		ToolGroups:    append([]string(nil), toolbox.ToolGroups...),
		Tools:         append([]string(nil), toolbox.Tools...),
		DisabledTools: append([]string(nil), toolbox.DisabledTools...),
		Skills:        append([]string(nil), toolbox.Skills...),
		MCPServers:    append([]string(nil), toolbox.MCPServers...),
	}
	// 插件工具只能通过公司安装状态获得。先统一禁用已安装插件声明的工具，
	// 防止员工旧配置、手工配置或通配工具组绕过公司的停用状态。
	for _, installation := range settings.Installations {
		result.DisabledTools = appendUniqueStrings(result.DisabledTools, installation.MCPToolNames...)
	}
	for _, installation := range settings.Installations {
		if !installation.Enabled {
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
