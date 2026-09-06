package api

import (
	"context"

	"nocode_go/internal/domain"
	"nocode_go/internal/observability"
)

// SetLifecycleContext 设置后续运行的进程级取消信号；单个 HTTP 请求结束不会取消运行。
func (s *Server) SetLifecycleContext(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	s.lifecycleContext = ctx
	s.mu.Unlock()
}

func (s *Server) startManagedRun(runID domain.ID, origin domain.TraceOrigin, work func(context.Context)) bool {
	s.mu.Lock()
	base := s.lifecycleContext
	if base == nil {
		base = context.Background()
	}
	if s.shuttingDown || base.Err() != nil {
		s.mu.Unlock()
		return false
	}
	if s.runCancels[runID] != nil {
		s.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(base)
	ctx = observability.ContextWithTraceparent(ctx, origin.Traceparent)
	if s.runCancels == nil {
		s.runCancels = make(map[domain.ID]context.CancelFunc)
	}
	s.runCancels[runID] = cancel
	s.runWorkers.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.runWorkers.Done()
		defer s.clearRunCancel(runID)
		defer cancel()
		work(ctx)
	}()
	return true
}

func (s *Server) wakeNextTurnWhileRunning(conversationID domain.ID, agentID string) {
	s.mu.Lock()
	stopping := s.shuttingDown || (s.lifecycleContext != nil && s.lifecycleContext.Err() != nil)
	s.mu.Unlock()
	if !stopping && s.gateway != nil {
		s.gateway.WakeNextTurn(conversationID, agentID)
	}
}

// ShutdownTrackedRuns 先阻止新增工作，再取消并在调用方期限内等待运行终态处理。
func (s *Server) ShutdownTrackedRuns(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	s.shuttingDown = true
	cancels := make([]context.CancelFunc, 0, len(s.runCancels))
	for _, cancel := range s.runCancels {
		cancels = append(cancels, cancel)
	}
	s.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	done := make(chan struct{})
	go func() { s.runWorkers.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) getRunCancel(runID domain.ID) context.CancelFunc {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runCancels[runID]
}

func (s *Server) clearRunCancel(runID domain.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.runCancels, runID)
}
