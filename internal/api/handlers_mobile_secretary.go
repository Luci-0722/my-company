package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"nocode_go/internal/domain"
	"nocode_go/internal/gateway"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

const (
	mobileSecretaryMessageLimit     = 100
	mobileSecretaryRequestBodyLimit = 64 << 10
)

type mobileSecretarySnapshotResponse struct {
	ConversationID domain.ID                `json:"conversationId"`
	Secretary      mobileSecretaryProfile   `json:"secretary"`
	Messages       []mobileSecretaryMessage `json:"messages"`
	IsRunning      bool                     `json:"isRunning"`
}

type mobileSecretaryProfile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Appearance string `json:"appearance"`
	AvatarURL  string `json:"avatarUrl"`
}

type mobileSecretaryMessage struct {
	ID        domain.ID   `json:"id"`
	Role      domain.Role `json:"role"`
	Content   string      `json:"content"`
	CreatedAt time.Time   `json:"createdAt"`
}

type mobileSecretaryMessageRequest struct {
	Content string `json:"content"`
}

type mobileSecretaryMessageResponse struct {
	Message mobileSecretarySentMessage  `json:"message"`
	Run     *mobileSecretaryRunMetadata `json:"run,omitempty"`
}

type mobileSecretarySentMessage struct {
	ID             domain.ID   `json:"id"`
	ConversationID domain.ID   `json:"conversationId"`
	AgentID        string      `json:"agentId"`
	Role           domain.Role `json:"role"`
	Content        string      `json:"content"`
	CreatedAt      time.Time   `json:"createdAt"`
}

type mobileSecretaryRunMetadata struct {
	ID             domain.ID        `json:"id"`
	ConversationID domain.ID        `json:"conversationId"`
	AgentID        string           `json:"agentId"`
	Status         domain.RunStatus `json:"status"`
}

