package observability

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type pageCursor struct {
	Time int64  `json:"t"`
	ID   string `json:"i"`
}

func encodeCursor(t time.Time, id string) string {
	data, _ := json.Marshal(pageCursor{t.UnixNano(), id})
	return base64.RawURLEncoding.EncodeToString(data)
}
func decodeCursor(value string) (pageCursor, error) {
	var c pageCursor
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return c, errors.New("无效分页游标")
	}
	err = json.Unmarshal(raw, &c)
	if err != nil || c.ID == "" {
		return c, errors.New("无效分页游标")
	}
	return c, nil
}
func boundedLimit(n int) int {
	if n <= 0 {
		return 100
	}
	if n > 500 {
		return 500
	}
	return n
}
func (s *Service) ready() error {
	if s == nil || s.db == nil || !s.config.Enabled || s.closed.Load() {
		return ErrUnavailable
	}
	return nil
}

func (s *Service) QueryTraces(ctx context.Context, f TraceFilter) (TracePage, error) {
	page := TracePage{Traces: []TraceRecord{}}
	if err := s.ready(); err != nil {
		return page, err
	}
	where := []string{"1=1"}
	args := []any{}
	if !f.From.IsZero() {
		where = append(where, "start_ns>=?")
		args = append(args, f.From.UnixNano())
	}
	if !f.To.IsZero() {
		where = append(where, "start_ns<?")
		args = append(args, f.To.UnixNano())
	}
	if f.Kind == "execution" {
		where = append(where, "kind!='http'")
		f.Kind = ""
	}
	for _, filter := range []struct{ k, v string }{{"status", f.Status}, {"purpose", f.Purpose}, {"model", f.Model}, {"agent_id", f.AgentID}, {"run_id", f.RunID}, {"conversation_id", f.ConversationID}, {"kind", f.Kind}} {
		if filter.v != "" {
			where = append(where, filter.k+"=?")
			args = append(args, filter.v)
		}
	}
	if f.Cursor != "" {
		c, err := decodeCursor(f.Cursor)
		if err != nil {
			return page, err
		}
		where = append(where, "(start_ns<? OR (start_ns=? AND trace_id<?))")
		args = append(args, c.Time, c.Time, c.ID)
	}
	limit := boundedLimit(f.Limit)
	args = append(args, limit+1)
	rows, err := s.db.QueryContext(ctx, "SELECT value_json FROM obs_traces WHERE "+strings.Join(where, " AND ")+" ORDER BY start_ns DESC,trace_id DESC LIMIT ?", args...)
	if err != nil {
		return page, err
	}
	candidates := []TraceRecord{}
	scopes := []Scope{}
	for rows.Next() {
		var raw []byte
		var r TraceRecord
		if err = rows.Scan(&raw); err == nil {
			err = json.Unmarshal(raw, &r)
		}
		if err != nil {
			rows.Close()
			return page, err
		}
		candidates = append(candidates, r)
		scopes = append(scopes, r.Scope)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return page, err
	}
	visible, err := s.visible(ctx, scopes)
	if err != nil {
		return page, err
	}
	if len(candidates) > limit {
		last := candidates[limit-1]
		page.NextCursor = encodeCursor(last.StartTime, last.TraceID)
		candidates = candidates[:limit]
	}
	for _, r := range candidates {
		if visible[r.Scope.Key()] {
			page.Traces = append(page.Traces, r)
		}
	}
	gaps, err := s.traceGaps(ctx, page.Traces)
	if err != nil {
		return TracePage{}, err
	}
	for i := range page.Traces {
		if gaps[page.Traces[i].TraceID] {
			page.Traces[i].Coverage = "partial"
		}
	}
	return page, nil
}

