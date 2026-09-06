package observability

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"
)

// DurationBounds 同时用于本地聚合和 OTel，单位秒；末桶为正无穷。
var DurationBounds = []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30, 60, 120, 300, 600, 1800, 3600, 14400}

type measurement struct {
	name, unit string
	dimensions map[string]string
	value      float64
	histogram  bool
	at         time.Time
}

func stringAttr(attrs map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := attrs[key].(string); ok && v != "" {
			return v
		}
	}
	return ""
}
func numberAttr(attrs map[string]any, key string) (float64, bool) {
	switch v := attrs[key].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case float32:
		return float64(v), true
	}
	return 0, false
}
func boundedPurpose(value string) string {
	switch value {
	case "chat", "compaction", "context_compaction", "internal_compaction", "memory_extract", "memory_extraction", "memory_consolidate", "memory_consolidation", "internal_agent", "self_review", "team_name", "assistant_profile", "model_probe", "http", "reminder", "recovery", "longmemory-phase2":
		return value
	default:
		return "other"
	}
}
func dimensionValue(value string) string {
	if value == "" {
		return "unknown"
	}
	if !identifierPattern.MatchString(value) || safeText(value) != value {
		return "other"
	}
	return value
}
func measurements(r SpanRecord) []measurement {
	if r.EndTime == nil {
		return nil
	}
	dims := map[string]string{"purpose": boundedPurpose(r.Purpose), "status": r.Status}
	prefix := ""
	switch r.Kind {
	case "run":
		prefix = "nocode.run"
	case "model":
		prefix = "nocode.llm"
		dims["provider"] = dimensionValue(stringAttr(r.Attributes, "gen_ai.provider.name", "provider"))
		dims["model"] = dimensionValue(stringAttr(r.Attributes, "gen_ai.request.model", "model"))
	case "tool":
		prefix = "nocode.tool"
		dims["tool"] = dimensionValue(stringAttr(r.Attributes, "nocode.tool_name", "tool_name", "tool"))
	case "tool_execute":
		prefix = "nocode.tool.execution"
		dims["tool"] = dimensionValue(stringAttr(r.Attributes, "nocode.tool_name", "tool_name", "tool"))
	case "permission":
		prefix = "nocode.permission"
	case "retry":
		prefix = "nocode.llm.retry"
	case "compaction":
		prefix = "nocode.compaction"
	case "internal_agent", "memory":
		prefix = "nocode.job"
	case "http":
		prefix = "nocode.http"
		dims = map[string]string{"route": dimensionValue(stringAttr(r.Attributes, "http.route")), "method": dimensionValue(stringAttr(r.Attributes, "http.request.method")), "status": r.Status}
		if route := stringAttr(r.Attributes, "http.route"); routePattern.MatchString(route) {
			dims["route"] = route
		}
	default:
		return nil
	}
	result := []measurement{{prefix + ".calls", "{call}", dims, 1, false, *r.EndTime}}
	if r.DurationMS != nil && r.Status != "interrupted" {
		result = append(result, measurement{prefix + ".duration", "s", dims, *r.DurationMS / 1000, true, *r.EndTime})
	}
	if r.Kind == "run" {
		if n, ok := numberAttr(r.Attributes, "nocode.queue_wait_ms"); ok {
			result = append(result, measurement{"nocode.run.queue.duration", "s", dims, n / 1000, true, *r.EndTime})
		}
		if n, ok := numberAttr(r.Attributes, "nocode.permission_wait_ms"); ok {
			result = append(result, measurement{"nocode.run.permission_wait.duration", "s", dims, n / 1000, true, *r.EndTime})
		}
	}
	if r.Kind == "model" {
		if n, ok := numberAttr(r.Attributes, "nocode.transport_attempts"); ok {
			result = append(result, measurement{"nocode.llm.transport_attempts", "{call}", dims, n, false, *r.EndTime})
		}
		for _, item := range []struct{ key, name string }{{"nocode.first_output_ms", "nocode.llm.first_output.duration"}, {"nocode.first_text_ms", "nocode.llm.first_text.duration"}} {
			if n, ok := numberAttr(r.Attributes, item.key); ok {
				result = append(result, measurement{item.name, "s", dims, n / 1000, true, *r.EndTime})
			}
		}
		if r.Usage != nil {
			known := r.Usage.InputTokens != nil && r.Usage.OutputTokens != nil
			if known {
				result = append(result, measurement{"nocode.llm.usage_known", "{call}", dims, 1, false, *r.EndTime})
			}
			for _, token := range []struct {
				name string
				n    *int64
			}{{"input", r.Usage.InputTokens}, {"output", r.Usage.OutputTokens}, {"cache_read", r.Usage.CacheReadTokens}, {"reasoning", r.Usage.ReasoningTokens}} {
				if token.n != nil && *token.n >= 0 {
					result = append(result, measurement{"nocode.llm.tokens." + token.name, "{token}", dims, float64(*token.n), false, *r.EndTime})
				}
			}
		}
	}
	return result
}

