package api

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/memory"
)

const maxEmployeeMemoryFileSize = 1024 * 1024
const maxCustomAppearanceImageSize = 2 * 1024 * 1024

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
		"id":                    employee.ID,
		"agentType":             employee.AgentType,
		"participantId":         employee.ParticipantID,
		"conversationId":        employee.ConversationID,
		"workspacePath":         employee.WorkspacePath,
		"teamId":                employee.TeamID,
		"teamName":              employee.TeamName,
		"name":                  employee.Name,
		"title":                 employee.Title,
		"role":                  employee.Role,
		"status":                employee.Status,
		"appearance":            employee.Appearance,
		"customAppearanceImage": employee.CustomAppearanceImage,
		"gender":                employee.Gender,
		"modelName":             employee.ModelName,
		"toolboxOverride":       employee.ToolboxOverride,
		"description":           employee.Description,
		"createdAt":             employee.CreatedAt,
		"updatedAt":             employee.UpdatedAt,
	}
}

func (s *Server) handleEmployeeAction(w http.ResponseWriter, r *http.Request) {
	prefix := "/api/employees/"
	if strings.HasPrefix(r.URL.Path, "/v1/employees/") {
		prefix = "/v1/employees/"
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, prefix), "/")
	parts := strings.Split(rest, "/")
	if len(parts) == 0 || parts[0] == "" || len(parts) > 4 {
		http.NotFound(w, r)
		return
	}
	id, err := url.PathUnescape(parts[0])
	if err != nil || strings.TrimSpace(id) == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		if len(parts) == 2 && parts[1] == "memory" {
			s.handleEmployeeMemory(w, r, domain.ID(id))
			return
		}
		if len(parts) == 4 && parts[1] == "memory" && parts[2] == "raw" {
			messageID, err := url.PathUnescape(parts[3])
			if err != nil || strings.TrimSpace(messageID) == "" {
				http.NotFound(w, r)
				return
			}
			s.handleEmployeeRawMemory(w, r, domain.ID(id), domain.ID(messageID))
			return
		}
		http.NotFound(w, r)
	case http.MethodPatch:
		if len(parts) != 1 {
			http.NotFound(w, r)
			return
		}
		s.handleUpdateEmployeeModel(w, r, domain.ID(id))
	case http.MethodDelete:
		if len(parts) != 1 {
			http.NotFound(w, r)
			return
		}
		s.handleFireEmployee(w, r, domain.ID(id))
	default:
		http.NotFound(w, r)
	}
}

type employeeRawMemoryStore interface {
	ReadRawMemoryMessages(ctx context.Context, conversationID domain.ID, agentID string, messageIDs []domain.ID) ([]domain.Message, error)
}

func (s *Server) handleEmployeeMemory(w http.ResponseWriter, r *http.Request, id domain.ID) {
	employee, err := s.store.GetEmployee(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if employee.ConversationID == "" || strings.TrimSpace(employee.ParticipantID) == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("该员工还没有绑定可查看的会话记忆"))
		return
	}
	rootPath := s.memoryRootPath()
	workspacePath := memory.AgentWorkspacePath(rootPath, employee.ConversationID, employee.ParticipantID)
	memoryPath := filepath.Join(workspacePath, "memory")
	files, err := readEmployeeMemoryFiles(memoryPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	memoryFiles, historyFiles := splitEmployeeMemoryFiles(files)
	writeJSON(w, http.StatusOK, map[string]any{
		"employee":     employeePayload(employee),
		"rootPath":     memoryPath,
		"files":        files,
		"graph":        buildEmployeeMemoryGraph(files),
		"memoryFiles":  memoryFiles,
		"historyFiles": historyFiles,
		"fileCount":    len(files),
	})
}

