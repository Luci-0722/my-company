package memoryruntime

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/memory"
	"nocode_go/internal/tools"
)

func TestCommitMemoryChangesToolCommitsOnlyMemoryDirectory(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	if err := memory.EnsureGraph(ctx, workspace, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := prepareMemoryGitRepo(ctx, workspace); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "outside.txt"), []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "memory", "current.md"), []byte("# 当前头脑\n\n已更新\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tool := commitMemoryChangesTool{workspacePath: workspace}
	if _, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "commit-call",
		Name:      "commit_memory_changes",
		Arguments: map[string]any{"message": "测试提交记忆"},
	}}); err != nil {
		t.Fatal(err)
	}

	dirty, err := memoryGitDirty(ctx, workspace)
	if err != nil {
		t.Fatal(err)
	}
	if dirty {
		t.Fatal("memory git repo should be clean after commit")
	}
	if _, err := os.Stat(filepath.Join(workspace, "outside.txt")); err != nil {
		t.Fatalf("outside file should not be touched: %v", err)
	}
}

func TestPrepareMemoryGitRepoRollsBackUncommittedChanges(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	if err := memory.EnsureGraph(ctx, workspace, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := prepareMemoryGitRepo(ctx, workspace); err != nil {
		t.Fatal(err)
	}
	currentPath := filepath.Join(workspace, "memory", "current.md")
	if err := os.WriteFile(currentPath, []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "memory", "dirty.md"), []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := prepareMemoryGitRepo(ctx, workspace); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(currentPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) == "dirty" {
		t.Fatal("tracked dirty change should be rolled back")
	}
	if _, err := os.Stat(filepath.Join(workspace, "memory", "dirty.md")); !os.IsNotExist(err) {
		t.Fatalf("untracked dirty file should be removed, err=%v", err)
	}
}
