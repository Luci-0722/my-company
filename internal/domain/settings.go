package domain

import (
	_ "embed"
	"encoding/json"
	"os"
	"sort"
	"strings"
)

const (
	// BuiltInTeamLeaderAgentID 是所有普通团队必须使用的内置负责人岗位。
	BuiltInTeamLeaderAgentID = "001"
	// BuiltInExecutiveAssistantAgentID 是只属于董事长办公室的内置助理岗位。
	BuiltInExecutiveAssistantAgentID = "005"
	// DefaultLongMemoryModelName 是提取和整理阶段默认使用的稳定模型。
	DefaultLongMemoryModelName = "deepseek-创新/deepseek-v4-flash"
)

// Settings 保存 Web 后端的用户配置。
type Settings struct {
	Observability ObservabilitySettings `json:"observability" yaml:"observability"`
	Model         ModelSettings         `json:"model" yaml:"model"`
	Transcription TranscriptionSettings `json:"transcription" yaml:"transcription"`
	TextToSpeech  TextToSpeechSettings  `json:"textToSpeech" yaml:"textToSpeech"`
	AudioRouting  AudioRoutingSettings  `json:"audioRouting" yaml:"audioRouting"`
	Company       CompanySettings       `json:"company" yaml:"company"`
	Proxy         ProxySettings         `json:"proxy" yaml:"proxy"`
	WebSearch     WebSearchSettings     `json:"webSearch" yaml:"webSearch"`
	MCP           McpSettings           `json:"mcp" yaml:"mcp"`
	Plugins       PluginSettings        `json:"plugins" yaml:"plugins"`
	Channels      ChannelSettings       `json:"channels" yaml:"channels"`
	Agents        AgentSettings         `json:"agents" yaml:"agents"`
	Teams         TeamSettings          `json:"teams" yaml:"teams"`
}

// CompanySettings 保存公司级游戏状态。
type CompanySettings struct {
	Name                string             `json:"name" yaml:"name"`
	DecorationTheme     string             `json:"decorationTheme" yaml:"decorationTheme"`
	ChairmanOfficeStyle string             `json:"chairmanOfficeStyle" yaml:"chairmanOfficeStyle"`
	ProjectOfficeStyle  string             `json:"projectOfficeStyle" yaml:"projectOfficeStyle"`
	DesktopPetAutoStart bool               `json:"desktopPetAutoStart" yaml:"desktopPetAutoStart"`
	LongMemory          LongMemorySettings `json:"longMemory" yaml:"longMemory"`
	Owner               OwnerProfile       `json:"owner" yaml:"owner"`
	Assistant           AssistantProfile   `json:"assistant" yaml:"assistant"`
}

// LongMemorySettings 保存公司级长期记忆开关和两阶段模型配置。
type LongMemorySettings struct {
	Enabled                bool   `json:"enabled" yaml:"enabled"`
	ExtractModelName       string `json:"extractModelName" yaml:"extractModelName"`
	ConsolidationModelName string `json:"consolidationModelName" yaml:"consolidationModelName"`
}

// OwnerProfile 保存董事长档案；首次确认后由后端锁定。
type OwnerProfile struct {
	Name        string `json:"name" yaml:"name"`
	Title       string `json:"title" yaml:"title"`
	Description string `json:"description" yaml:"description"`
	Appearance  string `json:"appearance" yaml:"appearance"`
	Locked      bool   `json:"locked" yaml:"locked"`
}

// AssistantProfile 保存董事长助理档案。
type AssistantProfile struct {
	AgentID         string                 `json:"agentId" yaml:"agentId"`
	Name            string                 `json:"name" yaml:"name"`
	Title           string                 `json:"title" yaml:"title"`
	Age             int                    `json:"age" yaml:"age"`
	Appearance      string                 `json:"appearance" yaml:"appearance"`
	Personality     AssistantPersonality   `json:"personality,omitempty" yaml:"personality,omitempty"`
	ModelName       string                 `json:"modelName" yaml:"modelName"`
	ReasoningEffort string                 `json:"reasoningEffort" yaml:"reasoningEffort"`
	Enabled         bool                   `json:"enabled" yaml:"enabled"`
	Generated       bool                   `json:"generated" yaml:"generated"`
	Raw             map[string]interface{} `json:"raw,omitempty" yaml:"raw,omitempty"`
}

