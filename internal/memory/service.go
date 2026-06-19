package memory

import (
	"context"
	"time"

	"nocode_go/internal/domain"
)

const (
	DefaultAgentKeepRecentModelCalls      = 10
	DefaultAgentMicroPruneMinSavingsToken = 3000
	DefaultAgentMemoryMaxRetries          = 2
	DefaultAgentLLMSummaryMaxRetries      = 2
	DefaultAgentMaxIterations             = 18
	DefaultAgentMaxToolCalls              = 48
)

// Service 是 Runtime 依赖的记忆能力端口。
type Service interface {
	OrganizeMemory(ctx context.Context, request OrganizeRequest) (OrganizeResult, error)
	RecallMemory(ctx context.Context, request RecallRequest) (RecallResult, error)
	ReviewRecallImpact(ctx context.Context, request ImpactReviewRequest) error
}

// CompactConfig 配置模型调用前的 Memory Agent 整理。
type CompactConfig struct {
	Enabled                    bool
	KeepRecentModelCalls       int
	MicroPruneMinSavingsTokens int
	MemoryAgentMaxRetries      int
	LLMSummaryMaxRetries       int
}

// OrganizeRequest 是一次记忆整理请求。
type OrganizeRequest struct {
	Conversation  domain.Conversation
	AgentConfig   domain.AgentConfig
	Run           domain.Run
	Messages      []domain.Message
	WorkspacePath string
}

// OrganizeResult 是 Memory Agent 整理后的结果。
type OrganizeResult struct {
	CurrentMind string
}

// RecallRequest 是主 Agent 发起的一次只读回忆请求。
type RecallRequest struct {
	Conversation  domain.Conversation
	AgentConfig   domain.AgentConfig
	Query         string
	WorkspacePath string
}

// RecallResult 是 Memory Agent 返回给主 Agent 的回忆结果。
type RecallResult struct {
	Content string
}

// RecallRecord 记录一次 run 内 recall 调用及其返回摘要。
type RecallRecord struct {
	Query     string
	Result    string
	CreatedAt time.Time
}

// ImpactReviewRequest 是 run 结束后的 recall 影响评价请求。
type ImpactReviewRequest struct {
	Conversation  domain.Conversation
	AgentConfig   domain.AgentConfig
	Run           domain.Run
	RecallRecords []RecallRecord
	Messages      []domain.Message
}
