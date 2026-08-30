package cloudnode

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	qrcode "github.com/skip2/go-qrcode"
)

const (
	nodeSecretPrefix         = "mcn_"
	deviceCodePrefix         = "mcd_"
	devicePairingPayloadType = "my-company.device-pairing"
	maximumResponseSize      = 1 << 20
)

var (
	ErrInvalidServerURL      = errors.New("云端 Server 地址无效")
	ErrInvalidCompanyName    = errors.New("公司名称无效")
	ErrAlreadyConnected      = errors.New("当前节点已经连接云端")
	ErrNotConnected          = errors.New("当前节点尚未连接云端")
	ErrNoPendingBinding      = errors.New("当前没有等待确认的绑定")
	ErrBindingExpired        = errors.New("节点绑定已经过期")
	ErrRemoteUnavailable     = errors.New("暂时无法连接云端 Server")
	ErrRemoteRejected        = errors.New("云端 Server 拒绝了节点绑定")
	ErrCredentialStorage     = errors.New("节点凭据保存失败")
	ErrAccountSessionExpired = errors.New("在线登录已过期")
)

// CompanyReference 是节点绑定到的云端公司。
type CompanyReference struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// NodeReference 是云端登记的本地节点摘要。
type NodeReference struct {
	ID          string `json:"id"`
	CompanyID   string `json:"companyId"`
	DisplayName string `json:"displayName"`
	Platform    string `json:"platform"`
	AppVersion  string `json:"appVersion"`
	Status      string `json:"status"`
}

// Status 是可以安全返回给本地前端的节点连接状态，不包含任何密钥。
type Status struct {
	Status         string            `json:"status"`
	Online         bool              `json:"online"`
	ServerURL      string            `json:"serverUrl,omitempty"`
	PairingPayload string            `json:"pairingPayload,omitempty"`
	QRURL          string            `json:"qrUrl,omitempty"`
	ExpiresAt      *time.Time        `json:"expiresAt,omitempty"`
	PollInterval   int64             `json:"pollInterval,omitempty"`
	Company        *CompanyReference `json:"company,omitempty"`
	Node           *NodeReference    `json:"node,omitempty"`
	Message        string            `json:"message"`
}

type pendingBinding struct {
	ServerURL      string
	BindingID      string
	PairingPayload string
	QRURL          string
	DeviceCode     string
	NodeSecret     string
	ExpiresAt      time.Time
	PollInterval   int64
	Reconnect      bool
	Credential     *storedCredential
}

type devicePairingPayload struct {
	Type        string `json:"type"`
	Version     int    `json:"version"`
	ServerURL   string `json:"serverURL"`
	PairingCode string `json:"pairingCode"`
}

type storedCredential struct {
	Version    int              `json:"version"`
	ServerURL  string           `json:"serverUrl"`
	NodeSecret string           `json:"nodeSecret"`
	Company    CompanyReference `json:"company"`
	Node       NodeReference    `json:"node"`
	CreatedAt  time.Time        `json:"createdAt"`
}

// Manager 管理一次性节点绑定和长期节点凭据。
type Manager struct {
	mu               sync.Mutex
	operationMu      sync.Mutex
	credentialPath   string
	defaultServerURL string
	client           *http.Client
	now              func() time.Time
	pending          *pendingBinding
	relayOnline      bool
}

// NewManager 创建云端节点管理器。
func NewManager(credentialPath, defaultServerURL string) *Manager {
	return &Manager{
		credentialPath:   strings.TrimSpace(credentialPath),
		defaultServerURL: strings.TrimSpace(defaultServerURL),
		client: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		now: time.Now,
	}
}

// CurrentStatus 返回当前绑定或已连接状态。
func (m *Manager) CurrentStatus() (Status, error) {
	m.mu.Lock()
	if m.pending != nil {
		pending := *m.pending
		m.mu.Unlock()
		if !pending.ExpiresAt.After(m.now().UTC()) {
			m.clearPending(pending.BindingID)
			return Status{
				Status:    "expired",
				ServerURL: pending.ServerURL,
				Message:   "二维码已过期，请重新发起连接。",
			}, nil
		}
		return pendingStatus(pending), nil
	}
	relayOnline := m.relayOnline
	m.mu.Unlock()

	credential, err := m.loadCredential()
	if errors.Is(err, os.ErrNotExist) {
		return Status{
			Status:    "disconnected",
			ServerURL: m.defaultServerURL,
			Message:   "连接云端后，手机扫码即可访问这台电脑上的公司。",
		}, nil
	}
	if err != nil {
		return Status{}, fmt.Errorf("%w: %v", ErrCredentialStorage, err)
	}
	return connectedStatus(credential, relayOnline), nil
}