// mobileAccess 保护仅供移动端使用的窄接口。
func (s *Server) mobileAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.mobileAccessToken == "" {
			writeError(w, http.StatusServiceUnavailable, fmt.Errorf("手机访问尚未在 Mac 上启用"))
			return
		}
		provided, ok := mobileBearerToken(r.Header.Get("Authorization"))
		if !ok || !constantTimeTokenEqual(provided, s.mobileAccessToken) {
			writeError(w, http.StatusUnauthorized, fmt.Errorf("手机访问凭据无效"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func mobileBearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

func constantTimeTokenEqual(provided string, configured string) bool {
	providedHash := sha256.Sum256([]byte(provided))
	configuredHash := sha256.Sum256([]byte(configured))
	return subtle.ConstantTimeCompare(providedHash[:], configuredHash[:]) == 1
}

func (s *Server) handleMobileSecretary(w http.ResponseWriter, r *http.Request) {
	conversation, secretary, err := s.mobileSecretaryConversation(r.Context())
	if err != nil {
		if err == store.ErrNotFound {
			writeError(w, http.StatusNotFound, fmt.Errorf("请先在 Mac 上初始化董事长秘书"))
			return
		}
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取秘书信息失败，请稍后重试"))
		return
	}
	messages, err := s.store.ListMessages(r.Context(), conversation.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取秘书消息失败，请稍后重试"))
		return
	}
	runs, err := s.store.ListRunsByConversation(r.Context(), conversation.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取秘书运行状态失败，请稍后重试"))
		return
	}

	writeJSON(w, http.StatusOK, mobileSecretarySnapshotResponse{
		ConversationID: conversation.ID,
		Secretary: mobileSecretaryProfile{
			ID:         secretary.ID,
			Name:       secretary.Name,
			Title:      secretary.Title,
			Appearance: secretary.Appearance,
			AvatarURL:  mobileSecretaryAvatarURL(secretary),
		},
		Messages:  mobileSecretaryMessages(messages),
		IsRunning: mobileSecretaryIsRunning(runs),
	})
}

func mobileSecretaryAvatarURL(secretary domain.ConversationAgent) string {
	appearance := secretary.Appearance
	if !isMobileSecretaryOfficeAppearance(appearance) && !isMobileSecretaryAssistantAppearance(appearance) {
		seed := fmt.Sprintf("%s:%s:1", secretary.ID, secretary.Name)
		var hash uint32
		for _, codeUnit := range utf16.Encode([]rune(seed)) {
			hash = hash*31 + uint32(codeUnit)
		}
		appearance = fmt.Sprintf("style-%02d", hash%8+1)
	}
	return fmt.Sprintf("/assets/office-sprites/characters/%s/standing/character-%s-standing.png", appearance, appearance)
}

func isMobileSecretaryOfficeAppearance(appearance string) bool {
	switch appearance {
	case "style-01", "style-02", "style-03", "style-04", "style-05", "style-06", "style-07", "style-08":
		return true
	default:
		return false
	}
}

func isMobileSecretaryAssistantAppearance(appearance string) bool {
	switch appearance {
	case "assistant-01", "assistant-02", "assistant-03", "assistant-04", "assistant-05", "assistant-06", "assistant-07":
		return true
	default:
		return false
	}
}

func (s *Server) mobileSecretaryConversation(ctx context.Context) (domain.Conversation, domain.ConversationAgent, error) {
	conversations, err := s.store.ListConversations(ctx)
	if err != nil {
		return domain.Conversation{}, domain.ConversationAgent{}, err
	}
	var selectedConversation domain.Conversation
	var selectedSecretary domain.ConversationAgent
	found := false
	for _, conversation := range conversations {
		if conversation.Kind != domain.ConversationKindCompany {
			continue
		}
		for _, participant := range conversation.Participants {
			if participant.Role != domain.EmployeeRoleExecutiveAssistant {
				continue
			}
			if !found || conversation.UpdatedAt.After(selectedConversation.UpdatedAt) ||
				(conversation.UpdatedAt.Equal(selectedConversation.UpdatedAt) && conversation.ID < selectedConversation.ID) {
				selectedConversation = conversation
				selectedSecretary = participant
				found = true
			}
			break
		}
	}
	if found {
		return selectedConversation, selectedSecretary, nil
	}
	return domain.Conversation{}, domain.ConversationAgent{}, store.ErrNotFound
}

func mobileSecretaryMessages(messages []domain.Message) []mobileSecretaryMessage {
	filtered := make([]mobileSecretaryMessage, 0, len(messages))
	for _, message := range messages {
		if message.Role != domain.RoleUser && message.Role != domain.RoleAssistant {
			continue
		}
		filtered = append(filtered, mobileSecretaryMessage{
			ID:        message.ID,
			Role:      message.Role,
			Content:   contentText(message.Content),
			CreatedAt: message.CreatedAt,
		})
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].CreatedAt.Equal(filtered[j].CreatedAt) {
			return filtered[i].ID < filtered[j].ID
		}
		return filtered[i].CreatedAt.Before(filtered[j].CreatedAt)
	})
	if len(filtered) > mobileSecretaryMessageLimit {
		filtered = filtered[len(filtered)-mobileSecretaryMessageLimit:]
	}
	return filtered
}

func mobileSecretaryIsRunning(runs []domain.Run) bool {
	for _, run := range runs {
		if run.Status == domain.RunQueued || run.Status == domain.RunRunning {
			return true
		}
	}
	return false
}

func (s *Server) handleMobileSecretaryMessage(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, mobileSecretaryRequestBodyLimit)
	var req mobileSecretaryMessageRequest
	if err := readJSON(r, &req); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("消息内容过大"))
			return
		}
		writeError(w, http.StatusBadRequest, fmt.Errorf("消息格式不正确"))
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("消息内容不能为空"))
		return
	}
	conversation, secretary, err := s.mobileSecretaryConversation(r.Context())
	if err != nil {
		if err == store.ErrNotFound {
			writeError(w, http.StatusNotFound, fmt.Errorf("请先在 Mac 上初始化董事长秘书"))
			return
		}
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取秘书信息失败，请稍后重试"))
		return
	}
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取秘书设置失败，请稍后重试"))
		return
	}
	result, err := s.gateway.DeliverUserMessageWhenIdle(
		r.Context(),
		conversation.ID,
		secretary.ID,
		[]domain.ContentBlock{{Type: domain.ContentText, Text: content}},
		settings.Company.Assistant.ReasoningEffort,
		runtime.ToolPermissionFullAccess,
	)
	if err != nil {
		if errors.Is(err, gateway.ErrAgentBusy) {
			writeError(w, http.StatusConflict, fmt.Errorf("秘书正在处理上一条消息，请稍后再发"))
			return
		}
		writeError(w, http.StatusInternalServerError, fmt.Errorf("发送消息失败，请稍后重试"))
		return
	}
	response := mobileSecretaryMessageResponse{
		Message: mobileSecretarySentMessage{
			ID:             result.Message.ID,
			ConversationID: result.Message.ConversationID,
			AgentID:        result.Message.AgentID,
			Role:           result.Message.Role,
			Content:        contentText(result.Message.Content),
			CreatedAt:      result.Message.CreatedAt,
		},
	}
	if result.RunID != "" {
		response.Run = &mobileSecretaryRunMetadata{
			ID:             result.RunID,
			ConversationID: conversation.ID,
			AgentID:        secretary.ID,
			Status:         domain.RunQueued,
		}
	}
	writeJSON(w, http.StatusAccepted, response)
}
