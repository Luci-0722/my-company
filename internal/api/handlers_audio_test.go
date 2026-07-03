package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/speech"
)

type fakeSpeechTranscriber struct {
	request speech.TranscriptionRequest
	text    string
	err     error
}

type fakeSpeechSynthesizer struct {
	request speech.SynthesisRequest
	chunks  [][]byte
	err     error
	streamN int
}

func (f *fakeSpeechTranscriber) Transcribe(ctx context.Context, request speech.TranscriptionRequest) (string, error) {
	f.request = request
	if f.err != nil {
		return "", f.err
	}
	return f.text, nil
}

func (f *fakeSpeechSynthesizer) Stream(ctx context.Context, request speech.SynthesisRequest, handle speech.AudioChunkHandler) error {
	f.request = request
	f.streamN++
	if f.err != nil {
		return f.err
	}
	for _, chunk := range f.chunks {
		if err := handle(chunk); err != nil {
			return err
		}
	}
	return nil
}

func TestAudioTranscriptionEndpointReturnsText(t *testing.T) {
	server := newTestServer()
	fake := &fakeSpeechTranscriber{text: "请秘书安排明天上午的会"}
	server.speechTranscriber = fake

	response := performAudioTranscription(t, server.Routes(), []byte{1, 2, 3}, "voice.wav")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Text != "请秘书安排明天上午的会" {
		t.Fatalf("text = %q", body.Text)
	}
	if string(fake.request.Audio) != string([]byte{1, 2, 3}) {
		t.Fatalf("audio = %v", fake.request.Audio)
	}
	if fake.request.Format != "wav" || fake.request.SampleRate != 16000 {
		t.Fatalf("request = %#v", fake.request)
	}
}

func TestAudioTranscriptionEndpointRejectsMissingAudio(t *testing.T) {
	server := newTestServer()
	response := performAudioTranscription(t, server.Routes(), nil, "")

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("请选择要转写的语音")) {
		t.Fatalf("body = %s", response.Body.String())
	}
}

func TestAudioTranscriptionEndpointRequiresConfiguration(t *testing.T) {
	server := newTestServer()
	response := performAudioTranscription(t, server.Routes(), []byte{1, 2, 3}, "voice.wav")

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte("请先配置阿里语音识别")) {
		t.Fatalf("body = %s", response.Body.String())
	}
}

func TestPushRunSpeechAudioPublishesLiveOnlyAudioEvents(t *testing.T) {
	server := newTestServer()
	server.speechSynthesizer = &fakeSpeechSynthesizer{
		chunks: [][]byte{{1, 2, 3}, {4, 5}},
	}
	ctx := context.Background()
	if _, err := server.store.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		settings.TextToSpeech.PlaybackMode = domain.TextToSpeechPlaybackInterrupt
		return settings, nil
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        "conv-speech-push",
		Title:     "语音推送测试",
		ThreadID:  "thread-speech-push",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{
		ID:             "run-speech-push",
		ConversationID: conversation.ID,
		AgentID:        "assistant-1",
		Status:         domain.RunCompleted,
		CreatedAt:      now,
		StartedAt:      now,
		FinishedAt:     now,
	}
	if err := server.store.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	message := domain.Message{
		ID:             "msg-speech-push",
		ConversationID: conversation.ID,
		AgentID:        "assistant-1",
		Role:           domain.RoleAssistant,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "路总，最新安排已经完成。"}},
		RunID:          run.ID,
		CreatedAt:      now,
	}
	if err := server.store.AddMessage(ctx, message); err != nil {
		t.Fatal(err)
	}
	ch, cancel := server.events.SubscribeConversation(conversation.ID)
	defer cancel()

	if err := server.pushRunSpeechAudio(ctx, run.ID); err != nil {
		t.Fatalf("pushRunSpeechAudio() error = %v", err)
	}

	events := make([]domain.Event, 0, 4)
	for len(events) < 4 {
		select {
		case event := <-ch:
			events = append(events, event)
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for speech events, got %#v", events)
		}
	}
	if events[0].Type != domain.EventSpeechAudioStart || events[1].Type != domain.EventSpeechAudioChunk || events[2].Type != domain.EventSpeechAudioChunk || events[3].Type != domain.EventSpeechAudioDone {
		t.Fatalf("speech event sequence = %#v", events)
	}
	startPayload, ok := events[0].Payload.(map[string]any)
	if !ok || startPayload["playbackMode"] != string(domain.TextToSpeechPlaybackInterrupt) {
		t.Fatalf("start payload = %#v", events[0].Payload)
	}
	chunkPayload, ok := events[1].Payload.(map[string]any)
	if !ok || chunkPayload["audio"] != base64.StdEncoding.EncodeToString([]byte{1, 2, 3}) {
		t.Fatalf("chunk payload = %#v", events[1].Payload)
	}
	if storedLiveEvents := server.events.Events(); len(storedLiveEvents) != 0 {
		t.Fatalf("speech audio events must not be retained in memory bus: %#v", storedLiveEvents)
	}
	persisted, err := server.store.ListRunEvents(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range persisted {
		if event.Type == domain.EventSpeechAudioStart || event.Type == domain.EventSpeechAudioChunk || event.Type == domain.EventSpeechAudioDone {
			t.Fatalf("speech audio event must not be persisted: %#v", persisted)
		}
	}
}

func performAudioTranscription(t *testing.T, handler http.Handler, audio []byte, filename string) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if filename != "" {
		part, err := writer.CreateFormFile("audio", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(audio); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/audio/transcriptions", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	handler.ServeHTTP(response, request)
	return response
}