func (s *Service) boundedDimensions(name string, dims map[string]string) map[string]string {
	raw, _ := json.Marshal(dims)
	key := string(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	set := s.metricDimensions[name]
	if set == nil {
		set = map[string]struct{}{}
		s.metricDimensions[name] = set
	}
	if _, ok := set[key]; ok {
		return dims
	}
	if len(set) >= 1000 {
		return map[string]string{"overflow": "true"}
	}
	set[key] = struct{}{}
	return dims
}

// restoreMetricDimensions 从索引恢复维度预算，重启不能绕过上限；不回填旧 Trace 或业务字段。
func (s *Service) restoreMetricDimensions() error {
	rows, err := s.db.Query("SELECT DISTINCT name,dimensions FROM obs_metric_buckets")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name, dimensions string
		if err := rows.Scan(&name, &dimensions); err != nil {
			return err
		}
		if dimensions == `{"overflow":"true"}` {
			continue
		}
		set := s.metricDimensions[name]
		if set == nil {
			set = map[string]struct{}{}
			s.metricDimensions[name] = set
		}
		if len(set) < 1000 {
			set[dimensions] = struct{}{}
		}
	}
	return rows.Err()
}

func (s *Service) addMetric(ctx context.Context, tx *sql.Tx, m measurement) error {
	if math.IsNaN(m.value) || math.IsInf(m.value, 0) {
		return nil
	}
	dims := s.boundedDimensions(m.name, m.dimensions)
	raw, _ := json.Marshal(dims)
	dimensionJSON := string(raw)
	bucket := m.at.UTC().Truncate(time.Minute).UnixNano()
	counts := make([]uint64, len(DurationBounds)+1)
	var previous string
	err := tx.QueryRowContext(ctx, "SELECT buckets FROM obs_metric_buckets WHERE bucket_ns=? AND name=? AND dimensions=?", bucket, m.name, dimensionJSON).Scan(&previous)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if previous != "" {
		if err = json.Unmarshal([]byte(previous), &counts); err != nil {
			return err
		}
	}
	if m.histogram {
		counts[sort.SearchFloat64s(DurationBounds, m.value)]++
	}
	data, _ := json.Marshal(counts)
	_, err = tx.ExecContext(ctx, `INSERT INTO obs_metric_buckets VALUES(?,?,?,?,?,?,?) ON CONFLICT(bucket_ns,name,dimensions) DO UPDATE SET count=obs_metric_buckets.count+1,sum=obs_metric_buckets.sum+excluded.sum,buckets=excluded.buckets`, bucket, m.name, m.unit, dimensionJSON, 1, m.value, string(data))
	return err
}

func percentile(counts []uint64, p float64) *float64 {
	var total uint64
	for _, n := range counts {
		total += n
	}
	if total == 0 {
		return nil
	}
	target := uint64(math.Ceil(float64(total) * p))
	var seen uint64
	for i, n := range counts {
		if seen+n >= target {
			if i >= len(DurationBounds) {
				return nil
			}
			lower := 0.0
			if i > 0 {
				lower = DurationBounds[i-1]
			}
			v := lower + (DurationBounds[i]-lower)*float64(target-seen)/float64(n)
			return &v
		}
		seen += n
	}
	return nil
}

