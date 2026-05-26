package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSetDefaults(t *testing.T) {
	cfg := &Config{}
	cfg.SetDefaults()

	if cfg.Server.Port != 8080 {
		t.Errorf("expected default port 8080, got %d", cfg.Server.Port)
	}
	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("expected default host 0.0.0.0, got %s", cfg.Server.Host)
	}
	if cfg.Server.Mode != "release" {
		t.Errorf("expected default mode release, got %s", cfg.Server.Mode)
	}
	if cfg.Upstream.Scheme != "https" {
		t.Errorf("expected default scheme https, got %s", cfg.Upstream.Scheme)
	}
	if cfg.Upstream.Host != "huggingface.co" {
		t.Errorf("expected default upstream host huggingface.co, got %s", cfg.Upstream.Host)
	}
	if cfg.Download.BlockSize != 8388608 {
		t.Errorf("expected default block size 8388608, got %d", cfg.Download.BlockSize)
	}
	if cfg.Download.MaxConcurrency != 8 {
		t.Errorf("expected default max concurrency 8, got %d", cfg.Download.MaxConcurrency)
	}
	if cfg.Cache.RootPath != "./repos" {
		t.Errorf("expected default root path ./repos, got %s", cfg.Cache.RootPath)
	}
	if cfg.Cache.CleanStrategy != "LRU" {
		t.Errorf("expected default clean strategy LRU, got %s", cfg.Cache.CleanStrategy)
	}
	if cfg.Log.Level != "info" {
		t.Errorf("expected default log level info, got %s", cfg.Log.Level)
	}
}

func TestAddr(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{Host: "127.0.0.1", Port: 9090},
	}
	expected := "127.0.0.1:9090"
	if cfg.Addr() != expected {
		t.Errorf("expected %s, got %s", expected, cfg.Addr())
	}
}

func TestUpstreamBaseURL(t *testing.T) {
	cfg := &Config{
		Upstream: UpstreamConfig{Scheme: "https", Host: "huggingface.co"},
	}
	expected := "https://huggingface.co"
	if cfg.UpstreamBaseURL() != expected {
		t.Errorf("expected %s, got %s", expected, cfg.UpstreamBaseURL())
	}
}

func TestBackupUpstreamBaseURL(t *testing.T) {
	tests := []struct {
		name       string
		cfg        *Config
		expected   string
	}{
		{
			name: "with backup host",
			cfg: &Config{
				Upstream: UpstreamConfig{Scheme: "https", Host: "huggingface.co", BackupHost: "hf-mirror.com"},
			},
			expected: "https://hf-mirror.com",
		},
		{
			name: "without backup host",
			cfg: &Config{
				Upstream: UpstreamConfig{Scheme: "https", Host: "huggingface.co"},
			},
			expected: "https://huggingface.co",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.cfg.BackupUpstreamBaseURL() != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, tt.cfg.BackupUpstreamBaseURL())
			}
		})
	}
}

func TestUpstreamTimeout(t *testing.T) {
	tests := []struct {
		name     string
		timeout  int
		expected time.Duration
	}{
		{"zero timeout", 0, 0},
		{"negative timeout", -1, 0},
		{"30 seconds", 30, 30 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Upstream: UpstreamConfig{Timeout: tt.timeout}}
			if cfg.UpstreamTimeout() != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, cfg.UpstreamTimeout())
			}
		})
	}
}

func TestCacheExpiration(t *testing.T) {
	tests := []struct {
		name       string
		expiration int
		expected   time.Duration
	}{
		{"zero", 0, 30 * time.Minute},
		{"custom", 60, 60 * time.Minute},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{Cache: CacheConfig{DefaultExpiration: tt.expiration}}
			if cfg.CacheExpiration() != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, cfg.CacheExpiration())
			}
		})
	}
}

func TestLoad(t *testing.T) {
	content := `
server:
  host: 0.0.0.0
  port: 8080
  mode: debug
  online: true
upstream:
  scheme: https
  host: huggingface.co
  timeout: 30
download:
  blockSize: 8388608
  maxConcurrency: 8
  respChunkSize: 4096
  retryAttempts: 3
  retryDelay: 1
cache:
  rootPath: ./repos
  cleanStrategy: LRU
log:
  level: info
`
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Server.Port != 8080 {
		t.Errorf("expected port 8080, got %d", cfg.Server.Port)
	}
	if cfg.Upstream.Host != "huggingface.co" {
		t.Errorf("expected host huggingface.co, got %s", cfg.Upstream.Host)
	}
}

func TestLoadInvalidPath(t *testing.T) {
	_, err := Load("/nonexistent/path/config.yaml")
	if err == nil {
		t.Error("expected error for nonexistent file, got nil")
	}
}

func TestLoadInvalidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "bad.yaml")
	if err := os.WriteFile(cfgPath, []byte("{{invalid yaml"), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	_, err := Load(cfgPath)
	if err == nil {
		t.Error("expected error for invalid YAML, got nil")
	}
}
