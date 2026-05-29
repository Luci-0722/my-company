package api

import (
	"net/http"
	"sort"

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
		"description":    employee.Description,
		"createdAt":      employee.CreatedAt,
		"updatedAt":      employee.UpdatedAt,
	}
}
