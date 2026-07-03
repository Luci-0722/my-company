package speech

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	defaultQwenTTSModel    = "qwen3-tts-flash"
	defaultQwenTTSVoice    = "Cherry"
	defaultQwenTTSLanguage = "Chinese"
	defaultQwenTTSTimeout  = 30 * time.Second
	qwenRealtimeReadLimit  = 4 << 20
)

// SynthesisRequest 描述一次短文本语音合成请求。
type SynthesisRequest struct {
	Text         string
	AgentID      string
	Instructions string
}

type AudioChunkHandler func(chunk []byte) error

// QwenTTSSynthesizer 通过阿里百炼 Qwen TTS 生成短音频。
type QwenTTSSynthesizer struct {
	Endpoint     string
	APIKey       string
	WorkspaceID  string
	Model        string
	Voice        string
	Language     string
	Instructions string
	Timeout      time.Duration
	UserAgent    string
	HTTPClient   *http.Client
}

// Stream 通过 Qwen-TTS Realtime WebSocket 按片段返回 24k 单声道 PCM 音频。
func (s QwenTTSSynthesizer) Stream(ctx context.Context, req SynthesisRequest, handle AudioChunkHandler) error {
	start := time.Now()
	apiKey := strings.TrimSpace(s.APIKey)
	endpoint := s.realtimeEndpoint()
	if apiKey == "" || endpoint == "" {
		return fmt.Errorf("请先配置阿里语音合成 API Key 和 Workspace ID")
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return fmt.Errorf("请输入要朗读的文字")
	}
	if handle == nil {
		return fmt.Errorf("语音播放暂时不可用，请稍后重试")
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = defaultQwenTTSTimeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	logger := slog.Default().With(
		"component", "speech",
		"provider", "qwen-tts-realtime",
		"model", s.realtimeModel(),
		"text_chars", len([]rune(text)),
	)
	logger.Info("实时语音合成开始")

	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+apiKey)
	headers.Set("User-Agent", s.userAgent())
	conn, _, err := websocket.Dial(callCtx, endpoint, &websocket.DialOptions{HTTPHeader: headers})
	if err != nil {
		logger.Warn("实时语音合成连接失败", "duration_ms", time.Since(start).Milliseconds(), "error", err)
		return fmt.Errorf("连接阿里实时语音合成服务失败")
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	// 阿里实时 TTS 会把较长音频片段放在单条 JSON delta 中，默认 32KB 上限不够。
	conn.SetReadLimit(qwenRealtimeReadLimit)

	if err := waitQwenRealtimeEvent(callCtx, conn, "session.created"); err != nil {
		logger.Warn("实时语音合成等待会话创建失败", "duration_ms", time.Since(start).Milliseconds(), "error", err)
		return err
	}
	logger.Info("实时语音合成会话已创建", "duration_ms", time.Since(start).Milliseconds())
	if err := wsjson.Write(callCtx, conn, qwenRealtimeUpdateSession(s.voice(), s.language(), realtimeInstructions(s.realtimeModel(), firstNonEmpty(req.Instructions, s.Instructions)))); err != nil {
		return fmt.Errorf("配置阿里实时语音合成会话失败")
	}
	if err := waitQwenRealtimeEvent(callCtx, conn, "session.updated"); err != nil {
		logger.Warn("实时语音合成等待会话更新失败", "duration_ms", time.Since(start).Milliseconds(), "error", err)
		return err
	}
	logger.Info("实时语音合成会话已更新", "duration_ms", time.Since(start).Milliseconds())
	if err := wsjson.Write(callCtx, conn, map[string]any{"type": "input_text_buffer.append", "text": text}); err != nil {
		return fmt.Errorf("发送语音合成文本失败")
	}
	if err := wsjson.Write(callCtx, conn, map[string]any{"type": "input_text_buffer.commit"}); err != nil {
		return fmt.Errorf("提交语音合成文本失败")
	}
	logger.Info("实时语音合成文本已提交", "duration_ms", time.Since(start).Milliseconds())
	if err := collectQwenRealtimeAudio(callCtx, conn, handle, logger, start); err != nil {
		logger.Warn("实时语音合成音频接收失败", "duration_ms", time.Since(start).Milliseconds(), "error", err)
		return err
	}
	if err := wsjson.Write(callCtx, conn, map[string]any{"type": "session.finish"}); err != nil {
		return fmt.Errorf("结束实时语音合成会话失败")
	}
	if err := waitQwenRealtimeEvent(callCtx, conn, "session.finished"); err != nil {
		logger.Warn("实时语音合成等待会话结束失败", "duration_ms", time.Since(start).Milliseconds(), "error", err)
		return err
	}
	logger.Info("实时语音合成完成", "duration_ms", time.Since(start).Milliseconds())
	return nil
}

func (s QwenTTSSynthesizer) model() string {
	if model := strings.TrimSpace(s.Model); model != "" {
		return model
	}
	return defaultQwenTTSModel
}

func (s QwenTTSSynthesizer) voice() string {
	if voice := strings.TrimSpace(s.Voice); voice != "" {
		return voice
	}
	return defaultQwenTTSVoice
}

func (s QwenTTSSynthesizer) language() string {
	if language := strings.TrimSpace(s.Language); language != "" {
		return language
	}
	return defaultQwenTTSLanguage
}

func (s QwenTTSSynthesizer) realtimeEndpoint() string {
	endpoint := strings.TrimSpace(s.Endpoint)
	if strings.HasPrefix(endpoint, "ws://") || strings.HasPrefix(endpoint, "wss://") {
		if strings.Contains(endpoint, "model=") {
			return endpoint
		}
		separator := "?"
		if strings.Contains(endpoint, "?") {
			separator = "&"
		}
		return endpoint + separator + "model=" + url.QueryEscape(s.realtimeModel())
	}
	workspaceID := strings.TrimSpace(s.WorkspaceID)
	if workspaceID == "" {
		return ""
	}
	return fmt.Sprintf("wss://%s.cn-beijing.maas.aliyuncs.com/api-ws/v1/realtime?model=%s", workspaceID, url.QueryEscape(s.realtimeModel()))
}

func (s QwenTTSSynthesizer) realtimeModel() string {
	model := s.model()
	if strings.HasSuffix(model, "-realtime") {
		return model
	}
	return model + "-realtime"
}

func (s QwenTTSSynthesizer) userAgent() string {
	if userAgent := strings.TrimSpace(s.UserAgent); userAgent != "" {
		return userAgent
	}
	return "nocode-go"
}

type qwenRealtimeEvent struct {
	Type  string `json:"type"`
	Delta string `json:"delta"`
	Error struct {
		Message string `json:"message"`
		Code    string `json:"code"`
		Type    string `json:"type"`
		Param   string `json:"param"`
	} `json:"error"`
}

func qwenRealtimeUpdateSession(voice string, language string, instructions string) map[string]any {
	session := map[string]any{
		"mode":            "commit",
		"voice":           voice,
		"language_type":   language,
		"response_format": "pcm",
		"sample_rate":     24000,
	}
	if strings.TrimSpace(instructions) != "" {
		session["instructions"] = strings.TrimSpace(instructions)
	}
	return map[string]any{
		"type":    "session.update",
		"session": session,
	}
}

func realtimeInstructions(model string, instructions string) string {
	if strings.Contains(model, "instruct") {
		return instructions
	}
	return ""
}

func waitQwenRealtimeEvent(ctx context.Context, conn *websocket.Conn, eventType string) error {
	for {
		var event qwenRealtimeEvent
		if err := wsjson.Read(ctx, conn, &event); err != nil {
			return fmt.Errorf("读取阿里实时语音合成结果失败: %w", err)
		}
		if event.Type == "error" {
			return event.err()
		}
		if event.Type == eventType {
			return nil
		}
	}
}

func (e qwenRealtimeEvent) err() error {
	parts := []string{}
	if code := strings.TrimSpace(e.Error.Code); code != "" {
		parts = append(parts, code)
	}
	if message := strings.TrimSpace(e.Error.Message); message != "" {
		parts = append(parts, message)
	}
	if eventType := strings.TrimSpace(e.Error.Type); eventType != "" {
		parts = append(parts, eventType)
	}
	if param := strings.TrimSpace(e.Error.Param); param != "" {
		parts = append(parts, param)
	}
	if len(parts) == 0 {
		return fmt.Errorf("阿里实时语音合成任务失败")
	}
	return fmt.Errorf("阿里实时语音合成任务失败: %s", strings.Join(parts, " | "))
}

func collectQwenRealtimeAudio(ctx context.Context, conn *websocket.Conn, handle AudioChunkHandler, logger *slog.Logger, start time.Time) error {
	gotAudio := false
	chunks := 0
	bytesTotal := 0
	for {
		var event qwenRealtimeEvent
		if err := wsjson.Read(ctx, conn, &event); err != nil {
			return fmt.Errorf("读取阿里实时语音合成结果失败: %w", err)
		}
		switch event.Type {
		case "error":
			return event.err()
		case "response.audio.delta":
			chunk, err := base64.StdEncoding.DecodeString(event.Delta)
			if err != nil || len(chunk) == 0 {
				return fmt.Errorf("解析阿里实时语音合成音频失败")
			}
			chunks += 1
			bytesTotal += len(chunk)
			gotAudio = true
			if chunks == 1 {
				logger.Info("实时语音合成收到首个音频片段",
					"duration_ms", time.Since(start).Milliseconds(),
					"chunk_bytes", len(chunk),
				)
			}
			if err := handle(chunk); err != nil {
				return err
			}
		case "response.done":
			if !gotAudio {
				return fmt.Errorf("阿里实时语音合成没有返回音频")
			}
			logger.Info("实时语音合成音频接收完成",
				"duration_ms", time.Since(start).Milliseconds(),
				"chunks", chunks,
				"bytes", bytesTotal,
			)
			return nil
		}
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
