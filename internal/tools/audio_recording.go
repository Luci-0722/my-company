package tools

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/recording"
	"nocode_go/internal/speech"
)

const (
	StartAudioRecordingToolName  = "start_audio_recording"
	AudioRecordingStatusToolName = "audio_recording_status"
	StopAudioRecordingToolName   = "stop_audio_recording"
	ReadAudioTranscriptToolName  = "read_audio_transcript"

	defaultAudioRecordingReminderMinutes = 30
)

type audioRecordingService interface {
	Start(ctx context.Context, request recording.StartRequest) (domain.AudioRecording, error)
	Status(ctx context.Context, recordingID domain.ID) (recording.StatusResult, error)
	Stop(ctx context.Context, recordingID domain.ID) (recording.StopResult, error)
	ReadTranscript(ctx context.Context, recordingID domain.ID, offset int, limit int) (recording.TranscriptPage, error)
}

// StartAudioRecordingTool 启动本机麦克风录音。
type StartAudioRecordingTool struct {
	Service audioRecordingService
	Now     func() time.Time
}

func (StartAudioRecordingTool) Spec() Spec {
	return Spec{
		Name:           StartAudioRecordingToolName,
		Description:    "启动本机默认麦克风后台录音。适合在用户明确要求记录现场讨论、会议或口述内容时使用；启动后返回 recording_id。该工具不会让当前 runtime 常驻，会自动创建后续提醒，提醒当前 Agent 回来检查、停止录音并读取转写。",
		PermissionMode: PermissionAsk,
		Parameters: objectSchema(map[string]any{
			"title":                map[string]any{"type": "string", "description": "可选录音标题，便于之后识别这条录音。"},
			"remind_after_minutes": map[string]any{"type": "integer", "description": "可选：多少分钟后提醒当前 Agent 回来检查/处理录音，默认 30 分钟。"},
		}, nil),
	}
}

func (t StartAudioRecordingTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	remindAfterMinutes := intArg(exec.Call.Arguments, "remind_after_minutes", defaultAudioRecordingReminderMinutes)
	if remindAfterMinutes <= 0 {
		return audioRecordingToolError(exec.Call, "remind_after_minutes 必须大于 0。"), nil
	}
	service, err := t.service(ctx, exec)
	if err != nil {
		return audioRecordingToolError(exec.Call, err.Error()), nil
	}
	recording, err := service.Start(ctx, recording.StartRequest{
		Title:          stringArg(exec.Call.Arguments, "title"),
		ConversationID: exec.Conversation.ID,
		AgentID:        exec.AgentConfig.ID,
	})
	if err != nil {
		return audioRecordingToolError(exec.Call, err.Error()), nil
	}
	now := t.now()
	reminder, reminderErr := createAudioRecordingReminder(ctx, exec, recording, remindAfterMinutes, now)
	reminderSummary := fmt.Sprintf("reminder_task_id=%s，下次提醒=%s。", reminder.ID, reminder.NextRemindAt.Format(time.RFC3339))
	if reminderErr != nil {
		reminderSummary = fmt.Sprintf("提醒创建失败：%s；请手动调用 register_reminder 补建提醒。", reminderErr.Error())
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content: fmt.Sprintf("已开始录音：recording_id=%s，状态=%s，目录=%s。当前 runtime 不会因录音保持常驻；%s提醒到点后用 %s 查看状态，用 %s 停止录音，再用 %s 读取转写并总结。",
			recording.ID, recording.Status, recording.DirectoryPath, reminderSummary, AudioRecordingStatusToolName, StopAudioRecordingToolName, ReadAudioTranscriptToolName),
	}, nil
}

func (t StartAudioRecordingTool) service(ctx context.Context, exec Execution) (audioRecordingService, error) {
	if t.Service != nil {
		return t.Service, nil
	}
	return defaultAudioRecordingService(ctx, exec)
}

func (t StartAudioRecordingTool) now() time.Time {
	if t.Now != nil {
		return t.Now().UTC()
	}
	return time.Now().UTC()
}

func createAudioRecordingReminder(ctx context.Context, exec Execution, recording domain.AudioRecording, remindAfterMinutes int, now time.Time) (domain.ReminderTask, error) {
	if exec.Store == nil {
		return domain.ReminderTask{}, fmt.Errorf("录音工具没有可用的存储，无法注册提醒")
	}
	target, err := resolveReminderTarget(ctx, exec)
	if err != nil {
		return domain.ReminderTask{}, err
	}
	task := domain.ReminderTask{
		ID:               domain.NewID("remtask"),
		ConversationID:   target.ConversationID,
		TargetAgentID:    target.AgentID,
		TargetEmployeeID: target.EmployeeID,
		Message:          audioRecordingReminderMessage(recording.ID),
		ScheduleType:     domain.ReminderScheduleOnce,
		NextRemindAt:     now.Add(time.Duration(remindAfterMinutes) * time.Minute).UTC(),
		Status:           domain.ReminderTaskStatusActive,
		CreatedAt:        now.UTC(),
		UpdatedAt:        now.UTC(),
	}
	if err := exec.Store.CreateReminderTask(ctx, task); err != nil {
		return domain.ReminderTask{}, err
	}
	return task, nil
}

