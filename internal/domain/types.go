package domain

import "time"

// ConversationKind 表示会话在公司里的职责边界。
type ConversationKind string

const (
	// ConversationKindTeam 表示普通团队工作会话。
	ConversationKindTeam ConversationKind = "team"
	// ConversationKindCompany 表示董事长助理所在的公司级会话。
	ConversationKindCompany ConversationKind = "company"
)

// ID 是领域对象通用的唯一标识类型。
type ID string

// Role 表示消息在 agent 对话记录中的生产者。
type Role string

const (
	// RoleSystem 用于系统指令和开发者指令。
	RoleSystem Role = "system"
	// RoleUser 表示用户提交的消息。
	RoleUser Role = "user"
	// RoleAssistant 表示模型生成的 assistant 输出。
	RoleAssistant Role = "assistant"
	// RoleTool 表示工具调用结果消息。
	RoleTool Role = "tool"
)

// ContentType 描述内容块承载的数据类型。
type ContentType string

const (
	// ContentText 表示纯文本内容。
	ContentText ContentType = "text"
	// ContentImageURL 表示图片引用，通常是 data URL 或远程 URL。
	ContentImageURL ContentType = "image_url"
	// ContentLocalFilePath 表示用户明确粘贴的本地普通文件路径引用。
	ContentLocalFilePath ContentType = "local_file_path"
)

// ContentBlock 是消息内容中的一个结构化内容块。
type ContentBlock struct {
	// Type 决定当前内容块使用哪个载荷字段。
	Type ContentType `json:"type"`
	// Text 在 Type 为 ContentText 时保存纯文本。
	Text string `json:"text,omitempty"`
	// ImageURL 在 Type 为 ContentImageURL 时保存图片 URL。
	ImageURL string `json:"imageUrl,omitempty"`
	// FilePath 在 Type 为 ContentLocalFilePath 时保存用户授权读取的绝对路径。
	FilePath string `json:"filePath,omitempty"`
	// FileName 保存本地文件的展示名称。
	FileName string `json:"fileName,omitempty"`
	// FileSizeBytes 保存消息提交时观察到的文件大小，不包含文件内容。
	FileSizeBytes int64 `json:"fileSizeBytes,omitempty"`
}

// PluginMentionKind 表示用户显式选择的是整个插件还是插件内的具体 Skill。
type PluginMentionKind string

const (
	// PluginMentionPlugin 表示用户显式选择整个插件。
	PluginMentionPlugin PluginMentionKind = "plugin"
	// PluginMentionSkill 表示用户显式选择插件内的具体 Skill。
	PluginMentionSkill PluginMentionKind = "plugin_skill"
)

// PluginMention 是用户通过输入框候选菜单选择的结构化插件引用。
// 显示文本仍保存在普通文本内容块中；该结构只承载可信的运行时目标。
type PluginMention struct {
	Kind       PluginMentionKind `json:"kind"`
	PluginID   string            `json:"pluginId"`
	PluginName string            `json:"pluginName"`
	SkillName  string            `json:"skillName,omitempty"`
}

// Message 是会话记录中持久化的一条消息。
type Message struct {
	// ID 唯一标识这条消息。
	ID ID `json:"id"`
	// ConversationID 将消息关联到所属会话。
	ConversationID ID `json:"conversationId"`
	// AgentID 标识这条消息所属的平级 Agent。
	AgentID string `json:"agentId"`
	// Role 标识消息的生产者。
	Role Role `json:"role"`
	// Content 保存文本、图片或未来扩展的多模态内容块。
	Content []ContentBlock `json:"content"`
	// PluginMentions 保存用户通过候选菜单显式选择的插件或插件 Skill。
	PluginMentions []PluginMention `json:"pluginMentions,omitempty"`
	// ReasoningContent 保存 reasoning 模型要求回传的推理文本。
	ReasoningContent string `json:"reasoningContent,omitempty"`
	// ProviderMetadata 保存无密钥的供应商回放元数据，例如 Codex 加密 reasoning 项。
	ProviderMetadata map[string]string `json:"providerMetadata,omitempty"`
	// ToolCalls 保存 assistant 在这条消息中请求的工具调用。
	ToolCalls []ToolCall `json:"toolCalls,omitempty"`
	// ToolResult 在消息角色为 RoleTool 时保存工具执行结果。
	ToolResult *ToolResult `json:"toolResult,omitempty"`
	// RunID 将 assistant 或 tool 消息关联到生成它们的 run。
	RunID ID `json:"runId,omitempty"`
	// TurnID 将消息关联到所属的会话轮次。
	TurnID ID `json:"turnId,omitempty"`
	// ContextOnly 表示消息只参与模型上下文，不进入用户可见时间线。
	ContextOnly bool `json:"contextOnly,omitempty"`
	// Notice 在消息属于员工通讯通知时保存结构化展示信息。
	Notice *ConversationNotice `json:"notice,omitempty"`
	// CreatedAt 记录消息创建时间。
	CreatedAt time.Time `json:"createdAt"`
}

// ConversationTurnSourceKind 表示一次会话轮次的触发来源。
type ConversationTurnSourceKind string

const (
	ConversationTurnSourceHuman        ConversationTurnSourceKind = "human"
	ConversationTurnSourceAgent        ConversationTurnSourceKind = "agent"
	ConversationTurnSourceExternal     ConversationTurnSourceKind = "external"
	ConversationTurnSourceSchedule     ConversationTurnSourceKind = "schedule"
	ConversationTurnSourceBoard        ConversationTurnSourceKind = "board"
	ConversationTurnSourceSystemAction ConversationTurnSourceKind = "system_action"
)

// ConversationTurnSource 保存轮次来源，避免把所有模型输入都误认为真人消息。
type ConversationTurnSource struct {
	Kind             ConversationTurnSourceKind `json:"kind"`
	Channel          string                     `json:"channel,omitempty"`
	ChannelName      string                     `json:"channelName,omitempty"`
	SourceMessageID  ID                         `json:"sourceMessageId,omitempty"`
	ParentTurnID     ID                         `json:"parentTurnId,omitempty"`
	SenderAgentID    string                     `json:"senderAgentId,omitempty"`
	SenderName       string                     `json:"senderName,omitempty"`
	SenderAppearance string                     `json:"senderAppearance,omitempty"`
}