func (s *Service) Metrics(ctx context.Context, filter MetricFilter) (MetricsResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out := MetricsResult{Series: []MetricSeries{}}
	if err := s.ready(); err != nil {
		return out, err
	}
	if filter.To.IsZero() {
		filter.To = time.Now().UTC()
	}
	if filter.From.IsZero() {
		filter.From = filter.To.Add(-24 * time.Hour)
	}
	if !filter.From.Before(filter.To) || filter.To.Sub(filter.From) > 91*24*time.Hour {
		return out, errors.New("指标时间范围必须在 90 天以内")
	}
	if filter.BucketSeconds < 60 {
		filter.BucketSeconds = 60
	}
	if filter.BucketSeconds%60 != 0 {
		return out, errors.New("时间桶必须为整分钟")
	}
	minBucket := int(math.Ceil(filter.To.Sub(filter.From).Seconds()/1000/60)) * 60
	if filter.BucketSeconds < minBucket {
		filter.BucketSeconds = minBucket
	}
	switch filter.GroupBy {
	case "", "purpose", "provider", "model", "tool", "status", "route":
	default:
		return out, errors.New("不支持的指标分组")
	}
	out.From = filter.From
	out.To = filter.To
	out.BucketSeconds = filter.BucketSeconds
	rows, err := s.db.QueryContext(ctx, "SELECT bucket_ns,name,unit,dimensions,count,sum,buckets FROM obs_metric_buckets WHERE bucket_ns>=? AND bucket_ns<? ORDER BY bucket_ns", filter.From.Truncate(time.Minute).UnixNano(), filter.To.UnixNano())
	if err != nil {
		return out, err
	}
	defer rows.Close()
	type aggregate struct {
		series MetricSeries
		points map[int64]*MetricPoint
		counts map[int64][]uint64
	}
	groups := map[string]*aggregate{}
	// 分钟桶会重复相同维度和直方图编码；有界缓存避免 90 天查询逐行复制相同 JSON。
	sources := map[string]map[string]*aggregate{}
	decodedBuckets := map[string][]uint64{}
	cachedSources := 0
	scanned, totalPoints := 0, 0
	var ns, count int64
	var name, unit, dimensions, buckets string
	var sum float64
	for rows.Next() {
		scanned++
		if scanned > 500000 {
			return out, errors.New("指标数据量过大，请缩小时间范围")
		}
		if err = rows.Scan(&ns, &name, &unit, &dimensions, &count, &sum, &buckets); err != nil {
			return out, err
		}
		g := sources[name][dimensions]
		if g == nil {
			dims := map[string]string{}
			if err = json.Unmarshal([]byte(dimensions), &dims); err != nil {
				return out, err
			}
			groupDims := map[string]string{}
			if filter.GroupBy != "" {
				groupDims[filter.GroupBy] = dims[filter.GroupBy]
				if groupDims[filter.GroupBy] == "" {
					groupDims[filter.GroupBy] = "unknown"
				}
			}
			groupJSON, _ := json.Marshal(groupDims)
			key := name + string(groupJSON)
			g = groups[key]
			if g == nil {
				if len(groups) >= 512 {
					return out, errors.New("指标分组过多，请取消分组或缩小时间范围")
				}
				g = &aggregate{series: MetricSeries{Name: name, Unit: unit, Attributes: groupDims, Points: []MetricPoint{}}, points: map[int64]*MetricPoint{}, counts: map[int64][]uint64{}}
				groups[key] = g
			}
			if cachedSources < 4096 {
				if sources[name] == nil {
					sources[name] = map[string]*aggregate{}
				}
				sources[name][dimensions] = g
				cachedSources++
			}
		}
		bucketSeconds := int64(filter.BucketSeconds)
		slot := (ns / int64(time.Second)) / bucketSeconds * bucketSeconds
		point := g.points[slot]
		if point == nil {
			totalPoints++
			if totalPoints > 100000 {
				return out, errors.New("指标结果过大，请加大时间桶或缩小时间范围")
			}
			point = &MetricPoint{Time: time.Unix(slot, 0).UTC()}
			g.points[slot] = point
			g.counts[slot] = make([]uint64, len(DurationBounds)+1)
		}
		point.Count += count
		point.Sum += sum
		bucketCounts, known := decodedBuckets[buckets]
		if !known {
			if err = json.Unmarshal([]byte(buckets), &bucketCounts); err != nil {
				return out, err
			}
			if len(decodedBuckets) < 4096 {
				decodedBuckets[buckets] = bucketCounts
			}
		}
		for i, n := range bucketCounts {
			if i < len(g.counts[slot]) {
				g.counts[slot][i] += n
			}
		}
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		g := groups[key]
		slots := make([]int64, 0, len(g.points))
		for slot := range g.points {
			slots = append(slots, slot)
		}
		sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
		for _, slot := range slots {
			point := g.points[slot]
			point.Value = point.Sum
			if strings.HasSuffix(g.series.Name, ".duration") || strings.HasSuffix(g.series.Name, ".active") || strings.HasPrefix(g.series.Name, "nocode.system.") || strings.HasPrefix(g.series.Name, "nocode.observability.") {
				point.Value = point.Sum / float64(point.Count)
			}
			point.P50 = percentile(g.counts[slot], .5)
			point.P95 = percentile(g.counts[slot], .95)
			g.series.Points = append(g.series.Points, *point)
		}
		out.Series = append(out.Series, g.series)
	}
	return out, nil
}
