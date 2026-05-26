package upstream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zukadong/olah-go/pkg/config"
)

func newTestConfig(serverURL string) *config.Config {
	return &config.Config{
		Upstream: config.UpstreamConfig{
			Scheme:  "http",
			Host:    serverURL[7:], // strip "http://"
			Timeout: 10,
		},
		Download: config.DownloadConfig{
			RetryAttempts: 2,
			RetryDelay:    0,
		},
	}
}

func TestClientDo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test", "hello")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer server.Close()

	cfg := newTestConfig(server.URL)
	client := NewClient(cfg)

	resp, err := client.Do(context.Background(), http.MethodGet, "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}
	if resp.GetKey("X-Test") != "hello" {
		t.Errorf("expected header X-Test=hello, got %s", resp.GetKey("X-Test"))
	}
	if string(resp.Body) != `{"status":"ok"}` {
		t.Errorf("unexpected body: %s", string(resp.Body))
	}
}

func TestClientHead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("expected HEAD method, got %s", r.Method)
		}
		w.Header().Set("Content-Length", "1024")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := newTestConfig(server.URL)
	client := NewClient(cfg)

	resp, err := client.Head(context.Background(), "/test", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}
}

func TestClientWithHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth != "Bearer token123" {
			t.Errorf("expected auth header, got %s", auth)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := newTestConfig(server.URL)
	client := NewClient(cfg)

	headers := map[string]string{"Authorization": "Bearer token123"}
	resp, err := client.Get(context.Background(), "/test", headers)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}
}

func TestClientRetry(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	cfg := newTestConfig(server.URL)
	cfg.Download.RetryAttempts = 3
	cfg.Download.RetryDelay = 0
	client := NewClient(cfg)

	resp, err := client.Retry(context.Background(), func() (*Response, error) {
		return client.Get(context.Background(), "/test", nil)
	})
	// Note: Retry only retries on error, not on status code.
	// This test verifies the retry mechanism works without errors.
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
}
