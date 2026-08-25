package resources

import (
	"embed"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// embeddedBundledSkills 保存内置技能，确保发布版二进制不依赖外部 bundled_skills 目录。
//
//go:embed bundled_skills/* bundled_skills/*/* bundled_skills/*/*/* bundled_skills/*/*/*/*
var embeddedBundledSkills embed.FS

var pluginSkillRoot struct {
	sync.RWMutex
	path string
}

// SetPluginSkillRoot 设置已安装插件目录。目录布局为 <root>/<plugin-id>/skills/<skill>/SKILL.md。
func SetPluginSkillRoot(root string) {
	pluginSkillRoot.Lock()
	pluginSkillRoot.path = filepath.Clean(strings.TrimSpace(root))
	pluginSkillRoot.Unlock()
}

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

// SkillEntry 是运行时可加载的完整技能定义。
type SkillEntry struct {
	// Name 是技能的稳定标识。
	Name string `json:"name"`
	// Description 是技能用途说明。
	Description string `json:"description"`
	// WhenToUse 是更具体的触发建议。
	WhenToUse string `json:"whenToUse,omitempty"`
	// AllowedTools 是技能声明允许使用的工具。
	AllowedTools []string `json:"allowedTools,omitempty"`
	// UserInvocable 表示用户是否可以显式调用该技能。
	UserInvocable bool `json:"userInvocable"`
	// DisableModelInvocation 表示模型是否禁止自行调用该技能。
	DisableModelInvocation bool `json:"disableModelInvocation"`
	// MarkdownContent 是去掉 frontmatter 后的 SKILL.md 正文。
	MarkdownContent string `json:"markdownContent"`
	// SkillDir 是技能所在目录。
	SkillDir string `json:"skillDir"`
	// Source 标识技能来源：project、user 或 builtin。
	Source string `json:"source"`
}

// DiscoverSkills 扫描工作区、用户目录和内置目录中的技能定义。
func DiscoverSkills(workspacePath string) ([]SkillOption, error) {
	entries, err := DiscoverSkillEntries(workspacePath)
	if err != nil {
		return nil, err
	}
	skills := make([]SkillOption, 0, len(entries))
	for _, entry := range entries {
		if !entry.UserInvocable || entry.DisableModelInvocation {
			continue
		}
		skills = append(skills, entry.Option())
	}
	return skills, nil
}

// DiscoverSkillEntries 扫描工作区、用户目录和内置目录中的完整技能定义。
func DiscoverSkillEntries(workspacePath string) ([]SkillEntry, error) {
	workspace, err := resolveWorkspace(workspacePath)
	if err != nil {
		return nil, err
	}

	var skills []SkillEntry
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
	items, err := scanEmbeddedSkillDir(embeddedBundledSkills, "bundled_skills", "builtin")
	if err == nil {
		for _, item := range items {
			key := item.Source + ":" + item.Name
			if seen[key] {
				continue
			}
			seen[key] = true
			skills = append(skills, item)
		}
	}
	for _, item := range discoverPluginSkillEntries() {
		key := item.Source + ":" + item.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		skills = append(skills, item)
	}
	return skills, nil
}

func discoverPluginSkillEntries() []SkillEntry {
	pluginSkillRoot.RLock()
	root := pluginSkillRoot.path
	pluginSkillRoot.RUnlock()
	if root == "" || root == "." {
		return nil
	}
	plugins, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	sort.Slice(plugins, func(i, j int) bool { return plugins[i].Name() < plugins[j].Name() })
	var skills []SkillEntry
	for _, plugin := range plugins {
		if !plugin.IsDir() {
			continue
		}
		pluginID := strings.TrimSpace(plugin.Name())
		skills = append(skills, DiscoverPluginSkillEntries(filepath.Join(root, pluginID), pluginID)...)
	}
	return skills
}

// DiscoverPluginSkillEntries 读取单个插件目录里的 Skill，并补上插件命名空间。
func DiscoverPluginSkillEntries(pluginRoot string, pluginID string) []SkillEntry {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" {
		return nil
	}
	items, err := scanSkillDir(filepath.Join(pluginRoot, "skills"), "plugin:"+pluginID)
	if err != nil {
		return nil
	}
	for index := range items {
		if !strings.HasPrefix(items[index].Name, pluginID+":") {
			items[index].Name = pluginID + ":" + items[index].Name
		}
	}
	return items
}

