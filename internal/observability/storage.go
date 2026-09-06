package observability

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (s *Service) initDB() error {
	statements := []string{
		`PRAGMA auto_vacuum=INCREMENTAL`, `PRAGMA journal_mode=WAL`, `PRAGMA synchronous=NORMAL`, `PRAGMA busy_timeout=1000`, `PRAGMA wal_autocheckpoint=256`,
		`CREATE TABLE IF NOT EXISTS obs_facts(sequence INTEGER PRIMARY KEY AUTOINCREMENT,fact_id TEXT NOT NULL UNIQUE,checksum TEXT NOT NULL,trace_id TEXT NOT NULL,span_id TEXT NOT NULL,run_id TEXT NOT NULL,turn_id TEXT NOT NULL,conversation_id TEXT NOT NULL,occurred_ns INTEGER NOT NULL,value_json TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS obs_facts_trace_seq ON obs_facts(trace_id,sequence)`,
		`CREATE INDEX IF NOT EXISTS obs_facts_retention ON obs_facts(occurred_ns)`,
		`CREATE TABLE IF NOT EXISTS obs_spans(span_id TEXT PRIMARY KEY,trace_id TEXT NOT NULL,start_ns INTEGER NOT NULL,status TEXT NOT NULL,value_json TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS obs_spans_trace_start ON obs_spans(trace_id,start_ns,span_id)`,
		`CREATE TABLE IF NOT EXISTS obs_traces(trace_id TEXT PRIMARY KEY,start_ns INTEGER NOT NULL,status TEXT NOT NULL,purpose TEXT NOT NULL,kind TEXT NOT NULL,model TEXT NOT NULL,agent_id TEXT NOT NULL,run_id TEXT NOT NULL,turn_id TEXT NOT NULL,conversation_id TEXT NOT NULL,value_json TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS obs_traces_start ON obs_traces(start_ns DESC,trace_id DESC)`,
		`CREATE INDEX IF NOT EXISTS obs_traces_terminal_start ON obs_traces(start_ns,trace_id) WHERE status!='running'`,
		`CREATE INDEX IF NOT EXISTS obs_traces_run ON obs_traces(run_id)`,
		`CREATE INDEX IF NOT EXISTS obs_traces_conversation ON obs_traces(conversation_id)`,
		`CREATE INDEX IF NOT EXISTS obs_traces_turn ON obs_traces(turn_id)`,
		`CREATE TABLE IF NOT EXISTS obs_details(trace_id TEXT NOT NULL,span_id TEXT NOT NULL,kind TEXT NOT NULL,expires_ns INTEGER NOT NULL,value_json TEXT NOT NULL,PRIMARY KEY(span_id,kind))`,
		`CREATE INDEX IF NOT EXISTS obs_details_expiry ON obs_details(expires_ns)`,
		`CREATE INDEX IF NOT EXISTS obs_details_trace ON obs_details(trace_id)`,
		`CREATE TABLE IF NOT EXISTS obs_metric_buckets(bucket_ns INTEGER NOT NULL,name TEXT NOT NULL,unit TEXT NOT NULL,dimensions TEXT NOT NULL,count INTEGER NOT NULL,sum REAL NOT NULL,buckets TEXT NOT NULL,PRIMARY KEY(bucket_ns,name,dimensions))`,
		`CREATE INDEX IF NOT EXISTS obs_metric_dimensions ON obs_metric_buckets(name,dimensions)`,
		`CREATE TABLE IF NOT EXISTS obs_metadata(key TEXT PRIMARY KEY,value TEXT NOT NULL)`,
	}
	for _, q := range statements {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	if err := s.recoverRecords(); err != nil {
		return err
	}
	return s.restoreMetricDimensions()
}

func (s *Service) recoverRecords() error {
	// 恢复只标记未知终止，不伪造真实结束时间，也不再次导出或调用工具。
	for _, table := range []string{"obs_spans", "obs_traces"} {
		rows, err := s.db.Query("SELECT value_json FROM " + table + " WHERE status='running'")
		if err != nil {
			return err
		}
		items := [][]byte{}
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				rows.Close()
				return err
			}
			items = append(items, raw)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, raw := range items {
			if table == "obs_spans" {
				var r SpanRecord
				if err = json.Unmarshal(raw, &r); err != nil {
					return err
				}
				r.Status = "interrupted"
				r.Coverage = "partial"
				r.EndTime = nil
				r.DurationMS = nil
				raw, _ = json.Marshal(r)
				_, err = s.db.Exec("UPDATE obs_spans SET status='interrupted',value_json=? WHERE span_id=?", string(raw), r.SpanID)
			} else {
				var r TraceRecord
				if err = json.Unmarshal(raw, &r); err != nil {
					return err
				}
				r.Status = "interrupted"
				r.Coverage = "partial"
				r.EndTime = nil
				r.DurationMS = nil
				raw, _ = json.Marshal(r)
				_, err = s.db.Exec("UPDATE obs_traces SET status='interrupted',value_json=? WHERE trace_id=?", string(raw), r.TraceID)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) writeLoop() {
	defer close(s.workerDone)
	defer s.recoverObservation()
	batch := make([]writeItem, 0, 128)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := safeStorageWrite(func() error { return s.commitBatch(batch) }); err != nil {
			for _, item := range batch {
				s.noteDropped(item)
			}
			s.warnWrite(err)
			if errors.Is(err, errStorageCapacity) {
				s.setError("诊断存储空间已达上限，部分新记录已跳过；任务执行不受影响")
			}
		}
		for _, item := range batch {
			s.queuedBytes.Add(-item.size)
		}
		batch = batch[:0]
	}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	maintenance := time.NewTicker(time.Minute)
	defer maintenance.Stop()
	system := time.NewTicker(10 * time.Second)
	defer system.Stop()
	for {
		select {
		case item := <-s.queue:
			if item.done != nil {
				flush()
				var err error
				if item.purge != nil {
					err = safeStorageWrite(func() error { return s.purge(*item.purge) })
				}
				item.done <- err
				continue
			}
			batch = append(batch, item)
			if len(batch) >= 128 {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-maintenance.C:
			flush()
			if err := safeStorageWrite(s.cleanup); err != nil {
				s.warnWrite(err)
			}
		case <-system.C:
			flush()
			if err := safeStorageWrite(func() error { s.collectSystem(); return nil }); err != nil {
				s.warnWrite(err)
			}
		case <-s.stop:
			flush()
			return
		}
	}
}

// safeStorageWrite 仅隔离后台诊断写入异常，不接触业务调用，也不让一次异常终止写入循环。
func safeStorageWrite(write func() error) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("诊断存储内部异常，本批记录未保存")
		}
	}()
	return write()
}

