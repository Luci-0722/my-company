package modelcatalog

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

var (
	modelsDevAPIURL = "https://models.dev/api.json"
	modelsDevMu     sync.Mutex
	modelsDevCache  map[string]int64
)

// LookupContextWindow 从 models.dev 查询模型上下文窗口，并在进程内缓存结果。
func LookupContextWindow(ctx context.Context, client *http.Client, modelName string) (int64, bool, error) {
	candidates := modelLookupCandidates(modelName)
	if len(candidates) == 0 {
		return 0, false, nil
	}
	index, err := modelsDevIndex(ctx, client)
	if err != nil {
		return 0, false, err
	}
	for _, candidate := range candidates {
		if value := index[candidate]; value > 0 {
			return value, true, nil
		}
	}
	return 0, false, nil
}

func modelsDevIndex(ctx context.Context, client *http.Client) (map[string]int64, error) {
	modelsDevMu.Lock()
	defer modelsDevMu.Unlock()
	if modelsDevCache != nil {
		return modelsDevCache, nil
	}
	if client == nil {
		client = http.DefaultClient
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsDevAPIURL, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch models.dev failed: %s", response.Status)
	}
	var payload map[string]modelsDevProvider
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, err
	}
	index := map[string]int64{}
	for providerID, provider := range payload {
		for modelKey, model := range provider.Models {
			contextWindow := model.Limit.Context
			if contextWindow <= 0 {
				continue
			}
			addModelContext(index, modelKey, contextWindow)
			addModelContext(index, model.ID, contextWindow)
			addModelContext(index, providerID+"/"+modelKey, contextWindow)
			addModelContext(index, providerID+"/"+model.ID, contextWindow)
		}
	}
	modelsDevCache = index
	return index, nil
}

func addModelContext(index map[string]int64, key string, contextWindow int64) {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" || index[key] > 0 {
		return
	}
	index[key] = contextWindow
}

func modelLookupCandidates(modelName string) []string {
	modelName = strings.ToLower(strings.TrimSpace(modelName))
	if modelName == "" {
		return nil
	}
	seen := map[string]bool{}
	out := []string{}
	add := func(value string) {
		value = strings.Trim(value, "/ ")
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		out = append(out, value)
	}
	add(modelName)
	if index := strings.Index(modelName, "/"); index >= 0 {
		add(modelName[index+1:])
	}
	if index := strings.LastIndex(modelName, "/"); index >= 0 {
		add(modelName[index+1:])
	}
	return out
}

type modelsDevProvider struct {
	Models map[string]modelsDevModel `json:"models"`
}

type modelsDevModel struct {
	ID    string `json:"id"`
	Limit struct {
		Context int64 `json:"context"`
	} `json:"limit"`
}
