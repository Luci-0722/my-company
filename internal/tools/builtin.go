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
		ListTeamTemplatesTool{},
		ListTeamsTool{},
		CreateTeamTool{},
		DeleteTeamTool{},
		RecruitEmployeeTool{},
		SendMessageTool{},
		ReadMessagesTool{},
		ListPositionsTool{},
		ListEmployeesTool{},
		ReadEmployeeTool{},
		TeamTaskListTool{},
		TeamTaskReadTool{},
		TeamTaskPlanUpdateTool{},
		TeamTaskClaimTool{},
		TeamTaskSubmitTool{},
		TeamTaskBlockTool{},
		TeamTaskManageCreateTool{},
		TeamTaskUpdateTool{},
		TeamTaskDependenciesUpdateTool{},
		TeamTaskAssignTool{},
		TeamTaskAcceptTool{},
		TeamTaskRejectTool{},
		TeamTaskResumeTool{},
		TeamTaskArchiveTool{},
		TeamTaskRetryDispatchTool{},
		TeamTaskCollaboratorsUpdateTool{},
		TeamTaskCancelTool{},
		CompanyTeamTaskCreateTool{},
		ReadTool{},
		WriteTool{},
		EditTool{},
		GlobTool{},
		GrepTool{},
		BashTool{},
		WebSearchTool{},
		WebFetchTool{},
		CaptureScreenTool{},
		CaptureCameraTool{},
		ChairmanTodoListTool{},
		ChairmanTodoCreateTool{},
		ChairmanTodoUpdateTool{},
		ChairmanTodoArchiveTool{},
		InvokeSkillTool{},
		RegisterReminderTool{},
		ListRemindersTool{},
		CancelReminderTool{},
		PauseReminderTool{},
		ResumeReminderTool{},
		ArchiveReminderTool{},
		StartAudioRecordingTool{},
		AudioRecordingStatusTool{},
		StopAudioRecordingTool{},
		ReadAudioTranscriptTool{},
		SpeakTextTool{},
		ListBusinessCirclePostsTool{},
		ReadBusinessCirclePostTool{},
		PublishBusinessCirclePostTool{},
		CommentBusinessCirclePostTool{},
		ReactBusinessCircleContentTool{},
		DeleteBusinessCircleContentTool{},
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

func resolveWorkspacePath(workspace string, workspaceRoots []string, requested string) (string, error) {
	roots, err := canonicalWorkspaceRoots(workspace, workspaceRoots)
	if err != nil {
		return "", err
	}
	target := roots[0]
	trimmed := strings.TrimSpace(requested)
	if trimmed != "" {
		if filepath.IsAbs(trimmed) {
			target = trimmed
		} else {
			target = filepath.Join(roots[0], trimmed)
		}
	}
	target, err = canonicalWorkspaceTarget(target)
	if err != nil {
		return "", err
	}
	for _, root := range roots {
		if pathWithinRoot(root, target) {
			return target, nil
		}
	}
	return "", fmt.Errorf("路径不在当前会话授权的项目目录内")
}

// resolveExecutionPath 按本次工具权限解析路径；完全访问模式只做路径规范化，不限制授权根。
func resolveExecutionPath(exec Execution, requested string) (string, error) {
	return resolveExecutionPathForAccess(exec, requested, domain.PermissionFilesystemRead, false)
}

// resolveExecutionPathForAccess 按读写类型解析路径；受限模式缺少外部路径授权时返回可审批错误。
func resolveExecutionPathForAccess(exec Execution, requested string, access domain.PermissionFilesystemAccess, recursive bool) (string, error) {
	return resolveExecutionPathForAccesses(exec, requested, recursive, access)
}

func resolveExecutionPathForAccesses(exec Execution, requested string, recursive bool, accesses ...domain.PermissionFilesystemAccess) (string, error) {
	if !exec.FullAccessEnabled() {
		target, err := resolveWorkspacePath(exec.WorkspacePath, exec.WorkspaceRoots, requested)
		if err == nil {
			return target, nil
		}
		roots, rootsErr := canonicalWorkspaceRoots(exec.WorkspacePath, nil)
		if rootsErr != nil {
			return "", rootsErr
		}
		trimmed := strings.TrimSpace(requested)
		candidate := roots[0]
		if trimmed != "" {
			if filepath.IsAbs(trimmed) {
				candidate = trimmed
			} else {
				candidate = filepath.Join(roots[0], trimmed)
			}
		}
		target, targetErr := canonicalWorkspaceTarget(candidate)
		if targetErr != nil {
			return "", targetErr
		}
		missing := make([]domain.PermissionResource, 0, len(accesses))
		for _, access := range accesses {
			if !hasFilesystemPermission(exec, target, access) {
				missing = append(missing, filesystemPermission(target, access, recursive))
			}
		}
		if len(missing) == 0 {
			return target, nil
		}
		return "", &PermissionRequiredError{
			Resources:     missing,
			Justification: "访问当前会话授权项目目录之外的本地路径",
		}
	}
	roots, err := canonicalWorkspaceRoots(exec.WorkspacePath, nil)
	if err != nil {
		return "", err
	}
	target := roots[0]
	trimmed := strings.TrimSpace(requested)
	if trimmed != "" {
		if filepath.IsAbs(trimmed) {
			target = trimmed
		} else {
			target = filepath.Join(roots[0], trimmed)
		}
	}
	return canonicalWorkspaceTarget(target)
}

// canonicalWorkspaceRoots 返回主工作目录和额外授权目录的真实路径。
func canonicalWorkspaceRoots(workspace string, workspaceRoots []string) ([]string, error) {
	primary := strings.TrimSpace(workspace)
	if primary == "" {
		var err error
		primary, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}
	candidates := append([]string{primary}, workspaceRoots...)
	roots := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		root, err := filepath.Abs(candidate)
		if err != nil {
			return nil, err
		}
		root, err = filepath.EvalSymlinks(root)
		if err != nil {
			return nil, fmt.Errorf("解析授权项目目录失败: %w", err)
		}
		info, err := os.Stat(root)
		if err != nil {
			return nil, fmt.Errorf("读取授权项目目录失败: %w", err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("授权项目路径不是目录")
		}
		key := filepath.Clean(root)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		roots = append(roots, key)
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("当前会话没有可用的项目目录")
	}
	return roots, nil
}

// canonicalWorkspaceTarget 解析已有软链接；目标尚未创建时，从最近的已有父目录继续解析。
func canonicalWorkspaceTarget(target string) (string, error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	current := filepath.Clean(abs)
	missing := make([]string, 0, 4)
	for {
		resolved, resolveErr := filepath.EvalSymlinks(current)
		if resolveErr == nil {
			for index := len(missing) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, missing[index])
			}
			return filepath.Clean(resolved), nil
		}
		if !os.IsNotExist(resolveErr) {
			return "", resolveErr
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", resolveErr
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}

func pathWithinRoot(root string, target string) bool {
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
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
