package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
	"nocode_go/internal/teamtask"
)

type teamTaskCreateRequest struct {
	TeamID                  string                  `json:"teamId"`
	ParentTaskID            domain.ID               `json:"parentTaskId"`
	DependencyTaskIDs       []domain.ID             `json:"dependencyTaskIds"`
	Title                   string                  `json:"title"`
	Detail                  string                  `json:"detail"`
	AcceptanceCriteria      string                  `json:"acceptanceCriteria"`
	Priority                domain.TeamTaskPriority `json:"priority"`
	AssigneeEmployeeID      domain.ID               `json:"assigneeEmployeeId"`
	CollaboratorEmployeeIDs []domain.ID             `json:"collaboratorEmployeeIds"`
	DueAt                   *time.Time              `json:"dueAt"`
}

type teamTaskUpdateRequest struct {
	ExpectedRevision        int64                    `json:"expectedRevision"`
	Title                   *string                  `json:"title"`
	Detail                  *string                  `json:"detail"`
	AcceptanceCriteria      *string                  `json:"acceptanceCriteria"`
	Priority                *domain.TeamTaskPriority `json:"priority"`
	CollaboratorEmployeeIDs *[]domain.ID             `json:"collaboratorEmployeeIds"`
	DueAt                   *time.Time               `json:"dueAt"`
}

type teamTaskActionRequest struct {
	ExpectedRevision     int64     `json:"expectedRevision"`
	AssigneeEmployeeID   domain.ID `json:"assigneeEmployeeId"`
	ResultSummary        string    `json:"resultSummary"`
	VerificationEvidence []string  `json:"verificationEvidence"`
	Blocker              string    `json:"blocker"`
	Feedback             string    `json:"feedback"`
	CancelReason         string    `json:"reason"`
}

type teamTaskPayload struct {
	domain.TeamTask
	Progress domain.TeamTaskProgress    `json:"progress"`
	Plans    []domain.TeamTaskAgentPlan `json:"plans,omitempty"`
}

func (s *Server) handleCompanyTeamTasks(w http.ResponseWriter, r *http.Request) {
	service := teamtask.Service{Store: s.store}
	scope := teamtask.Scope{Company: true, CanManage: true}
	if r.Method == http.MethodGet {
		tasks, err := service.List(r.Context(), scope, teamTaskFilterFromRequest(r))
		if err != nil {
			s.writeTeamTaskError(w, err)
			return
		}
		payloads, err := s.teamTaskPayloads(r.Context(), service, tasks)
		if err != nil {
			s.writeTeamTaskError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"tasks": payloads})
		return
	}
	var request teamTaskCreateRequest
	if err := readJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请检查任务内容"))
		return
	}
	task, err := service.Create(r.Context(), scope, request.createInput(""))
	if err != nil {
		s.writeTeamTaskError(w, err)
		return
	}
	task = s.afterTeamTaskMutation(r.Context(), task, "create", scope.ActorEmployeeID)
	s.writeTeamTaskPayload(w, r.Context(), http.StatusCreated, service, task, false)
}

func (s *Server) handleCompanyTeamTask(w http.ResponseWriter, r *http.Request) {
	s.handleTeamTaskMutation(w, r, teamtask.Scope{Company: true, CanManage: true}, domain.ID(r.PathValue("taskId")))
}

func (s *Server) handleConversationTeamTasks(w http.ResponseWriter, r *http.Request) {
	conversation, err := s.teamConversation(r.Context(), domain.ID(r.PathValue("conversationId")))
	if err != nil {
		s.writeTeamTaskError(w, err)
		return
	}
	service := teamtask.Service{Store: s.store}
	scope := teamtask.Scope{TeamID: conversation.TeamID, CanManage: true}
	if r.Method == http.MethodGet {
		filter := teamTaskFilterFromRequest(r)
		filter.ConversationID = conversation.ID
		tasks, err := service.List(r.Context(), scope, filter)
		if err != nil {
			s.writeTeamTaskError(w, err)
			return
		}
		payloads, err := s.teamTaskPayloads(r.Context(), service, tasks)
		if err != nil {
			s.writeTeamTaskError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"tasks": payloads})
		return
	}
	var request teamTaskCreateRequest
	if err := readJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请检查任务内容"))
		return
	}
	task, err := service.Create(r.Context(), scope, request.createInput(conversation.ID))
	if err != nil {
		s.writeTeamTaskError(w, err)
		return
	}
	task = s.afterTeamTaskMutation(r.Context(), task, "create", scope.ActorEmployeeID)
	s.writeTeamTaskPayload(w, r.Context(), http.StatusCreated, service, task, false)
}

