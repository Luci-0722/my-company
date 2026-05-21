package catalog

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SkillOption 是前端技能选择器需要的精简视图。
type SkillOption struct {
	// Name 是技能的稳定标识，优先来自 SKILL.md frontmatter。
	Name string `json:"name"`
	// Label 是界面展示名称，当前与 Name 保持一致。
	Label string `json:"label"`
	// Description 是技能用途说明。
	Description string `json:"description"`
	// Source 标识技能来源：project、user 或 builtin。
	Source string `json:"source"`
	// SourceLabel 是技能来源的中文展示名。
	SourceLabel string `json:"sourceLabel"`
	// UserInvocable 表示用户是否可以显式调用该技能。
	UserInvocable bool `json:"userInvocable"`
	// DisableModelInvocation 表示模型是否禁止自行调用该技能。
	DisableModelInvocation bool `json:"disableModelInvocation"`
}

// DiscoverSkills 扫描工作区、用户目录和内置目录中的技能定义。
func DiscoverSkills(workspacePath string) ([]SkillOption, error) {
	workspace, err := resolveWorkspace(workspacePath)
	if err != nil {
		return nil, err
	}

	var skills []SkillOption
	seen := map[string]bool{}
	for _, source := range skillSources(workspace) {
		items, err := scanSkillDir(source.dir, source.kind)
		if err != nil {
			continue
		}
		for _, item := range items {
			key := source.kind + ":" + item.Name
			if seen[key] {
				continue
			}
			seen[key] = true
			skills = append(skills, item)
		}
	}
	return skills, nil
}

type catalogSource struct {
	kind string
	dir  string
}

func skillSources(workspace string) []catalogSource {
	var sources []catalogSource
	for _, dir := range projectConfigDirs(workspace, "skills") {
		sources = append(sources, catalogSource{kind: "project", dir: dir})
	}
	if home, err := os.UserHomeDir(); err == nil {
		sources = append(sources, catalogSource{kind: "user", dir: filepath.Join(home, ".nocode", "skills")})
	}
	for _, dir := range builtinDirs("bundled_skills") {
		sources = append(sources, catalogSource{kind: "builtin", dir: dir})
	}
	return sources
}

func scanSkillDir(skillsDir string, source string) ([]SkillOption, error) {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	var skills []SkillOption
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillDir := filepath.Join(skillsDir, entry.Name())
		skillPath := filepath.Join(skillDir, "SKILL.md")
		raw, err := os.ReadFile(skillPath)
		if err != nil {
			continue
		}
		fm, _ := parseFrontmatter(string(raw))
		name := fm.get("name")
		if name == "" {
			name = entry.Name()
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		skills = append(skills, SkillOption{
			Name:                   name,
			Label:                  name,
			Description:            fm.get("description", "when_to_use", "when-to-use"),
			Source:                 source,
			SourceLabel:            sourceLabel(source),
			UserInvocable:          fm.getBool(true, "user-invocable", "user_invocable", "userInvocable"),
			DisableModelInvocation: fm.getBool(false, "disable-model-invocation", "disable_model_invocation", "disableModelInvocation"),
		})
	}
	return skills, nil
}
