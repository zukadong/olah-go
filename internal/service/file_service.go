package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"github.com/zukadong/olah-go/internal/cache"
	"github.com/zukadong/olah-go/internal/model"
	"github.com/zukadong/olah-go/internal/upstream"
	"github.com/zukadong/olah-go/pkg/config"
)

// FileService handles file download and streaming operations.
type FileService struct {
	cfg         *config.Config
	client      *upstream.Client
	cache       cache.Cache
	metaService *MetaService
}

// NewFileService creates a new FileService.
func NewFileService(cfg *config.Config, client *upstream.Client, c cache.Cache, metaService *MetaService) *FileService {
	return &FileService{
		cfg:         cfg,
		client:      client,
		cache:       c,
		metaService: metaService,
	}
}

// FileResult holds the result of a file request for the handler to send.
type FileResult struct {
	StatusCode int
	Headers    map[string]string
	Body       io.ReadCloser
	Content    []byte
}

// ResolveFile handles file resolve requests (HEAD and GET) with full proxy logic.
func (s *FileService) ResolveFile(ctx context.Context, repoType, orgRepo, commit, filePath, method, authorization, rangeHeader string) (*FileResult, error) {
	// Step 1: Resolve commit SHA
	commitSha, err := s.metaService.GetCommitSha(ctx, repoType, orgRepo, commit, authorization)
	if err != nil {
		zap.S().Warnf("failed to resolve commit sha for %s/%s/%s: %v", repoType, orgRepo, commit, err)
		if se, ok := err.(*StatusError); ok {
			return &FileResult{StatusCode: se.Code}, nil
		}
		commitSha = commit // fallback
	}

	// Step 2: Build the upstream URI for file resolve
	var hfURI string
	if repoType == model.RepoTypeModels {
		hfURI = fmt.Sprintf("/%s/resolve/%s/%s", orgRepo, commitSha, filePath)
	} else {
		hfURI = fmt.Sprintf("/%s/%s/resolve/%s/%s", repoType, orgRepo, commitSha, filePath)
	}

	// Step 3: Resolve file metadata (follows redirects)
	meta, respHeaders, err := s.metaService.ResolveFileMeta(ctx, hfURI, authorization)
	if err != nil {
		return nil, fmt.Errorf("resolve file meta: %w", err)
	}

	if meta == nil {
		return &FileResult{StatusCode: http.StatusNotFound}, nil
	}

	fileSize := meta.Size

	// Build response headers
	if respHeaders == nil {
		respHeaders = make(map[string]string)
	}
	if meta.Commit != "" {
		respHeaders[model.HeaderXRepoCommit] = meta.Commit
	}
	if meta.Etag != "" {
		respHeaders[model.HeaderXLinkedEtag] = meta.Etag
	}
	if fileSize > 0 {
		respHeaders[model.HeaderXLinkedSize] = strconv.FormatInt(fileSize, 10)
	}
	if meta.XXetHash != "" {
		respHeaders[model.HeaderXXetHash] = meta.XXetHash
	}
	if meta.Link != "" {
		respHeaders[model.HeaderLink] = meta.Link
	}
	if meta.Location != "" {
		respHeaders[model.HeaderLocation] = meta.Location
	}

	// Parse range
	start, end := ParseRange(rangeHeader, fileSize)
	contentLength := end - start

	if contentLength > 0 {
		respHeaders[model.HeaderContentLength] = strconv.FormatInt(contentLength, 10)
	} else if fileSize > 0 {
		respHeaders[model.HeaderContentLength] = strconv.FormatInt(fileSize, 10)
	}

	if rangeHeader != "" && fileSize > 0 && contentLength < fileSize {
		respHeaders[model.HeaderContentRange] = fmt.Sprintf("bytes %d-%d/%d", start, end-1, fileSize)
	}

	// HEAD request - just return headers
	if strings.ToUpper(method) == http.MethodHead {
		return &FileResult{
			StatusCode: http.StatusOK,
			Headers:    respHeaders,
		}, nil
	}

	// GET request - try cache first
	if meta.Etag != "" && s.cache.Exist(repoType, orgRepo, filePath, commitSha, meta.Etag) {
		reader, err := s.cache.Read(repoType, orgRepo, filePath, commitSha, start, contentLength)
		if err == nil {
			statusCode := http.StatusOK
			if rangeHeader != "" && fileSize > 0 && contentLength < fileSize {
				statusCode = http.StatusPartialContent
			}
			return &FileResult{
				StatusCode: statusCode,
				Headers:    respHeaders,
				Body:       reader,
			}, nil
		}
		zap.S().Warnf("cache read failed, falling back to upstream: %v", err)
	}

	// Stream from upstream
	downloadURL := meta.Location
	if downloadURL == "" {
		downloadURL = s.cfg.UpstreamBaseURL() + hfURI
	}

	dlHeaders := make(map[string]string)
	if authorization != "" {
		dlHeaders[model.HeaderAuthorization] = authorization
	}
	if rangeHeader != "" {
		dlHeaders[model.HeaderRange] = rangeHeader
	}

	httpResp, err := s.client.GetStream(ctx, downloadURL, dlHeaders)
	if err != nil {
		return nil, fmt.Errorf("stream file: %w", err)
	}

	statusCode := http.StatusOK
	if rangeHeader != "" && fileSize > 0 && contentLength < fileSize {
		statusCode = http.StatusPartialContent
	}

	// Background cache the file if it's large enough and we're downloading the full file
	if meta.Etag != "" && fileSize > model.MinCacheFileSize && start == 0 && end == fileSize {
		// Tee the response to cache while streaming to client
		pr, pw := io.Pipe()
		teeReader := io.TeeReader(httpResp.Body, pw)

		go func() {
			defer pw.Close()
			// Read all to trigger the tee
			_, _ = io.Copy(io.Discard, teeReader)
		}()

		go func() {
			if err := s.cache.Write(repoType, orgRepo, filePath, commitSha, meta.Etag, pr, fileSize); err != nil {
				zap.S().Warnf("background cache write failed: %v", err)
			}
		}()

		// For now, just stream directly without tee (simpler approach)
		// TODO: implement proper tee-based caching
		_ = pr.Close()
		_ = pw.Close()
	}

	return &FileResult{
		StatusCode: statusCode,
		Headers:    respHeaders,
		Body:       httpResp.Body,
	}, nil
}

