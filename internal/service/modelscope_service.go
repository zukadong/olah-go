package service

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/zukadong/olah-go/pkg/config"
)

// ModelscopeService handles ModelScope API proxy and file caching.
type ModelscopeService struct {
	cfg            *config.Config
	httpClient     *http.Client
	downloadingMap sync.Map
	mapMu          sync.Mutex
}

// NewModelscopeService creates a new ModelscopeService.
func NewModelscopeService(cfg *config.Config) *ModelscopeService {
	transport := &http.Transport{
		MaxConnsPerHost:       0,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   50,
		IdleConnTimeout:       5 * time.Minute,
		DisableCompression:    true,
		TLSHandshakeTimeout:   2 * time.Minute,
		ResponseHeaderTimeout: 5 * time.Minute,
		ExpectContinueTimeout: 1 * time.Minute,
		ForceAttemptHTTP2:     true,
		TLSClientConfig: &tls.Config{
			MinVersion:    tls.VersionTLS12,
			MaxVersion:    tls.VersionTLS13,
			Renegotiation: tls.RenegotiateFreelyAsClient,
		},
	}

	return &ModelscopeService{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout:   30 * time.Minute,
			Transport: transport,
		},
	}
}

// ForwardModelInfo forwards model/dataset info request to ModelScope official API.
func (s *ModelscopeService) ForwardModelInfo(ctx context.Context, owner, repo, repoType, rawQuery string, reqHeaders http.Header) (*http.Response, error) {
	apiPrefix := getAPIPathPrefix(repoType)
	officialURL := fmt.Sprintf("%s/api/v1/%s/%s/%s?%s",
		s.cfg.Modelscope.OfficialBaseURL,
		apiPrefix,
		url.PathEscape(owner),
		url.PathEscape(repo),
		rawQuery)
	zap.S().Infof("forward %s info request: %s", apiPrefix, officialURL)
	return s.doForwardRequest(ctx, officialURL, reqHeaders)
}

// ForwardRevisions forwards revisions request to ModelScope official API.
func (s *ModelscopeService) ForwardRevisions(ctx context.Context, owner, repo, repoType, rawQuery string, reqHeaders http.Header) (*http.Response, error) {
	apiPrefix := getAPIPathPrefix(repoType)
	officialURL := fmt.Sprintf("%s/api/v1/%s/%s/%s/revisions?%s",
		s.cfg.Modelscope.OfficialBaseURL,
		apiPrefix,
		url.PathEscape(owner),
		url.PathEscape(repo),
		rawQuery)
	zap.S().Infof("forward %s revisions request: %s", apiPrefix, officialURL)
	return s.doForwardRequest(ctx, officialURL, reqHeaders)
}

// ForwardFileList forwards file list request to ModelScope official API.
func (s *ModelscopeService) ForwardFileList(ctx context.Context, owner, repo, repoType, rawQuery string, reqHeaders http.Header) (*http.Response, error) {
	apiPrefix := getAPIPathPrefix(repoType)
	officialURL := fmt.Sprintf("%s/api/v1/%s/%s/%s/repo/files?%s",
		s.cfg.Modelscope.OfficialBaseURL,
		apiPrefix,
		url.PathEscape(owner),
		url.PathEscape(repo),
		rawQuery)
	zap.S().Infof("forward %s file list request: %s", apiPrefix, officialURL)
	return s.doForwardRequest(ctx, officialURL, reqHeaders)
}

// ForwardRepoTree forwards repo tree request to ModelScope official API.
func (s *ModelscopeService) ForwardRepoTree(ctx context.Context, owner, repo, repoType, rawQuery string, reqHeaders http.Header) (*http.Response, error) {
	apiPrefix := getAPIPathPrefix(repoType)
	officialURL := fmt.Sprintf("%s/api/v1/%s/%s/%s/repo/tree?%s",
		s.cfg.Modelscope.OfficialBaseURL,
		apiPrefix,
		url.PathEscape(owner),
		url.PathEscape(repo),
		rawQuery)
	zap.S().Infof("forward %s repo tree request: %s", apiPrefix, officialURL)
	return s.doForwardRequest(ctx, officialURL, reqHeaders)
}