func audioRecordingReminderMessage(recordingID domain.ID) string {
	return fmt.Sprintf("录音处理提醒：recording_id=%s。请先调用 %s 查看状态；如果仍在录音且会议已结束或需要结束，请调用 %s；停止后用 %s 分页读取转写并整理会议总结。",
		recordingID, AudioRecordingStatusToolName, StopAudioRecordingToolName, ReadAudioTranscriptToolName)
}

// AudioRecordingStatusTool 查看录音状态。
type AudioRecordingStatusTool struct {
	Service audioRecordingService
}

func (AudioRecordingStatusTool) Spec() Spec {
	return Spec{
		Name:           AudioRecordingStatusToolName,
		Description:    "查看本机录音状态。recording_id 为空时会查看当前仍在录音的最近一条记录。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"recording_id": map[string]any{"type": "string", "description": "可选录音 ID；为空时查看当前活跃录音。"},
		}, nil),
	}
}

func (t AudioRecordingStatusTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	service, err := t.service(ctx, exec)
	if err != nil {
		return audioRecordingToolError(exec.Call, err.Error()), nil
	}
	recordingID, err := audioRecordingID(ctx, exec)
	if err != nil {
		return audioRecordingToolError(exec.Call, err.Error()), nil
	}
	status, err := service.Status(ctx, recordingID)
	if err != nil {
		return audioRecordingToolError(exec.Call, "没有找到这条录音记录。"), nil
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    renderAudioRecordingStatus("录音状态", status),
	}, nil
}

func (t AudioRecordingStatusTool) service(ctx context.Context, exec Execution) (audioRecordingService, error) {
	if t.Service != nil {
		return t.Service, nil
	}
	return defaultAudioRecordingService(ctx, exec)
}

// StopAudioRecordingTool 停止本机麦克风录音。
type StopAudioRecordingTool struct {
	Service audioRecordingService
}

func (StopAudioRecordingTool) Spec() Spec {
	return Spec{
		Name:           StopAudioRecordingToolName,
		Description:    "停止一条正在进行的本机后台录音，并等待已经完成的音频分段转写落盘。",
		PermissionMode: PermissionAsk,
		Parameters: objectSchema(map[string]any{
			"recording_id": map[string]any{"type": "string", "description": "要停止的录音 ID。"},
		}, []string{"recording_id"}),
	}
}

func (t StopAudioRecordingTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	service, err := t.service(ctx, exec)
	if err != nil {
		return audioRecordingToolError(exec.Call, err.Error()), nil
	}
	recordingID := domain.ID(strings.TrimSpace(stringArg(exec.Call.Arguments, "recording_id")))
	if recordingID == "" {
		return audioRecordingToolError(exec.Call, "请提供要停止的 recording_id。"), nil
	}
	status, err := service.Stop(ctx, recordingID)
	if err != nil {
		return audioRecordingToolError(exec.Call, err.Error()), nil
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    renderAudioRecordingStatus("已停止录音", status),
	}, nil
}

func (t StopAudioRecordingTool) service(ctx context.Context, exec Execution) (audioRecordingService, error) {
	if t.Service != nil {
		return t.Service, nil
	}
	return defaultAudioRecordingService(ctx, exec)
}

// ReadAudioTranscriptTool 读取录音转写文本。
type ReadAudioTranscriptTool struct {
	Service audioRecordingService
}

func (ReadAudioTranscriptTool) Spec() Spec {
	return Spec{
		Name:           ReadAudioTranscriptToolName,
		Description:    "分页读取本机录音的语音转文字结果。长录音应分批读取后再总结。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"recording_id": map[string]any{"type": "string", "description": "要读取转写的录音 ID。"},
			"offset":       map[string]any{"type": "number", "description": "从第几个分段开始读取，默认 0。"},
			"limit":        map[string]any{"type": "number", "description": "最多读取多少个分段，默认 20。"},
		}, []string{"recording_id"}),
	}
}

