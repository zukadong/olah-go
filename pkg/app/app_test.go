package app

import (
	"context"
	"testing"
	"time"
)

type mockServer struct {
	started bool
	stopped bool
}

func (m *mockServer) Start(ctx context.Context) error {
	m.started = true
	<-ctx.Done()
	return nil
}

func (m *mockServer) Stop(ctx context.Context) error {
	m.stopped = true
	return nil
}

func TestNew(t *testing.T) {
	srv := &mockServer{}
	a := New(
		WithServers(srv),
		WithStopTimeout(5*time.Second),
	)

	if a == nil {
		t.Fatal("expected non-nil App")
	}
	if len(a.servers) != 1 {
		t.Errorf("expected 1 server, got %d", len(a.servers))
	}
	if a.stopTimeout != 5*time.Second {
		t.Errorf("expected 5s timeout, got %v", a.stopTimeout)
	}
}

func TestStop(t *testing.T) {
	srv := &mockServer{}
	a := New(WithServers(srv))

	// Start in background
	go func() {
		_ = a.Run()
	}()

	// Give it time to start
	time.Sleep(100 * time.Millisecond)

	err := a.Stop()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	time.Sleep(100 * time.Millisecond)
	if !srv.stopped {
		t.Error("expected server to be stopped")
	}
}
