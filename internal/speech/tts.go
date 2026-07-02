package speech

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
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
)

// SynthesisRequest 描述一次短文本语音合成请求。
type SynthesisRequest struct {
	Text         string
	AgentID      string
	Instructions string
}

// SynthesisResponse 保存语音合成后的音频内容。
type SynthesisResponse struct {
	Audio       []byte
	ContentType string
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

// Synthesize 将文本合成为音频字节。
func (s QwenTTSSynthesizer) Synthesize(ctx context.Context, req SynthesisRequest) (SynthesisResponse, error) {
	apiKey := strings.TrimSpace(s.APIKey)
	endpoint := strings.TrimRight(strings.TrimSpace(s.Endpoint), "/")
	workspaceID := strings.TrimSpace(s.WorkspaceID)
	if apiKey == "" || (endpoint == "" && workspaceID == "") {
		return SynthesisResponse{}, fmt.Errorf("请先配置阿里语音合成 API Key 和 Workspace ID")
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return SynthesisResponse{}, fmt.Errorf("请输入要朗读的文字")
	}
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://%s.cn-beijing.maas.aliyuncs.com/api/v1", workspaceID)
	}

	timeout := s.Timeout
	if timeout <= 0 {
		timeout = defaultQwenTTSTimeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	audio, audioURL, err := s.requestAudio(callCtx, endpoint, apiKey, text, firstNonEmpty(req.Instructions, s.Instructions))
	if err != nil {
		return SynthesisResponse{}, err
	}
	if len(audio.Audio) > 0 {
		return audio, nil
	}
	return s.downloadAudio(callCtx, audioURL)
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
		logger.Warn("实时语音合成连接失败", "duration_ms", time.Since(start).Milliseconds())
		return fmt.Errorf("连接阿里实时语音合成服务失败")
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	if err := waitQwenRealtimeEvent(callCtx, conn, "session.created"); err != nil {
		logger.Warn("实时语音合成等待会话创建失败", "duration_ms", time.Since(start).Milliseconds())
		return err
	}
	logger.Info("实时语音合成会话已创建", "duration_ms", time.Since(start).Milliseconds())
	if err := wsjson.Write(callCtx, conn, qwenRealtimeUpdateSession(s.voice(), s.language(), realtimeInstructions(s.realtimeModel(), firstNonEmpty(req.Instructions, s.Instructions)))); err != nil {
		return fmt.Errorf("配置阿里实时语音合成会话失败")
	}
	if err := waitQwenRealtimeEvent(callCtx, conn, "session.updated"); err != nil {
		logger.Warn("实时语音合成等待会话更新失败", "duration_ms", time.Since(start).Milliseconds())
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
		logger.Warn("实时语音合成音频接收失败", "duration_ms", time.Since(start).Milliseconds())
		return err
	}
	if err := wsjson.Write(callCtx, conn, map[string]any{"type": "session.finish"}); err != nil {
		return fmt.Errorf("结束实时语音合成会话失败")
	}
	if err := waitQwenRealtimeEvent(callCtx, conn, "session.finished"); err != nil {
		logger.Warn("实时语音合成等待会话结束失败", "duration_ms", time.Since(start).Milliseconds())
		return err
	}
	logger.Info("实时语音合成完成", "duration_ms", time.Since(start).Milliseconds())
	return nil
}

func (s QwenTTSSynthesizer) requestAudio(ctx context.Context, endpoint string, apiKey string, text string, instructions string) (SynthesisResponse, string, error) {
	payload := map[string]any{
		"model": s.model(),
		"input": map[string]any{
			"text":          text,
			"voice":         s.voice(),
			"language_type": s.language(),
		},
	}
	if trimmed := strings.TrimSpace(instructions); trimmed != "" {
		payload["input"].(map[string]any)["instructions"] = trimmed
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return SynthesisResponse{}, "", fmt.Errorf("生成语音合成请求失败")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/services/aigc/multimodal-generation/generation", bytes.NewReader(body))
	if err != nil {
		return SynthesisResponse{}, "", fmt.Errorf("生成语音合成请求失败")
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", s.userAgent())
	request.Header.Set("X-DashScope-SSE", "enable")

	response, err := s.httpClient().Do(request)
	if err != nil {
		return SynthesisResponse{}, "", fmt.Errorf("连接阿里语音合成服务失败")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return SynthesisResponse{}, "", fmt.Errorf("阿里语音合成服务返回失败")
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, 16*1024*1024))
	if err != nil {
		return SynthesisResponse{}, "", fmt.Errorf("读取阿里语音合成结果失败")
	}
	if bytes.Contains(data, []byte("data:")) {
		return parseQwenTTSStream(data)
	}
	var result qwenTTSResponse
	if err := json.Unmarshal(data, &result); err != nil {
		return SynthesisResponse{}, "", fmt.Errorf("解析阿里语音合成结果失败")
	}
	if result.Output.Audio.Data != "" {
		audio, err := base64.StdEncoding.DecodeString(result.Output.Audio.Data)
		if err != nil || len(audio) == 0 {
			return SynthesisResponse{}, "", fmt.Errorf("解析阿里语音合成音频失败")
		}
		return SynthesisResponse{Audio: audio, ContentType: "audio/wav"}, "", nil
	}
	if result.Output.Audio.URL == "" {
		return SynthesisResponse{}, "", fmt.Errorf("阿里语音合成没有返回音频")
	}
	return SynthesisResponse{}, result.Output.Audio.URL, nil
}

func (s QwenTTSSynthesizer) downloadAudio(ctx context.Context, audioURL string) (SynthesisResponse, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, audioURL, nil)
	if err != nil {
		return SynthesisResponse{}, fmt.Errorf("读取语音合成音频失败")
	}
	request.Header.Set("User-Agent", s.userAgent())
	response, err := s.httpClient().Do(request)
	if err != nil {
		return SynthesisResponse{}, fmt.Errorf("下载语音合成音频失败")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return SynthesisResponse{}, fmt.Errorf("下载语音合成音频失败")
	}
	audio, err := io.ReadAll(io.LimitReader(response.Body, 16*1024*1024))
	if err != nil || len(audio) == 0 {
		return SynthesisResponse{}, fmt.Errorf("读取语音合成音频失败")
	}
	contentType := strings.TrimSpace(response.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = "audio/mpeg"
	}
	return SynthesisResponse{Audio: audio, ContentType: contentType}, nil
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

func (s QwenTTSSynthesizer) httpClient() *http.Client {
	if s.HTTPClient != nil {
		return s.HTTPClient
	}
	return http.DefaultClient
}

type qwenTTSResponse struct {
	Output struct {
		Audio struct {
			Data string `json:"data"`
			URL  string `json:"url"`
		} `json:"audio"`
	} `json:"output"`
}

type qwenRealtimeEvent struct {
	Type  string `json:"type"`
	Delta string `json:"delta"`
	Error struct {
		Message string `json:"message"`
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
			return fmt.Errorf("读取阿里实时语音合成结果失败")
		}
		if event.Type == "error" {
			return fmt.Errorf("阿里实时语音合成任务失败")
		}
		if event.Type == eventType {
			return nil
		}
	}
}

func collectQwenRealtimeAudio(ctx context.Context, conn *websocket.Conn, handle AudioChunkHandler, logger *slog.Logger, start time.Time) error {
	gotAudio := false
	chunks := 0
	bytesTotal := 0
	for {
		var event qwenRealtimeEvent
		if err := wsjson.Read(ctx, conn, &event); err != nil {
			return fmt.Errorf("读取阿里实时语音合成结果失败")
		}
		switch event.Type {
		case "error":
			return fmt.Errorf("阿里实时语音合成任务失败")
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

func parseQwenTTSStream(data []byte) (SynthesisResponse, string, error) {
	var audio bytes.Buffer
	audioURL := ""
	for _, rawLine := range bytes.Split(data, []byte("\n")) {
		line := bytes.TrimSpace(rawLine)
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		payload := strings.TrimSpace(string(bytes.TrimPrefix(line, []byte("data:"))))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var result qwenTTSResponse
		if err := json.Unmarshal([]byte(payload), &result); err != nil {
			return SynthesisResponse{}, "", fmt.Errorf("解析阿里语音合成结果失败")
		}
		if result.Output.Audio.Data != "" {
			chunk, err := base64.StdEncoding.DecodeString(result.Output.Audio.Data)
			if err != nil {
				return SynthesisResponse{}, "", fmt.Errorf("解析阿里语音合成音频失败")
			}
			audio.Write(chunk)
		}
		if result.Output.Audio.URL != "" {
			audioURL = result.Output.Audio.URL
		}
	}
	if audio.Len() > 0 {
		return SynthesisResponse{Audio: audio.Bytes(), ContentType: "audio/wav"}, "", nil
	}
	if audioURL != "" {
		return SynthesisResponse{}, audioURL, nil
	}
	return SynthesisResponse{}, "", fmt.Errorf("阿里语音合成没有返回音频")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
