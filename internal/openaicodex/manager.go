package openaicodex

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const loginTimeout = 15 * time.Minute

// Manager 统一管理 ChatGPT OAuth、模型目录和额度快照。
type Manager struct {
	store         CredentialStore
	clientFactory HTTPClientFactory
	clientVersion string

	mu        sync.RWMutex
	logins    map[string]LoginSession
	limits    RateLimits
	refreshMu sync.Mutex

	authURL    string
	backendURL string
	now        func() time.Time
	loginTTL   time.Duration
}

// NewManager 创建独立于 Pi/Codex CLI 的 ChatGPT OAuth 管理器。
func NewManager(store CredentialStore, clientFactory HTTPClientFactory, clientVersion string) *Manager {
	if clientFactory == nil {
		clientFactory = func(context.Context) *http.Client { return http.DefaultClient }
	}
	return &Manager{
		store: store, clientFactory: clientFactory, clientVersion: strings.TrimSpace(clientVersion),
		logins: make(map[string]LoginSession), authURL: authBaseURL, backendURL: backendBaseURL,
		now: time.Now, loginTTL: loginTimeout,
	}
}

// Status 返回不含凭证的登录与额度状态。
func (m *Manager) Status(ctx context.Context) Status {
	status := Status{Available: m != nil && m.store != nil, RateLimits: m.RateLimits()}
	if !status.Available {
		return status
	}
	credential, err := m.Credential(ctx, false)
	if errors.Is(err, ErrCredentialNotFound) {
		return status
	}
	if err != nil {
		status.Error = "ChatGPT 登录已失效，请重新登录。"
		return status
	}
	status.Authenticated = true
	status.AccountIDHint = accountIDHint(credential.AccountID)
	return status
}

// StartLogin 创建一个浏览器或设备码登录任务。
func (m *Manager) StartLogin(ctx context.Context, method LoginMethod) (LoginSession, error) {
	if m == nil || m.store == nil {
		return LoginSession{}, userError("auth_unavailable", "当前环境无法保存 ChatGPT 登录凭证。", http.StatusServiceUnavailable, nil)
	}
	switch method {
	case LoginBrowser:
		return m.startBrowserLogin(ctx)
	case LoginDeviceCode:
		return m.startDeviceLogin(ctx)
	default:
		return LoginSession{}, userError("invalid_login_method", "不支持的 ChatGPT 登录方式。", http.StatusBadRequest, nil)
	}
}

// LoginStatus 查询登录任务进度。
func (m *Manager) LoginStatus(id string) (LoginSession, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	session, ok := m.logins[strings.TrimSpace(id)]
	return session, ok
}

// Logout 删除 nocode 自己保存的凭证。
func (m *Manager) Logout(ctx context.Context) error {
	if m == nil || m.store == nil {
		return nil
	}
	if err := m.store.Delete(ctx); err != nil {
		return userError("logout_failed", "退出 ChatGPT 登录失败，请稍后重试。", http.StatusInternalServerError, err)
	}
	m.mu.Lock()
	m.logins = make(map[string]LoginSession)
	m.limits = RateLimits{}
	m.mu.Unlock()
	return nil
}

// Credential 返回可用 access token，并在到期前串行刷新。
func (m *Manager) Credential(ctx context.Context, forceRefresh bool) (Credential, error) {
	if m == nil || m.store == nil {
		return Credential{}, ErrCredentialNotFound
	}
	m.refreshMu.Lock()
	defer m.refreshMu.Unlock()
	credential, err := m.store.Load(ctx)
	if err != nil {
		return Credential{}, err
	}
	if !forceRefresh && credential.ExpiresAt.After(m.now().Add(5*time.Minute)) {
		return credential, nil
	}
	refreshed, err := m.refreshCredential(ctx, credential.RefreshToken)
	if err != nil {
		return Credential{}, err
	}
	if err := m.store.Save(ctx, refreshed); err != nil {
		return Credential{}, userError("credential_store_failed", "保存 ChatGPT 登录状态失败。", http.StatusInternalServerError, err)
	}
	return refreshed, nil
}

