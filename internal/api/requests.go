package api

import "nocode_go/internal/domain"

type createConversationRequest struct {
	Title         string `json:"title"`
	AgentType     string `json:"agentType"`
	WorkspacePath string `json:"workspacePath"`
	ModelName     string `json:"modelName"`
}

type createMessageRequest struct {
	Text string `json:"text"`
}

type createRunRequest struct {
	ConversationID     domain.ID `json:"conversationId"`
	MessageID          domain.ID `json:"messageId"`
	ModelName          string    `json:"modelName"`
	ReasoningEffort    string    `json:"reasoningEffort"`
	ToolPermissionMode string    `json:"toolPermissionMode"`
}

type permissionDecisionRequest struct {
	Reason string `json:"reason"`
}

type compatSaveModelSettingsRequest struct {
	ProviderName         string   `json:"provider_name"`
	PreviousProviderName string   `json:"previous_provider_name"`
	BaseURL              string   `json:"base_url"`
	APIKey               string   `json:"api_key"`
	Model                string   `json:"model"`
	Models               []string `json:"models"`
	Temperature          *float64 `json:"temperature"`
	MaxOutputTokens      *int     `json:"max_output_tokens"`
}

type compatFetchModelsRequest struct {
	ProviderName string `json:"provider_name"`
	BaseURL      string `json:"base_url"`
	APIKey       string `json:"api_key"`
}

type compatSaveProxySettingsRequest struct {
	HTTP    string   `json:"http"`
	HTTPS   string   `json:"https"`
	NoProxy []string `json:"no_proxy"`
}

type compatPickWorkspaceRequest struct {
	InitialPath string `json:"initial_path"`
}

type compatConnectWeixinRequest struct {
	BotToken string `json:"bot_token"`
}

type compatCreateConversationRequest struct {
	Title         string `json:"title"`
	AgentType     string `json:"agent_type"`
	WorkspacePath string `json:"workspace_path"`
}

type compatCreateRunRequest struct {
	MessageID          domain.ID `json:"message_id"`
	ModelName          string    `json:"model_name"`
	ReasoningEffort    string    `json:"reasoning_effort"`
	ToolPermissionMode string    `json:"tool_permission_mode"`
}

type compatCreateMessageRequest struct {
	Content     string                  `json:"content"`
	Attachments []compatImageAttachment `json:"attachments"`
}

type compatCreatePendingInputRequest struct {
	Content     string                  `json:"content"`
	Attachments []compatImageAttachment `json:"attachments"`
}

type compatImageAttachment struct {
	Type     string `json:"type"`
	MimeType string `json:"mimeType"`
	DataURL  string `json:"dataUrl"`
	Name     string `json:"name"`
}
