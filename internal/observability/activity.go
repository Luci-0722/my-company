package observability

import (
	"sync"
	"time"
)

func (s *Service) adjustActive(kind string, delta int64) {
	switch kind {
	case "run":
		s.activeRuns.Add(delta)
	case "model":
		s.activeModels.Add(delta)
	case "tool_execute":
		s.activeTools.Add(delta)
	}
}

// TrackStream 将 SSE/WS 的连接数和连接寿命独立计量，不能污染普通 HTTP 请求分位数。
func (s *Service) TrackStream() func() {
	if s == nil || !s.config.Enabled || s.closed.Load() {
		return func() {}
	}
	s.activeStreams.Add(1)
	started := time.Now()
	var once sync.Once
	return func() {
		defer s.recoverObservation()
		once.Do(func() {
			s.activeStreams.Add(-1)
			point := measurement{"nocode.http.stream.duration", "s", map[string]string{}, time.Since(started).Seconds(), true, time.Now().UTC()}
			s.recordMeasurement(point)
			s.enqueue(writeItem{measurement: &point})
		})
	}
}