// ConversationTurn 是一个触发输入及其完整执行过程。
type ConversationTurn struct {
	ID                 ID                     `json:"id"`
	ConversationID     ID                     `json:"conversationId"`
	AgentID            string                 `json:"agentId"`
	TriggerMessageID   ID                     `json:"triggerMessageId,omitempty"`
	Source             ConversationTurnSource `json:"source"`
	Status             RunStatus              `json:"status"`
	ReasoningEffort    string                 `json:"reasoningEffort,omitempty"`
	ToolPermissionMode string                 `json:"toolPermissionMode,omitempty"`
	Diagnostics        Diagnostics            `json:"diagnostics"`
	TraceOrigin        TraceOrigin            `json:"traceOrigin,omitempty"`
	CreatedAt          time.Time              `json:"createdAt"`
	StartedAt          time.Time              `json:"startedAt,omitempty"`
	FinishedAt         time.Time              `json:"finishedAt,omitempty"`
	Error              string                 `json:"error,omitempty"`
}

// ConversationItemKind 表示可恢复时间线中的持久化项目类型。
type ConversationItemKind string

const (
	ConversationItemMessage ConversationItemKind = "message"
	ConversationItemNotice  ConversationItemKind = "notice"
	ConversationItemEvent   ConversationItemKind = "event"
)

// ConversationNotice 是面向用户展示的员工通讯通知，不包含模型内部指令。
type ConversationNotice struct {
	Channel         string             `json:"channel"`
	SourceMessageID ID                 `json:"sourceMessageId,omitempty"`
	SenderAgentID   string             `json:"senderAgentId,omitempty"`
	SenderName      string             `json:"senderName,omitempty"`
	Title           string             `json:"title"`
	Summary         string             `json:"summary,omitempty"`
	Status          string             `json:"status,omitempty"`
	Attachments     []SocialAttachment `json:"attachments,omitempty"`
}

// ConversationItem 是会话级追加日志中的一项，Sequence 决定唯一恢复顺序。
type ConversationItem struct {
	ID             ID                   `json:"id"`
	Sequence       int64                `json:"sequence"`
	ConversationID ID                   `json:"conversationId"`
	TurnID         ID                   `json:"turnId,omitempty"`
	RunID          ID                   `json:"runId,omitempty"`
	AgentID        string               `json:"agentId,omitempty"`
	Kind           ConversationItemKind `json:"kind"`
	Message        *Message             `json:"message,omitempty"`
	Notice         *ConversationNotice  `json:"notice,omitempty"`
	Event          *Event               `json:"event,omitempty"`
	CreatedAt      time.Time            `json:"createdAt"`
}

// AgentContextCompaction 是某个员工在指定会话中的持久上下文压缩快照。
// 原始消息不会被改写；模型输入会使用 SummaryMessage 加上截止点之后的新消息。
type AgentContextCompaction struct {
	ConversationID         ID        `json:"conversationId"`
	AgentID                string    `json:"agentId"`
	Summary                string    `json:"summary"`
	SummaryMessage         Message   `json:"summaryMessage"`
	ThroughMessageID       ID        `json:"throughMessageId"`
	SummarizedMessageCount int       `json:"summarizedMessageCount"`
	RetainedModelCalls     int       `json:"retainedModelCalls"`
	PreTokens              int       `json:"preTokens"`
	PostTokens             int       `json:"postTokens"`
	ContextWindow          int       `json:"contextWindow"`
	ModelName              string    `json:"modelName"`
	RunID                  ID        `json:"runId"`
	CompactedAt            time.Time `json:"compactedAt"`
}

// AgentInboxMode 表示 inbox 消息被取出后的执行方式。
type AgentInboxMode string

const (
	// AgentInboxModeQueued 表示不影响当前运行，等目标空闲后启动新轮次。
	AgentInboxModeQueued AgentInboxMode = "queued"
	// AgentInboxModeSteer 表示在当前运行的安全点引导；目标空闲时启动新轮次。
	AgentInboxModeSteer AgentInboxMode = "steer"
	// AgentInboxModeSilent 表示不主动唤醒目标，在下一次运行开始时带入上下文。
	AgentInboxModeSilent AgentInboxMode = "silent"
)

// MessageUrgency 表示 send_message 对目标运行时的打断程度。
type MessageUrgency string

const (
	MessageUrgencyQueued MessageUrgency = "queued"
	MessageUrgencySteer  MessageUrgency = "steer"
	MessageUrgencySilent MessageUrgency = "silent"
)

// MessageRecipientKind 标识群消息的运行时通知对象。
type MessageRecipientKind string

const (
	MessageRecipientEmployee  MessageRecipientKind = "employee"
	MessageRecipientHuman     MessageRecipientKind = "human"
	MessageRecipientSecretary MessageRecipientKind = "secretary"
	MessageRecipientAll       MessageRecipientKind = "all"
)

// MessageRecipient 是 send_message 的结构化通知目标。
type MessageRecipient struct {
	Kind        MessageRecipientKind `json:"kind"`
	EmployeeID  ID                   `json:"employee_id,omitempty"`
	UserID      string               `json:"user_id,omitempty"`
	OwnerUserID string               `json:"owner_user_id,omitempty"`
	SecretaryID string               `json:"secretary_id,omitempty"`
}

// AgentInboxSource 标识 inbox 消息来源，便于后续做公司通知、记忆变更和定时任务治理。
type AgentInboxSource string

const (
	// AgentInboxSourceEmployeeMessage 表示员工之间发送的普通消息。
	AgentInboxSourceEmployeeMessage AgentInboxSource = "employee_message"
	// AgentInboxSourceCompanyMessage 表示公司级消息或公告。
	AgentInboxSourceCompanyMessage AgentInboxSource = "company_message"
	// AgentInboxSourceProfileChange 表示员工档案变更产生的记忆注入。
	AgentInboxSourceProfileChange AgentInboxSource = "profile_change"
	// AgentInboxSourceSocialGroupMembers 表示在线好友群成员名册快照。
	AgentInboxSourceSocialGroupMembers AgentInboxSource = "social_group_members"
	// AgentInboxSourceSocialGroupMessage 表示在线好友群消息通知。
	AgentInboxSourceSocialGroupMessage AgentInboxSource = "social_group_message"
	// AgentInboxSourceSchedule 表示定时任务产生的消息。
	AgentInboxSourceSchedule AgentInboxSource = "schedule"
	// AgentInboxSourceHumanSteer 表示董事长在当前运行中追加的方向调整。
	AgentInboxSourceHumanSteer AgentInboxSource = "human_steer"
)

