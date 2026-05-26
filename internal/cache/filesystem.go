package cache

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"go.uber.org/zap"

	"github.com/zukadong/olah-go/internal/model"
	"github.com/zukadong/olah-go/pkg/config"
)

// FileSystemCache implements Cache using the local filesystem.
type FileSystemCache struct {
	rootPath string
	mu       sync.RWMutex
}

// NewFileSystemCache creates a new filesystem-based cache.
func NewFileSystemCache(cfg *config.Config) *FileSystemCache {
	return &FileSystemCache{
		rootPath: cfg.Cache.RootPath,
	}
}

func (c *FileSystemCache) Exist(repoType, orgRepo, filePath, commit, etag string) bool {
	absPath := c.filePath(repoType, orgRepo, filePath, commit)
	etagPath := absPath + ".etag"

	if _, err := os.Stat(absPath); err != nil {
		return false
	}

	buf, err := os.ReadFile(etagPath)
	if err != nil {
		return false
	}

	return strings.TrimSpace(string(buf)) == etag
}

func (c *FileSystemCache) Read(repoType, orgRepo, filePath, commit string, offset, size int64) (io.ReadCloser, error) {
	absPath := c.filePath(repoType, orgRepo, filePath, commit)

	file, err := os.Open(absPath)
	if err != nil {
		return nil, fmt.Errorf("open cached file: %w", err)
	}

	if offset > 0 {
		if _, err = file.Seek(offset, io.SeekStart); err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("seek cached file: %w", err)
		}
	}

	if size > 0 {
		return &limitedReadCloser{Reader: io.LimitReader(file, size), Closer: file}, nil
	}

	return file, nil
}

func (c *FileSystemCache) Write(repoType, orgRepo, filePath, commit, etag string, content io.Reader, totalSize int64) error {
	absPath := c.filePath(repoType, orgRepo, filePath, commit)

	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create cache dir: %w", err)
	}

	tmpPath := absPath + ".tmp"
	file, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}

	_, err = io.Copy(file, content)
	_ = file.Close()
	if err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write cache file: %w", err)
	}

	if err = os.Rename(tmpPath, absPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename cache file: %w", err)
	}

	etagPath := absPath + ".etag"
	if err = os.WriteFile(etagPath, []byte(etag), 0644); err != nil {
		return fmt.Errorf("write etag file: %w", err)
	}

	return nil
}

func (c *FileSystemCache) GetMetaCache(apiPath string) (*model.CacheContent, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	absPath := filepath.Join(c.rootPath, apiPath)
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, err
	}

	var content model.CacheContent
	if err = json.Unmarshal(data, &content); err != nil {
		return nil, fmt.Errorf("unmarshal meta cache: %w", err)
	}
	content.OriginContent = content.Content

	return &content, nil
}

func (c *FileSystemCache) SetMetaCache(apiPath string, statusCode int, headers map[string]string, content []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	absPath := filepath.Join(c.rootPath, apiPath)
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create meta cache dir: %w", err)
	}

	cacheContent := model.CacheContent{
		StatusCode: statusCode,
		Headers:    headers,
		Content:    content,
	}

	data, err := json.Marshal(cacheContent)
	if err != nil {
		return fmt.Errorf("marshal meta cache: %w", err)
	}

	return os.WriteFile(absPath, data, 0644)
}

func (c *FileSystemCache) UsageSize() (int64, error) {
	var size int64
	err := filepath.WalkDir(c.rootPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			size += info.Size()
		}
		return nil
	})
	return size, err
}

func (c *FileSystemCache) Clean(limit int64, strategy string) error {
	current, err := c.UsageSize()
	if err != nil {
		return fmt.Errorf("get usage size: %w", err)
	}

	if current <= limit {
		return nil
	}

	files := c.collectFiles(strategy)
	sort.Sort(files)

	for _, stat := range files {
		if current <= limit {
			break
		}
		c.removeFile(stat.FilePath)
		current -= stat.Size
		zap.S().Infof("cleaned cache file: %s (size: %d)", stat.FilePath, stat.Size)
	}

	return nil
}

func (c *FileSystemCache) FilePath(repoType, orgRepo, filePath, commit string) string {
	return c.filePath(repoType, orgRepo, filePath, commit)
}

func (c *FileSystemCache) filePath(repoType, orgRepo, filePath, commit string) string {
	return filepath.Join(c.rootPath, "files", repoType, orgRepo, "resolve", commit, filePath)
}

func (c *FileSystemCache) collectFiles(strategy string) model.FileStats {
	var files model.FileStats
	filesDir := filepath.Join(c.rootPath, "files")

	_ = filepath.WalkDir(filesDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name := d.Name()
		if strings.HasSuffix(name, ".etag") || strings.Contains(name, ".tmp") {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}

		stat := &model.FileStat{
			FilePath: path,
			Size:     info.Size(),
			MTime:    info.ModTime().Unix(),
		}

		switch strings.ToUpper(strategy) {
		case model.CleanStrategyLargeFirst:
			// For LARGE_FIRST, we'll sort by size descending (handled by sort)
		default:
			// LRU and FIFO use time-based sorting
		}

		files = append(files, stat)
		return nil
	})

	return files
}

func (c *FileSystemCache) removeFile(filePath string) {
	_ = os.Remove(filePath + ".etag")
	_ = os.Remove(filePath)
}

// limitedReadCloser wraps a LimitReader with a Closer.
type limitedReadCloser struct {
	io.Reader
	io.Closer
}
