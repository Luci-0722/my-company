package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
	"nocode_go/internal/toolcatalog"
)

func readJSON(r *http.Request, out any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(out)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func writeSSE(w http.ResponseWriter, event domain.Event) {
	payload := agentEventPayload(event)
	data, _ := json.Marshal(payload)
	eventName := event.Type
	if compatType, ok := payload["type"].(domain.EventType); ok {
		eventName = compatType
	} else if compatType, ok := payload["type"].(string); ok {
		eventName = domain.EventType(compatType)
	}
	fmt.Fprintf(w, "event: %s\n", eventName)
	if event.Sequence > 0 {
		fmt.Fprintf(w, "id: %d\n", event.Sequence)
	}
	fmt.Fprintf(w, "data: %s\n\n", data)
}

func conversationPayload(conversation domain.Conversation) map[string]any {
	participants := conversation.Participants
	if participants == nil {
		participants = []domain.ConversationAgent{}
	}
	return map[string]any{
		"id":              conversation.ID,
		"groupId":         conversation.GroupID,
		"teamId":          conversation.TeamID,
		"kind":            conversation.Kind,
		"title":           conversation.Title,
		"nameSource":      conversation.NameSource,
		"threadId":        conversation.ThreadID,
		"team":            conversation.Team,
		"defaultAgentId":  conversationDefaultAgentID(conversation),
		"workspacePath":   conversation.WorkspacePath,
		"workspaceRoots":  conversation.WorkspaceRoots,
		"sidebarOrder":    conversation.SidebarOrder,
		"archivedAt":      conversation.ArchivedAt,
		"reasoningEffort": conversation.ReasoningEffort,
		"participants":    participants,
		"agents":          participants,
		"createdAt":       conversation.CreatedAt,
		"updatedAt":       conversation.UpdatedAt,
	}
}

func conversationTurnPagePayload(conversation domain.Conversation, page store.ConversationTurnPage) map[string]any {
	turnPayloads := make([]map[string]any, 0, len(page.Turns))
	for _, snapshot := range page.Turns {
		eventsByRun := make(map[domain.ID][]domain.Event)
		itemPayloads := make([]map[string]any, 0, len(snapshot.Items))
		for _, item := range snapshot.Items {
			payload := map[string]any{
				"id": item.ID, "sequence": item.Sequence, "kind": item.Kind,
				"turnId": item.TurnID, "runId": emptyIDAsNil(item.RunID), "agentId": item.AgentID, "createdAt": item.CreatedAt,
			}
			switch item.Kind {
			case domain.ConversationItemMessage:
				if item.Message != nil {
					payload["message"] = messagePayload(*item.Message)
				}
			case domain.ConversationItemNotice:
				payload["notice"] = item.Notice
			case domain.ConversationItemEvent:
				if item.Event != nil {
					payload["event"] = agentEventPayload(*item.Event)
					eventsByRun[item.Event.RunID] = append(eventsByRun[item.Event.RunID], *item.Event)
				}
			}
			itemPayloads = append(itemPayloads, payload)
		}
		runPayloads := make([]map[string]any, 0, len(snapshot.Runs))
		for _, run := range snapshot.Runs {
			runPayloads = append(runPayloads, runSnapshotPayload(run, eventsByRun[run.ID]))
		}
		turnPayloads = append(turnPayloads, map[string]any{
			"id": snapshot.Turn.ID, "conversationId": snapshot.Turn.ConversationID, "agentId": snapshot.Turn.AgentID,
			"triggerMessageId": snapshot.Turn.TriggerMessageID, "source": snapshot.Turn.Source, "status": snapshot.Turn.Status,
			"createdAt": snapshot.Turn.CreatedAt, "startedAt": snapshot.Turn.StartedAt, "finishedAt": snapshot.Turn.FinishedAt,
			"error": snapshot.Turn.Error, "runs": runPayloads, "items": itemPayloads,
		})
	}
	return map[string]any{
		"conversation": conversationPayload(conversation),
		"turns":        turnPayloads,
		"eventCursor":  page.EventCursor,
		"pageInfo": map[string]any{
			"oldestCursor":  page.PageInfo.OldestCursor,
			"newestCursor":  page.PageInfo.NewestCursor,
			"hasMoreBefore": page.PageInfo.HasMoreBefore,
			"turnLimit":     page.PageInfo.TurnLimit,
		},
	}
}

func messagePayload(message domain.Message) map[string]any {
	return map[string]any{
		"id":               message.ID,
		"conversationId":   message.ConversationID,
		"agentId":          message.AgentID,
		"role":             message.Role,
		"content":          contentText(message.Content),
		"reasoningContent": message.ReasoningContent,
		"attachments":      messageAttachments(message.Content),
		"createdAt":        message.CreatedAt,
		"runId":            emptyIDAsNil(message.RunID),
		"turnId":           emptyIDAsNil(message.TurnID),
		"contextOnly":      message.ContextOnly,
		"notice":           message.Notice,
		"pluginMentions":   message.PluginMentions,
	}
}

func runSnapshotPayload(run domain.Run, events []domain.Event) map[string]any {
	eventPayloads := make([]map[string]any, 0, len(events))
	for _, event := range events {
		eventPayloads = append(eventPayloads, agentEventPayload(event))
	}
	return map[string]any{
		"id":             run.ID,
		"conversationId": run.ConversationID,
		"agentId":        run.AgentID,
		"turnId":         run.TurnID,
		"status":         run.Status,
		"createdAt":      run.CreatedAt,
		"events":         eventPayloads,
	}
}

func agentEventPayload(event domain.Event) map[string]any {
	payload := map[string]any{
		"type":           event.Type,
		"runId":          event.RunID,
		"conversationId": event.ConversationID,
		"createdAt":      event.CreatedAt,
	}
	if extra, ok := event.Payload.(map[string]any); ok {
		if isRuntimePayloadEvent(event.Type) {
			payload["payload"] = extra
		} else {
			for key, value := range extra {
				payload[key] = value
			}
		}
	}
	switch event.Type {
	case domain.EventToolStarted, domain.EventToolPermissionRequired, domain.EventToolPermissionApproved, domain.EventToolPermissionRejected:
		appendToolDisplayMetadata(payload)
	case domain.EventToolCompleted:
		appendToolDisplayMetadata(payload)
		if _, ok := payload["resultSummary"]; !ok {
			payload["resultSummary"] = payload["content"]
		}
	case domain.EventToolFailed:
		appendToolDisplayMetadata(payload)
		payload["type"] = "tool.completed"
		if _, ok := payload["resultSummary"]; !ok {
			payload["resultSummary"] = payload["content"]
		}
	case domain.EventToolCancelled:
		appendToolDisplayMetadata(payload)
		if _, ok := payload["resultSummary"]; !ok {
			payload["resultSummary"] = payload["content"]
		}
	case domain.EventFileChanged:
		payload["changeType"] = "modified"
		payload["summary"] = "文件已修改"
	case domain.EventMessageAdded:
		if message, ok := payload["message"].(domain.Message); ok {
			payload["message"] = messagePayload(message)
		}
	case domain.EventRunFailed:
		if _, ok := payload["error"]; !ok {
			payload["error"] = "run failed"
		}
	}
	return payload
}

// appendToolDisplayMetadata 从统一工具目录补充产品化展示信息，保证恢复快照和 SSE 使用同一套名称。
func appendToolDisplayMetadata(payload map[string]any) {
	name, _ := payload["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	meta := toolcatalog.Meta(name)
	payload["displayName"] = meta.DisplayName
	payload["groupId"] = meta.GroupID
}

func isRuntimePayloadEvent(eventType domain.EventType) bool {
	switch eventType {
	case domain.EventRuntimeTokenUsage, domain.EventRuntimeContextInjected, domain.EventRuntimeAutoCompactStart, domain.EventRuntimeAutoCompactDone, domain.EventRuntimeAutoCompactFailed,
		domain.EventContextCompressionStarted, domain.EventContextCompressionCompleted:
		return true
	default:
		return false
	}
}

func contentText(blocks []domain.ContentBlock) string {
	var builder strings.Builder
	for _, block := range blocks {
		if block.Type == domain.ContentText {
			builder.WriteString(block.Text)
		}
	}
	return builder.String()
}

func messageAttachments(blocks []domain.ContentBlock) []map[string]any {
	attachments := []map[string]any{}
	for _, block := range blocks {
		switch block.Type {
		case domain.ContentImageURL:
			attachments = append(attachments, map[string]any{
				"type": "image", "mimeType": "image/*", "dataUrl": block.ImageURL,
			})
		case domain.ContentLocalFilePath:
			attachments = append(attachments, map[string]any{
				"type": "local_file", "path": block.FilePath,
				"name": block.FileName, "sizeBytes": block.FileSizeBytes,
			})
		}
	}
	return attachments
}

func modelSettingsPayload(settings domain.ModelSettings) map[string]any {
	if settings.ProviderName == "" && len(settings.Providers) == 0 {
		settings = domain.DefaultSettings().Model
	}
	providers := settings.Providers
	if len(providers) == 0 && settings.ProviderName != "" {
		providers = []domain.ProviderSettings{{
			Name:             settings.ProviderName,
			BaseURL:          settings.BaseURL,
			Models:           cleanStringList([]string{settings.Model}),
			APIKeyConfigured: settings.APIKey != "",
			Enabled:          true,
		}}
	}
	providerPayloads := make([]map[string]any, 0, len(providers))
	for _, provider := range providers {
		providerPayloads = append(providerPayloads, map[string]any{
			"name":             provider.Name,
			"authType":         provider.AuthType,
			"baseUrl":          provider.BaseURL,
			"apiKey":           provider.APIKey,
			"models":           cleanStringList(provider.Models),
			"modelTypes":       effectiveProviderModelTypes(provider),
			"apiKeyConfigured": provider.APIKeyConfigured || provider.APIKey != "",
			"enabled":          provider.Enabled,
		})
	}
	return map[string]any{
		"providerName":           settings.ProviderName,
		"baseUrl":                settings.BaseURL,
		"model":                  settings.Model,
		"defaultModel":           settings.DefaultModel,
		"defaultReasoningEffort": settings.DefaultReasoningEffort,
		"apiKey":                 settings.APIKey,
		"apiKeyConfigured":       settings.APIKey != "",
		"temperature":            settings.Temperature,
		"maxOutputTokens":        settings.MaxOutputTokens,
		"providers":              providerPayloads,
	}
}

func transcriptionSettingsPayload(settings domain.TranscriptionSettings) map[string]any {
	if strings.TrimSpace(settings.Model) == "" {
		settings.Model = domain.DefaultSettings().Transcription.Model
	}
	return map[string]any{
		"apiKey":           "",
		"apiKeyConfigured": settings.APIKeyConfigured || strings.TrimSpace(settings.APIKey) != "",
		"workspaceId":      settings.WorkspaceID,
		"model":            settings.Model,
		"endpoint":         settings.Endpoint,
	}
}

func textToSpeechSettingsPayload(settings domain.TextToSpeechSettings) map[string]any {
	defaults := domain.DefaultSettings().TextToSpeech
	if strings.TrimSpace(settings.Model) == "" {
		settings.Model = defaults.Model
	}
	if strings.TrimSpace(settings.Voice) == "" {
		settings.Voice = defaults.Voice
	}
	if strings.TrimSpace(settings.Language) == "" {
		settings.Language = defaults.Language
	}
	if strings.TrimSpace(settings.Instructions) == "" {
		settings.Instructions = defaults.Instructions
	}
	settings.PlaybackMode = domain.NormalizeTextToSpeechPlaybackMode(settings.PlaybackMode)
	settings.VoiceInputMode = domain.NormalizeTextToSpeechVoiceInputMode(settings.VoiceInputMode)
	settings.VoiceSendMode = domain.NormalizeTextToSpeechVoiceSendMode(settings.VoiceSendMode)
	return map[string]any{
		"apiKey":           "",
		"apiKeyConfigured": settings.APIKeyConfigured || strings.TrimSpace(settings.APIKey) != "",
		"workspaceId":      settings.WorkspaceID,
		"model":            settings.Model,
		"voice":            settings.Voice,
		"language":         settings.Language,
		"instructions":     settings.Instructions,
		"endpoint":         settings.Endpoint,
		"enabled":          settings.Enabled,
		"playbackMode":     settings.PlaybackMode,
		"voiceInputMode":   settings.VoiceInputMode,
		"voiceSendMode":    settings.VoiceSendMode,
	}
}

func mergeProvider(providers []domain.ProviderSettings, previousName string, next domain.ProviderSettings) []domain.ProviderSettings {
	out := make([]domain.ProviderSettings, 0, len(providers)+1)
	found := false
	if next.APIKey == "" {
		for _, provider := range providers {
			if previousName != "" && provider.Name == previousName {
				next.APIKey = provider.APIKey
				if len(next.Models) == 0 {
					next.Models = provider.Models
				}
				if next.ModelTypes == nil {
					next.ModelTypes = cloneModelTypes(provider.ModelTypes)
				}
				break
			}
		}
	}
	if next.APIKey == "" {
		for _, provider := range providers {
			if provider.Name == next.Name {
				next.APIKey = provider.APIKey
				if len(next.Models) == 0 {
					next.Models = provider.Models
				}
				if next.ModelTypes == nil {
					next.ModelTypes = cloneModelTypes(provider.ModelTypes)
				}
				break
			}
		}
	}
	if len(next.Models) == 0 {
		for _, provider := range providers {
			if (previousName != "" && provider.Name == previousName) || provider.Name == next.Name {
				next.Models = provider.Models
				if next.ModelTypes == nil {
					next.ModelTypes = cloneModelTypes(provider.ModelTypes)
				}
				break
			}
		}
	}
	next.APIKeyConfigured = next.APIKeyConfigured || next.APIKey != ""
	for _, provider := range providers {
		matches := provider.Name == next.Name || (previousName != "" && provider.Name == previousName)
		if matches {
			if found {
				continue
			}
			if !next.Enabled {
				next.Enabled = provider.Enabled
			}
			out = append(out, next)
			found = true
			continue
		}
		if next.Enabled {
			provider.Enabled = false
		}
		out = append(out, provider)
	}
	if !found {
		out = append(out, next)
	}
	return out
}

func cloneModelTypes(values map[string]domain.ModelType) map[string]domain.ModelType {
	if values == nil {
		return nil
	}
	out := make(map[string]domain.ModelType, len(values))
	for model, modelType := range values {
		out[model] = modelType
	}
	return out
}

func effectiveProviderModelTypes(provider domain.ProviderSettings) map[string]domain.ModelType {
	out := make(map[string]domain.ModelType, len(provider.Models))
	for _, model := range cleanStringList(provider.Models) {
		out[model] = domain.NormalizeModelType(provider.ModelTypes[model])
	}
	return out
}

func cleanStringList(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if cleaned := strings.TrimSpace(item); cleaned != "" {
			out = append(out, cleaned)
		}
	}
	return out
}

func normalizeMcpSettings(settings domain.McpSettings) domain.McpSettings {
	servers := make([]domain.McpServerSettings, 0, len(settings.Servers))
	for _, server := range settings.Servers {
		server.Name = strings.TrimSpace(server.Name)
		if server.Name == "" {
			continue
		}
		server.Type = strings.TrimSpace(server.Type)
		if server.Type == "" {
			server.Type = "stdio"
		}
		server.Args = cleanStringList(server.Args)
		server.PassEnv = cleanStringList(server.PassEnv)
		if strings.TrimSpace(server.PermissionMode) == "none" {
			server.PermissionMode = "none"
		} else {
			server.PermissionMode = "ask"
		}
		servers = append(servers, server)
	}
	return domain.McpSettings{Servers: servers}
}

func emptyIDAsNil(id domain.ID) any {
	if id == "" {
		return nil
	}
	return id
}

func splitNestedPath(path string, prefix string) (string, string, bool) {
	rest := strings.TrimPrefix(path, prefix)
	if rest == path || rest == "" {
		return "", "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func workspacePathFromRequest(r *http.Request) string {
	query := r.URL.Query()
	for _, key := range []string{"workspace_path", "workspacePath", "workspace"} {
		if value := strings.TrimSpace(query.Get(key)); value != "" {
			return value
		}
	}
	return "."
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
