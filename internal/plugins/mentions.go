package plugins

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/resources"
)

// MentionSkill 是插件候选菜单需要的 Skill 摘要。
type MentionSkill struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// MentionPlugin 是插件候选菜单需要的已安装插件摘要。
type MentionPlugin struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Source      string         `json:"source"`
	Skills      []MentionSkill `json:"skills"`
}

// MentionCatalog 返回当前已安装并启用、可供输入框显式选择的插件。
func (s *Service) MentionCatalog(ctx context.Context) ([]MentionPlugin, error) {
	settings, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]MentionPlugin, 0, len(settings.Installations))
	for _, installation := range settings.Installations {
		if !installation.Enabled {
			continue
		}
		result = append(result, MentionPlugin{
			ID: installation.ID, Name: installation.Name, Description: installation.Description,
			Source: installation.Source, Skills: s.mentionSkills(installation),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result, nil
}

// ValidateMentions 校验客户端提交的结构化引用，并以安装快照中的可信名称规范化。
func (s *Service) ValidateMentions(ctx context.Context, mentions []domain.PluginMention) ([]domain.PluginMention, error) {
	if len(mentions) == 0 {
		return nil, nil
	}
	settings, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	installations := make(map[string]domain.PluginInstallation, len(settings.Installations))
	for _, installation := range settings.Installations {
		if installation.Enabled {
			installations[installation.ID] = installation
		}
	}
	result := make([]domain.PluginMention, 0, len(mentions))
	seen := make(map[string]bool, len(mentions))
	for _, mention := range mentions {
		pluginID := strings.TrimSpace(mention.PluginID)
		installation, ok := installations[pluginID]
		if !ok {
			return nil, fmt.Errorf("所选插件已被卸载或停用，请重新选择")
		}
		normalized := domain.PluginMention{
			Kind: mention.Kind, PluginID: pluginID, PluginName: installation.Name,
		}
		key := string(mention.Kind) + "\x00" + pluginID
		switch mention.Kind {
		case domain.PluginMentionPlugin:
			if strings.TrimSpace(mention.SkillName) != "" {
				return nil, fmt.Errorf("插件引用格式不正确，请重新选择")
			}
		case domain.PluginMentionSkill:
			skillName := strings.TrimSpace(mention.SkillName)
			allowed := false
			for _, skill := range s.mentionSkills(installation) {
				if skill.Name == skillName {
					allowed = true
					break
				}
			}
			if !allowed {
				return nil, fmt.Errorf("所选插件 Skill 已不可用，请重新选择")
			}
			normalized.SkillName = skillName
			key += "\x00" + skillName
		default:
			return nil, fmt.Errorf("插件引用格式不正确，请重新选择")
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, normalized)
	}
	return result, nil
}

func (s *Service) mentionSkills(installation domain.PluginInstallation) []MentionSkill {
	declared := make(map[string]bool, len(installation.Skills))
	for _, name := range installation.Skills {
		declared[strings.TrimSpace(name)] = true
	}
	entries := resources.DiscoverPluginSkillEntries(
		filepath.Join(s.installedRoot, installation.ID), installation.ID,
	)
	result := make([]MentionSkill, 0, len(entries))
	for _, entry := range entries {
		if !declared[entry.Name] || !entry.UserInvocable || entry.DisableModelInvocation {
			continue
		}
		label := strings.TrimPrefix(entry.Name, installation.ID+":")
		result = append(result, MentionSkill{Name: entry.Name, Label: label, Description: entry.Description})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