func (m *Manager) startBrowserLogin(parent context.Context) (LoginSession, error) {
	verifier, challenge, err := generatePKCE()
	if err != nil {
		return LoginSession{}, userError("pkce_failed", "创建 ChatGPT 登录请求失败。", http.StatusInternalServerError, err)
	}
	state, err := randomHex(16)
	if err != nil {
		return LoginSession{}, userError("state_failed", "创建 ChatGPT 登录请求失败。", http.StatusInternalServerError, err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:1455")
	if err != nil {
		return LoginSession{}, userError("callback_port_busy", "登录回调端口 1455 正在被占用，请改用设备码登录。", http.StatusConflict, err)
	}
	id, _ := randomHex(12)
	authorizationURL := m.authorizationURL(state, challenge)
	session := LoginSession{ID: id, Method: LoginBrowser, State: LoginPending, AuthorizationURL: authorizationURL, CreatedAt: m.now().UTC()}
	m.setLogin(session)

	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), m.loginTTL)
	mux := http.NewServeMux()
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	mux.HandleFunc("/auth/callback", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != state {
			writeOAuthPage(w, http.StatusBadRequest, "登录校验失败，请回到 My Company 重试。")
			m.failLogin(id, "ChatGPT 登录校验失败，请重试。")
			cancel()
			return
		}
		code := strings.TrimSpace(r.URL.Query().Get("code"))
		if code == "" {
			writeOAuthPage(w, http.StatusBadRequest, "没有收到授权码，请回到 My Company 重试。")
			m.failLogin(id, "ChatGPT 没有返回授权码，请重试。")
			cancel()
			return
		}
		credential, exchangeErr := m.exchangeCode(r.Context(), code, verifier, redirectURI)
		if exchangeErr != nil {
			writeOAuthPage(w, http.StatusBadGateway, "登录没有完成，请回到 My Company 重试。")
			m.failLogin(id, "ChatGPT 登录没有完成，请重试。")
			cancel()
			return
		}
		if saveErr := m.store.Save(r.Context(), credential); saveErr != nil {
			writeOAuthPage(w, http.StatusInternalServerError, "登录凭证保存失败，请回到 My Company 重试。")
			m.failLogin(id, "ChatGPT 登录凭证保存失败。")
			cancel()
			return
		}
		writeOAuthPage(w, http.StatusOK, "ChatGPT 登录完成，可以关闭这个页面。")
		m.completeLogin(id)
		cancel()
	})
	go func() {
		serveDone := make(chan struct{})
		go func() {
			_ = server.Serve(listener)
			close(serveDone)
		}()
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = server.Shutdown(shutdownCtx)
		shutdownCancel()
		<-serveDone
		if current, ok := m.LoginStatus(id); ok && current.State == LoginPending {
			m.failLogin(id, "ChatGPT 登录已超时，请重新发起登录。")
		}
	}()
	return session, nil
}

