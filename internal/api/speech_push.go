package api

import (
	"context"
	"encoding/base64"
	"os"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/speech"
)

const pushedSpeechSampleRate = 24000

func (s *Server) pushRunSpeechAudio(ctx context.Context, runID domain.ID) error {
	if s == nil || s.store == nil || s.events == nil {
		return nil
	}
	if !s.textToSpeechPushEnabled(ctx) {
		return nil
	}
	run, err := s.store.GetRun(ctx, runID)
	if err != nil || run.Status != domain.RunCompleted {
		return err
	}
	message, text, ok, err := s.latestAssistantMessageForRun(ctx, run)
	if err != nil || !ok {
		return err
	}
	synthesizer, err := s.audioSynthesizer(ctx)
	if err != nil {
		return s.publishSpeechAudioError(ctx, run, message, err)
	}
	playbackMode := s.textToSpeechPlaybackMode(ctx)
	if err := s.publishSpeechAudio(ctx, domain.EventSpeechAudioStart, run, message, map[string]any{
		"sampleRate":   pushedSpeechSampleRate,
		"channels":     1,
		"playbackMode": string(playbackMode),
	}); err != nil {
		return err
	}
	chunkIndex := 0
	if err := synthesizer.Stream(ctx, speech.SynthesisRequest{Text: text, AgentID: run.AgentID}, func(chunk []byte) error {
		if len(chunk) == 0 {
			return nil
		}
		chunkIndex++
		return s.publishSpeechAudio(ctx, domain.EventSpeechAudioChunk, run, message, map[string]any{
			"audio": base64.StdEncoding.EncodeToString(chunk),
			"index": chunkIndex,
		})
	}); err != nil {
		return s.publishSpeechAudioError(ctx, run, message, err)
	}
	return s.publishSpeechAudio(ctx, domain.EventSpeechAudioDone, run, message, map[string]any{
		"chunks": chunkIndex,
	})
}

func (s *Server) latestAssistantMessageForRun(ctx context.Context, run domain.Run) (domain.Message, string, bool, error) {
	messages, err := s.store.ListMessages(ctx, run.ConversationID)
	if err != nil {
		return domain.Message{}, "", false, err
	}
	for index := len(messages) - 1; index >= 0; index-- {
		message := messages[index]
		text := strings.TrimSpace(contentText(message.Content))
		if message.RunID == run.ID && message.Role == domain.RoleAssistant && text != "" {
			return message, text, true, nil
		}
	}
	return domain.Message{}, "", false, nil
}

func (s *Server) publishSpeechAudioError(ctx context.Context, run domain.Run, message domain.Message, err error) error {
	return s.publishSpeechAudio(ctx, domain.EventSpeechAudioError, run, message, map[string]any{
		"error": safeSpeechSynthesisError(err).Error(),
	})
}

func (s *Server) publishSpeechAudio(ctx context.Context, eventType domain.EventType, run domain.Run, message domain.Message, payload map[string]any) error {
	payload["messageId"] = message.ID
	payload["agentId"] = run.AgentID
	return s.events.PublishLive(ctx, domain.Event{
		ID:             domain.NewID("evt"),
		Type:           eventType,
		RunID:          run.ID,
		ConversationID: run.ConversationID,
		Payload:        payload,
		CreatedAt:      time.Now().UTC(),
	})
}

func (s *Server) textToSpeechPushEnabled(ctx context.Context) bool {
	if s.speechSynthesizer != nil {
		return true
	}
	settings, err := s.store.GetSettings(ctx)
	if err != nil || !settings.TextToSpeech.Enabled {
		return false
	}
	config := settings.TextToSpeech
	apiKey := firstNonEmpty(os.Getenv("NOCODE_TTS_API_KEY"), config.APIKey, os.Getenv("NOCODE_TRANSCRIPTION_API_KEY"), settings.Transcription.APIKey)
	workspaceID := firstNonEmpty(os.Getenv("NOCODE_TTS_WORKSPACE_ID"), config.WorkspaceID, os.Getenv("NOCODE_TRANSCRIPTION_WORKSPACE_ID"), settings.Transcription.WorkspaceID)
	endpoint := firstNonEmpty(os.Getenv("NOCODE_TTS_ENDPOINT"), config.Endpoint)
	return strings.TrimSpace(apiKey) != "" && (strings.TrimSpace(workspaceID) != "" || strings.TrimSpace(endpoint) != "")
}

func (s *Server) textToSpeechPlaybackMode(ctx context.Context) domain.TextToSpeechPlaybackMode {
	if s == nil || s.store == nil {
		return domain.TextToSpeechPlaybackQueue
	}
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return domain.TextToSpeechPlaybackQueue
	}
	return domain.NormalizeTextToSpeechPlaybackMode(settings.TextToSpeech.PlaybackMode)
}
