package longmemory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nocode_go/internal/extensions"

	_ "modernc.org/sqlite"
)

var errNotFound = errors.New("长期记忆记录不存在")

// Store 使用独立 memory.db 保存提炼流水线和证据关系。
type Store struct {
	db *sql.DB
}

// OpenStore 打开并初始化长期记忆数据库。
func OpenStore(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("memory.db 路径不能为空")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db}
	if err := store.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

// Close 关闭 memory.db。
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) init() error {
	statements := []string{
		`PRAGMA journal_mode = WAL`,
		`PRAGMA synchronous = NORMAL`,
		`CREATE TABLE IF NOT EXISTS extraction_cursors (
			conversation_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			through_message_id TEXT NOT NULL,
			through_created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (conversation_id, agent_id)
		)`,
		`CREATE TABLE IF NOT EXISTS stage1_outputs (
			rollout_id TEXT PRIMARY KEY,
			conversation_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			workspace_path TEXT NOT NULL,
			source_revision INTEGER NOT NULL,
			from_message_id TEXT NOT NULL,
			through_message_id TEXT NOT NULL,
			through_message_time TEXT NOT NULL,
			raw_memory TEXT NOT NULL,
			rollout_summary TEXT NOT NULL,
			rollout_slug TEXT NOT NULL,
			has_direct_human INTEGER NOT NULL,
			direct_human_message_ids TEXT NOT NULL,
			usage_count INTEGER NOT NULL DEFAULT 0,
			last_used_at TEXT NOT NULL,
			created_at TEXT NOT NULL,
			source_updated_at TEXT NOT NULL,
			source_conversation_deleted_at TEXT NOT NULL,
			forgotten_at TEXT NOT NULL,
			UNIQUE (conversation_id, agent_id)
		)`,
		`CREATE TABLE IF NOT EXISTS phase2_selection (
			rollout_id TEXT PRIMARY KEY,
			source_revision INTEGER NOT NULL,
			selected_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS rollout_usage_events (
			rollout_id TEXT NOT NULL,
			run_id TEXT NOT NULL,
			used_at TEXT NOT NULL,
			PRIMARY KEY (rollout_id, run_id)
		)`,
		`CREATE TABLE IF NOT EXISTS leases (
			kind TEXT NOT NULL,
			lease_key TEXT NOT NULL,
			owner TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			PRIMARY KEY (kind, lease_key)
		)`,
		`CREATE TABLE IF NOT EXISTS jobs (
			id TEXT PRIMARY KEY,
			phase TEXT NOT NULL,
			job_key TEXT NOT NULL,
			status TEXT NOT NULL,
			error TEXT NOT NULL,
			started_at TEXT NOT NULL,
			finished_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS phase2_state (
			state_key TEXT PRIMARY KEY,
			base_generation TEXT NOT NULL,
			candidate_fingerprint TEXT NOT NULL,
			attempt_count INTEGER NOT NULL,
			status TEXT NOT NULL,
			last_error TEXT NOT NULL,
			retry_after TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS phase2_agent_sessions (
			id TEXT PRIMARY KEY,
			model TEXT NOT NULL,
			status TEXT NOT NULL,
			iterations INTEGER NOT NULL DEFAULT 0,
			tool_calls INTEGER NOT NULL DEFAULT 0,
			compactions INTEGER NOT NULL DEFAULT 0,
			error TEXT NOT NULL,
			started_at TEXT NOT NULL,
			finished_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS phase2_agent_events (
			session_id TEXT NOT NULL,
			sequence INTEGER NOT NULL,
			event_type TEXT NOT NULL,
			iteration INTEGER NOT NULL DEFAULT 0,
			text TEXT NOT NULL,
			tool_call_id TEXT NOT NULL,
			tool_name TEXT NOT NULL,
			arguments_json TEXT NOT NULL,
			is_error INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			PRIMARY KEY (session_id, sequence)
		)`,
		`CREATE TABLE IF NOT EXISTS metadata (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_stage1_scope ON stage1_outputs(workspace_path, source_updated_at, rollout_id)`,
		`CREATE INDEX IF NOT EXISTS idx_stage1_usage ON stage1_outputs(usage_count, last_used_at, source_updated_at, rollout_id)`,
		`CREATE INDEX IF NOT EXISTS idx_memory_jobs_phase_started ON jobs(phase, started_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_phase2_agent_sessions_started ON phase2_agent_sessions(started_at, id)`,
	}
	for _, statement := range statements {
		if _, err := s.db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

// StartPhase2AgentSession 创建整理 Agent 会话，并结束未正常收尾的旧会话。
func (s *Store) StartPhase2AgentSession(ctx context.Context, id, model string, startedAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		UPDATE phase2_agent_sessions
		SET status = 'failed', error = '服务重启或新任务开始前未正常结束', finished_at = ?
		WHERE status = 'running'
	`, formatTime(startedAt)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO phase2_agent_sessions
			(id, model, status, iterations, tool_calls, compactions, error, started_at, finished_at)
		VALUES (?, ?, 'running', 0, 0, 0, '', ?, '')
	`, id, strings.TrimSpace(model), formatTime(startedAt)); err != nil {
		return err
	}
	return tx.Commit()
}

// AppendPhase2AgentEvent 持久化一条整理 Agent 事件；每个会话只保留最近 800 条。
func (s *Store) AppendPhase2AgentEvent(ctx context.Context, sessionID string, event extensions.InternalAgentEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var sequence int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sequence), 0) + 1 FROM phase2_agent_events WHERE session_id = ?`, sessionID).Scan(&sequence); err != nil {
		return err
	}
	arguments, _ := json.Marshal(event.Arguments)
	text := truncateAgentEventText(event.Text, 12_000)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO phase2_agent_events
			(session_id, sequence, event_type, iteration, text, tool_call_id, tool_name, arguments_json, is_error, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, sessionID, sequence, event.Type, event.Iteration, text, event.ToolCallID, event.ToolName,
		string(arguments), event.IsError, formatTime(event.CreatedAt)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM phase2_agent_events WHERE session_id = ? AND sequence <= ?
	`, sessionID, sequence-800); err != nil {
		return err
	}
	return tx.Commit()
}

