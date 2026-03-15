package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseLastAssistantContext(t *testing.T) {
	// Create a temp transcript file
	dir := t.TempDir()
	transcriptPath := filepath.Join(dir, "test.jsonl")

	// Write sample transcript with multiple assistant turns
	content := `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"hello"}]}}
{"type":"assistant","message":{"role":"assistant","model":"claude-sonnet-4-20250514","content":[{"type":"text","text":"Hi!"}],"usage":{"input_tokens":1000,"output_tokens":50,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}}}
{"type":"user","message":{"role":"user","content":[{"type":"text","text":"tell me more"}]}}
{"type":"assistant","message":{"role":"assistant","model":"claude-sonnet-4-20250514","content":[{"type":"text","text":"Sure!"}],"usage":{"input_tokens":5000,"output_tokens":200,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}}}
`
	if err := os.WriteFile(transcriptPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	model, inputTokens, err := parseLastAssistantContext(transcriptPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if model != "claude-sonnet-4-20250514" {
		t.Errorf("model = %q, want %q", model, "claude-sonnet-4-20250514")
	}

	// Should use the last assistant turn's input_tokens
	if inputTokens != 5000 {
		t.Errorf("inputTokens = %d, want 5000", inputTokens)
	}
}

func TestParseLastAssistantContext_WithCache(t *testing.T) {
	dir := t.TempDir()
	transcriptPath := filepath.Join(dir, "test.jsonl")

	// When caching is active, input_tokens is small but cache_read is large
	content := `{"type":"assistant","message":{"role":"assistant","model":"claude-opus-4-6-20250918","content":[{"type":"text","text":"Done."}],"usage":{"input_tokens":2000,"output_tokens":100,"cache_read_input_tokens":150000,"cache_creation_input_tokens":0}}}
`
	if err := os.WriteFile(transcriptPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	model, inputTokens, err := parseLastAssistantContext(transcriptPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if model != "claude-opus-4-6-20250918" {
		t.Errorf("model = %q, want %q", model, "claude-opus-4-6-20250918")
	}

	// Should be input_tokens + cache_read since total > just input
	if inputTokens != 152000 {
		t.Errorf("inputTokens = %d, want 152000", inputTokens)
	}
}

func TestParseLastAssistantContext_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	transcriptPath := filepath.Join(dir, "test.jsonl")

	if err := os.WriteFile(transcriptPath, []byte(""), 0644); err != nil {
		t.Fatal(err)
	}

	_, inputTokens, err := parseLastAssistantContext(transcriptPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if inputTokens != 0 {
		t.Errorf("inputTokens = %d, want 0", inputTokens)
	}
}

func TestContextWindowForModel(t *testing.T) {
	tests := []struct {
		model string
		want  int
	}{
		{"claude-opus-4-6-20250918", 1000000},
		{"claude-sonnet-4-20250514", 200000},
		{"claude-3-5-haiku-20241022", 200000},
		{"unknown-model", defaultContextWindow},
		{"", defaultContextWindow},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			got := contextWindowForModel(tt.model)
			if got != tt.want {
				t.Errorf("contextWindowForModel(%q) = %d, want %d", tt.model, got, tt.want)
			}
		})
	}
}
