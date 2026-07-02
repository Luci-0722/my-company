package speech

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type qwenRealtimeClientEvent struct {
	Type    string `json:"type"`
	Text    string `json:"text,omitempty"`
	Session struct {
		Mode           string `json:"mode"`
		Voice          string `json:"voice"`
		LanguageType   string `json:"language_type"`
		ResponseFormat string `json:"response_format"`
		SampleRate     int    `json:"sample_rate"`
	} `json:"session,omitempty"`
}

type qwenRealtimeServerEvent struct {
	Type  string `json:"type"`
	Delta string `json:"delta,omitempty"`
}

func TestQwenTTSSynthesizerStreamsRealtimeAudioChunks(t *testing.T) {
	firstChunk := []byte{1, 2, 3, 4}
	secondChunk := []byte{5, 6, 7, 8}
	var gotAuthorization string
	var events []string
	var session qwenRealtimeClientEvent
	var appendedText string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthorization = r.Header.Get("Authorization")
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("Accept() error = %v", err)
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")

		_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "session.created"})
		for {
			var event qwenRealtimeClientEvent
			if err := wsjson.Read(r.Context(), conn, &event); err != nil {
				t.Errorf("Read() error = %v", err)
				return
			}
			events = append(events, event.Type)
			switch event.Type {
			case "session.update":
				session = event
				_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "session.updated"})
			case "input_text_buffer.append":
				appendedText = event.Text
			case "input_text_buffer.commit":
				_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "response.created"})
				_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "response.audio.delta", Delta: base64.StdEncoding.EncodeToString(firstChunk)})
				_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "response.audio.delta", Delta: base64.StdEncoding.EncodeToString(secondChunk)})
				_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "response.done"})
			case "session.finish":
				_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "session.finished"})
				return
			}
		}
	}))
	defer server.Close()

	synthesizer := QwenTTSSynthesizer{
		Endpoint: "ws" + strings.TrimPrefix(server.URL, "http") + "?model=qwen3-tts-flash-realtime",
		APIKey:   "test-key",
		Voice:    "Cherry",
		Language: "Chinese",
		Timeout:  time.Second,
	}
	var chunks [][]byte
	err := synthesizer.Stream(context.Background(), SynthesisRequest{Text: "请实时播报这句话。"}, func(chunk []byte) error {
		chunks = append(chunks, append([]byte(nil), chunk...))
		return nil
	})
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if gotAuthorization != "Bearer test-key" {
		t.Fatalf("authorization = %q", gotAuthorization)
	}
	if !slices.Equal(events, []string{"session.update", "input_text_buffer.append", "input_text_buffer.commit", "session.finish"}) {
		t.Fatalf("events = %#v", events)
	}
	if session.Session.Mode != "commit" || session.Session.Voice != "Cherry" || session.Session.LanguageType != "Chinese" || session.Session.ResponseFormat != "pcm" || session.Session.SampleRate != 24000 {
		t.Fatalf("session = %#v", session.Session)
	}
	if appendedText != "请实时播报这句话。" {
		t.Fatalf("appended text = %q", appendedText)
	}
	if len(chunks) != 2 || !slices.Equal(chunks[0], firstChunk) || !slices.Equal(chunks[1], secondChunk) {
		t.Fatalf("chunks = %#v", chunks)
	}
}

func TestQwenTTSSynthesizerRealtimeEndpointFromWorkspace(t *testing.T) {
	endpoint := QwenTTSSynthesizer{WorkspaceID: "workspace-1", Model: "qwen3-tts-flash"}.realtimeEndpoint()
	if endpoint != "wss://workspace-1.cn-beijing.maas.aliyuncs.com/api-ws/v1/realtime?model=qwen3-tts-flash-realtime" {
		t.Fatalf("endpoint = %q", endpoint)
	}
}