// ForwardRepoTreeByDatasetId forwards dataset tree request by dataset ID.
func (s *ModelscopeService) ForwardRepoTreeByDatasetId(ctx context.Context, datasetId, rawQuery string, reqHeaders http.Header) (*http.Response, error) {
	officialURL := fmt.Sprintf("%s/api/v1/datasets/%s/repo/tree?%s",
		s.cfg.Modelscope.OfficialBaseURL,
		url.PathEscape(datasetId),
		rawQuery)
	zap.S().Infof("forward dataset tree request: %s", officialURL)
	return s.doForwardRequest(ctx, officialURL, reqHeaders)
}

// HandleFileDownload handles ModelScope file download with caching and resume support.
func (s *ModelscopeService) HandleFileDownload(ctx context.Context, owner, repo, repoType, rawQuery string, reqHeaders http.Header, rangeHeader string, clientUA string) (*ModelscopeDownloadResult, error) {
	repoId := fmt.Sprintf("%s/%s", owner, repo)

	// Parse query params
	params, _ := url.ParseQuery(rawQuery)
	revision := params.Get("Revision")
	filePath := params.Get("FilePath")

	if revision == "" {
		revision = "master"
	}
	if filePath == "" {
		return nil, fmt.Errorf("missing FilePath parameter")
	}

	// Get cache path
	cachePath, cacheExists := s.getCachePath(repoType, repoId, revision, filePath)
	if cachePath == "" {
		return nil, fmt.Errorf("invalid repoId format: %s", repoId)
	}

	// Ensure cache directory exists
	if err := os.MkdirAll(filepath.Dir(cachePath), 0755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}

	zap.S().Infof("modelscope download: %s/%s rev=%s file=%s cache=%s exists=%t",
		owner, repo, revision, filePath, cachePath, cacheExists)

	// Check cached size
	cachedSize := getFileSize(cachePath)
	if cacheExists && cachedSize == 0 {
		_ = os.Remove(cachePath)
		cachedSize = 0
	}

	// Parse range
	clientStart, clientEnd := parseRangeHeaderMS(rangeHeader)

	// Determine actual start position
	actualStart := clientStart
	if cachedSize > 0 && actualStart < cachedSize {
		actualStart = cachedSize
	}

	// If we have cached data that satisfies the request, serve from cache
	if cachedSize > 0 && clientStart < cachedSize {
		endPos := cachedSize
		if clientEnd != -1 && clientEnd < endPos {
			endPos = clientEnd + 1
		}

		file, err := os.Open(cachePath)
		if err == nil {
			if _, err = file.Seek(clientStart, io.SeekStart); err == nil {
				readSize := endPos - clientStart
				result := &ModelscopeDownloadResult{
					StatusCode: http.StatusPartialContent,
					Headers: map[string]string{
						"Content-Type":                 "application/octet-stream",
						"Content-Range":                fmt.Sprintf("bytes %d-%d/%d", clientStart, endPos-1, cachedSize),
						"Access-Control-Expose-Headers": "Content-Range, Content-Type",
					},
					Body:   &limitedReadCloserMS{file: file, remaining: readSize},
					Length: readSize,
				}

				// If cache fully satisfies the request
				if clientEnd == -1 || endPos > clientEnd {
					// Check if we need to download more
					if actualStart >= cachedSize && s.cfg.Modelscope.Enabled {
						// Need to trigger background download for remaining
						go s.backgroundDownload(owner, repo, repoType, rawQuery, reqHeaders, clientUA, cachePath, cachedSize, clientEnd)
					}
				}

				return result, nil
			}
			_ = file.Close()
		}
	}

	// Download from upstream
	return s.downloadFromUpstream(ctx, owner, repo, repoType, rawQuery, reqHeaders, clientUA, cachePath, actualStart, clientEnd)
}

// ModelscopeDownloadResult holds the result of a ModelScope download.
type ModelscopeDownloadResult struct {
	StatusCode int
	Headers    map[string]string
	Body       io.ReadCloser
	Length     int64
}

