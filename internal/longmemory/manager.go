package longmemory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/extensions"
	"nocode_go/internal/llm"
	"nocode_go/internal/store"
)

// Source 是长期记忆读取 nocode 原始事实所需的最小只读边界。
type Source interface {
	ListConversations(context.Context) ([]domain.Conversation, error)
	ListMessages(context.Context, domain.ID) ([]domain.Message, error)
	ListRunsByConversation(context.Context, domain.ID) ([]domain.Run, error)
	GetConversationTurn(context.Context, domain.ID) (domain.ConversationTurn, error)
	GetSettings(context.Context) (domain.Settings, error)
}

// Manager 协调空闲扫描、两阶段提炼、召回和引用记账。
type Manager struct {
	source    Source
	store     *Store
	workspace *Workspace
	llm       llm.Client
	config    Config
	logger    *slog.Logger
	owner     string
	now       func() time.Time

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// NewManager 在 statePath/memories 下创建独立长期记忆系统。
func NewManager(statePath string, source Source, client llm.Client, config Config, logger *slog.Logger) (*Manager, error) {
	if source == nil {
		return nil, fmt.Errorf("长期记忆缺少原始会话数据源")
	}
	config = normalizeConfig(config)
	root := filepath.Join(statePath, "memories")
	memoryStore, err := OpenStore(filepath.Join(root, "memory.db"))
	if err != nil {
		return nil, err
	}
	workspace, err := NewWorkspace(root)
	if err != nil {
		_ = memoryStore.Close()
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		source: source, store: memoryStore, workspace: workspace, llm: client,
		config: config, logger: logger, owner: string(domain.NewID("memory-worker")),
		now: func() time.Time { return time.Now().UTC() },
	}, nil
}

func normalizeConfig(config Config) Config {
	defaults := DefaultConfig()
	if config.IdleAfter <= 0 {
		config.IdleAfter = defaults.IdleAfter
	}
	if config.ScanInterval <= 0 {
		config.ScanInterval = defaults.ScanInterval
	}
	if config.LeaseDuration <= 0 {
		config.LeaseDuration = defaults.LeaseDuration
	}
	if config.MaxRolloutsPerScan <= 0 {
		config.MaxRolloutsPerScan = defaults.MaxRolloutsPerScan
	}
	if config.MaxRawMemories <= 0 {
		config.MaxRawMemories = defaults.MaxRawMemories
	}
	if config.UnusedRetention <= 0 {
		config.UnusedRetention = defaults.UnusedRetention
	}
	if config.ExtractionTimeout <= 0 {
		config.ExtractionTimeout = defaults.ExtractionTimeout
	}
	if config.ConsolidateTimeout <= 0 {
		config.ConsolidateTimeout = defaults.ConsolidateTimeout
	}
	if strings.TrimSpace(config.ReasoningEffort) == "" {
		config.ReasoningEffort = defaults.ReasoningEffort
	}
	return config
}

// ID 实现 extensions.Contributor。
func (m *Manager) ID() string { return ContributorID }

// Start 启动空闲扫描器；重复调用不会启动多个协程。
func (m *Manager) Start(parent context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	m.cancel = cancel
	m.done = make(chan struct{})
	go func() {
		defer close(m.done)
		m.scanLoop(ctx)
	}()
}

func (m *Manager) scanLoop(ctx context.Context) {
	ticker := time.NewTicker(m.config.ScanInterval)
	defer ticker.Stop()
	for {
		if _, err := m.ScanOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
			m.logger.Warn("长期记忆扫描失败", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Close 停止后台扫描并关闭 memory.db。
func (m *Manager) Close() error {
	m.mu.Lock()
	cancel := m.cancel
	done := m.done
	m.cancel = nil
	m.done = nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	return m.store.Close()
}

// ScanOnce 扫描所有满足 6 小时空闲条件的会话员工流。
func (m *Manager) ScanOnce(ctx context.Context) (int, error) {
	settings, err := m.source.GetSettings(ctx)
	if err != nil {
		return 0, err
	}
	if !settings.Company.LongMemory.Enabled {
		return 0, nil
	}
	now := m.now()
	conversations, err := m.source.ListConversations(ctx)
	if err != nil {
		return 0, err
	}
	sort.SliceStable(conversations, func(i, j int) bool { return conversations[i].UpdatedAt.Before(conversations[j].UpdatedAt) })
	created := 0
	for _, conversation := range conversations {
		if created >= m.config.MaxRolloutsPerScan {
			break
		}
		count, err := m.extractConversation(ctx, settings, conversation, now, m.config.MaxRolloutsPerScan-created)
		if err != nil {
			m.logger.Warn("长期记忆 Phase 1 提炼失败", "conversation_id", conversation.ID, "error", err)
			continue
		}
		created += count
	}
	if created > 0 {
		if err := m.Consolidate(ctx); err != nil {
			return created, err
		}
	}
	return created, nil
}

func (m *Manager) extractConversation(ctx context.Context, settings domain.Settings, conversation domain.Conversation, now time.Time, limit int) (int, error) {
	runs, err := m.source.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		return 0, err
	}
	for _, run := range runs {
		switch run.Status {
		case domain.RunQueued, domain.RunRunning, domain.RunWaitingPermission, domain.RunCancelling:
			return 0, nil
		}
	}
	messages, err := m.source.ListMessages(ctx, conversation.ID)
	if err != nil {
		return 0, err
	}
	byAgent := map[string][]domain.Message{}
	for _, message := range messages {
		if message.ContextOnly || message.Role == domain.RoleSystem || strings.TrimSpace(message.AgentID) == "" {
			continue
		}
		if !settings.Company.LongMemory.EnabledAt.IsZero() && message.CreatedAt.Before(settings.Company.LongMemory.EnabledAt) {
			continue
		}
		byAgent[message.AgentID] = append(byAgent[message.AgentID], message)
	}
	agentIDs := make([]string, 0, len(byAgent))
	for agentID := range byAgent {
		agentIDs = append(agentIDs, agentID)
	}
	sort.Strings(agentIDs)
	created := 0
	for _, agentID := range agentIDs {
		if created >= limit {
			break
		}
		pending, err := m.messagesAfterCursor(ctx, conversation.ID, agentID, byAgent[agentID])
		if err != nil {
			return created, err
		}
		if len(pending) == 0 || pending[len(pending)-1].CreatedAt.Add(m.config.IdleAfter).After(now) {
			continue
		}
		leaseKey := string(conversation.ID) + ":" + agentID
		acquired, err := m.store.AcquireLease(ctx, "phase1", leaseKey, m.owner, now, m.config.LeaseDuration)
		if err != nil || !acquired {
			if err != nil {
				return created, err
			}
			continue
		}
		jobID := string(domain.NewID("memory-job"))
		if err := m.store.StartJob(ctx, jobID, "phase1", leaseKey, now); err != nil {
			_ = m.store.ReleaseLease(context.Background(), "phase1", leaseKey, m.owner)
			return created, err
		}
		rolloutCreated, extractErr := m.extractStream(ctx, settings, conversation, agentID, pending, now)
		jobStatus := "completed"
		if extractErr != nil {
			jobStatus = "failed"
		} else if !rolloutCreated {
			jobStatus = "no_output"
		}
		if finishErr := m.store.FinishJob(context.Background(), jobID, jobStatus, extractErr, m.now()); finishErr != nil {
			m.logger.Warn("长期记忆 Phase 1 任务状态保存失败", "job_id", jobID, "error", finishErr)
		}
		_ = m.store.ReleaseLease(context.Background(), "phase1", leaseKey, m.owner)
		if extractErr != nil {
			return created, extractErr
		}
		if rolloutCreated {
			created++
		}
	}
	return created, nil
}

func (m *Manager) messagesAfterCursor(ctx context.Context, conversationID domain.ID, agentID string, messages []domain.Message) ([]domain.Message, error) {
	cursor, err := m.store.Cursor(ctx, string(conversationID), agentID)
	if errors.Is(err, errNotFound) {
		return append([]domain.Message(nil), messages...), nil
	}
	if err != nil {
		return nil, err
	}
	for index, message := range messages {
		if string(message.ID) == cursor.ThroughMessageID {
			return append([]domain.Message(nil), messages[index+1:]...), nil
		}
	}
	var result []domain.Message
	for _, message := range messages {
		if message.CreatedAt.After(cursor.ThroughCreatedAt) {
			result = append(result, message)
		}
	}
	return result, nil
}

type extractionEvidence struct {
	ID         string `json:"id"`
	Role       string `json:"role"`
	SourceKind string `json:"source_kind"`
	Content    string `json:"content"`
}

func (m *Manager) extractStream(ctx context.Context, settings domain.Settings, conversation domain.Conversation, agentID string, messages []domain.Message, now time.Time) (bool, error) {
	evidence := make([]extractionEvidence, 0, len(messages))
	hasDirectHuman := false
	for _, message := range messages {
		sourceKind := "agent_output"
		if message.Role == domain.RoleUser {
			sourceKind = "unknown_user_input"
			if message.TurnID != "" {
				turn, err := m.source.GetConversationTurn(ctx, message.TurnID)
				if err == nil {
					sourceKind = string(turn.Source.Kind)
					if turn.Source.Kind == domain.ConversationTurnSourceHuman {
						hasDirectHuman = true
					}
				}
			}
		} else if message.Role == domain.RoleTool {
			sourceKind = "tool_output"
		}
		content := messagePlainText(message)
		if len([]rune(content)) > 6000 {
			content = string([]rune(content)[:6000]) + "…"
		}
		if strings.TrimSpace(content) == "" {
			continue
		}
		evidence = append(evidence, extractionEvidence{ID: string(message.ID), Role: string(message.Role), SourceKind: sourceKind, Content: content})
	}
	if len(evidence) == 0 {
		last := messages[len(messages)-1]
		return false, m.store.AdvanceCursor(ctx, Cursor{ConversationID: string(conversation.ID), AgentID: agentID, ThroughMessageID: string(last.ID), ThroughCreatedAt: last.CreatedAt, UpdatedAt: now})
	}
	data, _ := json.Marshal(evidence)
	modelName := m.modelName(settings)
	callCtx, cancel := context.WithTimeout(ctx, m.config.ExtractionTimeout)
	defer cancel()
	text, err := complete(callCtx, m.llm, modelName, m.config.ReasoningEffort, phase1SystemPrompt, fmt.Sprintf("workspace_path: %s\nconversation_id: %s\nagent_id: %s\n\nmessages_json:\n%s", conversation.WorkspacePath, conversation.ID, agentID, data))
	if err != nil {
		return false, err
	}
	var output Phase1Output
	if err := decodeJSONObject(text, &output); err != nil {
		return false, err
	}
	last := messages[len(messages)-1]
	if output.NoMemory || strings.TrimSpace(output.RawMemory) == "" {
		return false, m.store.AdvanceCursor(ctx, Cursor{ConversationID: string(conversation.ID), AgentID: agentID, ThroughMessageID: string(last.ID), ThroughCreatedAt: last.CreatedAt, UpdatedAt: now})
	}
	if strings.TrimSpace(output.RolloutSummary) == "" {
		return false, fmt.Errorf("Phase 1 输出缺少 rollout_summary")
	}
	slug := safeName(output.RolloutSlug)
	if slug == "" {
		slug = "memory-" + now.Format("20060102")
	}
	rollout := Rollout{
		ID: string(domain.NewID("rollout")), ConversationID: string(conversation.ID), AgentID: agentID,
		WorkspacePath: conversation.WorkspacePath, FromMessageID: string(messages[0].ID), ThroughMessageID: string(last.ID),
		RawMemory: strings.TrimSpace(output.RawMemory), RolloutSummary: strings.TrimSpace(output.RolloutSummary),
		RolloutSlug: slug, HasDirectHuman: hasDirectHuman, CreatedAt: now, ThroughMessageTime: last.CreatedAt,
	}
	return true, m.store.SaveRollout(ctx, rollout)
}

const phase1SystemPrompt = `你是 NoCode 长期记忆 Phase 1 提炼器。只处理给定的增量消息批次，不回答用户问题。

提取能够在未来任务中复用的项目决定、约束、失败经验、当前状态和老板偏好候选。遵守：
1. raw_memory 是详细 Markdown 提炼结果，不是聊天复述；保留条件、时间、来源身份和不确定性。
2. rollout_summary 是这一批材料的一段简短中文回顾，不能代替 raw_memory。
3. rollout_slug 是小写英文、数字和连字符组成的简短文件名标识。
4. 只有 role=user 且 source_kind=human 的直接表达才能成为老板偏好；agent、assistant、tool 或引述不能建立老板偏好。
5. 员工和工具内容可以贡献项目事实，但必须保留其证据强度，不得伪装成老板决定。
6. 忽略寒暄、临时状态、密钥、口令、访问令牌和大段工具噪声。
7. 没有可复用记忆时设置 no_memory=true。

只返回 JSON：
{"no_memory":false,"raw_memory":"...","rollout_summary":"...","rollout_slug":"..."}`

func (m *Manager) modelName(settings domain.Settings) string {
	if value := strings.TrimSpace(settings.Model.DefaultModel); value != "" {
		return value
	}
	if value := strings.TrimSpace(settings.Model.Model); value != "" {
		return value
	}
	return strings.TrimSpace(m.config.ModelName)
}

func messagePlainText(message domain.Message) string {
	var lines []string
	for _, block := range message.Content {
		if block.Type == domain.ContentText && strings.TrimSpace(block.Text) != "" {
			lines = append(lines, block.Text)
		}
	}
	if len(lines) == 0 && message.ToolResult != nil {
		lines = append(lines, message.ToolResult.Content)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

var _ Source = (*store.SQLiteStore)(nil)
var _ extensions.Contributor = (*Manager)(nil)
var _ extensions.ServiceContributor = (*Manager)(nil)
