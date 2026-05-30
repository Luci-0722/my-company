package groups

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

const groupIDLimit = 9999

// AssignConversationGroupID 为会话分配公司内短群号。
func AssignConversationGroupID(ctx context.Context, st store.Store, conversation domain.Conversation) (domain.Conversation, error) {
	if strings.TrimSpace(conversation.GroupID) != "" {
		return conversation, nil
	}
	id, err := NextGroupID(ctx, st)
	if err != nil {
		return conversation, err
	}
	conversation.GroupID = string(id)
	return conversation, nil
}

// NextGroupID 返回下一个可用的群号。
func NextGroupID(ctx context.Context, st store.Store) (domain.ID, error) {
	conversations, err := st.ListConversations(ctx)
	if err != nil {
		return "", err
	}
	return NextGroupIDFromUsed(UsedGroupIDs(conversations))
}

// UsedGroupIDs 汇总已有群号。
func UsedGroupIDs(conversations []domain.Conversation) map[domain.ID]bool {
	used := make(map[domain.ID]bool, len(conversations))
	for _, conversation := range conversations {
		groupID := strings.TrimSpace(conversation.GroupID)
		if groupID == "" {
			continue
		}
		used[domain.ID(strings.ToUpper(groupID))] = true
	}
	return used
}

// NextGroupIDFromUsed 从已占用群号集合里挑选下一个可用群号。
func NextGroupIDFromUsed(used map[domain.ID]bool) (domain.ID, error) {
	for index := 1; index <= groupIDLimit; index++ {
		id := domain.ID(fmt.Sprintf("G%04d", index))
		if !used[id] {
			return id, nil
		}
	}
	return "", fmt.Errorf("群号已用尽")
}

// IsGroupID 判断目标 ID 是否是群号格式。
func IsGroupID(value string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	if len(normalized) != 5 || normalized[0] != 'G' {
		return false
	}
	_, err := strconv.Atoi(normalized[1:])
	return err == nil
}
