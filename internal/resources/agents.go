package resources

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/toolcatalog"
)

// embeddedBundledAgents 确保发布版二进制不依赖外部 bundled_agents 目录。
//
//go:embed bundled_agents/*.md
var embeddedBundledAgents embed.FS

// AgentDefinition 是运行时可使用的完整 agent 定义。
type AgentDefinition struct {
	// ID 是岗位编号。
	ID string `json:"id"`
	// Name 是岗位名称。
	Name string `json:"name"`
	// Description 是使用场景说明。
	Description string `json:"description"`
	// WhenNotToUse 是不适合使用该 agent 的场景说明。
	WhenNotToUse string `json:"whenNotToUse,omitempty"`
	// Tools 是该 agent 默认启用的工具名。
	Tools []string `json:"tools,omitempty"`
	// ToolGroups 是该 agent 默认启用的工具组。
	ToolGroups []string `json:"toolGroups,omitempty"`
	// DisabledTools 是从工具组中排除的工具。
	DisabledTools []string `json:"disabledTools,omitempty"`
	// Skills 是该 agent 默认启用的技能名。
	Skills []string `json:"skills,omitempty"`
	// DisabledMCPServers 是该岗位默认关闭的公司级 MCP 服务名。
	DisabledMCPServers []string `json:"disabledMcpServers,omitempty"`
	// Prompt 是 markdown 正文中的系统提示。
	Prompt string `json:"prompt"`
	// Source 标识来源：builtin、user 或 project。
	Source string `json:"source"`
	// UserVisible 控制岗位是否出现在普通团队的用户入口。
	UserVisible bool `json:"userVisible"`
}

// DiscoverAgentDefinitions 扫描内置、用户级和项目级 agent 定义。
func DiscoverAgentDefinitions(workspacePath string) ([]AgentDefinition, error) {
	workspace, err := resolveWorkspace(workspacePath)
	if err != nil {
		return nil, err
	}

	var agents []AgentDefinition
	seen := map[string]bool{}

	for _, source := range agentSources(workspace) {
		items, err := scanAgentDir(source.dir, source.kind)
		if err != nil {
			continue
		}
		for _, item := range items {
			if seen[item.ID] {
				continue
			}
			seen[item.ID] = true
			agents = append(agents, item)
		}
	}
	items, err := scanEmbeddedAgentDir(embeddedBundledAgents, "bundled_agents", "builtin")
	if err == nil {
		for _, item := range items {
			if seen[item.ID] {
				continue
			}
			seen[item.ID] = true
			agents = append(agents, item)
		}
	}
	return agents, nil
}

// BuiltInAgentConfigs 返回由 bundled_agents 资源定义的内置岗位配置。
func BuiltInAgentConfigs() []domain.AgentConfig {
	definitions, _ := scanEmbeddedAgentDir(embeddedBundledAgents, "bundled_agents", "builtin")
	configs := make([]domain.AgentConfig, 0, len(definitions))
	for _, definition := range definitions {
		configs = append(configs, agentConfigFromDefinition(definition))
	}
	sort.Slice(configs, func(i, j int) bool {
		return configs[i].ID < configs[j].ID
	})
	return configs
}

func agentConfigFromDefinition(definition AgentDefinition) domain.AgentConfig {
	return domain.AgentConfig{
		ID:           definition.ID,
		Name:         definition.Name,
		Description:  definition.Description,
		BuiltIn:      definition.Source == "builtin",
		BuiltInKey:   definition.ID,
		Enabled:      true,
		UserVisible:  boolPtr(definition.UserVisible),
		SystemPrompt: strings.TrimSpace(definition.Prompt),
		PromptSources: []domain.PromptSource{
			{Path: "AGENTS.md", Enabled: true},
		},
		Toolbox: domain.AgentToolboxConfig{
			ToolGroups:         cloneStringList(definition.ToolGroups),
			Tools:              expandDefinitionTools(definition),
			DisabledTools:      cloneStringList(definition.DisabledTools),
			Skills:             cloneStringList(definition.Skills),
			DisabledMCPServers: cloneStringList(definition.DisabledMCPServers),
		},
	}
}

func expandDefinitionTools(definition AgentDefinition) []string {
	return toolcatalog.ExpandTools(toolcatalog.Toolbox{
		ToolGroups:    definition.ToolGroups,
		Tools:         definition.Tools,
		DisabledTools: definition.DisabledTools,
	})
}

func cloneStringList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	cloned := make([]string, len(values))
	copy(cloned, values)
	return cloned
}

