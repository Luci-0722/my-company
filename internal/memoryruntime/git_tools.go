package memoryruntime

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

type commitMemoryChangesTool struct {
	workspacePath string
}

func (t commitMemoryChangesTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           "commit_memory_changes",
		Description:    "提交当前员工 memory/ 目录里的记忆书改动。只能提交 memory/，不能指定路径或执行其他命令。",
		PermissionMode: tools.PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"message": map[string]any{
					"type":        "string",
					"description": "中文提交说明，简短说明本次整理、合并或修正了什么记忆。",
				},
			},
			"required":             []string{"message"},
			"additionalProperties": false,
		},
	}
}

func (t commitMemoryChangesTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	message := strings.TrimSpace(fmt.Sprint(exec.Call.Arguments["message"]))
	if message == "" {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "缺少提交说明 message。", IsError: true}, nil
	}
	if err := commitMemoryChanges(ctx, t.workspacePath, message); err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "记忆书改动已提交。"}, nil
}

func prepareMemoryGitRepo(ctx context.Context, workspacePath string) error {
	if err := ensureMemoryGitRepo(ctx, workspacePath); err != nil {
		return err
	}
	if ok, err := memoryGitHasHead(ctx, workspacePath); err != nil {
		return err
	} else if !ok {
		return commitMemoryChanges(ctx, workspacePath, "初始化记忆书")
	}
	if err := memoryGit(ctx, workspacePath, "reset", "--hard", "HEAD"); err != nil {
		return err
	}
	return memoryGit(ctx, workspacePath, "clean", "-fd")
}

func fallbackCommitMemoryChanges(ctx context.Context, workspacePath string, message string) error {
	dirty, err := memoryGitDirty(ctx, workspacePath)
	if err != nil {
		return err
	}
	if !dirty {
		return nil
	}
	return commitMemoryChanges(ctx, workspacePath, message)
}

func rollbackMemoryGitRepo(ctx context.Context, workspacePath string) error {
	if ok, err := memoryGitHasHead(ctx, workspacePath); err != nil {
		return err
	} else if !ok {
		return nil
	}
	if err := memoryGit(ctx, workspacePath, "reset", "--hard", "HEAD"); err != nil {
		return err
	}
	return memoryGit(ctx, workspacePath, "clean", "-fd")
}

func ensureMemoryGitRepo(ctx context.Context, workspacePath string) error {
	memoryPath := memoryGitPath(workspacePath)
	if err := os.MkdirAll(memoryPath, 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(memoryPath, ".git")); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := memoryGit(ctx, workspacePath, "init"); err != nil {
		return err
	}
	if err := memoryGit(ctx, workspacePath, "config", "user.name", "Memory Agent"); err != nil {
		return err
	}
	return memoryGit(ctx, workspacePath, "config", "user.email", "memory-agent@nocode.local")
}

func commitMemoryChanges(ctx context.Context, workspacePath string, message string) error {
	if err := ensureMemoryGitRepo(ctx, workspacePath); err != nil {
		return err
	}
	if err := memoryGit(ctx, workspacePath, "add", "."); err != nil {
		return err
	}
	dirty, err := memoryGitDirty(ctx, workspacePath)
	if err != nil {
		return err
	}
	if !dirty {
		return nil
	}
	return memoryGit(ctx, workspacePath, "commit", "-m", message)
}

func memoryGitDirty(ctx context.Context, workspacePath string) (bool, error) {
	output, err := memoryGitOutput(ctx, workspacePath, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(output) != "", nil
}

func memoryGitHasHead(ctx context.Context, workspacePath string) (bool, error) {
	err := memoryGit(ctx, workspacePath, "rev-parse", "--verify", "HEAD")
	if err == nil {
		return true, nil
	}
	if strings.Contains(err.Error(), "Needed a single revision") || strings.Contains(err.Error(), "unknown revision") || strings.Contains(err.Error(), "not a valid object name") {
		return false, nil
	}
	return false, err
}

func memoryGit(ctx context.Context, workspacePath string, args ...string) error {
	_, err := memoryGitOutput(ctx, workspacePath, args...)
	return err
}

func memoryGitOutput(ctx context.Context, workspacePath string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", memoryGitPath(workspacePath)}, args...)...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("memory git %s failed: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return string(output), nil
}

func memoryGitPath(workspacePath string) string {
	return filepath.Join(workspacePath, "memory")
}