func (s *Server) handleConversationTeamTask(w http.ResponseWriter, r *http.Request) {
	conversation, err := s.teamConversation(r.Context(), domain.ID(r.PathValue("conversationId")))
	if err != nil {
		s.writeTeamTaskError(w, err)
		return
	}
	s.handleTeamTaskMutation(w, r, teamtask.Scope{TeamID: conversation.TeamID, CanManage: true}, domain.ID(r.PathValue("taskId")))
}

func (s *Server) handleTeamTaskMutation(w http.ResponseWriter, r *http.Request, scope teamtask.Scope, taskID domain.ID) {
	service := teamtask.Service{Store: s.store}
	if r.Method == http.MethodGet {
		task, err := service.Get(r.Context(), scope, taskID)
		if err != nil {
			s.writeTeamTaskError(w, err)
			return
		}
		s.writeTeamTaskPayload(w, r.Context(), http.StatusOK, service, task, true)
		return
	}
	if r.Method == http.MethodPatch {
		var request teamTaskUpdateRequest
		if err := readJSON(r, &request); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("请检查任务内容"))
			return
		}
		task, err := service.Update(r.Context(), scope, taskID, request.ExpectedRevision, teamtask.UpdateInput{
			Title: request.Title, Detail: request.Detail, AcceptanceCriteria: request.AcceptanceCriteria,
			Priority: request.Priority, CollaboratorEmployeeIDs: request.CollaboratorEmployeeIDs, DueAt: request.DueAt,
		})
		if err != nil {
			s.writeTeamTaskError(w, err)
			return
		}
		task = s.afterTeamTaskMutation(r.Context(), task, "update", scope.ActorEmployeeID)
		s.writeTeamTaskPayload(w, r.Context(), http.StatusOK, service, task, false)
		return
	}
	action := strings.TrimSpace(r.PathValue("action"))
	var request teamTaskActionRequest
	if err := readJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("请检查任务操作内容"))
		return
	}
	// 本地看板 UI 代表董事长操作；拖入待验收时仍使用卡片已指定的负责人身份校验参与关系。
	if (action == "claim" || action == "submit") && !scope.Company && scope.ActorEmployeeID == "" {
		if current, readErr := service.Get(r.Context(), scope, taskID); readErr == nil {
			scope.ActorEmployeeID = current.AssigneeEmployeeID
		}
	}
	task, err := service.Action(r.Context(), scope, taskID, teamtask.ActionInput{
		Action: action, ExpectedRevision: request.ExpectedRevision, AssigneeEmployeeID: request.AssigneeEmployeeID,
		ResultSummary: request.ResultSummary, VerificationEvidence: request.VerificationEvidence,
		Blocker: request.Blocker, Feedback: request.Feedback, CancelReason: request.CancelReason,
	})
	if err != nil {
		s.writeTeamTaskError(w, err)
		return
	}
	task = s.afterTeamTaskMutation(r.Context(), task, action, scope.ActorEmployeeID)
	s.writeTeamTaskPayload(w, r.Context(), http.StatusOK, service, task, false)
}

func (s *Server) teamTaskPayloads(ctx context.Context, service teamtask.Service, tasks []domain.TeamTask) ([]teamTaskPayload, error) {
	payloads := make([]teamTaskPayload, 0, len(tasks))
	for _, task := range tasks {
		progress, err := service.Progress(ctx, task)
		if err != nil {
			return nil, err
		}
		payloads = append(payloads, teamTaskPayload{TeamTask: task, Progress: progress})
	}
	return payloads, nil
}

func (s *Server) writeTeamTaskPayload(w http.ResponseWriter, ctx context.Context, status int, service teamtask.Service, task domain.TeamTask, includePlans bool) {
	progress, err := service.Progress(ctx, task)
	if err != nil {
		s.writeTeamTaskError(w, err)
		return
	}
	payload := teamTaskPayload{TeamTask: task, Progress: progress}
	if includePlans {
		payload.Plans, err = service.Plans(ctx, task)
		if err != nil {
			s.writeTeamTaskError(w, err)
			return
		}
	}
	writeJSON(w, status, map[string]any{"task": payload})
}

