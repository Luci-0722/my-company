package observability

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMetricDimensionsBudgetSurvivesRestart(t *testing.T) {
	config := DefaultConfig(filepath.Join(t.TempDir(), "observability.db"))
	s, err := NewService(config)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := range 1000 {
		dims, _ := json.Marshal(map[string]string{"model": fmt.Sprintf("fixture-%04d", i)})
		if _, err := tx.Exec("INSERT INTO obs_metric_buckets VALUES(?,?,?,?,?,?,?)", time.Now().UTC().Truncate(time.Minute).UnixNano(), "nocode.llm.calls", "{call}", string(dims), 1, 1, "[]"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = NewService(config)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := s.boundedDimensions("nocode.llm.calls", map[string]string{"model": "fixture-0000"}); got["model"] != "fixture-0000" {
		t.Fatalf("已存在维度丢失=%v", got)
	}
	if got := s.boundedDimensions("nocode.llm.calls", map[string]string{"model": "new-after-restart"}); got["overflow"] != "true" {
		t.Fatalf("重启绕过维度预算=%v", got)
	}
}

func TestMetricsRejectsOversizedSeriesWithoutPartialSuccess(t *testing.T) {
	s := newTestService(t)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := range 513 {
		dims, _ := json.Marshal(map[string]string{"model": fmt.Sprintf("fixture-%04d", i)})
		if _, err := tx.Exec("INSERT INTO obs_metric_buckets VALUES(?,?,?,?,?,?,?)", time.Now().UTC().Truncate(time.Minute).UnixNano(), "nocode.llm.calls", "{call}", string(dims), 1, 1, "[]"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	data, err := s.Metrics(context.Background(), MetricFilter{GroupBy: "model"})
	if err == nil || !strings.Contains(err.Error(), "分组过多") || len(data.Series) != 0 {
		t.Fatalf("不能静默返回不完整数据: %+v err=%v", data, err)
	}
	data, err = s.Metrics(context.Background(), MetricFilter{})
	if err != nil || len(data.Series) != 1 || data.Series[0].Points[0].Value != 513 {
		t.Fatalf("无分组仍应可查: %+v err=%v", data, err)
	}
}
