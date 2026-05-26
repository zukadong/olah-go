package cache

import (
	"io"

	"github.com/zukadong/olah-go/internal/model"
)

// Cache defines the interface for file caching operations.
type Cache interface {
	// Exist checks if a file exists in the cache with matching etag.
	Exist(repoType, orgRepo, filePath, commit, etag string) bool

	// Read reads cached file content from the given offset and size.
	Read(repoType, orgRepo, filePath, commit string, offset, size int64) (io.ReadCloser, error)

	// Write writes content to the cache.
	Write(repoType, orgRepo, filePath, commit, etag string, content io.Reader, totalSize int64) error

	// GetMetaCache reads cached metadata for an API path.
	GetMetaCache(apiPath string) (*model.CacheContent, error)

	// SetMetaCache writes metadata cache for an API path.
	SetMetaCache(apiPath string, statusCode int, headers map[string]string, content []byte) error

	// UsageSize returns the total cache size in bytes.
	UsageSize() (int64, error)

	// Clean removes cached files according to the strategy until under the limit.
	Clean(limit int64, strategy string) error

	// FilePath returns the absolute path for a cached file.
	FilePath(repoType, orgRepo, filePath, commit string) string
}