func (request teamTaskCreateRequest) createInput(conversationID domain.ID) teamtask.CreateInput {
	return teamtask.CreateInput{
		TeamID: request.TeamID, ConversationID: conversationID, ParentTaskID: request.ParentTaskID, DependencyTaskIDs: request.DependencyTaskIDs,
		Title: request.Title, Detail: request.Detail, AcceptanceCriteria: request.AcceptanceCriteria,
		Priority: request.Priority, AssigneeEmployeeID: request.AssigneeEmployeeID,
		CollaboratorEmployeeIDs: request.CollaboratorEmployeeIDs, DueAt: request.DueAt,
	}
}

func teamTaskFilterFromRequest(r *http.Request) domain.TeamTaskFilter {
	return domain.TeamTaskFilter{
		TeamID: r.URL.Query().Get("teamId"), Status: domain.TeamTaskStatus(r.URL.Query().Get("status")),
		AssigneeEmployeeID: domain.ID(r.URL.Query().Get("assigneeEmployeeId")), IncludeArchived: r.URL.Query().Get("includeArchived") == "true",
	}
}

func (s *Server) teamConversation(ctx context.Context, conversationID domain.ID) (domain.Conversation, error) {
	conversation, err := s.store.GetConversation(ctx, conversationID)
	if err != nil {
		return domain.Conversation{}, err
	}
	if conversation.Kind != domain.ConversationKindTeam || strings.TrimSpace(conversation.TeamID) == "" {
		return domain.Conversation{}, fmt.Errorf("当前会话不是团队工作会话")
	}
	return conversation, nil
}

func (s *Server) writeTeamTaskError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, store.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, teamtask.ErrRevisionConflict), errors.Is(err, teamtask.ErrPlanRevisionConflict), errors.Is(err, store.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, teamtask.ErrTeamScope):
		status = http.StatusForbidden
	}
	writeError(w, status, err)
}

func (s *Server) afterTeamTaskMutation(ctx context.Context, task domain.TeamTask, action string, actorEmployeeID domain.ID) domain.TeamTask {
	s.publishTeamTaskChanged(ctx, task)
	switch action {
	case "create", "assign", "retry_dispatch", "submit", "accept", "reject", "resume":
		updated, err := s.dispatchTeamTask(ctx, task, teamtask.DispatchRequest{Reason: teamtask.DispatchReasonForAction(action), ActorEmployeeID: actorEmployeeID})
		if updated.ID != "" {
			return updated
		}
		_ = err
	}
	return task
}

func (s *Server) dispatchTeamTask(ctx context.Context, task domain.TeamTask, request teamtask.DispatchRequest) (domain.TeamTask, error) {
	switch task.Status {
	case domain.TeamTaskStatusReview:
		return s.notifyTeamTaskReviewer(ctx, task, request.ActorEmployeeID)
	case domain.TeamTaskStatusCompleted:
		return task, s.advanceTeamTaskFlow(ctx, task)
	case domain.TeamTaskStatusUnclaimed, domain.TeamTaskStatusInProgress:
		return s.dispatchTeamTaskToAssignee(ctx, task, request)
	default:
		return task, nil
	}
}

