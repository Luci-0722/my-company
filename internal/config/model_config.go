package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/modelcatalog"
)

// LoadModelSettingsFile 读取 Python NoCode 使用的 .nocode/config.yaml 模型配置。
func LoadModelSettingsFile(path string) (domain.ModelSettings, bool, error) {
	if strings.TrimSpace(path) == "" {
		path = discoverModelConfigPath()
	}
	if strings.TrimSpace(path) == "" {
		return domain.ModelSettings{}, false, nil
	}
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return domain.ModelSettings{}, false, nil
	}
	if err != nil {
		return domain.ModelSettings{}, false, err
	}
	defer file.Close()

	providers := []domain.ProviderSettings{}
	defaultModel := ""
	topLevelModel := ""
	topLevelBaseURL := ""
	topLevelAPIKey := ""
	temperature := 0.0
	maxTokens := 0
	inProviders := false
	currentProvider := -1

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		rawLine := stripYAMLComment(scanner.Text())
		if strings.TrimSpace(rawLine) == "" {
			continue
		}
		indent := leadingSpaces(rawLine)
		line := strings.TrimSpace(rawLine)
		if indent == 0 {
			inProviders = false
			currentProvider = -1
			key, value, ok := splitYAMLPair(line)
			if !ok {
				continue
			}
			switch key {
			case "providers":
				inProviders = true
			case "default_model":
				defaultModel = cleanYAMLValue(value)
			case "model":
				topLevelModel = cleanYAMLValue(value)
			case "base_url":
				topLevelBaseURL = modelcatalog.NormalizeBaseURL(cleanYAMLValue(value))
			case "api_key":
				topLevelAPIKey = cleanYAMLValue(value)
			case "temperature":
				temperature = parseFloat(value)
			case "max_tokens", "max_output_tokens":
				maxTokens = parseInt(value)
			}
			continue
		}
		if !inProviders {
			continue
		}
		if indent == 2 && strings.HasSuffix(line, ":") {
			name := strings.TrimSuffix(line, ":")
			providers = append(providers, domain.ProviderSettings{Name: name})
			currentProvider = len(providers) - 1
			continue
		}
		if indent >= 4 && currentProvider >= 0 {
			key, value, ok := splitYAMLPair(line)
			if !ok {
				continue
			}
			switch key {
			case "base_url":
				providers[currentProvider].BaseURL = modelcatalog.NormalizeBaseURL(cleanYAMLValue(value))
			case "api_key":
				providers[currentProvider].APIKey = cleanYAMLValue(value)
				providers[currentProvider].APIKeyConfigured = providers[currentProvider].APIKey != ""
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return domain.ModelSettings{}, false, err
	}
	if len(providers) == 0 && topLevelModel != "" {
		providers = append(providers, domain.ProviderSettings{
			Name:             "custom",
			BaseURL:          topLevelBaseURL,
			APIKey:           topLevelAPIKey,
			APIKeyConfigured: topLevelAPIKey != "",
			Enabled:          true,
		})
		defaultModel = "custom/" + topLevelModel
	}
	if len(providers) == 0 || defaultModel == "" {
		return domain.ModelSettings{}, false, nil
	}
	providerName, modelID := splitModelName(defaultModel)
	for i := range providers {
		if providers[i].Name == providerName {
			providers[i].Enabled = true
		}
		providers[i].APIKeyConfigured = providers[i].APIKeyConfigured || providers[i].APIKey != ""
	}
	active := domain.ProviderSettings{}
	for _, provider := range providers {
		if provider.Name == providerName {
			active = provider
			break
		}
	}
	if active.Name == "" {
		return domain.ModelSettings{}, false, nil
	}
	if temperature == 0 {
		temperature = 0.7
	}
	if maxTokens == 0 {
		maxTokens = 4096
	}
	return domain.ModelSettings{
		ProviderName:    providerName,
		BaseURL:         active.BaseURL,
		Model:           modelID,
		DefaultModel:    defaultModel,
		APIKey:          active.APIKey,
		Temperature:     temperature,
		MaxOutputTokens: maxTokens,
		Providers:       providers,
	}, true, nil
}

func discoverModelConfigPath() string {
	candidates := []string{
		filepath.Join(".nocode", "config.yaml"),
		filepath.Join("..", "nocode_agent", ".nocode", "config.yaml"),
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".nocode", "config.yaml"))
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func stripYAMLComment(line string) string {
	inQuote := rune(0)
	for index, char := range line {
		if char == '"' || char == '\'' {
			if inQuote == 0 {
				inQuote = char
			} else if inQuote == char {
				inQuote = 0
			}
		}
		if char == '#' && inQuote == 0 {
			return line[:index]
		}
	}
	return line
}

func leadingSpaces(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

func splitYAMLPair(line string) (string, string, bool) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
}

func cleanYAMLValue(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, `"'`)
	return value
}

func parseFloat(value string) float64 {
	parsed, _ := strconv.ParseFloat(cleanYAMLValue(value), 64)
	return parsed
}

func parseInt(value string) int {
	parsed, _ := strconv.Atoi(cleanYAMLValue(value))
	return parsed
}

func splitModelName(modelName string) (string, string) {
	parts := strings.SplitN(strings.TrimSpace(modelName), "/", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return parts[0], parts[1]
}
