package service

import "testing"

func TestParseRange(t *testing.T) {
	tests := []struct {
		name      string
		header    string
		fileSize  int64
		wantStart int64
		wantEnd   int64
	}{
		{
			name:      "empty header",
			header:    "",
			fileSize:  1000,
			wantStart: 0,
			wantEnd:   1000,
		},
		{
			name:      "full range",
			header:    "bytes=0-999",
			fileSize:  1000,
			wantStart: 0,
			wantEnd:   1000,
		},
		{
			name:      "partial range from start",
			header:    "bytes=0-499",
			fileSize:  1000,
			wantStart: 0,
			wantEnd:   500,
		},
		{
			name:      "partial range from middle",
			header:    "bytes=500-999",
			fileSize:  1000,
			wantStart: 500,
			wantEnd:   1000,
		},
		{
			name:      "open end range",
			header:    "bytes=500-",
			fileSize:  1000,
			wantStart: 500,
			wantEnd:   1000,
		},
		{
			name:      "zero file size",
			header:    "bytes=0-100",
			fileSize:  0,
			wantStart: 0,
			wantEnd:   0,
		},
		{
			name:      "range exceeds file size",
			header:    "bytes=0-2000",
			fileSize:  1000,
			wantStart: 0,
			wantEnd:   1000,
		},
		{
			name:      "range with slash",
			header:    "bytes=0-499/1000",
			fileSize:  1000,
			wantStart: 0,
			wantEnd:   500,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end := ParseRange(tt.header, tt.fileSize)
			if start != tt.wantStart {
				t.Errorf("start = %d, want %d", start, tt.wantStart)
			}
			if end != tt.wantEnd {
				t.Errorf("end = %d, want %d", end, tt.wantEnd)
			}
		})
	}
}

func TestParseLocation(t *testing.T) {
	tests := []struct {
		name    string
		loc     string
		wantOrg string
		wantRepo string
		wantCommit string
		wantFile string
		wantErr bool
	}{
		{
			name:       "standard path",
			loc:        "/meta-llama/Llama-2-7b/resolve/main/config.json",
			wantOrg:    "meta-llama",
			wantRepo:   "Llama-2-7b",
			wantCommit: "main",
			wantFile:   "config.json",
		},
		{
			name:       "with full URL",
			loc:        "https://huggingface.co/openai/whisper/resolve/abc123/model.bin",
			wantOrg:    "openai",
			wantRepo:   "whisper",
			wantCommit: "abc123",
			wantFile:   "model.bin",
		},
		{
			name:    "invalid format",
			loc:     "/invalid/path",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			org, repo, commit, file, err := ParseLocation(tt.loc)
			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if org != tt.wantOrg {
				t.Errorf("org = %q, want %q", org, tt.wantOrg)
			}
			if repo != tt.wantRepo {
				t.Errorf("repo = %q, want %q", repo, tt.wantRepo)
			}
			if commit != tt.wantCommit {
				t.Errorf("commit = %q, want %q", commit, tt.wantCommit)
			}
			if file != tt.wantFile {
				t.Errorf("file = %q, want %q", file, tt.wantFile)
			}
		})
	}
}

func TestJoinOrgRepo(t *testing.T) {
	tests := []struct {
		org, repo, want string
	}{
		{"meta-llama", "Llama-2-7b", "meta-llama/Llama-2-7b"},
		{"", "bert-base", "bert-base"},
		{"openai", "whisper", "openai/whisper"},
	}
	for _, tt := range tests {
		got := JoinOrgRepo(tt.org, tt.repo)
		if got != tt.want {
			t.Errorf("JoinOrgRepo(%q, %q) = %q, want %q", tt.org, tt.repo, got, tt.want)
		}
	}
}

func TestParseOrgRepo(t *testing.T) {
	tests := []struct {
		input    string
		wantOrg  string
		wantRepo string
	}{
		{"meta-llama/Llama-2-7b", "meta-llama", "Llama-2-7b"},
		{"bert-base", "", "bert-base"},
	}
	for _, tt := range tests {
		org, repo := ParseOrgRepo(tt.input)
		if org != tt.wantOrg || repo != tt.wantRepo {
			t.Errorf("ParseOrgRepo(%q) = (%q, %q), want (%q, %q)", tt.input, org, repo, tt.wantOrg, tt.wantRepo)
		}
	}
}
