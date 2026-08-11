package cloudnode

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const socialResponseLimit = 12 << 20

var errSocialEventUnauthorized = errors.New("在线账号事件凭据已过期")

// SocialResponse 是本地好友代理返回的受限 HTTP 响应。
type SocialResponse struct {
	Status      int
	ContentType string
	Body        []byte
}

// AccountStatus 是本地前端可读取的登录摘要，不包含 Token。
type AccountStatus struct {
	LoggedIn bool           `json:"loggedIn"`
	User     map[string]any `json:"user,omitempty"`
	Profile  map[string]any `json:"profile,omitempty"`
}

type accountCredential struct {
	Version      int            `json:"version"`
	ServerURL    string         `json:"serverUrl"`
	AccessToken  string         `json:"accessToken"`
	RefreshToken string         `json:"refreshToken"`
	User         map[string]any `json:"user"`
	Profile      map[string]any `json:"profile"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

// RegisterAccount 注册在线账号，并由 Go 后端保存云端 Token。
func (m *Manager) RegisterAccount(ctx context.Context, body []byte) (SocialResponse, error) {
	return m.authenticateAccount(ctx, "/v1/auth/register", body, http.StatusCreated)
}

// LoginAccount 登录在线账号，并由 Go 后端保存云端 Token。
func (m *Manager) LoginAccount(ctx context.Context, body []byte) (SocialResponse, error) {
	return m.authenticateAccount(ctx, "/v1/auth/login", body, http.StatusOK)
}

// ClaimCurrentCompany 同时使用本地节点密钥和登录账号，显式认领当前已绑定公司。
func (m *Manager) ClaimCurrentCompany(ctx context.Context) (SocialResponse, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	account, err := m.loadAccountCredential()
	if err != nil {
		return SocialResponse{}, err
	}
	node, err := m.loadCredential()
	if err != nil {
		return SocialResponse{}, err
	}
	body, _ := json.Marshal(map[string]string{"node_secret": node.NodeSecret})
	response, err := m.doSocialHTTP(ctx, account.ServerURL, http.MethodPost, "/v1/companies/claim-current", account.AccessToken, body)
	if err != nil || response.Status != http.StatusUnauthorized {
		return response, err
	}
	account, err = m.refreshAccount(ctx, account)
	if err != nil {
		return response, err
	}
	return m.doSocialHTTP(ctx, account.ServerURL, http.MethodPost, "/v1/companies/claim-current", account.AccessToken, body)
}

func (m *Manager) authenticateAccount(ctx context.Context, path string, body []byte, successStatus int) (SocialResponse, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	serverURL, err := m.socialServerURL()
	if err != nil {
		return SocialResponse{}, err
	}
	response, err := m.doSocialHTTP(ctx, serverURL, http.MethodPost, path, "", body)
	if err != nil || response.Status < 200 || response.Status >= 300 {
		return response, err
	}
	var envelope struct {
		Data struct {
			User    map[string]any `json:"user"`
			Profile map[string]any `json:"profile"`
			Tokens  struct {
				AccessToken  string `json:"access_token"`
				RefreshToken string `json:"refresh_token"`
			} `json:"tokens"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body, &envelope); err != nil ||
		envelope.Data.Tokens.AccessToken == "" || envelope.Data.Tokens.RefreshToken == "" {
		return SocialResponse{}, ErrRemoteRejected
	}
	credential := accountCredential{
		Version:      1,
		ServerURL:    serverURL,
		AccessToken:  envelope.Data.Tokens.AccessToken,
		RefreshToken: envelope.Data.Tokens.RefreshToken,
		User:         envelope.Data.User,
		Profile:      envelope.Data.Profile,
		UpdatedAt:    m.now().UTC(),
	}
	if err := m.associateBoundCompany(ctx, credential); err != nil {
		_, _ = m.doSocialHTTP(ctx, credential.ServerURL, http.MethodPost, "/v1/auth/logout", credential.AccessToken, nil)
		return SocialResponse{}, err
	}
	if err := m.saveAccountCredential(credential); err != nil {
		return SocialResponse{}, fmt.Errorf("%w: %v", ErrCredentialStorage, err)
	}
	safeBody, _ := json.Marshal(map[string]any{"data": map[string]any{
		"user": credential.User, "profile": credential.Profile,
	}})
	return SocialResponse{Status: successStatus, ContentType: "application/json", Body: safeBody}, nil
}

