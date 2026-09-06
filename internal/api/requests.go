package api

import "nocode_go/internal/domain"

type createConversationRequest struct {
	Title          string   `json:"title"`
	CreationMode   string   `json:"creationMode"`
	TeamTemplateID string   `json:"teamTemplateId"`
	WorkspacePath  string   `json:"workspacePath"`
	WorkspaceRoots []string `json:"workspaceRoots"`
}

type createMessageRequest struct {
	Text        string             `json:"text"`
	Diagnostics domain.Diagnostics `json:"diagnostics"`
}

type createPendingInputRequest struct {
	Diagnostics        domain.Diagnostics `json:"diagnostics"`
	AgentID            string             `json:"agent_id"`
	Text               string             `json:"text"`
	ReasoningEffort    string             `json:"reasoning_effort"`
	ToolPermissionMode string             `json:"tool_permission_mode"`
}

type createRunRequest struct {
	ConversationID     domain.ID `json:"conversationId"`
	AgentID            domain.ID `json:"agentId"`
	MessageID          domain.ID `json:"messageId"`
	ReasoningEffort    string    `json:"reasoningEffort"`
	ToolPermissionMode string    `json:"toolPermissionMode"`
}

type permissionDecisionRequest struct {
	Reason string                      `json:"reason"`
	Scope  domain.PermissionGrantScope `json:"scope"`
}

type compatSaveModelSettingsRequest struct {
	ProviderName           string                    `json:"provider_name"`
	PreviousProviderName   string                    `json:"previous_provider_name"`
	BaseURL                string                    `json:"base_url"`
	APIKey                 string                    `json:"api_key"`
	Model                  string                    `json:"model"`
	DefaultModel           *string                   `json:"default_model"`
	DefaultReasoningEffort string                    `json:"default_reasoning_effort"`
	Models                 []string                  `json:"models"`
	Providers              []domain.ProviderSettings `json:"providers"`
	Temperature            *float64                  `json:"temperature"`
	MaxOutputTokens        *int                      `json:"max_output_tokens"`
}

type compatSaveTranscriptionSettingsRequest struct {
	APIKey      string `json:"api_key"`
	WorkspaceID string `json:"workspace_id"`
	Model       string `json:"model"`
	Endpoint    string `json:"endpoint"`
}

type compatSaveTextToSpeechSettingsRequest struct {
	APIKey         string `json:"api_key"`
	WorkspaceID    string `json:"workspace_id"`
	Model          string `json:"model"`
	Voice          string `json:"voice"`
	Language       string `json:"language"`
	Instructions   string `json:"instructions"`
	Endpoint       string `json:"endpoint"`
	Enabled        bool   `json:"enabled"`
	PlaybackMode   string `json:"playback_mode"`
	VoiceInputMode string `json:"voice_input_mode"`
	VoiceSendMode  string `json:"voice_send_mode"`
}

type compatFetchModelsRequest struct {
	ProviderName string `json:"provider_name"`
	BaseURL      string `json:"base_url"`
	APIKey       string `json:"api_key"`
}

type updateEmployeeModelRequest struct {
	Name                  *string                    `json:"name"`
	ModelName             *string                    `json:"model_name"`
	ReasoningEffort       *string                    `json:"reasoning_effort"`
	Appearance            *string                    `json:"appearance"`
	CustomAppearanceImage *string                    `json:"custom_appearance_image"`
	Gender                *domain.EmployeeGender     `json:"gender"`
	Personality           *string                    `json:"personality"`
	ToolboxOverride       *domain.AgentToolboxConfig `json:"toolbox_override"`
	UseDefaultToolbox     *bool                      `json:"use_default_toolbox"`
}

type compatSaveProxySettingsRequest struct {
	HTTP    string   `json:"http"`
	HTTPS   string   `json:"https"`
	NoProxy []string `json:"no_proxy"`
}

