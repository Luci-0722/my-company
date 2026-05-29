package channels

import (
	"time"

	"nocode_go/internal/domain"
)

// NormalizeSettings 补齐通道设置中的空切片，便于 JSON 持久化保持稳定结构。
func NormalizeSettings(settings domain.ChannelSettings) domain.ChannelSettings {
	if settings.Connections == nil {
		settings.Connections = []domain.ChannelConnection{}
	}
	if settings.Bindings == nil {
		settings.Bindings = []domain.ChannelBinding{}
	}
	if settings.SeenMessages == nil {
		settings.SeenMessages = []domain.ChannelSeenMessage{}
	}
	return settings
}

// GetBinding 查找某个外部聊天对应的本地会话绑定。
func GetBinding(settings domain.ChannelSettings, channelID string, externalChatID string) (domain.ChannelBinding, bool) {
	for _, binding := range settings.Bindings {
		if binding.ChannelID == channelID && binding.ExternalChatID == externalChatID {
			return binding, true
		}
	}
	return domain.ChannelBinding{}, false
}

// GetBindingByConversation 查找某个本地会话最近使用的外部通道绑定。
func GetBindingByConversation(settings domain.ChannelSettings, conversationID domain.ID) (domain.ChannelBinding, bool) {
	var selected domain.ChannelBinding
	var found bool
	for _, binding := range settings.Bindings {
		if binding.ConversationID != conversationID {
			continue
		}
		if !found || binding.UpdatedAt > selected.UpdatedAt {
			selected = binding
			found = true
		}
	}
	return selected, found
}

// IsSeen 判断外部消息是否已经处理过。
func IsSeen(settings domain.ChannelSettings, channelID string, externalMessageID string) bool {
	settings = NormalizeSettings(settings)
	if channelID == "" || externalMessageID == "" {
		return true
	}
	for _, seen := range settings.SeenMessages {
		if seen.ChannelID == channelID && seen.ExternalMessageID == externalMessageID {
			return true
		}
	}
	return false
}

// BindConversation 绑定外部聊天和本地会话；重复绑定会保留创建时间并更新会话信息。
func BindConversation(settings domain.ChannelSettings, channelID string, externalChatID string, conversationID domain.ID, workspacePath string) (domain.ChannelSettings, domain.ChannelBinding) {
	return BindConversationTarget(settings, channelID, externalChatID, conversationID, "", workspacePath)
}

// BindConversationTarget 绑定外部聊天、本地会话和指定员工实例。
func BindConversationTarget(settings domain.ChannelSettings, channelID string, externalChatID string, conversationID domain.ID, agentID string, workspacePath string) (domain.ChannelSettings, domain.ChannelBinding) {
	settings = NormalizeSettings(settings)
	now := nowISO()
	createdAt := now
	if existing, ok := GetBinding(settings, channelID, externalChatID); ok {
		createdAt = existing.CreatedAt
	}
	next := domain.ChannelBinding{
		ChannelID:      channelID,
		ExternalChatID: externalChatID,
		ConversationID: conversationID,
		AgentID:        agentID,
		WorkspacePath:  workspacePath,
		CreatedAt:      createdAt,
		UpdatedAt:      now,
	}
	out := make([]domain.ChannelBinding, 0, len(settings.Bindings)+1)
	found := false
	for _, binding := range settings.Bindings {
		if binding.ChannelID == channelID && binding.ExternalChatID == externalChatID {
			out = append(out, next)
			found = true
			continue
		}
		out = append(out, binding)
	}
	if !found {
		out = append(out, next)
	}
	settings.Bindings = out
	return settings, next
}

// SaveBindingContextToken 保存外部聊天最近一次入站消息的上下文 token。
func SaveBindingContextToken(settings domain.ChannelSettings, channelID string, externalChatID string, contextToken string) domain.ChannelSettings {
	if contextToken == "" {
		return settings
	}
	settings = NormalizeSettings(settings)
	for i, binding := range settings.Bindings {
		if binding.ChannelID == channelID && binding.ExternalChatID == externalChatID {
			settings.Bindings[i].ContextToken = contextToken
			settings.Bindings[i].UpdatedAt = nowISO()
			return settings
		}
	}
	return settings
}

// MarkSeen 记录外部消息已经处理过，返回 false 表示这条消息之前已经处理过。
func MarkSeen(settings domain.ChannelSettings, channelID string, externalMessageID string) (domain.ChannelSettings, bool) {
	settings = NormalizeSettings(settings)
	if channelID == "" || externalMessageID == "" {
		return settings, false
	}
	for _, seen := range settings.SeenMessages {
		if seen.ChannelID == channelID && seen.ExternalMessageID == externalMessageID {
			return settings, false
		}
	}
	settings.SeenMessages = append(settings.SeenMessages, domain.ChannelSeenMessage{
		ChannelID:         channelID,
		ExternalMessageID: externalMessageID,
		SeenAt:            nowISO(),
	})
	return settings, true
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}