// FinishPhase2AgentSession 保存整理 Agent 的终态和资源规模。
func (s *Store) FinishPhase2AgentSession(ctx context.Context, id, status string, result extensions.InternalAgentResult, cause error, finishedAt time.Time) error {
	errorText := ""
	if cause != nil {
		errorText = cause.Error()
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE phase2_agent_sessions
		SET status = ?, iterations = ?, tool_calls = ?, compactions = ?, error = ?, finished_at = ?
		WHERE id = ?
	`, status, result.Iterations, result.ToolCalls, result.Compactions, errorText, formatTime(finishedAt), id)
	return err
}

// LatestPhase2AgentSession 返回最近一次整理 Agent 会话及其保留事件。
func (s *Store) LatestPhase2AgentSession(ctx context.Context) (extensions.MemoryAgentSession, error) {
	var session extensions.MemoryAgentSession
	var startedAt, finishedAt string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, model, status, iterations, tool_calls, compactions, error, started_at, finished_at
		FROM phase2_agent_sessions ORDER BY started_at DESC, id DESC LIMIT 1
	`).Scan(&session.ID, &session.Model, &session.Status, &session.Iterations, &session.ToolCalls,
		&session.Compactions, &session.Error, &startedAt, &finishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return extensions.MemoryAgentSession{}, errNotFound
	}
	if err != nil {
		return extensions.MemoryAgentSession{}, err
	}
	if session.StartedAt, err = parseTime(startedAt); err != nil {
		return extensions.MemoryAgentSession{}, err
	}
	if session.FinishedAt, err = parseOptionalTime(finishedAt); err != nil {
		return extensions.MemoryAgentSession{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT sequence, event_type, iteration, text, tool_call_id, tool_name, arguments_json, is_error, created_at
		FROM phase2_agent_events WHERE session_id = ? ORDER BY sequence
	`, session.ID)
	if err != nil {
		return extensions.MemoryAgentSession{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var event extensions.MemoryAgentSessionEvent
		var arguments, createdAt string
		if err := rows.Scan(&event.Sequence, &event.Type, &event.Iteration, &event.Text, &event.ToolCallID,
			&event.ToolName, &arguments, &event.IsError, &createdAt); err != nil {
			return extensions.MemoryAgentSession{}, err
		}
		if strings.TrimSpace(arguments) != "" && arguments != "null" {
			_ = json.Unmarshal([]byte(arguments), &event.Arguments)
		}
		if event.CreatedAt, err = parseTime(createdAt); err != nil {
			return extensions.MemoryAgentSession{}, err
		}
		session.Events = append(session.Events, event)
	}
	return session, rows.Err()
}

func truncateAgentEventText(value string, limit int) string {
	runes := []rune(value)
	if limit <= 0 || len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "\n…（内容过长，已截断）"
}

// StartJob 记录一次 Phase 1 或 Phase 2 尝试。
func (s *Store) StartJob(ctx context.Context, id, phase, key string, startedAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO jobs (id, phase, job_key, status, error, started_at, finished_at)
		VALUES (?, ?, ?, 'running', '', ?, '')
	`, id, phase, key, formatTime(startedAt))
	return err
}

// FinishJob 记录流水线任务终态。status 使用 completed、no_output 或 failed。
func (s *Store) FinishJob(ctx context.Context, id, status string, cause error, finishedAt time.Time) error {
	errorText := ""
	if cause != nil {
		errorText = cause.Error()
	}
	_, err := s.db.ExecContext(ctx, `UPDATE jobs SET status = ?, error = ?, finished_at = ? WHERE id = ?`, status, errorText, formatTime(finishedAt), id)
	return err
}

// Phase2RetryReady 判断失败退避是否已经结束。
func (s *Store) Phase2RetryReady(ctx context.Context, now time.Time) (bool, error) {
	var retryAfter string
	err := s.db.QueryRowContext(ctx, `SELECT retry_after FROM phase2_state WHERE state_key = 'global'`).Scan(&retryAfter)
	if errors.Is(err, sql.ErrNoRows) || strings.TrimSpace(retryAfter) == "" {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	value, err := parseTime(retryAfter)
	return !now.Before(value), err
}

// RecordPhase2Attempt 保存可恢复 staging 对应的本次尝试。
func (s *Store) RecordPhase2Attempt(ctx context.Context, baseGeneration, fingerprint string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO phase2_state
			(state_key, base_generation, candidate_fingerprint, attempt_count, status, last_error, retry_after, updated_at)
		VALUES ('global', ?, ?, 1, 'running', '', '', ?)
		ON CONFLICT(state_key) DO UPDATE SET
			base_generation = excluded.base_generation,
			candidate_fingerprint = excluded.candidate_fingerprint,
			attempt_count = phase2_state.attempt_count + 1,
			status = 'running', last_error = '', retry_after = '', updated_at = excluded.updated_at
	`, baseGeneration, fingerprint, formatTime(now))
	return err
}

// RecordPhase2Failure 标记失败并设置下一次允许重试的时间。
func (s *Store) RecordPhase2Failure(ctx context.Context, cause error, now time.Time, delay time.Duration) error {
	errorText := ""
	if cause != nil {
		errorText = cause.Error()
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE phase2_state SET status = 'failed', last_error = ?, retry_after = ?, updated_at = ?
		WHERE state_key = 'global'
	`, errorText, formatTime(now.Add(delay)), formatTime(now))
	return err
}

// RecordPhase2Success 保存成功状态并清除退避。
func (s *Store) RecordPhase2Success(ctx context.Context, generation string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO phase2_state
			(state_key, base_generation, candidate_fingerprint, attempt_count, status, last_error, retry_after, updated_at)
		VALUES ('global', ?, '', 0, 'completed', '', '', ?)
		ON CONFLICT(state_key) DO UPDATE SET
			base_generation = excluded.base_generation, candidate_fingerprint = '', attempt_count = 0,
			status = 'completed', last_error = '', retry_after = '', updated_at = excluded.updated_at
	`, generation, formatTime(now))
	return err
}

// RenewLease 只为当前 owner 续租，避免失去所有权后重新抢占。
func (s *Store) RenewLease(ctx context.Context, kind, key, owner string, now time.Time, duration time.Duration) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE leases SET expires_at = ? WHERE kind = ? AND lease_key = ? AND owner = ?`, formatTime(now.Add(duration)), kind, key, owner)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

// Cursor 读取指定会话员工流的 Phase 1 截止点。
func (s *Store) Cursor(ctx context.Context, conversationID, agentID string) (Cursor, error) {
	var cursor Cursor
	var throughAt, updatedAt string
	err := s.db.QueryRowContext(ctx, `
		SELECT conversation_id, agent_id, through_message_id, through_created_at, updated_at
		FROM extraction_cursors WHERE conversation_id = ? AND agent_id = ?
	`, conversationID, agentID).Scan(&cursor.ConversationID, &cursor.AgentID, &cursor.ThroughMessageID, &throughAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Cursor{}, errNotFound
	}
	if err != nil {
		return Cursor{}, err
	}
	if cursor.ThroughCreatedAt, err = parseTime(throughAt); err != nil {
		return Cursor{}, err
	}
	if cursor.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return Cursor{}, err
	}
	return cursor, nil
}

