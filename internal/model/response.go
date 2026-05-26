package model

import "io"

// Response represents a proxied HTTP response.
type Response struct {
	StatusCode int
	Headers    map[string]string
	Content    []byte
	Body       io.ReadCloser
	Length     int64
}

// APIResponse is the standard JSON API response structure.
type APIResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// NewAPIResponse creates a new APIResponse.
func NewAPIResponse(code int, message string, data any) *APIResponse {
	return &APIResponse{Code: code, Message: message, Data: data}
}

// SuccessResponse creates a success API response.
func SuccessResponse(data any) *APIResponse {
	return &APIResponse{Code: 0, Message: "success", Data: data}
}

// ErrorResponse creates an error API response.
func ErrorResponse(code int, message string) *APIResponse {
	return &APIResponse{Code: code, Message: message}
}
