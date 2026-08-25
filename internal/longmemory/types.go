// Package longmemory 实现 Codex 风格的两阶段长期记忆。
package longmemory

import "time"

const (
	// ContributorID 是长期记忆在内部 Extension API 中的稳定标识。
	ContributorID = "longmemory"
	// MemorySearchToolName 是长期记忆检索工具名。
	MemorySearchToolName = "memory_search"
	// MemoryReadToolName 是长期记忆详情读取工具名。
	MemoryReadToolName = "memory_read"
)

// Scope 描述整理后记忆的适用范围。
type Scope string

const (
	// ScopeProject 只允许在相同工作区中召回。
	ScopeProject Scope = "project"
	// ScopeBossPreference 是跨项目生效的老板偏好。
	ScopeBossPreference Scope = "boss_preference"
)

// Config 保存长期记忆流水线参数。
type Config struct {
	IdleAfter          time.Duration
	ScanInterval       time.Duration
	LeaseDuration      time.Duration
	MaxRolloutsPerScan int
	MaxRawMemories     int
	UnusedRetention    time.Duration
	ExtractionTimeout  time.Duration
	ConsolidateTimeout time.Duration
	ModelName          string
	ReasoningEffort    string
}

// DefaultConfig 返回第一版长期记忆默认值。
func DefaultConfig() Config {
	return Config{
		IdleAfter:          6 * time.Hour,
		ScanInterval:       5 * time.Minute,
		LeaseDuration:      20 * time.Minute,
		MaxRolloutsPerScan: 2,
		MaxRawMemories:     256,
		UnusedRetention:    30 * 24 * time.Hour,
		ExtractionTimeout:  3 * time.Minute,
		ConsolidateTimeout: 5 * time.Minute,
		ReasoningEffort:    "low",
	}
}

// Cursor 记录一个会话员工流已经完成 Phase 1 的截止点。
type Cursor struct {
	ConversationID   string    `json:"conversation_id"`
	AgentID          string    `json:"agent_id"`
	ThroughMessageID string    `json:"through_message_id"`
	ThroughCreatedAt time.Time `json:"through_created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Rollout 是一次 Phase 1 增量提炼结果。
type Rollout struct {
	ID                    string    `json:"id"`
	ConversationID        string    `json:"conversation_id"`
	AgentID               string    `json:"agent_id"`
	WorkspacePath         string    `json:"workspace_path"`
	FromMessageID         string    `json:"from_message_id"`
	ThroughMessageID      string    `json:"through_message_id"`
	RawMemory             string    `json:"raw_memory"`
	RolloutSummary        string    `json:"rollout_summary"`
	RolloutSlug           string    `json:"rollout_slug"`
	HasDirectHuman        bool      `json:"has_direct_human"`
	DirectHumanMessageIDs []string  `json:"direct_human_message_ids,omitempty"`
	SourceRevision        int64     `json:"source_revision"`
	UsageCount            int64     `json:"usage_count"`
	LastUsedAt            time.Time `json:"last_used_at,omitempty"`
	CreatedAt             time.Time `json:"created_at"`
	SourceUpdatedAt       time.Time `json:"source_updated_at"`
	SourceDeletedAt       time.Time `json:"source_deleted_at,omitempty"`
	ThroughMessageTime    time.Time `json:"through_message_time"`
}

// MemoryItem 是 Phase 2 整理后的当前有效语义记忆。
type MemoryItem struct {
	ID                    string    `json:"id"`
	Scope                 Scope     `json:"scope"`
	WorkspacePath         string    `json:"workspace_path"`
	Content               string    `json:"content"`
	SourceRolloutIDs      []string  `json:"source_rollout_ids"`
	SupersededRolloutIDs  []string  `json:"superseded_rollout_ids,omitempty"`
	DirectHumanMessageIDs []string  `json:"direct_human_message_ids,omitempty"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// Phase1Output 是提炼模型的结构化输出。
type Phase1Output struct {
	NoMemory              bool     `json:"no_memory"`
	RawMemory             string   `json:"raw_memory"`
	RolloutSummary        string   `json:"rollout_summary"`
	RolloutSlug           string   `json:"rollout_slug"`
	DirectHumanMessageIDs []string `json:"direct_human_message_ids,omitempty"`
}

// Phase2Output 是整理 Agent 的结构化输出。
type Phase2Output struct {
	Items         []Phase2Item `json:"items"`
	MemorySummary string       `json:"memory_summary"`
}

// Phase2Item 描述整理 Agent 返回的一条有效记忆及其证据关系。
type Phase2Item struct {
	ID                    string   `json:"id"`
	Scope                 Scope    `json:"scope"`
	WorkspacePath         string   `json:"workspace_path"`
	Content               string   `json:"content"`
	SourceRolloutIDs      []string `json:"source_rollout_ids"`
	SupersededRolloutIDs  []string `json:"superseded_rollout_ids,omitempty"`
	DirectHumanMessageIDs []string `json:"direct_human_message_ids,omitempty"`
}

// SearchResult 是工具返回的长期记忆匹配项。
type SearchResult struct {
	Item  MemoryItem
	Score int
}
