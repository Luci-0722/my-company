package speech

import (
	"bytes"
	"context"
	"encoding/base64"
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
	Error struct {
		Message string `json:"message,omitempty"`
		Code    string `json:"code,omitempty"`
	} `json:"error,omitempty"`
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

func TestQwenTTSSynthesizerReturnsRealtimeErrorMessage(t *testing.T) {
	firstChunk := []byte{1, 2, 3, 4}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
				return
			}
			switch event.Type {
			case "session.update":
				_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "session.updated"})
			case "input_text_buffer.commit":
				_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "response.audio.delta", Delta: base64.StdEncoding.EncodeToString(firstChunk)})
				errorEvent := qwenRealtimeServerEvent{Type: "error"}
				errorEvent.Error.Code = "InvalidParameter"
				errorEvent.Error.Message = "text exceeds realtime synthesis limit"
				_ = wsjson.Write(r.Context(), conn, errorEvent)
				return
			}
		}
	}))
	defer server.Close()

	synthesizer := QwenTTSSynthesizer{
		Endpoint: "ws" + strings.TrimPrefix(server.URL, "http") + "?model=qwen3-tts-flash-realtime",
		APIKey:   "test-key",
		Timeout:  time.Second,
	}
	var chunks [][]byte
	err := synthesizer.Stream(context.Background(), SynthesisRequest{Text: "请播报这一段较长文本。"}, func(chunk []byte) error {
		chunks = append(chunks, append([]byte(nil), chunk...))
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "text exceeds realtime synthesis limit") || !strings.Contains(err.Error(), "InvalidParameter") {
		t.Fatalf("err = %v", err)
	}
	if len(chunks) != 1 || !slices.Equal(chunks[0], firstChunk) {
		t.Fatalf("chunks = %#v", chunks)
	}
}

func TestQwenTTSSynthesizerAcceptsLargeRealtimeAudioDelta(t *testing.T) {
	largeChunk := bytes.Repeat([]byte{7}, 40*1024)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
			switch event.Type {
			case "session.update":
				_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "session.updated"})
			case "input_text_buffer.commit":
				_ = wsjson.Write(r.Context(), conn, qwenRealtimeServerEvent{Type: "response.audio.delta", Delta: base64.StdEncoding.EncodeToString(largeChunk)})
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
		Timeout:  time.Second,
	}
	var chunks [][]byte
	err := synthesizer.Stream(context.Background(), SynthesisRequest{Text: "这是一段会生成较大音频片段的测试文本。"}, func(chunk []byte) error {
		chunks = append(chunks, append([]byte(nil), chunk...))
		return nil
	})
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if len(chunks) != 1 || !slices.Equal(chunks[0], largeChunk) {
		t.Fatalf("chunks = %#v", chunks)
	}
}

func TestQwenTTSSynthesizerRequiresConfiguration(t *testing.T) {
	err := QwenTTSSynthesizer{}.Stream(context.Background(), SynthesisRequest{Text: "你好"}, func(chunk []byte) error {
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "请先配置阿里语音合成") {
		t.Fatalf("err = %v", err)
	}
}