func (s *Server) handleEmployeeRawMemory(w http.ResponseWriter, r *http.Request, employeeID domain.ID, messageID domain.ID) {
	employee, err := s.store.GetEmployee(r.Context(), employeeID)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if employee.ConversationID == "" || strings.TrimSpace(employee.ParticipantID) == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("该员工还没有绑定可查看的会话记忆"))
		return
	}
	reader, ok := s.store.(employeeRawMemoryStore)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("当前存储不支持读取原始记忆证据"))
		return
	}
	messages, err := reader.ReadRawMemoryMessages(r.Context(), employee.ConversationID, employee.ParticipantID, []domain.ID{messageID})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if len(messages) == 0 {
		writeError(w, http.StatusNotFound, fmt.Errorf("未找到该员工的原始消息证据"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": rawMemoryMessagePayload(messages[0])})
}

func rawMemoryMessagePayload(message domain.Message) map[string]any {
	payload := messagePayload(message)
	if len(message.ToolCalls) > 0 {
		payload["toolCalls"] = message.ToolCalls
	}
	if message.ToolResult != nil {
		payload["toolResult"] = message.ToolResult
	}
	return payload
}

func (s *Server) memoryRootPath() string {
	if s == nil || s.runtime == nil || s.runtime.Memory == nil {
		return ""
	}
	if provider, ok := s.runtime.Memory.(interface{ RootPath() string }); ok {
		return provider.RootPath()
	}
	return ""
}

type employeeMemoryFile struct {
	Path       string    `json:"path"`
	Category   string    `json:"category"`
	Content    string    `json:"content"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modifiedAt"`
}

type employeeMemoryGraph struct {
	Nodes []employeeMemoryGraphNode `json:"nodes"`
	Edges []employeeMemoryGraphEdge `json:"edges"`
}

type employeeMemoryGraphNode struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Category string `json:"category"`
}

type employeeMemoryGraphEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

func readEmployeeMemoryFiles(memoryPath string) ([]employeeMemoryFile, error) {
	info, err := os.Stat(memoryPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []employeeMemoryFile{}, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return []employeeMemoryFile{}, nil
	}
	files := make([]employeeMemoryFile, 0)
	err = filepath.WalkDir(memoryPath, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if info.Size() > maxEmployeeMemoryFileSize {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relativePath, err := filepath.Rel(memoryPath, path)
		if err != nil {
			return err
		}
		slashPath := filepath.ToSlash(relativePath)
		files = append(files, employeeMemoryFile{
			Path:       slashPath,
			Category:   employeeMemoryFileCategory(slashPath),
			Content:    string(content),
			Size:       info.Size(),
			ModifiedAt: info.ModTime(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].Path < files[j].Path
	})
	return files, nil
}

func splitEmployeeMemoryFiles(files []employeeMemoryFile) ([]employeeMemoryFile, []employeeMemoryFile) {
	memoryFiles := make([]employeeMemoryFile, 0, len(files))
	historyFiles := make([]employeeMemoryFile, 0)
	for _, file := range files {
		if file.Category == "history" {
			historyFiles = append(historyFiles, file)
			continue
		}
		memoryFiles = append(memoryFiles, file)
	}
	return memoryFiles, historyFiles
}

var employeeMemoryWikiLinkPattern = regexp.MustCompile(`\[\[([^\]]+)\]\]`)

func buildEmployeeMemoryGraph(files []employeeMemoryFile) employeeMemoryGraph {
	nodeByID := make(map[string]employeeMemoryGraphNode, len(files))
	edgeSeen := make(map[string]bool)
	edges := make([]employeeMemoryGraphEdge, 0)
	for _, file := range files {
		nodeByID[file.Path] = employeeMemoryGraphNode{
			ID:       file.Path,
			Label:    employeeMemoryGraphLabel(file.Path),
			Category: file.Category,
		}
	}
	for _, file := range files {
		for _, match := range employeeMemoryWikiLinkPattern.FindAllStringSubmatch(file.Content, -1) {
			target := strings.TrimSpace(match[1])
			if target == "" {
				continue
			}
			edgeType := "memory"
			if strings.HasPrefix(target, "raw:") {
				edgeType = "raw"
				if _, ok := nodeByID[target]; !ok {
					nodeByID[target] = employeeMemoryGraphNode{ID: target, Label: strings.TrimPrefix(target, "raw:"), Category: "raw"}
				}
			} else {
				target = strings.Trim(filepath.ToSlash(target), "/")
				if target == "" {
					continue
				}
				if _, ok := nodeByID[target]; !ok {
					nodeByID[target] = employeeMemoryGraphNode{ID: target, Label: employeeMemoryGraphLabel(target), Category: employeeMemoryFileCategory(target)}
				}
			}
			key := file.Path + "\x00" + target + "\x00" + edgeType
			if edgeSeen[key] {
				continue
			}
			edgeSeen[key] = true
			edges = append(edges, employeeMemoryGraphEdge{From: file.Path, To: target, Type: edgeType})
		}
	}
	nodes := make([]employeeMemoryGraphNode, 0, len(nodeByID))
	for _, node := range nodeByID {
		nodes = append(nodes, node)
	}
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].ID < nodes[j].ID
	})
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From == edges[j].From {
			if edges[i].To == edges[j].To {
				return edges[i].Type < edges[j].Type
			}
			return edges[i].To < edges[j].To
		}
		return edges[i].From < edges[j].From
	})
	return employeeMemoryGraph{Nodes: nodes, Edges: edges}
}

