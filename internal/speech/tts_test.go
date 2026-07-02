package speech

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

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
