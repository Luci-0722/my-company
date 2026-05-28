package resources

import (
	"strings"

	"nocode_go/internal/domain"
)

// DefaultAgentConfigs 返回系统首次初始化时创建的平级 Agent 配置。
func DefaultAgentConfigs() []domain.AgentConfig {
	definitions, _ := scanEmbeddedAgentDir(embeddedBundledAgents, "bundled_agents", "builtin")
	definitionByID := make(map[string]AgentDefinition, len(definitions))
	for _, definition := range definitions {
		definitionByID[definition.ID] = definition
	}
	return []domain.AgentConfig{
		defaultDefinitionAgent("main", "Main", "Main", "style-01", definitionByID),
		defaultDefinitionAgent("explorer", "Explorer", "Explore", "style-02", definitionByID),
		defaultDefinitionAgent("plan", "Plan", "Plan", "style-03", definitionByID),
		defaultDefinitionAgent("general-purpose", "general-purpose", "general-purpose", "style-04", definitionByID),
		defaultDefinitionAgent("verification", "verification", "verification", "style-05", definitionByID),
		defaultDefinitionAgent("executive_assistant", "董事长助理", "executive_assistant", "assistant-01", definitionByID),
	}
}

// BuiltInAgentConfigs 返回由项目内置 Markdown 维护的 Agent 配置。
func BuiltInAgentConfigs() []domain.AgentConfig {
	return DefaultAgentConfigs()
}

func defaultDefinitionAgent(id string, name string, definitionID string, appearance string, definitions map[string]AgentDefinition) domain.AgentConfig {
	definition := definitions[definitionID]
	return domain.AgentConfig{
		ID:           id,
		Name:         name,
		Description:  definition.Description,
		BuiltIn:      true,
		BuiltInKey:   id,
		Enabled:      true,
		SystemPrompt: strings.TrimSpace(definition.Prompt),
		PromptSources: []domain.PromptSource{
			{Path: "AGENTS.md", Enabled: true},
		},
		Toolbox: domain.AgentToolboxConfig{
			Tools:      cloneStringList(definition.Tools),
			Skills:     cloneStringList(definition.Skills),
			MCPServers: cloneStringList(definition.MCPServers),
		},
		Appearance: appearance,
	}
}

func cloneStringList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	cloned := make([]string, len(values))
	copy(cloned, values)
	return cloned
}
