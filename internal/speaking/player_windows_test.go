//go:build windows

package speaking

import (
	"context"
	"errors"
	"testing"

	"nocode_go/internal/audioio"
)

func newTestWASAPISession(ctx context.Context) *wasapiOutputSession {
	runCtx, cancel := context.WithCancel(ctx)
	return &wasapiOutputSession{
		ctx:    runCtx,
		cancel: cancel,
		writes: make(chan wasapiWriteRequest),
		ready:  make(chan error, 1),
		done:   make(chan struct{}),
	}
}

func TestDefaultOutputPlayerUsesWASAPIOnWindows(t *testing.T) {
	if _, ok := defaultOutputPlayer().(WASAPIPlayer); !ok {
		t.Fatalf("default output player = %T", defaultOutputPlayer())
	}
}

func TestWASAPISessionWritesAndCloses(t *testing.T) {
	session := newTestWASAPISession(context.Background())
	var received []byte
	session.renderFn = func(audioio.ResolvedOutput) error {
		session.ready <- nil
		for request := range session.writes {
			received = append(received, request.data...)
			request.reply <- nil
		}
		return nil
	}
	go session.run(audioio.ResolvedOutput{})
	if err := <-session.ready; err != nil {
		t.Fatal(err)
	}
	if err := session.Write([]byte{1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	if err := session.CloseInput(); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(); err != nil {
		t.Fatal(err)
	}
	if string(received) != string([]byte{1, 2, 3, 4}) {
		t.Fatalf("received = %v", received)
	}
}

func TestWASAPISessionCancellationUnblocksWrite(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	session := newTestWASAPISession(ctx)
	session.renderFn = func(audioio.ResolvedOutput) error {
		session.ready <- nil
		<-session.ctx.Done()
		return session.ctx.Err()
	}
	go session.run(audioio.ResolvedOutput{})
	if err := <-session.ready; err != nil {
		t.Fatal(err)
	}
	writeResult := make(chan error, 1)
	go func() {
		writeResult <- session.Write([]byte{1, 2})
	}()
	cancel()
	if err := <-writeResult; !errors.Is(err, context.Canceled) {
		t.Fatalf("Write() error = %v", err)
	}
	if err := session.Wait(); !errors.Is(err, context.Canceled) {
		t.Fatalf("Wait() error = %v", err)
	}
}

func TestWASAPISessionReportsDeviceInvalidation(t *testing.T) {
	deviceInvalidated := errors.New("device invalidated")
	session := newTestWASAPISession(context.Background())
	session.renderFn = func(audioio.ResolvedOutput) error {
		session.ready <- nil
		return deviceInvalidated
	}
	go session.run(audioio.ResolvedOutput{})
	if err := <-session.ready; err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(); !errors.Is(err, deviceInvalidated) {
		t.Fatalf("Wait() error = %v", err)
	}
}