// FindAgentDefinition 查找指定 agent 类型。
func FindAgentDefinition(workspacePath string, id string) (AgentDefinition, bool) {
	definitions, err := DiscoverAgentDefinitions(workspacePath)
	if err != nil {
		return AgentDefinition{}, false
	}
	id = strings.TrimSpace(id)
	for _, definition := range definitions {
		if definition.ID == id {
			return definition, true
		}
	}
	for _, definition := range definitions {
		if strings.EqualFold(definition.ID, id) {
			return definition, true
		}
	}
	return AgentDefinition{}, false
}

func agentSources(workspace string) []resourceSource {
	var sources []resourceSource
	for _, dir := range projectConfigDirs(workspace, "agents") {
		sources = append(sources, resourceSource{kind: "project", dir: dir})
	}
	if home, err := os.UserHomeDir(); err == nil {
		sources = append(sources, resourceSource{kind: "user", dir: filepath.Join(home, ".nocode", "agents")})
	}
	for _, dir := range builtinDirs("bundled_agents") {
		sources = append(sources, resourceSource{kind: "builtin", dir: dir})
	}
	return sources
}

func scanAgentDir(agentsDir string, source string) ([]AgentDefinition, error) {
	var paths []string
	if err := filepath.WalkDir(agentsDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		paths = append(paths, path)
		return nil
	}); err != nil {
		return nil, err
	}
	sort.Strings(paths)

	var agents []AgentDefinition
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		fm, body := parseFrontmatter(string(raw))
		id := strings.TrimSpace(fm.get("id"))
		if id == "" {
			id = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		name := strings.TrimSpace(fm.get("name", "title"))
		if name == "" {
			name = id
		}
		description := fm.get("description", "when_to_use", "when-to-use")
		if strings.TrimSpace(body) == "" || strings.TrimSpace(description) == "" {
			continue
		}
		tools := fm.getList("tools")
		toolGroups := fm.getList("toolGroups", "tool_groups", "tool-groups")
		disabledTools := fm.getList("disabledTools", "disabled_tools", "disabled-tools")
		agents = append(agents, AgentDefinition{
			ID:                 id,
			Name:               name,
			Description:        description,
			WhenNotToUse:       fm.get("when_not_to_use", "when-not-to-use", "whenNotToUse"),
			Tools:              tools,
			ToolGroups:         toolGroups,
			DisabledTools:      disabledTools,
			Skills:             fm.getList("skills"),
			DisabledMCPServers: fm.getList("disabledMcpServers", "disabled_mcp_servers", "disabled-mcp-servers"),
			Prompt:             body,
			Source:             source,
			UserVisible:        fm.getBool(true, "userVisible", "user_visible"),
		})
	}
	return agents, nil
}

func scanEmbeddedAgentDir(files fs.FS, agentsDir string, source string) ([]AgentDefinition, error) {
	var paths []string
	if err := fs.WalkDir(files, agentsDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		paths = append(paths, path)
		return nil
	}); err != nil {
		return nil, err
	}
	sort.Strings(paths)

	var agents []AgentDefinition
	for _, path := range paths {
		raw, err := fs.ReadFile(files, path)
		if err != nil {
			continue
		}
		fm, body := parseFrontmatter(string(raw))
		id := strings.TrimSpace(fm.get("id"))
		if id == "" {
			id = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		name := strings.TrimSpace(fm.get("name", "title"))
		if name == "" {
			name = id
		}
		description := fm.get("description", "when_to_use", "when-to-use")
		if strings.TrimSpace(body) == "" || strings.TrimSpace(description) == "" {
			continue
		}
		tools := fm.getList("tools")
		toolGroups := fm.getList("toolGroups", "tool_groups", "tool-groups")
		disabledTools := fm.getList("disabledTools", "disabled_tools", "disabled-tools")
		agents = append(agents, AgentDefinition{
			ID:                 id,
			Name:               name,
			Description:        description,
			WhenNotToUse:       fm.get("when_not_to_use", "when-not-to-use", "whenNotToUse"),
			Tools:              tools,
			ToolGroups:         toolGroups,
			DisabledTools:      disabledTools,
			Skills:             fm.getList("skills"),
			DisabledMCPServers: fm.getList("disabledMcpServers", "disabled_mcp_servers", "disabled-mcp-servers"),
			Prompt:             body,
			Source:             source,
			UserVisible:        fm.getBool(true, "userVisible", "user_visible"),
		})
	}
	return agents, nil
}