// AgentInboxMessage 是员工运行时启动或安全点 drain 的待注入消息。
type AgentInboxMessage struct {
	// ID 唯一标识这条 inbox 消息。
	ID ID `json:"id"`
	// ConversationID 指向目标员工所在会话。
	ConversationID ID `json:"conversationId"`
	// AgentID 指向会话内目标 Agent 实例。
	AgentID string `json:"agentId"`
	// EmployeeID 指向公司员工工号。
	EmployeeID ID `json:"employeeId,omitempty"`
	// Role 表示注入到上下文时使用的消息角色。
	Role Role `json:"role"`
	// Content 是注入上下文的文本内容。
	Content string `json:"content"`
	// ContentBlocks 保存需要注入图片等多模态内容的消息块；非空时优先于 Content。
	ContentBlocks []ContentBlock `json:"contentBlocks,omitempty"`
	// PluginMentions 保存方向调整中携带的结构化插件引用。
	PluginMentions []PluginMention `json:"pluginMentions,omitempty"`
	// Source 标识消息来源。
	Source AgentInboxSource `json:"source"`
	// Mode 表示消息是否需要触发运行时。
	Mode AgentInboxMode `json:"mode"`
	// ContextOnly 表示消息仅进入当前运行上下文，不生成顶层聊天消息。
	ContextOnly bool `json:"contextOnly,omitempty"`
	// AvailableAt 控制这条消息最早可被 drain 的时间。
	AvailableAt time.Time `json:"availableAt"`
	// CreatedAt 记录消息创建时间。
	CreatedAt time.Time `json:"createdAt"`
	// Metadata 保存来源链路的结构化扩展信息。
	Metadata map[string]any `json:"metadata,omitempty"`
	// ClaimID 标识当前领取批次；为空表示仍在队列中。
	ClaimID ID `json:"claimId,omitempty"`
	// ClaimedAt 记录领取时间，超时后允许重新领取。
	ClaimedAt time.Time `json:"claimedAt,omitempty"`
}

// AgentInboxBatch 是运行时从单个逻辑队列领取的一批消息。
type AgentInboxBatch struct {
	ClaimID ID                  `json:"claimId,omitempty"`
	Mode    AgentInboxMode      `json:"mode"`
	Entries []AgentInboxMessage `json:"entries"`
}

// MailboxScope 标识协作消息的业务来源。
type MailboxScope string

const (
	MailboxScopeEmployee    MailboxScope = "employee"
	MailboxScopeCompany     MailboxScope = "company"
	MailboxScopeGroup       MailboxScope = "group"
	MailboxScopeSocialGroup MailboxScope = "social_group"
)

// MailboxSender 保存发送方的稳定身份和展示名称。
type MailboxSender struct {
	Kind       string `json:"kind"`
	AgentID    string `json:"agentId,omitempty"`
	EmployeeID ID     `json:"employeeId,omitempty"`
	UserID     string `json:"userId,omitempty"`
	Name       string `json:"name,omitempty"`
}

// MailboxMessage 保存协作消息正文。群消息正文只保存一份，通过 receipt 固化每个 Agent 的读取权限。
type MailboxMessage struct {
	ID              ID             `json:"id"`
	SourceMessageID ID             `json:"sourceMessageId,omitempty"`
	ConversationID  ID             `json:"conversationId"`
	GroupID         ID             `json:"groupId,omitempty"`
	Scope           MailboxScope   `json:"scope"`
	Sender          MailboxSender  `json:"sender"`
	Content         []ContentBlock `json:"content"`
	Metadata        map[string]any `json:"metadata,omitempty"`
	CreatedAt       time.Time      `json:"createdAt"`
}

// MailboxReceiptState 表示某个 Agent 对一条 Mailbox 消息的读取状态。
type MailboxReceiptState string

const (
	MailboxReceiptUnread  MailboxReceiptState = "unread"
	MailboxReceiptClaimed MailboxReceiptState = "claimed"
	MailboxReceiptRead    MailboxReceiptState = "read"
)

// MailboxReceipt 既固化读取权限，也支持无参数 read_messages 查询全部未读消息。
type MailboxReceipt struct {
	MessageID      ID                  `json:"messageId"`
	ConversationID ID                  `json:"conversationId"`
	AgentID        string              `json:"agentId"`
	State          MailboxReceiptState `json:"state"`
	ClaimID        ID                  `json:"claimId,omitempty"`
	ClaimedAt      *time.Time          `json:"claimedAt,omitempty"`
	ReadAt         *time.Time          `json:"readAt,omitempty"`
}

// MailboxReadBatch 是 read_messages 领取的一批消息。只有结果持久化后才确认已读。
type MailboxReadBatch struct {
	ClaimID  ID               `json:"claimId,omitempty"`
	Messages []MailboxMessage `json:"messages"`
}

// ToMessage 将 inbox 消息转换为运行时上下文可消费的普通消息。
func (m AgentInboxMessage) ToMessage() Message {
	content := m.ContentBlocks
	if len(content) == 0 {
		content = []ContentBlock{{Type: ContentText, Text: m.Content}}
	}
	return Message{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		AgentID:        m.AgentID,
		Role:           m.Role,
		Content:        content,
		PluginMentions: append([]PluginMention(nil), m.PluginMentions...),
		ContextOnly:    true,
		CreatedAt:      m.CreatedAt,
	}
}

// Conversation 是面向用户的长期会话线程。
type Conversation struct {
	// ID 唯一标识这个会话。
	ID ID `json:"id"`
	// GroupID 是当前会话群聊使用的短群号。
	GroupID string `json:"groupId,omitempty"`
	// TeamID 是公司级唯一团队编号。
	TeamID string `json:"teamId,omitempty"`
	// Kind 表示会话类型；团队工作会话和公司级助理会话使用不同通信边界。
	Kind ConversationKind `json:"kind,omitempty"`
	// Title 是 UI 中展示的会话名称。
	Title string `json:"title"`
	// NameSource 记录团队名称由用户指定还是等待模型自动生成。
	NameSource ConversationNameSource `json:"nameSource,omitempty"`
	// ThreadID 是运行时 checkpoint 使用的可恢复执行标识。
	ThreadID ID `json:"threadId"`
	// Team 保存创建会话时选定团队的快照。
	Team ConversationTeam `json:"team"`
	// Participants 保存当前会话里已经加入讨论的 Agent 实例。
	Participants []ConversationAgent `json:"participants,omitempty"`
	// WorkspacePath 是工具执行所在的项目根目录。
	WorkspacePath string `json:"workspacePath"`
	// WorkspaceRoots 是当前会话额外授权工具访问的项目根目录。
	WorkspaceRoots []string `json:"workspaceRoots,omitempty"`
	// SidebarOrder 是公司通讯左侧项目与团队的手工排序值；未设置时继续按最近活动排序。
	SidebarOrder *int `json:"sidebarOrder,omitempty"`
	// ArchivedAt 记录团队被归档的时间；为空表示团队仍在使用中。
	ArchivedAt *time.Time `json:"archivedAt,omitempty"`
	// ReasoningEffort 保存模型相关的推理强度偏好。
	ReasoningEffort string `json:"reasoningEffort"`
	// CreatedAt 记录会话创建时间。
	CreatedAt time.Time `json:"createdAt"`
	// UpdatedAt 记录最近一次用户可见的会话活动时间。
	UpdatedAt time.Time `json:"updatedAt"`
}

