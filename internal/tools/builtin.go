package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

// Builtins 返回第一批安全内建工具。
func Builtins() []Tool {
	return []Tool{
		EchoTool{},
		ListDirTool{},
		ReadFileTool{},
		WriteFileTool{},
		ShellTool{},
		InvokeSkillTool{},
	}
}

// EchoTool 原样返回 text 参数，用于测试工具链路。
type EchoTool struct{}

// Spec 返回工具规格。
func (EchoTool) Spec() Spec {
	return Spec{
		Name:           "echo",
		Description:    "原样返回 text 参数，适合测试工具调用链路。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"text": map[string]any{"type": "string", "description": "要返回的文本。"},
		}, []string{"text"}),
	}
}

// Execute 执行工具。
func (EchoTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	text, _ := exec.Call.Arguments["text"].(string)
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    text,
	}, nil
}

// ListDirTool 列出工作区内目录内容。
type ListDirTool struct{}

// Spec 返回工具规格。
func (ListDirTool) Spec() Spec {
	return Spec{
		Name:           "list_dir",
		Description:    "列出工作区内某个目录的内容。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"path": map[string]any{"type": "string", "description": "相对工作区的目录路径，默认为当前工作区。"},
		}, nil),
	}
}

// Execute 执行工具。
func (ListDirTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	target, err := resolveWorkspacePath(exec.WorkspacePath, stringArg(exec.Call.Arguments, "path"))
	if err != nil {
		return domain.ToolResult{}, err
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return domain.ToolResult{}, err
	}
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			name += "/"
		}
		lines = append(lines, name)
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    strings.Join(lines, "\n"),
	}, nil
}

// ReadFileTool 读取工作区内文本文件。
type ReadFileTool struct{}

// Spec 返回工具规格。
func (ReadFileTool) Spec() Spec {
	return Spec{
		Name:           "read_file",
		Description:    "读取工作区内的文本文件。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"path": map[string]any{"type": "string", "description": "相对工作区的文件路径。"},
		}, []string{"path"}),
	}
}

// WriteFileTool 写入工作区内文本文件。
type WriteFileTool struct{}

// Spec 返回工具规格。
func (WriteFileTool) Spec() Spec {
	return Spec{
		Name:           "write_file",
		Description:    "写入工作区内文本文件。该工具会创建缺失的父目录并覆盖已有文件。",
		PermissionMode: PermissionAsk,
		Parameters: objectSchema(map[string]any{
			"path":    map[string]any{"type": "string", "description": "相对工作区的文件路径。"},
			"content": map[string]any{"type": "string", "description": "要写入的完整文件内容。"},
		}, []string{"path", "content"}),
	}
}

// Execute 执行工具。
func (WriteFileTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	target, err := resolveWorkspacePath(exec.WorkspacePath, stringArg(exec.Call.Arguments, "path"))
	if err != nil {
		return domain.ToolResult{}, err
	}
	content, _ := exec.Call.Arguments["content"].(string)
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return domain.ToolResult{}, err
	}
	if err := os.WriteFile(target, []byte(content), 0644); err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    fmt.Sprintf("已写入 %s (%d bytes)", target, len(content)),
	}, nil
}

// ShellTool 在工作区内执行 shell 命令。
type ShellTool struct{}

// Spec 返回工具规格。
func (ShellTool) Spec() Spec {
	return Spec{
		Name:           "shell",
		Description:    "在工作区内执行 shell 命令，并返回 stdout/stderr。适合运行测试、构建或只读诊断命令。",
		PermissionMode: PermissionAsk,
		Parameters: objectSchema(map[string]any{
			"command": map[string]any{"type": "string", "description": "要执行的 shell 命令。"},
			"timeout": map[string]any{"type": "string", "description": "超时时间，例如 30s、2m；默认 30s。"},
		}, []string{"command"}),
	}
}

// Execute 执行工具。
func (ShellTool) Execute(ctx context.Context, execCtx Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	workspace, err := resolveWorkspacePath(execCtx.WorkspacePath, "")
	if err != nil {
		return domain.ToolResult{}, err
	}
	timeout := 30 * time.Second
	if rawTimeout := stringArg(execCtx.Call.Arguments, "timeout"); rawTimeout != "" {
		if parsed, err := time.ParseDuration(rawTimeout); err == nil {
			timeout = parsed
		}
	}
	command := stringArg(execCtx.Call.Arguments, "command")
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "sh", "-lc", command)
	cmd.Dir = workspace
	output, err := cmd.CombinedOutput()
	content := trimToolOutput(string(output), 64*1024)
	if runCtx.Err() == context.DeadlineExceeded {
		return domain.ToolResult{}, fmt.Errorf("命令执行超时: %s", timeout)
	}
	if err != nil {
		return domain.ToolResult{
			ToolCallID: execCtx.Call.ID,
			Name:       execCtx.Call.Name,
			Content:    content,
			IsError:    true,
		}, nil
	}
	return domain.ToolResult{
		ToolCallID: execCtx.Call.ID,
		Name:       execCtx.Call.Name,
		Content:    content,
	}, nil
}

// Execute 执行工具。
func (ReadFileTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	target, err := resolveWorkspacePath(exec.WorkspacePath, stringArg(exec.Call.Arguments, "path"))
	if err != nil {
		return domain.ToolResult{}, err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    trimToolOutput(string(data), 64*1024),
	}, nil
}

func resolveWorkspacePath(workspace string, requested string) (string, error) {
	root := workspace
	if strings.TrimSpace(root) == "" {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target := root
	if strings.TrimSpace(requested) != "" {
		target = filepath.Join(root, requested)
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if target != root && !strings.HasPrefix(target, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("路径越过工作区边界: %s", requested)
	}
	return target, nil
}

func stringArg(args map[string]any, name string) string {
	value, _ := args[name].(string)
	return value
}

func objectSchema(properties map[string]any, required []string) map[string]any {
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func trimToolOutput(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	suffix := fmt.Sprintf("\n\n[输出已截断，原始大小 %d bytes]", len(text))
	return text[:limit] + suffix
}