func (m *Manager) startDeviceLogin(parent context.Context) (LoginSession, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), m.loginTTL)
	requestBody, _ := json.Marshal(map[string]string{"client_id": clientID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.authURL+"/api/accounts/deviceauth/usercode", strings.NewReader(string(requestBody)))
	if err != nil {
		cancel()
		return LoginSession{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.httpClient(ctx).Do(req)
	if err != nil {
		cancel()
		return LoginSession{}, userError("device_code_failed", "无法开始 ChatGPT 设备码登录，请检查网络。", http.StatusBadGateway, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		cancel()
		return LoginSession{}, userError("device_code_failed", "当前无法使用 ChatGPT 设备码登录。", resp.StatusCode, nil)
	}
	var payload struct {
		DeviceAuthID string      `json:"device_auth_id"`
		UserCode     string      `json:"user_code"`
		Interval     json.Number `json:"interval"`
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 64*1024))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil || payload.DeviceAuthID == "" || payload.UserCode == "" {
		cancel()
		return LoginSession{}, userError("device_code_invalid", "ChatGPT 返回了无法识别的设备码。", http.StatusBadGateway, err)
	}
	interval, _ := strconv.ParseFloat(payload.Interval.String(), 64)
	if interval <= 0 {
		interval = 5
	}
	id, _ := randomHex(12)
	session := LoginSession{ID: id, Method: LoginDeviceCode, State: LoginPending, VerificationURL: deviceVerificationURI, UserCode: payload.UserCode, CreatedAt: m.now().UTC()}
	m.setLogin(session)
	go m.pollDeviceLogin(ctx, cancel, id, payload.DeviceAuthID, payload.UserCode, time.Duration(interval*float64(time.Second)))
	return session, nil
}

func (m *Manager) pollDeviceLogin(ctx context.Context, cancel context.CancelFunc, id, deviceAuthID, userCode string, interval time.Duration) {
	defer cancel()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			m.failLogin(id, "ChatGPT 设备码登录已超时，请重试。")
			return
		case <-timer.C:
		}
		body, _ := json.Marshal(map[string]string{"device_auth_id": deviceAuthID, "user_code": userCode})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, m.authURL+"/api/accounts/deviceauth/token", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := m.httpClient(ctx).Do(req)
		if err != nil {
			timer.Reset(interval)
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound {
			timer.Reset(interval)
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			if strings.Contains(string(data), "slow_down") {
				interval += 5 * time.Second
				timer.Reset(interval)
				continue
			}
			m.failLogin(id, "ChatGPT 设备码登录失败，请重试。")
			return
		}
		var token struct {
			AuthorizationCode string `json:"authorization_code"`
			CodeVerifier      string `json:"code_verifier"`
		}
		if json.Unmarshal(data, &token) != nil || token.AuthorizationCode == "" || token.CodeVerifier == "" {
			m.failLogin(id, "ChatGPT 返回了无法识别的登录结果。")
			return
		}
		credential, err := m.exchangeCode(ctx, token.AuthorizationCode, token.CodeVerifier, deviceRedirectURI)
		if err != nil {
			m.failLogin(id, "ChatGPT 登录没有完成，请重试。")
			return
		}
		if err := m.store.Save(ctx, credential); err != nil {
			m.failLogin(id, "ChatGPT 登录凭证保存失败。")
			return
		}
		m.completeLogin(id)
		return
	}
}

func (m *Manager) exchangeCode(ctx context.Context, code, verifier, callback string) (Credential, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"code_verifier": {verifier}, "redirect_uri": {callback},
	}
	return m.requestToken(ctx, form)
}

func (m *Manager) refreshCredential(ctx context.Context, refreshToken string) (Credential, error) {
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}, "client_id": {clientID}}
	return m.requestToken(ctx, form)
}