const (
	// ExecutiveAssistantAppearance 是董事长助理默认形象。
	ExecutiveAssistantAppearance = "assistant-01"
	DefaultChairmanAppearance    = "chairman-01"
)

var (
	ExecutiveAssistantAppearances = appearanceOptionsForRole("executive_assistant")
	ChairmanAppearances           = appearanceOptionsForRole("chairman")
)

//go:embed appearance_genders.generated.json
var appearanceGenderManifestData []byte

type appearanceGenderManifest struct {
	Source string                         `json:"source"`
	Roles  map[string]map[string][]string `json:"roles"`
}

var loadedAppearanceGenderManifest = loadAppearanceGenderManifest()

func AppearanceGenderManifestSource() string {
	return loadedAppearanceGenderManifest.Source
}

func loadAppearanceGenderManifest() appearanceGenderManifest {
	var manifest appearanceGenderManifest
	if err := json.Unmarshal(appearanceGenderManifestData, &manifest); err != nil {
		return appearanceGenderManifest{Roles: map[string]map[string][]string{}}
	}
	if manifest.Roles == nil {
		manifest.Roles = map[string]map[string][]string{}
	}
	return manifest
}

func appearanceOptionsForRole(role string) []string {
	genders := loadedAppearanceGenderManifest.Roles[role]
	if len(genders) == 0 {
		return nil
	}
	seen := map[string]bool{}
	for _, options := range genders {
		for _, option := range options {
			option = strings.TrimSpace(option)
			if option != "" {
				seen[option] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for option := range seen {
		out = append(out, option)
	}
	sort.Strings(out)
	return out
}

func appearanceOptionsForRoleGender(role string, gender EmployeeGender) []string {
	gender = NormalizeEmployeeGender(gender)
	if gender == "" {
		return nil
	}
	options := loadedAppearanceGenderManifest.Roles[role][string(gender)]
	return append([]string(nil), options...)
}

func employeeAppearanceRoleKey(role EmployeeRole, agentType string) string {
	if role == EmployeeRoleExecutiveAssistant || agentType == "executive_assistant" {
		return "executive_assistant"
	}
	if role == EmployeeRoleChairman || agentType == "chairman" {
		return "chairman"
	}
	return "employee"
}

func NormalizeEmployeeGender(value EmployeeGender) EmployeeGender {
	switch EmployeeGender(strings.TrimSpace(string(value))) {
	case EmployeeGenderMale:
		return EmployeeGenderMale
	case EmployeeGenderFemale:
		return EmployeeGenderFemale
	default:
		return ""
	}
}

func EmployeeGenderLabel(gender EmployeeGender) string {
	switch NormalizeEmployeeGender(gender) {
	case EmployeeGenderMale:
		return "男"
	case EmployeeGenderFemale:
		return "女"
	default:
		return ""
	}
}

func EmployeeGenderFromAppearance(appearance string) EmployeeGender {
	appearance = strings.TrimSpace(appearance)
	for _, genders := range loadedAppearanceGenderManifest.Roles {
		for gender, options := range genders {
			for _, option := range options {
				if appearance == option {
					return NormalizeEmployeeGender(EmployeeGender(gender))
				}
			}
		}
	}
	return ""
}

func EmployeeAppearanceOptionsForGender(role EmployeeRole, agentType string, gender EmployeeGender) []string {
	gender = NormalizeEmployeeGender(gender)
	return appearanceOptionsForRoleGender(employeeAppearanceRoleKey(role, agentType), gender)
}

func NormalizeExecutiveAssistantAppearance(value string) string {
	value = strings.TrimSpace(value)
	for _, appearance := range ExecutiveAssistantAppearances {
		if value == appearance {
			return appearance
		}
	}
	return ExecutiveAssistantAppearance
}

func NormalizeChairmanAppearance(value string) string {
	value = strings.TrimSpace(value)
	for _, appearance := range ChairmanAppearances {
		if value == appearance {
			return appearance
		}
	}
	return DefaultChairmanAppearance
}

// AssistantPersonality 是模型生成并持久化的助理性格档案。
type AssistantPersonality struct {
	Summary       string   `json:"summary" yaml:"summary"`
	Traits        []string `json:"traits" yaml:"traits"`
	SpeakingStyle string   `json:"speakingStyle" yaml:"speakingStyle"`
	WorkStyle     string   `json:"workStyle" yaml:"workStyle"`
	Quirks        []string `json:"quirks" yaml:"quirks"`
	Boundaries    []string `json:"boundaries" yaml:"boundaries"`
}

// AssistantPersonalityDescription 把旧的结构化秘书性格整理为统一的员工性格描述。
func AssistantPersonalityDescription(personality AssistantPersonality) string {
	lines := make([]string, 0, 6)
	if summary := strings.TrimSpace(personality.Summary); summary != "" {
		lines = append(lines, summary)
	}
	if traits := trimmedNonEmptyStrings(personality.Traits); len(traits) > 0 {
		lines = append(lines, "性格特质："+strings.Join(traits, "、"))
	}
	if style := strings.TrimSpace(personality.SpeakingStyle); style != "" {
		lines = append(lines, "说话方式："+style)
	}
	if style := strings.TrimSpace(personality.WorkStyle); style != "" {
		lines = append(lines, "工作方式："+style)
	}
	if quirks := trimmedNonEmptyStrings(personality.Quirks); len(quirks) > 0 {
		lines = append(lines, "个人习惯："+strings.Join(quirks, "；"))
	}
	if boundaries := trimmedNonEmptyStrings(personality.Boundaries); len(boundaries) > 0 {
		lines = append(lines, "行为边界："+strings.Join(boundaries, "；"))
	}
	return strings.Join(lines, "\n")
}

func trimmedNonEmptyStrings(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// ModelSettings 保存模型供应商和默认模型配置。
type ModelSettings struct {
	ProviderName           string             `json:"providerName" yaml:"providerName"`
	BaseURL                string             `json:"baseUrl" yaml:"baseUrl"`
	Model                  string             `json:"model" yaml:"model"`
	DefaultModel           string             `json:"defaultModel" yaml:"defaultModel"`
	DefaultReasoningEffort string             `json:"defaultReasoningEffort" yaml:"defaultReasoningEffort"`
	APIKey                 string             `json:"apiKey,omitempty" yaml:"apiKey,omitempty"`
	Temperature            float64            `json:"temperature" yaml:"temperature"`
	MaxOutputTokens        int                `json:"maxOutputTokens" yaml:"maxOutputTokens"`
	Providers              []ProviderSettings `json:"providers" yaml:"providers"`
}

// ModelType 描述模型可以接收的输入类型。
type ModelType string

const (
	// ModelTypeText 表示模型只接收文本输入。
	ModelTypeText ModelType = "text"
	// ModelTypeMultimodal 表示模型可以接收图片等多模态输入。
	ModelTypeMultimodal ModelType = "multimodal"
)

// NormalizeModelType 将空值或非法值收敛为默认的文本类型。
func NormalizeModelType(value ModelType) ModelType {
	if value == ModelTypeMultimodal {
		return ModelTypeMultimodal
	}
	return ModelTypeText
}

// ProviderSettings 保存一个模型供应商的 UI 配置。
type ProviderSettings struct {
	Name             string               `json:"name" yaml:"name"`
	AuthType         string               `json:"authType,omitempty" yaml:"authType,omitempty"`
	BaseURL          string               `json:"baseUrl" yaml:"baseUrl"`
	APIKey           string               `json:"apiKey,omitempty" yaml:"apiKey,omitempty"`
	Models           []string             `json:"models" yaml:"models"`
	ModelTypes       map[string]ModelType `json:"modelTypes,omitempty" yaml:"modelTypes,omitempty"`
	APIKeyConfigured bool                 `json:"apiKeyConfigured" yaml:"apiKeyConfigured"`
	Enabled          bool                 `json:"enabled" yaml:"enabled"`
}

// TranscriptionSettings 保存语音转文字模型配置。
type TranscriptionSettings struct {
	APIKey           string `json:"apiKey,omitempty" yaml:"apiKey,omitempty"`
	APIKeyConfigured bool   `json:"apiKeyConfigured" yaml:"apiKeyConfigured"`
	WorkspaceID      string `json:"workspaceId" yaml:"workspaceId"`
	Model            string `json:"model" yaml:"model"`
	Endpoint         string `json:"endpoint" yaml:"endpoint"`
}

// TextToSpeechSettings 保存文字转语音模型配置。
type TextToSpeechSettings struct {
	APIKey           string                     `json:"apiKey,omitempty" yaml:"apiKey,omitempty"`
	APIKeyConfigured bool                       `json:"apiKeyConfigured" yaml:"apiKeyConfigured"`
	WorkspaceID      string                     `json:"workspaceId" yaml:"workspaceId"`
	Model            string                     `json:"model" yaml:"model"`
	Voice            string                     `json:"voice" yaml:"voice"`
	Language         string                     `json:"language" yaml:"language"`
	Instructions     string                     `json:"instructions" yaml:"instructions"`
	Endpoint         string                     `json:"endpoint" yaml:"endpoint"`
	Enabled          bool                       `json:"enabled" yaml:"enabled"`
	PlaybackMode     TextToSpeechPlaybackMode   `json:"playbackMode" yaml:"playbackMode"`
	VoiceInputMode   TextToSpeechVoiceInputMode `json:"voiceInputMode" yaml:"voiceInputMode"`
	VoiceSendMode    TextToSpeechVoiceSendMode  `json:"voiceSendMode" yaml:"voiceSendMode"`
}

// AudioRoutingSettings 保存“听”和“说”工具使用的本机音频设备。
type AudioRoutingSettings struct {
	ListenInputDeviceID string `json:"listenInputDeviceId" yaml:"listenInputDeviceId"`
	SpeakOutputDeviceID string `json:"speakOutputDeviceId" yaml:"speakOutputDeviceId"`
}

type TextToSpeechPlaybackMode string

const (
	TextToSpeechPlaybackQueue     TextToSpeechPlaybackMode = "queue"
	TextToSpeechPlaybackInterrupt TextToSpeechPlaybackMode = "interrupt"
)

type TextToSpeechVoiceInputMode string

const (
	TextToSpeechVoiceInputManual   TextToSpeechVoiceInputMode = "manual"
	TextToSpeechVoiceInputAlwaysOn TextToSpeechVoiceInputMode = "always_on"
)

type TextToSpeechVoiceSendMode string

const (
	TextToSpeechVoiceSendQueue     TextToSpeechVoiceSendMode = "queue"
	TextToSpeechVoiceSendInterrupt TextToSpeechVoiceSendMode = "interrupt"
)

func NormalizeTextToSpeechPlaybackMode(value TextToSpeechPlaybackMode) TextToSpeechPlaybackMode {
	if value == TextToSpeechPlaybackInterrupt {
		return TextToSpeechPlaybackInterrupt
	}
	return TextToSpeechPlaybackQueue
}

func NormalizeTextToSpeechVoiceInputMode(value TextToSpeechVoiceInputMode) TextToSpeechVoiceInputMode {
	if value == TextToSpeechVoiceInputAlwaysOn {
		return TextToSpeechVoiceInputAlwaysOn
	}
	return TextToSpeechVoiceInputManual
}

func NormalizeTextToSpeechVoiceSendMode(value TextToSpeechVoiceSendMode) TextToSpeechVoiceSendMode {
	if value == TextToSpeechVoiceSendInterrupt {
		return TextToSpeechVoiceSendInterrupt
	}
	return TextToSpeechVoiceSendQueue
}

// ProxySettings 保存代理配置。
type ProxySettings struct {
	HTTP    string   `json:"http" yaml:"http"`
	HTTPS   string   `json:"https" yaml:"https"`
	NoProxy []string `json:"noProxy" yaml:"noProxy"`
}

// WebSearchSettings 保存联网搜索服务配置。
type WebSearchSettings struct {
	Provider   string                               `json:"provider" yaml:"provider"`
	MaxResults int                                  `json:"maxResults" yaml:"maxResults"`
	Providers  map[string]WebSearchProviderSettings `json:"providers" yaml:"providers"`
}

// WebSearchProviderSettings 保存单个联网搜索服务的独立配置。
type WebSearchProviderSettings struct {
	APIKey           string `json:"apiKey,omitempty" yaml:"apiKey,omitempty"`
	APIKeyConfigured bool   `json:"apiKeyConfigured" yaml:"apiKeyConfigured"`
	SearchDepth      string `json:"searchDepth,omitempty" yaml:"searchDepth,omitempty"`
}

// McpSettings 保存 MCP server 配置。
type McpSettings struct {
	Servers []McpServerSettings `json:"servers" yaml:"servers"`
}

// PluginSettings 保存公司已经安装并启用的插件。
type PluginSettings struct {
	Installations []PluginInstallation `json:"installations" yaml:"installations"`
}

// PluginInstallation 是一个已安装插件的可执行能力快照。
// 能力列表在安装时从插件包解析，运行时不依赖市场元数据。
type PluginInstallation struct {
	ID                string   `json:"id" yaml:"id"`
	Name              string   `json:"name" yaml:"name"`
	Version           string   `json:"version" yaml:"version"`
	Description       string   `json:"description" yaml:"description"`
	Author            string   `json:"author,omitempty" yaml:"author,omitempty"`
	Source            string   `json:"source" yaml:"source"`
	Enabled           bool     `json:"enabled" yaml:"enabled"`
	InstalledAt       string   `json:"installedAt" yaml:"installedAt"`
	PublisherKeyID    string   `json:"publisherKeyId" yaml:"publisherKeyId"`
	SignatureVerified bool     `json:"signatureVerified" yaml:"signatureVerified"`
	Digest            string   `json:"digest" yaml:"digest"`
	Platforms         []string `json:"platforms" yaml:"platforms"`
	Permissions       []string `json:"permissions" yaml:"permissions"`
	ApprovalMode      string   `json:"approvalMode" yaml:"approvalMode"`
	Skills            []string `json:"skills" yaml:"skills"`
	MCPServers        []string `json:"mcpServers" yaml:"mcpServers"`
	MCPToolNames      []string `json:"mcpToolNames" yaml:"mcpToolNames"`
}

// AgentSettings 保存全局 Agent 配置。内置 Agent 只是初始化时创建好的普通配置。
type AgentSettings struct {
	Items []AgentConfig `json:"items" yaml:"items"`
}

// AgentConfig 是一个可配置、平级的 Agent。
type AgentConfig struct {
	ID          string `json:"id" yaml:"id"`
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description" yaml:"description"`
	BuiltIn     bool   `json:"builtIn" yaml:"builtIn"`
	BuiltInKey  string `json:"builtInKey,omitempty" yaml:"builtInKey,omitempty"`
	Enabled     bool   `json:"enabled" yaml:"enabled"`
	// UserVisible 控制该岗位是否出现在普通团队的岗位模板和招聘入口。
	UserVisible     *bool              `json:"userVisible,omitempty" yaml:"userVisible,omitempty"`
	SystemPrompt    string             `json:"systemPrompt" yaml:"systemPrompt"`
	PromptSources   []PromptSource     `json:"promptSources" yaml:"promptSources"`
	Toolbox         AgentToolboxConfig `json:"toolbox" yaml:"toolbox"`
	ModelName       string             `json:"modelName" yaml:"modelName"`
	ReasoningEffort string             `json:"reasoningEffort" yaml:"reasoningEffort"`
	Appearance      string             `json:"appearance" yaml:"appearance"`
}

// AgentUserVisible 返回岗位是否应该展示给普通团队用户。
func AgentUserVisible(agent AgentConfig) bool {
	// 董事长助理是公司级岗位，不能因为历史配置缺少 userVisible 字段而进入普通团队入口。
	if strings.TrimSpace(agent.BuiltInKey) == BuiltInExecutiveAssistantAgentID || (agent.BuiltIn && strings.TrimSpace(agent.ID) == BuiltInExecutiveAssistantAgentID) {
		return false
	}
	return agent.UserVisible == nil || *agent.UserVisible
}

// AgentRecruitableByTeamLeader 判断岗位是否可由普通团队负责人自由招聘。
func AgentRecruitableByTeamLeader(agent AgentConfig) bool {
	id := strings.TrimSpace(agent.ID)
	builtInKey := strings.TrimSpace(agent.BuiltInKey)
	if !agent.Enabled || !AgentUserVisible(agent) || id == "" {
		return false
	}
	return id != BuiltInTeamLeaderAgentID && id != BuiltInExecutiveAssistantAgentID &&
		builtInKey != BuiltInTeamLeaderAgentID && builtInKey != BuiltInExecutiveAssistantAgentID
}

// PromptSource 描述需要合并进系统提示词的 Markdown 文件。
type PromptSource struct {
	Path    string `json:"path" yaml:"path"`
	Enabled bool   `json:"enabled" yaml:"enabled"`
}

// AgentToolboxConfig 保存 Agent 自己启用的工具箱能力。
type AgentToolboxConfig struct {
	ToolGroups         []string `json:"toolGroups" yaml:"toolGroups"`
	Tools              []string `json:"tools" yaml:"tools"`
	DisabledTools      []string `json:"disabledTools" yaml:"disabledTools"`
	Skills             []string `json:"skills" yaml:"skills"`
	DisabledMCPServers []string `json:"disabledMcpServers" yaml:"disabledMcpServers"`
}

// TeamSettings 保存全局团队配置；默认团队是用户偏好，内置团队由项目版本维护。
type TeamSettings struct {
	DefaultTeamTemplateID string       `json:"defaultTeamTemplateId" yaml:"defaultTeamTemplateId"`
	Items                 []TeamConfig `json:"items" yaml:"items"`
}

// TeamConfig 是一个可配置的会话团队，保存可招聘的全局 Agent 类型。
type TeamConfig struct {
	ID                    string `json:"id" yaml:"id"`
	Name                  string `json:"name" yaml:"name"`
	Description           string `json:"description" yaml:"description"`
	CollaborationProtocol string `json:"collaborationProtocol" yaml:"collaborationProtocol"`
	BuiltIn               bool   `json:"builtIn" yaml:"builtIn"`
	BuiltInKey            string `json:"builtInKey,omitempty" yaml:"builtInKey,omitempty"`
	Enabled               bool   `json:"enabled" yaml:"enabled"`
	// UserVisible 控制该团队模版是否出现在用户可选的团队模版入口；未配置时默认可见。
	UserVisible *bool `json:"userVisible,omitempty" yaml:"userVisible,omitempty"`
	// LeaderAgentType 是团队负责人岗位。
	LeaderAgentType string `json:"leaderAgentType" yaml:"leaderAgentType"`
	// AgentTypes 是团队可招聘岗位池。
	AgentTypes []TeamAgentConfig `json:"agentTypes" yaml:"agentTypes"`
}

// TeamUserVisible 返回团队模版是否应显示给用户；未配置时默认显示。
func TeamUserVisible(team TeamConfig) bool {
	return team.UserVisible == nil || *team.UserVisible
}

// TeamAgentConfig 保存团队允许招聘的岗位类型。
type TeamAgentConfig struct {
	Type string `json:"type" yaml:"type"`
	// MaxCount 是当前团队内该岗位允许招聘的最大人数，0 表示不限制。
	MaxCount int `json:"maxCount,omitempty" yaml:"maxCount,omitempty"`
	// InitialCount 是新建团队会话时该岗位自动创建的初始人数。
	InitialCount int `json:"initialCount,omitempty" yaml:"initialCount,omitempty"`
	// AutoJoin 表示新建团队会话时是否自动招聘该岗位。
	AutoJoin bool `json:"autoJoin,omitempty" yaml:"autoJoin,omitempty"`
}

// McpEnvItem 是 MCP 环境变量或 header 条目。
type McpEnvItem struct {
	Name  string `json:"name" yaml:"name"`
	Value string `json:"value" yaml:"value"`
}

// McpServerSettings 保存一个 MCP server 的连接与宿主授权配置。
type McpServerSettings struct {
	Name           string       `json:"name" yaml:"name"`
	Type           string       `json:"type" yaml:"type"`
	Command        string       `json:"command" yaml:"command"`
	URL            string       `json:"url" yaml:"url"`
	Args           []string     `json:"args" yaml:"args"`
	Env            []McpEnvItem `json:"env" yaml:"env"`
	PassEnv        []string     `json:"passEnv" yaml:"passEnv"`
	BearerTokenEnv string       `json:"bearerTokenEnv" yaml:"bearerTokenEnv"`
	Headers        []McpEnvItem `json:"headers" yaml:"headers"`
	EnvHeaders     []McpEnvItem `json:"envHeaders" yaml:"envHeaders"`
	CWD            string       `json:"cwd" yaml:"cwd"`
	Enabled        bool         `json:"enabled" yaml:"enabled"`
	// PermissionMode 控制该 server 提供的工具是否需要逐次确认。
	PermissionMode string `json:"permissionMode" yaml:"permissionMode"`
	// Isolated 仅供宿主运行时使用，禁止子进程继承 NoCode 的环境变量。
	Isolated bool `json:"-" yaml:"-"`
}

// ChannelSettings 保存外部消息通道状态。
type ChannelSettings struct {
	Connections           []ChannelConnection  `json:"connections" yaml:"connections"`
	Bindings              []ChannelBinding     `json:"bindings" yaml:"bindings"`
	SeenMessages          []ChannelSeenMessage `json:"seenMessages" yaml:"seenMessages"`
	DefaultWorkspacePath  string               `json:"defaultWorkspacePath,omitempty" yaml:"defaultWorkspacePath,omitempty"`
	DefaultConversationID ID                   `json:"defaultConversationId,omitempty" yaml:"defaultConversationId,omitempty"`
	DefaultAgentID        string               `json:"defaultAgentId,omitempty" yaml:"defaultAgentId,omitempty"`
}

// ChannelConnection 是旧前端显示的通道连接状态。
type ChannelConnection struct {
	ID        string         `json:"id" yaml:"id"`
	Label     string         `json:"label" yaml:"label"`
	Status    string         `json:"status" yaml:"status"`
	Detail    string         `json:"detail" yaml:"detail"`
	QRURL     string         `json:"qrUrl" yaml:"qrUrl"`
	QRPayload string         `json:"qrPayload" yaml:"qrPayload"`
	UpdatedAt string         `json:"updatedAt" yaml:"updatedAt"`
	Session   map[string]any `json:"session,omitempty" yaml:"session,omitempty"`
}

// ChannelBinding 记录外部聊天和本地会话的绑定关系。
type ChannelBinding struct {
	ChannelID      string `json:"channelId" yaml:"channelId"`
	ExternalChatID string `json:"externalChatId" yaml:"externalChatId"`
	ConversationID ID     `json:"conversationId" yaml:"conversationId"`
	AgentID        string `json:"agentId,omitempty" yaml:"agentId,omitempty"`
	WorkspacePath  string `json:"workspacePath" yaml:"workspacePath"`
	ContextToken   string `json:"contextToken,omitempty" yaml:"contextToken,omitempty"`
	CreatedAt      string `json:"createdAt" yaml:"createdAt"`
	UpdatedAt      string `json:"updatedAt" yaml:"updatedAt"`
}

// ChannelSeenMessage 记录已经处理过的外部消息，用于幂等去重。
type ChannelSeenMessage struct {
	ChannelID         string `json:"channelId" yaml:"channelId"`
	ExternalMessageID string `json:"externalMessageId" yaml:"externalMessageId"`
	SeenAt            string `json:"seenAt" yaml:"seenAt"`
}

// DefaultSettings 返回默认 Web 配置。
func DefaultSettings() Settings {
	return Settings{
		Observability: DefaultObservabilitySettings(),
		Model: ModelSettings{
			Temperature:     0.7,
			MaxOutputTokens: 16384,
			Providers:       []ProviderSettings{},
		},
		Transcription: TranscriptionSettings{
			Model: "paraformer-realtime-v2",
		},
		TextToSpeech: TextToSpeechSettings{
			Model:          "qwen3-tts-flash",
			Voice:          "Cherry",
			Language:       "Chinese",
			Instructions:   "用冷静、干练、略带秘书感的语气朗读。",
			Enabled:        true,
			PlaybackMode:   TextToSpeechPlaybackQueue,
			VoiceInputMode: TextToSpeechVoiceInputManual,
			VoiceSendMode:  TextToSpeechVoiceSendQueue,
		},
		Company: CompanySettings{
			DecorationTheme:     "classic",
			ChairmanOfficeStyle: "style-01",
			ProjectOfficeStyle:  "style-01",
			DesktopPetAutoStart: false,
			LongMemory: LongMemorySettings{
				ExtractModelName:       DefaultLongMemoryModelName,
				ConsolidationModelName: DefaultLongMemoryModelName,
			},
			Owner: OwnerProfile{
				Title:      "董事长",
				Appearance: DefaultChairmanAppearance,
			},
			Assistant: AssistantProfile{
				Title:      "董事长助理",
				Appearance: ExecutiveAssistantAppearance,
			},
		},
		Proxy: ProxySettings{NoProxy: []string{}},
		WebSearch: WebSearchSettings{
			Provider:   "tavily",
			MaxResults: 5,
			Providers: map[string]WebSearchProviderSettings{
				"tavily": {SearchDepth: "basic"},
				"brave":  {},
			},
		},
		MCP: McpSettings{Servers: []McpServerSettings{}},
		Plugins: PluginSettings{
			Installations: []PluginInstallation{},
		},
		Channels: ChannelSettings{
			Connections:          []ChannelConnection{},
			Bindings:             []ChannelBinding{},
			SeenMessages:         []ChannelSeenMessage{},
			DefaultWorkspacePath: defaultWorkspacePath(),
		},
		Agents: AgentSettings{
			Items: []AgentConfig{},
		},
		Teams: TeamSettings{
			Items: []TeamConfig{},
		},
	}
}

func defaultWorkspacePath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	return home
}
