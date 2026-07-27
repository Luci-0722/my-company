package tools

import (
	"context"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/speaking"
	"nocode_go/internal/speech"
	"nocode_go/internal/store"
)

func TestBuiltinsIncludeSpeakText(t *testing.T) {
	registry := NewStaticRegistry(Builtins()...)
	if _, ok := registry.Get(SpeakTextToolName); !ok {
		t.Fatalf("builtin tool %q not registered", SpeakTextToolName)
	}
}

func TestDefaultSpeakTextServiceUsesPlatformPlayer(t *testing.T) {
	if defaultSpeakTextServiceValue.Player != nil {
		t.Fatalf("default player = %T, should be selected by platform", defaultSpeakTextServiceValue.Player)
	}
}

func TestSpeakTextSpecOnlyAcceptsTextWithoutPermissionPrompt(t *testing.T) {
	spec := (SpeakTextTool{}).Spec()
	if spec.PermissionMode != PermissionNone {
		t.Fatalf("permission = %q", spec.PermissionMode)
	}
	properties, _ := spec.Parameters["properties"].(map[string]any)
	if len(properties) != 1 {
		t.Fatalf("properties = %#v", properties)
	}
	text, _ := properties["text"].(map[string]any)
	if text["maxLength"] != maxSpeakTextCharacters {
		t.Fatalf("text schema = %#v", text)
	}
}

func TestSpeakTextCallsIndependentService(t *testing.T) {
	ctx := context.Background()
	memStore := store.NewMemoryStore()
	if _, err := memStore.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		settings.TextToSpeech.APIKey = "tts-key"
		settings.TextToSpeech.WorkspaceID = "workspace-1"
		settings.TextToSpeech.Enabled = false
		settings.TextToSpeech.PlaybackMode = domain.TextToSpeechPlaybackInterrupt
		settings.TextToSpeech.VoiceInputMode = domain.TextToSpeechVoiceInputAlwaysOn
		settings.AudioRouting.SpeakOutputDeviceID = "output-1"
		return settings, nil
	}); err != nil {
		t.Fatal(err)
	}
	fake := &fakeSpeakTextService{
		result: speaking.Result{DeviceName: "虚拟说设备", Characters: 5},
	}
	exec := Execution{
		Store:       memStore,
		AgentConfig: domain.AgentConfig{ID: "agent-1"},
		Call: domain.ToolCall{
			ID:        "call-1",
			Name:      SpeakTextToolName,
			Arguments: map[string]any{"text": "大家好"},
		},
	}
	result, err := (SpeakTextTool{Service: fake}).Execute(ctx, exec)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.IsError || !strings.Contains(result.Content, "输出设备=虚拟说设备") {
		t.Fatalf("result = %#v", result)
	}
	if fake.request.Text != "大家好" || fake.request.AgentID != "agent-1" || fake.request.OutputDeviceID != "output-1" {
		t.Fatalf("request = %#v", fake.request)
	}
	synthesizer, ok := fake.request.Synthesizer.(speech.QwenTTSSynthesizer)
	if !ok {
		t.Fatalf("synthesizer = %T", fake.request.Synthesizer)
	}
	if synthesizer.APIKey != "tts-key" || synthesizer.WorkspaceID != "workspace-1" {
		t.Fatalf("synthesizer = %#v", synthesizer)
	}
}

func TestSpeakTextRejectsInvalidTextBeforeCallingService(t *testing.T) {
	ctx := context.Background()
	memStore := store.NewMemoryStore()
	fake := &fakeSpeakTextService{}
	exec := Execution{Store: memStore, Call: domain.ToolCall{ID: "call-1", Name: SpeakTextToolName}}

	exec.Call.Arguments = map[string]any{"text": "   "}
	empty, err := (SpeakTextTool{Service: fake}).Execute(ctx, exec)
	if err != nil || !empty.IsError || !strings.Contains(empty.Content, "请提供") {
		t.Fatalf("empty result=%#v err=%v", empty, err)
	}

	exec.Call.Arguments = map[string]any{"text": strings.Repeat("长", maxSpeakTextCharacters+1)}
	tooLong, err := (SpeakTextTool{Service: fake}).Execute(ctx, exec)
	if err != nil || !tooLong.IsError || !strings.Contains(tooLong.Content, "最多说 500") {
		t.Fatalf("too long result=%#v err=%v", tooLong, err)
	}
	if fake.calls != 0 {
		t.Fatalf("service calls = %d", fake.calls)
	}
}

type fakeSpeakTextService struct {
	request speaking.Request
	result  speaking.Result
	err     error
	calls   int
}

func (s *fakeSpeakTextService) Speak(ctx context.Context, request speaking.Request) (speaking.Result, error) {
	s.request = request
	s.calls++
	return s.result, s.err
}
