package longmemory

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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
func (w *Workspace) StageGeneration(generationID string, rollouts []Rollout, items []MemoryItem, _ string) (string, error) {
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
		"MEMORY.md":         renderMemoryArtifact(items),
		"memory_summary.md": renderSummaryArtifact(items),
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
	targetRollouts := filepath.Join(w.root, "rollout_summaries")
	if err := os.RemoveAll(targetRollouts); err != nil {
		return err
	}
	if err := os.MkdirAll(targetRollouts, 0755); err != nil {
		return err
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
		if err := atomicWriteFile(filepath.Join(targetRollouts, entry.Name()), data, 0644); err != nil {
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
	return safeName(rollout.ID) + ".md"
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
