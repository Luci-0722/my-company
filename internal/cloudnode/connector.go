package cloudnode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"
)

const (
	relaySubprotocol             = "my-company-node.v1"
	relayProtocolVersion         = 1
	relayMaximumRequestBodyBytes = 64 << 10
	relayMaximumVoiceBodyBytes   = 3 << 20
	relayMaximumResponseBytes    = 6 << 20
	relayMaximumWireBytes        = 8 << 20
	relayMaximumInflight         = 16
	relayRequestTimeout          = 30 * time.Second
	relayVoiceRequestTimeout     = 70 * time.Second
	relayWriteTimeout            = 5 * time.Second
	credentialPollInterval       = time.Second
	maximumReconnectBackoff      = 30 * time.Second
)

var errInvalidRelayProtocol = errors.New("云端中继协议无效")

// RelayRequest 是云端请求的受限本地 HTTP 语义。
type RelayRequest struct {
	Version   int              `json:"version"`
	Type      string           `json:"type"`
	RequestID string           `json:"request_id"`
	Method    string           `json:"method"`
	Path      string           `json:"path"`
	Body      []byte           `json:"body"`
	Visitor   *VisitorIdentity `json:"visitor,omitempty"`
}

// VisitorIdentity 是云端完成认证和全局授权校验后附加的访客上下文。
type VisitorIdentity struct {
	UserID             string `json:"user_id"`
	CompanyID          string `json:"company_id"`
	SourceCompanyID    string `json:"source_company_id,omitempty"`
	SourceCompanyName  string `json:"source_company_name,omitempty"`
	DisplayName        string `json:"display_name"`
	ChairmanAppearance string `json:"chairman_appearance,omitempty"`
	AccessLevel        string `json:"access_level"`
}

// RelayResponse 是本地节点返回给云端的响应。
type RelayResponse struct {
	Version     int    `json:"version"`
	Type        string `json:"type"`
	RequestID   string `json:"request_id"`
	Status      int    `json:"status"`
	ContentType string `json:"content_type"`
	Body        []byte `json:"body"`
}

// RelayHandler 执行已经通过协议白名单检查的本地请求。
type RelayHandler func(context.Context, RelayRequest) RelayResponse

// Connector 维护本地节点到云端的常驻 WSS 连接。
type Connector struct {
	manager *Manager
	handler RelayHandler
	logger  *slog.Logger
}

// NewConnector 创建公网中继连接器。
func NewConnector(manager *Manager, handler RelayHandler, logger *slog.Logger) *Connector {
	return &Connector{manager: manager, handler: handler, logger: logger}
}

// Run 持续等待节点凭据并在断线后使用指数退避重连。
func (c *Connector) Run(ctx context.Context) {
	backoff := time.Second
	for {
		credential, err := c.manager.loadCredential()
		if err != nil {
			c.manager.setRelayOnline(false)
			if !errors.Is(err, os.ErrNotExist) {
				c.logger.Warn("读取云端节点凭据失败，稍后重试", "error", err)
			}
			if !waitContext(ctx, credentialPollInterval) {
				return
			}
			backoff = time.Second
			continue
		}

		wasConnected, err := c.connectOnce(ctx, credential)
		c.manager.setRelayOnline(false)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			c.logger.Warn("云端节点连接已断开，稍后重连",
				"company_id", credential.Company.ID,
				"node_id", credential.Node.ID,
				"error", err,
			)
		}
		if wasConnected {
			backoff = time.Second
		}
		if !waitContext(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, maximumReconnectBackoff)
	}
}

