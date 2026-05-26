package config

import (
	"fmt"
	"os"
	"time"

	"github.com/go-playground/validator/v10"
	"gopkg.in/yaml.v3"
)

// Config is the root configuration structure.
type Config struct {
	Server     ServerConfig     `yaml:"server" validate:"required"`
	Upstream   UpstreamConfig   `yaml:"upstream" validate:"required"`
	Download   DownloadConfig   `yaml:"download" validate:"required"`
	Cache      CacheConfig      `yaml:"cache" validate:"required"`
	Redis      RedisConfig      `yaml:"redis"`
	Modelscope ModelscopeConfig `yaml:"modelscope"`
	Log        LogConfig        `yaml:"log"`
}

type ServerConfig struct {
	Host      string `yaml:"host" validate:"required"`
	Port      int    `yaml:"port" validate:"required,min=1,max=65535"`
	Mode      string `yaml:"mode" validate:"oneof=debug release"`
	PProf     bool   `yaml:"pprof"`
	PProfPort int    `yaml:"pprofPort"`
	Metrics   bool   `yaml:"metrics"`
	Online    bool   `yaml:"online"`
}

type UpstreamConfig struct {
	Scheme     string `yaml:"scheme" validate:"oneof=http https"`
	Host       string `yaml:"host" validate:"required"`
	BackupHost string `yaml:"backupHost"`
	Timeout    int    `yaml:"timeout"`
}

type DownloadConfig struct {
	BlockSize      int64 `yaml:"blockSize" validate:"min=1048576,max=134217728"`
	MaxConcurrency int   `yaml:"maxConcurrency" validate:"min=1,max=32"`
	RespChunkSize  int64 `yaml:"respChunkSize" validate:"min=1024,max=8388608"`
	RetryAttempts  int   `yaml:"retryAttempts" validate:"min=1,max=10"`
	RetryDelay     int   `yaml:"retryDelay" validate:"min=0,max=60"`
}

type CacheConfig struct {
	RootPath          string `yaml:"rootPath" validate:"required"`
	DefaultExpiration int    `yaml:"defaultExpiration"`
	CleanupInterval   int    `yaml:"cleanupInterval"`
	SizeLimit         int64  `yaml:"sizeLimit"`
	CleanStrategy     string `yaml:"cleanStrategy" validate:"oneof=LRU FIFO LARGE_FIRST"`
}

type RedisConfig struct {
	Enabled  bool   `yaml:"enabled"`
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type ModelscopeConfig struct {
	Enabled        bool   `yaml:"enabled"`
	OfficialBaseURL string `yaml:"officialBaseURL"`
	ChunkSize      int64  `yaml:"chunkSize"`
	MaxRetry       int    `yaml:"maxRetry"`
	RetryDelay     int    `yaml:"retryDelay"`
}

type LogConfig struct {
	Level      string `yaml:"level" validate:"oneof=debug info warn error"`
	MaxSize    int    `yaml:"maxSize"`
	MaxBackups int    `yaml:"maxBackups"`
	MaxAge     int    `yaml:"maxAge"`
	Compress   bool   `yaml:"compress"`
}

// Addr returns the server listen address.
func (c *Config) Addr() string {
	return fmt.Sprintf("%s:%d", c.Server.Host, c.Server.Port)
}

// UpstreamBaseURL returns the full upstream base URL.
func (c *Config) UpstreamBaseURL() string {
	return fmt.Sprintf("%s://%s", c.Upstream.Scheme, c.Upstream.Host)
}

// BackupUpstreamBaseURL returns the backup upstream base URL.
func (c *Config) BackupUpstreamBaseURL() string {
	if c.Upstream.BackupHost == "" {
		return c.UpstreamBaseURL()
	}
	return fmt.Sprintf("%s://%s", c.Upstream.Scheme, c.Upstream.BackupHost)
}

// UpstreamTimeout returns the upstream request timeout duration.
func (c *Config) UpstreamTimeout() time.Duration {
	if c.Upstream.Timeout <= 0 {
		return 0
	}
	return time.Duration(c.Upstream.Timeout) * time.Second
}

// CacheExpiration returns the cache default expiration duration.
func (c *Config) CacheExpiration() time.Duration {
	if c.Cache.DefaultExpiration <= 0 {
		return 30 * time.Minute
	}
	return time.Duration(c.Cache.DefaultExpiration) * time.Minute
}

// CacheCleanupInterval returns the cache cleanup interval duration.
func (c *Config) CacheCleanupInterval() time.Duration {
	if c.Cache.CleanupInterval <= 0 {
		return 60 * time.Minute
	}
	return time.Duration(c.Cache.CleanupInterval) * time.Minute
}

// SetDefaults fills in default values for zero-value fields.
func (c *Config) SetDefaults() {
	if c.Server.Port == 0 {
		c.Server.Port = 8080
	}
	if c.Server.Host == "" {
		c.Server.Host = "0.0.0.0"
	}
	if c.Server.Mode == "" {
		c.Server.Mode = "release"
	}
	if c.Server.PProfPort == 0 {
		c.Server.PProfPort = 6060
	}
	if c.Upstream.Scheme == "" {
		c.Upstream.Scheme = "https"
	}
	if c.Upstream.Host == "" {
		c.Upstream.Host = "huggingface.co"
	}
	if c.Download.BlockSize == 0 {
		c.Download.BlockSize = 8388608
	}
	if c.Download.MaxConcurrency == 0 {
		c.Download.MaxConcurrency = 8
	}
	if c.Download.RespChunkSize == 0 {
		c.Download.RespChunkSize = 4096
	}
	if c.Download.RetryAttempts == 0 {
		c.Download.RetryAttempts = 3
	}
	if c.Download.RetryDelay == 0 {
		c.Download.RetryDelay = 1
	}
	if c.Cache.RootPath == "" {
		c.Cache.RootPath = "./repos"
	}
	if c.Cache.CleanStrategy == "" {
		c.Cache.CleanStrategy = "LRU"
	}
	if c.Log.Level == "" {
		c.Log.Level = "info"
	}
	if c.Log.MaxSize == 0 {
		c.Log.MaxSize = 20
	}
	if c.Log.MaxBackups == 0 {
		c.Log.MaxBackups = 10
	}
	if c.Log.MaxAge == 0 {
		c.Log.MaxAge = 90
	}
	if c.Modelscope.OfficialBaseURL == "" {
		c.Modelscope.OfficialBaseURL = "https://www.modelscope.cn"
	}
	if c.Modelscope.ChunkSize == 0 {
		c.Modelscope.ChunkSize = 8388608
	}
	if c.Modelscope.MaxRetry == 0 {
		c.Modelscope.MaxRetry = 5
	}
	if c.Modelscope.RetryDelay == 0 {
		c.Modelscope.RetryDelay = 3
	}
}

// Load reads and parses a YAML config file, validates it, and returns the Config.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	var cfg Config
	if err = yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config file: %w", err)
	}

	cfg.SetDefaults()

	validate := validator.New()
	if err = validate.Struct(&cfg); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}

	return &cfg, nil
}
