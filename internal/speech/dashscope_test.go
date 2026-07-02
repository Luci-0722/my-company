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
