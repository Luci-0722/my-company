package channels

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"nocode_go/internal/domain"
)

const weixinID = "weixin"
const defaultIlinkBaseURL = "https://ilinkai.weixin.qq.com"

// ListConnections 返回旧前端设置面板展示的通道列表。
func ListConnections(settings domain.ChannelSettings) []domain.ChannelConnection {
	settings = NormalizeSettings(settings)
	return []domain.ChannelConnection{weixinConnection(settings)}
}

// PublicConnections 返回可安全暴露给前端的通道状态，不包含会话密钥。
func PublicConnections(settings domain.ChannelSettings) []domain.ChannelConnection {
	connections := ListConnections(settings)
	for i := range connections {
		connections[i] = PublicConnection(connections[i])
	}
	return connections
}

// PublicConnection 返回可安全暴露给前端的单个通道状态。
func PublicConnection(connection domain.ChannelConnection) domain.ChannelConnection {
	connection.Session = nil
	return connection
}

// WeixinClient 调用 iLink 微信机器人登录接口。
type WeixinClient struct {
	BaseURL    string
	HTTPClient *http.Client
}

// NewWeixinClientFromEnv 根据环境变量创建微信 iLink 客户端。
func NewWeixinClientFromEnv() WeixinClient {
	return WeixinClient{
		BaseURL:    strings.TrimRight(firstNonEmpty(os.Getenv("ILINK_BASE_URL"), defaultIlinkBaseURL), "/"),
		HTTPClient: &http.Client{Timeout: 40 * time.Second},
	}
}

// ConnectWeixin 使用 bot token 连接微信通道；空 token 时发起二维码登录。
func ConnectWeixin(ctx context.Context, settings domain.ChannelSettings, botToken string) domain.ChannelSettings {
	return ConnectWeixinWithClient(ctx, settings, botToken, NewWeixinClientFromEnv())
}