func (s *Server) dispatchTeamTaskToAssignee(ctx context.Context, task domain.TeamTask, request teamtask.DispatchRequest) (domain.TeamTask, error) {
	pending, err := (teamtask.Service{Store: s.store}).PendingDependencies(ctx, task)
	if err != nil {
		return task, err
	}
	if len(pending) > 0 {
		return task, teamtask.ErrDependenciesPending
	}
	employees, err := s.store.ListEmployees(ctx)
	if err != nil {
		return s.markTeamTaskDispatchFailed(ctx, task, err)
	}
	var target, leader domain.Employee
	for _, employee := range employees {
		if employee.Status != domain.EmployeeStatusActive || employee.TeamID != task.TeamID {
			continue
		}
		if employee.Role == domain.EmployeeRoleTeamLeader {
			leader = employee
		}
		if employee.ID == task.AssigneeEmployeeID {
			target = employee
		}
	}
	if target.ID == "" {
		target = leader
		if target.ID != "" {
			updated, assignErr := (teamtask.Service{Store: s.store}).Action(ctx, teamtask.Scope{Company: true, CanManage: true}, task.ID, teamtask.ActionInput{Action: "assign", ExpectedRevision: task.Revision, AssigneeEmployeeID: target.ID})
			if assignErr != nil {
				return s.markTeamTaskDispatchFailed(ctx, task, assignErr)
			}
			task = updated
			s.publishTeamTaskChanged(ctx, task)
		}
	}
	if target.ID == "" || target.ConversationID == "" || strings.TrimSpace(target.ParticipantID) == "" {
		return s.markTeamTaskDispatchFailed(ctx, task, fmt.Errorf("主责团队没有可用的负责人或指定 Agent"))
	}
	if busy, err := s.assigneeHasActiveTask(ctx, task); err != nil {
		return task, err
	} else if busy {
		return task, teamtask.ErrAssigneeBusy
	}
	if request.ActorEmployeeID == "" || request.ActorEmployeeID != target.ID {
		text := fmt.Sprintf("看板任务已指派给你：[%s] %s\n验收标准：%s\nrevision=%d。开始前请先调用看板工具读取完整任务卡。", task.ID, task.Title, task.AcceptanceCriteria, task.Revision)
		if _, err := s.gateway.DeliverBoardMessageToAgent(ctx, target.ConversationID, target.ParticipantID, text); err != nil {
			return s.markTeamTaskDispatchFailed(ctx, task, err)
		}
	}
	updated, err := (teamtask.Service{Store: s.store}).MarkDispatchResult(ctx, task.ID, task.Revision, true, "")
	if err != nil {
		return task, err
	}
	s.publishTeamTaskChanged(ctx, updated)
	return updated, nil
}

func (s *Server) notifyTeamTaskReviewer(ctx context.Context, task domain.TeamTask, actorEmployeeID domain.ID) (domain.TeamTask, error) {
	if task.Origin == domain.TeamTaskOriginChairman || task.ReviewerNotifiedAt != nil {
		return task, nil
	}
	leader, ok := s.activeTeamTaskEmployee(ctx, task.TeamID, "", domain.EmployeeRoleTeamLeader)
	if !ok || leader.ConversationID == "" || leader.ParticipantID == "" {
		return task, fmt.Errorf("主责团队没有可用的负责人")
	}
	if actorEmployeeID == "" || actorEmployeeID != leader.ID {
		_, err := s.gateway.DeliverBoardNotificationToAgent(ctx, leader.ConversationID, leader.ParticipantID,
			fmt.Sprintf("team-task-review:%s:%d", task.ID, task.Revision),
			fmt.Sprintf("任务流进入验收节点：[%s] %s\n负责人已提交结果和证据，请读取任务卡并验收。验收通过后，系统会自动解锁并唤醒下游任务。", task.ID, task.Title))
		if err != nil {
			return task, err
		}
	}
	updated, err := (teamtask.Service{Store: s.store}).MarkReviewerNotified(ctx, task.ID, task.Revision)
	if errors.Is(err, teamtask.ErrRevisionConflict) {
		latest, readErr := s.store.GetTeamTask(ctx, task.ID)
		if readErr == nil && latest.ReviewerNotifiedAt != nil {
			return latest, nil
		}
	}
	if err == nil {
		s.publishTeamTaskChanged(ctx, updated)
	}
	return updated, err
}

