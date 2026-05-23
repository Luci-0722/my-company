package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nocode_go/internal/domain"
)

// Builtins 返回第一批安全内建工具。
func Builtins() []Tool {
	return []Tool{
		InviteAgentTool{},
		ListAgentsTool{},
		SendAgentMessageTool{},
		ReadAgentMessageTool{},
		ListDirTool{},
		ReadTool{},
		WriteTool{},
		EditTool{},
		GlobTool{},
		GrepTool{},
		BashTool{},
		WebSearchTool{},
		WebFetchTool{},
		TodoReadTool{},
		TodoWriteTool{},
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
			"path":        map[string]any{"type": "string", "description": "相对工作区的目录路径，默认为当前工作区。"},
			"recursive":   map[string]any{"type": "boolean", "description": "是否递归列出子目录。"},
			"max_entries": map[string]any{"type": "integer", "description": "最多返回多少条，默认 200。"},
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
	lines, err := listWorkspaceEntries(
		exec.WorkspacePath,
		target,
		boolArg(exec.Call.Arguments, "recursive"),
		intArg(exec.Call.Arguments, "max_entries", 200),
	)
	if err != nil {
		return domain.ToolResult{}, err
	}
	if len(lines) == 0 {
		lines = append(lines, "目录为空。")
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    strings.Join(lines, "\n"),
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
