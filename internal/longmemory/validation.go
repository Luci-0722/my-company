package longmemory

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	maxMemoryArtifactBytes = 2 * 1024 * 1024
	maxMemorySkillBytes    = 1024 * 1024
	maxMemorySkillFile     = 256 * 1024
)

type MemorySkill struct {
	Name                   string
	Description            string
	Scope                  Scope
	WorkspacePath          string
	SourceRolloutIDs       []string
	UserInvocable          bool
	DisableModelInvocation bool
	Directory              string
}

type memorySkillWarning struct {
	Name   string
	Reason string
}

// validatePhase2Workspace 对齐 Codex 的 Phase 2 硬校验：清除并拒绝符号链接，
// 确认 MEMORY.md 是普通文件，并要求 memory_summary.md 第一行严格为 v1。
func validatePhase2Workspace(stagePath string) error {
	removed, err := removeMemorySymlinks(stagePath)
	if err != nil {
		return err
	}
	if removed > 0 {
		return fmt.Errorf("长期记忆工作区移除了 %d 个符号链接", removed)
	}
	memoryPath := filepath.Join(stagePath, "MEMORY.md")
	memoryInfo, err := os.Stat(memoryPath)
	if err != nil {
		return fmt.Errorf("读取长期记忆文件失败: %w", err)
	}
	if !memoryInfo.Mode().IsRegular() {
		return fmt.Errorf("长期记忆文件不是普通文件: %s", memoryPath)
	}
	summaryPath := filepath.Join(stagePath, "memory_summary.md")
	summary, err := os.ReadFile(summaryPath)
	if err != nil {
		return fmt.Errorf("读取长期记忆摘要失败: %w", err)
	}
	firstLine := strings.SplitN(string(summary), "\n", 2)[0]
	firstLine = strings.TrimSuffix(firstLine, "\r")
	if firstLine != "v1" {
		return fmt.Errorf("memory_summary.md 第一行必须是 v1")
	}
	return nil
}

func removeMemorySymlinks(root string) (int, error) {
	removed := 0
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink == 0 {
			return nil
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		removed++
		return nil
	})
	return removed, err
}

// isolateInvalidMemorySkills 逐个校验可选 Skill。无效 Skill 从 staging 中移除并返回警告，
// 不阻断核心记忆发布；只有无法完成隔离时才返回错误。
func isolateInvalidMemorySkills(root string, known map[string]Rollout) ([]MemorySkill, []memorySkillWarning, error) {
	return loadMemorySkills(root, known, true)
}

func validateMemorySkills(root string, known map[string]Rollout) ([]MemorySkill, []memorySkillWarning, error) {
	return loadMemorySkills(root, known, false)
}

func loadMemorySkills(root string, known map[string]Rollout, isolateInvalid bool) ([]MemorySkill, []memorySkillWarning, error) {
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var result []MemorySkill
	var warnings []memorySkillWarning
	for _, entry := range entries {
		directory := filepath.Join(root, entry.Name())
		skill, skillErr := validateMemorySkill(directory, entry, known)
		if skillErr == nil {
			result = append(result, skill)
			continue
		}
		warnings = append(warnings, memorySkillWarning{Name: entry.Name(), Reason: skillErr.Error()})
		if isolateInvalid {
			if err := os.RemoveAll(directory); err != nil {
				return nil, warnings, fmt.Errorf("隔离无效记忆 Skill %s 失败: %w", entry.Name(), err)
			}
		}
	}
	return result, warnings, nil
}