func TestQwenTTSSynthesizerRequestsAudioAndDownloadsResult(t *testing.T) {
	audioBytes := []byte("fake-mp3-audio")
	var gotAuthorization string
	var gotRequest struct {
		Model string `json:"model"`
		Input struct {
			Text         string `json:"text"`
			Voice        string `json:"voice"`
			LanguageType string `json:"language_type"`
			Instructions string `json:"instructions"`
		} `json:"input"`
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/services/aigc/multimodal-generation/generation":
			gotAuthorization = r.Header.Get("Authorization")
			if err := json.NewDecoder(r.Body).Decode(&gotRequest); err != nil {
				t.Fatal(err)
			}
			writeJSON(t, w, map[string]any{
				"status_code": 200,
				"output": map[string]any{
					"audio": map[string]any{
						"url": serverURL(r) + "/audio/result.mp3",
					},
				},
			})
		case "/audio/result.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write(audioBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	synthesizer := QwenTTSSynthesizer{
		Endpoint:  server.URL + "/api/v1",
		APIKey:    "test-key",
		Model:     "qwen3-tts-flash",
		Voice:     "Cherry",
		Language:  "Chinese",
		Timeout:   time.Second,
		UserAgent: "nocode-test",
	}
	audio, err := synthesizer.Synthesize(context.Background(), SynthesisRequest{
		Text:         "路总，会议已经安排好了。",
		Instructions: "冷静、干练地朗读。",
	})
	if err != nil {
		t.Fatalf("Synthesize() error = %v", err)
	}
	if gotAuthorization != "Bearer test-key" {
		t.Fatalf("authorization = %q", gotAuthorization)
	}
	if gotRequest.Model != "qwen3-tts-flash" {
		t.Fatalf("model = %q", gotRequest.Model)
	}
	if gotRequest.Input.Text != "路总，会议已经安排好了。" || gotRequest.Input.Voice != "Cherry" || gotRequest.Input.LanguageType != "Chinese" || gotRequest.Input.Instructions != "冷静、干练地朗读。" {
		t.Fatalf("request = %#v", gotRequest)
	}
	if string(audio.Audio) != string(audioBytes) || audio.ContentType != "audio/mpeg" {
		t.Fatalf("audio = %#v", audio)
	}
}

func TestQwenTTSSynthesizerUsesStreamingAudioChunks(t *testing.T) {
	audioBytes := []byte("fake-stream-audio")
	var gotSSEHeader string
	var downloadRequested bool

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/services/aigc/multimodal-generation/generation":
			gotSSEHeader = r.Header.Get("X-DashScope-SSE")
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: "))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status_code": 200,
				"output": map[string]any{
					"finish_reason": nil,
					"audio": map[string]any{
						"data": base64.StdEncoding.EncodeToString(audioBytes[:5]),
					},
				},
			})
			_, _ = w.Write([]byte("\n"))
			_, _ = w.Write([]byte("data: "))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status_code": 200,
				"output": map[string]any{
					"finish_reason": "stop",
					"audio": map[string]any{
						"data": base64.StdEncoding.EncodeToString(audioBytes[5:]),
					},
				},
			})
			_, _ = w.Write([]byte("\n\n"))
		case "/audio/result.mp3":
			downloadRequested = true
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	synthesizer := QwenTTSSynthesizer{
		Endpoint: server.URL + "/api/v1",
		APIKey:   "test-key",
		Timeout:  time.Second,
	}
	audio, err := synthesizer.Synthesize(context.Background(), SynthesisRequest{Text: "请播报这句话"})
	if err != nil {
		t.Fatalf("Synthesize() error = %v", err)
	}
	if gotSSEHeader != "enable" {
		t.Fatalf("X-DashScope-SSE = %q", gotSSEHeader)
	}
	if downloadRequested {
		t.Fatalf("streaming audio chunks should not require URL download")
	}
	if string(audio.Audio) != string(audioBytes) || audio.ContentType != "audio/wav" {
		t.Fatalf("audio = %#v", audio)
	}
}

func TestQwenTTSSynthesizerRequiresConfiguration(t *testing.T) {
	_, err := QwenTTSSynthesizer{}.Synthesize(context.Background(), SynthesisRequest{Text: "你好"})
	if err == nil || !strings.Contains(err.Error(), "请先配置阿里语音合成") {
		t.Fatalf("err = %v", err)
	}
}

func writeJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Fatal(err)
	}
}

func serverURL(r *http.Request) string {
	return "http://" + r.Host
}
