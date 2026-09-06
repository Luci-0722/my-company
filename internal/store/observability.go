package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

// ObservabilityScope 使用业务实体判断诊断记录当前是否仍然可见。
type ObservabilityScope struct {
	RunID, TurnID, ConversationID string
}

func (s ObservabilityScope) Key() string {
	return s.RunID + "\x00" + s.TurnID + "\x00" + s.ConversationID
}

// ObservabilityCleanup 是与业务删除同事务提交的可靠清理意图。
type ObservabilityCleanup struct {
	ID    string
	Scope ObservabilityScope
}

// ObservabilityStore 是独立观测数据库需要的业务可见性与删除事务边界。
type ObservabilityStore interface {
	CheckObservabilityScopes(context.Context, []ObservabilityScope) (map[string]bool, error)
	ListObservabilityCleanup(context.Context, int) ([]ObservabilityCleanup, error)
	AckObservabilityCleanup(context.Context, string) error
}

// CheckObservabilityScopes 让内存测试遵循与真实业务库相同的删除可见性约束。
func (s *MemoryStore) CheckObservabilityScopes(ctx context.Context, scopes []ObservabilityScope) (map[string]bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make(map[string]bool, len(scopes))
	for _, scope := range scopes {
		_, run := s.runs[domain.ID(scope.RunID)]
		_, turn := s.turns[domain.ID(scope.TurnID)]
		_, conversation := s.conversations[domain.ID(scope.ConversationID)]
		result[scope.Key()] = (scope.RunID == "" || run) && (scope.TurnID == "" || turn) && (scope.ConversationID == "" || conversation)
	}
	return result, nil
}

func appendObservabilityCleanup(ctx context.Context, tx *sql.Tx, scope ObservabilityScope) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO observability_cleanup_outbox(id, run_id, turn_id, conversation_id, created_at) VALUES (?, ?, ?, ?, ?)`,
		domain.NewID("obs-cleanup"), scope.RunID, scope.TurnID, scope.ConversationID, timeString(time.Now().UTC()))
	return err
}

// CheckObservabilityScopes 仅对索引 ID 做批量查询，不扫描业务事件正文。
func (s *SQLiteStore) CheckObservabilityScopes(ctx context.Context, scopes []ObservabilityScope) (map[string]bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ids := map[string]map[string]struct{}{"runs": {}, "conversation_turns": {}, "conversations": {}}
	for _, scope := range scopes {
		if scope.RunID != "" {
			ids["runs"][scope.RunID] = struct{}{}
		}
		if scope.TurnID != "" {
			ids["conversation_turns"][scope.TurnID] = struct{}{}
		}
		if scope.ConversationID != "" {
			ids["conversations"][scope.ConversationID] = struct{}{}
		}
	}
	existing := map[string]map[string]bool{}
	for _, table := range []string{"runs", "conversation_turns", "conversations"} {
		existing[table] = map[string]bool{}
		values := make([]any, 0, len(ids[table]))
		for id := range ids[table] {
			values = append(values, id)
		}
		for len(values) > 0 {
			n := min(len(values), 400)
			query := `SELECT id FROM ` + table + ` WHERE id IN (` + strings.TrimSuffix(strings.Repeat("?,", n), ",") + `)`
			rows, err := s.db.QueryContext(ctx, query, values[:n]...)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return nil, err
				}
				existing[table][id] = true
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return nil, err
			}
			values = values[n:]
		}
	}
	result := make(map[string]bool, len(scopes))
	for _, scope := range scopes {
		result[scope.Key()] = (scope.RunID == "" || existing["runs"][scope.RunID]) &&
			(scope.TurnID == "" || existing["conversation_turns"][scope.TurnID]) &&
			(scope.ConversationID == "" || existing["conversations"][scope.ConversationID])
	}
	return result, nil
}

func (s *SQLiteStore) ListObservabilityCleanup(ctx context.Context, limit int) ([]ObservabilityCleanup, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, run_id, turn_id, conversation_id FROM observability_cleanup_outbox ORDER BY created_at, id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]ObservabilityCleanup, 0)
	for rows.Next() {
		var entry ObservabilityCleanup
		if err := rows.Scan(&entry.ID, &entry.Scope.RunID, &entry.Scope.TurnID, &entry.Scope.ConversationID); err != nil {
			return nil, err
		}
		result = append(result, entry)
	}
	return result, rows.Err()
}

func (s *SQLiteStore) AckObservabilityCleanup(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM observability_cleanup_outbox WHERE id = ?`, id)
	return err
}