// ConversationNameSource 表示团队名称的生成来源。
type ConversationNameSource string

const (
	// ConversationNameSourceManual 表示名称由用户显式指定，模型不能覆盖。
	ConversationNameSourceManual ConversationNameSource = "manual"
	// ConversationNameSourceAutoPending 表示当前是临时编号，等待模型根据首条用户消息生成名称。
	ConversationNameSourceAutoPending ConversationNameSource = "auto_pending"
	// ConversationNameSourceAutoGenerated 表示名称已经由模型生成，不再重复生成。
	ConversationNameSourceAutoGenerated ConversationNameSource = "auto_generated"
)

// ConversationTeam 是某个会话使用的团队快照。
type ConversationTeam struct {
	// TemplateID 是来源团队模板 ID。
	TemplateID string `json:"teamTemplateId"`
	// Name 是团队显示名称。
	Name string `json:"name"`
	// Description 是团队能力说明。
	Description string `json:"description,omitempty"`
	// CollaborationProtocol 是团队成员共享的协作协议。
	CollaborationProtocol string `json:"collaborationProtocol,omitempty"`
	// LeaderAgentType 是新建会话时自动招聘为团队负责人的岗位类型。
	LeaderAgentType string `json:"leaderAgentType"`
	// AgentTypes 保存该团队允许招聘的岗位类型。
	AgentTypes []TeamAgentConfig `json:"agentTypes,omitempty"`
}

// ConversationAgent 是某个会话团队里的 Agent 实例。
type ConversationAgent struct {
	// ID 是会话内发送消息和运行时选择使用的 Agent 实例 ID。
	ID string `json:"id"`
	// EmployeeID 是该实例绑定的公司员工工号。
	EmployeeID string `json:"employeeId,omitempty"`
	// Type 是该实例来源的全局 Agent 配置 ID。
	Type string `json:"type"`
	// Name 是该实例的显示名称。
	Name string `json:"name"`
	// Title 是该实例在公司中的岗位，来源于岗位配置。
	Title string `json:"title,omitempty"`
	// Role 是该实例绑定员工的权限角色快照。
	Role EmployeeRole `json:"role,omitempty"`
	// Description 是该实例的能力说明。
	Description string `json:"description,omitempty"`
	// Appearance 是该实例在像素办公室里使用的形象。
	Appearance string `json:"appearance,omitempty"`
	// CustomAppearanceImage 是该实例自定义形象图片 data URL；存在时前端优先使用它渲染所有形象。
	CustomAppearanceImage string `json:"customAppearanceImage,omitempty"`
	// Gender 是该实例绑定员工的性别快照。
	Gender EmployeeGender `json:"gender,omitempty"`
	// IsLeader 标记该实例是否是团队 leader，用于管理通道权限判断。
	IsLeader bool `json:"isLeader,omitempty"`
	// JoinedAt 记录该 Agent 加入会话的时间。
	JoinedAt time.Time `json:"joinedAt"`
}

// EmployeeGender 表示员工性别，用于提示词身份和形象分类。
type EmployeeGender string

const (
	// EmployeeGenderMale 表示男性员工。
	EmployeeGenderMale EmployeeGender = "male"
	// EmployeeGenderFemale 表示女性员工。
	EmployeeGenderFemale EmployeeGender = "female"
)

// EmployeeRole 表示员工在公司消息网络里的权限身份。
type EmployeeRole string

const (
	// EmployeeRoleEmployee 表示普通员工，只能联系本团队成员。
	EmployeeRoleEmployee EmployeeRole = "employee"
	// EmployeeRoleTeamLeader 表示团队 leader，可联系本团队、其他 leader 和董事长助理。
	EmployeeRoleTeamLeader EmployeeRole = "team_leader"
	// EmployeeRoleExecutiveAssistant 表示董事长助理，可联系所有团队 leader。
	EmployeeRoleExecutiveAssistant EmployeeRole = "executive_assistant"
	// EmployeeRoleChairman 表示董事长，可联系全公司员工。
	EmployeeRoleChairman EmployeeRole = "chairman"
)

// EmployeeStatus 表示员工档案状态。
type EmployeeStatus string

const (
	// EmployeeStatusActive 表示员工当前可被公司消息路由寻址。
	EmployeeStatusActive EmployeeStatus = "active"
	// EmployeeStatusInactive 表示员工已停用，不能作为新消息目标。
	EmployeeStatusInactive EmployeeStatus = "inactive"
)

// EmployeeRuntimeConfig 是员工入职时冻结的完整运行配置。
// 岗位模板只用于生成这份快照，员工运行时不再回读模板。
type EmployeeRuntimeConfig struct {
	SystemPrompt    string             `json:"systemPrompt"`
	PromptSources   []PromptSource     `json:"promptSources,omitempty"`
	Toolbox         AgentToolboxConfig `json:"toolbox"`
	ModelName       string             `json:"modelName,omitempty"`
	ReasoningEffort string             `json:"reasoningEffort,omitempty"`
}

// RuntimeConfigFromAgentConfig 把岗位模板复制为员工自己的运行配置快照。
func RuntimeConfigFromAgentConfig(config AgentConfig) EmployeeRuntimeConfig {
	promptSources := append([]PromptSource(nil), config.PromptSources...)
	return EmployeeRuntimeConfig{
		SystemPrompt:  config.SystemPrompt,
		PromptSources: promptSources,
		Toolbox: AgentToolboxConfig{
			ToolGroups:         append([]string(nil), config.Toolbox.ToolGroups...),
			Tools:              append([]string(nil), config.Toolbox.Tools...),
			DisabledTools:      append([]string(nil), config.Toolbox.DisabledTools...),
			Skills:             append([]string(nil), config.Toolbox.Skills...),
			DisabledMCPServers: append([]string(nil), config.Toolbox.DisabledMCPServers...),
		},
		ModelName:       config.ModelName,
		ReasoningEffort: config.ReasoningEffort,
	}
}