func validateMemorySkill(directory string, entry os.DirEntry, known map[string]Rollout) (MemorySkill, error) {
	if !entry.IsDir() || safeName(entry.Name()) != entry.Name() {
		return MemorySkill{}, fmt.Errorf("记忆 Skill 目录名无效: %s", entry.Name())
	}
	total := int64(0)
	hasScripts := false
	err := filepath.WalkDir(directory, func(path string, child os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if child.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("记忆 Skill 不允许符号链接: %s", path)
		}
		if child.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(relative), "/")
		if len(parts) > 1 {
			switch parts[0] {
			case "references", "templates", "examples", "scripts":
			default:
				return fmt.Errorf("记忆 Skill 包含未知目录: %s", relative)
			}
		}
		info, err := child.Info()
		if err != nil {
			return err
		}
		if info.Size() > maxMemorySkillFile {
			return fmt.Errorf("记忆 Skill 文件过大: %s", relative)
		}
		total += info.Size()
		if total > maxMemorySkillBytes {
			return fmt.Errorf("记忆 Skill 目录超过大小限制: %s", entry.Name())
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.IndexByte(string(data), 0) >= 0 {
			return fmt.Errorf("记忆 Skill 不允许二进制文件: %s", relative)
		}
		if len(parts) > 1 && parts[0] == "scripts" {
			hasScripts = true
			switch strings.ToLower(filepath.Ext(relative)) {
			case ".py", ".sh", ".js":
			default:
				return fmt.Errorf("记忆 Skill 脚本类型不允许: %s", relative)
			}
		}
		return nil
	})
	if err != nil {
		return MemorySkill{}, err
	}
	skillContent, err := readBoundedTextFile(filepath.Join(directory, "SKILL.md"), maxMemorySkillFile)
	if err != nil {
		return MemorySkill{}, fmt.Errorf("记忆 Skill %s 缺少有效 SKILL.md: %w", entry.Name(), err)
	}
	frontmatter, err := parseMemorySkillFrontmatter(skillContent)
	if err != nil {
		return MemorySkill{}, fmt.Errorf("记忆 Skill %s frontmatter 无效: %w", entry.Name(), err)
	}
	skill := MemorySkill{
		Name: entry.Name(), Description: strings.TrimSpace(frontmatter.Description),
		Scope: Scope(strings.TrimSpace(frontmatter.Scope)), WorkspacePath: strings.TrimSpace(frontmatter.WorkspacePath),
		SourceRolloutIDs: uniqueStrings(frontmatter.SourceRolloutIDs), UserInvocable: true,
		DisableModelInvocation: frontmatter.DisableModelInvocation, Directory: directory,
	}
	if frontmatter.UserInvocable != nil {
		skill.UserInvocable = *frontmatter.UserInvocable
	}
	if safeName(frontmatter.Name) == "" || safeName(frontmatter.Name) != entry.Name() {
		return MemorySkill{}, fmt.Errorf("记忆 Skill %s 的 name 必须与目录一致", entry.Name())
	}
	if skill.Description == "" {
		return MemorySkill{}, fmt.Errorf("记忆 Skill %s 缺少 description", skill.Name)
	}
	if skill.Scope != ScopeProject && skill.Scope != ScopeBossPreference {
		return MemorySkill{}, fmt.Errorf("记忆 Skill %s scope 无效", skill.Name)
	}
	if len(skill.SourceRolloutIDs) == 0 {
		return MemorySkill{}, fmt.Errorf("记忆 Skill %s 缺少来源 rollout", skill.Name)
	}
	for _, rolloutID := range skill.SourceRolloutIDs {
		rollout, ok := known[rolloutID]
		if !ok {
			return MemorySkill{}, fmt.Errorf("记忆 Skill %s 引用了未知 rollout %s", skill.Name, rolloutID)
		}
		if skill.Scope == ScopeProject && strings.TrimSpace(rollout.WorkspacePath) != skill.WorkspacePath {
			return MemorySkill{}, fmt.Errorf("记忆 Skill %s 引用了其他项目来源", skill.Name)
		}
		if skill.Scope == ScopeBossPreference && !rollout.HasDirectHuman {
			return MemorySkill{}, fmt.Errorf("跨项目记忆 Skill %s 缺少真人来源", skill.Name)
		}
	}
	if skill.Scope == ScopeProject && skill.WorkspacePath == "" {
		return MemorySkill{}, fmt.Errorf("项目记忆 Skill %s 缺少 workspace", skill.Name)
	}
	if hasScripts && !skill.DisableModelInvocation {
		return MemorySkill{}, fmt.Errorf("包含脚本的记忆 Skill %s 必须禁止模型自动调用", skill.Name)
	}
	return skill, nil
}

type memorySkillFrontmatter struct {
	Name                   string   `yaml:"name"`
	Description            string   `yaml:"description"`
	Scope                  string   `yaml:"memory-scope"`
	WorkspacePath          string   `yaml:"memory-workspace"`
	SourceRolloutIDs       []string `yaml:"memory-source-rollout-ids"`
	UserInvocable          *bool    `yaml:"user-invocable"`
	DisableModelInvocation bool     `yaml:"disable-model-invocation"`
}

func parseMemorySkillFrontmatter(content string) (memorySkillFrontmatter, error) {
	lines := strings.Split(content, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return memorySkillFrontmatter{}, fmt.Errorf("缺少 YAML frontmatter")
	}
	end := -1
	for index := 1; index < len(lines); index++ {
		if strings.TrimSpace(lines[index]) == "---" {
			end = index
			break
		}
	}
	if end < 0 {
		return memorySkillFrontmatter{}, fmt.Errorf("YAML frontmatter 未闭合")
	}
	var result memorySkillFrontmatter
	if err := yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &result); err != nil {
		return memorySkillFrontmatter{}, err
	}
	return result, nil
}

func readBoundedTextFile(path string, limit int64) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return "", fmt.Errorf("长期记忆文件无效或过大: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if strings.IndexByte(string(data), 0) >= 0 {
		return "", fmt.Errorf("长期记忆文件不是文本: %s", path)
	}
	return string(data), nil
}
