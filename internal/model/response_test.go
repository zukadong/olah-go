package model

import "testing"

func TestNewAPIResponse(t *testing.T) {
	resp := NewAPIResponse(0, "ok", map[string]string{"key": "value"})
	if resp.Code != 0 {
		t.Errorf("expected code 0, got %d", resp.Code)
	}
	if resp.Message != "ok" {
		t.Errorf("expected message ok, got %s", resp.Message)
	}
	if resp.Data == nil {
		t.Error("expected non-nil data")
	}
}

func TestSuccessResponse(t *testing.T) {
	resp := SuccessResponse("hello")
	if resp.Code != 0 {
		t.Errorf("expected code 0, got %d", resp.Code)
	}
	if resp.Message != "success" {
		t.Errorf("expected message success, got %s", resp.Message)
	}
	if resp.Data != "hello" {
		t.Errorf("expected data hello, got %v", resp.Data)
	}
}

func TestErrorResponse(t *testing.T) {
	resp := ErrorResponse(404, "not found")
	if resp.Code != 404 {
		t.Errorf("expected code 404, got %d", resp.Code)
	}
	if resp.Message != "not found" {
		t.Errorf("expected message not found, got %s", resp.Message)
	}
	if resp.Data != nil {
		t.Errorf("expected nil data, got %v", resp.Data)
	}
}