func employeeMemoryGraphLabel(path string) string {
	base := filepath.Base(filepath.ToSlash(path))
	label := strings.TrimSuffix(base, filepath.Ext(base))
	if label == "" || label == "." {
		return path
	}
	return label
}

func employeeMemoryFileCategory(path string) string {
	path = strings.Trim(filepath.ToSlash(path), "/")
	switch {
	case path == "current.md":
		return "current"
	case path == "index.md":
		return "index"
	case strings.HasPrefix(path, "history/"):
		return "history"
	case strings.HasPrefix(path, "topics/"):
		return "topic"
	case strings.HasPrefix(path, "episodes/"):
		return "episode"
	case strings.HasPrefix(path, "facts/"):
		return "fact"
	case strings.HasPrefix(path, "skills/"):
		return "skill"
	case strings.HasPrefix(path, "archive/"):
		return "archive"
	default:
		return "memory"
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
	now := time.Now().UTC()
	previousName := strings.TrimSpace(employee.Name)
	nameChanged := false
	previousGender := domain.NormalizeEmployeeGender(employee.Gender)
	genderChanged := false
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("请输入有效的员工姓名"))
			return
		}
		nameChanged = previousName != name
		employee.Name = name
	}
	if req.ModelName != nil {
		employee.ModelName = strings.TrimSpace(*req.ModelName)
	}
	if req.Gender != nil {
		gender := domain.NormalizeEmployeeGender(*req.Gender)
		if gender == "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("请选择有效的员工性别"))
			return
		}
		options := domain.EmployeeAppearanceOptionsForGender(employee.Role, employee.AgentType, gender)
		if len(options) == 0 {
			writeError(w, http.StatusBadRequest, fmt.Errorf("当前岗位没有可用的对应性别形象"))
			return
		}
		genderChanged = previousGender != gender
		employee.Gender = gender
		if !employeeAppearanceAllowed(employee.Role, employee.AgentType, employee.Gender, employee.Appearance) {
			employee.Appearance = options[0]
		}
	}
	if req.Appearance != nil {
		appearance := strings.TrimSpace(*req.Appearance)
		gender := domain.NormalizeEmployeeGender(employee.Gender)
		if gender == "" {
			gender = domain.EmployeeGenderFromAppearance(appearance)
		}
		if !employeeAppearanceAllowed(employee.Role, employee.AgentType, gender, appearance) {
			writeError(w, http.StatusBadRequest, fmt.Errorf("请选择同性别的员工形象"))
			return
		}
		employee.Gender = gender
		employee.Appearance = appearance
		employee.CustomAppearanceImage = ""
	}
	if req.CustomAppearanceImage != nil {
		image := strings.TrimSpace(*req.CustomAppearanceImage)
		if image != "" {
			if err := validateCustomAppearanceImage(image); err != nil {
				writeError(w, http.StatusBadRequest, err)
				return
			}
		}
		employee.CustomAppearanceImage = image
	}
	if (req.Name != nil || req.Appearance != nil || req.CustomAppearanceImage != nil || req.Gender != nil) && employee.ConversationID != "" && strings.TrimSpace(employee.ParticipantID) != "" {
		if err := s.store.UpdateConversationParticipants(r.Context(), employee.ConversationID, func(conversation domain.Conversation) (domain.Conversation, error) {
			for index := range conversation.Participants {
				participant := &conversation.Participants[index]
				if participant.ID == employee.ParticipantID || participant.EmployeeID == string(employee.ID) {
					participant.Name = employee.Name
					participant.Appearance = employee.Appearance
					participant.CustomAppearanceImage = employee.CustomAppearanceImage
					participant.Gender = employee.Gender
				}
			}
			conversation.UpdatedAt = now
			return conversation, nil
		}); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	if req.UseDefaultToolbox != nil && *req.UseDefaultToolbox {
		employee.ToolboxOverride = nil
	} else if req.ToolboxOverride != nil {
		toolbox := normalizeEmployeeToolboxOverride(*req.ToolboxOverride)
		employee.ToolboxOverride = &toolbox
	}
	employee.UpdatedAt = now
	if err := s.store.UpdateEmployee(r.Context(), employee); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if nameChanged && employee.ConversationID != "" && strings.TrimSpace(employee.ParticipantID) != "" {
		if err := s.enqueueEmployeeNameChangeMemory(r.Context(), employee, now); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	if genderChanged && employee.ConversationID != "" && strings.TrimSpace(employee.ParticipantID) != "" {
		if err := s.enqueueEmployeeGenderChangeMemory(r.Context(), employee, now); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"employee": employeePayload(employee)})
}

