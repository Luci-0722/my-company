package tools

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/audioio"
	"nocode_go/internal/domain"
	"nocode_go/internal/recording"
	"nocode_go/internal/store"
)

func TestBuiltinsIncludeAudioRecordingTools(t *testing.T) {
	registry := NewStaticRegistry(Builtins()...)
	for _, name := range []string{
		StartAudioRecordingToolName,
		AudioRecordingStatusToolName,
		StopAudioRecordingToolName,
		ReadAudioTranscriptToolName,
	} {
		if _, ok := registry.Get(name); !ok {
			t.Fatalf("builtin tool %q not registered", name)
		}
	}
}

func TestStartAudioRecordingSpecRemindsAgentToRegisterReminder(t *testing.T) {
	spec := StartAudioRecordingTool{}.Spec()
	description := spec.Description
	for _, want := range []string{
		"后台录音",
		"不会让当前 runtime 常驻",
		"自动停止",
		"recording_id",
	} {
		if !strings.Contains(description, want) {
			t.Fatalf("start audio recording description missing %q:\n%s", want, description)
		}
	}
	properties, _ := spec.Parameters["properties"].(map[string]any)
	autoStopAfter, ok := properties["auto_stop_after_minutes"].(map[string]any)
	if !ok {
		t.Fatalf("start audio recording parameters missing auto_stop_after_minutes: %#v", spec.Parameters)
	}
	if autoStopAfter["type"] != "integer" || !strings.Contains(autoStopAfter["description"].(string), "默认 30 分钟") {
		t.Fatalf("auto_stop_after_minutes schema = %#v", autoStopAfter)
	}
	if _, ok := properties["check_after_minutes"]; ok {
		t.Fatalf("start audio recording should not expose check_after_minutes: %#v", spec.Parameters)
	}
}

func TestAudioRecordingToolsCallService(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 7, 11, 0, 0, 0, time.UTC)
	fake := &fakeAudioRecordingService{
		recording: domain.AudioRecording{
			ID:            "rec-1",
			Title:         "现场讨论",
			Status:        domain.AudioRecordingStatusRecording,
			DirectoryPath: "/tmp/recordings/rec-1",
			AudioPath:     "/tmp/recordings/rec-1/recording.wav",
			StartedAt:     now,
			UpdatedAt:     now,
		},
		page: recording.TranscriptPage{
			RecordingID: "rec-1",
			Offset:      0,
			Limit:       20,
			Total:       2,
			Text:        "第一段\n第二段",
			Segments: []domain.AudioRecordingSegment{
				{ID: "seg-1", RecordingID: "rec-1", Index: 0, Text: "第一段"},
				{ID: "seg-2", RecordingID: "rec-1", Index: 1, Text: "第二段"},
			},
		},
	}
	memStore := store.NewMemoryStore()
	exec := Execution{Conversation: domain.Conversation{ID: "conv-1"}, AgentConfig: domain.AgentConfig{ID: "agent-1"}, Store: memStore}

	start, err := (StartAudioRecordingTool{
		Service: fake,
		Now:     func() time.Time { return now },
	}).Execute(ctx, withAudioRecordingCall(exec, "call-start", StartAudioRecordingToolName, map[string]any{"title": "现场讨论", "auto_stop_after_minutes": 45}))
	if err != nil {
		t.Fatalf("start Execute() error = %v", err)
	}
	if !strings.Contains(start.Content, "recording_id=rec-1") || !strings.Contains(start.Content, "已开始录音") {
		t.Fatalf("start content = %q", start.Content)
	}
	for _, want := range []string{
		"auto_stop_at=2026-07-07T11:45:00Z",
		"自动停止",
		"audio_recording_status",
		"stop_audio_recording",
		"read_audio_transcript",
	} {
		if !strings.Contains(start.Content, want) {
			t.Fatalf("start content missing %q:\n%s", want, start.Content)
		}
	}
	for _, unwanted := range []string{"reminder_task_id=", "建议检查时间"} {
		if strings.Contains(start.Content, unwanted) {
			t.Fatalf("start content should not contain %q:\n%s", unwanted, start.Content)
		}
	}
	tasks, err := memStore.ListReminderTasks(ctx, domain.ReminderTaskFilter{})
	if err != nil {
		t.Fatalf("ListReminderTasks() error = %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("reminder tasks = %#v", tasks)
	}
	if fake.started.Title != "现场讨论" || fake.started.ConversationID != "conv-1" || fake.started.AgentID != "agent-1" || fake.started.AutoStopAfter != 45*time.Minute {
		t.Fatalf("start request = %#v", fake.started)
	}
	if fake.started.InputDevice != ":0" {
		t.Fatalf("input device = %q", fake.started.InputDevice)
	}

	status, err := (AudioRecordingStatusTool{Service: fake}).Execute(ctx, withAudioRecordingCall(exec, "call-status", AudioRecordingStatusToolName, map[string]any{"recording_id": "rec-1"}))
	if err != nil {
		t.Fatalf("status Execute() error = %v", err)
	}
	if !strings.Contains(status.Content, "状态=recording") || !strings.Contains(status.Content, "分段数=0") {
		t.Fatalf("status content = %q", status.Content)
	}

	stop, err := (StopAudioRecordingTool{Service: fake}).Execute(ctx, withAudioRecordingCall(exec, "call-stop", StopAudioRecordingToolName, map[string]any{"recording_id": "rec-1"}))
	if err != nil {
		t.Fatalf("stop Execute() error = %v", err)
	}
	if !strings.Contains(stop.Content, "已停止录音") || !strings.Contains(stop.Content, "recording_id=rec-1") {
		t.Fatalf("stop content = %q", stop.Content)
	}

	read, err := (ReadAudioTranscriptTool{Service: fake}).Execute(ctx, withAudioRecordingCall(exec, "call-read", ReadAudioTranscriptToolName, map[string]any{"recording_id": "rec-1"}))
	if err != nil {
		t.Fatalf("read Execute() error = %v", err)
	}
	if !strings.Contains(read.Content, "第一段\n第二段") || !strings.Contains(read.Content, "total=2") {
		t.Fatalf("read content = %q", read.Content)
	}
}