// AgentConfig 生成本次运行使用的 Agent 配置。
func (config EmployeeRuntimeConfig) AgentConfig(id string, name string, description string) AgentConfig {
	return AgentConfig{
		ID:            id,
		Name:          name,
		Description:   description,
		Enabled:       true,
		SystemPrompt:  config.SystemPrompt,
		PromptSources: append([]PromptSource(nil), config.PromptSources...),
		Toolbox: AgentToolboxConfig{
			ToolGroups:         append([]string(nil), config.Toolbox.ToolGroups...),
			Tools:              append([]string(nil), config.Toolbox.Tools...),
			DisabledTools:      append([]string(nil), config.Toolbox.DisabledTools...),
			Skills:             append([]string(nil), config.Toolbox.Skills...),
			DisabledMCPServers: append([]string(nil), config.Toolbox.DisabledMCPServers...),
		},
		ModelName:       config.ModelName,
		ReasoningEffort: config.ReasoningEffort,
	}
}

// Employee 是公司级员工档案，提供稳定工号、岗位和权限来源。
type Employee struct {
	// ID 是全公司唯一工号。
	ID ID `json:"id"`
	// AgentType 只记录员工入职时使用的岗位模板 ID，不参与运行时解析。
	AgentType string `json:"agentType"`
	// RuntimeConfig 是员工入职时冻结的独立运行配置。
	RuntimeConfig *EmployeeRuntimeConfig `json:"runtimeConfig,omitempty"`
	// ParticipantID 是当前主会话中的 Agent 实例 ID。
	ParticipantID string `json:"participantId,omitempty"`
	// ConversationID 是员工当前所在的主工作会话。
	ConversationID ID `json:"conversationId,omitempty"`
	// WorkspacePath 是员工所属团队的工作区路径。
	WorkspacePath string `json:"workspacePath,omitempty"`
	// TeamID 是员工所属团队 ID。
	TeamID string `json:"teamId,omitempty"`
	// TeamName 是员工所属团队名称。
	TeamName string `json:"teamName,omitempty"`
	// Name 是员工姓名。
	Name string `json:"name"`
	// Title 是员工岗位。
	Title string `json:"title"`
	// Role 是员工在公司消息网络中的权限身份。
	Role EmployeeRole `json:"role"`
	// Status 表示员工是否可被寻址。
	Status EmployeeStatus `json:"status"`
	// Appearance 是员工像素办公室形象。
	Appearance string `json:"appearance,omitempty"`
	// CustomAppearanceImage 是员工自定义形象图片 data URL；存在时前端优先使用它渲染所有形象。
	CustomAppearanceImage string `json:"customAppearanceImage,omitempty"`
	// Gender 是员工性别，会写入运行时系统提示词。
	Gender EmployeeGender `json:"gender,omitempty"`
	// Personality 是员工独立性格描述，会作为单独区块写入运行时系统提示词。
	Personality string `json:"personality,omitempty"`
	// ModelName 是该员工运行时优先使用的模型，空值表示使用岗位或全局默认模型。
	ModelName string `json:"modelName,omitempty"`
	// ToolboxOverride 是该员工运行时能力覆盖；空值表示继承岗位工具箱。
	ToolboxOverride *AgentToolboxConfig `json:"toolboxOverride,omitempty"`
	// Description 是员工能力说明。
	Description string `json:"description,omitempty"`
	// CreatedAt 记录员工档案创建时间。
	CreatedAt time.Time `json:"createdAt"`
	// UpdatedAt 记录员工档案更新时间。
	UpdatedAt time.Time `json:"updatedAt"`
}

// RunStatus 表示一次 agent 执行的生命周期状态。
type RunStatus string

const (
	// RunQueued 表示 run 已创建但尚未开始。
	RunQueued RunStatus = "queued"
	// RunRunning 表示 agent loop 正在执行。
	RunRunning RunStatus = "running"
	// RunWaitingPermission 表示执行因等待用户授权而暂停。
	RunWaitingPermission RunStatus = "waiting_permission"
	// RunCancelling 表示已经收到取消请求。
	RunCancelling RunStatus = "cancelling"
	// RunCompleted 表示 run 已成功完成。
	RunCompleted RunStatus = "completed"
	// RunCancelled 表示 run 因取消而停止。
	RunCancelled RunStatus = "cancelled"
	// RunFailed 表示 run 因错误而停止。
	RunFailed RunStatus = "failed"
)

// Run 表示 agent 在一个会话轮次中的一次执行。
type Run struct {
	// ID 唯一标识这次 run。
	ID ID `json:"id"`
	// ConversationID 将 run 关联到所属会话。
	ConversationID ID `json:"conversationId"`
	// AgentID 标识本次运行的目标 Agent。
	AgentID string `json:"agentId"`
	// TurnID 是本次执行所属的会话轮次。
	TurnID      ID          `json:"turnId"`
	Diagnostics Diagnostics `json:"diagnostics"`
	TraceOrigin TraceOrigin `json:"traceOrigin,omitempty"`
	// Status 是当前生命周期状态。
	Status RunStatus `json:"status"`
	// CreatedAt 记录 run 入队时间。
	CreatedAt time.Time `json:"createdAt"`
	// StartedAt 记录执行开始时间。
	StartedAt time.Time `json:"startedAt,omitempty"`
	// FinishedAt 记录执行进入终态的时间。
	FinishedAt time.Time `json:"finishedAt,omitempty"`
	// Error 在 Status 为 RunFailed 时保存面向用户的失败摘要。
	Error string `json:"error,omitempty"`
}

// PermissionRecordStatus 表示一条工具权限申请的处理状态。
type PermissionRecordStatus string

const (
	// PermissionRecordPending 表示权限申请正在等待用户处理。
	PermissionRecordPending PermissionRecordStatus = "pending"
	// PermissionRecordApproved 表示权限申请已被允许。
	PermissionRecordApproved PermissionRecordStatus = "approved"
	// PermissionRecordRejected 表示权限申请已被拒绝。
	PermissionRecordRejected PermissionRecordStatus = "rejected"
	// PermissionRecordCancelled 表示权限申请因运行结束或服务重启而失效。
	PermissionRecordCancelled PermissionRecordStatus = "cancelled"
)