// associateBoundCompany 用账号会话和本机节点密钥自动确认当前公司的所有者。
func (m *Manager) associateBoundCompany(ctx context.Context, account accountCredential) error {
	node, err := m.loadCredential()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%w: %v", ErrCredentialStorage, err)
	}
	body, _ := json.Marshal(map[string]string{"node_secret": node.NodeSecret})
	response, err := m.doSocialHTTP(
		ctx,
		account.ServerURL,
		http.MethodPost,
		"/v1/companies/claim-current",
		account.AccessToken,
		body,
	)
	if err != nil {
		return err
	}
	if response.Status < 200 || response.Status >= 300 {
		return ErrRemoteRejected
	}
	return nil
}

// AccountStatus 返回本地保存的登录摘要。
func (m *Manager) AccountStatus() (AccountStatus, error) {
	credential, err := m.loadAccountCredential()
	if errors.Is(err, os.ErrNotExist) {
		return AccountStatus{LoggedIn: false}, nil
	}
	if err != nil {
		return AccountStatus{}, fmt.Errorf("%w: %v", ErrCredentialStorage, err)
	}
	return AccountStatus{
		LoggedIn: true,
		User:     cloneAnyMap(credential.User),
		Profile:  cloneAnyMap(credential.Profile),
	}, nil
}

// DoSocialRequest 使用本地 Access Token 代理固定的好友 API，并自动轮换 Token。
func (m *Manager) DoSocialRequest(ctx context.Context, method, path string, body []byte) (SocialResponse, error) {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	credential, err := m.loadAccountCredential()
	if err != nil {
		return SocialResponse{}, err
	}
	response, err := m.doSocialHTTP(ctx, credential.ServerURL, method, path, credential.AccessToken, body)
	if err != nil || response.Status != http.StatusUnauthorized {
		return response, err
	}
	credential, err = m.refreshAccount(ctx, credential)
	if err != nil {
		return response, err
	}
	return m.doSocialHTTP(ctx, credential.ServerURL, method, path, credential.AccessToken, body)
}

// ServeSocialEvents 把云端 SSE 事件流转发给本地前端，Token 始终留在 Go 后端。
func (m *Manager) ServeSocialEvents(w http.ResponseWriter, r *http.Request) error {
	credential, err := m.loadAccountCredential()
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, credential.ServerURL+"/v1/events", nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+credential.AccessToken)
	eventClient := *m.client
	eventClient.Timeout = 0
	response, err := eventClient.Do(request)
	if err != nil {
		return ErrRemoteUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ErrRemoteRejected
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	controller := http.NewResponseController(w)
	buffer := make([]byte, 4096)
	for {
		count, readErr := response.Body.Read(buffer)
		if count > 0 {
			if _, err := w.Write(buffer[:count]); err != nil {
				return err
			}
			if err := controller.Flush(); err != nil {
				return err
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) || r.Context().Err() != nil {
				return nil
			}
			return readErr
		}
	}
}

// StreamSocialEvents 在 Go 后台消费好友事件，页面关闭时仍保持在线并可靠落盘。
func (m *Manager) StreamSocialEvents(ctx context.Context, handle func([]byte) error) error {
	credential, err := m.loadAccountCredential()
	if err != nil {
		return err
	}
	response, err := m.openSocialEventStream(ctx, credential)
	if errors.Is(err, errSocialEventUnauthorized) {
		m.operationMu.Lock()
		credential, err = m.refreshAccount(ctx, credential)
		m.operationMu.Unlock()
		if err == nil {
			response, err = m.openSocialEventStream(ctx, credential)
		}
	}
	if err != nil {
		return err
	}
	defer response.Body.Close()
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), socialResponseLimit)
	for scanner.Scan() {
		line := scanner.Bytes()
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		payload := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
		if len(payload) == 0 {
			continue
		}
		content := append([]byte(nil), payload...)
		if err := handle(content); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		return ErrRemoteUnavailable
	}
	return ctx.Err()
}

func (m *Manager) openSocialEventStream(ctx context.Context, credential accountCredential) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, credential.ServerURL+"/v1/events", nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+credential.AccessToken)
	eventClient := *m.client
	eventClient.Timeout = 0
	response, err := eventClient.Do(request)
	if err != nil {
		return nil, ErrRemoteUnavailable
	}
	if response.StatusCode == http.StatusUnauthorized {
		_ = response.Body.Close()
		return nil, errSocialEventUnauthorized
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		return nil, ErrRemoteRejected
	}
	return response, nil
}

