package app

import (
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
)

// buildPlatformEmailService constructs the shared transactional email service.
// When externalSend is provided and ERP SMTP/Resend env settings are absent,
// outbound mail delegates directly to the host Pad mail service (externalFiles
// for an email with files, when the host can send one).
func buildPlatformEmailService(cfg platformcfg.Config, externalSend platformemail.ExternalSendFunc, externalFiles platformemail.ExternalFilesFunc) *platformemail.Service {
	return platformemail.NewService(platformemail.NewDeliverer(platformemail.Config{
		Host:              cfg.SMTPHost,
		Port:              cfg.SMTPPort,
		User:              cfg.SMTPUser,
		Pass:              cfg.SMTPPass,
		From:              cfg.SMTPFrom,
		ResendAPIKey:      cfg.ResendAPIKey,
		ExternalSendFunc:  externalSend,
		ExternalFilesFunc: externalFiles,
	}))
}

// NOTE: SMS delivery (Twilio) is wired directly in
// internal/adapters/http/integrations_comms.go (handleSendSMS) rather than
// through a composition-root platformsms.Service instance; there is
// currently no second call site that needs the shared builder.
