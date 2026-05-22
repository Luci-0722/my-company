package resources

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// embeddedBundledAgents 确保发布版二进制不依赖外部 bundled_agents 目录。
//
//go:embed bundled_agents/*.md
var embeddedBundledAgents embed.FS

// AgentOption 是前端 agent 类型选择器使用的定义。
type AgentOption struct {
	// ID 是创建会话时提交的 agent_type。
	ID string `json:"id"`
	// Label 是界面展示名称。
	Label string `json:"label"`
	// Description 是该 Agent 的使用场景说明。
	Description string `json:"description"`
	// Source 标识来源：builtin、user 或 project。
	Source string `json:"source,omitempty"`
	// SourceLabel 是来源的中文展示名。
	SourceLabel string `json:"sourceLabel,omitempty"`
}

// AgentDefinition 是运行时可使用的完整 agent 定义。
type AgentDefinition struct {
	// ID 是 agent 类型名。
	ID string `json:"id"`
	// Description 是使用场景说明。
	Description string `json:"description"`
	// WhenNotToUse 是不适合使用该 agent 的场景说明。
	WhenNotToUse string `json:"whenNotToUse,omitempty"`
	// AllowedTools 是该 agent 显式允许使用的工具名；为空表示未限制允许列表。
	AllowedTools []string `json:"allowedTools,omitempty"`
	// DisallowedTools 是该 agent 显式禁止使用的工具名。
	DisallowedTools []string `json:"disallowedTools,omitempty"`
	// Prompt 是 markdown 正文中的系统提示。
	Prompt string `json:"prompt"`
	// Source 标识来源：builtin、user 或 project。
	Source string `json:"source"`
}

// DiscoverAgentOptions 扫描内置、用户级和项目级 agent 定义。
func DiscoverAgentOptions(workspacePath string) ([]AgentOption, error) {
	definitions, err := DiscoverAgentDefinitions(workspacePath)
	if err != nil {
		return nil, err
	}
	agents := []AgentOption{{
		ID:          "main",
		Label:       "主 Agent",
		Description: "默认编码 Agent，支持规划、工具调用和多轮任务执行。",
		Source:      "builtin",
		SourceLabel: sourceLabel("builtin"),
	}}
	seen := map[string]bool{"main": true}
	for _, definition := range definitions {
		if seen[definition.ID] {
			continue
		}
		seen[definition.ID] = true
		agents = append(agents, definition.Option())
	}
	return agents, nil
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
		id := strings.TrimSpace(fm.get("name"))
		if id == "" {
			id = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		description := fm.get("description", "when_to_use", "when-to-use")
		if strings.TrimSpace(body) == "" || strings.TrimSpace(description) == "" {
			continue
		}
		agents = append(agents, AgentDefinition{
			ID:              id,
			Description:     description,
			WhenNotToUse:    fm.get("when_not_to_use", "when-not-to-use", "whenNotToUse"),
			AllowedTools:    fm.getList("tools", "allowed_tools", "allowed-tools", "allowedTools"),
			DisallowedTools: fm.getList("disallowedTools", "disallowed_tools", "disallowed-tools"),
			Prompt:          body,
			Source:          source,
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
		id := strings.TrimSpace(fm.get("name"))
		if id == "" {
			id = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		description := fm.get("description", "when_to_use", "when-to-use")
		if strings.TrimSpace(body) == "" || strings.TrimSpace(description) == "" {
			continue
		}
		agents = append(agents, AgentDefinition{
			ID:              id,
			Description:     description,
			WhenNotToUse:    fm.get("when_not_to_use", "when-not-to-use", "whenNotToUse"),
			AllowedTools:    fm.getList("tools", "allowed_tools", "allowed-tools", "allowedTools"),
			DisallowedTools: fm.getList("disallowedTools", "disallowed_tools", "disallowed-tools"),
			Prompt:          body,
			Source:          source,
		})
	}
	return agents, nil
}

// Option 返回旧前端需要的 agent 精简视图。
func (definition AgentDefinition) Option() AgentOption {
	return AgentOption{
		ID:          definition.ID,
		Label:       definition.ID,
		Description: definition.Description,
		Source:      definition.Source,
		SourceLabel: sourceLabel(definition.Source),
	}
}
