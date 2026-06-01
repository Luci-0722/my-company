package notices

import (
	"context"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

const (
	companyCommunicationTargetID = "company"
	teamManagementTargetID       = "team"
	groupTargetID                = "group"
	maxNoticeSummaryRunes        = 120
)

// TargetCount 是一个前端红点入口的未读数量。
type TargetCount struct {
	Scope          domain.MessageNoticeScope      `json:"scope"`
	ConversationID domain.ID                      `json:"conversationId,omitempty"`
	TargetType     domain.MessageNoticeTargetType `json:"targetType"`
	TargetID       string                         `json:"targetId"`
	Count          int                            `json:"count"`
}

// Summary 汇总所有未读提醒，供前端渲染红点。
type Summary struct {
	TotalUnread                   int                          `json:"totalUnread"`
	ByConversation                map[domain.ID]int            `json:"byConversation"`
	ByTarget                      []TargetCount                `json:"byTarget"`
	CompanyCommunicationUnread    int                          `json:"companyCommunicationUnread"`
	TeamManagementUnread          int                          `json:"teamManagementUnread"`
	ConversationTargetUnread      map[domain.ID]int            `json:"conversationTargetUnread"`
	ConversationAgentTargetUnread map[domain.ID]map[string]int `json:"conversationAgentTargetUnread"`
}

// Service 维护消息提醒，提醒用于 UI 未读红点，不替代运行时事件流。
type Service struct {
	Store store.Store
}

// RunFinished 在员工运行进入终态时创建未读提醒。
func (s Service) RunFinished(ctx context.Context, conversation domain.Conversation, run domain.Run) error {
	if s.Store == nil || run.ID == "" || run.ConversationID == "" || run.AgentID == "" {
		return nil
	}
	kind := domain.MessageNoticeKindRunCompleted
	title := "员工已完成任务"
	switch run.Status {
	case domain.RunFailed:
		kind = domain.MessageNoticeKindRunFailed
		title = "员工运行失败"
	case domain.RunCancelled:
		kind = domain.MessageNoticeKindRunCancelled
		title = "员工运行已取消"
	case domain.RunCompleted:
		kind = domain.MessageNoticeKindRunCompleted
	default:
		return nil
	}
	agent := findConversationAgent(conversation.Participants, run.AgentID)
	if agent.Name != "" {
		title = agent.Name + "：" + title
	}
	notice := domain.MessageNotice{
		ID:             domain.NewID("notice"),
		Scope:          domain.MessageNoticeScopeConversation,
		Kind:           kind,
		Status:         domain.MessageNoticeStatusUnread,
		ConversationID: run.ConversationID,
		RunID:          run.ID,
		AgentID:        run.AgentID,
		EmployeeID:     domain.ID(agent.EmployeeID),
		TargetType:     domain.MessageNoticeTargetAgent,
		TargetID:       run.AgentID,
		Title:          title,
		Summary:        s.runSummary(ctx, run),
		CreatedAt:      noticeCreatedAt(run),
	}
	return s.Store.CreateMessageNotice(ctx, notice)
}

// AgentMessageDelivered 在员工私聊投递后给目标员工入口创建未读提醒。
func (s Service) AgentMessageDelivered(ctx context.Context, conversation domain.Conversation, runID domain.ID, messageID domain.ID, fromName string, target domain.ConversationAgent, content string) error {
	if s.Store == nil || conversation.ID == "" || target.ID == "" {
		return nil
	}
	title := strings.TrimSpace(fromName)
	if title == "" {
		title = "员工消息"
	} else {
		title += " 发来消息"
	}
	return s.Store.CreateMessageNotice(ctx, domain.MessageNotice{
		ID:             domain.NewID("notice"),
		Scope:          domain.MessageNoticeScopeConversation,
		Kind:           domain.MessageNoticeKindDirectMessage,
		Status:         domain.MessageNoticeStatusUnread,
		ConversationID: conversation.ID,
		RunID:          runID,
		MessageID:      messageID,
		AgentID:        target.ID,
		EmployeeID:     domain.ID(target.EmployeeID),
		TargetType:     domain.MessageNoticeTargetAgent,
		TargetID:       target.ID,
		Title:          title,
		Summary:        compactNoticeSummary(content),
		CreatedAt:      time.Now().UTC(),
	})
}

// GroupMessageDelivered 在群聊消息投递后给群聊入口创建未读提醒。
func (s Service) GroupMessageDelivered(ctx context.Context, conversation domain.Conversation, runID domain.ID, groupMessageID domain.ID, fromName string, content string) error {
	if s.Store == nil || conversation.ID == "" {
		return nil
	}
	title := strings.TrimSpace(fromName)
	if title == "" {
		title = "群聊有新消息"
	} else {
		title += " 在群聊发言"
	}
	return s.Store.CreateMessageNotice(ctx, domain.MessageNotice{
		ID:             domain.NewID("notice"),
		Scope:          domain.MessageNoticeScopeConversation,
		Kind:           domain.MessageNoticeKindGroupMessage,
		Status:         domain.MessageNoticeStatusUnread,
		ConversationID: conversation.ID,
		RunID:          runID,
		MessageID:      groupMessageID,
		AgentID:        groupTargetID,
		TargetType:     domain.MessageNoticeTargetGroup,
		TargetID:       groupTargetID,
		Title:          title,
		Summary:        compactNoticeSummary(content),
		CreatedAt:      time.Now().UTC(),
	})
}

// CompanyMessageDelivered 在公司通讯消息投递后给公司通讯入口创建未读提醒。
func (s Service) CompanyMessageDelivered(ctx context.Context, targetConversation domain.Conversation, runID domain.ID, messageID domain.ID, fromName string, target domain.ConversationAgent, content string) error {
	if s.Store == nil {
		return nil
	}
	title := strings.TrimSpace(fromName)
	if title == "" {
		title = "公司通讯有新消息"
	} else {
		title += " 发来公司消息"
	}
	return s.Store.CreateMessageNotice(ctx, domain.MessageNotice{
		ID:             domain.NewID("notice"),
		Scope:          domain.MessageNoticeScopeCompany,
		Kind:           domain.MessageNoticeKindCompanyMessage,
		Status:         domain.MessageNoticeStatusUnread,
		ConversationID: targetConversation.ID,
		RunID:          runID,
		MessageID:      messageID,
		AgentID:        target.ID,
		EmployeeID:     domain.ID(target.EmployeeID),
		TargetType:     domain.MessageNoticeTargetCompanyCommunication,
		TargetID:       companyCommunicationTargetID,
		Title:          title,
		Summary:        compactNoticeSummary(content),
		CreatedAt:      time.Now().UTC(),
	})
}

// TeamManagementChanged 给团队管理入口创建未读提醒。
func (s Service) TeamManagementChanged(ctx context.Context, conversationID domain.ID, title string, summary string) error {
	if s.Store == nil {
		return nil
	}
	if strings.TrimSpace(title) == "" {
		title = "团队管理有待查看内容"
	}
	return s.Store.CreateMessageNotice(ctx, domain.MessageNotice{
		ID:             domain.NewID("notice"),
		Scope:          domain.MessageNoticeScopeManagement,
		Kind:           domain.MessageNoticeKindManagement,
		Status:         domain.MessageNoticeStatusUnread,
		ConversationID: conversationID,
		TargetType:     domain.MessageNoticeTargetTeamManagement,
		TargetID:       teamManagementTargetID,
		Title:          title,
		Summary:        compactNoticeSummary(summary),
		CreatedAt:      time.Now().UTC(),
	})
}

// List 返回提醒列表。
func (s Service) List(ctx context.Context, filter domain.MessageNoticeFilter) ([]domain.MessageNotice, error) {
	if s.Store == nil {
		return nil, nil
	}
	return s.Store.ListMessageNotices(ctx, filter)
}

// MarkRead 将匹配范围标记为已读。
func (s Service) MarkRead(ctx context.Context, filter domain.MessageNoticeFilter) (int, error) {
	if s.Store == nil {
		return 0, nil
	}
	return s.Store.MarkMessageNoticesRead(ctx, filter, time.Now().UTC())
}

// Summary 返回未读提醒汇总。
func (s Service) Summary(ctx context.Context) (Summary, error) {
	summary := Summary{
		ByConversation:                map[domain.ID]int{},
		ConversationTargetUnread:      map[domain.ID]int{},
		ConversationAgentTargetUnread: map[domain.ID]map[string]int{},
	}
	if s.Store == nil {
		return summary, nil
	}
	notices, err := s.Store.ListMessageNotices(ctx, domain.MessageNoticeFilter{Status: domain.MessageNoticeStatusUnread})
	if err != nil {
		return summary, err
	}
	targets := map[string]TargetCount{}
	for _, notice := range notices {
		summary.TotalUnread++
		if notice.ConversationID != "" {
			summary.ByConversation[notice.ConversationID]++
		}
		key := string(notice.ConversationID) + "\x00" + string(notice.TargetType) + "\x00" + notice.TargetID
		target := targets[key]
		target.Scope = notice.Scope
		target.ConversationID = notice.ConversationID
		target.TargetType = notice.TargetType
		target.TargetID = notice.TargetID
		target.Count++
		targets[key] = target
		switch notice.TargetType {
		case domain.MessageNoticeTargetCompanyCommunication:
			summary.CompanyCommunicationUnread++
		case domain.MessageNoticeTargetTeamManagement:
			summary.TeamManagementUnread++
		case domain.MessageNoticeTargetGroup:
			summary.CompanyCommunicationUnread++
			if notice.ConversationID != "" {
				summary.ConversationTargetUnread[notice.ConversationID] += 1
			}
		case domain.MessageNoticeTargetAgent:
			summary.CompanyCommunicationUnread++
			if notice.ConversationID != "" && notice.TargetID != "" {
				if summary.ConversationAgentTargetUnread[notice.ConversationID] == nil {
					summary.ConversationAgentTargetUnread[notice.ConversationID] = map[string]int{}
				}
				summary.ConversationAgentTargetUnread[notice.ConversationID][notice.TargetID] += 1
			}
		}
	}
	for _, target := range targets {
		summary.ByTarget = append(summary.ByTarget, target)
	}
	sort.Slice(summary.ByTarget, func(i, j int) bool {
		left := summary.ByTarget[i]
		right := summary.ByTarget[j]
		if left.ConversationID != right.ConversationID {
			return left.ConversationID < right.ConversationID
		}
		if left.TargetType != right.TargetType {
			return left.TargetType < right.TargetType
		}
		return left.TargetID < right.TargetID
	})
	return summary, nil
}

func (s Service) runSummary(ctx context.Context, run domain.Run) string {
	messages, err := s.Store.ListMessages(ctx, run.ConversationID)
	if err != nil {
		return compactNoticeSummary(run.Error)
	}
	for index := len(messages) - 1; index >= 0; index-- {
		message := messages[index]
		if message.RunID != run.ID || message.Role != domain.RoleAssistant {
			continue
		}
		return compactNoticeSummary(contentBlocksText(message.Content))
	}
	return compactNoticeSummary(run.Error)
}

func findConversationAgent(agents []domain.ConversationAgent, agentID string) domain.ConversationAgent {
	for _, agent := range agents {
		if agent.ID == agentID {
			return agent
		}
	}
	return domain.ConversationAgent{ID: agentID}
}

func contentBlocksText(blocks []domain.ContentBlock) string {
	var builder strings.Builder
	for _, block := range blocks {
		switch block.Type {
		case domain.ContentText:
			builder.WriteString(block.Text)
		case domain.ContentImageURL:
			if builder.Len() > 0 {
				builder.WriteString("\n")
			}
			builder.WriteString("[图片]")
		}
	}
	return strings.TrimSpace(builder.String())
}

func compactNoticeSummary(value string) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= maxNoticeSummaryRunes {
		return string(runes)
	}
	return string(runes[:maxNoticeSummaryRunes]) + "..."
}

func noticeCreatedAt(run domain.Run) time.Time {
	if !run.FinishedAt.IsZero() {
		return run.FinishedAt
	}
	return time.Now().UTC()
}
