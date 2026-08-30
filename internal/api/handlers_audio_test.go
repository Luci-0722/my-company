package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"nocode_go/internal/domain"
	"nocode_go/internal/speech"
)

type fakeSpeechTranscriber struct {
	request       speech.TranscriptionRequest
	streamRequest speech.StreamingTranscriptionRequest
	text          string
	err           error
	streamUpdates []speech.TranscriptionUpdate
	streamAudio   []byte
}

type fakeSpeechSynthesizer struct {
	request speech.SynthesisRequest
	chunks  [][]byte
	err     error
	streamN int
}

func TestStreamingTranscriptionAcceptOptionsAllowsTrustedOrigins(t *testing.T) {
	allowed := []string{
		"wails://localhost",
		"http://wails.localhost",
		"https://wails.localhost",
		"null",
		" WAILS://LOCALHOST ",
	}
	for _, origin := range allowed {
		request := httptest.NewRequest(http.MethodGet, "/api/audio/transcriptions/stream", nil)
		request.Header.Set("Origin", origin)
		options := streamingTranscriptionAcceptOptions(request)
		if options == nil || !options.InsecureSkipVerify {
			t.Fatalf("可信来源 %q 应被放行，got options=%#v", origin, options)
		}
	}

	rejected := []string{"http://evil.example.com", "https://malicious.example", "http://localhost:8080"}
	for _, origin := range rejected {
		request := httptest.NewRequest(http.MethodGet, "/api/audio/transcriptions/stream", nil)
		request.Header.Set("Origin", origin)
		if options := streamingTranscriptionAcceptOptions(request); options != nil {
			t.Fatalf("未授权来源 %q 不应被放行", origin)
		}
	}

	request := httptest.NewRequest(http.MethodGet, "/api/audio/transcriptions/stream", nil)
	if options := streamingTranscriptionAcceptOptions(request); options != nil {
		t.Fatalf("无 Origin 的请求应交由默认校验，got options=%#v", options)
	}
}

func (f *fakeSpeechTranscriber) Transcribe(ctx context.Context, request speech.TranscriptionRequest) (string, error) {
	f.request = request
	if f.err != nil {
		return "", f.err
	}
	return f.text, nil
}

func (f *fakeSpeechTranscriber) StreamTranscribe(ctx context.Context, request speech.StreamingTranscriptionRequest, handle speech.TranscriptionUpdateHandler) (string, error) {
	f.streamRequest = request
	updateIndex := 0
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case chunk, ok := <-request.Audio:
			if !ok {
				for updateIndex < len(f.streamUpdates) {
					if err := handle(f.streamUpdates[updateIndex]); err != nil {
						return "", err
					}
					updateIndex++
				}
				if f.err != nil {
					return "", f.err
				}
				return f.text, nil
			}
			f.streamAudio = append(f.streamAudio, chunk...)
			if updateIndex < len(f.streamUpdates) {
				if err := handle(f.streamUpdates[updateIndex]); err != nil {
					return "", err
				}
				updateIndex++
			}
		}
	}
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

func TestStreamingAudioTranscriptionPublishesPartialAndFinalText(t *testing.T) {
	apiServer := newTestServer()
	fake := &fakeSpeechTranscriber{
		text: "请安排明天的会议",
		streamUpdates: []speech.TranscriptionUpdate{
			{Text: "请安排", Final: false},
			{Text: "请安排明天的会议", Final: true},
		},
	}
	apiServer.speechTranscriber = fake
	httpServer := httptest.NewServer(apiServer.Routes())
	defer httpServer.Close()

	conn, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(httpServer.URL, "http")+"/api/audio/transcriptions/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err := conn.Write(context.Background(), websocket.MessageBinary, []byte{1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	partial := readBrowserTranscriptionEvent(t, conn)
	if partial.Type != "transcript" || partial.Text != "请安排" || partial.Final {
		t.Fatalf("partial = %#v", partial)
	}
	if err := conn.Write(context.Background(), websocket.MessageText, []byte(`{"type":"stop"}`)); err != nil {
		t.Fatal(err)
	}
	final := readBrowserTranscriptionEvent(t, conn)
	if final.Type != "transcript" || final.Text != "请安排明天的会议" || !final.Final {
		t.Fatalf("final = %#v", final)
	}
	done := readBrowserTranscriptionEvent(t, conn)
	if done.Type != "done" || done.Text != "请安排明天的会议" || !done.Final {
		t.Fatalf("done = %#v", done)
	}
	if string(fake.streamAudio) != string([]byte{1, 2, 3, 4}) {
		t.Fatalf("audio = %v", fake.streamAudio)
	}
	if fake.streamRequest.Format != "pcm" || fake.streamRequest.SampleRate != 16000 {
		t.Fatalf("stream request = %#v", fake.streamRequest)
	}
}

