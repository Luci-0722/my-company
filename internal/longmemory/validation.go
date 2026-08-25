package longmemory

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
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

func validatePhase2Workspace(stagePath string, rollouts []Rollout, now time.Time) ([]MemoryItem, []MemorySkill, error) {
	known := knownRollouts(rollouts)
	memoryContent, err := readBoundedTextFile(filepath.Join(stagePath, "MEMORY.md"), maxMemoryArtifactBytes)
	if err != nil {
		return nil, nil, err
	}
	items, err := parseMemoryArtifact(memoryContent, known, now)
	if err != nil {
		return nil, nil, err
	}
	if len(rollouts) > 0 && len(items) == 0 {
		return nil, nil, fmt.Errorf("Phase 2 不允许在仍有候选来源时清空 MEMORY.md")
	}
	summaryContent, err := readBoundedTextFile(filepath.Join(stagePath, "memory_summary.md"), maxMemoryArtifactBytes)
	if err != nil {
		return nil, nil, err
	}
	summaryItems, err := parseSummaryArtifact(summaryContent, known, now)
	if err != nil {
		return nil, nil, err
	}
	memoryByID := map[string]MemoryItem{}
	for _, item := range items {
		memoryByID[item.ID] = item
	}
	for _, summary := range summaryItems {
		memory, exists := memoryByID[summary.ID]
		if !exists || memory.Scope != summary.Scope || memory.WorkspacePath != summary.WorkspacePath || strings.Join(memory.SourceRolloutIDs, "\x00") != strings.Join(summary.SourceRolloutIDs, "\x00") {
			return nil, nil, fmt.Errorf("memory_summary.md 导航块 %s 与 MEMORY.md 来源不一致", summary.ID)
		}
	}
	skills, err := validateMemorySkills(filepath.Join(stagePath, "skills"), known)
	if err != nil {
		return nil, nil, err
	}
	return items, skills, nil
}

func validateMemorySkills(root string, known map[string]Rollout) ([]MemorySkill, error) {
	if err := os.MkdirAll(root, 0755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var result []MemorySkill
	for _, entry := range entries {
		if !entry.IsDir() || safeName(entry.Name()) != entry.Name() {
			return nil, fmt.Errorf("记忆 Skill 目录名无效: %s", entry.Name())
		}
		directory := filepath.Join(root, entry.Name())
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
			return nil, err
		}
		skillContent, err := readBoundedTextFile(filepath.Join(directory, "SKILL.md"), maxMemorySkillFile)
		if err != nil {
			return nil, fmt.Errorf("记忆 Skill %s 缺少有效 SKILL.md: %w", entry.Name(), err)
		}
		fields := parseSimpleFrontmatter(skillContent)
		skill := MemorySkill{
			Name: entry.Name(), Description: fields["description"],
			Scope: Scope(fields["memory-scope"]), WorkspacePath: strings.TrimSpace(fields["memory-workspace"]),
			SourceRolloutIDs:       uniqueStrings(strings.FieldsFunc(fields["memory-source-rollout-ids"], func(r rune) bool { return r == ',' || r == '，' || r == ' ' })),
			UserInvocable:          fields["user-invocable"] != "false",
			DisableModelInvocation: fields["disable-model-invocation"] == "true",
			Directory:              directory,
		}
		if frontmatterName := safeName(fields["name"]); frontmatterName == "" || frontmatterName != entry.Name() {
			return nil, fmt.Errorf("记忆 Skill %s 的 name 必须与目录一致", entry.Name())
		}
		if skill.Scope != ScopeProject && skill.Scope != ScopeBossPreference {
			return nil, fmt.Errorf("记忆 Skill %s scope 无效", skill.Name)
		}
		if len(skill.SourceRolloutIDs) == 0 {
			return nil, fmt.Errorf("记忆 Skill %s 缺少来源 rollout", skill.Name)
		}
		for _, rolloutID := range skill.SourceRolloutIDs {
			rollout, ok := known[rolloutID]
			if !ok {
				return nil, fmt.Errorf("记忆 Skill %s 引用了未知 rollout %s", skill.Name, rolloutID)
			}
			if skill.Scope == ScopeProject && strings.TrimSpace(rollout.WorkspacePath) != skill.WorkspacePath {
				return nil, fmt.Errorf("记忆 Skill %s 引用了其他项目来源", skill.Name)
			}
			if skill.Scope == ScopeBossPreference && !rollout.HasDirectHuman {
				return nil, fmt.Errorf("跨项目记忆 Skill %s 缺少真人来源", skill.Name)
			}
		}
		if skill.Scope == ScopeProject && skill.WorkspacePath == "" {
			return nil, fmt.Errorf("项目记忆 Skill %s 缺少 workspace", skill.Name)
		}
		if hasScripts && !skill.DisableModelInvocation {
			return nil, fmt.Errorf("包含脚本的记忆 Skill %s 必须禁止模型自动调用", skill.Name)
		}
		result = append(result, skill)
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

func parseSimpleFrontmatter(content string) map[string]string {
	result := map[string]string{}
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return result
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		key, value, ok := strings.Cut(line, ":")
		if ok {
			result[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return result
}