func readTrace(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (TraceRecord, error) {
	var raw []byte
	var r TraceRecord
	err := q.QueryRowContext(ctx, "SELECT value_json FROM obs_traces WHERE trace_id=?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(raw, &r)
	return r, err
}
func (s *Service) traceVisible(ctx context.Context, id string) (TraceRecord, error) {
	if err := s.ready(); err != nil {
		return TraceRecord{}, err
	}
	r, err := readTrace(ctx, s.db, id)
	if err != nil {
		return r, err
	}
	visible, err := s.visible(ctx, []Scope{r.Scope})
	if err != nil {
		return r, err
	}
	if !visible[r.Scope.Key()] {
		return r, ErrNotFound
	}
	return r, nil
}

func (s *Service) Snapshot(ctx context.Context, id string) (TraceSnapshot, error) {
	out := TraceSnapshot{Spans: []SpanRecord{}}
	if err := s.ready(); err != nil {
		return out, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	r, err := readTrace(ctx, tx, id)
	if err != nil {
		return out, err
	}
	out.Trace = r
	out.LastSequence = r.LastSequence
	page, err := readSpans(ctx, tx, id, "", 100)
	if err != nil {
		return out, err
	}
	out.Spans = page.Spans
	out.NextCursor = page.NextCursor
	if err = tx.Commit(); err != nil {
		return out, err
	}
	visible, err := s.visible(ctx, []Scope{r.Scope})
	if err != nil {
		return out, err
	}
	if !visible[r.Scope.Key()] {
		return TraceSnapshot{}, ErrNotFound
	}
	gaps, err := s.traceGaps(ctx, []TraceRecord{r})
	if err != nil {
		return TraceSnapshot{}, err
	}
	if gaps[id] {
		out.Trace.Coverage = "partial"
	}
	return out, nil
}

func readSpans(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, id, after string, limit int) (SpanPage, error) {
	out := SpanPage{Spans: []SpanRecord{}}
	where := "trace_id=?"
	args := []any{id}
	limit = boundedLimit(limit)
	if after != "" {
		cursor, err := decodeCursor(after)
		if err != nil {
			return out, err
		}
		where += " AND (start_ns>? OR (start_ns=? AND span_id>?))"
		args = append(args, cursor.Time, cursor.Time, cursor.ID)
	}
	args = append(args, limit+1)
	rows, err := q.QueryContext(ctx, "SELECT value_json FROM obs_spans WHERE "+where+" ORDER BY start_ns,span_id LIMIT ?", args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var r SpanRecord
		if err = rows.Scan(&raw); err == nil {
			err = json.Unmarshal(raw, &r)
		}
		if err != nil {
			return out, err
		}
		out.Spans = append(out.Spans, r)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if len(out.Spans) > limit {
		last := out.Spans[limit-1]
		out.NextCursor = encodeCursor(last.StartTime, last.SpanID)
		out.Spans = out.Spans[:limit]
	}
	return out, nil
}

func (s *Service) QuerySpans(ctx context.Context, id, after string, limit int) (SpanPage, error) {
	if err := s.ready(); err != nil {
		return SpanPage{}, err
	}
	out, err := readSpans(ctx, s.db, id, after, limit)
	if err != nil {
		return out, err
	}
	_, err = s.traceVisible(ctx, id)
	return out, err
}

func (s *Service) SpanDetail(ctx context.Context, id, spanID string) (SpanDetail, error) {
	out := SpanDetail{Details: []DetailRecord{}}
	if err := s.ready(); err != nil {
		return out, err
	}
	var raw []byte
	err := s.db.QueryRowContext(ctx, "SELECT value_json FROM obs_spans WHERE trace_id=? AND span_id=?", id, spanID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrNotFound
	}
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(raw, &out.Span); err != nil {
		return out, err
	}
	out.DetailStatus = "not_captured"
	if out.Span.Capture == "detail" {
		out.DetailStatus = "pending"
		if time.Now().After(out.Span.DetailExpiresAt) {
			out.DetailStatus = "expired"
		} else {
			rows, err := s.db.QueryContext(ctx, "SELECT value_json FROM obs_details WHERE trace_id=? AND span_id=? AND expires_ns>? ORDER BY kind", id, spanID, time.Now().UnixNano())
			if err != nil {
				return out, err
			}
			for rows.Next() {
				var data []byte
				var detail DetailRecord
				if err = rows.Scan(&data); err == nil {
					err = json.Unmarshal(data, &detail)
				}
				if err != nil {
					rows.Close()
					return out, err
				}
				out.Details = append(out.Details, detail)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return out, err
			}
			if len(out.Details) > 0 {
				out.DetailStatus = "available"
			} else if out.Span.Status != "running" {
				out.DetailStatus = "unavailable"
			}
		}
	}
	_, err = s.traceVisible(ctx, id)
	if err != nil {
		return SpanDetail{}, err
	}
	return out, nil
}

func (s *Service) Events(ctx context.Context, id string, after int64, limit int) (EventPage, error) {
	out := EventPage{Events: []Fact{}, LastSequence: after}
	if err := s.ready(); err != nil {
		return out, err
	}
	limit = boundedLimit(limit)
	if after < 0 {
		return out, errors.New("无效事件游标")
	}
	var min sql.NullInt64
	if err := s.db.QueryRowContext(ctx, "SELECT MIN(sequence) FROM obs_facts WHERE trace_id=?", id).Scan(&min); err != nil {
		return out, err
	}
	if after > 0 && min.Valid && after < min.Int64 {
		if _, err := s.traceVisible(ctx, id); err != nil {
			return out, err
		}
		out.ResetRequired = true
		return out, ErrCursorExpired
	}
	rows, err := s.db.QueryContext(ctx, "SELECT value_json FROM obs_facts WHERE trace_id=? AND sequence>? ORDER BY sequence LIMIT ?", id, after, limit+1)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var raw []byte
		var f Fact
		if err = rows.Scan(&raw); err == nil {
			err = json.Unmarshal(raw, &f)
		}
		if err != nil {
			rows.Close()
			return out, err
		}
		out.Events = append(out.Events, f)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(out.Events) > limit {
		out.HasMore = true
		out.Events = out.Events[:limit]
	}
	if len(out.Events) > 0 {
		out.LastSequence = out.Events[len(out.Events)-1].Sequence
	}
	if _, err = s.traceVisible(ctx, id); err != nil {
		return EventPage{}, err
	}
	return out, nil
}
