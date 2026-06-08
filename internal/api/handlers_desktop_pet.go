package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf16"

	"nocode_go/internal/domain"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

type desktopPetStatus string

const (
	desktopPetStatusIdle      desktopPetStatus = "idle"
	desktopPetStatusAttention desktopPetStatus = "attention"
	desktopPetStatusThinking  desktopPetStatus = "thinking"
	desktopPetStatusWorking   desktopPetStatus = "working"
	desktopPetStatusError     desktopPetStatus = "error"
)

var desktopPetOfficeAppearances = []string{
	"style-01",
	"style-02",
	"style-03",
	"style-04",
	"style-05",
	"style-06",
	"style-07",
	"style-08",
}

type desktopPetOverviewResponse struct {
	AssistantGenerated  bool                       `json:"assistantGenerated"`
	AssistantAgentID    string                     `json:"assistantAgentId"`
	AssistantName       string                     `json:"assistantName"`
	AssistantTitle      string                     `json:"assistantTitle"`
	AssistantAppearance string                     `json:"assistantAppearance"`
	ConversationID      domain.ID                  `json:"conversationId"`
	Status              desktopPetStatus           `json:"status"`
	Headline            string                     `json:"headline"`
	Summary             string                     `json:"summary"`
	UnreadCount         int                        `json:"unreadCount"`
	OpenURL             string                     `json:"openURL"`
	Bubbles             []desktopPetBubbleResponse `json:"bubbles"`
}

type desktopPetBubbleResponse struct {
	ID       string           `json:"id"`
	Title    string           `json:"title"`
	Content  string           `json:"content"`
	Detail   string           `json:"detail"`
	Status   desktopPetStatus `json:"status"`
	Closable bool             `json:"closable"`
}

type desktopPetReplyRequest struct {
	Text string `json:"text"`
}

func (s *Server) handleDesktopPetOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := s.desktopPetOverview(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取桌宠状态失败"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"overview": overview})
}

func (s *Server) handleDesktopPetOpen(w http.ResponseWriter, r *http.Request) {
	if s.launchDesktopPet == nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("当前版本没有配置秘书桌宠启动器"))
		return
	}
	if err := s.launchDesktopPet(r.Context(), requestBaseURL(r)); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("打开秘书桌宠失败：%w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": true, "message": "秘书桌宠已打开"})
}

func (s *Server) handleDesktopPetReply(w http.ResponseWriter, r *http.Request) {
	var req desktopPetReplyRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请求格式不正确"))
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请输入要发送给董事长助理的内容"))
		return
	}
	overview, err := s.desktopPetOverview(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取董事长助理状态失败"))
		return
	}
	if !overview.AssistantGenerated || overview.ConversationID == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请先在主界面生成董事长助理"))
		return
	}
	conversation, err := s.store.GetConversation(r.Context(), overview.ConversationID)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请先在主界面生成董事长助理"))
		return
	}
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversation.ID,
		AgentID:        conversationDefaultAgentID(conversation),
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: text}},
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.store.AddMessage(r.Context(), message); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("发送给董事长助理失败"))
		return
	}
	runID := domain.NewID("run")
	s.StartTrackedRun(runID, runtime.RunInput{
		RunID:          runID,
		ConversationID: conversation.ID,
		AgentID:        domain.ID(message.AgentID),
		MessageID:      message.ID,
	})
	writeJSON(w, http.StatusAccepted, map[string]any{"message": message, "runId": runID})
}

func (s *Server) handleDesktopPetEvents(w http.ResponseWriter, r *http.Request) {
	overview, err := s.desktopPetOverview(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取桌宠状态失败"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("当前环境不支持桌宠事件流"))
		return
	}
	writeDesktopPetSSE(w, overview)
	flusher.Flush()
	if overview.ConversationID == "" || s.events == nil {
		return
	}
	ch, cancel := s.events.SubscribeConversation(overview.ConversationID)
	defer cancel()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			next, err := s.desktopPetOverview(r)
			if err != nil {
				next = overview
				next.Status = desktopPetStatusError
				next.Headline = "桌宠状态更新失败"
				next.Summary = "请打开主界面查看详情。"
			}
			writeDesktopPetSSE(w, next)
			flusher.Flush()
		}
	}
}

func writeDesktopPetSSE(w http.ResponseWriter, overview desktopPetOverviewResponse) {
	data, _ := json.Marshal(map[string]any{"type": "desktop_pet.updated", "overview": overview})
	fmt.Fprintf(w, "event: desktop_pet.updated\n")
	fmt.Fprintf(w, "data: %s\n\n", data)
}