// PermissionRecordState 是审批中心使用的列表分组。
type PermissionRecordState string

const (
	// PermissionRecordStatePending 只返回待审批记录。
	PermissionRecordStatePending PermissionRecordState = "pending"
	// PermissionRecordStateHandled 返回已经结束的审批记录。
	PermissionRecordStateHandled PermissionRecordState = "handled"
)

// PermissionToolSpec 是审批中心展示工具用途所需的快照。
type PermissionToolSpec struct {
	Name           string         `json:"name"`
	Description    string         `json:"description"`
	Parameters     map[string]any `json:"parameters"`
	PermissionMode string         `json:"permissionMode"`
}

// PermissionResourceKind 标识一次授权申请所针对的资源类型。
type PermissionResourceKind string

const (
	// PermissionResourceTool 表示一个无法进一步拆分的高风险工具动作。
	PermissionResourceTool PermissionResourceKind = "tool"
	// PermissionResourceFilesystem 表示本地文件系统路径。
	PermissionResourceFilesystem PermissionResourceKind = "filesystem"
	// PermissionResourceNetwork 表示网络目标域名。
	PermissionResourceNetwork PermissionResourceKind = "network"
)

// PermissionFilesystemAccess 描述文件系统授权允许的操作。
type PermissionFilesystemAccess string

const (
	// PermissionFilesystemRead 只允许读取目标路径。
	PermissionFilesystemRead PermissionFilesystemAccess = "read"
	// PermissionFilesystemWrite 允许修改目标路径；需要读取时仍应单独申请读取权限。
	PermissionFilesystemWrite PermissionFilesystemAccess = "write"
)

// PermissionResource 是审批界面和执行器共同使用的最小资源授权单元。
type PermissionResource struct {
	Kind      PermissionResourceKind     `json:"kind"`
	Tool      string                     `json:"tool,omitempty"`
	Path      string                     `json:"path,omitempty"`
	Access    PermissionFilesystemAccess `json:"access,omitempty"`
	Recursive bool                       `json:"recursive,omitempty"`
	Domain    string                     `json:"domain,omitempty"`
}

// PermissionGrantScope 描述批准结果的有效期。
type PermissionGrantScope string

const (
	// PermissionGrantOnce 只对触发申请的这一条工具调用生效一次。
	PermissionGrantOnce PermissionGrantScope = "once"
	// PermissionGrantRun 对当前 Run 的后续匹配操作持续生效。
	PermissionGrantRun PermissionGrantScope = "run"
)

// PermissionRequest 是一次工具执行前的授权请求快照。
type PermissionRequest struct {
	ID             ID                   `json:"id"`
	RunID          ID                   `json:"runId"`
	ConversationID ID                   `json:"conversationId,omitempty"`
	AgentID        string               `json:"agentId,omitempty"`
	ToolCall       ToolCall             `json:"toolCall"`
	ToolSpec       PermissionToolSpec   `json:"toolSpec"`
	Resources      []PermissionResource `json:"resources,omitempty"`
	Justification  string               `json:"justification,omitempty"`
	WorkspacePath  string               `json:"workspacePath"`
	CreatedAt      time.Time            `json:"createdAt"`
}

// PermissionDecision 是用户对一次权限申请的决定。
type PermissionDecision struct {
	Allowed bool                 `json:"allowed"`
	Reason  string               `json:"reason,omitempty"`
	Scope   PermissionGrantScope `json:"scope,omitempty"`
}

// PermissionRecord 是审批中心持久化的一条权限申请。
type PermissionRecord struct {
	Request      PermissionRequest      `json:"request"`
	Status       PermissionRecordStatus `json:"status"`
	Reason       string                 `json:"reason,omitempty"`
	GrantedScope PermissionGrantScope   `json:"grantedScope,omitempty"`
	ResolvedAt   time.Time              `json:"resolvedAt,omitempty"`
}

// MessageNoticeScope 表示提醒归属的入口范围。
type MessageNoticeScope string

const (
	// MessageNoticeScopeConversation 表示提醒属于普通会话入口。
	MessageNoticeScopeConversation MessageNoticeScope = "conversation"
	// MessageNoticeScopeCompany 表示提醒属于公司级入口。
	MessageNoticeScopeCompany MessageNoticeScope = "company"
	// MessageNoticeScopeManagement 表示提醒属于管理入口。
	MessageNoticeScopeManagement MessageNoticeScope = "management"
)

// MessageNoticeKind 表示提醒来源。
type MessageNoticeKind string

const (
	// MessageNoticeKindRunCompleted 表示员工完成了一轮运行。
	MessageNoticeKindRunCompleted MessageNoticeKind = "run_completed"
	// MessageNoticeKindRunFailed 表示员工运行失败。
	MessageNoticeKindRunFailed MessageNoticeKind = "run_failed"
	// MessageNoticeKindRunCancelled 表示员工运行被取消。
	MessageNoticeKindRunCancelled MessageNoticeKind = "run_cancelled"
	// MessageNoticeKindDirectMessage 表示员工私聊投递。
	MessageNoticeKindDirectMessage MessageNoticeKind = "direct_message"
	// MessageNoticeKindGroupMessage 表示群聊消息投递。
	MessageNoticeKindGroupMessage MessageNoticeKind = "group_message"
	// MessageNoticeKindCompanyMessage 表示公司通讯消息投递。
	MessageNoticeKindCompanyMessage MessageNoticeKind = "company_message"
	// MessageNoticeKindManagement 表示员工或团队管理有待查看内容。
	MessageNoticeKindManagement MessageNoticeKind = "management"
)

// MessageNoticeStatus 表示提醒读取状态。
type MessageNoticeStatus string

const (
	// MessageNoticeStatusUnread 表示提醒尚未读。
	MessageNoticeStatusUnread MessageNoticeStatus = "unread"
	// MessageNoticeStatusRead 表示提醒已读。
	MessageNoticeStatusRead MessageNoticeStatus = "read"
)

// MessageNoticeTargetType 表示提醒在前端哪个入口上显示。
type MessageNoticeTargetType string

