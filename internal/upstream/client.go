package upstream

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/zukadong/olah-go/pkg/config"
)

// Client handles HTTP requests to the upstream HuggingFace server.
type Client struct {
	cfg        *config.Config
	httpClient *http.Client
}

// NewClient creates a new upstream Client.
func NewClient(cfg *config.Config) *Client {
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     90 * time.Second,
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   cfg.UpstreamTimeout(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &Client{
		cfg:        cfg,
		httpClient: client,
	}
}

// Response wraps an upstream HTTP response.
type Response struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
	RawBody    io.ReadCloser
}

// GetKey returns a header value by key (case-insensitive).
func (r *Response) GetKey(key string) string {
	return r.Headers.Get(key)
}

// ExtractHeaders converts http.Header to a flat map[string]string.
func (r *Response) ExtractHeaders() map[string]string {
	result := make(map[string]string)
	for k, v := range r.Headers {
		if len(v) > 0 {
			result[strings.ToLower(k)] = v[0]
		}
	}
	return result
}

// Do performs an HTTP request to the upstream server.
func (c *Client) Do(ctx context.Context, method, path string, headers map[string]string) (*Response, error) {
	url := c.cfg.UpstreamBaseURL() + path
	return c.doRequest(ctx, method, url, headers, nil)
}

// DoWithBody performs an HTTP request with a body to the upstream server.
func (c *Client) DoWithBody(ctx context.Context, method, path string, headers map[string]string, body io.Reader) (*Response, error) {
	url := c.cfg.UpstreamBaseURL() + path
	return c.doRequest(ctx, method, url, headers, body)
}

// DoURL performs an HTTP request to an arbitrary URL.
func (c *Client) DoURL(ctx context.Context, method, rawURL string, headers map[string]string) (*Response, error) {
	return c.doRequest(ctx, method, rawURL, headers, nil)
}

// Head performs a HEAD request to the upstream server.
func (c *Client) Head(ctx context.Context, path string, headers map[string]string) (*Response, error) {
	return c.Do(ctx, http.MethodHead, path, headers)
}

// Get performs a GET request to the upstream server.
func (c *Client) Get(ctx context.Context, path string, headers map[string]string) (*Response, error) {
	return c.Do(ctx, http.MethodGet, path, headers)
}

// Post performs a POST request with a body to the upstream server.
func (c *Client) Post(ctx context.Context, path string, headers map[string]string, body io.Reader) (*Response, error) {
	url := c.cfg.UpstreamBaseURL() + path
	if headers == nil {
		headers = make(map[string]string)
	}
	if _, ok := headers["Content-Type"]; !ok {
		headers["Content-Type"] = "application/json"
	}
	return c.doRequest(ctx, http.MethodPost, url, headers, body)
}

// GetStream performs a GET request and returns the raw response body for streaming.
func (c *Client) GetStream(ctx context.Context, url string, headers map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create stream request: %w", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	// Use a client without timeout for streaming
	streamClient := &http.Client{
		Transport: c.httpClient.Transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resp, err := streamClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("stream request: %w", err)
	}

	// Follow redirects for streaming
	for resp.StatusCode >= 300 && resp.StatusCode <= 399 {
		loc := resp.Header.Get("Location")
		if loc == "" {
			break
		}
		_ = resp.Body.Close()
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, loc, nil)
		if err != nil {
			return nil, fmt.Errorf("create redirect request: %w", err)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err = streamClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("redirect stream request: %w", err)
		}
	}

	return resp, nil
}

// HeadURL performs a HEAD request to an arbitrary URL.
func (c *Client) HeadURL(ctx context.Context, rawURL string, headers map[string]string) (*Response, error) {
	return c.doRequest(ctx, http.MethodHead, rawURL, headers, nil)
}

// Retry performs a request with retry logic.
func (c *Client) Retry(ctx context.Context, fn func() (*Response, error)) (*Response, error) {
	var lastErr error
	for i := 0; i < c.cfg.Download.RetryAttempts; i++ {
		resp, err := fn()
		if err == nil {
			return resp, nil
		}
		lastErr = err
		zap.S().Warnf("upstream request attempt %d failed: %v", i+1, err)

		if i < c.cfg.Download.RetryAttempts-1 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(c.cfg.Download.RetryDelay) * time.Second):
			}
		}
	}
	return nil, fmt.Errorf("all %d retry attempts failed: %w", c.cfg.Download.RetryAttempts, lastErr)
}

// IsRedirect checks if a status code is a redirect.
func IsRedirect(statusCode int) bool {
	return statusCode >= http.StatusMultipleChoices && statusCode <= http.StatusPermanentRedirect
}

func (c *Client) doRequest(ctx context.Context, httpMethod, url string, headers map[string]string, body io.Reader) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, httpMethod, url, body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	// Clean host header to avoid conflicts
	for k, v := range headers {
		if strings.ToLower(k) != "host" {
			req.Header.Set(k, v)
		}
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	return &Response{
		StatusCode: resp.StatusCode,
		Headers:    resp.Header,
		Body:       respBody,
	}, nil
}