// AdvanceCursor 推进截止点；用于无记忆输出和关闭期间跳过历史。
func (s *Store) AdvanceCursor(ctx context.Context, cursor Cursor) error {
	now := cursor.UpdatedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO extraction_cursors
			(conversation_id, agent_id, through_message_id, through_created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(conversation_id, agent_id) DO UPDATE SET
			through_message_id = excluded.through_message_id,
			through_created_at = excluded.through_created_at,
			updated_at = excluded.updated_at
	`, cursor.ConversationID, cursor.AgentID, cursor.ThroughMessageID, formatTime(cursor.ThroughCreatedAt), formatTime(now))
	return err
}

// RolloutForStream 读取会话员工流当前唯一的 Phase 1 输出。
func (s *Store) RolloutForStream(ctx context.Context, conversationID, agentID string) (Rollout, error) {
	return scanRollout(s.db.QueryRowContext(ctx, rolloutSelect+` WHERE conversation_id = ? AND agent_id = ?`, conversationID, agentID))
}

// SaveRollout 原子写入 Phase 1 最新快照并推进提炼游标。
// expectedRevision 为调用方读取到的版本；版本变化时返回 saved=false，避免旧任务覆盖新结果。
func (s *Store) SaveRollout(ctx context.Context, rollout Rollout, expectedRevision int64) (saved bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	directHumanIDs, _ := json.Marshal(uniqueStrings(rollout.DirectHumanMessageIDs))
	if expectedRevision == 0 {
		result, execErr := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO stage1_outputs
				(rollout_id, conversation_id, agent_id, workspace_path, source_revision,
				 from_message_id, through_message_id, through_message_time, raw_memory,
				 rollout_summary, rollout_slug, has_direct_human, direct_human_message_ids,
				 usage_count, last_used_at, created_at, source_updated_at, source_conversation_deleted_at, forgotten_at)
			VALUES (?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, 0, '', ?, ?, '', '')
		`, rollout.ID, rollout.ConversationID, rollout.AgentID, rollout.WorkspacePath,
			rollout.FromMessageID, rollout.ThroughMessageID, formatTime(rollout.ThroughMessageTime),
			rollout.RawMemory, rollout.RolloutSummary, rollout.RolloutSlug, rollout.HasDirectHuman,
			string(directHumanIDs), formatTime(rollout.CreatedAt), formatTime(rollout.SourceUpdatedAt))
		if execErr != nil {
			return false, execErr
		}
		affected, execErr := result.RowsAffected()
		if execErr != nil || affected == 0 {
			return false, execErr
		}
	} else {
		result, execErr := tx.ExecContext(ctx, `
			UPDATE stage1_outputs SET
				workspace_path = ?, source_revision = source_revision + 1,
				through_message_id = ?, through_message_time = ?, raw_memory = ?,
				rollout_summary = ?, rollout_slug = ?, has_direct_human = ?,
				direct_human_message_ids = ?, source_updated_at = ?, forgotten_at = ''
			WHERE rollout_id = ? AND source_revision = ?
		`, rollout.WorkspacePath, rollout.ThroughMessageID, formatTime(rollout.ThroughMessageTime),
			rollout.RawMemory, rollout.RolloutSummary, rollout.RolloutSlug, rollout.HasDirectHuman,
			string(directHumanIDs), formatTime(rollout.SourceUpdatedAt), rollout.ID, expectedRevision)
		if execErr != nil {
			return false, execErr
		}
		affected, execErr := result.RowsAffected()
		if execErr != nil || affected == 0 {
			return false, execErr
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO extraction_cursors
			(conversation_id, agent_id, through_message_id, through_created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(conversation_id, agent_id) DO UPDATE SET
			through_message_id = excluded.through_message_id,
			through_created_at = excluded.through_created_at,
			updated_at = excluded.updated_at
	`, rollout.ConversationID, rollout.AgentID, rollout.ThroughMessageID,
		formatTime(rollout.ThroughMessageTime), formatTime(rollout.SourceUpdatedAt)); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// Rollout 读取一条 Phase 1 详细输出。
func (s *Store) Rollout(ctx context.Context, id string) (Rollout, error) {
	row := s.db.QueryRowContext(ctx, rolloutSelect+` WHERE rollout_id = ?`, id)
	return scanRollout(row)
}

// ListRollouts 返回用于 Phase 2 的候选，优先保留已使用和较新的批次。
func (s *Store) ListRollouts(ctx context.Context, limit int, unusedRetention time.Duration, now time.Time) ([]Rollout, error) {
	if limit <= 0 {
		limit = 256
	}
	cutoff := now.Add(-unusedRetention)
	rows, err := s.db.QueryContext(ctx, rolloutSelect+`
		WHERE forgotten_at = ''
		  AND COALESCE(NULLIF(last_used_at, ''), source_updated_at) >= ?
		ORDER BY usage_count DESC,
		         COALESCE(NULLIF(last_used_at, ''), source_updated_at) DESC,
		         source_updated_at DESC, rollout_id DESC
		LIMIT ?
	`, formatTime(cutoff), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Rollout
	for rows.Next() {
		rollout, err := scanRollout(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, rollout)
	}
	return result, rows.Err()
}

// ListAllRollouts 返回尚未忘记的 Stage 1 最新输出，用于校验已发布文件来源。
func (s *Store) ListAllRollouts(ctx context.Context) ([]Rollout, error) {
	rows, err := s.db.QueryContext(ctx, rolloutSelect+` WHERE forgotten_at = '' ORDER BY rollout_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Rollout
	for rows.Next() {
		rollout, err := scanRollout(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, rollout)
	}
	return result, rows.Err()
}

const rolloutSelect = `
	SELECT rollout_id, conversation_id, agent_id, workspace_path, source_revision,
	       from_message_id, through_message_id,
	       through_message_time, raw_memory, rollout_summary, rollout_slug,
	       has_direct_human, direct_human_message_ids, usage_count, last_used_at,
	       created_at, source_updated_at, forgotten_at
	FROM stage1_outputs`

type scanner interface{ Scan(...any) error }

func scanRollout(row scanner) (Rollout, error) {
	var rollout Rollout
	var throughAt, directHumanIDs, lastUsedAt, createdAt, sourceUpdatedAt, forgottenAt string
	err := row.Scan(&rollout.ID, &rollout.ConversationID, &rollout.AgentID, &rollout.WorkspacePath,
		&rollout.SourceRevision, &rollout.FromMessageID, &rollout.ThroughMessageID, &throughAt, &rollout.RawMemory,
		&rollout.RolloutSummary, &rollout.RolloutSlug, &rollout.HasDirectHuman,
		&directHumanIDs, &rollout.UsageCount, &lastUsedAt, &createdAt, &sourceUpdatedAt, &forgottenAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Rollout{}, errNotFound
	}
	if err != nil {
		return Rollout{}, err
	}
	if rollout.ThroughMessageTime, err = parseTime(throughAt); err != nil {
		return Rollout{}, err
	}
	if rollout.LastUsedAt, err = parseOptionalTime(lastUsedAt); err != nil {
		return Rollout{}, err
	}
	if err := json.Unmarshal([]byte(directHumanIDs), &rollout.DirectHumanMessageIDs); err != nil {
		return Rollout{}, err
	}
	if rollout.CreatedAt, err = parseTime(createdAt); err != nil {
		return Rollout{}, err
	}
	if rollout.SourceUpdatedAt, err = parseTime(sourceUpdatedAt); err != nil {
		return Rollout{}, err
	}
	if rollout.ForgottenAt, err = parseOptionalTime(forgottenAt); err != nil {
		return Rollout{}, err
	}
	return rollout, nil
}

// PublishGeneration 原子切换当前 generation，并保存机械解析出的来源关系和 Phase 2 入选基线。
// 语义正文只存在 Markdown 中，不写入数据库。
func (s *Store) PublishGeneration(ctx context.Context, generationID string, rollouts []Rollout, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM phase2_selection`); err != nil {
		return err
	}
	for _, rollout := range rollouts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO phase2_selection (rollout_id, source_revision, selected_at) VALUES (?, ?, ?)`, rollout.ID, rollout.SourceRevision, formatTime(now)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO metadata (key, value, updated_at) VALUES ('active_generation', ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at
	`, generationID, formatTime(now)); err != nil {
		return err
	}
	return tx.Commit()
}

// ActiveGeneration 返回当前正式生效的整理代次。
func (s *Store) ActiveGeneration(ctx context.Context) (string, error) {
	var generation string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM metadata WHERE key = 'active_generation'`).Scan(&generation)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNotFound
	}
	return generation, err
}

// ActiveGenerationInfo 返回当前 generation 及其发布时间。
func (s *Store) ActiveGenerationInfo(ctx context.Context) (string, time.Time, error) {
	var generation, updatedAt string
	err := s.db.QueryRowContext(ctx, `SELECT value, updated_at FROM metadata WHERE key = 'active_generation'`).Scan(&generation, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", time.Time{}, errNotFound
	}
	if err != nil {
		return "", time.Time{}, err
	}
	parsed, err := parseTime(updatedAt)
	return generation, parsed, err
}

// Phase2Status 返回公司管理页需要的任务终态。
func (s *Store) Phase2Status(ctx context.Context) (status, lastError string, retryAfter time.Time, attempts int, err error) {
	var retry string
	err = s.db.QueryRowContext(ctx, `SELECT status, last_error, retry_after, attempt_count FROM phase2_state WHERE state_key = 'global'`).Scan(&status, &lastError, &retry, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", time.Time{}, 0, nil
	}
	if err != nil || strings.TrimSpace(retry) == "" {
		return status, lastError, time.Time{}, attempts, err
	}
	retryAfter, err = parseTime(retry)
	return
}

// Phase2SelectionMatches 判断当前候选是否与上次成功发布时完全一致。
func (s *Store) Phase2SelectionMatches(ctx context.Context, rollouts []Rollout) (bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rollout_id, source_revision FROM phase2_selection ORDER BY rollout_id`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	selected := map[string]int64{}
	for rows.Next() {
		var id string
		var revision int64
		if err := rows.Scan(&id, &revision); err != nil {
			return false, err
		}
		selected[id] = revision
	}
	if err := rows.Err(); err != nil || len(selected) != len(rollouts) {
		return false, err
	}
	for _, rollout := range rollouts {
		if selected[rollout.ID] != rollout.SourceRevision {
			return false, nil
		}
	}
	return true, nil
}

// AccessibleRolloutIDs 过滤出当前成功 generation 入选且仍有效的 rollout。
func (s *Store) AccessibleRolloutIDs(ctx context.Context, ids []string) ([]string, error) {
	ids = uniqueStrings(ids)
	var result []string
	for _, id := range ids {
		var count int
		err := s.db.QueryRowContext(ctx, `
			SELECT COUNT(*)
			FROM phase2_selection selection
			JOIN stage1_outputs output ON output.rollout_id = selection.rollout_id
			WHERE selection.rollout_id = ? AND output.forgotten_at = ''
		`, id).Scan(&count)
		if err != nil {
			return nil, err
		}
		if count > 0 {
			result = append(result, id)
		}
	}
	return result, nil
}

// MarkRolloutsUsed 给确实支撑最终回答的 Phase 1 批次记账。
// 同一 run 对同一 rollout 只记录一次。
func (s *Store) MarkRolloutsUsed(ctx context.Context, ids []string, runID string, usedAt time.Time) error {
	ids = uniqueStrings(ids)
	if len(ids) == 0 || strings.TrimSpace(runID) == "" {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		result, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO rollout_usage_events (rollout_id, run_id, used_at)
			SELECT rollout_id, ?, ? FROM stage1_outputs WHERE rollout_id = ? AND forgotten_at = ''
		`, runID, formatTime(usedAt), id)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE stage1_outputs SET usage_count = usage_count + 1, last_used_at = ? WHERE rollout_id = ?`, formatTime(usedAt), id); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// AcquireLease 尝试领取一个有期限的流水线任务。
func (s *Store) AcquireLease(ctx context.Context, kind, key, owner string, now time.Time, duration time.Duration) (bool, error) {
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO leases (kind, lease_key, owner, expires_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(kind, lease_key) DO UPDATE SET owner = excluded.owner, expires_at = excluded.expires_at
		WHERE leases.expires_at <= ? OR leases.owner = excluded.owner
	`, kind, key, owner, formatTime(now.Add(duration)), formatTime(now))
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected > 0, err
}

// ReleaseLease 释放自己持有的任务租约。
func (s *Store) ReleaseLease(ctx context.Context, kind, key, owner string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM leases WHERE kind = ? AND lease_key = ? AND owner = ?`, kind, key, owner)
	return err
}

func formatTime(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}

func formatOptionalTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return formatTime(value)
}

func parseTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, value)
}

func parseOptionalTime(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, nil
	}
	return parseTime(value)
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