func (m *Manager) requestToken(ctx context.Context, form url.Values) (Credential, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.authURL+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return Credential{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := m.httpClient(ctx).Do(req)
	if err != nil {
		return Credential{}, userError("token_request_failed", "无法连接 ChatGPT 登录服务，请检查网络。", http.StatusBadGateway, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Credential{}, userError("token_rejected", "ChatGPT 登录已失效，请重新登录。", resp.StatusCode, nil)
	}
	var payload struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&payload); err != nil || payload.AccessToken == "" || payload.RefreshToken == "" || payload.ExpiresIn <= 0 {
		return Credential{}, userError("token_invalid", "ChatGPT 返回了无法识别的登录凭证。", http.StatusBadGateway, err)
	}
	accountID, err := extractAccountID(payload.AccessToken)
	if err != nil {
		return Credential{}, userError("account_missing", "ChatGPT 登录凭证缺少账号信息。", http.StatusBadGateway, err)
	}
	return Credential{AccessToken: payload.AccessToken, RefreshToken: payload.RefreshToken, ExpiresAt: m.now().Add(time.Duration(payload.ExpiresIn) * time.Second).UTC(), AccountID: accountID}, nil
}

// Models 拉取账号当前可用的 Codex 模型；请求失败时返回固定目录和原始错误。
func (m *Manager) Models(ctx context.Context) ([]Model, error) {
	return m.models(ctx, true)
}

func (m *Manager) models(ctx context.Context, allowRefresh bool) ([]Model, error) {
	credential, err := m.Credential(ctx, false)
	if err != nil {
		return fallbackModels(), err
	}
	catalogVersion := m.catalogClientVersion()
	requestURL := m.backendURL + "/codex/models?client_version=" + url.QueryEscape(catalogVersion)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return fallbackModels(), err
	}
	m.applyHeaders(req, credential)
	resp, err := m.httpClient(ctx).Do(req)
	if err != nil {
		return fallbackModels(), userError("models_unavailable", "暂时无法获取 Codex 模型列表，已显示内置目录。", http.StatusBadGateway, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized && allowRefresh {
		resp.Body.Close()
		if _, refreshErr := m.Credential(ctx, true); refreshErr != nil {
			return fallbackModels(), refreshErr
		}
		return m.models(ctx, false)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fallbackModels(), userError("models_unavailable", "暂时无法获取 Codex 模型列表，已显示内置目录。", resp.StatusCode, nil)
	}
	m.updateRateLimits(resp.Header)
	var payload struct {
		Models []struct {
			Slug                 string `json:"slug"`
			DisplayName          string `json:"display_name"`
			Description          string `json:"description"`
			MinimalClientVersion string `json:"minimal_client_version"`
			SupportedInAPI       bool   `json:"supported_in_api"`
			Visibility           string `json:"visibility"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&payload); err != nil {
		return fallbackModels(), userError("models_invalid", "Codex 模型列表格式已经变化，已显示内置目录。", http.StatusBadGateway, err)
	}
	models := make([]Model, 0, len(payload.Models))
	seen := map[string]bool{}
	for _, item := range payload.Models {
		id := strings.TrimSpace(item.Slug)
		if id == "" || !item.SupportedInAPI || item.Visibility == "hide" || !clientVersionAtLeast(catalogVersion, item.MinimalClientVersion) || seen[id] {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(item.DisplayName)
		if name == "" {
			name = id
		}
		models = append(models, Model{ID: id, DisplayName: name, Description: strings.TrimSpace(item.Description)})
	}
	if len(models) == 0 {
		return fallbackModels(), userError("models_empty", "Codex 没有返回可用模型，已显示内置目录。", http.StatusBadGateway, nil)
	}
	return models, nil
}

func (m *Manager) authorizationURL(state, challenge string) string {
	query := url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirectURI},
		"scope": {oauthScope}, "code_challenge": {challenge}, "code_challenge_method": {"S256"},
		"state": {state}, "id_token_add_organizations": {"true"}, "codex_cli_simplified_flow": {"true"},
		"originator": {"pi"},
	}
	return m.authURL + "/oauth/authorize?" + query.Encode()
}

func (m *Manager) httpClient(ctx context.Context) *http.Client {
	client := m.clientFactory(ctx)
	if client == nil {
		return http.DefaultClient
	}
	return client
}

func (m *Manager) applyHeaders(req *http.Request, credential Credential) {
	req.Header.Set("Authorization", "Bearer "+credential.AccessToken)
	req.Header.Set("chatgpt-account-id", credential.AccountID)
	req.Header.Set("originator", "pi")
	req.Header.Set("User-Agent", m.userAgent())
}

func (m *Manager) userAgent() string {
	version := m.clientVersion
	if version == "" {
		version = "dev"
	}
	return "pi/nocode-go-" + version
}

func (m *Manager) catalogClientVersion() string {
	if _, ok := parseVersion(m.clientVersion); ok {
		return strings.TrimPrefix(m.clientVersion, "v")
	}
	return protocolClientVersion
}

func clientVersionAtLeast(current, minimum string) bool {
	if strings.TrimSpace(minimum) == "" {
		return true
	}
	currentParts, currentOK := parseVersion(current)
	minimumParts, minimumOK := parseVersion(minimum)
	if !currentOK || !minimumOK {
		return false
	}
	for index := range currentParts {
		if currentParts[index] != minimumParts[index] {
			return currentParts[index] > minimumParts[index]
		}
	}
	return true
}

func parseVersion(value string) ([3]int64, bool) {
	var result [3]int64
	value = strings.TrimPrefix(strings.TrimSpace(value), "v")
	value = strings.SplitN(value, "-", 2)[0]
	value = strings.SplitN(value, "+", 2)[0]
	parts := strings.Split(value, ".")
	if len(parts) != len(result) {
		return result, false
	}
	for index, part := range parts {
		parsed, err := strconv.ParseInt(part, 10, 64)
		if err != nil || parsed < 0 {
			return result, false
		}
		result[index] = parsed
	}
	return result, true
}

func (m *Manager) setLogin(session LoginSession) {
	m.mu.Lock()
	m.logins[session.ID] = session
	m.mu.Unlock()
}

func (m *Manager) completeLogin(id string) {
	m.mu.Lock()
	session := m.logins[id]
	session.State = LoginCompleted
	session.Error = ""
	session.CompletedAt = m.now().UTC()
	m.logins[id] = session
	m.mu.Unlock()
}

func (m *Manager) failLogin(id, message string) {
	m.mu.Lock()
	session := m.logins[id]
	if session.State == LoginCompleted {
		m.mu.Unlock()
		return
	}
	session.State = LoginFailed
	session.Error = message
	session.CompletedAt = m.now().UTC()
	m.logins[id] = session
	m.mu.Unlock()
}

// RateLimits 返回最近一次额度快照的副本。
func (m *Manager) RateLimits() RateLimits {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.limits
}

func (m *Manager) updateRateLimits(headers http.Header) {
	primary := parseRateLimitWindow(headers, "x-codex-primary")
	secondary := parseRateLimitWindow(headers, "x-codex-secondary")
	if primary == nil && secondary == nil {
		return
	}
	m.mu.Lock()
	m.limits = RateLimits{Primary: primary, Secondary: secondary, UpdatedAt: m.now().UTC()}
	m.mu.Unlock()
}

func parseRateLimitWindow(headers http.Header, prefix string) *RateLimitWindow {
	used, err := strconv.ParseFloat(strings.TrimSpace(headers.Get(prefix+"-used-percent")), 64)
	if err != nil {
		return nil
	}
	window := &RateLimitWindow{UsedPercent: used}
	window.WindowMinutes, _ = strconv.ParseInt(strings.TrimSpace(headers.Get(prefix+"-window-minutes")), 10, 64)
	if unix, err := strconv.ParseInt(strings.TrimSpace(headers.Get(prefix+"-reset-at")), 10, 64); err == nil && unix > 0 {
		window.ResetAt = time.Unix(unix, 0).UTC()
	}
	return window
}

func fallbackModels() []Model {
	return []Model{
		{ID: "gpt-5.5", DisplayName: "GPT-5.5"},
		{ID: "gpt-5.4", DisplayName: "GPT-5.4"},
		{ID: "gpt-5.4-mini", DisplayName: "GPT-5.4 mini"},
		{ID: "gpt-5.3-codex-spark", DisplayName: "GPT-5.3 Codex Spark"},
	}
}

func generatePKCE() (string, string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", "", err
	}
	verifier := base64.RawURLEncoding.EncodeToString(buffer)
	digest := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(digest[:]), nil
}

func randomHex(size int) (string, error) {
	buffer := make([]byte, size)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func extractAccountID(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", fmt.Errorf("invalid jwt")
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	var claims map[string]json.RawMessage
	if err := json.Unmarshal(data, &claims); err != nil {
		return "", err
	}
	var auth struct {
		AccountID string `json:"chatgpt_account_id"`
	}
	if err := json.Unmarshal(claims["https://api.openai.com/auth"], &auth); err != nil || auth.AccountID == "" {
		return "", fmt.Errorf("chatgpt account id missing")
	}
	return auth.AccountID, nil
}

func accountIDHint(accountID string) string {
	if len(accountID) <= 8 {
		return accountID
	}
	return accountID[:4] + "…" + accountID[len(accountID)-4:]
}

func writeOAuthPage(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, "<!doctype html><html lang=\"zh-CN\"><meta charset=\"utf-8\"><title>My Company 登录</title><body style=\"font-family:system-ui;padding:40px;color:#242421\"><h2>My Company</h2><p>"+message+"</p></body></html>")
}
