package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestShutdownTrackedRunsWaitsForCancellationAndRejectsNewWork(t *testing.T) {
	s := &Server{}
	started := make(chan struct{})
	completed := make(chan struct{})
	if !s.startManagedRun("run-managed", domain.TraceOrigin{}, func(ctx context.Context) { close(started); <-ctx.Done(); close(completed) }) {
		t.Fatal("run did not start")
	}
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.ShutdownTrackedRuns(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-completed:
	default:
		t.Fatal("shutdown returned before worker completed")
	}
	if s.startManagedRun("run-new", domain.TraceOrigin{}, func(context.Context) { t.Error("started after shutdown") }) {
		t.Fatal("shutdown accepted another run")
	}
	if s.getRunCancel("run-managed") != nil {
		t.Fatal("run cancellation registry was not cleared")
	}
}

func TestShutdownTrackedRunsHonorsCallerDeadline(t *testing.T) {
	s := &Server{}
	release := make(chan struct{})
	s.startManagedRun("run-stuck", domain.TraceOrigin{}, func(context.Context) { <-release })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.ShutdownTrackedRuns(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
	close(release)
	if err := s.ShutdownTrackedRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestManagedRunReceivesLifecycleCancellationAndDeduplicatesID(t *testing.T) {
	s := &Server{}
	appCtx, stop := context.WithCancel(context.Background())
	s.SetLifecycleContext(appCtx)
	cancelled := make(chan struct{})
	s.startManagedRun("run-lifecycle", domain.TraceOrigin{}, func(ctx context.Context) { <-ctx.Done(); close(cancelled) })
	if s.startManagedRun("run-lifecycle", domain.TraceOrigin{}, func(context.Context) { t.Error("duplicate execution") }) {
		t.Fatal("duplicate run accepted")
	}
	stop()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("run ignored application cancellation")
	}
	if err := s.ShutdownTrackedRuns(context.Background()); err != nil {
		t.Fatal(err)
	}
}
