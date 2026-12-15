package config

import "strings"

// HTTPSRedirectEnabled reports whether the server should redirect plaintext
// requests to HTTPS. "auto" (the default) redirects outside development, which
// is correct behind a TLS-terminating edge. A shared host uses APP_ENV=staging
// or production so the redirect stays on. Stacks that serve plain HTTP with
// nothing in front must set HTTPS_REDIRECT=off, otherwise every API call is
// redirected to a scheme nothing listens on.
func (c Config) HTTPSRedirectEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(c.HTTPSRedirect)) {
	case "on", "true", "1", "yes":
		return true
	case "off", "false", "0", "no":
		return false
	default:
		return !c.AppEnv.IsDevelopment()
	}
}

// OwnerDSN is the database URL of the schema owner (migrations, seed, backups).
func (c Config) OwnerDSN() string {
	if c.OwnerDatabaseURL != "" {
		return c.OwnerDatabaseURL
	}
	return c.DatabaseURL
}

// GetTavilyAPIKey returns the Tavily API key for the workflow runtime.
func (c Config) GetTavilyAPIKey() string { return c.TavilyAPIKey }

// GetDiscordBotToken returns the Discord bot token.
func (c Config) GetDiscordBotToken() string { return c.DiscordBotToken }

// GetTelegramBotToken returns the Telegram bot token.
func (c Config) GetTelegramBotToken() string { return c.TelegramBotToken }

// GetSlackBotToken returns the Slack bot token.
func (c Config) GetSlackBotToken() string { return c.SlackBotToken }

// GetWhatsAppAccessToken returns the WhatsApp access token.
func (c Config) GetWhatsAppAccessToken() string { return c.WhatsAppAccessToken }

// GetWhatsAppPhoneNumberID returns the WhatsApp phone number ID.
func (c Config) GetWhatsAppPhoneNumberID() string { return c.WhatsAppPhoneNumberID }