func (s *Server) enqueueEmployeeNameChangeMemory(ctx context.Context, employee domain.Employee, now time.Time) error {
	name := strings.TrimSpace(employee.Name)
	if name == "" {
		return nil
	}
	return s.store.EnqueueAgentInboxMessage(ctx, domain.AgentInboxMessage{
		ConversationID: employee.ConversationID,
		AgentID:        employee.ParticipantID,
		EmployeeID:     employee.ID,
		Role:           domain.RoleSystem,
		Content:        fmt.Sprintf("<system message> 你的姓名已经更改为“%s”。", name),
		Source:         domain.AgentInboxSourceProfileChange,
		Mode:           domain.AgentInboxModeInjectOnly,
		AvailableAt:    now,
		CreatedAt:      now,
		Metadata: map[string]any{
			"field":      "name",
			"employeeId": string(employee.ID),
			"name":       name,
		},
	})
}

func (s *Server) enqueueEmployeeGenderChangeMemory(ctx context.Context, employee domain.Employee, now time.Time) error {
	label := domain.EmployeeGenderLabel(employee.Gender)
	if label == "" {
		return nil
	}
	return s.store.EnqueueAgentInboxMessage(ctx, domain.AgentInboxMessage{
		ConversationID: employee.ConversationID,
		AgentID:        employee.ParticipantID,
		EmployeeID:     employee.ID,
		Role:           domain.RoleSystem,
		Content:        fmt.Sprintf("<system message> 你的性别已经更改为“%s”。", label),
		Source:         domain.AgentInboxSourceProfileChange,
		Mode:           domain.AgentInboxModeInjectOnly,
		AvailableAt:    now,
		CreatedAt:      now,
		Metadata: map[string]any{
			"field":      "gender",
			"employeeId": string(employee.ID),
			"gender":     string(employee.Gender),
		},
	})
}

func normalizeEmployeeToolboxOverride(toolbox domain.AgentToolboxConfig) domain.AgentToolboxConfig {
	return domain.AgentToolboxConfig{
		ToolGroups:    uniqueTrimmedStrings(toolbox.ToolGroups),
		Tools:         uniqueTrimmedStrings(toolbox.Tools),
		DisabledTools: uniqueTrimmedStrings(toolbox.DisabledTools),
		Skills:        uniqueTrimmedStrings(toolbox.Skills),
		MCPServers:    uniqueTrimmedStrings(toolbox.MCPServers),
	}
}

func uniqueTrimmedStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func employeeAppearanceAllowed(role domain.EmployeeRole, agentType string, gender domain.EmployeeGender, appearance string) bool {
	if appearance == "" {
		return false
	}
	for _, option := range domain.EmployeeAppearanceOptionsForGender(role, agentType, gender) {
		if appearance == option {
			return true
		}
	}
	return false
}

func validateCustomAppearanceImage(value string) error {
	if len(value) > maxCustomAppearanceImageSize {
		return fmt.Errorf("自定义形象图片不能超过 2MB")
	}
	if !strings.HasPrefix(value, "data:image/") || !strings.Contains(value, ";base64,") {
		return fmt.Errorf("请选择有效的图片文件")
	}
	return nil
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