// ConnectWeixinWithClient 使用指定客户端连接微信通道。
func ConnectWeixinWithClient(ctx context.Context, settings domain.ChannelSettings, botToken string, client WeixinClient) domain.ChannelSettings {
	token := strings.TrimSpace(botToken)
	connection := baseWeixinConnection()
	if token == "" {
		qr, err := client.FetchQRCode(ctx)
		if err != nil {
			connection.Status = "error"
			connection.Detail = fmt.Sprintf("获取微信二维码失败：%v", err)
		} else {
			connection.Status = "pending"
			connection.Detail = "请使用微信扫码确认登录。"
			connection.QRURL = qr.QRURL
			connection.QRPayload = qr.QRPayload
			connection.Session = map[string]any{"qr_payload": qr.QRPayload, "qr_url": qr.QRURL}
		}
	} else {
		connection.Status = "connected"
		connection.Detail = "微信机器人已连接"
		connection.Session = map[string]any{"bot_token": token, "get_updates_buf": ""}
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

// PollWeixinLogin 返回二维码登录状态。
func PollWeixinLogin(ctx context.Context, settings domain.ChannelSettings) (domain.ChannelSettings, map[string]any) {
	return PollWeixinLoginWithClient(ctx, settings, NewWeixinClientFromEnv())
}

// PollWeixinLoginWithClient 使用指定客户端轮询二维码登录状态。
func PollWeixinLoginWithClient(ctx context.Context, settings domain.ChannelSettings, client WeixinClient) (domain.ChannelSettings, map[string]any) {
	connection := weixinConnection(settings)
	session := connection.Session
	if session == nil {
		session = map[string]any{}
	}
	qrPayload := stringValue(session["qr_payload"])
	if qrPayload == "" {
		return settings, map[string]any{"status": "error", "message": "missing qrcode payload"}
	}

	status := client.PollQRCodeStatus(ctx, qrPayload)
	switch status.Status {
	case "waiting":
		connection.Status = "pending"
		connection.Detail = "等待扫码确认。"
		connection.Session = session
	case "scanned":
		connection.Status = "pending"
		connection.Detail = "已扫码，请在微信中确认登录。"
		connection.Session = session
	case "confirmed":
		connection.Status = "connected"
		connection.Detail = "微信机器人已连接"
		connection.QRURL = ""
		connection.QRPayload = ""
		connection.Session = map[string]any{"bot_token": status.BotToken, "get_updates_buf": ""}
	case "expired":
		connection.Status = "disconnected"
		connection.Detail = "二维码已过期，请重新连接。"
		connection.QRURL = ""
		connection.QRPayload = ""
		connection.Session = nil
	default:
		connection.Status = "error"
		connection.Detail = firstNonEmpty(status.Message, "二维码登录状态异常")
		connection.Session = session
	}
	settings = upsertConnection(settings, connection)
	return settings, status.Payload()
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
	settings = NormalizeSettings(settings)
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
	if connection.Session != nil {
		if connection.QRPayload == "" {
			connection.QRPayload = stringValue(connection.Session["qr_payload"])
		}
		if connection.QRURL == "" {
			connection.QRURL = stringValue(connection.Session["qr_url"])
		}
	}
	switch connection.Status {
	case "disconnected", "pending", "connected", "error":
	default:
		connection.Status = "error"
	}
	return connection
}

// QRCode 描述 iLink 返回的二维码信息。
type QRCode struct {
	QRURL     string
	QRPayload string
}

// QRCodeStatus 描述二维码登录轮询结果。
type QRCodeStatus struct {
	Status   string
	Message  string
	BotToken string
}

// Payload 返回兼容旧前端的状态对象。
func (s QRCodeStatus) Payload() map[string]any {
	payload := map[string]any{"status": s.Status}
	if s.Message != "" {
		payload["message"] = s.Message
	}
	return payload
}

// FetchQRCode 从 iLink 获取微信登录二维码。
func (c WeixinClient) FetchQRCode(ctx context.Context) (QRCode, error) {
	base, err := url.Parse(c.baseURL())
	if err != nil {
		return QRCode{}, err
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/ilink/bot/get_bot_qrcode"
	query := base.Query()
	query.Set("bot_type", "3")
	base.RawQuery = query.Encode()

	var data map[string]any
	if err := c.getJSON(ctx, base.String(), &data); err != nil {
		return QRCode{}, err
	}
	if err := ilinkError(data); err != nil {
		return QRCode{}, err
	}
	target := firstNonEmpty(stringValue(data["qrcode_img_content"]), stringValue(data["qrcode_url"]))
	payload := stringValue(data["qrcode"])
	if target == "" || payload == "" {
		return QRCode{}, fmt.Errorf("missing qrcode_img_content/qrcode_url or qrcode in response")
	}
	qrURL, err := qrDataURL(target)
	if err != nil {
		return QRCode{}, err
	}
	return QRCode{QRURL: qrURL, QRPayload: payload}, nil
}

// PollQRCodeStatus 从 iLink 查询二维码登录状态。
func (c WeixinClient) PollQRCodeStatus(ctx context.Context, qrPayload string) QRCodeStatus {
	base, err := url.Parse(c.baseURL())
	if err != nil {
		return QRCodeStatus{Status: "error", Message: err.Error()}
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/ilink/bot/get_qrcode_status"
	query := base.Query()
	query.Set("qrcode", qrPayload)
	base.RawQuery = query.Encode()

	var data map[string]any
	if err := c.getJSON(ctx, base.String(), &data); err != nil {
		return QRCodeStatus{Status: "error", Message: err.Error()}
	}
	if err := ilinkError(data); err != nil {
		return QRCodeStatus{Status: "error", Message: err.Error()}
	}
	switch raw := data["status"]; raw {
	case float64(0), "wait", "waiting":
		return QRCodeStatus{Status: "waiting"}
	case float64(1), "scanned":
		return QRCodeStatus{Status: "scanned"}
	case float64(2), "confirmed":
		botToken := stringValue(data["bot_token"])
		if botToken == "" {
			return QRCodeStatus{Status: "error", Message: "confirmed but no bot_token in response"}
		}
		return QRCodeStatus{Status: "confirmed", BotToken: botToken}
	case float64(3), "expired":
		return QRCodeStatus{Status: "expired"}
	default:
		return QRCodeStatus{Status: "error", Message: fmt.Sprintf("unknown status %v", raw)}
	}
}

func (c WeixinClient) getJSON(ctx context.Context, target string, out any) error {
	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("ilink http status %d", response.StatusCode)
	}
	return json.NewDecoder(response.Body).Decode(out)
}

func (c WeixinClient) baseURL() string {
	return strings.TrimRight(firstNonEmpty(c.BaseURL, defaultIlinkBaseURL), "/")
}

func ilinkError(data map[string]any) error {
	code, ok := data["errcode"]
	if !ok {
		code, ok = data["ret"]
	}
	if !ok || isZeroCode(code) {
		return nil
	}
	message := firstNonEmpty(stringValue(data["errmsg"]), "unknown")
	return fmt.Errorf("errcode %v: %s", code, message)
}

func qrDataURL(target string) (string, error) {
	png, err := qrcode.Encode(target, qrcode.Medium, 256)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}

func isZeroCode(value any) bool {
	switch code := value.(type) {
	case nil:
		return true
	case float64:
		return code == 0
	case int:
		return code == 0
	case string:
		return code == "" || code == "0"
	default:
		return false
	}
}

func stringValue(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
