package api

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"nocode_go/internal/cloudnode"
	"nocode_go/internal/domain"
	"nocode_go/internal/gateway"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

type visitorCompanySnapshot struct {
	CompanyName   string                       `json:"companyName"`
	Conversations []visitorConversationSummary `json:"conversations"`
	Employees     []visitorEmployeeSummary     `json:"employees"`
}

type visitorConversationSummary struct {
	ID           domain.ID                   `json:"id"`
	GroupID      string                      `json:"groupId,omitempty"`
	TeamID       string                      `json:"teamId,omitempty"`
	Kind         domain.ConversationKind     `json:"kind,omitempty"`
	Title        string                      `json:"title"`
	Participants []visitorParticipantSummary `json:"participants,omitempty"`
}

type visitorParticipantSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Title      string `json:"title,omitempty"`
	Appearance string `json:"appearance,omitempty"`
}

type visitorEmployeeSummary struct {
	ID             domain.ID `json:"id"`
	Name           string    `json:"name"`
	Title          string    `json:"title"`
	TeamName       string    `json:"teamName"`
	ConversationID domain.ID `json:"conversationId"`
	ParticipantID  string    `json:"participantId"`
	Appearance     string    `json:"appearance,omitempty"`
}

type visitorConversationSnapshot struct {
	Conversation domain.Conversation          `json:"conversation"`
	Messages     []domain.Message             `json:"messages"`
	Runs         []domain.Run                 `json:"runs"`
	Events       map[domain.ID][]domain.Event `json:"events"`
}

func (s *Server) handleVisitorCompanySnapshot(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取公司信息失败"))
		return
	}
	conversations, err := s.store.ListConversations(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取全部团队失败"))
		return
	}
	employees, err := s.store.ListEmployees(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取全部员工失败"))
		return
	}
	sort.Slice(conversations, func(i, j int) bool {
		return conversations[i].UpdatedAt.After(conversations[j].UpdatedAt)
	})
	sort.Slice(employees, func(i, j int) bool {
		if employees[i].TeamName == employees[j].TeamName {
			return employees[i].Name < employees[j].Name
		}
		return employees[i].TeamName < employees[j].TeamName
	})
	companyName := strings.TrimSpace(settings.Company.Name)
	if companyName == "" {
		companyName = "我的公司"
	}
	writeJSON(w, http.StatusOK, visitorCompanySnapshot{
		CompanyName:   companyName,
		Conversations: visitorConversationSummaries(conversations),
		Employees:     visitorEmployeeSummaries(employees),
	})
}

func visitorConversationSummaries(conversations []domain.Conversation) []visitorConversationSummary {
	summaries := make([]visitorConversationSummary, 0, len(conversations))
	for _, conversation := range conversations {
		participants := make([]visitorParticipantSummary, 0, len(conversation.Participants))
		for _, participant := range conversation.Participants {
			participants = append(participants, visitorParticipantSummary{
				ID: participant.ID, Name: participant.Name, Title: participant.Title, Appearance: participant.Appearance,
			})
		}
		summaries = append(summaries, visitorConversationSummary{
			ID: conversation.ID, GroupID: conversation.GroupID, TeamID: conversation.TeamID,
			Kind: conversation.Kind, Title: conversation.Title, Participants: participants,
		})
	}
	return summaries
}

func visitorEmployeeSummaries(employees []domain.Employee) []visitorEmployeeSummary {
	summaries := make([]visitorEmployeeSummary, 0, len(employees))
	for _, employee := range employees {
		summaries = append(summaries, visitorEmployeeSummary{
			ID: employee.ID, Name: employee.Name, Title: employee.Title, TeamName: employee.TeamName,
			ConversationID: employee.ConversationID, ParticipantID: employee.ParticipantID, Appearance: employee.Appearance,
		})
	}
	return summaries
}

func (s *Server) handleVisitorConversation(w http.ResponseWriter, r *http.Request, conversationID domain.ID) {
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		writeVisitorLookupError(w, err)
		return
	}
	messages, err := s.store.ListMessages(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取完整会话消息失败"))
		return
	}
	runs, err := s.store.ListRunsByConversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("读取完整运行记录失败"))
		return
	}
	events := make(map[domain.ID][]domain.Event, len(runs))
	for _, run := range runs {
		runEvents, err := s.store.ListRunEvents(r.Context(), run.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Errorf("读取完整内部事件失败"))
			return
		}
		events[run.ID] = runEvents
	}
	writeJSON(w, http.StatusOK, visitorConversationSnapshot{
		Conversation: conversation,
		Messages:     messages,
		Runs:         runs,
		Events:       events,
	})
}

func (s *Server) handleVisitorMessage(w http.ResponseWriter, r *http.Request, conversationID domain.ID, targetID string, identity cloudnode.VisitorIdentity) {
	if identity.AccessLevel == "view" {
		writeError(w, http.StatusForbidden, fmt.Errorf("当前访客权限为只看，不能发送消息"))
		return
	}
	if identity.AccessLevel != "message" && identity.AccessLevel != "full" {
		writeError(w, http.StatusForbidden, fmt.Errorf("访客权限无效"))
		return
	}
	if strings.TrimSpace(identity.UserID) == "" ||
		strings.TrimSpace(identity.SourceCompanyID) == "" ||
		strings.TrimSpace(identity.SourceCompanyName) == "" ||
		strings.TrimSpace(identity.DisplayName) == "" {
		writeError(w, http.StatusForbidden, fmt.Errorf("访客来源身份不完整"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, mobileSecretaryRequestBodyLimit)
	var request struct {
		Content string `json:"content"`
	}
	if err := readJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("消息格式不正确"))
		return
	}
	content := strings.TrimSpace(request.Content)
	if content == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("消息内容不能为空"))
		return
	}
	conversation, _, err := s.mobileCompanyTarget(r.Context(), conversationID, targetID)
	if err != nil {
		writeVisitorLookupError(w, err)
		return
	}
	permissionMode := runtime.ToolPermissionDefault
	if identity.AccessLevel == "full" {
		permissionMode = runtime.ToolPermissionFullAccess
	}
	result, err := s.gateway.DeliverExternalChairmanMessageWhenIdle(
		r.Context(),
		conversation.ID,
		targetID,
		[]domain.ContentBlock{{Type: domain.ContentText, Text: content}},
		conversation.ReasoningEffort,
		permissionMode,
		domain.ExternalChairmanSource{
			UserID:             identity.UserID,
			CompanyID:          identity.SourceCompanyID,
			CompanyName:        identity.SourceCompanyName,
			DisplayName:        identity.DisplayName,
			ChairmanAppearance: identity.ChairmanAppearance,
		},
	)
	if err != nil {
		if errors.Is(err, gateway.ErrAgentBusy) {
			writeError(w, http.StatusConflict, fmt.Errorf("该成员正在处理上一条消息，请稍后再发"))
			return
		}
		writeError(w, http.StatusInternalServerError, fmt.Errorf("发送消息失败，请稍后重试"))
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"message": result.Message,
		"run": map[string]any{
			"id": result.RunID, "conversationId": conversation.ID,
			"agentId": targetID, "status": domain.RunQueued,
			"toolPermissionMode": permissionMode,
		},
	})
}

func writeVisitorLookupError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, fmt.Errorf("会话或员工不存在"))
		return
	}
	writeError(w, http.StatusInternalServerError, fmt.Errorf("读取公司会话失败"))
}