// Manifests proxies OCI manifest requests (for ollama compatibility).
func (s *FileService) Manifests(ctx context.Context, method, repoId, tag, authorization string) (*model.CacheContent, error) {
	if tag == "" || tag == "main" {
		tag = "latest"
	}

	reqPath := fmt.Sprintf("/v2/%s/manifests/%s", repoId, tag)
	headers := s.metaService.authHeaders(authorization)

	var resp *upstream.Response
	var err error
	if strings.ToUpper(method) == http.MethodHead {
		resp, err = s.client.Head(ctx, reqPath, headers)
	} else {
		resp, err = s.client.Get(ctx, reqPath, headers)
	}
	if err != nil {
		return nil, fmt.Errorf("manifests request: %w", err)
	}

	return &model.CacheContent{
		StatusCode:    resp.StatusCode,
		Headers:       resp.ExtractHeaders(),
		OriginContent: resp.Body,
	}, nil
}

// Blobs proxies OCI blob requests (for ollama compatibility).
func (s *FileService) Blobs(ctx context.Context, method, repoId, digest, authorization string) (*FileResult, error) {
	// First do a HEAD to get the location
	reqPath := fmt.Sprintf("/v2/%s/blobs/%s", repoId, digest)
	headers := s.metaService.authHeaders(authorization)

	headResp, err := s.client.Head(ctx, reqPath, headers)
	if err != nil {
		return nil, fmt.Errorf("blobs head request: %w", err)
	}

	// If not a redirect, return directly
	if !upstream.IsRedirect(headResp.StatusCode) {
		if strings.ToUpper(method) == http.MethodHead {
			return &FileResult{
				StatusCode: headResp.StatusCode,
				Headers:    headResp.ExtractHeaders(),
				Content:    headResp.Body,
			}, nil
		}
		// GET the blob directly
		getResp, err := s.client.Get(ctx, reqPath, headers)
		if err != nil {
			return nil, fmt.Errorf("blobs get request: %w", err)
		}
		return &FileResult{
			StatusCode: getResp.StatusCode,
			Headers:    getResp.ExtractHeaders(),
			Content:    getResp.Body,
		}, nil
	}

	// Follow the redirect location to resolve the file
	location := headResp.GetKey("Location")
	if location == "" {
		return &FileResult{
			StatusCode: headResp.StatusCode,
			Headers:    headResp.ExtractHeaders(),
			Content:    headResp.Body,
		}, nil
	}

	// Parse location to extract org/repo/commit/file
	org, repo, commit, file, err := ParseLocation(location)
	if err != nil {
		return &FileResult{
			StatusCode: headResp.StatusCode,
			Headers:    headResp.ExtractHeaders(),
			Content:    headResp.Body,
		}, nil
	}

	orgRepo := JoinOrgRepo(org, repo)

	// Resolve the file
	result, err := s.ResolveFile(ctx, model.RepoTypeModels, orgRepo, commit, file, method, authorization, "")
	if err != nil {
		return nil, err
	}

	// Add location header pointing to our resolve endpoint
	if result.Headers == nil {
		result.Headers = make(map[string]string)
	}
	result.Headers["location"] = fmt.Sprintf("/%s/%s/resolve/%s/%s", org, repo, commit, file)

	return result, nil
}

