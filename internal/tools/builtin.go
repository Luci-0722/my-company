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
	if strings.TrimSpace(requested) != "" && filepath.IsAbs(requested) {
		target = requested
	} else if strings.TrimSpace(requested) != "" {
		target = filepath.Join(root, requested)
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return "", err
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
