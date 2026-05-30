package api

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

func (s *Server) handleListEmployees(w http.ResponseWriter, r *http.Request) {
	employees, err := s.store.ListEmployees(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	sort.Slice(employees, func(i, j int) bool {
		if employees[i].TeamName == employees[j].TeamName {
			return employees[i].Name < employees[j].Name
		}
		return employees[i].TeamName < employees[j].TeamName
	})
	items := make([]map[string]any, 0, len(employees))
	for _, employee := range employees {
		items = append(items, employeePayload(employee))
	}
	writeJSON(w, http.StatusOK, map[string]any{"employees": items})
}

func employeePayload(employee domain.Employee) map[string]any {
	return map[string]any{
		"id":             employee.ID,
		"agentType":      employee.AgentType,
		"participantId":  employee.ParticipantID,
		"conversationId": employee.ConversationID,
		"workspacePath":  employee.WorkspacePath,
		"teamId":         employee.TeamID,
		"teamName":       employee.TeamName,
		"name":           employee.Name,
		"title":          employee.Title,
		"role":           employee.Role,
		"status":         employee.Status,
		"appearance":     employee.Appearance,
		"modelName":      employee.ModelName,
		"description":    employee.Description,
		"createdAt":      employee.CreatedAt,
		"updatedAt":      employee.UpdatedAt,
	}
}

func (s *Server) handleEmployeeAction(w http.ResponseWriter, r *http.Request) {
	prefix := "/api/employees/"
	if strings.HasPrefix(r.URL.Path, "/v1/employees/") {
		prefix = "/v1/employees/"
	}
	id := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, prefix))
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodPatch:
		s.handleUpdateEmployeeModel(w, r, domain.ID(id))
	case http.MethodDelete:
		s.handleFireEmployee(w, r, domain.ID(id))
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleUpdateEmployeeModel(w http.ResponseWriter, r *http.Request, id domain.ID) {
	var req updateEmployeeModelRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	employee, err := s.store.GetEmployee(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	employee.ModelName = strings.TrimSpace(req.ModelName)
	employee.UpdatedAt = time.Now().UTC()
	if err := s.store.UpdateEmployee(r.Context(), employee); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"employee": employeePayload(employee)})
}

func (s *Server) handleFireEmployee(w http.ResponseWriter, r *http.Request, id domain.ID) {
	employee, err := s.store.GetEmployee(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if protectedEmployeeRole(employee.Role) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%s不能被开除", employeeRoleName(employee.Role)))
		return
	}
	now := time.Now().UTC()
	employee.Status = domain.EmployeeStatusInactive
	employee.UpdatedAt = now
	if employee.ConversationID != "" && employee.ParticipantID != "" {
		err = s.store.UpdateConversationParticipants(r.Context(), employee.ConversationID, func(conversation domain.Conversation) (domain.Conversation, error) {
			next := conversation.Participants[:0]
			for _, participant := range conversation.Participants {
				if participant.ID == employee.ParticipantID || participant.EmployeeID == string(employee.ID) {
					continue
				}
				next = append(next, participant)
			}
			conversation.Participants = next
			conversation.UpdatedAt = now
			return conversation, nil
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	if err := s.store.UpdateEmployee(r.Context(), employee); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if s.runtime != nil {
		s.runtime.DeleteSession(employee.ConversationID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"employee": employeePayload(employee)})
}

func protectedEmployeeRole(role domain.EmployeeRole) bool {
	return role == domain.EmployeeRoleChairman ||
		role == domain.EmployeeRoleExecutiveAssistant ||
		role == domain.EmployeeRoleTeamLeader
}

func employeeRoleName(role domain.EmployeeRole) string {
	switch role {
	case domain.EmployeeRoleChairman:
		return "董事长"
	case domain.EmployeeRoleExecutiveAssistant:
		return "董事长助理"
	case domain.EmployeeRoleTeamLeader:
		return "团队负责人"
	default:
		return "该员工"
	}
}
