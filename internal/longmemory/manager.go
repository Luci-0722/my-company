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
	"nocode_go/internal/observability"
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
	// Observer 在后台扫描启动前设置，任务只上传结构化元数据。
	Observer      *observability.Service
	source        Source
	store         *Store
	workspace     *Workspace
	llm           llm.Client
	internalAgent extensions.InternalAgentRunner
	config        Config
	logger        *slog.Logger
	owner         string
	now           func() time.Time

	mu                sync.Mutex
	cancel            context.CancelFunc
	ctx               context.Context
	done              chan struct{}
	closing           bool
	jobs              sync.WaitGroup
	scanMu            sync.Mutex
	extractionRunning bool
	extractionError   string
}

// SetInternalAgentRunner 注入 Phase 2 使用的受限 Runtime Agent。
func (m *Manager) SetInternalAgentRunner(runner extensions.InternalAgentRunner) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.internalAgent = runner
}

func (m *Manager) internalAgentRunner() extensions.InternalAgentRunner {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.internalAgent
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
	if config.Phase2LeaseDuration <= 0 {
		config.Phase2LeaseDuration = defaults.Phase2LeaseDuration
	}
	if config.Phase2Heartbeat <= 0 {
		config.Phase2Heartbeat = defaults.Phase2Heartbeat
	}
	if config.Phase2RetryDelay <= 0 {
		config.Phase2RetryDelay = defaults.Phase2RetryDelay
	}
	if config.MaxPhase1AttemptsPerScan <= 0 {
		config.MaxPhase1AttemptsPerScan = defaults.MaxPhase1AttemptsPerScan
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
	if config.Phase1BatchTokens <= 0 {
		config.Phase1BatchTokens = defaults.Phase1BatchTokens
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
	m.ctx = ctx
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
	m.closing = true
	m.cancel = nil
	m.ctx = nil
	m.done = nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	m.jobs.Wait()
	return m.store.Close()
}

// ScanOnce 扫描所有满足 6 小时空闲条件的会话员工流。
func (m *Manager) ScanOnce(ctx context.Context) (int, error) {
	return m.scanOnce(ctx, false)
}

// StartMemoryExtraction 启动一次不受空闲时间和 Phase 2 退避限制的主动整理。
func (m *Manager) StartMemoryExtraction(ctx context.Context) (extensions.MemoryExtractionStart, error) {
	settings, err := m.source.GetSettings(ctx)
	if err != nil {
		return extensions.MemoryExtractionStart{}, err
	}
	if !settings.Company.LongMemory.Enabled {
		return extensions.MemoryExtractionStart{}, fmt.Errorf("请先开启长期记忆服务")
	}
	m.mu.Lock()
	if m.extractionRunning {
		m.mu.Unlock()
		return extensions.MemoryExtractionStart{Running: true}, nil
	}
	if m.closing || m.ctx == nil {
		m.mu.Unlock()
		return extensions.MemoryExtractionStart{}, fmt.Errorf("长期记忆服务尚未启动")
	}
	taskCtx := m.ctx
	m.extractionRunning = true
	m.extractionError = ""
	m.jobs.Add(1)
	m.mu.Unlock()
	go func() {
		defer m.jobs.Done()
		_, scanErr := m.scanOnce(taskCtx, true)
		if scanErr != nil && !errors.Is(scanErr, context.Canceled) {
			m.logger.Warn("主动整理长期记忆失败", "error", scanErr)
		}
		m.mu.Lock()
		m.extractionRunning = false
		if scanErr != nil && !errors.Is(scanErr, context.Canceled) {
			m.extractionError = scanErr.Error()
		}
		m.mu.Unlock()
	}()
	return extensions.MemoryExtractionStart{Started: true, Running: true}, nil
}

func (m *Manager) scanOnce(ctx context.Context, force bool) (int, error) {
	m.scanMu.Lock()
	defer m.scanMu.Unlock()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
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
	created, attempted := 0, 0
	phase1Failures := 0
	var firstPhase1Error error
	for _, conversation := range conversations {
		if attempted >= m.config.MaxPhase1AttemptsPerScan {
			break
		}
		createdCount, attemptedCount, err := m.extractConversationWithOptions(ctx, settings, conversation, now, m.config.MaxPhase1AttemptsPerScan-attempted, force)
		attempted += attemptedCount
		if err != nil {
			m.logger.Warn("长期记忆 Phase 1 提炼失败", "conversation_id", conversation.ID, "error", err)
			phase1Failures++
			if firstPhase1Error == nil {
				firstPhase1Error = err
			}
			continue
		}
		created += createdCount
	}
	if err := m.consolidate(ctx, force); err != nil {
		return created, err
	}
	if force && phase1Failures > 0 {
		return created, fmt.Errorf("%d 个会话提炼失败，首个原因: %w", phase1Failures, firstPhase1Error)
	}
	return created, nil
}

func (m *Manager) extractConversation(ctx context.Context, settings domain.Settings, conversation domain.Conversation, now time.Time, limit int) (int, int, error) {
	return m.extractConversationWithOptions(ctx, settings, conversation, now, limit, false)
}

func (m *Manager) extractConversationWithOptions(ctx context.Context, settings domain.Settings, conversation domain.Conversation, now time.Time, limit int, ignoreIdle bool) (int, int, error) {
	runs, err := m.source.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		return 0, 0, err
	}
	for _, run := range runs {
		switch run.Status {
		case domain.RunQueued, domain.RunRunning, domain.RunWaitingPermission, domain.RunCancelling:
			return 0, 0, nil
		}
	}
	messages, err := m.source.ListMessages(ctx, conversation.ID)
	if err != nil {
		return 0, 0, err
	}
	byAgent := map[string][]domain.Message{}
	for _, message := range messages {
		if message.ContextOnly || message.Role == domain.RoleSystem || strings.TrimSpace(message.AgentID) == "" {
			continue
		}
		byAgent[message.AgentID] = append(byAgent[message.AgentID], message)
	}
	agentIDs := make([]string, 0, len(byAgent))
	for agentID := range byAgent {
		agentIDs = append(agentIDs, agentID)
	}
	sort.Strings(agentIDs)
	created, attempted := 0, 0
	for _, agentID := range agentIDs {
		if attempted >= limit {
			break
		}
		pending, err := m.messagesAfterCursor(ctx, conversation.ID, agentID, byAgent[agentID])
		if err != nil {
			return created, attempted, err
		}
		if len(pending) == 0 || (!ignoreIdle && pending[len(pending)-1].CreatedAt.Add(m.config.IdleAfter).After(now)) {
			continue
		}
		leaseKey := string(conversation.ID) + ":" + agentID
		acquired, err := m.store.AcquireLease(ctx, "phase1", leaseKey, m.owner, now, m.config.LeaseDuration)
		if err != nil || !acquired {
			if err != nil {
				return created, attempted, err
			}
			continue
		}
		jobID := string(domain.NewID("memory-job"))
		if err := m.store.StartJob(ctx, jobID, "phase1", leaseKey, now); err != nil {
			_ = m.store.ReleaseLease(context.Background(), "phase1", leaseKey, m.owner)
			return created, attempted, err
		}
		attempted++
		jobCtx := observability.WithCapture(observability.WithPurpose(ctx, "memory_extraction"), "summary")
		jobCtx, jobSpan := m.Observer.Start(jobCtx, "memory.extract", observability.Meta{Kind: "memory", Purpose: "memory_extraction", Root: true, ConversationID: string(conversation.ID), AgentID: agentID, JobID: jobID, Capture: "summary"})
		rolloutCreated, extractErr := m.extractStream(jobCtx, settings, conversation, agentID, pending, now)
		jobSpan.End(memoryObservedOutcome(extractErr))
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
			return created, attempted, extractErr
		}
		if rolloutCreated {
			created++
		}
	}
	return created, attempted, nil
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
	previous, previousErr := m.store.RolloutForStream(ctx, string(conversation.ID), agentID)
	if previousErr != nil && !errors.Is(previousErr, errNotFound) {
		return false, previousErr
	}
	hasPrevious := previousErr == nil
	previousData := "null"
	if hasPrevious {
		encoded, _ := json.Marshal(map[string]any{
			"rollout_id": previous.ID, "source_revision": previous.SourceRevision,
			"raw_memory": previous.RawMemory, "rollout_summary": previous.RolloutSummary,
			"rollout_slug":             previous.RolloutSlug,
			"direct_human_message_ids": previous.DirectHumanMessageIDs,
		})
		previousData = string(encoded)
	}
	// 冻结本批截止点。单批只取能放入模型输入预算的连续消息前缀，
	// 后续消息仍留在原始会话中，并由下一次扫描从本批游标后继续提炼。
	messages = freezePhase1Batch(messages, previousData, m.config.Phase1BatchTokens)
	evidence := make([]extractionEvidence, 0, len(messages))
	currentDirectHumanIDs := map[string]bool{}
	for _, message := range messages {
		sourceKind := "agent_output"
		if message.Role == domain.RoleUser {
			sourceKind = "unknown_user_input"
			if message.TurnID != "" {
				turn, err := m.source.GetConversationTurn(ctx, message.TurnID)
				if err == nil {
					sourceKind = string(turn.Source.Kind)
					if turn.Source.Kind == domain.ConversationTurnSourceHuman {
						currentDirectHumanIDs[string(message.ID)] = true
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
	allowedDirectHumanIDs := map[string]bool{}
	if hasPrevious {
		for _, id := range previous.DirectHumanMessageIDs {
			allowedDirectHumanIDs[id] = true
		}
	}
	for id := range currentDirectHumanIDs {
		allowedDirectHumanIDs[id] = true
	}
	data, _ := json.Marshal(evidence)
	modelName := m.extractModelName(settings)
	callCtx, cancel := context.WithTimeout(ctx, m.config.ExtractionTimeout)
	defer cancel()
	text, err := complete(callCtx, m.llm, modelName, m.config.ReasoningEffort, phase1SystemPrompt, fmt.Sprintf("workspace_path: %s\nconversation_id: %s\nagent_id: %s\n\nprevious_stage1_output:\n%s\n\nnew_messages_json:\n%s", conversation.WorkspacePath, conversation.ID, agentID, previousData, data))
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
		if hasPrevious {
			slug = previous.RolloutSlug
		} else {
			slug = "memory-" + now.Format("20060102")
		}
	}
	directHumanIDs := uniqueStrings(output.DirectHumanMessageIDs)
	for _, id := range directHumanIDs {
		if !allowedDirectHumanIDs[id] {
			return false, fmt.Errorf("Phase 1 引用了非真人或未知消息 %q", id)
		}
	}
	rolloutID := string(domain.NewID("rollout"))
	fromMessageID := string(messages[0].ID)
	createdAt := now
	expectedRevision := int64(0)
	if hasPrevious {
		rolloutID = previous.ID
		fromMessageID = previous.FromMessageID
		createdAt = previous.CreatedAt
		expectedRevision = previous.SourceRevision
	}
	rollout := Rollout{
		ID: rolloutID, ConversationID: string(conversation.ID), AgentID: agentID,
		WorkspacePath: conversation.WorkspacePath, FromMessageID: fromMessageID, ThroughMessageID: string(last.ID),
		RawMemory: strings.TrimSpace(output.RawMemory), RolloutSummary: strings.TrimSpace(output.RolloutSummary),
		RolloutSlug: slug, HasDirectHuman: len(directHumanIDs) > 0,
		DirectHumanMessageIDs: directHumanIDs, CreatedAt: createdAt, SourceUpdatedAt: now,
		ThroughMessageTime: last.CreatedAt,
	}
	saved, err := m.store.SaveRollout(ctx, rollout, expectedRevision)
	if err != nil {
		return false, err
	}
	if !saved {
		return false, fmt.Errorf("Phase 1 输出版本冲突，将在下次扫描重试")
	}
	return true, nil
}

func freezePhase1Batch(messages []domain.Message, previousData string, tokenBudget int) []domain.Message {
	if len(messages) <= 1 || tokenBudget <= 0 {
		return messages
	}
	// 与 Runtime 当前 ledger 使用同一保守换算：约四个字符一个 token。
	usedRunes := len([]rune(phase1SystemPrompt)) + len([]rune(previousData)) + 2_000
	limitRunes := tokenBudget * 4
	end := 0
	for index, message := range messages {
		contentRunes := len([]rune(messagePlainText(message)))
		if contentRunes > 6_000 {
			contentRunes = 6_000
		}
		// JSON 字段、message ID、角色和来源类型预留固定开销。
		nextRunes := usedRunes + contentRunes + 256
		if index > 0 && nextRunes > limitRunes {
			break
		}
		usedRunes = nextRunes
		end = index + 1
	}
	if end == 0 {
		end = 1
	}
	return messages[:end]
}

const phase1SystemPrompt = `你是 NoCode 长期记忆 Phase 1 提炼器。输入包含上一版完整提炼结果和一批新增消息，不回答用户问题。

请返回合并后的完整最新版，而不是增量补丁。遵守：
1. 保留上一版仍有效的项目决定、约束、失败经验、当前状态和老板偏好候选；新增证据用于补充，最新明确纠正覆盖旧结论。
2. raw_memory 是详细 Markdown 提炼结果，不是聊天复述；保留条件、时间、来源身份和不确定性。
3. rollout_summary 是整个当前 rollout 的简短中文回顾，不能只总结新增消息，也不能代替 raw_memory。
4. rollout_slug 是小写英文、数字和连字符组成的简短稳定标识；主题未改变时沿用旧 slug。
5. 只有 role=user 且 source_kind=human 的直接表达才能成为老板偏好；把支撑当前老板偏好的 message ID 完整列入 direct_human_message_ids。
6. agent、assistant、tool 或引述不能建立老板偏好。员工和工具内容可以贡献项目事实，但必须保留证据强度。
7. 忽略寒暄、临时状态、密钥、口令、访问令牌和大段工具噪声。
8. 只有新增消息没有带来任何可复用变化时设置 no_memory=true；此时宿主保留上一版不变。

只返回 JSON：
{"no_memory":false,"raw_memory":"...","rollout_summary":"...","rollout_slug":"...","direct_human_message_ids":["msg-..."]}`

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
