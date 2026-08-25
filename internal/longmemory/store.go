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
		`CREATE TABLE IF NOT EXISTS rollouts (
			id TEXT PRIMARY KEY,
			conversation_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			workspace_path TEXT NOT NULL,
			from_message_id TEXT NOT NULL,
			through_message_id TEXT NOT NULL,
			through_message_time TEXT NOT NULL,
			raw_memory TEXT NOT NULL,
			rollout_summary TEXT NOT NULL,
			rollout_slug TEXT NOT NULL,
			has_direct_human INTEGER NOT NULL,
			usage_count INTEGER NOT NULL DEFAULT 0,
			last_used_at TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS memory_items (
			id TEXT PRIMARY KEY,
			scope TEXT NOT NULL,
			workspace_path TEXT NOT NULL,
			content TEXT NOT NULL,
			generation_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS memory_item_sources (
			memory_item_id TEXT NOT NULL,
			rollout_id TEXT NOT NULL,
			relation TEXT NOT NULL,
			PRIMARY KEY (memory_item_id, rollout_id, relation)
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
		`CREATE TABLE IF NOT EXISTS metadata (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_rollouts_scope ON rollouts(workspace_path, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_rollouts_usage ON rollouts(usage_count, last_used_at, created_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_memory_items_scope ON memory_items(scope, workspace_path, updated_at, id)`,
		`CREATE INDEX IF NOT EXISTS idx_memory_sources_rollout ON memory_item_sources(rollout_id, relation, memory_item_id)`,
		`CREATE INDEX IF NOT EXISTS idx_memory_jobs_phase_started ON jobs(phase, started_at, id)`,
	}
	for _, statement := range statements {
		if _, err := s.db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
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

// SaveRollout 原子写入 Phase 1 结果并推进提炼游标。
func (s *Store) SaveRollout(ctx context.Context, rollout Rollout) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO rollouts
			(id, conversation_id, agent_id, workspace_path, from_message_id, through_message_id,
			 through_message_time, raw_memory, rollout_summary, rollout_slug, has_direct_human,
			 usage_count, last_used_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, rollout.ID, rollout.ConversationID, rollout.AgentID, rollout.WorkspacePath,
		rollout.FromMessageID, rollout.ThroughMessageID, formatTime(rollout.ThroughMessageTime),
		rollout.RawMemory, rollout.RolloutSummary, rollout.RolloutSlug, rollout.HasDirectHuman, rollout.UsageCount,
		formatOptionalTime(rollout.LastUsedAt), formatTime(rollout.CreatedAt)); err != nil {
		return err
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
		formatTime(rollout.ThroughMessageTime), formatTime(rollout.CreatedAt)); err != nil {
		return err
	}
	return tx.Commit()
}

// Rollout 读取一条 Phase 1 详细输出。
func (s *Store) Rollout(ctx context.Context, id string) (Rollout, error) {
	row := s.db.QueryRowContext(ctx, rolloutSelect+` WHERE id = ?`, id)
	return scanRollout(row)
}

// ListRollouts 返回用于 Phase 2 的候选，优先保留已使用和较新的批次。
func (s *Store) ListRollouts(ctx context.Context, limit int, unusedRetention time.Duration, now time.Time) ([]Rollout, error) {
	if limit <= 0 {
		limit = 256
	}
	cutoff := now.Add(-unusedRetention)
	rows, err := s.db.QueryContext(ctx, rolloutSelect+`
		WHERE usage_count > 0 OR created_at >= ? OR id IN (
			SELECT rollout_id FROM memory_item_sources WHERE relation = 'active'
		)
		ORDER BY (id IN (SELECT rollout_id FROM memory_item_sources WHERE relation = 'active')) DESC,
		         usage_count DESC, COALESCE(NULLIF(last_used_at, ''), created_at) DESC, created_at DESC, id DESC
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

const rolloutSelect = `
	SELECT id, conversation_id, agent_id, workspace_path, from_message_id, through_message_id,
	       through_message_time, raw_memory, rollout_summary, rollout_slug,
	       has_direct_human, usage_count, last_used_at, created_at
	FROM rollouts`

type scanner interface{ Scan(...any) error }

func scanRollout(row scanner) (Rollout, error) {
	var rollout Rollout
	var throughAt, lastUsedAt, createdAt string
	err := row.Scan(&rollout.ID, &rollout.ConversationID, &rollout.AgentID, &rollout.WorkspacePath,
		&rollout.FromMessageID, &rollout.ThroughMessageID, &throughAt, &rollout.RawMemory,
		&rollout.RolloutSummary, &rollout.RolloutSlug, &rollout.HasDirectHuman,
		&rollout.UsageCount, &lastUsedAt, &createdAt)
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
	if rollout.CreatedAt, err = parseTime(createdAt); err != nil {
		return Rollout{}, err
	}
	return rollout, nil
}

// ReplaceMemoryItems 用一代完整结果替换当前有效语义记忆并切换生效 generation。
func (s *Store) ReplaceMemoryItems(ctx context.Context, generationID string, items []MemoryItem, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_item_sources`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM memory_items`); err != nil {
		return err
	}
	for _, item := range items {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO memory_items (id, scope, workspace_path, content, generation_id, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
		`, item.ID, item.Scope, item.WorkspacePath, item.Content, generationID,
			formatTime(item.CreatedAt), formatTime(item.UpdatedAt)); err != nil {
			return err
		}
		for _, sourceID := range uniqueStrings(item.SourceRolloutIDs) {
			if _, err := tx.ExecContext(ctx, `INSERT INTO memory_item_sources (memory_item_id, rollout_id, relation) VALUES (?, ?, 'active')`, item.ID, sourceID); err != nil {
				return err
			}
		}
		for _, sourceID := range uniqueStrings(item.SupersededRolloutIDs) {
			if _, err := tx.ExecContext(ctx, `INSERT INTO memory_item_sources (memory_item_id, rollout_id, relation) VALUES (?, ?, 'superseded')`, item.ID, sourceID); err != nil {
				return err
			}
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

// ListMemoryItems 返回当前有效记忆。
func (s *Store) ListMemoryItems(ctx context.Context, workspacePath string, includeBoss bool) ([]MemoryItem, error) {
	query := `SELECT id, scope, workspace_path, content, created_at, updated_at FROM memory_items WHERE workspace_path = ?`
	args := []any{workspacePath}
	if includeBoss {
		query += ` OR scope = ?`
		args = append(args, ScopeBossPreference)
	}
	query += ` ORDER BY scope, workspace_path, updated_at DESC, id`
	return s.listMemoryItemsByQuery(ctx, query, args...)
}

// ListAllMemoryItems 返回 Phase 2 当前完整输入。
func (s *Store) ListAllMemoryItems(ctx context.Context) ([]MemoryItem, error) {
	return s.listMemoryItemsByQuery(ctx, `SELECT id, scope, workspace_path, content, created_at, updated_at FROM memory_items ORDER BY scope, workspace_path, updated_at DESC, id`)
}

// MemoryItem 读取一条当前有效记忆。
func (s *Store) MemoryItem(ctx context.Context, id string) (MemoryItem, error) {
	items, err := s.listMemoryItemsByQuery(ctx, `SELECT id, scope, workspace_path, content, created_at, updated_at FROM memory_items WHERE id = ?`, id)
	if err != nil {
		return MemoryItem{}, err
	}
	if len(items) == 0 {
		return MemoryItem{}, errNotFound
	}
	return items[0], nil
}

func (s *Store) listMemoryItemsByQuery(ctx context.Context, query string, args ...any) ([]MemoryItem, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	var result []MemoryItem
	for rows.Next() {
		var item MemoryItem
		var createdAt, updatedAt string
		if err := rows.Scan(&item.ID, &item.Scope, &item.WorkspacePath, &item.Content, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		item.CreatedAt, err = parseTime(createdAt)
		if err != nil {
			return nil, err
		}
		item.UpdatedAt, err = parseTime(updatedAt)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for index := range result {
		result[index].SourceRolloutIDs, err = s.itemSourceIDs(ctx, result[index].ID, "active")
		if err != nil {
			return nil, err
		}
		result[index].SupersededRolloutIDs, err = s.itemSourceIDs(ctx, result[index].ID, "superseded")
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

// AccessibleRolloutIDs 过滤出当前工作区可引用的 rollout。
// 项目记忆要求工作区相同；老板偏好只允许通过当前有效的 boss memory source 访问。
func (s *Store) AccessibleRolloutIDs(ctx context.Context, workspacePath string, ids []string) ([]string, error) {
	ids = uniqueStrings(ids)
	var result []string
	for _, id := range ids {
		var count int
		err := s.db.QueryRowContext(ctx, `
			SELECT COUNT(*)
			FROM memory_item_sources source
			JOIN memory_items item ON item.id = source.memory_item_id
			WHERE source.rollout_id = ? AND source.relation = 'active'
			  AND (item.scope = ? OR (item.scope = ? AND item.workspace_path = ?))
		`, id, ScopeBossPreference, ScopeProject, workspacePath).Scan(&count)
		if err != nil {
			return nil, err
		}
		if count > 0 {
			result = append(result, id)
		}
	}
	return result, nil
}

func (s *Store) itemSourceIDs(ctx context.Context, itemID, relation string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rollout_id FROM memory_item_sources WHERE memory_item_id = ? AND relation = ? ORDER BY rollout_id`, itemID, relation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}

// MarkRolloutsUsed 给确实支撑最终回答的 Phase 1 批次记账。
func (s *Store) MarkRolloutsUsed(ctx context.Context, ids []string, usedAt time.Time) error {
	ids = uniqueStrings(ids)
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE rollouts SET usage_count = usage_count + 1, last_used_at = ? WHERE id = ?`, formatTime(usedAt), id); err != nil {
			return err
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

// MarshalMemoryItems 用于构造整理 Agent 的稳定输入。
func MarshalMemoryItems(items []MemoryItem) string {
	data, _ := json.Marshal(items)
	return string(data)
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
