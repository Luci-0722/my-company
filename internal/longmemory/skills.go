package longmemory

import (
	"context"
	"path/filepath"
	"strings"

	"nocode_go/internal/extensions"
	"nocode_go/internal/resources"
)

// ContributeSkills 把当前 generation 中可访问的记忆 Skill 加入 run 快照。
// Skill 仍然需要 Agent toolbox 显式允许，不会因为来自长期记忆而获得额外工具权限。
func (m *Manager) ContributeSkills(ctx context.Context, request extensions.SkillRequest) ([]resources.SkillEntry, error) {
	if !request.Settings.Company.LongMemory.Enabled {
		return nil, nil
	}
	skills, err := m.activeMemorySkills(ctx)
	if err != nil {
		if errorsIsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	var result []resources.SkillEntry
	for _, skill := range skills {
		if !memorySkillAccessible(skill, request.Conversation.WorkspacePath) {
			continue
		}
		entry, err := resources.LoadSkillEntry(skill.Directory, "memory")
		if err != nil {
			return nil, err
		}
		entry.Name = "memory:" + skill.Name
		entry.UserInvocable = skill.UserInvocable
		entry.DisableModelInvocation = skill.DisableModelInvocation
		result = append(result, entry)
	}
	return result, nil
}

func (m *Manager) activeMemorySkills(ctx context.Context) ([]MemorySkill, error) {
	generation, err := m.store.ActiveGeneration(ctx)
	if err != nil {
		return nil, err
	}
	rollouts, err := m.store.ListAllRollouts(ctx)
	if err != nil {
		return nil, err
	}
	root := filepath.Join(m.workspace.Root(), "generations", safeName(generation), "skills")
	return validateMemorySkills(root, knownRollouts(rollouts))
}

func memorySkillAccessible(skill MemorySkill, workspacePath string) bool {
	return skill.Scope == ScopeBossPreference || (skill.Scope == ScopeProject && strings.TrimSpace(skill.WorkspacePath) == strings.TrimSpace(workspacePath))
}

var _ extensions.SkillContributor = (*Manager)(nil)
