package teams

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

const teamIDLimit = 9999

// AssignTeamID 为会话分配公司内短团队编号。
func AssignTeamID(ctx context.Context, st store.Store, conversation domain.Conversation) (domain.Conversation, error) {
	if strings.TrimSpace(conversation.TeamID) != "" {
		return conversation, nil
	}
	id, err := NextTeamID(ctx, st)
	if err != nil {
		return conversation, err
	}
	conversation.TeamID = string(id)
	return conversation, nil
}

// NextTeamID 返回下一个可用的团队编号。
func NextTeamID(ctx context.Context, st store.Store) (domain.ID, error) {
	conversations, err := st.ListConversations(ctx)
	if err != nil {
		return "", err
	}
	employees, err := st.ListEmployees(ctx)
	if err != nil {
		return "", err
	}
	used := UsedTeamIDs(conversations)
	for _, employee := range employees {
		teamID := strings.TrimSpace(employee.TeamID)
		if teamID == "" {
			continue
		}
		used[domain.ID(strings.ToUpper(teamID))] = true
	}
	return NextTeamIDFromUsed(used)
}

// UsedTeamIDs 汇总已有团队编号。
func UsedTeamIDs(conversations []domain.Conversation) map[domain.ID]bool {
	used := make(map[domain.ID]bool, len(conversations))
	for _, conversation := range conversations {
		teamId := strings.TrimSpace(conversation.TeamID)
		if teamId == "" {
			continue
		}
		used[domain.ID(strings.ToUpper(teamId))] = true
	}
	return used
}

// NextTeamIDFromUsed 从已占用团队编号集合里挑选下一个可用编号。
func NextTeamIDFromUsed(used map[domain.ID]bool) (domain.ID, error) {
	for index := 1; index <= teamIDLimit; index++ {
		id := domain.ID(fmt.Sprintf("T%04d", index))
		if !used[id] {
			return id, nil
		}
	}
	return "", fmt.Errorf("团队编号已用尽（T0001~T9999），如需扩展请修改 teamIDLimit 常量并重新编译")
}

// IsTeamID 判断目标 ID 是否是团队编号格式。
func IsTeamID(value string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	if len(normalized) != 5 || normalized[0] != 'T' {
		return false
	}
	_, err := strconv.Atoi(normalized[1:])
	return err == nil
}