func TestStreamingAudioTranscriptionHandshakeOrigin(t *testing.T) {
	apiServer := newTestServer()
	fake := &fakeSpeechTranscriber{text: "你好"}
	apiServer.speechTranscriber = fake
	httpServer := httptest.NewServer(apiServer.Routes())
	defer httpServer.Close()

	wsURL := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/audio/transcriptions/stream"

	allowedOrigins := []string{"wails://localhost", "http://wails.localhost", "null"}
	for _, origin := range allowedOrigins {
		conn, _, err := websocket.Dial(context.Background(), wsURL, &websocket.DialOptions{
			HTTPHeader: http.Header{"Origin": []string{origin}},
		})
		if err != nil {
			t.Fatalf("允许的来源 %q 握手应成功：%v", origin, err)
		}
		_ = conn.CloseNow()
	}

	conn, _, err := websocket.Dial(context.Background(), wsURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"http://evil.example.com"}},
	})
	if err == nil {
		_ = conn.CloseNow()
		t.Fatal("未授权跨源来源不应被允许握手")
	}
}

type browserTranscriptionEvent struct {
	Type    string `json:"type"`
	Text    string `json:"text"`
	Message string `json:"message"`
	Final   bool   `json:"final"`
}

func readBrowserTranscriptionEvent(t *testing.T, conn *websocket.Conn) browserTranscriptionEvent {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	messageType, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if messageType != websocket.MessageText {
		t.Fatalf("message type = %v", messageType)
	}
	var event browserTranscriptionEvent
	if err := json.Unmarshal(data, &event); err != nil {
		t.Fatal(err)
	}
	return event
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

func TestPushRunSpeechAudioSendsReadableMarkdownText(t *testing.T) {
	server := newTestServer()
	fake := &fakeSpeechSynthesizer{
		chunks: [][]byte{{1, 2, 3}},
	}
	server.speechSynthesizer = fake
	ctx := context.Background()
	run := createSpeechPushRun(t, ctx, server, "run-speech-markdown", "msg-speech-markdown", strings.Join([]string{
		"# 标题",
		"- **重点**：[查看方案](https://example.com)",
		"`API` 已完成",
		"```go",
		`fmt.Println("不要朗读")`,
		"```",
	}, "\n"))

	if err := server.pushRunSpeechAudio(ctx, run.ID); err != nil {
		t.Fatalf("pushRunSpeechAudio() error = %v", err)
	}

	want := "标题 重点：查看方案 API 已完成"
	if fake.request.Text != want {
		t.Fatalf("speech text = %q, want %q", fake.request.Text, want)
	}
	for _, forbidden := range []string{"#", "*", "[", "]", "(", ")", "https", "fmt.Println", "不要朗读"} {
		if strings.Contains(fake.request.Text, forbidden) {
			t.Fatalf("speech text should not contain %q: %q", forbidden, fake.request.Text)
		}
	}
}

func TestPushRunSpeechAudioSkipsEmptyReadableMarkdownText(t *testing.T) {
	server := newTestServer()
	fake := &fakeSpeechSynthesizer{
		chunks: [][]byte{{1, 2, 3}},
	}
	server.speechSynthesizer = fake
	ctx := context.Background()
	run := createSpeechPushRun(t, ctx, server, "run-speech-empty-markdown", "msg-speech-empty-markdown", strings.Join([]string{
		"```go",
		`fmt.Println("不要朗读")`,
		"```",
		"https://example.com",
		"<https://example.com/path>",
	}, "\n"))
	ch, cancel := server.events.SubscribeConversation(run.ConversationID)
	defer cancel()

	if err := server.pushRunSpeechAudio(ctx, run.ID); err != nil {
		t.Fatalf("pushRunSpeechAudio() error = %v", err)
	}

	if fake.streamN != 0 {
		t.Fatalf("empty readable markdown should not call synthesizer, streamN=%d", fake.streamN)
	}
	select {
	case event := <-ch:
		t.Fatalf("empty readable markdown should not publish speech events, got %#v", event)
	case <-time.After(30 * time.Millisecond):
	}
}

func createSpeechPushRun(t *testing.T, ctx context.Context, server *Server, runID domain.ID, messageID domain.ID, text string) domain.Run {
	t.Helper()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        domain.ID(string(runID) + "-conversation"),
		Title:     "语音推送测试",
		ThreadID:  domain.ID(string(runID) + "-thread"),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	run := domain.Run{
		ID:             runID,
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
		ID:             messageID,
		ConversationID: conversation.ID,
		AgentID:        "assistant-1",
		Role:           domain.RoleAssistant,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: text}},
		RunID:          run.ID,
		CreatedAt:      now,
	}
	if err := server.store.AddMessage(ctx, message); err != nil {
		t.Fatal(err)
	}
	return run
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