func (s *Server) advanceTeamTaskFlow(ctx context.Context, completed domain.TeamTask) error {
	tasks, err := s.store.ListTeamTasks(ctx, domain.TeamTaskFilter{ConversationID: completed.ConversationID, IncludeArchived: true})
	if err != nil {
		return err
	}
	for _, candidate := range tasks {
		if candidate.Status != domain.TeamTaskStatusUnclaimed || candidate.DispatchStatus != domain.TeamTaskDispatchPending {
			continue
		}
		pending, dependencyErr := (teamtask.Service{Store: s.store}).PendingDependencies(ctx, candidate)
		if dependencyErr != nil || len(pending) > 0 {
			continue
		}
		if _, dispatchErr := s.dispatchTeamTaskToAssignee(ctx, candidate, teamtask.DispatchRequest{Reason: teamtask.DispatchReasonDependencyUnlocked}); dispatchErr != nil && !errors.Is(dispatchErr, teamtask.ErrDependenciesPending) && !errors.Is(dispatchErr, teamtask.ErrAssigneeBusy) {
			return dispatchErr
		}
	}
	if completed.ParentTaskID == "" {
		return nil
	}
	children := make([]domain.TeamTask, 0)
	for _, task := range tasks {
		if task.ParentTaskID == completed.ParentTaskID && task.Status != domain.TeamTaskStatusCancelled {
			children = append(children, task)
		}
	}
	if len(children) == 0 {
		return nil
	}
	for _, child := range children {
		if child.Status != domain.TeamTaskStatusCompleted && child.Status != domain.TeamTaskStatusArchived {
			return nil
		}
	}
	parent, err := s.store.GetTeamTask(ctx, completed.ParentTaskID)
	if err != nil || parent.Status != domain.TeamTaskStatusInProgress || parent.FlowReadyNotifiedAt != nil {
		return err
	}
	owner, ok := s.activeTeamTaskEmployee(ctx, parent.TeamID, parent.AssigneeEmployeeID, "")
	if !ok || owner.ConversationID == "" || owner.ParticipantID == "" {
		return nil
	}
	_, err = s.gateway.DeliverBoardNotificationToAgent(ctx, owner.ConversationID, owner.ParticipantID,
		fmt.Sprintf("team-task-flow-ready:%s", parent.ID),
		fmt.Sprintf("任务流的全部子任务已通过验收：[%s] %s\n请立即读取根任务，完成最终汇总、集成检查并提交验收。", parent.ID, parent.Title))
	if err != nil {
		return err
	}
	updated, err := (teamtask.Service{Store: s.store}).MarkFlowReadyNotified(ctx, parent.ID, parent.Revision)
	if errors.Is(err, teamtask.ErrRevisionConflict) {
		latest, readErr := s.store.GetTeamTask(ctx, parent.ID)
		if readErr == nil && latest.FlowReadyNotifiedAt != nil {
			return nil
		}
	}
	if err == nil {
		s.publishTeamTaskChanged(ctx, updated)
	}
	return err
}

func (s *Server) resumeTeamTaskFlows(ctx context.Context) {
	tasks, err := s.store.ListTeamTasks(ctx, domain.TeamTaskFilter{IncludeArchived: true})
	if err != nil {
		return
	}
	for _, task := range tasks {
		switch {
		case task.Status == domain.TeamTaskStatusReview && task.Origin == domain.TeamTaskOriginTeam && task.ReviewerNotifiedAt == nil:
			_, _ = s.notifyTeamTaskReviewer(ctx, task, "")
		case task.Status == domain.TeamTaskStatusBlocked:
			s.notifyTeamTaskLeaderForBlockedTask(ctx, task)
		case task.DispatchStatus == domain.TeamTaskDispatchFailed:
			s.notifyTeamTaskLeaderForDispatchFailure(ctx, task)
		case task.Status == domain.TeamTaskStatusUnclaimed && task.DispatchStatus == domain.TeamTaskDispatchPending:
			_, _ = s.dispatchTeamTaskToAssignee(ctx, task, teamtask.DispatchRequest{Reason: teamtask.DispatchReasonRecovery})
		case task.Status == domain.TeamTaskStatusCompleted && task.ParentTaskID != "":
			_ = s.advanceTeamTaskFlow(ctx, task)
		}
	}
}

func (s *Server) assigneeHasActiveTask(ctx context.Context, candidate domain.TeamTask) (bool, error) {
	if candidate.AssigneeEmployeeID == "" {
		return false, nil
	}
	tasks, err := s.store.ListTeamTasks(ctx, domain.TeamTaskFilter{ConversationID: candidate.ConversationID, AssigneeEmployeeID: candidate.AssigneeEmployeeID})
	if err != nil {
		return false, err
	}
	for _, task := range tasks {
		if task.ID == candidate.ID || task.DispatchStatus != domain.TeamTaskDispatchStarted {
			continue
		}
		if task.Status == domain.TeamTaskStatusUnclaimed || task.Status == domain.TeamTaskStatusInProgress {
			return true, nil
		}
	}
	return false, nil
}

func (s *Server) activeTeamTaskEmployee(ctx context.Context, teamID string, employeeID domain.ID, role domain.EmployeeRole) (domain.Employee, bool) {
	employees, err := s.store.ListEmployees(ctx)
	if err != nil {
		return domain.Employee{}, false
	}
	for _, employee := range employees {
		if employee.Status != domain.EmployeeStatusActive || employee.TeamID != teamID {
			continue
		}
		if employeeID != "" && employee.ID != employeeID {
			continue
		}
		if role != "" && employee.Role != role {
			continue
		}
		return employee, true
	}
	return domain.Employee{}, false
}