func (c *Connector) connectOnce(ctx context.Context, credential storedCredential) (bool, error) {
	relayURL, err := nodeRelayURL(credential.ServerURL)
	if err != nil {
		return false, err
	}
	header := make(http.Header)
	header.Set("Authorization", "Bearer "+credential.NodeSecret)
	conn, response, err := websocket.Dial(ctx, relayURL, &websocket.DialOptions{
		HTTPClient:      c.manager.client,
		HTTPHeader:      header,
		Subprotocols:    []string{relaySubprotocol},
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		if response != nil {
			return false, fmt.Errorf("云端拒绝节点连接: HTTP %d", response.StatusCode)
		}
		return false, fmt.Errorf("建立云端节点连接: %w", err)
	}
	defer conn.CloseNow()
	if conn.Subprotocol() != relaySubprotocol {
		_ = conn.Close(websocket.StatusPolicyViolation, "云端中继子协议无效")
		return false, errInvalidRelayProtocol
	}
	conn.SetReadLimit(relayMaximumWireBytes)

	connectionContext, cancelConnection := context.WithCancel(ctx)
	defer cancelConnection()
	c.manager.setRelayOnline(true)
	c.logger.Info("本地节点已连接云端",
		"company_id", credential.Company.ID,
		"node_id", credential.Node.ID,
	)

	slots := make(chan struct{}, relayMaximumInflight)
	for {
		var request RelayRequest
		if err := wsjson.Read(connectionContext, conn, &request); err != nil {
			return true, err
		}
		if err := validateRelayEnvelope(request); err != nil {
			_ = conn.Close(websocket.StatusPolicyViolation, "云端中继请求协议无效")
			return true, err
		}
		if !allowedRelayCapability(request) {
			if err := writeRelayResponse(connectionContext, conn, cancelConnection, RelayResponse{
				RequestID:   request.RequestID,
				Status:      http.StatusNotFound,
				ContentType: "application/json",
				Body:        relayErrorBody("云端请求的本地能力不存在"),
			}); err != nil {
				return true, err
			}
			continue
		}

		select {
		case slots <- struct{}{}:
			go func(request RelayRequest) {
				defer func() { <-slots }()
				response := c.executeRequest(connectionContext, request)
				_ = writeRelayResponse(connectionContext, conn, cancelConnection, response)
			}(request)
		default:
			if err := writeRelayResponse(connectionContext, conn, cancelConnection, RelayResponse{
				RequestID:   request.RequestID,
				Status:      http.StatusTooManyRequests,
				ContentType: "application/json",
				Body:        relayErrorBody("本地节点正在处理过多请求"),
			}); err != nil {
				return true, err
			}
		}
	}
}

func (c *Connector) executeRequest(ctx context.Context, request RelayRequest) (response RelayResponse) {
	response.RequestID = request.RequestID
	defer func() {
		if recover() != nil {
			response = RelayResponse{
				RequestID:   request.RequestID,
				Status:      http.StatusInternalServerError,
				ContentType: "application/json",
				Body:        relayErrorBody("本地节点暂时无法处理请求"),
			}
		}
	}()

	requestContext, cancel := context.WithTimeout(ctx, relayTimeout(request))
	defer cancel()
	response = c.handler(requestContext, request)
	response.RequestID = request.RequestID
	if response.Status < 100 || response.Status > 599 {
		response.Status = http.StatusInternalServerError
		response.ContentType = "application/json"
		response.Body = relayErrorBody("本地节点返回了无效状态")
	}
	if len(response.Body) > relayMaximumResponseBytes {
		response.Status = http.StatusRequestEntityTooLarge
		response.ContentType = "application/json"
		response.Body = relayErrorBody("本地节点响应内容过大")
	}
	if response.ContentType == "" {
		response.ContentType = "application/octet-stream"
	}
	if response.Body == nil {
		response.Body = []byte{}
	}
	return response
}

func validateRelayEnvelope(request RelayRequest) error {
	if request.Version != relayProtocolVersion || request.Type != "request" {
		return errInvalidRelayProtocol
	}
	if _, err := uuid.Parse(request.RequestID); err != nil {
		return errInvalidRelayProtocol
	}
	if len(request.Body) > relayBodyLimit(request) {
		return errInvalidRelayProtocol
	}
	return nil
}

func allowedRelayCapability(request RelayRequest) bool {
	switch {
	case request.Method == http.MethodGet && request.Path == "/api/visitor/snapshot":
		return validVisitorRelayIdentity(request.Visitor) && len(request.Body) == 0
	case strings.HasPrefix(request.Path, "/api/visitor/conversations/"):
		return allowedVisitorConversationRelay(request)
	case request.Method == http.MethodGet && request.Path == "/api/mobile/directory":
		return len(request.Body) == 0
	case request.Method == http.MethodGet && request.Path == "/api/mobile/secretary":
		return len(request.Body) == 0
	case request.Method == http.MethodPost && request.Path == "/api/mobile/secretary/messages":
		return true
	case request.Method == http.MethodPost && request.Path == "/api/mobile/secretary/transcriptions":
		return len(request.Body) > 0
	case request.Method == http.MethodGet && request.Path == "/api/mobile/secretary/avatar":
		return len(request.Body) == 0
	case strings.HasPrefix(request.Path, "/api/mobile/conversations/"):
		return allowedMobileConversationRelay(request)
	case strings.HasPrefix(request.Path, "/api/mobile/employees/"):
		return allowedMobileEmployeeRelay(request)
	default:
		return false
	}
}

func allowedVisitorConversationRelay(request RelayRequest) bool {
	if !validVisitorRelayIdentity(request.Visitor) {
		return false
	}
	rest := strings.TrimPrefix(request.Path, "/api/visitor/conversations/")
	parts := strings.Split(rest, "/")
	if len(parts) == 1 && validRelayPathID(parts[0]) {
		return request.Method == http.MethodGet && len(request.Body) == 0
	}
	if len(parts) != 4 || !validRelayPathID(parts[0]) || parts[1] != "targets" || !validRelayPathID(parts[2]) || parts[3] != "messages" {
		return false
	}
	return request.Method == http.MethodPost &&
		(request.Visitor.AccessLevel == "message" || request.Visitor.AccessLevel == "full")
}

func validVisitorRelayIdentity(identity *VisitorIdentity) bool {
	if identity == nil {
		return false
	}
	return strings.TrimSpace(identity.UserID) != "" &&
		strings.TrimSpace(identity.CompanyID) != "" &&
		strings.TrimSpace(identity.DisplayName) != "" &&
		(identity.AccessLevel == "view" || identity.AccessLevel == "message" || identity.AccessLevel == "full")
}

func relayBodyLimit(request RelayRequest) int {
	if request.Method == http.MethodPost && request.Path == "/api/mobile/secretary/transcriptions" {
		return relayMaximumVoiceBodyBytes
	}
	return relayMaximumRequestBodyBytes
}

func relayTimeout(request RelayRequest) time.Duration {
	if request.Method == http.MethodPost && request.Path == "/api/mobile/secretary/transcriptions" {
		return relayVoiceRequestTimeout
	}
	return relayRequestTimeout
}

func allowedMobileConversationRelay(request RelayRequest) bool {
	rest := strings.TrimPrefix(request.Path, "/api/mobile/conversations/")
	parts := strings.Split(rest, "/")
	if len(parts) < 3 || len(parts) > 4 || !validRelayPathID(parts[0]) || parts[1] != "targets" || !validRelayPathID(parts[2]) {
		return false
	}
	if len(parts) == 3 {
		return request.Method == http.MethodGet && len(request.Body) == 0
	}
	return parts[3] == "messages" && request.Method == http.MethodPost
}

func allowedMobileEmployeeRelay(request RelayRequest) bool {
	rest := strings.TrimPrefix(request.Path, "/api/mobile/employees/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || !validRelayPathID(parts[0]) {
		return false
	}
	if parts[1] == "avatar" {
		return request.Method == http.MethodGet && len(request.Body) == 0
	}
	if parts[1] != "configuration" {
		return false
	}
	if request.Method == http.MethodGet {
		return len(request.Body) == 0
	}
	return request.Method == http.MethodPatch
}

func validRelayPathID(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, "%/?#")
}

func writeRelayResponse(ctx context.Context, conn *websocket.Conn, cancelConnection context.CancelFunc, response RelayResponse) error {
	response.Version = relayProtocolVersion
	response.Type = "response"
	writeContext, cancel := context.WithTimeout(ctx, relayWriteTimeout)
	defer cancel()
	if err := wsjson.Write(writeContext, conn, response); err != nil {
		cancelConnection()
		_ = conn.CloseNow()
		return err
	}
	return nil
}

func nodeRelayURL(serverURL string) (string, error) {
	normalized, err := normalizeServerURL(serverURL)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return "", err
	}
	switch parsed.Scheme {
	case "https":
		parsed.Scheme = "wss"
	case "http":
		parsed.Scheme = "ws"
	default:
		return "", ErrInvalidServerURL
	}
	parsed.Path = "/v1/node/connect"
	return parsed.String(), nil
}

func relayErrorBody(message string) []byte {
	body, _ := json.Marshal(map[string]string{"error": message})
	return body
}

func waitContext(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
