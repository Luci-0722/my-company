package runtime

import (
	"fmt"
	"sort"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"
)

func renderExplicitPluginMentions(state *domain.AgentState, snapshot *runSnapshot) string {
	if state == nil || snapshot == nil || state.TriggerMessageID == "" {
		return ""
	}
	var trigger *domain.Message
	for index := range state.Messages {
		if state.Messages[index].ID == state.TriggerMessageID {
			trigger = &state.Messages[index]
			break
		}
	}
	if trigger == nil || len(trigger.PluginMentions) == 0 {
		return ""
	}

	installed := make(map[string]domain.PluginInstallation)
	for _, installation := range snapshot.Settings.Plugins.Installations {
		if installation.Enabled {
			installed[installation.ID] = installation
		}
	}
	toolSet := make(map[string]bool, len(snapshot.ToolSpecs))
	for _, spec := range snapshot.ToolSpecs {
		toolSet[spec.Name] = true
	}
	entries, _ := resources.DiscoverSkillEntries(state.Conversation.WorkspacePath)
	entryByName := make(map[string]resources.SkillEntry, len(entries))
	for _, entry := range resources.ToolSkills(entries) {
		if agentAllowsNamedCapability(state.AgentConfig.Toolbox.Skills, entry.Name) {
			entryByName[entry.Name] = entry
		}
	}

	sections := make([]string, 0, len(trigger.PluginMentions)+2)
	sections = append(sections, "# 用户显式选择的插件", "以下选择只对当前任务轮次有效。请优先使用所选插件关联能力；确有必要时可以使用其他已授权能力。此选择不会增加权限，也不会绕过工具审批。")
	for _, mention := range trigger.PluginMentions {
		installation, ok := installed[mention.PluginID]
		if !ok {
			continue
		}
		switch mention.Kind {
		case domain.PluginMentionPlugin:
			sections = append(sections, renderMentionedPlugin(installation, toolSet, entryByName))
		case domain.PluginMentionSkill:
			entry, ok := entryByName[mention.SkillName]
			if !ok || entry.Source != "plugin:"+installation.ID {
				continue
			}
			sections = append(sections, fmt.Sprintf("## %s / %s\n%s", installation.Name, strings.TrimPrefix(entry.Name, installation.ID+":"), renderSkillInvocation(entry)))
		}
	}
	if len(sections) == 2 {
		return ""
	}
	return strings.Join(sections, "\n\n")
}

func renderMentionedPlugin(installation domain.PluginInstallation, availableTools map[string]bool, entries map[string]resources.SkillEntry) string {
	tools := make([]string, 0, len(installation.MCPToolNames))
	for _, name := range installation.MCPToolNames {
		if availableTools[name] {
			tools = append(tools, name)
		}
	}
	skills := make([]string, 0, len(installation.Skills))
	for _, name := range installation.Skills {
		if entry, ok := entries[name]; ok && entry.Source == "plugin:"+installation.ID {
			skills = append(skills, name)
		}
	}
	sort.Strings(tools)
	sort.Strings(skills)
	description := strings.TrimSpace(installation.Description)
	if description == "" {
		description = "未提供说明"
	}
	return fmt.Sprintf("## 插件：%s\n说明：%s\n当前可用插件工具：%s\n当前可用插件 Skill：%s", installation.Name, description, listOrNone(tools), listOrNone(skills))
}

func renderSkillInvocation(entry resources.SkillEntry) string {
	var builder strings.Builder
	builder.WriteString("[skill: ")
	builder.WriteString(entry.Name)
	builder.WriteString("]")
	if len(entry.AllowedTools) > 0 {
		builder.WriteString("\n[Allowed tools: ")
		builder.WriteString(strings.Join(entry.AllowedTools, ", "))
		builder.WriteString("]")
	}
	builder.WriteString("\n\n")
	builder.WriteString(strings.TrimSpace(entry.MarkdownContent))
	return builder.String()
}

func listOrNone(items []string) string {
	if len(items) == 0 {
		return "无"
	}
	return strings.Join(items, "、")
}