func (s *Server) notifyTeamTaskLeader(ctx context.Context, task domain.TeamTask, notificationKey string, content string) error {
	leader, ok := s.activeTeamTaskEmployee(ctx, task.TeamID, "", domain.EmployeeRoleTeamLeader)
	if !ok || leader.ConversationID == "" || strings.TrimSpace(leader.ParticipantID) == "" {
		return errors.New("主责团队没有可用的负责人")
	}
	if _, err := s.gateway.DeliverBoardNotificationToAgent(ctx, leader.ConversationID, leader.ParticipantID, notificationKey, content); err != nil {
		return fmt.Errorf("通知团队负责人失败: %w", err)
	}
	return nil
}

func (s *Server) notifyTeamTaskLeaderForBlockedTask(ctx context.Context, task domain.TeamTask) {
	if task.Status != domain.TeamTaskStatusBlocked || task.BlockedAt == nil {
		return
	}
	leader, ok := s.activeTeamTaskEmployee(ctx, task.TeamID, "", domain.EmployeeRoleTeamLeader)
	if !ok || leader.ID == task.UpdatedByEmployeeID {
		return
	}
	_ = s.notifyTeamTaskLeader(ctx, task,
		fmt.Sprintf("team-task-blocked:%s:%s", task.ID, task.BlockedAt.UTC().Format(time.RFC3339Nano)),
		fmt.Sprintf("团队任务受阻：[%s] %s\n阻塞原因：%s\n请读取任务卡，协调资源、调整方案，必要时升级董事长决策。", task.ID, task.Title, task.Blocker))
}

func (s *Server) notifyTeamTaskLeaderForDispatchFailure(ctx context.Context, task domain.TeamTask) {
	if task.DispatchStatus != domain.TeamTaskDispatchFailed || task.LastDispatchedAt == nil {
		return
	}
	_ = s.notifyTeamTaskLeader(ctx, task,
		fmt.Sprintf("team-task-dispatch-failed:%s:%s", task.ID, task.LastDispatchedAt.UTC().Format(time.RFC3339Nano)),
		fmt.Sprintf("团队任务派发失败：[%s] %s\n失败原因：%s\n请读取任务卡，检查负责人、依赖和运行状态，并决定重新指派或重试派发。", task.ID, task.Title, task.DispatchMessage))
}

func (s *Server) notifyTeamTaskAssignee(ctx context.Context, task domain.TeamTask, actorEmployeeID domain.ID, content string) error {
	if task.AssigneeEmployeeID == "" {
		return nil
	}
	if actorEmployeeID != "" && actorEmployeeID == task.AssigneeEmployeeID {
		return nil
	}
	assignee, ok := s.activeTeamTaskEmployee(ctx, task.TeamID, task.AssigneeEmployeeID, "")
	if !ok || assignee.ConversationID == "" || strings.TrimSpace(assignee.ParticipantID) == "" {
		return errors.New("任务已更新，但当前负责人无法接收看板消息")
	}
	if _, err := s.gateway.DeliverBoardMessageToAgent(ctx, assignee.ConversationID, assignee.ParticipantID, content); err != nil {
		return fmt.Errorf("任务已更新，但通知负责人失败: %w", err)
	}
	return nil
}

func (s *Server) markTeamTaskDispatchFailed(ctx context.Context, task domain.TeamTask, dispatchErr error) (domain.TeamTask, error) {
	updated, err := (teamtask.Service{Store: s.store}).MarkDispatchResult(ctx, task.ID, task.Revision, false, dispatchErr.Error())
	if err == nil {
		s.publishTeamTaskChanged(ctx, updated)
		return updated, dispatchErr
	}
	return task, dispatchErr
}

func (s *Server) wakeExecutiveAssistantForBlockedTask(ctx context.Context, task domain.TeamTask) {
	employees, err := s.store.ListEmployees(ctx)
	if err != nil {
		return
	}
	for _, employee := range employees {
		if employee.Status == domain.EmployeeStatusActive && employee.Role == domain.EmployeeRoleExecutiveAssistant && employee.ConversationID != "" && employee.ParticipantID != "" {
			_, _ = s.gateway.DeliverBoardMessageToAgent(ctx, employee.ConversationID, employee.ParticipantID, fmt.Sprintf("公司看板出现受阻任务：[%s] %s\n阻塞原因：%s\n请读取公司看板、整理需要董事长或其他团队介入的事项，但不得代替董事长验收。", task.ID, task.Title, task.Blocker))
			return
		}
	}
}