// ToolSkills 返回模型可以通过 invoke_skill 调用的技能。
func ToolSkills(entries []SkillEntry) []SkillEntry {
	out := make([]SkillEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.UserInvocable && !entry.DisableModelInvocation {
			out = append(out, entry)
		}
	}
	return out
}

type resourceSource struct {
	kind string
	dir  string
}

func skillSources(workspace string) []resourceSource {
	var sources []resourceSource
	for _, dir := range projectConfigDirs(workspace, "skills") {
		sources = append(sources, resourceSource{kind: "project", dir: dir})
	}
	if home, err := os.UserHomeDir(); err == nil {
		sources = append(sources, resourceSource{kind: "user", dir: filepath.Join(home, ".nocode", "skills")})
	}
	for _, dir := range builtinDirs("bundled_skills") {
		sources = append(sources, resourceSource{kind: "builtin", dir: dir})
	}
	return sources
}

func scanSkillDir(skillsDir string, source string) ([]SkillEntry, error) {
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	var skills []SkillEntry
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillDir := filepath.Join(skillsDir, entry.Name())
		item, err := LoadSkillEntry(skillDir, source)
		if err != nil {
			continue
		}
		skills = append(skills, item)
	}
	return skills, nil
}

// LoadSkillEntry 从一个已经确定的 Skill 目录读取完整定义。
// 调用方负责决定该目录是否属于当前 Agent 可访问的来源。
func LoadSkillEntry(skillDir, source string) (SkillEntry, error) {
	raw, err := os.ReadFile(filepath.Join(skillDir, "SKILL.md"))
	if err != nil {
		return SkillEntry{}, err
	}
	fm, markdown := parseFrontmatter(string(raw))
	name := strings.TrimSpace(fm.get("name"))
	if name == "" {
		name = strings.TrimSpace(filepath.Base(skillDir))
	}
	if name == "" {
		return SkillEntry{}, os.ErrInvalid
	}
	return SkillEntry{
		Name:                   name,
		Description:            fm.get("description", "when_to_use", "when-to-use"),
		WhenToUse:              fm.get("when_to_use", "when-to-use"),
		AllowedTools:           fm.getList("allowed-tools", "allowed_tools", "allowedTools"),
		Source:                 source,
		UserInvocable:          fm.getBool(true, "user-invocable", "user_invocable", "userInvocable"),
		DisableModelInvocation: fm.getBool(false, "disable-model-invocation", "disable_model_invocation", "disableModelInvocation"),
		MarkdownContent:        markdown,
		SkillDir:               skillDir,
	}, nil
}

func scanEmbeddedSkillDir(files fs.FS, skillsDir string, source string) ([]SkillEntry, error) {
	entries, err := fs.ReadDir(files, skillsDir)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	var skills []SkillEntry
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillDir := path.Join(skillsDir, entry.Name())
		skillPath := path.Join(skillDir, "SKILL.md")
		raw, err := fs.ReadFile(files, skillPath)
		if err != nil {
			continue
		}
		fm, markdown := parseFrontmatter(string(raw))
		name := fm.get("name")
		if name == "" {
			name = entry.Name()
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		skills = append(skills, SkillEntry{
			Name:                   name,
			Description:            fm.get("description", "when_to_use", "when-to-use"),
			WhenToUse:              fm.get("when_to_use", "when-to-use"),
			AllowedTools:           fm.getList("allowed-tools", "allowed_tools", "allowedTools"),
			Source:                 source,
			UserInvocable:          fm.getBool(true, "user-invocable", "user_invocable", "userInvocable"),
			DisableModelInvocation: fm.getBool(false, "disable-model-invocation", "disable_model_invocation", "disableModelInvocation"),
			MarkdownContent:        markdown,
			SkillDir:               skillDir,
		})
	}
	return skills, nil
}

// Option 返回旧前端需要的精简技能视图。
func (entry SkillEntry) Option() SkillOption {
	return SkillOption{
		Name:                   entry.Name,
		Label:                  entry.Name,
		Description:            entry.Description,
		Source:                 entry.Source,
		SourceLabel:            sourceLabel(entry.Source),
		UserInvocable:          entry.UserInvocable,
		DisableModelInvocation: entry.DisableModelInvocation,
	}
}
