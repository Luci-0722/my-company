package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"nocode_go/internal/audioio"
	"nocode_go/internal/domain"
	"nocode_go/internal/speaking"
	"nocode_go/internal/speech"
)

const (
	// SpeakTextToolName 是显式向本机输出声卡说话的工具名。
	SpeakTextToolName = "speak_text"

	maxSpeakTextCharacters = 500
)

type speakTextService interface {
	Speak(ctx context.Context, request speaking.Request) (speaking.Result, error)
}

var defaultSpeakTextServiceValue = &speaking.Service{
	Devices: audioio.Catalog{},
	Player:  speaking.FFmpegPlayer{},
}

// SpeakTextTool 把指定文字合成为语音并输出到绑定声卡。
type SpeakTextTool struct {
	Service speakTextService
}

func (SpeakTextTool) Spec() Spec {
	return Spec{
		Name:           SpeakTextToolName,
		Description:    "把指定文字合成为语音，并播放到语音设置中选定的输出设备。该工具只播放本次传入的文字，与办公室默认播报开关和播放方式无关。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"text": map[string]any{
				"type":        "string",
				"description": "要通过输出声卡说出的文字，最多 500 个字符。",
				"maxLength":   maxSpeakTextCharacters,
			},
		}, []string{"text"}),
	}
}

func (t SpeakTextTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	text := strings.TrimSpace(stringArg(exec.Call.Arguments, "text"))
	if text == "" {
		return speakTextToolError(exec.Call, "请提供要说出的文字。"), nil
	}
	characters := len([]rune(text))
	if characters > maxSpeakTextCharacters {
		return speakTextToolError(exec.Call, "一次最多说 500 个字符，请拆分后重试。"), nil
	}
	request, err := configuredSpeakTextRequest(ctx, exec, text)
	if err != nil {
		return speakTextToolError(exec.Call, err.Error()), nil
	}
	service := t.Service
	if service == nil {
		service = defaultSpeakTextServiceValue
	}
	result, err := service.Speak(ctx, request)
	if err != nil {
		return speakTextToolError(exec.Call, safeSpeakTextError(err)), nil
	}
	deviceName := strings.TrimSpace(result.DeviceName)
	if deviceName == "" {
		deviceName = "系统默认输出"
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    fmt.Sprintf("已播放完成：输出设备=%s，字符数=%d。", deviceName, result.Characters),
	}, nil
}

func configuredSpeakTextRequest(ctx context.Context, exec Execution, text string) (speaking.Request, error) {
	if exec.Store == nil {
		return speaking.Request{}, fmt.Errorf("说话工具没有可用的设置存储")
	}
	settings, err := exec.Store.GetSettings(ctx)
	if err != nil {
		return speaking.Request{}, fmt.Errorf("读取语音合成配置失败")
	}
	config := settings.TextToSpeech
	apiKey := firstSpeakTextValue(
		os.Getenv("NOCODE_TTS_API_KEY"),
		config.APIKey,
		os.Getenv("NOCODE_TRANSCRIPTION_API_KEY"),
		settings.Transcription.APIKey,
	)
	workspaceID := firstSpeakTextValue(
		os.Getenv("NOCODE_TTS_WORKSPACE_ID"),
		config.WorkspaceID,
		os.Getenv("NOCODE_TRANSCRIPTION_WORKSPACE_ID"),
		settings.Transcription.WorkspaceID,
	)
	endpoint := firstSpeakTextValue(os.Getenv("NOCODE_TTS_ENDPOINT"), config.Endpoint)
	if strings.TrimSpace(apiKey) == "" || (strings.TrimSpace(workspaceID) == "" && strings.TrimSpace(endpoint) == "") {
		return speaking.Request{}, fmt.Errorf("请先配置阿里语音合成 API Key 和 Workspace ID")
	}
	return speaking.Request{
		Text:           text,
		AgentID:        exec.AgentConfig.ID,
		OutputDeviceID: strings.TrimSpace(settings.AudioRouting.SpeakOutputDeviceID),
		Synthesizer: speech.QwenTTSSynthesizer{
			Endpoint:     endpoint,
			APIKey:       apiKey,
			WorkspaceID:  workspaceID,
			Model:        firstSpeakTextValue(os.Getenv("NOCODE_TTS_MODEL"), config.Model),
			Voice:        firstSpeakTextValue(os.Getenv("NOCODE_TTS_VOICE"), config.Voice),
			Language:     firstSpeakTextValue(os.Getenv("NOCODE_TTS_LANGUAGE"), config.Language),
			Instructions: config.Instructions,
			Timeout:      30 * time.Second,
		},
	}, nil
}

func safeSpeakTextError(err error) string {
	switch {
	case errors.Is(err, audioio.ErrDeviceNotFound):
		return "已选择的语音输出设备当前不可用，请在语音设置中重新选择。"
	case errors.Is(err, audioio.ErrFFmpegNotFound):
		return "没有找到 FFmpeg，请先安装或配置 FFmpeg。"
	case errors.Is(err, speaking.ErrSynthesisFailed):
		return "文字转语音失败，请稍后重试。"
	case errors.Is(err, speaking.ErrPlaybackFailed):
		return "语音输出失败，请检查输出设备后重试。"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "本次说话已取消。"
	default:
		return "文字转语音或播放失败，请稍后重试。"
	}
}

func speakTextToolError(call domain.ToolCall, message string) domain.ToolResult {
	return domain.ToolResult{
		ToolCallID: call.ID,
		Name:       call.Name,
		Content:    strings.TrimSpace(message),
		IsError:    true,
	}
}

func firstSpeakTextValue(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
