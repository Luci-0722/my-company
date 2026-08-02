package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/httpclient"
)

const tavilySearchURL = "https://api.tavily.com/search"

// TavilyProvider 通过 Tavily Search API 执行联网搜索。
type TavilyProvider struct {
	apiKey   string
	endpoint string
	client   *http.Client
}

// NewTavilyProvider 创建 Tavily 搜索服务。
func NewTavilyProvider(apiKey string, proxy domain.ProxySettings) *TavilyProvider {
	return &TavilyProvider{
		apiKey:   strings.TrimSpace(apiKey),
		endpoint: tavilySearchURL,
		client:   httpclient.New(proxy, 20*time.Second),
	}
}

type tavilySearchRequest struct {
	Query             string `json:"query"`
	SearchDepth       string `json:"search_depth"`
	MaxResults        int    `json:"max_results"`
	IncludeAnswer     bool   `json:"include_answer"`
	IncludeRawContent bool   `json:"include_raw_content"`
}

type tavilySearchResponse struct {
	Results []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Content string `json:"content"`
	} `json:"results"`
}

// Search 执行一次 Tavily 搜索并统一结果结构。
func (provider *TavilyProvider) Search(ctx context.Context, request Request) ([]Result, error) {
	query := strings.TrimSpace(request.Query)
	if query == "" {
		return nil, fmt.Errorf("搜索关键词不能为空")
	}
	maxResults := request.MaxResults
	if maxResults <= 0 {
		maxResults = 5
	}
	if maxResults > 10 {
		maxResults = 10
	}
	searchDepth := strings.ToLower(strings.TrimSpace(request.SearchDepth))
	if searchDepth != "advanced" {
		searchDepth = "basic"
	}
	payload, err := json.Marshal(tavilySearchRequest{
		Query:             query,
		SearchDepth:       searchDepth,
		MaxResults:        maxResults,
		IncludeAnswer:     false,
		IncludeRawContent: false,
	})
	if err != nil {
		return nil, err
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, provider.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpRequest.Header.Set("Authorization", "Bearer "+provider.apiKey)
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "application/json")
	response, err := provider.client.Do(httpRequest)
	if err != nil {
		return nil, &Error{Code: ErrorUnavailable, Err: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 2*1024*1024))
	if err != nil {
		return nil, &Error{Code: ErrorUnavailable, Status: response.StatusCode, Err: err}
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, statusError(response.StatusCode)
	}
	var decoded tavilySearchResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, &Error{Code: ErrorInvalidReply, Status: response.StatusCode, Err: err}
	}
	results := make([]Result, 0, len(decoded.Results))
	for _, item := range decoded.Results {
		item.Title = strings.TrimSpace(item.Title)
		item.URL = strings.TrimSpace(item.URL)
		item.Content = strings.TrimSpace(item.Content)
		if item.Title == "" || item.URL == "" {
			continue
		}
		results = append(results, Result{Title: item.Title, URL: item.URL, Snippet: item.Content})
	}
	return results, nil
}

func statusError(status int) error {
	code := ErrorUnavailable
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		code = ErrorUnauthorized
	case http.StatusTooManyRequests:
		code = ErrorRateLimited
	}
	return &Error{Code: code, Status: status, Err: fmt.Errorf("搜索服务返回 HTTP %d", status)}
}
