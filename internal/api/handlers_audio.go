package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nocode_go/internal/speech"
)

const maxTranscriptionAudioBytes = 8 * 1024 * 1024

type speechTranscriber interface {
	Transcribe(ctx context.Context, request speech.TranscriptionRequest) (string, error)
}

type speechSynthesizer interface {
	Synthesize(ctx context.Context, request speech.SynthesisRequest) (speech.SynthesisResponse, error)
}

type speechStreamSynthesizer interface {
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

func (s *Server) handleAudioSpeech(w http.ResponseWriter, r *http.Request) {
	var req audioSpeechRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请输入要朗读的文字"))
		return
	}
	synthesizer, err := s.audioSynthesizer(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	audio, err := synthesizer.Synthesize(r.Context(), speech.SynthesisRequest{
		Text:         text,
		AgentID:      strings.TrimSpace(req.AgentID),
		Instructions: strings.TrimSpace(req.Instructions),
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, safeSpeechSynthesisError(err))
		return
	}
	contentType := strings.TrimSpace(audio.ContentType)
	if contentType == "" {
		contentType = "audio/mpeg"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(audio.Audio)
}

func (s *Server) handleAudioSpeechStream(w http.ResponseWriter, r *http.Request) {
	var req audioSpeechRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请输入要朗读的文字"))
		return
	}
	synthesizer, err := s.audioSynthesizer(r.Context())
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	streamer, ok := synthesizer.(speechStreamSynthesizer)
	if !ok {
		writeError(w, http.StatusBadRequest, fmt.Errorf("语音实时播放暂时不可用"))
		return
	}
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "audio/pcm")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Audio-Sample-Rate", "24000")
	w.Header().Set("X-Audio-Channels", "1")
	w.WriteHeader(http.StatusOK)
	err = streamer.Stream(r.Context(), speech.SynthesisRequest{
		Text:         text,
		AgentID:      strings.TrimSpace(req.AgentID),
		Instructions: strings.TrimSpace(req.Instructions),
	}, func(chunk []byte) error {
		if len(chunk) == 0 {
			return nil
		}
		if _, err := w.Write(chunk); err != nil {
			return err
		}
		if flusher != nil {
			flusher.Flush()
		}
		return nil
	})
	if err != nil {
		return
	}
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
		Timeout:     30 * time.Second,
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
