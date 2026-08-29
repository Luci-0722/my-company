package speech

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestDashScopeTranscriberStreamsAudioAndCollectsFinalText(t *testing.T) {
	type runTask struct {
		Header struct {
			Action    string `json:"action"`
			Streaming string `json:"streaming"`
			TaskID    string `json:"task_id"`
		} `json:"header"`
		Payload struct {
			TaskGroup  string `json:"task_group"`
			Task       string `json:"task"`
			Function   string `json:"function"`
			Model      string `json:"model"`
			Parameters struct {
				Format     string   `json:"format"`
				SampleRate int      `json:"sample_rate"`
				Languages  []string `json:"language_hints"`
			} `json:"parameters"`
		} `json:"payload"`
	}

	var gotAuthorization string
	var gotWorkspace string
	var gotRunTask runTask
	var gotAudio []byte

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthorization = r.Header.Get("Authorization")
		gotWorkspace = r.Header.Get("X-DashScope-WorkSpace")
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("Accept() error = %v", err)
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")

		typ, data, err := conn.Read(r.Context())
		if err != nil {
			t.Errorf("Read(run-task) error = %v", err)
			return
		}
		if typ != websocket.MessageText {
			t.Errorf("run-task message type = %v, want text", typ)
			return
		}
		if err := json.Unmarshal(data, &gotRunTask); err != nil {
			t.Errorf("Unmarshal(run-task) error = %v", err)
			return
		}
		if err := conn.Write(r.Context(), websocket.MessageText, []byte(`{"header":{"event":"task-started","task_id":"task-test"},"payload":{}}`)); err != nil {
			t.Errorf("Write(task-started) error = %v", err)
			return
		}

		typ, gotAudio, err = conn.Read(r.Context())
		if err != nil {
			t.Errorf("Read(audio) error = %v", err)
			return
		}
		if typ != websocket.MessageBinary {
			t.Errorf("audio message type = %v, want binary", typ)
			return
		}

		typ, data, err = conn.Read(r.Context())
		if err != nil {
			t.Errorf("Read(finish-task) error = %v", err)
			return
		}
		if typ != websocket.MessageText || !strings.Contains(string(data), `"action":"finish-task"`) {
			t.Errorf("finish-task = type %v body %s", typ, data)
			return
		}
		_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"header":{"event":"result-generated","task_id":"task-test"},"payload":{"output":{"sentence":{"text":"安排明天上午的会","sentence_end":true}}}}`))
		_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"header":{"event":"task-finished","task_id":"task-test"},"payload":{"output":{},"usage":null}}`))
	}))
	defer server.Close()

	transcriber := DashScopeTranscriber{
		Endpoint:    "ws" + strings.TrimPrefix(server.URL, "http"),
		APIKey:      "test-key",
		WorkspaceID: "workspace-1",
		Model:       "paraformer-realtime-v2",
		Timeout:     time.Second,
	}
	text, err := transcriber.Transcribe(context.Background(), TranscriptionRequest{
		Audio:      []byte{1, 2, 3, 4},
		Format:     "wav",
		SampleRate: 16000,
		Languages:  []string{"zh", "en"},
	})
	if err != nil {
		t.Fatalf("Transcribe() error = %v", err)
	}
	if text != "安排明天上午的会" {
		t.Fatalf("text = %q", text)
	}
	if gotAuthorization != "Bearer test-key" {
		t.Fatalf("Authorization = %q", gotAuthorization)
	}
	if gotWorkspace != "workspace-1" {
		t.Fatalf("X-DashScope-WorkSpace = %q", gotWorkspace)
	}
	if gotRunTask.Header.Action != "run-task" || gotRunTask.Header.Streaming != "duplex" || gotRunTask.Header.TaskID == "" {
		t.Fatalf("run-task header = %#v", gotRunTask.Header)
	}
	if gotRunTask.Payload.TaskGroup != "audio" || gotRunTask.Payload.Task != "asr" || gotRunTask.Payload.Function != "recognition" {
		t.Fatalf("run-task payload = %#v", gotRunTask.Payload)
	}
	if gotRunTask.Payload.Model != "paraformer-realtime-v2" || gotRunTask.Payload.Parameters.Format != "wav" || gotRunTask.Payload.Parameters.SampleRate != 16000 {
		t.Fatalf("run-task parameters = %#v", gotRunTask.Payload)
	}
	if string(gotAudio) != string([]byte{1, 2, 3, 4}) {
		t.Fatalf("audio = %v", gotAudio)
	}
}

