package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/coder/websocket"
	"nocode_go/internal/speech"
)

const maxTranscriptionAudioBytes = 8 * 1024 * 1024

type speechTranscriber interface {
	Transcribe(ctx context.Context, request speech.TranscriptionRequest) (string, error)
}

type streamingSpeechTranscriber interface {
	StreamTranscribe(ctx context.Context, request speech.StreamingTranscriptionRequest, handle speech.TranscriptionUpdateHandler) (string, error)
}

type speechSynthesizer interface {
	Stream(ctx context.Context, request speech.SynthesisRequest, handle speech.AudioChunkHandler) error
}

func (s *Server) handleAudioTranscription(w http.ResponseWriter, r *http.Request) {
	audio, filename, err := readTranscriptionAudio(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	transcriber, err := s.audioTranscriber(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	text, err := transcriber.Transcribe(r.Context(), speech.TranscriptionRequest{
		Audio:      audio,
		Format:     audioFormatFromFilename(filename),
		SampleRate: 16000,
		Languages:  []string{"zh", "en"},
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, safeTranscriptionError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": strings.TrimSpace(text)})
}

type browserTranscriptionCommand struct {
	Type string `json:"type"`
}

// streamingTranscriptionAcceptOptions 为实时语音转写 WebSocket 选择来源校验策略。
//
// 该端点只监听回环地址，且仅返回客户端自行上传音频的转写结果，不返回任何用户数据。
// 主程序前端同源访问；桌宠作为独立 Wails sidecar 使用自定义 wails:// 方案加载页面，
// 跨源连接时 WebKit 会携带 wails://localhost（macOS）、http(s)://wails.localhost（Windows/Android）
// 或 opaque 的 "null" Origin。这里对上述可信来源显式放行，其余来源仍走库的默认同源校验被拒绝。
func streamingTranscriptionAcceptOptions(r *http.Request) *websocket.AcceptOptions {
	origin := strings.ToLower(strings.TrimSpace(r.Header.Get("Origin")))
	if origin == "" {
		return nil
	}
	switch origin {
	case "wails://localhost", "http://wails.localhost", "https://wails.localhost", "null":
		return &websocket.AcceptOptions{InsecureSkipVerify: true}
	default:
		return nil
	}
}

type browserTranscriptionMessage struct {
	messageType websocket.MessageType
	data        []byte
	err         error
}

type browserTranscriptionResult struct {
	text string
	err  error
}

func (s *Server) handleStreamingAudioTranscription(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, streamingTranscriptionAcceptOptions(r))
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	transcriber, err := s.audioTranscriber(ctx)
	if err != nil {
		_ = writeBrowserTranscriptionEvent(ctx, conn, "error", "", safeTranscriptionError(err).Error(), false)
		return
	}
	streaming, ok := transcriber.(streamingSpeechTranscriber)
	if !ok {
		_ = writeBrowserTranscriptionEvent(ctx, conn, "error", "", "当前语音识别服务不支持实时转写", false)
		return
	}

	audio := make(chan []byte, 24)
	audioClosed := false
	closeAudio := func() {
		if audioClosed {
			return
		}
		audioClosed = true
		close(audio)
	}
	defer closeAudio()

	incoming := make(chan browserTranscriptionMessage, 1)
	go func() {
		for {
			messageType, data, readErr := conn.Read(ctx)
			select {
			case incoming <- browserTranscriptionMessage{messageType: messageType, data: data, err: readErr}:
			case <-ctx.Done():
				return
			}
			if readErr != nil {
				return
			}
		}
	}()

	streamDone := make(chan browserTranscriptionResult, 1)
	go func() {
		text, streamErr := streaming.StreamTranscribe(ctx, speech.StreamingTranscriptionRequest{
			Audio:      audio,
			Format:     "pcm",
			SampleRate: 16000,
			Languages:  []string{"zh", "en"},
		}, func(update speech.TranscriptionUpdate) error {
			return writeBrowserTranscriptionEvent(ctx, conn, "transcript", update.Text, "", update.Final)
		})
		streamDone <- browserTranscriptionResult{text: text, err: streamErr}
	}()

	stopping := false
	for {
		select {
		case result := <-streamDone:
			if result.err != nil {
				_ = writeBrowserTranscriptionEvent(ctx, conn, "error", "", safeTranscriptionError(result.err).Error(), false)
				return
			}
			if !stopping {
				_ = writeBrowserTranscriptionEvent(ctx, conn, "error", "", "实时语音连接已结束，请重试", false)
				return
			}
			_ = writeBrowserTranscriptionEvent(ctx, conn, "done", strings.TrimSpace(result.text), "", true)
			_ = conn.Close(websocket.StatusNormalClosure, "")
			return
		case message := <-incoming:
			if message.err != nil {
				return
			}
			switch message.messageType {
			case websocket.MessageBinary:
				if stopping || len(message.data) == 0 {
					continue
				}
				select {
				case audio <- append([]byte(nil), message.data...):
				case <-ctx.Done():
					return
				}
			case websocket.MessageText:
				var command browserTranscriptionCommand
				if json.Unmarshal(message.data, &command) != nil {
					continue
				}
				switch command.Type {
				case "stop":
					if !stopping {
						stopping = true
						closeAudio()
					}
				case "cancel":
					cancel()
					return
				}
			}
		}
	}
}

func writeBrowserTranscriptionEvent(ctx context.Context, conn *websocket.Conn, eventType string, text string, message string, final bool) error {
	payload, err := json.Marshal(map[string]any{
		"type":    eventType,
		"text":    text,
		"message": message,
		"final":   final,
	})
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, payload)
}

func readTranscriptionAudio(w http.ResponseWriter, r *http.Request) ([]byte, string, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxTranscriptionAudioBytes+1024)
	if err := r.ParseMultipartForm(maxTranscriptionAudioBytes + 1024); err != nil {
		return nil, "", fmt.Errorf("语音文件过大或表单格式不正确")
	}
	file, header, err := r.FormFile("audio")
	if err != nil {
		return nil, "", fmt.Errorf("请选择要转写的语音")
	}
	defer file.Close()
	audio, err := io.ReadAll(io.LimitReader(file, maxTranscriptionAudioBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取语音文件失败")
	}
	if len(audio) == 0 {
		return nil, "", fmt.Errorf("请选择要转写的语音")
	}
	if len(audio) > maxTranscriptionAudioBytes {
		return nil, "", fmt.Errorf("语音文件不能超过 8MB")
	}
	filename := ""
	if header != nil {
		filename = header.Filename
	}
	return audio, filename, nil
}

func (s *Server) audioTranscriber(ctx context.Context) (speechTranscriber, error) {
	if s.speechTranscriber != nil {
		return s.speechTranscriber, nil
	}
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取语音识别配置失败")
	}
	config := settings.Transcription
	apiKey := firstNonEmpty(os.Getenv("NOCODE_TRANSCRIPTION_API_KEY"), config.APIKey)
	workspaceID := firstNonEmpty(os.Getenv("NOCODE_TRANSCRIPTION_WORKSPACE_ID"), config.WorkspaceID)
	model := firstNonEmpty(os.Getenv("NOCODE_TRANSCRIPTION_MODEL"), config.Model)
	endpoint := firstNonEmpty(os.Getenv("NOCODE_TRANSCRIPTION_ENDPOINT"), config.Endpoint)
	if strings.TrimSpace(apiKey) == "" || (strings.TrimSpace(workspaceID) == "" && strings.TrimSpace(endpoint) == "") {
		return nil, fmt.Errorf("请先配置阿里语音识别 API Key 和 Workspace ID")
	}
	return speech.DashScopeTranscriber{
		Endpoint:    endpoint,
		APIKey:      apiKey,
		WorkspaceID: workspaceID,
		Model:       model,
		Timeout:     60 * time.Second,
	}, nil
}

func (s *Server) audioSynthesizer(ctx context.Context) (speechSynthesizer, error) {
	if s.speechSynthesizer != nil {
		return s.speechSynthesizer, nil
	}
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取语音合成配置失败")
	}
	config := settings.TextToSpeech
	apiKey := firstNonEmpty(os.Getenv("NOCODE_TTS_API_KEY"), config.APIKey, os.Getenv("NOCODE_TRANSCRIPTION_API_KEY"), settings.Transcription.APIKey)
	workspaceID := firstNonEmpty(os.Getenv("NOCODE_TTS_WORKSPACE_ID"), config.WorkspaceID, os.Getenv("NOCODE_TRANSCRIPTION_WORKSPACE_ID"), settings.Transcription.WorkspaceID)
	model := firstNonEmpty(os.Getenv("NOCODE_TTS_MODEL"), config.Model)
	endpoint := firstNonEmpty(os.Getenv("NOCODE_TTS_ENDPOINT"), config.Endpoint)
	if strings.TrimSpace(apiKey) == "" || (strings.TrimSpace(workspaceID) == "" && strings.TrimSpace(endpoint) == "") {
		return nil, fmt.Errorf("请先配置阿里语音合成 API Key 和 Workspace ID")
	}
	return speech.QwenTTSSynthesizer{
		Endpoint:     endpoint,
		APIKey:       apiKey,
		WorkspaceID:  workspaceID,
		Model:        model,
		Voice:        firstNonEmpty(os.Getenv("NOCODE_TTS_VOICE"), config.Voice),
		Language:     firstNonEmpty(os.Getenv("NOCODE_TTS_LANGUAGE"), config.Language),
		Instructions: config.Instructions,
		Timeout:      30 * time.Second,
	}, nil
}

func audioFormatFromFilename(filename string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), ".")) {
	case "wav":
		return "wav"
	case "mp3":
		return "mp3"
	case "aac":
		return "aac"
	case "amr":
		return "amr"
	case "opus":
		return "opus"
	case "speex":
		return "speex"
	default:
		return "wav"
	}
}

func safeTranscriptionError(err error) error {
	message := strings.TrimSpace(err.Error())
	if message == "" {
		return fmt.Errorf("语音转文字失败，请稍后重试")
	}
	if strings.Contains(message, "请先配置") || strings.Contains(message, "没有识别到") || strings.Contains(message, "没有收到") {
		return errors.New(message)
	}
	return fmt.Errorf("语音转文字失败，请稍后重试")
}

func safeSpeechSynthesisError(err error) error {
	message := strings.TrimSpace(err.Error())
	if message == "" {
		return fmt.Errorf("文字转语音失败，请稍后重试")
	}
	if strings.Contains(message, "请先配置") || strings.Contains(message, "请输入要朗读") {
		return errors.New(message)
	}
	return fmt.Errorf("文字转语音失败，请稍后重试")
}