// StartBinding 生成本地节点密钥并向云端创建一次性绑定会话。
func (m *Manager) StartBinding(ctx context.Context, companyName, displayName, platform, appVersion string) (Status, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()

	if _, err := m.loadCredential(); err == nil {
		return Status{}, ErrAlreadyConnected
	} else if !errors.Is(err, os.ErrNotExist) {
		return Status{}, fmt.Errorf("%w: %v", ErrCredentialStorage, err)
	}
	serverURL, err := normalizeServerURL(m.defaultServerURL)
	if err != nil {
		return Status{}, err
	}
	companyName = strings.TrimSpace(companyName)
	if companyName == "" {
		return Status{}, ErrInvalidCompanyName
	}
	nodeSecret, err := randomToken(nodeSecretPrefix)
	if err != nil {
		return Status{}, fmt.Errorf("生成节点密钥: %w", err)
	}
	digest := sha256.Sum256([]byte(nodeSecret))
	request := remoteCreateBindingRequest{
		CompanyName:    companyName,
		DisplayName:    strings.TrimSpace(displayName),
		Platform:       strings.TrimSpace(platform),
		AppVersion:     strings.TrimSpace(appVersion),
		CredentialHash: base64.RawURLEncoding.EncodeToString(digest[:]),
	}
	var response remoteEnvelope[remoteCreateBinding]
	if err := m.doJSON(ctx, serverURL, http.MethodPost, "/v1/node-bindings", "", request, &response); err != nil {
		return Status{}, err
	}
	pending, err := m.newPendingBinding(serverURL, nodeSecret, response.Data, false, nil)
	if err != nil {
		return Status{}, err
	}
	m.mu.Lock()
	m.pending = &pending
	m.mu.Unlock()
	return pendingStatus(pending), nil
}

// StartDeviceReconnect 使用现有节点身份为原手机生成一次性恢复二维码。
func (m *Manager) StartDeviceReconnect(ctx context.Context) (Status, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()

	m.mu.Lock()
	if m.pending != nil {
		pending := *m.pending
		if pending.ExpiresAt.After(m.now().UTC()) {
			m.mu.Unlock()
			return pendingStatus(pending), nil
		}
		m.pending = nil
	}
	m.mu.Unlock()

	credential, err := m.loadCredential()
	if errors.Is(err, os.ErrNotExist) {
		return Status{}, ErrNotConnected
	}
	if err != nil {
		return Status{}, fmt.Errorf("%w: %v", ErrCredentialStorage, err)
	}
	serverURL, err := normalizeServerURL(credential.ServerURL)
	if err != nil {
		return Status{}, err
	}
	var response remoteEnvelope[remoteCreateBinding]
	if err := m.doJSON(ctx, serverURL, http.MethodPost, "/v1/node/device-reconnect-pairings", credential.NodeSecret, nil, &response); err != nil {
		return Status{}, err
	}
	pending, err := m.newPendingBinding(serverURL, credential.NodeSecret, response.Data, true, &credential)
	if err != nil {
		return Status{}, err
	}
	m.mu.Lock()
	m.pending = &pending
	m.mu.Unlock()
	return pendingStatus(pending), nil
}

func (m *Manager) newPendingBinding(serverURL, nodeSecret string, response remoteCreateBinding, reconnect bool, credential *storedCredential) (pendingBinding, error) {
	if _, err := uuid.Parse(response.BindingID); err != nil || !validToken(response.DeviceCode, deviceCodePrefix) || strings.TrimSpace(response.PairingCode) == "" || !response.ExpiresAt.After(m.now().UTC()) {
		return pendingBinding{}, ErrRemoteRejected
	}
	payloadBytes, err := json.Marshal(devicePairingPayload{
		Type:        devicePairingPayloadType,
		Version:     1,
		ServerURL:   serverURL,
		PairingCode: response.PairingCode,
	})
	if err != nil {
		return pendingBinding{}, fmt.Errorf("生成扫码内容: %w", err)
	}
	qrPNG, err := qrcode.Encode(string(payloadBytes), qrcode.Medium, 280)
	if err != nil {
		return pendingBinding{}, fmt.Errorf("生成绑定二维码: %w", err)
	}
	return pendingBinding{
		ServerURL:      serverURL,
		BindingID:      response.BindingID,
		PairingPayload: string(payloadBytes),
		QRURL:          "data:image/png;base64," + base64.StdEncoding.EncodeToString(qrPNG),
		DeviceCode:     response.DeviceCode,
		NodeSecret:     nodeSecret,
		ExpiresAt:      response.ExpiresAt,
		PollInterval:   max(1, response.PollInterval),
		Reconnect:      reconnect,
		Credential:     credential,
	}, nil
}