// LogoutAccount 撤销当前云端会话并删除本地 Token 文件。
func (m *Manager) LogoutAccount(ctx context.Context) error {
	m.operationMu.Lock()
	defer m.operationMu.Unlock()
	credential, err := m.loadAccountCredential()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, _ = m.doSocialHTTP(ctx, credential.ServerURL, http.MethodPost, "/v1/auth/logout", credential.AccessToken, nil)
	if err := os.Remove(m.accountCredentialPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (m *Manager) refreshAccount(ctx context.Context, credential accountCredential) (accountCredential, error) {
	body, _ := json.Marshal(map[string]string{"refresh_token": credential.RefreshToken})
	response, err := m.doSocialHTTP(ctx, credential.ServerURL, http.MethodPost, "/v1/auth/refresh", "", body)
	if err != nil {
		return accountCredential{}, ErrRemoteRejected
	}
	if response.Status == http.StatusUnauthorized {
		latest, loadErr := m.loadAccountCredential()
		if loadErr == nil && subtle.ConstantTimeCompare([]byte(latest.RefreshToken), []byte(credential.RefreshToken)) == 0 {
			// 另一个 Manager 可能已经完成 Token 轮换，直接改用最新凭据。
			return latest, nil
		}
		if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
			return accountCredential{}, fmt.Errorf("%w: %v", ErrCredentialStorage, loadErr)
		}
		if loadErr == nil {
			if removeErr := os.Remove(m.accountCredentialPath()); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				return accountCredential{}, fmt.Errorf("%w: %v", ErrCredentialStorage, removeErr)
			}
		}
		return accountCredential{}, ErrAccountSessionExpired
	}
	if response.Status < 200 || response.Status >= 300 {
		return accountCredential{}, ErrRemoteRejected
	}
	var envelope struct {
		Data struct {
			Tokens struct {
				AccessToken  string `json:"access_token"`
				RefreshToken string `json:"refresh_token"`
			} `json:"tokens"`
		} `json:"data"`
	}
	if json.Unmarshal(response.Body, &envelope) != nil ||
		envelope.Data.Tokens.AccessToken == "" || envelope.Data.Tokens.RefreshToken == "" {
		return accountCredential{}, ErrRemoteRejected
	}
	credential.AccessToken = envelope.Data.Tokens.AccessToken
	credential.RefreshToken = envelope.Data.Tokens.RefreshToken
	credential.UpdatedAt = m.now().UTC()
	if err := m.saveAccountCredential(credential); err != nil {
		return accountCredential{}, err
	}
	return credential, nil
}

func (m *Manager) doSocialHTTP(ctx context.Context, serverURL, method, path, accessToken string, body []byte) (SocialResponse, error) {
	request, err := http.NewRequestWithContext(ctx, method, serverURL+path, bytes.NewReader(body))
	if err != nil {
		return SocialResponse{}, err
	}
	if len(body) > 0 {
		request.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		request.Header.Set("Authorization", "Bearer "+accessToken)
	}
	response, err := m.client.Do(request)
	if err != nil {
		return SocialResponse{}, ErrRemoteUnavailable
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, socialResponseLimit+1))
	if err != nil {
		return SocialResponse{}, ErrRemoteUnavailable
	}
	if len(content) > socialResponseLimit {
		return SocialResponse{}, ErrRemoteRejected
	}
	contentType := response.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	return SocialResponse{Status: response.StatusCode, ContentType: contentType, Body: content}, nil
}

func (m *Manager) socialServerURL() (string, error) {
	if value := strings.TrimSpace(m.defaultServerURL); value != "" {
		return normalizeServerURL(value)
	}
	credential, err := m.loadCredential()
	if err != nil {
		return "", ErrInvalidServerURL
	}
	return normalizeServerURL(credential.ServerURL)
}

func (m *Manager) accountCredentialPath() string {
	directory := filepath.Dir(m.credentialPath)
	return filepath.Join(directory, "cloud-account.json")
}

func (m *Manager) loadAccountCredential() (accountCredential, error) {
	path := m.accountCredentialPath()
	info, err := os.Stat(path)
	if err != nil {
		return accountCredential{}, err
	}
	if err := validateCredentialFilePermissions(info); err != nil {
		return accountCredential{}, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return accountCredential{}, err
	}
	var credential accountCredential
	if json.Unmarshal(content, &credential) != nil || credential.Version != 1 ||
		credential.AccessToken == "" || credential.RefreshToken == "" {
		return accountCredential{}, errors.New("账号凭据内容无效")
	}
	if _, err := normalizeServerURL(credential.ServerURL); err != nil {
		return accountCredential{}, err
	}
	return credential, nil
}

func (m *Manager) saveAccountCredential(credential accountCredential) error {
	path := m.accountCredentialPath()
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".cloud-account-*.tmp")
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
	return os.Rename(temporaryPath, path)
}

func cloneAnyMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}
