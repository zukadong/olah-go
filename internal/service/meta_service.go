package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"go.uber.org/zap"

	"github.com/zukadong/olah-go/internal/cache"
	"github.com/zukadong/olah-go/internal/model"
	"github.com/zukadong/olah-go/internal/upstream"
	"github.com/zukadong/olah-go/pkg/config"
)

// MetaService handles metadata-related operations (repo info, revision, paths-info, commits).
type MetaService struct {
	cfg    *config.Config
	client *upstream.Client
	cache  cache.Cache
}

// NewMetaService creates a new MetaService.
func NewMetaService(cfg *config.Config, client *upstream.Client, c cache.Cache) *MetaService {
	return &MetaService{
		cfg:    cfg,
		client: client,
		cache:  c,
	}
}

// GetCommitSha resolves a revision (branch/tag/sha) to its full commit SHA.
func (s *MetaService) GetCommitSha(ctx context.Context, repoType, orgRepo, revision, authorization string) (string, error) {
	if revision == "" {
		revision = "main"
	}

	// Try to get from upstream
	reqPath := fmt.Sprintf("/api/%s/%s/revision/%s", repoType, orgRepo, revision)
	headers := s.authHeaders(authorization)

	resp, err := s.client.Retry(ctx, func() (*upstream.Response, error) {
		return s.client.Get(ctx, reqPath, headers)
	})
	if err != nil {
		return "", fmt.Errorf("upstream request: %w", err)
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusTemporaryRedirect {
		return "", &StatusError{Code: resp.StatusCode, Msg: fmt.Sprintf("upstream returned status %d", resp.StatusCode)}
	}

	var commitSha model.CommitSha
	if err = json.Unmarshal(resp.Body, &commitSha); err != nil {
		return "", fmt.Errorf("unmarshal commit sha: %w", err)
	}

	return commitSha.Sha, nil
}

// GetMetadata fetches repository metadata (revision info) with caching.
func (s *MetaService) GetMetadata(ctx context.Context, repoType, orgRepo, revision, method, authorization string) (*model.CacheContent, error) {
	if revision == "" {
		revision = "main"
	}

	// Resolve commit SHA first
	commitSha, err := s.GetCommitSha(ctx, repoType, orgRepo, revision, authorization)
	if err != nil {
		return nil, err
	}

	// Try cache
	cacheKey := fmt.Sprintf("api/%s/%s/revision/%s/meta_%s.json", repoType, orgRepo, commitSha, method)
	if cached, err := s.cache.GetMetaCache(cacheKey); err == nil && cached != nil {
		return cached, nil
	}

	// Fetch from upstream
	reqPath := fmt.Sprintf("/api/%s/%s/revision/%s", repoType, orgRepo, revision)
	headers := s.authHeaders(authorization)

	var resp *upstream.Response
	if strings.ToLower(method) == model.MethodHead {
		resp, err = s.client.Head(ctx, reqPath, headers)
	} else {
		resp, err = s.client.Get(ctx, reqPath, headers)
	}
	if err != nil {
		return nil, fmt.Errorf("upstream request: %w", err)
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusTemporaryRedirect {
		return nil, &StatusError{Code: resp.StatusCode, Msg: fmt.Sprintf("upstream returned status %d", resp.StatusCode)}
	}

	// Cache the response
	respHeaders := resp.ExtractHeaders()
	if err = s.cache.SetMetaCache(cacheKey, resp.StatusCode, respHeaders, resp.Body); err != nil {
		zap.S().Warnf("failed to cache metadata: %v", err)
	}

	// Also cache under main if revision was main
	if revision == "main" && commitSha != "main" {
		mainCacheKey := fmt.Sprintf("api/%s/%s/revision/main/meta_%s.json", repoType, orgRepo, method)
		_ = s.cache.SetMetaCache(mainCacheKey, resp.StatusCode, respHeaders, resp.Body)
	}

	return &model.CacheContent{
		StatusCode:    resp.StatusCode,
		Headers:       respHeaders,
		Content:       resp.Body,
		OriginContent: resp.Body,
	}, nil
}

// GetPathsInfo fetches paths-info for files in a repository.
func (s *MetaService) GetPathsInfo(ctx context.Context, repoType, orgRepo, commit, authorization string, paths []string) ([]byte, error) {
	reqPath := fmt.Sprintf("/api/%s/%s/paths-info/%s", repoType, orgRepo, commit)
	headers := s.authHeaders(authorization)
	headers["Content-Type"] = "application/json"

	reqBody := map[string]interface{}{"paths": paths}
	bodyBytes, _ := json.Marshal(reqBody)

	resp, err := s.client.DoWithBody(ctx, http.MethodPost, reqPath, headers, strings.NewReader(string(bodyBytes)))
	if err != nil {
		return nil, fmt.Errorf("paths-info request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{Code: resp.StatusCode, Msg: fmt.Sprintf("paths-info returned status %d", resp.StatusCode)}
	}

	return resp.Body, nil
}

// GetCommitInfo fetches commit information.
func (s *MetaService) GetCommitInfo(ctx context.Context, repoType, orgRepo, commit, method, authorization string) (*model.CacheContent, error) {
	if commit == "" {
		commit = "main"
	}

	reqPath := fmt.Sprintf("/api/%s/%s/commits/%s", repoType, orgRepo, commit)
	headers := s.authHeaders(authorization)

	var resp *upstream.Response
	var err error
	if strings.ToUpper(method) == http.MethodHead {
		resp, err = s.client.Head(ctx, reqPath, headers)
	} else {
		resp, err = s.client.Get(ctx, reqPath, headers)
	}
	if err != nil {
		return nil, fmt.Errorf("commit info request: %w", err)
	}

	return &model.CacheContent{
		StatusCode:    resp.StatusCode,
		Headers:       resp.ExtractHeaders(),
		OriginContent: resp.Body,
	}, nil
}

// WhoAmIV2 proxies the whoami-v2 API call.
func (s *MetaService) WhoAmIV2(ctx context.Context, authorization string) (*model.CacheContent, error) {
	headers := s.authHeaders(authorization)
	resp, err := s.client.Get(ctx, "/api/whoami-v2", headers)
	if err != nil {
		return nil, fmt.Errorf("whoami request: %w", err)
	}

	return &model.CacheContent{
		StatusCode:    resp.StatusCode,
		Headers:       resp.ExtractHeaders(),
		OriginContent: resp.Body,
	}, nil
}

// ForwardRequest forwards any request to the upstream server.
func (s *MetaService) ForwardRequest(ctx context.Context, method, path, authorization string) (*model.CacheContent, error) {
	headers := s.authHeaders(authorization)

	var resp *upstream.Response
	var err error

	if strings.ToUpper(method) == http.MethodHead {
		resp, err = s.client.Head(ctx, path, headers)
	} else {
		resp, err = s.client.Get(ctx, path, headers)
	}
	if err != nil {
		return nil, fmt.Errorf("forward request: %w", err)
	}

	return &model.CacheContent{
		StatusCode:    resp.StatusCode,
		Headers:       resp.ExtractHeaders(),
		OriginContent: resp.Body,
	}, nil
}

// GetRepoInfo fetches repo info (resolves to latest commit SHA then gets metadata).
func (s *MetaService) GetRepoInfo(ctx context.Context, repoType, orgRepo, method, authorization string) (*model.CacheContent, error) {
	// First get the SHA
	reqPath := fmt.Sprintf("/api/%s/%s", repoType, orgRepo)
	headers := s.authHeaders(authorization)

	resp, err := s.client.Get(ctx, reqPath, headers)
	if err != nil {
		return nil, fmt.Errorf("repo info request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{Code: resp.StatusCode, Msg: "repo not found"}
	}

	var repoInfo model.CommitSha
	if err = json.Unmarshal(resp.Body, &repoInfo); err != nil {
		return nil, fmt.Errorf("unmarshal repo info: %w", err)
	}

	// Then get metadata for that commit
	return s.GetMetadata(ctx, repoType, orgRepo, repoInfo.Sha, method, authorization)
}

// GetTreeInfo fetches tree information for a path in a repository.
func (s *MetaService) GetTreeInfo(ctx context.Context, repoType, orgRepo, commit, path, method, authorization string, recursive, expand bool) (*model.CacheContent, error) {
	reqPath := fmt.Sprintf("/api/%s/%s/tree/%s/%s", repoType, orgRepo, commit, path)

	// Add query params
	params := []string{}
	if recursive {
		params = append(params, "recursive=true")
	}
	if expand {
		params = append(params, "expand=true")
	}
	if len(params) > 0 {
		reqPath += "?" + strings.Join(params, "&")
	}

	headers := s.authHeaders(authorization)

	var resp *upstream.Response
	var err error
	if strings.ToUpper(method) == http.MethodHead {
		resp, err = s.client.Head(ctx, reqPath, headers)
	} else {
		resp, err = s.client.Get(ctx, reqPath, headers)
	}
	if err != nil {
		return nil, fmt.Errorf("tree info request: %w", err)
	}

	return &model.CacheContent{
		StatusCode:    resp.StatusCode,
		Headers:       resp.ExtractHeaders(),
		OriginContent: resp.Body,
	}, nil
}

// ResolveFileMeta resolves file metadata by following redirects (up to 10 hops).
// Returns the final response with accumulated metadata.
func (s *MetaService) ResolveFileMeta(ctx context.Context, uri, authorization string) (*model.FileMeta, map[string]string, error) {
	headers := s.authHeaders(authorization)
	meta := &model.FileMeta{Address: uri}

	count := 0
	currentURI := uri

	for {
		if count > 10 {
			return nil, nil, fmt.Errorf("too many redirects resolving file meta")
		}

		var resp *upstream.Response
		var err error

		if strings.HasPrefix(currentURI, "http") {
			resp, err = s.client.HeadURL(ctx, currentURI, headers)
		} else {
			resp, err = s.client.Head(ctx, currentURI, headers)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("file meta request: %w", err)
		}

		// Extract metadata from headers
		if commit := resp.GetKey("X-Repo-Commit"); commit != "" {
			meta.Commit = commit
		}
		if etag := resp.GetKey("X-Linked-Etag"); etag != "" {
			meta.Etag = strings.Trim(strings.TrimSpace(etag), "\"")
		} else if etag := resp.GetKey("Etag"); etag != "" {
			meta.Etag = strings.Trim(strings.TrimSpace(etag), "\"")
		}
		if loc := resp.GetKey("Location"); loc != "" {
			meta.Location = loc
		}
		if size := resp.GetKey("X-Linked-Size"); size != "" {
			meta.Size = parseInt64(size)
		} else if size := resp.GetKey("Content-Length"); size != "" {
			meta.Size = parseInt64(size)
		}
		if xetHash := resp.GetKey("X-Xet-Hash"); xetHash != "" {
			meta.XXetHash = xetHash
		}
		if link := resp.GetKey("Link"); link != "" {
			meta.Link = link
		}

		// If not a redirect or no location, we're done
		if !upstream.IsRedirect(resp.StatusCode) || meta.Location == "" {
			respHeaders := resp.ExtractHeaders()
			if meta.Commit != "" {
				respHeaders["x-repo-commit"] = meta.Commit
			}
			return meta, respHeaders, nil
		}

		currentURI = meta.Location
		count++
	}
}

func (s *MetaService) authHeaders(authorization string) map[string]string {
	headers := make(map[string]string)
	if authorization != "" {
		headers[model.HeaderAuthorization] = authorization
	}
	return headers
}

func parseInt64(s string) int64 {
	var n int64
	fmt.Sscanf(s, "%d", &n)
	return n
}

// StatusError represents an HTTP status error from upstream.
type StatusError struct {
	Code int
	Msg  string
}

func (e *StatusError) Error() string {
	return e.Msg
}

func (e *StatusError) StatusCode() int {
	return e.Code
}