// PollBinding 使用临时设备码读取确认结果，成功后验证并保存长期节点密钥。
func (m *Manager) PollBinding(ctx context.Context) (Status, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()

	m.mu.Lock()
	if m.pending == nil {
		m.mu.Unlock()
		return Status{}, ErrNoPendingBinding
	}
	pending := *m.pending
	m.mu.Unlock()
	if !pending.ExpiresAt.After(m.now().UTC()) {
		m.clearPending(pending.BindingID)
		return Status{}, ErrBindingExpired
	}

	var response remoteEnvelope[remoteBindingStatus]
	path := "/v1/node-bindings/" + url.PathEscape(pending.BindingID) + "/status"
	if err := m.doJSON(ctx, pending.ServerURL, http.MethodPost, path, "", map[string]string{"device_code": pending.DeviceCode}, &response); err != nil {
		if errors.Is(err, ErrBindingExpired) {
			m.clearPending(pending.BindingID)
		}
		return Status{}, err
	}
	switch response.Data.Status {
	case "pending":
		return pendingStatus(pending), nil
	case "expired", "cancelled":
		m.clearPending(pending.BindingID)
		return Status{}, ErrBindingExpired
	case "confirmed":
		if response.Data.Company == nil || response.Data.Node == nil {
			return Status{}, ErrRemoteRejected
		}
	default:
		return Status{}, ErrRemoteRejected
	}

	var verified remoteEnvelope[remoteNodeResponse]
	if err := m.doJSON(ctx, pending.ServerURL, http.MethodGet, "/v1/node/me", pending.NodeSecret, nil, &verified); err != nil {
		return Status{}, err
	}
	if verified.Data.Node.ID != response.Data.Node.ID || verified.Data.Node.CompanyID != response.Data.Company.ID {
		return Status{}, ErrRemoteRejected
	}
	if pending.Reconnect && (pending.Credential == nil || pending.Credential.Node.ID != response.Data.Node.ID || pending.Credential.Company.ID != response.Data.Company.ID) {
		return Status{}, ErrRemoteRejected
	}
	credential := storedCredential{
		Version:    1,
		ServerURL:  pending.ServerURL,
		NodeSecret: pending.NodeSecret,
		Company: CompanyReference{
			ID:   response.Data.Company.ID,
			Name: response.Data.Company.Name,
		},
		Node:      localNode(verified.Data.Node),
		CreatedAt: m.now().UTC(),
	}
	if pending.Credential != nil {
		credential.CreatedAt = pending.Credential.CreatedAt
	}
	if err := m.saveCredential(credential); err != nil {
		return Status{}, fmt.Errorf("%w: %v", ErrCredentialStorage, err)
	}
	m.clearPending(pending.BindingID)
	return connectedStatus(credential, m.relayIsOnline()), nil
}

func (m *Manager) doJSON(ctx context.Context, serverURL, method, requestPath, bearer string, body, target any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("编码云端请求: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, serverURL+requestPath, reader)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrRemoteUnavailable, err)
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := m.client.Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrRemoteUnavailable, err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maximumResponseSize+1))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrRemoteUnavailable, err)
	}
	if len(responseBody) > maximumResponseSize {
		return ErrRemoteRejected
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return remoteError(response.StatusCode, responseBody)
	}
	if err := json.Unmarshal(responseBody, target); err != nil {
		return ErrRemoteRejected
	}
	return nil
}

func (m *Manager) loadCredential() (storedCredential, error) {
	info, err := os.Stat(m.credentialPath)
	if err != nil {
		return storedCredential{}, err
	}
	if err := validateCredentialFilePermissions(info); err != nil {
		return storedCredential{}, err
	}
	content, err := os.ReadFile(m.credentialPath)
	if err != nil {
		return storedCredential{}, err
	}
	var credential storedCredential
	if err := json.Unmarshal(content, &credential); err != nil {
		return storedCredential{}, err
	}
	if credential.Version != 1 || !validToken(credential.NodeSecret, nodeSecretPrefix) {
		return storedCredential{}, errors.New("节点凭据内容无效")
	}
	if _, err := normalizeServerURL(credential.ServerURL); err != nil {
		return storedCredential{}, err
	}
	return credential, nil
}

