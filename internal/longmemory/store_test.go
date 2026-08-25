package longmemory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreKeepsRawRolloutAndTracksMemorySources(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	rollout := Rollout{
		ID: "rollout-old", ConversationID: "conv", AgentID: "agent", WorkspacePath: "/project",
		FromMessageID: "msg-1", ThroughMessageID: "msg-2", ThroughMessageTime: now.Add(-60 * 24 * time.Hour),
		RawMemory: "详细 Phase 1 结果", RolloutSummary: "批次摘要", RolloutSlug: "memory-design",
		HasDirectHuman: true, CreatedAt: now.Add(-60 * 24 * time.Hour),
	}
	if err := store.SaveRollout(t.Context(), rollout); err != nil {
		t.Fatal(err)
	}
	item := MemoryItem{
		ID: "memory-1", Scope: ScopeProject, WorkspacePath: "/project", Content: "当前有效结论",
		SourceRolloutIDs: []string{rollout.ID}, CreatedAt: now, UpdatedAt: now,
	}
	if err := store.ReplaceMemoryItems(t.Context(), "generation-1", []MemoryItem{item}, now); err != nil {
		t.Fatal(err)
	}

	stored, err := store.Rollout(t.Context(), rollout.ID)
	if err != nil || stored.RawMemory != rollout.RawMemory {
		t.Fatalf("Phase 2 后 raw_memory 丢失: %#v, %v", stored, err)
	}
	selected, err := store.ListRollouts(t.Context(), 10, 30*24*time.Hour, now)
	if err != nil || len(selected) != 1 {
		t.Fatalf("仍被有效记忆引用的旧 rollout 必须保留在 Phase 2 输入: %#v, %v", selected, err)
	}
	items, err := store.ListMemoryItems(t.Context(), "/project", true)
	if err != nil || len(items) != 1 || len(items[0].SourceRolloutIDs) != 1 || items[0].SourceRolloutIDs[0] != rollout.ID {
		t.Fatalf("source_rollout_ids 未保存: %#v, %v", items, err)
	}
	if err := store.MarkRolloutsUsed(t.Context(), []string{rollout.ID, rollout.ID}, now); err != nil {
		t.Fatal(err)
	}
	stored, _ = store.Rollout(t.Context(), rollout.ID)
	if stored.UsageCount != 1 {
		t.Fatalf("同一回答中的重复引用只能计数一次: %d", stored.UsageCount)
	}
}

func TestWorkspaceMemoryMarkdownContainsSourceRolloutIDs(t *testing.T) {
	workspace, err := NewWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	rollout := Rollout{ID: "rollout-a", RolloutSlug: "long-memory", RawMemory: "详细结果", RolloutSummary: "摘要", CreatedAt: now}
	item := MemoryItem{ID: "memory-a", Scope: ScopeBossPreference, Content: "老板偏好新架构", SourceRolloutIDs: []string{"rollout-a"}, UpdatedAt: now, CreatedAt: now}
	generationPath, err := workspace.StageGeneration("generation-a", []Rollout{rollout}, []MemoryItem{item}, "- 新架构")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(generationPath, "MEMORY.md"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "memory_item_id: memory-a") || !strings.Contains(content, "source_rollout_ids: rollout-a") {
		t.Fatalf("MEMORY.md 缺少来源关系: %s", content)
	}
}
