package service

import "testing"

func TestDefaultModelAllowList(t *testing.T) {
	t.Setenv("AI_ALLOWED_MODELS", "gpt-4.1-mini, gemini-2.5-flash")
	cases := []struct{ requested, configured, want string }{
		{"", "gpt-4o-mini", "gpt-4o-mini"},
		{"", "", "fallback-m"},
		{"gpt-4o-mini", "gpt-4o-mini", "gpt-4o-mini"},
		{"gpt-4.1-mini", "gpt-4o-mini", "gpt-4.1-mini"},
		{"o1-pro", "gpt-4o-mini", "gpt-4o-mini"},
		{"../../v1/models", "gemini-x", "gemini-x"},
		{"fallback-m", "configured-m", "fallback-m"},
	}
	for _, c := range cases {
		if got := defaultModel(c.requested, c.configured, "fallback-m"); got != c.want {
			t.Errorf("defaultModel(%q,%q)=%q want %q", c.requested, c.configured, got, c.want)
		}
	}
}

func TestOutputLimits(t *testing.T) {
	if clampMaxTokens(0) != defaultMaxOutputTokens || clampMaxTokens(1e9) != maxOutputTokensCap || clampMaxTokens(200) != 200 {
		t.Fatal("clampMaxTokens")
	}
	p := openAIChatPayload("m", nil, 50, 0.3)
	if p["max_completion_tokens"] != 50 || p["temperature"] != float32(0.3) {
		t.Fatalf("payload=%v", p)
	}
	if _, has := openAIChatPayload("m", nil, 0, 0)["temperature"]; has {
		t.Fatal("temperature must be omitted when unset")
	}
	g := geminiGenerationConfig(9999, 5)
	if g["maxOutputTokens"] != maxOutputTokensCap || g["temperature"] != float32(2) {
		t.Fatalf("gemini cfg=%v", g)
	}
}
