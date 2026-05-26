package cache

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/zukadong/olah-go/pkg/config"
)

func newTestCache(t *testing.T) *FileSystemCache {
	t.Helper()
	tmpDir := t.TempDir()
	cfg := &config.Config{
		Cache: config.CacheConfig{RootPath: tmpDir},
	}
	return NewFileSystemCache(cfg)
}

func TestFileSystemCache_WriteAndExist(t *testing.T) {
	c := newTestCache(t)

	content := []byte("hello world")
	err := c.Write("models", "org/repo", "model.bin", "abc123", "etag-1", bytes.NewReader(content), int64(len(content)))
	if err != nil {
		t.Fatalf("Write() error: %v", err)
	}

	if !c.Exist("models", "org/repo", "model.bin", "abc123", "etag-1") {
		t.Error("Exist() returned false, expected true")
	}

	if c.Exist("models", "org/repo", "model.bin", "abc123", "wrong-etag") {
		t.Error("Exist() returned true for wrong etag")
	}
}

func TestFileSystemCache_Read(t *testing.T) {
	c := newTestCache(t)

	content := []byte("0123456789")
	err := c.Write("models", "org/repo", "file.bin", "commit1", "etag-1", bytes.NewReader(content), int64(len(content)))
	if err != nil {
		t.Fatalf("Write() error: %v", err)
	}

	// Read full file
	reader, err := c.Read("models", "org/repo", "file.bin", "commit1", 0, 0)
	if err != nil {
		t.Fatalf("Read() error: %v", err)
	}
	data, _ := io.ReadAll(reader)
	_ = reader.Close()
	if string(data) != "0123456789" {
		t.Errorf("expected full content, got %s", string(data))
	}

	// Read with offset and size
	reader, err = c.Read("models", "org/repo", "file.bin", "commit1", 3, 4)
	if err != nil {
		t.Fatalf("Read() with offset error: %v", err)
	}
	data, _ = io.ReadAll(reader)
	_ = reader.Close()
	if string(data) != "3456" {
		t.Errorf("expected '3456', got '%s'", string(data))
	}
}

func TestFileSystemCache_ReadNonExistent(t *testing.T) {
	c := newTestCache(t)

	_, err := c.Read("models", "org/repo", "nonexistent.bin", "commit1", 0, 0)
	if err == nil {
		t.Error("expected error for non-existent file")
	}
}

func TestFileSystemCache_MetaCache(t *testing.T) {
	c := newTestCache(t)

	headers := map[string]string{"Content-Type": "application/json"}
	content := []byte(`{"sha":"abc123"}`)

	err := c.SetMetaCache("api/models/org/repo/revision/main/meta.json", 200, headers, content)
	if err != nil {
		t.Fatalf("SetMetaCache() error: %v", err)
	}

	cached, err := c.GetMetaCache("api/models/org/repo/revision/main/meta.json")
	if err != nil {
		t.Fatalf("GetMetaCache() error: %v", err)
	}

	if cached.StatusCode != 200 {
		t.Errorf("expected status 200, got %d", cached.StatusCode)
	}
	if string(cached.OriginContent) != string(content) {
		t.Errorf("expected content %s, got %s", string(content), string(cached.OriginContent))
	}
}

func TestFileSystemCache_UsageSize(t *testing.T) {
	c := newTestCache(t)

	content := []byte("hello world")
	_ = c.Write("models", "org/repo", "file1.bin", "commit1", "etag-1", bytes.NewReader(content), int64(len(content)))
	_ = c.Write("models", "org/repo", "file2.bin", "commit1", "etag-2", bytes.NewReader(content), int64(len(content)))

	size, err := c.UsageSize()
	if err != nil {
		t.Fatalf("UsageSize() error: %v", err)
	}

	// At minimum, we should have the content of both files + etag files
	if size < int64(len(content)*2) {
		t.Errorf("expected size >= %d, got %d", len(content)*2, size)
	}
}

func TestFileSystemCache_Clean(t *testing.T) {
	c := newTestCache(t)

	// Write some files
	content := make([]byte, 1000)
	for i := 0; i < 5; i++ {
		name := filepath.Join("file"+string(rune('0'+i))+".bin")
		_ = c.Write("models", "org/repo", name, "commit1", "etag-"+string(rune('0'+i)), bytes.NewReader(content), int64(len(content)))
	}

	// Clean with a very low limit
	err := c.Clean(100, "LRU")
	if err != nil {
		t.Fatalf("Clean() error: %v", err)
	}

	// Verify some files were removed
	size, _ := c.UsageSize()
	if size > 2000 {
		t.Errorf("expected size reduced after clean, got %d", size)
	}
}

func TestFileSystemCache_FilePath(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := &config.Config{
		Cache: config.CacheConfig{RootPath: tmpDir},
	}
	c := NewFileSystemCache(cfg)

	expected := filepath.Join(tmpDir, "files", "models", "org/repo", "resolve", "main", "config.json")
	got := c.FilePath("models", "org/repo", "config.json", "main")
	if got != expected {
		t.Errorf("expected %s, got %s", expected, got)
	}
}

func TestFileSystemCache_ExistNonExistent(t *testing.T) {
	c := newTestCache(t)

	if c.Exist("models", "org/repo", "nonexistent.bin", "commit1", "etag-1") {
		t.Error("Exist() returned true for non-existent file")
	}
}

func TestFileSystemCache_GetMetaCacheNonExistent(t *testing.T) {
	c := newTestCache(t)

	_, err := c.GetMetaCache("nonexistent/path.json")
	if err == nil {
		t.Error("expected error for non-existent meta cache")
	}
}

func TestLimitedReadCloser(t *testing.T) {
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.bin")
	_ = os.WriteFile(tmpFile, []byte("0123456789"), 0644)

	file, _ := os.Open(tmpFile)
	lrc := &limitedReadCloser{
		Reader: io.LimitReader(file, 5),
		Closer: file,
	}

	data, err := io.ReadAll(lrc)
	if err != nil {
		t.Fatalf("read error: %v", err)
	}
	if string(data) != "01234" {
		t.Errorf("expected '01234', got '%s'", string(data))
	}

	err = lrc.Close()
	if err != nil {
		t.Errorf("close error: %v", err)
	}
}
