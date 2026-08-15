package openaicodex

import (
	"context"
	"errors"
	"net/http"
	"time"
)

const (
	// ProviderName 是模型设置中使用的稳定供应商标识。
	ProviderName = "openai-codex"
	// AuthType 表示供应商使用 ChatGPT OAuth，而不是 API Key。
	AuthType = "chatgpt_oauth"

	clientID              = "app_EMoamEEZ73f0CkXaXp7hrann"
	authBaseURL           = "https://auth.openai.com"
	backendBaseURL        = "https://chatgpt.com/backend-api"
	redirectURI           = "http://localhost:1455/auth/callback"
	deviceRedirectURI     = authBaseURL + "/deviceauth/callback"
	deviceVerificationURI = authBaseURL + "/codex/device"
	oauthScope            = "openid profile email offline_access"
	protocolClientVersion = "0.147.0"
	credentialService     = "nocode-go"
	credentialAccount     = "openai-codex"
)

var ErrCredentialNotFound = errors.New("openai codex credential not found")

// Credential 是只允许写入系统凭证库的 ChatGPT OAuth 凭证。
type Credential struct {
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	ExpiresAt    time.Time `json:"expiresAt"`
	AccountID    string    `json:"accountId"`
}

// CredentialStore 隔离系统钥匙串实现，便于在测试中使用内存存储。
type CredentialStore interface {
	Load(context.Context) (Credential, error)
	Save(context.Context, Credential) error
	Delete(context.Context) error
}

// HTTPClientFactory 按当前代理设置创建 HTTP 客户端。
type HTTPClientFactory func(context.Context) *http.Client

// RateLimitWindow 是 Codex 返回的一个额度窗口。
type RateLimitWindow struct {
	UsedPercent   float64   `json:"usedPercent"`
	WindowMinutes int64     `json:"windowMinutes,omitempty"`
	ResetAt       time.Time `json:"resetAt,omitempty"`
}

// RateLimits 保存最近一次模型响应携带的额度快照。
type RateLimits struct {
	Primary   *RateLimitWindow `json:"primary,omitempty"`
	Secondary *RateLimitWindow `json:"secondary,omitempty"`
	UpdatedAt time.Time        `json:"updatedAt,omitempty"`
}

// Status 是前端可见的登录状态，不包含任何 token。
type Status struct {
	Available     bool       `json:"available"`
	Authenticated bool       `json:"authenticated"`
	AccountIDHint string     `json:"accountIdHint,omitempty"`
	RateLimits    RateLimits `json:"rateLimits"`
	Error         string     `json:"error,omitempty"`
}

// LoginMethod 是支持的 OAuth 交互方式。
type LoginMethod string

const (
	LoginBrowser    LoginMethod = "browser"
	LoginDeviceCode LoginMethod = "device_code"
)

// LoginState 是登录任务的状态。
type LoginState string

const (
	LoginPending   LoginState = "pending"
	LoginCompleted LoginState = "completed"
	LoginFailed    LoginState = "failed"
)

// LoginSession 是可安全返回前端的登录任务快照。
type LoginSession struct {
	ID               string      `json:"id"`
	Method           LoginMethod `json:"method"`
	State            LoginState  `json:"state"`
	AuthorizationURL string      `json:"authorizationUrl,omitempty"`
	VerificationURL  string      `json:"verificationUrl,omitempty"`
	UserCode         string      `json:"userCode,omitempty"`
	Error            string      `json:"error,omitempty"`
	CreatedAt        time.Time   `json:"createdAt"`
	CompletedAt      time.Time   `json:"completedAt,omitempty"`
}

// Model 是 ChatGPT Codex 后端返回的可用模型。
type Model struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Description string `json:"description,omitempty"`
}

// UserError 是可以安全展示给玩家的中文错误。
type UserError struct {
	Code       string
	Message    string
	StatusCode int
	Cause      error
}

func (e *UserError) Error() string { return e.Message }

func (e *UserError) Unwrap() error { return e.Cause }

func userError(code, message string, status int, cause error) error {
	return &UserError{Code: code, Message: message, StatusCode: status, Cause: cause}
}
