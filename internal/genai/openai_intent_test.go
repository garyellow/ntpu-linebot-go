package genai

import (
	"context"
	"testing"
)

func TestNewOpenAIIntentParser_NilWithEmptyKey(t *testing.T) {
	t.Parallel()
	parser, err := newOpenAIIntentParser(context.Background(), ProviderGroq, "", "", "")
	if err != nil {
		t.Errorf("Expected nil error for empty key, got: %v", err)
	}
	if parser != nil {
		t.Error("Expected nil parser for empty key")
	}
}

func TestNewOpenAIIntentParser_ValidKey(t *testing.T) {
	t.Parallel()
	// Test with mock API key (won't make actual API calls)
	parser, err := newOpenAIIntentParser(context.Background(), ProviderGroq, "test-api-key", "llama-3.3-70b", "")
	if err != nil {
		t.Fatalf("Expected no error for valid config, got: %v", err)
	}
	if parser == nil {
		t.Fatal("Expected non-nil parser")
		return
	}
	if parser.provider != ProviderGroq {
		t.Errorf("Expected provider %v, got %v", ProviderGroq, parser.provider)
	}
	if parser.model != "llama-3.3-70b" {
		t.Errorf("Expected model llama-3.3-70b, got %v", parser.model)
	}
}

func TestNewOpenAIIntentParser_Cerebras(t *testing.T) {
	t.Parallel()
	parser, err := newOpenAIIntentParser(context.Background(), ProviderCerebras, "test-key", "gpt-oss-120b", "")
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}
	if parser == nil {
		t.Fatal("Expected non-nil parser")
		return
	}
	if parser.provider != ProviderCerebras {
		t.Errorf("Expected provider %v, got %v", ProviderCerebras, parser.provider)
	}
	if parser.model != "gpt-oss-120b" {
		t.Errorf("Expected model gpt-oss-120b, got %v", parser.model)
	}
}

func TestNewOpenAIIntentParser_OpenAIRequiresEndpoint(t *testing.T) {
	t.Parallel()
	parser, err := newOpenAIIntentParser(context.Background(), ProviderOpenAI, "test-key", "gpt-4o-mini", "")
	if err == nil {
		t.Fatal("Expected error for missing OpenAI endpoint")
	}
	if parser != nil {
		t.Error("Expected nil parser on error")
	}
}

func TestNewOpenAIIntentParser_OpenAIRequiresModel(t *testing.T) {
	t.Parallel()
	parser, err := newOpenAIIntentParser(context.Background(), ProviderOpenAI, "test-key", "", "http://localhost:1234/v1/")
	if err == nil {
		t.Fatal("Expected error for missing OpenAI model")
	}
	if parser != nil {
		t.Error("Expected nil parser on error")
	}
}

func TestOpenAIIntentParser_ParseNil(t *testing.T) {
	t.Parallel()
	var nilParser *openaiIntentParser
	_, err := nilParser.Parse(context.Background(), "test")
	if err == nil {
		t.Error("Expected error for nil parser")
	}
	if err.Error() != "intent parser is nil" {
		t.Errorf("Expected 'intent parser is nil' error, got: %v", err)
	}
}

func TestOpenAIIntentParser_Provider(t *testing.T) {
	t.Parallel()

	// nil parser
	var nilParser *openaiIntentParser
	if nilParser.Provider() != "" {
		t.Error("nil parser should return empty string for Provider")
	}

	// parser with provider
	parser := &openaiIntentParser{provider: ProviderGroq}
	if parser.Provider() != ProviderGroq {
		t.Errorf("Expected provider %v, got %v", ProviderGroq, parser.Provider())
	}

	parser2 := &openaiIntentParser{provider: ProviderCerebras}
	if parser2.Provider() != ProviderCerebras {
		t.Errorf("Expected provider %v, got %v", ProviderCerebras, parser2.Provider())
	}
}

func TestOpenAIIntentParser_Close(t *testing.T) {
	t.Parallel()

	// nil parser - should not panic
	var nilParser *openaiIntentParser
	err := nilParser.Close()
	if err != nil {
		t.Errorf("Close on nil parser should return nil, got: %v", err)
	}

	// parser with valid client
	parser, _ := newOpenAIIntentParser(context.Background(), ProviderGroq, "test-key", "", "")
	if parser != nil {
		err = parser.Close()
		if err != nil {
			t.Errorf("Close should return nil, got: %v", err)
		}
	}
}

func TestOpenAIIntentParser_ParseWithCancellation(t *testing.T) {
	t.Parallel()

	parser, err := newOpenAIIntentParser(context.Background(), ProviderGroq, "test-key", "", "")
	if err != nil {
		t.Fatalf("Failed to create parser: %v", err)
	}
	if parser == nil {
		t.Skip("Parser is nil, skipping test")
	}

	// Create already-canceled context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = parser.Parse(ctx, "test query")
	if err == nil {
		t.Error("Expected error for canceled context")
	}
	// Should fail due to context cancellation before API call
	if err != context.Canceled {
		t.Logf("Got error: %v (expected context.Canceled, but API may not have been called)", err)
	}
}

func TestGetProviderEndpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		provider Provider
		wantURL  string
		wantOK   bool
	}{
		{
			name:     "Groq provider",
			provider: ProviderGroq,
			wantURL:  "https://api.groq.com/openai/v1/",
			wantOK:   true,
		},
		{
			name:     "Cerebras provider",
			provider: ProviderCerebras,
			wantURL:  "https://api.cerebras.ai/v1/",
			wantOK:   true,
		},
		{
			name:     "Gemini provider (not OpenAI-compatible)",
			provider: ProviderGemini,
			wantURL:  "",
			wantOK:   false,
		},
		{
			name:     "Unknown provider",
			provider: Provider("unknown"),
			wantURL:  "",
			wantOK:   false,
		},
		{
			name:     "Empty provider",
			provider: Provider(""),
			wantURL:  "",
			wantOK:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gotURL, gotOK := ProviderEndpoint[tt.provider]
			if gotOK != tt.wantOK {
				t.Errorf("ProviderEndpoint[%v] ok = %v, want %v", tt.provider, gotOK, tt.wantOK)
			}
			if gotURL != tt.wantURL {
				t.Errorf("ProviderEndpoint[%v] = %q, want %q", tt.provider, gotURL, tt.wantURL)
			}
		})
	}
}

func TestProvider_IsOpenAICompatible(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		provider Provider
		want     bool
	}{
		{
			name:     "Gemini is not OpenAI-compatible",
			provider: ProviderGemini,
			want:     false,
		},
		{
			name:     "Groq is OpenAI-compatible",
			provider: ProviderGroq,
			want:     true,
		},
		{
			name:     "Cerebras is OpenAI-compatible",
			provider: ProviderCerebras,
			want:     true,
		},
		{
			name:     "Unknown provider is not OpenAI-compatible",
			provider: Provider("unknown"),
			want:     false,
		},
		{
			name:     "Empty provider is not OpenAI-compatible",
			provider: Provider(""),
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := tt.provider.IsOpenAICompatible()
			if got != tt.want {
				t.Errorf("Provider.IsOpenAICompatible() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOpenAIReasoningOpts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		provider Provider
		model    string
		wantLen  int
	}{
		{"groq/gpt-oss-120b", ProviderGroq, "openai/gpt-oss-120b", 1},
		{"groq/gpt-oss-20b", ProviderGroq, "openai/gpt-oss-20b", 1},
		{"groq/qwen3.8-27b", ProviderGroq, "qwen/qwen3.8-27b", 1},
		{"groq/qwen3-32b", ProviderGroq, "qwen/qwen3-32b", 1},
		{"groq/qwen-3-32b (dash form)", ProviderGroq, "qwen-3-32b", 1},
		{"groq/kimi-k2", ProviderGroq, "moonshotai/kimi-k2-instruct", 0},
		{"groq/llama-4-maverick", ProviderGroq, "meta-llama/llama-4-maverick-17b-128e-instruct", 0},
		{"cerebras/qwen-3.8-27b", ProviderCerebras, "qwen-3.8-27b", 1},
		{"cerebras/gpt-oss-120b", ProviderCerebras, "gpt-oss-120b", 1},
		{"cerebras/unknown", ProviderCerebras, "some-other-model", 0},
		{"gemini/not-applicable", ProviderGemini, "gemini-3.1-pro-preview", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := openaiReasoningOpts(tt.provider, tt.model)
			if len(got) != tt.wantLen {
				t.Errorf("openaiReasoningOpts(%v, %q) returned %d opts, want %d",
					tt.provider, tt.model, len(got), tt.wantLen)
			}
		})
	}
}

func TestIsLoopbackHTTPURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		rawURL string
		want   bool
	}{
		{"localhost http", "http://localhost:1234/v1/", true},
		{"localhost https", "https://localhost:1234/v1/", false},
		{"ipv4 loopback http", "http://127.0.0.1:8080/v1/", true},
		{"ipv6 loopback http", "http://[::1]:8080/v1/", true},
		{"remote http", "http://example.com/v1/", false},
		{"remote https", "https://api.groq.com/openai/v1/", false},
		{"lan ip http", "http://192.168.1.10:11434/v1/", false},
		{"invalid url", "://bad", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := isLoopbackHTTPURL(tt.rawURL); got != tt.want {
				t.Errorf("isLoopbackHTTPURL(%q) = %v, want %v", tt.rawURL, got, tt.want)
			}
		})
	}
}
