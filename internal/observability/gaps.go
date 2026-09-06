package observability

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// noteDropped 使用独立内存状态记录缺口，不尝试再次挤入已满的采集队列。
func (s *Service) noteDropped(item writeItem) {
	s.dropped.Add(1)
	s.mu.Lock()
	if item.traceID != "" {
		if _, ok := s.gapTraceIDs[item.traceID]; !ok {
			if len(s.gapTraceIDs) < 4096 {
				s.gapTraceIDs[item.traceID] = struct{}{}
			} else {
				s.gapAll = true
			}
		}
	} else if item.measurement == nil {
		s.gapAll = true
	}
	s.gapGeneration++
	s.gapLastAt = time.Now().UTC()
	s.mu.Unlock()
	s.notify()
}

// persistGaps 跟随下一次成功事务保存缺口；确认水位必须在事务提交后调用。
func (s *Service) persistGaps(ctx context.Context, tx *sql.Tx) error {
	s.mu.RLock()
	generation := s.gapGeneration
	if generation == s.gapPersisted.Load() {
		s.mu.RUnlock()
		s.gapStaged.Store(generation)
		return nil
	}
	ids := make([]string, 0, len(s.gapTraceIDs))
	for id := range s.gapTraceIDs {
		ids = append(ids, id)
	}
	all := s.gapAll
	last := s.gapLastAt
	s.mu.RUnlock()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO obs_metadata(key,value) VALUES(?,?)", "gap:"+id, strconv.FormatInt(last.UnixNano(), 10)); err != nil {
			return err
		}
	}
	if all {
		data, _ := json.Marshal([]int64{s.started.UnixNano(), last.UnixNano()})
		if _, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO obs_metadata(key,value) VALUES(?,?)", "gap-range:"+strconv.FormatInt(s.started.UnixNano(), 10), string(data)); err != nil {
			return err
		}
	}
	s.gapStaged.Store(generation)
	return nil
}
func (s *Service) confirmPersistedGaps() { s.gapPersisted.Store(s.gapStaged.Load()) }

func (s *Service) traceGaps(ctx context.Context, records []TraceRecord) (map[string]bool, error) {
	result := map[string]bool{}
	if len(records) == 0 {
		return result, nil
	}
	args := make([]any, 0, len(records))
	marks := make([]string, 0, len(records))
	s.mu.RLock()
	for _, r := range records {
		_, known := s.gapTraceIDs[r.TraceID]
		end := time.Now()
		if r.EndTime != nil {
			end = *r.EndTime
		}
		result[r.TraceID] = known || (s.gapAll && !r.StartTime.After(s.gapLastAt) && !end.Before(s.started))
		args = append(args, "gap:"+r.TraceID)
		marks = append(marks, "?")
	}
	s.mu.RUnlock()
	rows, err := s.db.QueryContext(ctx, "SELECT key FROM obs_metadata WHERE key IN ("+strings.Join(marks, ",")+")", args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			rows.Close()
			return nil, err
		}
		result[strings.TrimPrefix(key, "gap:")] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = s.db.QueryContext(ctx, "SELECT value FROM obs_metadata WHERE key LIKE 'gap-range:%'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var bounds []int64
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(raw), &bounds) != nil || len(bounds) != 2 {
			continue
		}
		for _, r := range records {
			end := time.Now().UnixNano()
			if r.EndTime != nil {
				end = r.EndTime.UnixNano()
			}
			if r.StartTime.UnixNano() <= bounds[1] && end >= bounds[0] {
				result[r.TraceID] = true
			}
		}
	}
	return result, rows.Err()
}
