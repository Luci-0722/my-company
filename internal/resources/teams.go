package resources

import (
	"embed"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"nocode_go/internal/domain"
)

// embeddedBundledTeams 确保发布版二进制不依赖外部 bundled_teams 目录。
//
//go:embed bundled_teams/*.md
var embeddedBundledTeams embed.FS

// BuiltInTeamConfigs 返回由项目内置 Markdown 维护的团队配置。
func BuiltInTeamConfigs() []domain.TeamConfig {
	teams, _ := scanEmbeddedTeamDir(embeddedBundledTeams, "bundled_teams")
	return teams
}

func scanEmbeddedTeamDir(files fs.FS, teamsDir string) ([]domain.TeamConfig, error) {
	var paths []string
	if err := fs.WalkDir(files, teamsDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		paths = append(paths, path)
		return nil
	}); err != nil {
		return nil, err
	}
	sort.Strings(paths)

	var teams []domain.TeamConfig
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
		name := strings.TrimSpace(fm.get("name", "title", "displayName", "display_name"))
		if name == "" {
			name = id
		}
		description := strings.TrimSpace(fm.get("description"))
		collaborationProtocol := strings.TrimSpace(body)
		agentTypes := fm.getList("agentTypes")
		if len(agentTypes) == 0 {
			continue
		}
		defaultAgentType := strings.TrimSpace(fm.get("defaultAgentType", "default_agent_type"))
		if defaultAgentType == "" {
			defaultAgentType = agentTypes[0]
		}
		members := make([]domain.TeamAgentConfig, 0, len(agentTypes))
		seen := map[string]bool{}
		for _, agentType := range agentTypes {
			agentType = strings.TrimSpace(agentType)
			if agentType == "" || seen[agentType] {
				continue
			}
			seen[agentType] = true
			members = append(members, domain.TeamAgentConfig{Type: agentType})
		}
		if len(members) == 0 {
			continue
		}
		teams = append(teams, domain.TeamConfig{
			ID:                    id,
			Name:                  name,
			Description:           description,
			CollaborationProtocol: collaborationProtocol,
			BuiltIn:               true,
			BuiltInKey:            id,
			Enabled:               true,
			DefaultAgentType:      defaultAgentType,
			AgentTypes:            members,
		})
	}
	return teams, nil
}
