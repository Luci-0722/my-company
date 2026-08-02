package websearch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/httpclient"
)

const braveSearchURL = "https://api.search.brave.com/res/v1/web/search"

// BraveProvider 通过 Brave Search API 执行联网搜索。
type BraveProvider struct {
	apiKey   string
	endpoint string
	client   *http.Client
}

// NewBraveProvider 创建 Brave 搜索服务。
func NewBraveProvider(apiKey string, proxy domain.ProxySettings) *BraveProvider {
	return &BraveProvider{
		apiKey:   strings.TrimSpace(apiKey),
		endpoint: braveSearchURL,
		client:   httpclient.New(proxy, 20*time.Second),
	}
}

type braveSearchResponse struct {
	Web struct {
		Results []struct {
			Title       string `json:"title"`
			URL         string `json:"url"`
			Description string `json:"description"`
			PageAge     string `json:"page_age"`
		} `json:"results"`
	} `json:"web"`
}

// Search 执行一次 Brave 搜索并统一结果结构。
func (provider *BraveProvider) Search(ctx context.Context, request Request) ([]Result, error) {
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
	endpoint, err := url.Parse(provider.endpoint)
	if err != nil {
		return nil, err
	}
	queryValues := endpoint.Query()
	queryValues.Set("q", query)
	queryValues.Set("count", strconv.Itoa(maxResults))
	endpoint.RawQuery = queryValues.Encode()
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	httpRequest.Header.Set("X-Subscription-Token", provider.apiKey)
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
	var decoded braveSearchResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, &Error{Code: ErrorInvalidReply, Status: response.StatusCode, Err: err}
	}
	results := make([]Result, 0, len(decoded.Web.Results))
	for _, item := range decoded.Web.Results {
		title := strings.TrimSpace(item.Title)
		resultURL := strings.TrimSpace(item.URL)
		if title == "" || resultURL == "" {
			continue
		}
		results = append(results, Result{
			Title:       title,
			URL:         resultURL,
			Snippet:     strings.TrimSpace(item.Description),
			PublishedAt: strings.TrimSpace(item.PageAge),
		})
	}
	return results, nil
}
