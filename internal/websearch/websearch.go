package websearch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"nocode_go/internal/domain"
)

const (
	tavilyProvider = "tavily"
	braveProvider  = "brave"
)

// Request 描述一次联网搜索请求。
type Request struct {
	Query       string
	MaxResults  int
	SearchDepth string
}

// Result 是不同搜索服务统一后的单条搜索结果。
type Result struct {
	Title       string
	URL         string
	Snippet     string
	PublishedAt string
}

// Provider 是联网搜索服务的统一接口。
type Provider interface {
	Search(ctx context.Context, request Request) ([]Result, error)
}

// ErrorCode 标识可稳定映射给用户的搜索错误类型。
type ErrorCode string

const (
	ErrorNotConfigured ErrorCode = "not_configured"
	ErrorUnauthorized  ErrorCode = "unauthorized"
	ErrorRateLimited   ErrorCode = "rate_limited"
	ErrorUnavailable   ErrorCode = "unavailable"
	ErrorInvalidReply  ErrorCode = "invalid_reply"
)

// Error 保存搜索服务错误分类和底层原因。
type Error struct {
	Code   ErrorCode
	Status int
	Err    error
}

func (err *Error) Error() string {
	if err == nil {
		return ""
	}
	if err.Err != nil {
		return err.Err.Error()
	}
	return string(err.Code)
}

func (err *Error) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Err
}

// NewProvider 根据配置创建搜索服务。
func NewProvider(settings domain.WebSearchSettings, proxy domain.ProxySettings) (Provider, error) {
	provider := strings.ToLower(strings.TrimSpace(settings.Provider))
	if provider == "" {
		provider = tavilyProvider
	}
	config, configured := settings.Providers[provider]
	if !configured {
		return nil, &Error{Code: ErrorNotConfigured, Err: fmt.Errorf("不支持的搜索服务: %s", provider)}
	}
	if strings.TrimSpace(config.APIKey) == "" {
		return nil, &Error{Code: ErrorNotConfigured, Err: errors.New("缺少搜索服务 API Key")}
	}
	switch provider {
	case tavilyProvider:
		return NewTavilyProvider(config.APIKey, proxy), nil
	case braveProvider:
		return NewBraveProvider(config.APIKey, proxy), nil
	default:
		return nil, &Error{Code: ErrorNotConfigured, Err: fmt.Errorf("不支持的搜索服务: %s", provider)}
	}
}

// UserMessage 把内部错误转换成面向用户的中文提示。
func UserMessage(err error) string {
	var searchErr *Error
	if !errors.As(err, &searchErr) {
		return "联网搜索暂时不可用，请稍后重试。"
	}
	switch searchErr.Code {
	case ErrorNotConfigured:
		return "请先在“设置 → 公司网络 → 联网搜索”中配置搜索服务。"
	case ErrorUnauthorized:
		return "搜索服务 API Key 无效，请检查联网搜索设置。"
	case ErrorRateLimited:
		return "搜索服务额度已用完或请求过于频繁，请稍后重试。"
	case ErrorInvalidReply:
		return "搜索服务返回了无法识别的数据，请稍后重试。"
	default:
		return "搜索服务暂时无响应，请稍后重试。"
	}
}