func (s *Server) desktopPetOverview(r *http.Request) (desktopPetOverviewResponse, error) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		return desktopPetOverviewResponse{}, err
	}
	assistant := settings.Company.Assistant
	if !assistant.Generated {
		return desktopPetOverviewResponse{
			AssistantGenerated:  false,
			AssistantName:       "董事长助理",
			AssistantTitle:      "董事长助理",
			AssistantAppearance: "assistant-01",
			Status:              desktopPetStatusAttention,
			Headline:            "请先生成董事长助理",
			Summary:             "打开主界面完成董事长助理生成后，我会在桌面提醒你。",
			OpenURL:             requestBaseURL(r),
		}, nil
	}
	conversation, agent := findDesktopPetAssistantConversation(r.Context(), s.store, assistant)
	overview := desktopPetOverviewResponse{
		AssistantGenerated:  true,
		AssistantAgentID:    string(agent.ID),
		AssistantName:       firstNonEmpty(agent.Name, assistant.Name, "董事长助理"),
		AssistantTitle:      firstNonEmpty(agent.Title, assistant.Title, "董事长助理"),
		AssistantAppearance: desktopPetOfficeAppearance(agent, assistant, 1),
		ConversationID:      conversation.ID,
		Status:              desktopPetStatusIdle,
		Headline:            "暂无待处理事项",
		Summary:             "需要时我会在这里提醒你。",
		OpenURL:             requestBaseURL(r),
	}
	if conversation.ID != "" {
		overview.OpenURL = fmt.Sprintf("%s?conversation=%s", requestBaseURL(r), conversation.ID)
		if status, headline, summary := s.desktopPetRunStatus(r.Context(), conversation.ID, agent.ID, overview.AssistantName); status != "" {
			overview.Status = status
			overview.Headline = headline
			overview.Summary = summary
		}
		overview.Bubbles = s.desktopPetMessageBubbles(r.Context(), conversation.ID, agent.ID, overview.AssistantName, overview.Status)
	}
	if conversation.ID == "" {
		overview.Status = desktopPetStatusAttention
		overview.Headline = "请先生成董事长助理"
		overview.Summary = "还没有找到董事长办公室会话，请回到主界面检查。"
	}
	return overview, nil
}

func (s *Server) desktopPetMessageBubbles(ctx context.Context, conversationID domain.ID, agentID string, assistantName string, status desktopPetStatus) []desktopPetBubbleResponse {
	messages, err := s.store.ListMessages(ctx, conversationID)
	if err != nil {
		return nil
	}
	for index := len(messages) - 1; index >= 0; index-- {
		message := messages[index]
		if message.Role != domain.RoleAssistant || message.AgentID != agentID {
			continue
		}
		text := strings.TrimSpace(contentText(message.Content))
		if text == "" {
			continue
		}
		return []desktopPetBubbleResponse{{
			ID:       string(message.ID),
			Title:    firstNonEmpty(assistantName, "董事长助理"),
			Content:  desktopPetBubbleSummary(text),
			Detail:   text,
			Status:   status,
			Closable: true,
		}}
	}
	return nil
}

func desktopPetBubbleSummary(text string) string {
	normalized := strings.Join(strings.Fields(text), " ")
	if normalized == "" {
		return ""
	}
	const limit = 42
	runes := []rune(normalized)
	if len(runes) <= limit {
		return normalized
	}
	return string(runes[:limit]) + "..."
}

func (s *Server) desktopPetRunStatus(ctx context.Context, conversationID domain.ID, agentID string, assistantName string) (desktopPetStatus, string, string) {
	runs, err := s.store.ListRunsByConversation(ctx, conversationID)
	if err != nil {
		return "", "", ""
	}
	for i := len(runs) - 1; i >= 0; i-- {
		run := runs[i]
		if run.AgentID != agentID || isTerminalRunStatus(run.Status) {
			continue
		}
		name := firstNonEmpty(assistantName, "董事长助理")
		switch run.Status {
		case domain.RunWaitingPermission:
			return desktopPetStatusAttention, name + "正在等待授权", "请打开主界面处理权限确认。"
		default:
			return desktopPetStatusWorking, name + "正在处理", "我正在整理董事长办公室的最新回复。"
		}
	}
	return "", "", ""
}

func findDesktopPetAssistantConversation(ctx context.Context, st store.Store, assistant domain.AssistantProfile) (domain.Conversation, domain.ConversationAgent) {
	conversations, err := st.ListConversations(ctx)
	if err != nil {
		return domain.Conversation{}, domain.ConversationAgent{}
	}
	for _, conversation := range conversations {
		if conversation.Kind != domain.ConversationKindCompany {
			continue
		}
		for _, participant := range conversation.Participants {
			if assistant.AgentID != "" && (participant.ID == assistant.AgentID || participant.Type == assistant.AgentID) {
				return conversation, participant
			}
			if participant.Title == "董事长助理" {
				return conversation, participant
			}
		}
	}
	return domain.Conversation{}, domain.ConversationAgent{}
}

func desktopPetOfficeAppearance(agent domain.ConversationAgent, assistant domain.AssistantProfile, index int) string {
	appearance := firstNonEmpty(agent.Appearance, assistant.Appearance)
	for _, item := range desktopPetOfficeAppearances {
		if appearance == item {
			return item
		}
	}
	seed := fmt.Sprintf("%s:%s:%d", firstNonEmpty(string(agent.ID), assistant.AgentID), firstNonEmpty(agent.Name, assistant.Name), index)
	var hash uint32
	for _, codeUnit := range utf16.Encode([]rune(seed)) {
		hash = hash*31 + uint32(codeUnit)
	}
	return desktopPetOfficeAppearances[int((hash+uint32(index))%uint32(len(desktopPetOfficeAppearances)))]
}

func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = "127.0.0.1"
	}
	return scheme + "://" + host
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