func (s *ModelscopeService) downloadFromUpstream(ctx context.Context, owner, repo, repoType, rawQuery string, reqHeaders http.Header, clientUA, cachePath string, startPos, endPos int64) (*ModelscopeDownloadResult, error) {
	apiPrefix := getAPIPathPrefix(repoType)
	officialURL := fmt.Sprintf("%s/api/v1/%s/%s/%s/repo?%s",
		s.cfg.Modelscope.OfficialBaseURL,
		apiPrefix,
		url.PathEscape(owner),
		url.PathEscape(repo),
		rawQuery)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, officialURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create download request: %w", err)
	}

	// Set headers
	addCLIHeaders(req.Header, clientUA)
	for k, v := range reqHeaders {
		if strings.ToLower(k) != "range" && strings.ToLower(k) != "user-agent" && strings.ToLower(k) != "host" {
			req.Header[k] = v
		}
	}

	// Set range header
	rangeHeader := fmt.Sprintf("bytes=%d-", startPos)
	if endPos != -1 {
		rangeHeader = fmt.Sprintf("bytes=%d-%d", startPos, endPos)
	}
	req.Header.Set("Range", rangeHeader)

	resp, err := s.doRequestWithRetry(req)
	if err != nil {
		return nil, fmt.Errorf("download request failed: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("modelscope returned status %d", resp.StatusCode)
	}

	// Parse total file size from Content-Range
	totalFileSize := int64(-1)
	contentRange := resp.Header.Get("Content-Range")
	if contentRange != "" {
		parts := strings.Split(contentRange, "/")
		if len(parts) == 2 {
			if size, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
				totalFileSize = size
			}
		}
	}

	// Create a tee reader to write to cache while streaming to client
	cacheWriter := s.createCacheWriter(cachePath, startPos)

	var body io.ReadCloser
	if cacheWriter != nil {
		body = &teeReadCloser{
			reader: resp.Body,
			writer: cacheWriter,
		}
	} else {
		body = resp.Body
	}

	headers := map[string]string{
		"Content-Type":                 "application/octet-stream",
		"Transfer-Encoding":            "chunked",
		"Access-Control-Expose-Headers": "Content-Range, Content-Type",
	}
	if contentRange != "" {
		headers["Content-Range"] = contentRange
	}

	statusCode := resp.StatusCode
	length := int64(-1)
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		if n, err := strconv.ParseInt(cl, 10, 64); err == nil {
			length = n
		}
	}
	_ = totalFileSize // used for cache management

	return &ModelscopeDownloadResult{
		StatusCode: statusCode,
		Headers:    headers,
		Body:       body,
		Length:     length,
	}, nil
}

func (s *ModelscopeService) backgroundDownload(owner, repo, repoType, rawQuery string, reqHeaders http.Header, clientUA, cachePath string, startPos, endPos int64) {
	key := cachePath
	if _, loaded := s.downloadingMap.LoadOrStore(key, true); loaded {
		return // already downloading
	}
	defer s.downloadingMap.Delete(key)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	_, err := s.downloadFromUpstream(ctx, owner, repo, repoType, rawQuery, reqHeaders, clientUA, cachePath, startPos, endPos)
	if err != nil {
		zap.S().Warnf("background download failed for %s: %v", cachePath, err)
	}
}

func (s *ModelscopeService) createCacheWriter(cachePath string, offset int64) io.WriteCloser {
	dir := filepath.Dir(cachePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		zap.S().Warnf("failed to create cache dir: %v", err)
		return nil
	}

	file, err := os.OpenFile(cachePath, os.O_WRONLY|os.O_CREATE, 0644)
	if err != nil {
		zap.S().Warnf("failed to open cache file for writing: %v", err)
		return nil
	}

	if _, err = file.Seek(offset, io.SeekStart); err != nil {
		_ = file.Close()
		zap.S().Warnf("failed to seek cache file: %v", err)
		return nil
	}

	return file
}

// HTTPResponse wraps a standard http.Response for use by handlers.
type HTTPResponse = http.Response

func (s *ModelscopeService) doForwardRequest(ctx context.Context, officialURL string, reqHeaders http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, officialURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	clientUA := ""
	if reqHeaders != nil {
		clientUA = reqHeaders.Get("User-Agent")
		for k, v := range reqHeaders {
			req.Header[k] = v
		}
	}
	addCLIHeaders(req.Header, clientUA)

	return s.doRequestWithRetry(req)
}