func (s *Service) commitBatch(batch []writeItem) error {
	if s.db == nil {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	scopes := make([]Scope, 0, len(batch))
	for _, item := range batch {
		if item.measurement == nil {
			scopes = append(scopes, item.scope)
		}
	}
	visible, err := s.visible(ctx, scopes)
	if err != nil {
		return err
	}
	var reserve int64
	for _, item := range batch {
		if item.measurement == nil && !visible[item.scope.Key()] {
			continue
		}
		// 摘要会同时进入日志、投影和索引，给页面分裂与时间桶留出有界余量。
		reserve += item.size*4 + 8192
	}
	if reserve == 0 {
		return nil
	}
	if err := s.ensureStorageCapacity(ctx, reserve); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, item := range batch {
		if item.measurement != nil {
			if err := s.addMetric(ctx, tx, *item.measurement); err != nil {
				return err
			}
			continue
		}
		if !visible[item.scope.Key()] {
			continue
		}
		if item.detail != nil {
			if time.Now().After(item.detail.ExpiresAt) {
				continue
			}
			var used int64
			if err := tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(length(value_json)),0) FROM obs_details WHERE trace_id=?", item.traceID).Scan(&used); err != nil {
				return err
			}
			if used+item.size > maxTraceDetailBytes {
				continue
			}
			raw, err := json.Marshal(item.detail)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO obs_details VALUES(?,?,?,?,?) ON CONFLICT(span_id,kind) DO UPDATE SET value_json=excluded.value_json,expires_ns=excluded.expires_ns`, item.traceID, item.spanID, item.detail.Kind, item.detail.ExpiresAt.UnixNano(), string(raw)); err != nil {
				return err
			}
			continue
		}
		if item.fact == nil {
			continue
		}
		if err := s.applyFact(ctx, tx, *item.fact); err != nil {
			return err
		}
	}
	if err := s.persistGaps(ctx, tx); err != nil {
		return err
	}
	used, err := logicalStorageBytes(ctx, tx)
	if err != nil {
		return err
	}
	if used > int64(s.config.MaxStorageMiB)<<20 {
		return errStorageCapacity
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.confirmPersistedGaps()
	s.lastCommit.Store(time.Now().UnixNano())
	s.healthy.Store(true)
	s.notify()
	return nil
}

func (s *Service) applyFact(ctx context.Context, tx *sql.Tx, f Fact) error {
	if f.Span == nil {
		return errors.New("观测事实缺少摘要")
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	checksumBytes := sha256.Sum256(raw)
	checksum := hex.EncodeToString(checksumBytes[:])
	var oldChecksum string
	err = tx.QueryRowContext(ctx, "SELECT checksum FROM obs_facts WHERE fact_id=?", f.FactID).Scan(&oldChecksum)
	if err == nil {
		if oldChecksum != checksum {
			return errors.New("观测事实内容冲突")
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	r := *cloneSpan(*f.Span)
	var existed int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM obs_spans WHERE span_id=?", f.SpanID).Scan(&existed); err != nil {
		return err
	}
	if existed == 0 && f.Type != "span.started" {
		r.Coverage = "partial"
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO obs_facts(fact_id,checksum,trace_id,span_id,run_id,turn_id,conversation_id,occurred_ns,value_json) VALUES(?,?,?,?,?,?,?,?,?)`, f.FactID, checksum, f.TraceID, f.SpanID, r.RunID, r.TurnID, r.ConversationID, f.OccurredAt.UnixNano(), string(raw))
	if err != nil {
		return err
	}
	sequence, err := result.LastInsertId()
	if err != nil {
		return err
	}
	f.Sequence = sequence
	r.LastSequence = sequence
	f.Span = &r
	raw, _ = json.Marshal(f)
	if _, err = tx.ExecContext(ctx, "UPDATE obs_facts SET value_json=? WHERE sequence=?", string(raw), sequence); err != nil {
		return err
	}
	spanJSON, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO obs_spans VALUES(?,?,?,?,?) ON CONFLICT(span_id) DO UPDATE SET status=excluded.status,value_json=excluded.value_json`, r.SpanID, r.TraceID, r.StartTime.UnixNano(), r.Status, string(spanJSON)); err != nil {
		return err
	}
	var traceJSON []byte
	var tr TraceRecord
	err = tx.QueryRowContext(ctx, "SELECT value_json FROM obs_traces WHERE trace_id=?", r.TraceID).Scan(&traceJSON)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if len(traceJSON) > 0 {
		if err = json.Unmarshal(traceJSON, &tr); err != nil {
			return err
		}
	}
	if tr.TraceID == "" || r.ParentSpanID == "" {
		oldCoverage := tr.Coverage
		knownModel := stringAttr(tr.Attributes, "gen_ai.request.model", "model")
		tr = TraceRecord{TraceID: r.TraceID, RootSpanID: r.SpanID, Name: r.Name, Kind: r.Kind, Purpose: r.Purpose, Scope: r.Scope, AgentID: r.AgentID, JobID: r.JobID, Status: r.Status, Coverage: r.Coverage, StartTime: r.StartTime, EndTime: r.EndTime, DurationMS: r.DurationMS, Attributes: r.Attributes, Links: r.Links}
		if knownModel != "" && stringAttr(tr.Attributes, "gen_ai.request.model", "model") == "" {
			if tr.Attributes == nil {
				tr.Attributes = map[string]any{}
			}
			tr.Attributes["gen_ai.request.model"] = knownModel
		}
		if oldCoverage == "partial" || r.ParentSpanID != "" {
			tr.Coverage = "partial"
		}
	} else if r.Coverage == "partial" {
		tr.Coverage = "partial"
	}
	tr.LastSequence = sequence
	model := stringAttr(r.Attributes, "gen_ai.request.model", "model")
	if model != "" {
		if tr.Attributes == nil {
			tr.Attributes = map[string]any{}
		}
		tr.Attributes["gen_ai.request.model"] = model
	}
	traceJSON, err = json.Marshal(tr)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO obs_traces VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(trace_id) DO UPDATE SET start_ns=excluded.start_ns,status=excluded.status,purpose=excluded.purpose,kind=excluded.kind,model=CASE WHEN excluded.model='' THEN obs_traces.model ELSE excluded.model END,agent_id=excluded.agent_id,run_id=excluded.run_id,turn_id=excluded.turn_id,conversation_id=excluded.conversation_id,value_json=excluded.value_json`, tr.TraceID, tr.StartTime.UnixNano(), tr.Status, tr.Purpose, tr.Kind, model, tr.AgentID, tr.RunID, tr.TurnID, tr.ConversationID, string(traceJSON)); err != nil {
		return err
	}
	if f.Type == "span.ended" {
		for _, point := range measurements(r) {
			if err := s.addMetric(ctx, tx, point); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) purge(scope Scope) error {
	if s.db == nil {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	clause, args := scopeClause(scope)
	if clause == "" {
		return errors.New("清理范围不能为空")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 内存缺口最多 4096 条，只保留本次清理命中的 ID，提交后再移除。
	s.mu.RLock()
	knownGaps := make(map[string]struct{}, len(s.gapTraceIDs))
	for id := range s.gapTraceIDs {
		knownGaps[id] = struct{}{}
	}
	s.mu.RUnlock()
	forgotten := []string{}
	if len(knownGaps) > 0 {
		rows, err := tx.QueryContext(ctx, "SELECT trace_id FROM obs_traces WHERE "+clause, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			if _, ok := knownGaps[id]; ok {
				forgotten = append(forgotten, id)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	for _, table := range []string{"obs_details", "obs_spans", "obs_facts"} {
		if _, err = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE trace_id IN (SELECT trace_id FROM obs_traces WHERE "+clause+")", args...); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM obs_metadata WHERE key IN (SELECT 'gap:' || trace_id FROM obs_traces WHERE "+clause+")", args...); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM obs_traces WHERE "+clause, args...); err != nil {
		return err
	}
	if err = tx.Commit(); err == nil {
		s.forgetTraceGaps(forgotten)
		s.notify()
	}
	return err
}
func scopeClause(scope Scope) (string, []any) {
	parts := []string{}
	args := []any{}
	if scope.RunID != "" {
		parts = append(parts, "run_id=?")
		args = append(args, scope.RunID)
	}
	if scope.TurnID != "" {
		parts = append(parts, "turn_id=?")
		args = append(args, scope.TurnID)
	}
	if scope.ConversationID != "" {
		parts = append(parts, "conversation_id=?")
		args = append(args, scope.ConversationID)
	}
	return strings.Join(parts, " AND "), args
}

var errStorageCapacity = errors.New("诊断存储空间已达上限，暂停保存新记录")

type storagePageReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// logicalStorageBytes 读取页管理元数据，不扫描日志、详情或指标正文。物理文件及 WAL 由 Status 单独报告。
func logicalStorageBytes(ctx context.Context, reader storagePageReader) (int64, error) {
	var pages, free, pageSize int64
	for _, query := range []struct {
		sql    string
		target *int64
	}{{"PRAGMA page_count", &pages}, {"PRAGMA freelist_count", &free}, {"PRAGMA page_size", &pageSize}} {
		if err := reader.QueryRowContext(ctx, query.sql).Scan(query.target); err != nil {
			return 0, err
		}
	}
	return max(0, pages-free) * pageSize, nil
}

func (s *Service) ensureStorageCapacity(ctx context.Context, reserve int64) error {
	limit := int64(s.config.MaxStorageMiB) << 20
	if reserve >= limit {
		return errStorageCapacity
	}
	used, err := logicalStorageBytes(ctx, s.db)
	if err != nil {
		return err
	}
	if used+reserve <= limit {
		return nil
	}
	cleanupCtx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	err = s.cleanupWithin(cleanupCtx, limit-reserve)
	cancel()
	if err != nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		return err
	}
	used, err = logicalStorageBytes(ctx, s.db)
	if err != nil {
		return err
	}
	if used+reserve > limit {
		return errStorageCapacity
	}
	return nil
}

func (s *Service) cleanup() error {
	if s.db == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	err := s.cleanupWithin(ctx, int64(s.config.MaxStorageMiB)<<20)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil
	}
	return err
}

// cleanupWithin 每次只处理有界小批；空间不足时先舍弃已结束任务的详情和历史记录，保留活动任务。
func (s *Service) cleanupWithin(ctx context.Context, target int64) error {
	now := time.Now().UTC()
	if err := s.cleanupExpiredGaps(ctx, now.AddDate(0, 0, -s.config.TraceRetentionDays).UnixNano()); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM obs_details WHERE rowid IN (SELECT rowid FROM obs_details WHERE expires_ns<? ORDER BY expires_ns LIMIT 256)", now.UnixNano()); err != nil {
		return err
	}
	for range 16 {
		var id string
		err := s.db.QueryRowContext(ctx, "SELECT trace_id FROM obs_traces WHERE status!='running' AND start_ns<? ORDER BY start_ns LIMIT 1", now.AddDate(0, 0, -s.config.TraceRetentionDays).UnixNano()).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		if err := s.deleteTrace(ctx, id); err != nil {
			return err
		}
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM obs_metric_buckets WHERE rowid IN (SELECT rowid FROM obs_metric_buckets WHERE bucket_ns<? ORDER BY bucket_ns LIMIT 512)", now.AddDate(0, 0, -s.config.MetricRetentionDays).UnixNano()); err != nil {
		return err
	}
	for range 32 {
		used, err := logicalStorageBytes(ctx, s.db)
		if err != nil {
			return err
		}
		if used <= target {
			break
		}
		result, err := s.db.ExecContext(ctx, `DELETE FROM obs_details WHERE rowid IN (SELECT d.rowid FROM obs_details d JOIN obs_traces t ON t.trace_id=d.trace_id WHERE t.status!='running' ORDER BY d.expires_ns LIMIT 64)`)
		if err != nil {
			return err
		}
		removed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if removed > 0 {
			continue
		}
		var id string
		err = s.db.QueryRowContext(ctx, "SELECT trace_id FROM obs_traces WHERE status!='running' ORDER BY start_ns LIMIT 1").Scan(&id)
		if err == nil {
			if err := s.deleteTrace(ctx, id); err != nil {
				return err
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		result, err = s.db.ExecContext(ctx, "DELETE FROM obs_metric_buckets WHERE rowid IN (SELECT rowid FROM obs_metric_buckets ORDER BY bucket_ns LIMIT 512)")
		if err != nil {
			return err
		}
		removed, err = result.RowsAffected()
		if err != nil {
			return err
		}
		if removed == 0 {
			break
		}
	}
	// 空闲页会被后续写入复用；增量归还页面，避免同步执行全库 VACUUM。
	if _, err := s.db.ExecContext(ctx, "PRAGMA incremental_vacuum(128)"); err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, "PRAGMA wal_checkpoint(PASSIVE)")
	return nil
}

func (s *Service) cleanupExpiredGaps(ctx context.Context, cutoff int64) error {
	// 没有对应 Trace 的旧缺口只保留一个 Trace 窗口；现存 Trace 的标记由 Trace 删除事务负责。
	rows, err := s.db.QueryContext(ctx, `DELETE FROM obs_metadata WHERE key IN (
		SELECT key FROM obs_metadata m WHERE key LIKE 'gap:%' AND CAST(value AS INTEGER)<?
		AND NOT EXISTS (SELECT 1 FROM obs_traces t WHERE t.trace_id=substr(m.key,5)) LIMIT 256
	) RETURNING key`, cutoff)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, strings.TrimPrefix(key, "gap:"))
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	s.forgetTraceGaps(ids)
	// 保守保留可能与现存长任务重叠的范围，不能因为超过常规窗口便抹掉缺口证据。
	_, err = s.db.ExecContext(ctx, `DELETE FROM obs_metadata WHERE key IN (
		SELECT key FROM obs_metadata m WHERE key LIKE 'gap-range:%' AND json_extract(value,'$[1]')<?
		AND NOT EXISTS (SELECT 1 FROM obs_traces t WHERE t.start_ns<=json_extract(m.value,'$[1]')) LIMIT 64
	)`, cutoff)
	return err
}

func (s *Service) deleteTrace(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"obs_details", "obs_spans", "obs_facts", "obs_traces"} {
		if _, err = tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM %s WHERE trace_id=?", table), id); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM obs_metadata WHERE key=?", "gap:"+id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.forgetTraceGaps([]string{id})
	return nil
}

func (s *Service) forgetTraceGaps(ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		delete(s.gapTraceIDs, id)
	}
}
