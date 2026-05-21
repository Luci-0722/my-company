package channels

import (
	"strings"
	"time"

	"nocode_go/internal/domain"
)

const weixinID = "weixin"

// ListConnections 返回旧前端设置面板展示的通道列表。
func ListConnections(settings domain.ChannelSettings) []domain.ChannelConnection {
	return []domain.ChannelConnection{weixinConnection(settings)}
}

// ConnectWeixin 使用 bot token 连接微信通道；空 token 会进入错误状态。
func ConnectWeixin(settings domain.ChannelSettings, botToken string) domain.ChannelSettings {
	token := strings.TrimSpace(botToken)
	connection := baseWeixinConnection()
	if token == "" {
		connection.Status = "error"
		connection.Detail = "Go 后端暂未接入微信二维码登录，请填写 bot token 连接。"
	} else {
		connection.Status = "connected"
		connection.Detail = "微信机器人已连接"
		connection.Session = map[string]any{"bot_token": token}
	}
	return upsertConnection(settings, connection)
}

// DisconnectWeixin 断开微信通道。
func DisconnectWeixin(settings domain.ChannelSettings) domain.ChannelSettings {
	connection := baseWeixinConnection()
	connection.Status = "disconnected"
	connection.Detail = "已断开微信机器人"
	return upsertConnection(settings, connection)
}

// PollWeixinLogin 返回二维码登录状态；当前 Go 版尚未实现二维码登录。
func PollWeixinLogin(settings domain.ChannelSettings) (domain.ChannelSettings, map[string]any) {
	connection := weixinConnection(settings)
	if connection.Status == "pending" {
		connection.Status = "error"
		connection.Detail = "Go 后端暂未接入微信二维码登录，请重新使用 bot token 连接。"
		settings = upsertConnection(settings, connection)
		return settings, map[string]any{"status": "error", "message": connection.Detail}
	}
	return settings, map[string]any{"status": connection.Status}
}

func weixinConnection(settings domain.ChannelSettings) domain.ChannelConnection {
	for _, connection := range settings.Connections {
		if connection.ID == weixinID {
			return normalizeWeixin(connection)
		}
	}
	return baseWeixinConnection()
}

func upsertConnection(settings domain.ChannelSettings, next domain.ChannelConnection) domain.ChannelSettings {
	next = normalizeWeixin(next)
	out := make([]domain.ChannelConnection, 0, len(settings.Connections)+1)
	found := false
	for _, connection := range settings.Connections {
		if connection.ID == next.ID {
			out = append(out, next)
			found = true
			continue
		}
		out = append(out, connection)
	}
	if !found {
		out = append(out, next)
	}
	settings.Connections = out
	return settings
}

func baseWeixinConnection() domain.ChannelConnection {
	return domain.ChannelConnection{
		ID:        weixinID,
		Label:     "微信机器人",
		Status:    "disconnected",
		Detail:    "尚未连接",
		UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
}

func normalizeWeixin(connection domain.ChannelConnection) domain.ChannelConnection {
	base := baseWeixinConnection()
	if connection.ID == "" {
		connection.ID = base.ID
	}
	if connection.Label == "" {
		connection.Label = base.Label
	}
	if connection.Status == "" {
		connection.Status = base.Status
	}
	if connection.Detail == "" {
		connection.Detail = base.Detail
	}
	if connection.UpdatedAt == "" {
		connection.UpdatedAt = base.UpdatedAt
	}
	switch connection.Status {
	case "disconnected", "pending", "connected", "error":
	default:
		connection.Status = "error"
	}
	return connection
}