const (
	// MessageNoticeTargetConversation 表示会话列表入口。
	MessageNoticeTargetConversation MessageNoticeTargetType = "conversation"
	// MessageNoticeTargetAgent 表示会话内员工私聊入口。
	MessageNoticeTargetAgent MessageNoticeTargetType = "agent"
	// MessageNoticeTargetGroup 表示会话内群聊入口。
	MessageNoticeTargetGroup MessageNoticeTargetType = "group"
	// MessageNoticeTargetCompanyCommunication 表示公司通讯入口。
	MessageNoticeTargetCompanyCommunication MessageNoticeTargetType = "company_communication"
	// MessageNoticeTargetTeamManagement 表示团队管理入口。
	MessageNoticeTargetTeamManagement MessageNoticeTargetType = "team_management"
)

// MessageNotice 是面向 UI 红点和未读数的持久化提醒。
type MessageNotice struct {
	// ID 唯一标识这条提醒。
	ID ID `json:"id"`
	// Scope 标识提醒属于会话、公司或管理入口。
	Scope MessageNoticeScope `json:"scope"`
	// Kind 标识提醒来源。
	Kind MessageNoticeKind `json:"kind"`
	// Status 标识提醒读取状态。
	Status MessageNoticeStatus `json:"status"`
	// ConversationID 标识提醒关联的会话。
	ConversationID ID `json:"conversationId,omitempty"`
	// RunID 标识提醒关联的运行。
	RunID ID `json:"runId,omitempty"`
	// MessageID 标识提醒关联的消息。
	MessageID ID `json:"messageId,omitempty"`
	// AgentID 标识提醒关联的会话内员工。
	AgentID string `json:"agentId,omitempty"`
	// EmployeeID 标识提醒关联的公司员工工号。
	EmployeeID ID `json:"employeeId,omitempty"`
	// TargetType 标识前端显示红点的入口类型。
	TargetType MessageNoticeTargetType `json:"targetType"`
	// TargetID 标识前端显示红点的入口 ID。
	TargetID string `json:"targetId"`
	// Title 是提醒标题。
	Title string `json:"title"`
	// Summary 是提醒摘要。
	Summary string `json:"summary,omitempty"`
	// CreatedAt 记录提醒创建时间。
	CreatedAt time.Time `json:"createdAt"`
	// ReadAt 记录提醒被标记已读的时间。
	ReadAt time.Time `json:"readAt,omitempty"`
}

// MessageNoticeFilter 描述提醒查询和批量已读范围。
type MessageNoticeFilter struct {
	// Status 为空时不过滤读取状态。
	Status MessageNoticeStatus
	// Scope 为空时不过滤提醒范围。
	Scope MessageNoticeScope
	// ConversationID 为空时不过滤会话。
	ConversationID ID
	// RunID 为空时不过滤运行。
	RunID ID
	// AgentID 为空时不过滤员工实例。
	AgentID string
	// EmployeeID 为空时不过滤公司员工。
	EmployeeID ID
	// TargetType 为空时不过滤入口类型。
	TargetType MessageNoticeTargetType
	// TargetID 为空时不过滤入口 ID。
	TargetID string
	// IDs 非空时只匹配指定提醒。
	IDs []ID
}

// ToolCall 是模型请求执行工具的结构化调用。
type ToolCall struct {
	// ID 在一次 run 内唯一标识这个工具调用。
	ID ID `json:"id"`
	// Name 是注册到工具表中的工具名称。
	Name string `json:"name"`
	// Arguments 保存模型提供的 JSON 参数。
	Arguments map[string]any `json:"arguments,omitempty"`
}

// ToolResult 是工具返回的结构化输出。
type ToolResult struct {
	// ToolCallID 将结果关联到原始工具调用。
	ToolCallID ID `json:"toolCallId"`
	// Name 是注册到工具表中的工具名称。
	Name string `json:"name"`
	// Content 是发送回模型的文本结果。
	Content string `json:"content"`
	// TransientImageURL 保存只供当前 run 继续模型调用使用的临时图片，不持久化。
	TransientImageURL string `json:"-"`
	// TransientContentBlocks 保存只供当前 run 下一次模型调用使用的多模态内容，不持久化。
	TransientContentBlocks []ContentBlock `json:"-"`
	// MailboxReadClaimID 关联等待工具结果成功持久化后确认的 Mailbox 阅读批次。
	MailboxReadClaimID ID `json:"-"`
	// IsError 标记该结果是否为工具级失败。
	IsError bool `json:"isError,omitempty"`
}

// EventType 是 UI 和回放客户端消费的稳定事件名。
type EventType string

const (
	// EventRunStarted 在 run 开始执行时发出。
	EventRunStarted EventType = "run.started"
	// EventAssistantDelta 用于流式 assistant 文本。
	EventAssistantDelta EventType = "assistant.delta"
	// EventAssistantThinking 用于模型推理或思考文本。
	EventAssistantThinking EventType = "assistant.thinking"
	// EventAssistantCompleted 在 assistant 输出持久化后发出。
	EventAssistantCompleted EventType = "assistant.completed"
	// EventToolStarted 在工具开始执行前发出。
	EventToolStarted EventType = "tool.started"
	// EventToolPermissionRequired 在工具需要用户授权时发出。
	EventToolPermissionRequired EventType = "tool.permission_required"
	// EventToolPermissionApproved 表示公司所有者批准了工具调用。
	EventToolPermissionApproved EventType = "tool.permission_approved"
	// EventToolPermissionRejected 表示公司所有者拒绝了工具调用。
	EventToolPermissionRejected EventType = "tool.permission_rejected"
	// EventToolCompleted 在工具成功完成后发出。
	EventToolCompleted EventType = "tool.completed"
	// EventToolImage 在工具产生临时图片预览时发出，只用于实时前端展示，不持久化。
	EventToolImage EventType = "tool.image"
	// EventToolFailed 在工具返回错误或执行失败后发出。
	EventToolFailed EventType = "tool.failed"
	// EventToolCancelled 在活动工具被取消时发出。
	EventToolCancelled EventType = "tool.cancelled"
	// EventFileChanged 在工具修改工作区文件时发出。
	EventFileChanged EventType = "file.changed"
	// EventRunCompleted 在 run 成功完成时发出。
	EventRunCompleted EventType = "run.completed"
	// EventRunFailed 在 run 失败时发出。
	EventRunFailed EventType = "run.failed"
	// EventRunCancelled 在 run 被取消时发出。
	EventRunCancelled EventType = "run.cancelled"
	// EventRuntimeTokenUsage 表示当前上下文 token 使用量。
	EventRuntimeTokenUsage EventType = "runtime.token_usage"
	// EventRuntimeContextInjected 表示一条运行时上下文已经注入当前 Turn。
	EventRuntimeContextInjected EventType = "runtime.context_injected"
	// EventRuntimeAutoCompactStart 表示自动上下文压缩开始。
	EventRuntimeAutoCompactStart EventType = "runtime.auto_compact_start"
	// EventRuntimeAutoCompactDone 表示自动上下文压缩完成。
	EventRuntimeAutoCompactDone EventType = "runtime.auto_compact_done"
	// EventRuntimeAutoCompactFailed 表示自动上下文压缩失败。
	EventRuntimeAutoCompactFailed EventType = "runtime.auto_compact_failed"
	// EventAgentMessageDelivered 表示 MessageGateway 已投递 Agent 间消息通知。
	EventAgentMessageDelivered EventType = "agent.message_delivered"
	// EventMessageAdded 表示一条消息已经进入会话消息序列。
	EventMessageAdded EventType = "message.added"
	// EventConversationUpdated 表示会话的展示信息已经更新。
	EventConversationUpdated EventType = "conversation.updated"
	// EventRunRetrying 表示模型调用失败后准备重试。
	EventRunRetrying EventType = "run.retrying"
	// EventSpeechAudioStart 表示后端开始推送一条 assistant 回复的语音流。
	EventSpeechAudioStart EventType = "speech.audio.start"
	// EventSpeechAudioChunk 表示后端推送一段 base64 PCM 语音数据。
	EventSpeechAudioChunk EventType = "speech.audio.chunk"
	// EventSpeechAudioDone 表示后端已经完成一条回复的语音推送。
	EventSpeechAudioDone EventType = "speech.audio.done"
	// EventSpeechAudioError 表示后端语音推送失败。
	EventSpeechAudioError EventType = "speech.audio.error"
	// EventSelfReviewStarted 表示会话自审开始。
	EventSelfReviewStarted EventType = "self_review.started"
	// EventSelfReviewDelta 表示会话自审文本增量。
	EventSelfReviewDelta EventType = "self_review.delta"
	// EventSelfReviewCompleted 表示会话自审完成并已保存。
	EventSelfReviewCompleted EventType = "self_review.completed"
	// EventContextCompressionStarted 表示员工上下文手动压缩开始。
	EventContextCompressionStarted EventType = "context_compression.started"
	// EventContextCompressionCompleted 表示员工上下文手动压缩完成。
	EventContextCompressionCompleted EventType = "context_compression.completed"
)