type saveWebSearchSettingsRequest struct {
	Provider   string                                      `json:"provider"`
	MaxResults int                                         `json:"maxResults"`
	Providers  map[string]webSearchProviderSettingsRequest `json:"providers"`
}

type webSearchProviderSettingsRequest struct {
	APIKey      string `json:"apiKey"`
	SearchDepth string `json:"searchDepth"`
}

type testWebSearchSettingsRequest struct {
	Provider    string `json:"provider"`
	APIKey      string `json:"apiKey"`
	SearchDepth string `json:"searchDepth"`
}

type revealWebSearchAPIKeyRequest struct {
	Provider string `json:"provider"`
}

type compatPickWorkspaceRequest struct {
	InitialPath string `json:"initial_path"`
}

type generateAssistantRequest struct {
	WorkspacePath string `json:"workspace_path"`
}

type updateCompanyNameRequest struct {
	Name string `json:"name"`
}

type updateCompanyOwnerAppearanceRequest struct {
	Appearance string `json:"appearance"`
}

type compatConnectWeixinRequest struct {
	BotToken string `json:"bot_token"`
}

type compatCreateConversationRequest struct {
	Title          string   `json:"title"`
	CreationMode   string   `json:"creation_mode"`
	TeamTemplateID string   `json:"team_template_id"`
	WorkspacePath  string   `json:"workspace_path"`
	WorkspaceRoots []string `json:"workspace_roots"`
}

type compatUpdateConversationWorkspaceRequest struct {
	WorkspacePath string `json:"workspace_path"`
}

type compatCreateRunRequest struct {
	AgentID            domain.ID `json:"agent_id"`
	MessageID          domain.ID `json:"message_id"`
	ReasoningEffort    string    `json:"reasoning_effort"`
	ToolPermissionMode string    `json:"tool_permission_mode"`
}

type compatCreateSelfReviewRequest struct {
	AgentID         string             `json:"agent_id"`
	ReasoningEffort string             `json:"reasoning_effort"`
	Prompt          string             `json:"prompt"`
	Diagnostics     domain.Diagnostics `json:"diagnostics"`
}

type compatCreateContextCompressionRequest struct {
	AgentID         string             `json:"agent_id"`
	ReasoningEffort string             `json:"reasoning_effort"`
	Diagnostics     domain.Diagnostics `json:"diagnostics"`
}

type compatCreateMessageRequest struct {
	AgentID            string                 `json:"agent_id"`
	Content            string                 `json:"content"`
	Attachments        []compatAttachment     `json:"attachments"`
	PluginMentions     []domain.PluginMention `json:"plugin_mentions"`
	ReasoningEffort    string                 `json:"reasoning_effort"`
	ToolPermissionMode string                 `json:"tool_permission_mode"`
	Diagnostics        domain.Diagnostics     `json:"diagnostics"`
}

type compatCreatePendingInputRequest struct {
	Diagnostics        domain.Diagnostics     `json:"diagnostics"`
	AgentID            string                 `json:"agent_id"`
	Content            string                 `json:"content"`
	Attachments        []compatAttachment     `json:"attachments"`
	PluginMentions     []domain.PluginMention `json:"plugin_mentions"`
	ReasoningEffort    string                 `json:"reasoning_effort"`
	ToolPermissionMode string                 `json:"tool_permission_mode"`
}

type markMessageNoticesReadRequest struct {
	IDs            []string `json:"ids"`
	Status         string   `json:"status"`
	Scope          string   `json:"scope"`
	ConversationID string   `json:"conversation_id"`
	RunID          string   `json:"run_id"`
	AgentID        string   `json:"agent_id"`
	EmployeeID     string   `json:"employee_id"`
	TargetType     string   `json:"target_type"`
	TargetID       string   `json:"target_id"`
}

type compatAttachment struct {
	Type      string `json:"type"`
	MimeType  string `json:"mimeType"`
	DataURL   string `json:"dataUrl"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
}
