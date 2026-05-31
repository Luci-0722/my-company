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

// AssignTeamNumber 为会话分配公司内短团队编号。
func AssignTeamNumber(ctx context.Context, st store.Store, conversation domain.Conversation) (domain.Conversation, error) {
	if strings.TrimSpace(conversation.TeamNumber) != "" {
		return conversation, nil
	}
	id, err := NextTeamNumber(ctx, st)
	if err != nil {
		return conversation, err
	}
	conversation.TeamNumber = string(id)
	return conversation, nil
}

// NextTeamNumber 返回下一个可用的团队编号。
func NextTeamNumber(ctx context.Context, st store.Store) (domain.ID, error) {
	conversations, err := st.ListConversations(ctx)
	if err != nil {
		return "", err
	}
	return NextTeamNumberFromUsed(UsedTeamNumbers(conversations))
}

// UsedTeamNumbers 汇总已有团队编号。
func UsedTeamNumbers(conversations []domain.Conversation) map[domain.ID]bool {
	used := make(map[domain.ID]bool, len(conversations))
	for _, conversation := range conversations {
		teamNumber := strings.TrimSpace(conversation.TeamNumber)
		if teamNumber == "" {
			continue
		}
		used[domain.ID(strings.ToUpper(teamNumber))] = true
	}
	return used
}

// NextTeamNumberFromUsed 从已占用团队编号集合里挑选下一个可用编号。
func NextTeamNumberFromUsed(used map[domain.ID]bool) (domain.ID, error) {
	for index := 1; index <= teamIDLimit; index++ {
		id := domain.ID(fmt.Sprintf("T%04d", index))
		if !used[id] {
			return id, nil
		}
	}
	return "", fmt.Errorf("团队编号已用尽（T0001~T9999），如需扩展请修改 teamIDLimit 常量并重新编译")
}

// IsTeamNumber 判断目标 ID 是否是团队编号格式。
func IsTeamNumber(value string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	if len(normalized) != 5 || normalized[0] != 'T' {
		return false
	}
	_, err := strconv.Atoi(normalized[1:])
	return err == nil
}