func TestDashScopeTranscriberPublishesPartialTextBeforeStreamStops(t *testing.T) {
	partialSent := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Errorf("Accept() error = %v", err)
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		if _, _, err := conn.Read(r.Context()); err != nil {
			t.Errorf("Read(run-task) error = %v", err)
			return
		}
		_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"header":{"event":"task-started"},"payload":{}}`))
		messageType, audio, err := conn.Read(r.Context())
		if err != nil || messageType != websocket.MessageBinary || string(audio) != string([]byte{1, 2}) {
			t.Errorf("audio = type %v body %v err %v", messageType, audio, err)
			return
		}
		_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"header":{"event":"result-generated"},"payload":{"output":{"sentence":{"text":"请安排","sentence_end":false}}}}`))
		close(partialSent)
		messageType, data, err := conn.Read(r.Context())
		if err != nil || messageType != websocket.MessageText || !strings.Contains(string(data), `"action":"finish-task"`) {
			t.Errorf("finish-task = type %v body %s err %v", messageType, data, err)
			return
		}
		_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"header":{"event":"result-generated"},"payload":{"output":{"sentence":{"text":"请安排明天的会","sentence_end":true}}}}`))
		_ = conn.Write(r.Context(), websocket.MessageText, []byte(`{"header":{"event":"task-finished"},"payload":{}}`))
	}))
	defer server.Close()

	audio := make(chan []byte, 1)
	audio <- []byte{1, 2}
	updates := make(chan TranscriptionUpdate, 2)
	result := make(chan struct {
		text string
		err  error
	}, 1)
	transcriber := DashScopeTranscriber{
		Endpoint: "ws" + strings.TrimPrefix(server.URL, "http"),
		APIKey:   "test-key",
		Timeout:  time.Second,
	}
	go func() {
		text, err := transcriber.StreamTranscribe(context.Background(), StreamingTranscriptionRequest{
			Audio:      audio,
			Format:     "pcm",
			SampleRate: 16000,
		}, func(update TranscriptionUpdate) error {
			updates <- update
			return nil
		})
		result <- struct {
			text string
			err  error
		}{text: text, err: err}
	}()

	select {
	case <-partialSent:
	case <-time.After(time.Second):
		t.Fatal("服务端没有在音频流结束前生成中间结果")
	}
	select {
	case update := <-updates:
		if update.Text != "请安排" || update.Final {
			t.Fatalf("partial update = %#v", update)
		}
	case <-time.After(time.Second):
		t.Fatal("客户端没有实时收到中间转写")
	}
	close(audio)
	final := <-result
	if final.err != nil || final.text != "请安排明天的会" {
		t.Fatalf("final = text %q err %v", final.text, final.err)
	}
	update := <-updates
	if update.Text != "请安排明天的会" || !update.Final {
		t.Fatalf("final update = %#v", update)
	}
}

func TestDashScopeTranscriberRequiresConfiguration(t *testing.T) {
	_, err := DashScopeTranscriber{}.Transcribe(context.Background(), TranscriptionRequest{
		Audio:      []byte{1},
		Format:     "wav",
		SampleRate: 16000,
	})
	if err == nil || !strings.Contains(err.Error(), "请先配置阿里语音识别") {
		t.Fatalf("error = %v", err)
	}
}
