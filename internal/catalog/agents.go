package catalog

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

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

// DiscoverAgentOptions 扫描内置、用户级和项目级 agent 定义。
func DiscoverAgentOptions(workspacePath string) ([]AgentOption, error) {
	workspace, err := resolveWorkspace(workspacePath)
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
	return agents, nil
}

func agentSources(workspace string) []catalogSource {
	var sources []catalogSource
	for _, dir := range builtinDirs("bundled_agents") {
		sources = append(sources, catalogSource{kind: "builtin", dir: dir})
	}
	if home, err := os.UserHomeDir(); err == nil {
		sources = append(sources, catalogSource{kind: "user", dir: filepath.Join(home, ".nocode", "agents")})
	}
	for _, dir := range projectConfigDirs(workspace, "agents") {
		sources = append(sources, catalogSource{kind: "project", dir: dir})
	}
	return sources
}

func scanAgentDir(agentsDir string, source string) ([]AgentOption, error) {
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

	var agents []AgentOption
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
		agents = append(agents, AgentOption{
			ID:          id,
			Label:       id,
			Description: description,
			Source:      source,
			SourceLabel: sourceLabel(source),
		})
	}
	return agents, nil
}
