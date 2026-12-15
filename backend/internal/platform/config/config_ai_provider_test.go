package config

import (
	"strings"
	"testing"
)

func TestLoadReadsTheClaudeProviderSettings(t *testing.T) {
	clearEnv(t)
	t.Setenv("JWT_SECRET", "test-secret")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.AnthropicAPIKey != "" || cfg.AnthropicModel != "claude-opus-5-5" || cfg.AIProvider != "" {
		t.Fatalf("defaults = key %q, model %q, provider %q", cfg.AnthropicAPIKey, cfg.AnthropicModel, cfg.AIProvider)
	}

	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	t.Setenv("ANTHROPIC_MODEL", "claude-fable-5-2")
	t.Setenv("AI_PROVIDER", " Anthropic ")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.AnthropicAPIKey != "sk-test" || cfg.AnthropicModel != "claude-fable-5-2" || cfg.AIProvider != "anthropic" {
		t.Fatalf("loaded = key set %t, model %q, provider %q", cfg.AnthropicAPIKey != "", cfg.AnthropicModel, cfg.AIProvider)
	}
}

func TestLoadRefusesADefaultProviderItCannotCall(t *testing.T) {
	cases := []struct {
		name, provider string
		env            map[string]string
		want           string
	}{
		{"an unknown provider", "claude", map[string]string{"ANTHROPIC_API_KEY": "k"}, "AI_PROVIDER must be anthropic, gemini or openai"},
		{"Claude without its key", "anthropic", map[string]string{"GEMINI_API_KEY": "g"}, "ANTHROPIC_API_KEY is required when AI_PROVIDER is anthropic"},
		{"Gemini without its key", "gemini", map[string]string{"ANTHROPIC_API_KEY": "k"}, "GEMINI_API_KEY is required when AI_PROVIDER is gemini"},
		{"OpenAI without its key", "openai", nil, "OPENAI_API_KEY is required when AI_PROVIDER is openai"},
		{"Claude with its key", "anthropic", map[string]string{"ANTHROPIC_API_KEY": "k", "GEMINI_API_KEY": "g"}, ""},
		{"OpenAI with its key", "OPENAI", map[string]string{"OPENAI_API_KEY": "o"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("JWT_SECRET", "test-secret")
			t.Setenv("AI_PROVIDER", tc.provider)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			_, err := Load()
			switch {
			case tc.want == "" && err != nil:
				t.Fatalf("Load() error: %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("Load() error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestProductionNeedsAModelForAConfiguredClaudeKey(t *testing.T) {
	cfg := &Config{AppEnv: EnvProduction, AnthropicAPIKey: "k"}
	if err := validateIntegrationPairs(cfg); err == nil || !strings.Contains(err.Error(), "ANTHROPIC_MODEL is required") {
		t.Fatalf("err = %v, want ANTHROPIC_MODEL required", err)
	}
	cfg.AnthropicModel = "claude-opus-5-5"
	if err := validateIntegrationPairs(cfg); err != nil {
		t.Fatalf("err = %v", err)
	}
	// Outside production a key alone is enough: the default model answers.
	if err := validateIntegrationPairs(&Config{AppEnv: EnvDevelopment, AnthropicAPIKey: "k"}); err != nil {
		t.Fatalf("development err = %v", err)
	}
}
