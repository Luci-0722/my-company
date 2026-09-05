package api

import (
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/permissions"
	"nocode_go/internal/store"
)

type permissionRecordContext struct {
	ConversationID    domain.ID `json:"conversationId,omitempty"`
	ConversationTitle string    `json:"conversationTitle,omitempty"`
	AgentID           string    `json:"agentId,omitempty"`
	AgentName         string    `json:"agentName,omitempty"`
	EmployeeID        domain.ID `json:"employeeId,omitempty"`
	EmployeeTitle     string    `json:"employeeTitle,omitempty"`
	TeamName          string    `json:"teamName,omitempty"`
	ProjectName       string    `json:"projectName,omitempty"`
}

type permissionRecordResponse struct {
	Request      domain.PermissionRequest      `json:"request"`
	Status       domain.PermissionRecordStatus `json:"status"`
	Reason       string                        `json:"reason,omitempty"`
	GrantedScope domain.PermissionGrantScope   `json:"grantedScope,omitempty"`
	ResolvedAt   *time.Time                    `json:"resolvedAt,omitempty"`
	Context      permissionRecordContext       `json:"context"`
}

func (s *Server) handleListPermissions(w http.ResponseWriter, r *http.Request) {
	state := domain.PermissionRecordState(strings.TrimSpace(r.URL.Query().Get("state")))
	if state == "" {
		state = domain.PermissionRecordStatePending
	}
	if state != domain.PermissionRecordStatePending && state != domain.PermissionRecordStateHandled {
		writeError(w, http.StatusBadRequest, errors.New("审批状态筛选无效"))
		return
	}
	if s.permissions == nil {
		writeJSON(w, http.StatusOK, map[string]any{"permissions": []permissionRecordResponse{}})
		return
	}
	records, err := s.permissions.Records(r.Context(), state)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	items := make([]permissionRecordResponse, 0, len(records))
	for _, record := range records {
		items = append(items, s.permissionRecordResponse(r, record))
	}
	writeJSON(w, http.StatusOK, map[string]any{"permissions": items})
}

func (s *Server) handlePermissionSummary(w http.ResponseWriter, r *http.Request) {
	if s.permissions == nil {
		writeJSON(w, http.StatusOK, map[string]any{"pendingCount": 0})
		return
	}
	records, err := s.permissions.Records(r.Context(), domain.PermissionRecordStatePending)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pendingCount": len(records)})
}

func (s *Server) handlePermissionAction(w http.ResponseWriter, r *http.Request) {
	id, action, ok := splitNestedPath(r.URL.Path, "/v1/permissions/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.resolvePermission(w, r, id, action)
}

func (s *Server) handleCompatPermissionAction(w http.ResponseWriter, r *http.Request) {
	id, action, ok := splitNestedPath(r.URL.Path, "/api/permissions/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.resolvePermission(w, r, id, action)
}

func (s *Server) resolvePermission(w http.ResponseWriter, r *http.Request, id string, action string) {
	if s.permissions == nil {
		writeError(w, http.StatusNotFound, store.ErrNotFound)
		return
	}
	var req permissionDecisionRequest
	if err := readJSON(r, &req); err != nil && err != io.EOF {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	decision := permissions.Decision{Reason: req.Reason, Scope: req.Scope}
	switch action {
	case "approve":
		decision.Allowed = true
		if decision.Scope == "" {
			decision.Scope = domain.PermissionGrantOnce
		}
		if decision.Scope != domain.PermissionGrantOnce && decision.Scope != domain.PermissionGrantRun {
			writeError(w, http.StatusBadRequest, errors.New("权限有效范围无效"))
			return
		}
		if decision.Reason == "" {
			if decision.Scope == domain.PermissionGrantRun {
				decision.Reason = "用户允许当前运行使用该权限"
			} else {
				decision.Reason = "用户允许本次执行"
			}
		}
	case "reject":
		decision.Allowed = false
		if decision.Reason == "" {
			decision.Reason = "用户拒绝执行工具"
		}
	default:
		http.NotFound(w, r)
		return
	}
	record, err := s.permissions.ResolveRecord(r.Context(), domain.ID(id), decision)
	if errors.Is(err, permissions.ErrAlreadyResolved) {
		writeError(w, http.StatusConflict, errors.New("这项权限申请已经处理"))
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, store.ErrNotFound)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permissionId": id, "decision": decision, "status": record.Status})
}

func (s *Server) permissionRecordResponse(r *http.Request, record domain.PermissionRecord) permissionRecordResponse {
	response := permissionRecordResponse{
		Request: record.Request, Status: record.Status, Reason: record.Reason, GrantedScope: record.GrantedScope,
		Context: permissionRecordContext{ConversationID: record.Request.ConversationID, AgentID: record.Request.AgentID},
	}
	if !record.ResolvedAt.IsZero() {
		resolvedAt := record.ResolvedAt
		response.ResolvedAt = &resolvedAt
	}
	conversationID := record.Request.ConversationID
	agentID := record.Request.AgentID
	if conversationID == "" || agentID == "" {
		if run, err := s.store.GetRun(r.Context(), record.Request.RunID); err == nil {
			if conversationID == "" {
				conversationID = run.ConversationID
			}
			if agentID == "" {
				agentID = run.AgentID
			}
		}
	}
	response.Context.ConversationID = conversationID
	response.Context.AgentID = agentID
	conversation, err := s.store.GetConversation(r.Context(), conversationID)
	if err != nil {
		return response
	}
	response.Context.ConversationTitle = conversation.Title
	response.Context.TeamName = conversation.Team.Name
	workspacePath := strings.TrimRight(conversation.WorkspacePath, `/\\`)
	if workspacePath != "" {
		response.Context.ProjectName = filepath.Base(workspacePath)
	}
	for _, agent := range conversation.Participants {
		if agent.ID != agentID {
			continue
		}
		response.Context.AgentName = agent.Name
		response.Context.EmployeeID = domain.ID(agent.EmployeeID)
		response.Context.EmployeeTitle = agent.Title
		break
	}
	return response
}