func (t ReadAudioTranscriptTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	service, err := t.service(ctx, exec)
	if err != nil {
		return audioRecordingToolError(exec.Call, err.Error()), nil
	}
	recordingID := domain.ID(strings.TrimSpace(stringArg(exec.Call.Arguments, "recording_id")))
	if recordingID == "" {
		return audioRecordingToolError(exec.Call, "请提供要读取的 recording_id。"), nil
	}
	page, err := service.ReadTranscript(ctx, recordingID, intArg(exec.Call.Arguments, "offset", 0), intArg(exec.Call.Arguments, "limit", 20))
	if err != nil {
		return audioRecordingToolError(exec.Call, "读取录音转写失败。"), nil
	}
	more := "false"
	if page.HasMore {
		more = "true"
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content: fmt.Sprintf("recording_id=%s offset=%d limit=%d total=%d has_more=%s\n%s",
			page.RecordingID, page.Offset, page.Limit, page.Total, more, page.Text),
	}, nil
}

func (t ReadAudioTranscriptTool) service(ctx context.Context, exec Execution) (audioRecordingService, error) {
	if t.Service != nil {
		return t.Service, nil
	}
	return defaultAudioRecordingService(ctx, exec)
}

var (
	defaultAudioRecordingMu           sync.Mutex
	defaultAudioRecordingServiceValue *recording.Service
)

func defaultAudioRecordingService(ctx context.Context, exec Execution) (*recording.Service, error) {
	if exec.Store == nil {
		return nil, fmt.Errorf("录音工具没有可用的存储")
	}
	transcriber, err := audioRecordingTranscriber(ctx, exec)
	if err != nil {
		return nil, err
	}
	defaultAudioRecordingMu.Lock()
	defer defaultAudioRecordingMu.Unlock()
	if defaultAudioRecordingServiceValue == nil {
		defaultAudioRecordingServiceValue = &recording.Service{Recorder: recording.FFmpegRecorder{}}
	}
	defaultAudioRecordingServiceValue.Store = exec.Store
	defaultAudioRecordingServiceValue.Transcriber = transcriber
	return defaultAudioRecordingServiceValue, nil
}

func audioRecordingTranscriber(ctx context.Context, exec Execution) (recording.Transcriber, error) {
	settings := domain.DefaultSettings()
	if exec.Store != nil {
		loaded, err := exec.Store.GetSettings(ctx)
		if err != nil {
			return nil, fmt.Errorf("读取语音识别配置失败")
		}
		settings = loaded
	}
	config := settings.Transcription
	apiKey := firstAudioRecordingValue(os.Getenv("NOCODE_TRANSCRIPTION_API_KEY"), config.APIKey)
	workspaceID := firstAudioRecordingValue(os.Getenv("NOCODE_TRANSCRIPTION_WORKSPACE_ID"), config.WorkspaceID)
	model := firstAudioRecordingValue(os.Getenv("NOCODE_TRANSCRIPTION_MODEL"), config.Model)
	endpoint := firstAudioRecordingValue(os.Getenv("NOCODE_TRANSCRIPTION_ENDPOINT"), config.Endpoint)
	if strings.TrimSpace(apiKey) == "" || (strings.TrimSpace(workspaceID) == "" && strings.TrimSpace(endpoint) == "") {
		return nil, fmt.Errorf("请先配置阿里语音识别 API Key 和 Workspace ID")
	}
	return speech.DashScopeTranscriber{
		Endpoint:    endpoint,
		APIKey:      apiKey,
		WorkspaceID: workspaceID,
		Model:       model,
		Timeout:     30 * time.Second,
	}, nil
}

func audioRecordingID(ctx context.Context, exec Execution) (domain.ID, error) {
	recordingID := domain.ID(strings.TrimSpace(stringArg(exec.Call.Arguments, "recording_id")))
	if recordingID != "" {
		return recordingID, nil
	}
	if exec.Store == nil {
		return "", fmt.Errorf("请提供 recording_id。")
	}
	active, err := exec.Store.ListAudioRecordings(ctx, domain.AudioRecordingFilter{Status: domain.AudioRecordingStatusRecording})
	if err != nil {
		return "", err
	}
	if len(active) == 0 {
		return "", fmt.Errorf("当前没有正在录音的记录。")
	}
	return active[0].ID, nil
}

func renderAudioRecordingStatus(prefix string, status recording.StatusResult) string {
	recording := status.Recording
	return fmt.Sprintf("%s：recording_id=%s，状态=%s，分段数=%d，目录=%s。",
		prefix, recording.ID, recording.Status, status.SegmentCount, recording.DirectoryPath)
}

func audioRecordingToolError(call domain.ToolCall, message string) domain.ToolResult {
	message = strings.TrimSpace(strings.TrimPrefix(message, "Error:"))
	if message == "" {
		message = "录音工具执行失败，请稍后重试。"
	}
	return domain.ToolResult{ToolCallID: call.ID, Name: call.Name, Content: message, IsError: true}
}

func firstAudioRecordingValue(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
