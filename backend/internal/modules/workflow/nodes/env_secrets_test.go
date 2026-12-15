package nodes

import "testing"

// A built-in integration authenticates with the company's own secret when
// there is one and with the platform's otherwise. Secrets itself never holds
// a platform credential, which is what keeps it out of secret-input's reach.
func TestEnvIntegrationSecret(t *testing.T) {
	env := Env{
		Secrets:         map[string]string{"SLACK_BOT_TOKEN": "company-slack", "DISCORD_BOT_TOKEN": ""},
		PlatformSecrets: map[string]string{"SLACK_BOT_TOKEN": "platform-slack", "DISCORD_BOT_TOKEN": "platform-discord", "TAVILY_API_KEY": "platform-tavily"},
	}
	tests := []struct{ name, key, want string }{
		{"the company's own secret wins", "SLACK_BOT_TOKEN", "company-slack"},
		{"an empty company secret falls back to the platform's", "DISCORD_BOT_TOKEN", "platform-discord"},
		{"platform credential", "TAVILY_API_KEY", "platform-tavily"},
		{"unknown", "TELEGRAM_BOT_TOKEN", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := env.IntegrationSecret(tt.key); got != tt.want {
				t.Fatalf("IntegrationSecret(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
	if got := (Env{}).IntegrationSecret("SLACK_BOT_TOKEN"); got != "" {
		t.Fatalf("an empty environment answered %q", got)
	}
	if _, held := env.Secrets["TAVILY_API_KEY"]; held {
		t.Fatal("a platform credential leaked into Secrets")
	}
}
