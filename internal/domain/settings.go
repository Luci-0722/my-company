package domain

// Settings 保存 Web 后端的用户配置。
type Settings struct {
	Model    ModelSettings   `json:"model"`
	Proxy    ProxySettings   `json:"proxy"`
	MCP      McpSettings     `json:"mcp"`
	Channels ChannelSettings `json:"channels"`
}

// ModelSettings 保存模型供应商和默认模型配置。
type ModelSettings struct {
	ProviderName    string             `json:"providerName"`
	BaseURL         string             `json:"baseUrl"`
	Model           string             `json:"model"`
	DefaultModel    string             `json:"defaultModel"`
	APIKey          string             `json:"apiKey,omitempty"`
	Temperature     float64            `json:"temperature"`
	MaxOutputTokens int                `json:"maxOutputTokens"`
	Providers       []ProviderSettings `json:"providers"`
}

// ProviderSettings 保存一个模型供应商的 UI 配置。
type ProviderSettings struct {
	Name             string `json:"name"`
	BaseURL          string `json:"baseUrl"`
	APIKey           string `json:"apiKey,omitempty"`
	APIKeyConfigured bool   `json:"apiKeyConfigured"`
	Enabled          bool   `json:"enabled"`
}

// ProxySettings 保存代理配置。
type ProxySettings struct {
	HTTP    string   `json:"http"`
	HTTPS   string   `json:"https"`
	NoProxy []string `json:"noProxy"`
}

// McpSettings 保存 MCP server 配置。
type McpSettings struct {
	Servers []McpServerSettings `json:"servers"`
}

// McpEnvItem 是 MCP 环境变量或 header 条目。
type McpEnvItem struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// McpServerSettings 是旧前端使用的 MCP server 配置结构。
type McpServerSettings struct {
	Name           string       `json:"name"`
	Type           string       `json:"type"`
	Command        string       `json:"command"`
	URL            string       `json:"url"`
	Args           []string     `json:"args"`
	Env            []McpEnvItem `json:"env"`
	PassEnv        []string     `json:"passEnv"`
	BearerTokenEnv string       `json:"bearerTokenEnv"`
	Headers        []McpEnvItem `json:"headers"`
	EnvHeaders     []McpEnvItem `json:"envHeaders"`
	CWD            string       `json:"cwd"`
	Enabled        bool         `json:"enabled"`
}

// ChannelSettings 保存外部消息通道状态。
type ChannelSettings struct {
	Connections  []ChannelConnection  `json:"connections"`
	Bindings     []ChannelBinding     `json:"bindings"`
	SeenMessages []ChannelSeenMessage `json:"seenMessages"`
}

// ChannelConnection 是旧前端显示的通道连接状态。
type ChannelConnection struct {
	ID        string         `json:"id"`
	Label     string         `json:"label"`
	Status    string         `json:"status"`
	Detail    string         `json:"detail"`
	QRURL     string         `json:"qrUrl"`
	QRPayload string         `json:"qrPayload"`
	UpdatedAt string         `json:"updatedAt"`
	Session   map[string]any `json:"session,omitempty"`
}

// ChannelBinding 记录外部聊天和本地会话的绑定关系。
type ChannelBinding struct {
	ChannelID      string `json:"channelId"`
	ExternalChatID string `json:"externalChatId"`
	ConversationID ID     `json:"conversationId"`
	WorkspacePath  string `json:"workspacePath"`
	ContextToken   string `json:"contextToken,omitempty"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// ChannelSeenMessage 记录已经处理过的外部消息，用于幂等去重。
type ChannelSeenMessage struct {
	ChannelID         string `json:"channelId"`
	ExternalMessageID string `json:"externalMessageId"`
	SeenAt            string `json:"seenAt"`
}

// DefaultSettings 返回默认 Web 配置。
func DefaultSettings() Settings {
	return Settings{
		Model: ModelSettings{
			ProviderName:    "openai",
			Model:           "gpt-5.4",
			DefaultModel:    "openai/gpt-5.4",
			Temperature:     0.7,
			MaxOutputTokens: 4096,
			Providers: []ProviderSettings{
				{Name: "openai", Enabled: true},
			},
		},
		Proxy: ProxySettings{NoProxy: []string{}},
		MCP:   McpSettings{Servers: []McpServerSettings{}},
		Channels: ChannelSettings{
			Connections:  []ChannelConnection{},
			Bindings:     []ChannelBinding{},
			SeenMessages: []ChannelSeenMessage{},
		},
	}
}