// Event 是用于流式输出和回放的追加式运行时信号。
type Event struct {
	// Sequence 是会话追加日志中的内部顺序，仅作为 SSE 重连游标，不进入 JSON 事件正文。
	Sequence int64 `json:"-"`
	// ID 唯一标识这个事件。
	ID ID `json:"id"`
	// Type 表示事件契约名称。
	Type EventType `json:"type"`
	// RunID 将事件关联到所属 run。
	RunID ID `json:"runId"`
	// ConversationID 将事件关联到所属会话事件流。
	ConversationID ID `json:"conversationId"`
	// Payload 承载事件类型相关的数据。
	Payload any `json:"payload,omitempty"`
	// CreatedAt 记录事件发出时间。
	CreatedAt time.Time `json:"createdAt"`
}

// ContextBlockRole 描述上下文块在模型输入中的职责。
type ContextBlockRole string

const (
	// ContextBlockStable 表示稳定上下文，应该尽量保持顺序和内容不变以利于 prompt cache。
	ContextBlockStable ContextBlockRole = "stable"
	// ContextBlockConversation 表示从当前会话消息派生的动态上下文。
	ContextBlockConversation ContextBlockRole = "conversation"
)

// ContextBlock 是一次 run 基础上下文中的可审计组成单元。
type ContextBlock struct {
	// Name 是块的稳定名称。
	Name string `json:"name"`
	// Role 描述块的稳定性和用途。
	Role ContextBlockRole `json:"role"`
	// MessageCount 是该块贡献的消息数量。
	MessageCount int `json:"messageCount"`
}

// RunContextSnapshot 是 run 开始时冻结的基础上下文快照。
type RunContextSnapshot struct {
	// RunID 关联本次上下文快照所属 run。
	RunID ID `json:"runId"`
	// Blocks 记录上下文来源账本，供审计、预算和后续记忆治理使用。
	Blocks []ContextBlock `json:"blocks,omitempty"`
	// Messages 是由 Blocks 组装出的基础模型消息。
	Messages []Message `json:"messages,omitempty"`
	// SourceMessageCount 是组装基础上下文时已消费的原始消息数量。
	SourceMessageCount int `json:"sourceMessageCount,omitempty"`
	// CreatedAt 记录快照生成时间。
	CreatedAt time.Time `json:"createdAt"`
}

// AgentState 是 runtime loop 使用的可变执行快照。
type AgentState struct {
	// Conversation 是当前活动会话的元数据。
	Conversation Conversation `json:"conversation"`
	// AgentConfig 是当前平级 Agent 的真实配置。
	AgentConfig AgentConfig `json:"agentConfig"`
	// Run 是当前活动的执行记录。
	Run Run `json:"run"`
	// TriggerMessageID 是本次运行唯一的触发消息，用于读取仅当前轮次有效的结构化指令。
	TriggerMessageID ID `json:"triggerMessageId,omitempty"`
	// Messages 是模型可见的对话记录。
	Messages []Message `json:"messages"`
	// ThreadContextMessages 是当前内存 Session 只加载一次、与聊天消息分离的线程上下文。
	ThreadContextMessages []Message `json:"threadContextMessages,omitempty"`
	// ThreadContextInitialized 区分“尚未加载”和“已加载但当前没有可用线程上下文”。
	ThreadContextInitialized bool `json:"threadContextInitialized,omitempty"`
	// RunContextSnapshot 是 run 开始时组装并冻结的基础上下文快照。
	RunContextSnapshot RunContextSnapshot `json:"runContextSnapshot,omitempty"`
	// ModelName 是本次 run 启动时固定的模型名称。
	ModelName string `json:"modelName,omitempty"`
	// ContextWindow 是本次 run 使用模型的上下文窗口大小。
	ContextWindow int64 `json:"contextWindow,omitempty"`
	// ReasoningEffort 是本次 run 启动时固定的推理强度。
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
	// Iteration 是当前 LLM 循环次数。
	Iteration int `json:"iteration"`
	// ToolCalls 是本次 run 中累计的工具调用次数。
	ToolCalls int `json:"toolCalls"`
	// ToolPermissionMode 控制本次 run 的工具授权策略。
	ToolPermissionMode string `json:"toolPermissionMode,omitempty"`
}
