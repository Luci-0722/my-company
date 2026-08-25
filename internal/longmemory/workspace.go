package longmemory

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Workspace 管理长期记忆 Markdown、staging 和按代次发布目录。
// runtime 只通过 memory.db 的 active_generation 读取完整一代，根目录文件只是便于人工查看的镜像。
type Workspace struct {
	root string
}

// NewWorkspace 创建长期记忆文件工作区。
func NewWorkspace(root string) (*Workspace, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("长期记忆目录不能为空")
	}
	for _, directory := range []string{root, filepath.Join(root, "staging"), filepath.Join(root, "generations"), filepath.Join(root, "rollout_summaries")} {
		if err := os.MkdirAll(directory, 0755); err != nil {
			return nil, err
		}
	}
	return &Workspace{root: root}, nil
}

// Root 返回长期记忆根目录。
func (w *Workspace) Root() string { return w.root }

// StageGeneration 在 staging 中生成一代完整文件，然后以目录 rename 发布为不可变 generation。
func (w *Workspace) StageGeneration(generationID string, rollouts []Rollout, items []MemoryItem, summary string) (string, error) {
	if w == nil {
		return "", fmt.Errorf("长期记忆工作区未初始化")
	}
	generationID = safeName(generationID)
	if generationID == "" {
		return "", fmt.Errorf("generation ID 不能为空")
	}
	stagePath := filepath.Join(w.root, "staging", generationID)
	if err := os.Mkdir(stagePath, 0755); err != nil {
		return "", err
	}
	failed := true
	defer func() {
		if failed {
			_ = os.RemoveAll(stagePath)
		}
	}()
	rolloutDirectory := filepath.Join(stagePath, "rollout_summaries")
	if err := os.MkdirAll(rolloutDirectory, 0755); err != nil {
		return "", err
	}
	files := map[string]string{
		"MEMORY.md":         renderMemory(items),
		"memory_summary.md": normalizeMemorySummary(summary, items),
		"raw_memories.md":   renderRawMemories(rollouts),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(stagePath, name), []byte(content), 0644); err != nil {
			return "", err
		}
	}
	for _, rollout := range rollouts {
		name := rolloutSummaryFileName(rollout)
		if err := os.WriteFile(filepath.Join(rolloutDirectory, name), []byte(renderRolloutSummary(rollout)), 0644); err != nil {
			return "", err
		}
	}
	generationPath := filepath.Join(w.root, "generations", generationID)
	if err := os.Rename(stagePath, generationPath); err != nil {
		return "", err
	}
	failed = false
	return generationPath, nil
}

// MaterializeGeneration 把当前生效代次镜像到根目录，方便用户和诊断工具查看。
// runtime 不依赖这些镜像，因此多个文件之间不需要承担状态源职责。
func (w *Workspace) MaterializeGeneration(generationID string) error {
	generationPath := filepath.Join(w.root, "generations", safeName(generationID))
	for _, name := range []string{"MEMORY.md", "memory_summary.md", "raw_memories.md"} {
		data, err := os.ReadFile(filepath.Join(generationPath, name))
		if err != nil {
			return err
		}
		if err := atomicWriteFile(filepath.Join(w.root, name), data, 0644); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(filepath.Join(generationPath, "rollout_summaries"))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(generationPath, "rollout_summaries", entry.Name()))
		if err != nil {
			return err
		}
		if err := atomicWriteFile(filepath.Join(w.root, "rollout_summaries", entry.Name()), data, 0644); err != nil {
			return err
		}
	}
	return nil
}