func TestStartAudioRecordingUsesConfiguredInputDevice(t *testing.T) {
	ctx := context.Background()
	memStore := store.NewMemoryStore()
	if _, err := memStore.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		settings.AudioRouting.ListenInputDeviceID = "listen-device"
		return settings, nil
	}); err != nil {
		t.Fatal(err)
	}
	fake := &fakeAudioRecordingService{recording: domain.AudioRecording{ID: "rec-device", Status: domain.AudioRecordingStatusRecording}}
	exec := Execution{Conversation: domain.Conversation{ID: "conv-1"}, AgentConfig: domain.AgentConfig{ID: "agent-1"}, Store: memStore}
	result, err := (StartAudioRecordingTool{
		Service: fake,
		Devices: fakeAudioInputDeviceResolver{
			device: audioio.ResolvedInput{ID: "listen-device", Name: "虚拟听设备", Index: 2, Specifier: ":2"},
		},
	}).Execute(ctx, withAudioRecordingCall(exec, "call-start", StartAudioRecordingToolName, map[string]any{}))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.IsError || fake.started.InputDevice != ":2" {
		t.Fatalf("result=%#v request=%#v", result, fake.started)
	}
}

func TestStartAudioRecordingDefaultsAutoStopToThirtyMinutesWithoutCreatingReminder(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 7, 12, 0, 0, 0, time.UTC)
	memStore := store.NewMemoryStore()
	fake := &fakeAudioRecordingService{recording: domain.AudioRecording{ID: "rec-default", Status: domain.AudioRecordingStatusRecording}}
	exec := Execution{Conversation: domain.Conversation{ID: "conv-1"}, AgentConfig: domain.AgentConfig{ID: "agent-1"}, Store: memStore}

	result, err := (StartAudioRecordingTool{
		Service: fake,
		Now:     func() time.Time { return now },
	}).Execute(ctx, withAudioRecordingCall(exec, "call-start", StartAudioRecordingToolName, map[string]any{}))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.IsError {
		t.Fatalf("result = %#v", result)
	}
	if !strings.Contains(result.Content, "auto_stop_at=2026-07-07T12:30:00Z") {
		t.Fatalf("result content = %q", result.Content)
	}
	if fake.started.AutoStopAfter != 30*time.Minute {
		t.Fatalf("start request = %#v", fake.started)
	}
	tasks, err := memStore.ListReminderTasks(ctx, domain.ReminderTaskFilter{})
	if err != nil {
		t.Fatalf("ListReminderTasks() error = %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("tasks = %#v", tasks)
	}
}

func TestStartAudioRecordingRejectsInvalidAutoStopMinutesBeforeStarting(t *testing.T) {
	ctx := context.Background()
	fake := &fakeAudioRecordingService{recording: domain.AudioRecording{ID: "rec-invalid", Status: domain.AudioRecordingStatusRecording}}
	exec := Execution{Conversation: domain.Conversation{ID: "conv-1"}, AgentConfig: domain.AgentConfig{ID: "agent-1"}, Store: store.NewMemoryStore()}

	result, err := (StartAudioRecordingTool{Service: fake}).Execute(ctx, withAudioRecordingCall(exec, "call-start", StartAudioRecordingToolName, map[string]any{"auto_stop_after_minutes": 0}))
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !result.IsError || !strings.Contains(result.Content, "auto_stop_after_minutes 必须大于 0") {
		t.Fatalf("result = %#v", result)
	}
	if fake.starts != 0 {
		t.Fatalf("recording should not start, starts=%d request=%#v", fake.starts, fake.started)
	}
}

func withAudioRecordingCall(exec Execution, id domain.ID, name string, args map[string]any) Execution {
	exec.Call = domain.ToolCall{ID: id, Name: name, Arguments: args}
	return exec
}

type fakeAudioRecordingService struct {
	recording domain.AudioRecording
	page      recording.TranscriptPage
	started   recording.StartRequest
	starts    int
}

type fakeAudioInputDeviceResolver struct {
	device audioio.ResolvedInput
	err    error
}

func (f fakeAudioInputDeviceResolver) ResolveInput(ctx context.Context, id string) (audioio.ResolvedInput, error) {
	return f.device, f.err
}

func (s *fakeAudioRecordingService) Start(ctx context.Context, request recording.StartRequest) (domain.AudioRecording, error) {
	s.started = request
	s.starts++
	return s.recording, nil
}

func (s *fakeAudioRecordingService) Status(ctx context.Context, recordingID domain.ID) (recording.StatusResult, error) {
	return recording.StatusResult{Recording: s.recording, SegmentCount: 0}, nil
}

func (s *fakeAudioRecordingService) Stop(ctx context.Context, recordingID domain.ID) (recording.StopResult, error) {
	stopped := s.recording
	stopped.Status = domain.AudioRecordingStatusStopped
	return recording.StopResult{Recording: stopped, SegmentCount: 2}, nil
}

func (s *fakeAudioRecordingService) ReadTranscript(ctx context.Context, recordingID domain.ID, offset int, limit int) (recording.TranscriptPage, error) {
	return s.page, nil
}
