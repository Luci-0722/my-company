package speech

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
)

const (
	defaultDashScopeASRModel   = "paraformer-realtime-v2"
	defaultDashScopeASRTimeout = 30 * time.Second
	defaultAudioChunkBytes     = 16 * 1024
)

// TranscriptionRequest 描述一次短音频转写请求。
type TranscriptionRequest struct {
	Audio      []byte
	Format     string
	SampleRate int
	Languages  []string
}

// DashScopeTranscriber 通过阿里百炼 Paraformer 实时语音识别 WebSocket 转写短音频。
type DashScopeTranscriber struct {
	Endpoint    string
	APIKey      string
	WorkspaceID string
	Model       string
	Timeout     time.Duration
}

// Transcribe 将单声道音频转写为文本。
func (t DashScopeTranscriber) Transcribe(ctx context.Context, req TranscriptionRequest) (string, error) {
	apiKey := strings.TrimSpace(t.APIKey)
	workspaceID := strings.TrimSpace(t.WorkspaceID)
	if apiKey == "" || (workspaceID == "" && strings.TrimSpace(t.Endpoint) == "") {
		return "", fmt.Errorf("请先配置阿里语音识别 API Key 和 Workspace ID")
	}
	if len(req.Audio) == 0 {
		return "", fmt.Errorf("没有收到可识别的语音内容")
	}
	format := strings.TrimSpace(req.Format)
	if format == "" {
		format = "wav"
	}
	sampleRate := req.SampleRate
	if sampleRate <= 0 {
		sampleRate = 16000
	}

	timeout := t.Timeout
	if timeout <= 0 {
		timeout = defaultDashScopeASRTimeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+apiKey)
	headers.Set("user-agent", "nocode-go")
	if workspaceID != "" {
		headers.Set("X-DashScope-WorkSpace", workspaceID)
	}
	conn, _, err := websocket.Dial(callCtx, t.endpoint(), &websocket.DialOptions{HTTPHeader: headers})
	if err != nil {
		return "", fmt.Errorf("连接阿里语音识别服务失败")
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	taskID := uuid.NewString()
	if err := conn.Write(callCtx, websocket.MessageText, mustJSON(dashScopeRunTask(taskID, t.model(), format, sampleRate, req.Languages))); err != nil {
		return "", fmt.Errorf("启动阿里语音识别任务失败")
	}
	if err := waitDashScopeTaskStarted(callCtx, conn); err != nil {
		return "", err
	}
	for offset := 0; offset < len(req.Audio); offset += defaultAudioChunkBytes {
		end := offset + defaultAudioChunkBytes
		if end > len(req.Audio) {
			end = len(req.Audio)
		}
		if err := conn.Write(callCtx, websocket.MessageBinary, req.Audio[offset:end]); err != nil {
			return "", fmt.Errorf("发送语音内容失败")
		}
	}
	if err := conn.Write(callCtx, websocket.MessageText, mustJSON(dashScopeFinishTask(taskID))); err != nil {
		return "", fmt.Errorf("结束阿里语音识别任务失败")
	}

	text, err := collectDashScopeResult(callCtx, conn)
	if err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("没有识别到语音内容")
	}
	return text, nil
}

func (t DashScopeTranscriber) endpoint() string {
	endpoint := strings.TrimSpace(t.Endpoint)
	if endpoint != "" {
		return endpoint
	}
	return fmt.Sprintf("wss://%s.cn-beijing.maas.aliyuncs.com/api-ws/v1/inference", strings.TrimSpace(t.WorkspaceID))
}

func (t DashScopeTranscriber) model() string {
	model := strings.TrimSpace(t.Model)
	if model == "" {
		return defaultDashScopeASRModel
	}
	return model
}

func dashScopeRunTask(taskID string, model string, format string, sampleRate int, languages []string) map[string]any {
	if len(languages) == 0 {
		languages = []string{"zh", "en"}
	}
	return map[string]any{
		"header": map[string]any{
			"action":    "run-task",
			"task_id":   taskID,
			"streaming": "duplex",
		},
		"payload": map[string]any{
			"task_group": "audio",
			"task":       "asr",
			"function":   "recognition",
			"model":      model,
			"parameters": map[string]any{
				"format":                         format,
				"sample_rate":                    sampleRate,
				"language_hints":                 languages,
				"punctuation_prediction_enabled": true,
			},
			"input": map[string]any{},
		},
	}
}

func dashScopeFinishTask(taskID string) map[string]any {
	return map[string]any{
		"header": map[string]any{
			"action":    "finish-task",
			"task_id":   taskID,
			"streaming": "duplex",
		},
		"payload": map[string]any{"input": map[string]any{}},
	}
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

type dashScopeEvent struct {
	Header struct {
		Event        string `json:"event"`
		ErrorCode    string `json:"error_code"`
		ErrorMessage string `json:"error_message"`
	} `json:"header"`
	Payload struct {
		Output struct {
			Sentence struct {
				Text        string `json:"text"`
				Heartbeat   bool   `json:"heartbeat"`
				SentenceEnd bool   `json:"sentence_end"`
			} `json:"sentence"`
		} `json:"output"`
	} `json:"payload"`
}

func readDashScopeEvent(ctx context.Context, conn *websocket.Conn) (dashScopeEvent, error) {
	typ, data, err := conn.Read(ctx)
	if err != nil {
		return dashScopeEvent{}, fmt.Errorf("读取阿里语音识别结果失败")
	}
	if typ != websocket.MessageText {
		return dashScopeEvent{}, nil
	}
	var event dashScopeEvent
	if err := json.Unmarshal(data, &event); err != nil {
		return dashScopeEvent{}, fmt.Errorf("解析阿里语音识别结果失败")
	}
	if event.Header.Event == "task-failed" {
		return dashScopeEvent{}, fmt.Errorf("阿里语音识别任务失败")
	}
	return event, nil
}

func waitDashScopeTaskStarted(ctx context.Context, conn *websocket.Conn) error {
	for {
		event, err := readDashScopeEvent(ctx, conn)
		if err != nil {
			return err
		}
		if event.Header.Event == "task-started" {
			return nil
		}
	}
}

func collectDashScopeResult(ctx context.Context, conn *websocket.Conn) (string, error) {
	parts := []string{}
	lastPartial := ""
	for {
		event, err := readDashScopeEvent(ctx, conn)
		if err != nil {
			return "", err
		}
		switch event.Header.Event {
		case "result-generated":
			sentence := event.Payload.Output.Sentence
			if sentence.Heartbeat {
				continue
			}
			text := strings.TrimSpace(sentence.Text)
			if text == "" {
				continue
			}
			if sentence.SentenceEnd {
				parts = append(parts, text)
				lastPartial = ""
			} else {
				lastPartial = text
			}
		case "task-finished":
			if len(parts) > 0 {
				return strings.Join(parts, ""), nil
			}
			return lastPartial, nil
		}
	}
}