// ParseRange parses a Range header and returns start and end positions.
// end is exclusive (start=0, end=fileSize means full file).
func ParseRange(rangeHeader string, fileSize int64) (int64, int64) {
	if rangeHeader == "" || fileSize <= 0 {
		return 0, fileSize
	}

	rangeHeader = strings.TrimPrefix(rangeHeader, "bytes=")
	if strings.Contains(rangeHeader, "/") {
		parts := strings.SplitN(rangeHeader, "/", 2)
		rangeHeader = parts[0]
	}

	parts := strings.SplitN(rangeHeader, "-", 2)
	if len(parts) != 2 {
		return 0, fileSize
	}

	var start, end int64

	if parts[0] != "" {
		start, _ = strconv.ParseInt(parts[0], 10, 64)
	}

	if parts[1] != "" {
		end, _ = strconv.ParseInt(parts[1], 10, 64)
		end++ // end is inclusive in Range header, exclusive in our logic
	} else {
		end = fileSize
	}

	if start < 0 {
		start = 0
	}
	if end > fileSize {
		end = fileSize
	}

	return start, end
}

// ParseLocation parses a HuggingFace resolve URL to extract org, repo, commit, file.
func ParseLocation(loc string) (org, repo, commit, file string, err error) {
	if !strings.HasPrefix(loc, "/") {
		// Try to extract path from full URL
		if idx := strings.Index(loc, "://"); idx != -1 {
			loc = loc[idx+3:]
			if idx = strings.Index(loc, "/"); idx != -1 {
				loc = loc[idx:]
			}
		}
		if !strings.HasPrefix(loc, "/") {
			loc = "/" + loc
		}
	}

	// Pattern: /{org}/{repo}/resolve/{commit}/{file}
	parts := strings.SplitN(strings.TrimPrefix(loc, "/"), "/", 5)
	if len(parts) < 5 || parts[2] != "resolve" {
		return "", "", "", "", fmt.Errorf("invalid location format: %s", loc)
	}

	return parts[0], parts[1], parts[3], parts[4], nil
}

// JoinOrgRepo combines org and repo into "org/repo" format.
func JoinOrgRepo(org, repo string) string {
	if org == "" {
		return repo
	}
	return org + "/" + repo
}

// ParseOrgRepo splits "org/repo" into org and repo.
func ParseOrgRepo(orgRepo string) (org, repo string) {
	parts := strings.SplitN(orgRepo, "/", 2)
	if len(parts) == 1 {
		return "", parts[0]
	}
	return parts[0], parts[1]
}
