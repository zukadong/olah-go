package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
)

// Server defines the interface for startable/stoppable servers.
type Server interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// Option configures the App.
type Option func(*App)

// App manages the application lifecycle including servers and graceful shutdown.
type App struct {
	servers     []Server
	stopTimeout time.Duration
	ctx         context.Context
	cancel      context.CancelFunc
}

// New creates a new App with the given options.
func New(opts ...Option) *App {
	a := &App{
		stopTimeout: 10 * time.Second,
	}
	for _, opt := range opts {
		opt(a)
	}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	return a
}

// WithServers adds servers to the app.
func WithServers(servers ...Server) Option {
	return func(a *App) {
		a.servers = append(a.servers, servers...)
	}
}

// WithStopTimeout sets the graceful shutdown timeout.
func WithStopTimeout(d time.Duration) Option {
	return func(a *App) {
		a.stopTimeout = d
	}
}

// Run starts all servers and blocks until a shutdown signal is received.
func (a *App) Run() error {
	eg, ctx := errgroup.WithContext(a.ctx)
	wg := sync.WaitGroup{}

	for _, srv := range a.servers {
		srv := srv
		wg.Add(1)
		eg.Go(func() error {
			wg.Done()
			return srv.Start(ctx)
		})
	}
	wg.Wait()

	// Listen for OS signals
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGINT)
	eg.Go(func() error {
		select {
		case <-ctx.Done():
			return nil
		case <-c:
			return a.Stop()
		}
	})

	if err := eg.Wait(); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Stop gracefully shuts down all servers.
func (a *App) Stop() error {
	zap.S().Info("shutting down application...")
	if a.cancel != nil {
		a.cancel()
	}

	ctx, cancel := context.WithTimeout(context.Background(), a.stopTimeout)
	defer cancel()

	var lastErr error
	for _, srv := range a.servers {
		if err := srv.Stop(ctx); err != nil {
			zap.S().Errorf("server stop error: %v", err)
			lastErr = err
		}
	}
	return lastErr
}
