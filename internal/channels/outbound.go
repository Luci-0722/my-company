package channels

import (
	"context"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/logging"
	"nocode_go/internal/store"
)

// OutboundHook 把本地 assistant 最终回复投递回外部通道。
type OutboundHook struct {
	store  store.Store
	client WeixinClient
}

// NewOutboundHook 创建外部通道出站投递 hook。
func NewOutboundHook(store store.Store, client WeixinClient) *OutboundHook {
	return &OutboundHook{store: store, client: client}
}

// DeliverAssistantMessage 将 assistant 回复发送到绑定的外部聊天。
func (h *OutboundHook) DeliverAssistantMessage(ctx context.Context, conversationID domain.ID, messageID domain.ID, text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	settings, err := h.store.GetSettings(ctx)
	if err != nil {
		return err
	}
	binding, ok := GetBindingByConversation(settings.Channels, conversationID)
	if !ok || binding.ChannelID != weixinID {
		return nil
	}
	botToken := WeixinBotToken(settings.Channels)
	if botToken == "" || binding.ContextToken == "" {
		return nil
	}
	if err := h.client.SendReply(ctx, botToken, binding.ExternalChatID, binding.ContextToken, text); err != nil {
		logging.Component("channel").Warn("外部渠道回复发送失败",
			"channel", binding.ChannelID,
			"conversation_id", conversationID,
			"message_id", messageID,
			logging.ErrorAttr(err),
		)
		return err
	}
	logging.Component("channel").Info("外部渠道回复已发送",
		"channel", binding.ChannelID,
		"conversation_id", conversationID,
		"message_id", messageID,
	)
	return nil
}