func (s *ModelscopeService) doRequestWithRetry(req *http.Request) (*http.Response, error) {
	maxRetry := s.cfg.Modelscope.MaxRetry
	if maxRetry <= 0 {
		maxRetry = 3
	}
	retryDelay := s.cfg.Modelscope.RetryDelay
	if retryDelay <= 0 {
		retryDelay = 3
	}

	var resp *http.Response
	var err error

	for i := 0; i < maxRetry; i++ {
		resp, err = s.httpClient.Do(req)
		if err == nil {
			return resp, nil
		}

		if strings.Contains(err.Error(), "timeout") || strings.Contains(err.Error(), "deadline exceeded") {
			zap.S().Warnf("modelscope retry %d/%d: timeout - %v", i+1, maxRetry, err)
			time.Sleep(time.Duration(retryDelay*(i+1)) * time.Second)
			continue
		}

		return nil, err
	}

	return nil, fmt.Errorf("failed after %d retries: %v", maxRetry, err)
}

func (s *ModelscopeService) getCachePath(repoType, repoId, revision, filePath string) (string, bool) {
	parts := strings.Split(repoId, "/")
	if len(parts) != 2 {
		return "", false
	}

	var cacheRoot string
	switch strings.ToLower(repoType) {
	case "datasets", "dataset":
		cacheRoot = filepath.Join(s.cfg.Cache.RootPath, "modelscope", "datasets")
	default:
		cacheRoot = filepath.Join(s.cfg.Cache.RootPath, "modelscope", "models")
	}

	targetPath := filepath.Join(cacheRoot, parts[0], parts[1], revision, filepath.Clean(filePath))
	_, err := os.Stat(targetPath)
	return targetPath, err == nil
}

// Helper functions

func getFileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

func parseRangeHeaderMS(rangeHeader string) (start, end int64) {
	if rangeHeader == "" {
		return 0, -1
	}

	parts := strings.SplitN(rangeHeader, "=", 2)
	if len(parts) != 2 || parts[0] != "bytes" {
		return 0, -1
	}

	rangeParts := strings.SplitN(parts[1], "-", 2)
	start, _ = strconv.ParseInt(rangeParts[0], 10, 64)

	if len(rangeParts) == 2 && rangeParts[1] != "" {
		end, _ = strconv.ParseInt(rangeParts[1], 10, 64)
	} else {
		end = -1
	}

	return start, end
}

func getAPIPathPrefix(repoType string) string {
	switch strings.TrimSpace(strings.ToLower(repoType)) {
	case "dataset", "datasets":
		return "datasets"
	default:
		return "models"
	}
}

var (
	msVersionRegex = regexp.MustCompile(`modelscope/(\d+\.\d+\.\d+)`)
	pyVersionRegex = regexp.MustCompile(`python/(\d+\.\d+\.\d+)`)
)

func addCLIHeaders(header http.Header, clientUA string) {
	msVersion := "1.33.0"
	pythonVer := "3.13.2"

	if match := msVersionRegex.FindStringSubmatch(clientUA); len(match) > 1 {
		msVersion = match[1]
	}
	if match := pyVersionRegex.FindStringSubmatch(clientUA); len(match) > 1 {
		pythonVer = match[1]
	}

	system := runtime.GOOS
	switch system {
	case "darwin":
		system = "macOS"
	case "windows":
		system = "Windows"
	case "linux":
		system = "Linux"
	}

	arch := runtime.GOARCH
	switch arch {
	case "amd64":
		arch = "x86_64"
	case "arm64":
		arch = "aarch64"
	}

	header.Set("User-Agent", fmt.Sprintf("modelscope/%s (%s; %s) Python/%s", msVersion, system, arch, pythonVer))
	header.Set("Accept-Encoding", "identity")
}

// teeReadCloser reads from reader and writes to writer simultaneously.
type teeReadCloser struct {
	reader io.ReadCloser
	writer io.WriteCloser
}

func (t *teeReadCloser) Read(p []byte) (n int, err error) {
	n, err = t.reader.Read(p)
	if n > 0 {
		if _, wErr := t.writer.Write(p[:n]); wErr != nil {
			zap.S().Warnf("cache write error: %v", wErr)
		}
	}
	return
}

func (t *teeReadCloser) Close() error {
	_ = t.writer.Close()
	return t.reader.Close()
}

// limitedReadCloserMS reads up to 'remaining' bytes from file.
type limitedReadCloserMS struct {
	file      *os.File
	remaining int64
}

func (l *limitedReadCloserMS) Read(p []byte) (n int, err error) {
	if l.remaining <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > l.remaining {
		p = p[:l.remaining]
	}
	n, err = l.file.Read(p)
	l.remaining -= int64(n)
	return
}

func (l *limitedReadCloserMS) Close() error {
	return l.file.Close()
}
