package handler

import "testing"

func TestJoinOrgRepo(t *testing.T) {
	tests := []struct {
		org      string
		repo     string
		expected string
	}{
		{"meta-llama", "Llama-2-7b", "meta-llama/Llama-2-7b"},
		{"", "bert-base", "bert-base"},
		{"", "", ""},
		{"openai", "whisper", "openai/whisper"},
	}

	for _, tt := range tests {
		t.Run(tt.org+"/"+tt.repo, func(t *testing.T) {
			got := joinOrgRepo(tt.org, tt.repo)
			if got != tt.expected {
				t.Errorf("joinOrgRepo(%q, %q) = %q, want %q", tt.org, tt.repo, got, tt.expected)
			}
		})
	}
}