// ReadActiveFile 根据 memory.db 生效代次读取正式文件，避免看到半发布状态。
func (w *Workspace) ReadActiveFile(ctx context.Context, store *Store, name string) (string, error) {
	switch name {
	case "MEMORY.md", "memory_summary.md", "raw_memories.md":
	default:
		return "", fmt.Errorf("不允许读取长期记忆文件 %q", name)
	}
	generationID, err := store.ActiveGeneration(ctx)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(w.root, "generations", safeName(generationID), name))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func renderMemory(items []MemoryItem) string {
	items = append([]MemoryItem(nil), items...)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Scope != items[j].Scope {
			return items[i].Scope < items[j].Scope
		}
		if items[i].WorkspacePath != items[j].WorkspacePath {
			return items[i].WorkspacePath < items[j].WorkspacePath
		}
		return items[i].ID < items[j].ID
	})
	var builder strings.Builder
	builder.WriteString("# Long-term Memory\n\n")
	builder.WriteString("此文件由长期记忆 Phase 2 自动整理。原始聊天仍保存在 nocode state.db。\n")
	currentScope := Scope("")
	currentWorkspace := ""
	for _, item := range items {
		if item.Scope != currentScope {
			currentScope = item.Scope
			currentWorkspace = ""
			switch item.Scope {
			case ScopeBossPreference:
				builder.WriteString("\n## Boss Preferences\n\n")
			case ScopeProject:
				builder.WriteString("\n## Projects\n")
			}
		}
		if item.Scope == ScopeProject && item.WorkspacePath != currentWorkspace {
			currentWorkspace = item.WorkspacePath
			builder.WriteString("\n### " + item.WorkspacePath + "\n\n")
		}
		builder.WriteString("- " + strings.TrimSpace(item.Content) + "\n")
		builder.WriteString("  <!-- memory_item_id: " + item.ID + "; source_rollout_ids: " + strings.Join(uniqueStrings(item.SourceRolloutIDs), ","))
		if superseded := uniqueStrings(item.SupersededRolloutIDs); len(superseded) > 0 {
			builder.WriteString("; superseded_rollout_ids: " + strings.Join(superseded, ","))
		}
		builder.WriteString(" -->\n")
	}
	if len(items) == 0 {
		builder.WriteString("\n当前还没有已整理的长期记忆。\n")
	}
	return builder.String()
}

func normalizeMemorySummary(summary string, items []MemoryItem) string {
	summary = strings.TrimSpace(summary)
	if summary == "" {
		var lines []string
		for _, item := range items {
			content := strings.TrimSpace(item.Content)
			if len([]rune(content)) > 120 {
				content = string([]rune(content)[:120]) + "…"
			}
			lines = append(lines, "- "+content)
		}
		summary = strings.Join(lines, "\n")
	}
	var sources strings.Builder
	if len(items) > 0 {
		sources.WriteString("\n## Source Index\n\n")
		for _, item := range items {
			sources.WriteString("<!-- memory_item_id: " + item.ID + "; source_rollout_ids: " + strings.Join(uniqueStrings(item.SourceRolloutIDs), ",") + " -->\n")
		}
	}
	return "v1\n\n# Memory Navigation\n\n" + summary + "\n" + sources.String()
}

func renderRawMemories(rollouts []Rollout) string {
	var builder strings.Builder
	builder.WriteString("# Raw Memories\n\n")
	builder.WriteString("这里保存 Phase 1 的详细提炼结果，不是原始聊天记录。\n")
	for _, rollout := range rollouts {
		builder.WriteString("\n## " + rollout.RolloutSlug + "\n\n")
		builder.WriteString("- rollout_id: " + rollout.ID + "\n")
		builder.WriteString("- workspace: " + rollout.WorkspacePath + "\n")
		builder.WriteString("- messages: " + rollout.FromMessageID + " ... " + rollout.ThroughMessageID + "\n\n")
		builder.WriteString(strings.TrimSpace(rollout.RawMemory) + "\n")
	}
	return builder.String()
}

func renderRolloutSummary(rollout Rollout) string {
	return fmt.Sprintf("# %s\n\n- rollout_id: %s\n- conversation_id: %s\n- agent_id: %s\n- workspace: %s\n- messages: %s ... %s\n\n%s\n",
		rollout.RolloutSlug, rollout.ID, rollout.ConversationID, rollout.AgentID, rollout.WorkspacePath,
		rollout.FromMessageID, rollout.ThroughMessageID, strings.TrimSpace(rollout.RolloutSummary))
}

func rolloutSummaryFileName(rollout Rollout) string {
	date := rollout.CreatedAt.UTC().Format("2006-01-02T15-04-05")
	id := safeName(rollout.ID)
	if len(id) > 16 {
		id = id[len(id)-16:]
	}
	return date + "-" + safeName(rollout.RolloutSlug) + "-" + id + ".md"
}

func safeName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	lastDash := false
	for _, current := range value {
		valid := current >= 'a' && current <= 'z' || current >= '0' && current <= '9'
		if valid {
			builder.WriteRune(current)
			lastDash = false
			continue
		}
		if !lastDash && builder.Len() > 0 {
			builder.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(builder.String(), "-")
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".memory-*.tmp")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryName, path)
}