func (m *Manager) saveCredential(credential storedCredential) error {
	directory := filepath.Dir(m.credentialPath)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".cloud-node-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	encoder := json.NewEncoder(temporary)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(credential); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, m.credentialPath)
}

func (m *Manager) clearPending(bindingID string) {
	m.mu.Lock()
	if m.pending != nil && m.pending.BindingID == bindingID {
		m.pending = nil
	}
	m.mu.Unlock()
}

func normalizeServerURL(raw string) (string, error) {
	value := strings.TrimRight(strings.TrimSpace(raw), "/")
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return "", ErrInvalidServerURL
	}
	if parsed.Scheme == "https" {
		return parsed.Scheme + "://" + parsed.Host, nil
	}
	if parsed.Scheme != "http" || !isLoopbackHost(parsed.Hostname()) {
		return "", ErrInvalidServerURL
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func randomToken(prefix string) (string, error) {
	randomBytes := make([]byte, 32)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(randomBytes), nil
}

func validToken(token, prefix string) bool {
	if !strings.HasPrefix(token, prefix) {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, prefix))
	return err == nil && len(decoded) == 32
}

func pendingStatus(pending pendingBinding) Status {
	expiresAt := pending.ExpiresAt
	message := "请用手机 App 扫描二维码完成绑定。"
	if pending.Reconnect {
		message = "请用原来的手机 App 扫描二维码重新连接。"
	}
	return Status{
		Status:         "pending",
		ServerURL:      pending.ServerURL,
		PairingPayload: pending.PairingPayload,
		QRURL:          pending.QRURL,
		ExpiresAt:      &expiresAt,
		PollInterval:   pending.PollInterval,
		Message:        message,
	}
}

func (m *Manager) setRelayOnline(online bool) {
	m.mu.Lock()
	m.relayOnline = online
	m.mu.Unlock()
}

func (m *Manager) relayIsOnline() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.relayOnline
}

func connectedStatus(credential storedCredential, online bool) Status {
	message := "本机已绑定云端公司，正在建立公网连接。"
	if online {
		message = "本机已连接云端，手机可以通过公网访问秘书。"
	}
	return Status{
		Status:    "connected",
		Online:    online,
		ServerURL: credential.ServerURL,
		Company:   &credential.Company,
		Node:      &credential.Node,
		Message:   message,
	}
}

func localNode(node remoteNode) NodeReference {
	return NodeReference{
		ID:          node.ID,
		CompanyID:   node.CompanyID,
		DisplayName: node.DisplayName,
		Platform:    node.Platform,
		AppVersion:  node.AppVersion,
		Status:      node.Status,
	}
}

func remoteError(status int, body []byte) error {
	if status == http.StatusGone {
		return ErrBindingExpired
	}
	var payload struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &payload) == nil && strings.TrimSpace(payload.Error.Message) != "" {
		return fmt.Errorf("%w: %s", ErrRemoteRejected, strings.TrimSpace(payload.Error.Message))
	}
	return fmt.Errorf("%w: HTTP %d", ErrRemoteRejected, status)
}

type remoteEnvelope[T any] struct {
	Data T `json:"data"`
}

type remoteCreateBindingRequest struct {
	CompanyName    string `json:"company_name"`
	DisplayName    string `json:"display_name"`
	Platform       string `json:"platform"`
	AppVersion     string `json:"app_version"`
	CredentialHash string `json:"credential_hash"`
}

type remoteCreateBinding struct {
	BindingID    string    `json:"binding_id"`
	PairingCode  string    `json:"pairing_code"`
	DeviceCode   string    `json:"device_code"`
	ExpiresAt    time.Time `json:"expires_at"`
	PollInterval int64     `json:"poll_interval"`
}

type remoteBindingStatus struct {
	Status  string         `json:"status"`
	Company *remoteCompany `json:"company"`
	Node    *remoteNode    `json:"node"`
}

type remoteCompany struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type remoteNodeResponse struct {
	Node remoteNode `json:"node"`
}

type remoteNode struct {
	ID          string `json:"id"`
	CompanyID   string `json:"company_id"`
	DisplayName string `json:"display_name"`
	Platform    string `json:"platform"`
	AppVersion  string `json:"app_version"`
	Status      string `json:"status"`
}
