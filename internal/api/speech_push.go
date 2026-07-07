package api

import (
	"context"
	"encoding/base64"
	"os"
	"regexp"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/speech"
)

const pushedSpeechSampleRate = 24000

var (
	markdownImagePattern           = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	markdownLinkPattern            = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	markdownReferenceLinkPattern   = regexp.MustCompile(`\[([^\]]+)\]\[[^\]]*\]`)
	markdownInlineCodePattern      = regexp.MustCompile("`([^`]+)`")
	markdownAutoURLPattern         = regexp.MustCompile(`<https?://[^>\s]+>`)
	markdownBareURLPattern         = regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+`)
	markdownHeadingPattern         = regexp.MustCompile(`^\s{0,3}#{1,6}\s*`)
	markdownQuotePattern           = regexp.MustCompile(`^\s{0,3}>\s*`)
	markdownListPattern            = regexp.MustCompile(`^\s*(?:[-+*]|\d+[.)])\s+`)
	markdownTaskCheckboxPattern    = regexp.MustCompile(`^\[[ xX]\]\s*`)
	markdownDefinitionLabelPattern = regexp.MustCompile(`^\[[^\]]+\]:\s*\S+.*$`)
)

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
	text = speechReadableTextFromMarkdown(text)
	if text == "" {
		return nil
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

func speechReadableTextFromMarkdown(text string) string {
	text = stripMarkdownFencedCodeBlocks(text)
	text = markdownImagePattern.ReplaceAllString(text, "$1")
	text = markdownLinkPattern.ReplaceAllString(text, "$1")
	text = markdownReferenceLinkPattern.ReplaceAllString(text, "$1")
	text = markdownInlineCodePattern.ReplaceAllString(text, "$1")
	text = markdownAutoURLPattern.ReplaceAllString(text, " ")
	text = markdownBareURLPattern.ReplaceAllString(text, " ")

	lines := strings.Split(text, "\n")
	readable := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || isMarkdownRuleLine(line) || isMarkdownTableSeparatorLine(line) || markdownDefinitionLabelPattern.MatchString(line) {
			continue
		}
		for {
			next := markdownQuotePattern.ReplaceAllString(line, "")
			if next == line {
				break
			}
			line = strings.TrimSpace(next)
		}
		line = markdownHeadingPattern.ReplaceAllString(line, "")
		line = markdownListPattern.ReplaceAllString(line, "")
		line = markdownTaskCheckboxPattern.ReplaceAllString(line, "")
		line = stripMarkdownFormatMarkers(line)
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			readable = append(readable, line)
		}
	}
	return strings.Join(strings.Fields(strings.Join(readable, " ")), " ")
}

func stripMarkdownFencedCodeBlocks(text string) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	inFence := false
	fence := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if inFence {
			if strings.HasPrefix(trimmed, fence) {
				inFence = false
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = true
			fence = trimmed[:3]
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func stripMarkdownFormatMarkers(line string) string {
	replacer := strings.NewReplacer(
		"**", "",
		"__", "",
		"~~", "",
		"`", "",
		"[", "",
		"]", "",
		"(", "",
		")", "",
		"#", "",
		">", "",
		"|", " ",
		"*", "",
		"_", "",
	)
	return strings.TrimSpace(replacer.Replace(line))
}

func isMarkdownRuleLine(line string) bool {
	if len(line) < 3 {
		return false
	}
	hasMarker := false
	for _, char := range line {
		switch char {
		case '-', '*', '_':
			hasMarker = true
		case ' ', '\t':
		default:
			return false
		}
	}
	return hasMarker
}

func isMarkdownTableSeparatorLine(line string) bool {
	if !strings.Contains(line, "|") {
		return false
	}
	hasDash := false
	for _, char := range line {
		switch char {
		case '|', '-', ':', ' ', '\t':
			if char == '-' {
				hasDash = true
			}
		default:
			return false
		}
	}
	return hasDash
}
