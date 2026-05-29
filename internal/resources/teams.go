package resources

import (
	"embed"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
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
		members := parseTeamAgentConfigs(agentTypes)
		if len(members) == 0 {
			continue
		}
		leaderAgentType := strings.TrimSpace(fm.get("leaderAgentType", "leader_agent_type"))
		if leaderAgentType == "" {
			leaderAgentType = members[0].Type
		}
		teams = append(teams, domain.TeamConfig{
			ID:                    id,
			Name:                  name,
			Description:           description,
			CollaborationProtocol: collaborationProtocol,
			BuiltIn:               true,
			BuiltInKey:            id,
			Enabled:               true,
			LeaderAgentType:       leaderAgentType,
			AgentTypes:            members,
		})
	}
	return teams, nil
}

// parseTeamAgentConfigs 将 getList 返回的字符串列表解析为 TeamAgentConfig 列表。
// 内置团队岗位默认自动招聘；如需关闭，可显式写 autoJoin:false。
// 支持 "plan"（纯类型名）和 "type:main;maxCount:1;autoJoin:true"（属性格式）两种写法。
func parseTeamAgentConfigs(entries []string) []domain.TeamAgentConfig {
	members := make([]domain.TeamAgentConfig, 0, len(entries))
	seen := map[string]bool{}
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		cfg := domain.TeamAgentConfig{AutoJoin: true}
		if strings.Contains(entry, ":") {
			for _, field := range strings.Split(entry, ";") {
				field = strings.TrimSpace(field)
				kv := strings.SplitN(field, ":", 2)
				if len(kv) != 2 {
					continue
				}
				key := strings.TrimSpace(kv[0])
				val := strings.TrimSpace(kv[1])
				switch key {
				case "type":
					cfg.Type = val
				case "maxCount":
					maxCount, err := strconv.Atoi(val)
					if err == nil && maxCount > 0 {
						cfg.MaxCount = maxCount
					}
				case "autoJoin":
					cfg.AutoJoin = val == "true"
				}
			}
		} else {
			cfg.Type = entry
		}
		if cfg.Type == "" || seen[cfg.Type] {
			continue
		}
		seen[cfg.Type] = true
		members = append(members, cfg)
	}
	return members
}
