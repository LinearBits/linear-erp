package workflow

import (
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/email"
)

// buildEmailService hands the host's email service to the nodes, or a nil
// interface when the host has none. A nil *email.Service must not be wrapped:
// the interface would be non-nil and the email nodes would call into it.
func buildEmailService(svc *email.Service) nodes.EmailService {
	if svc == nil {
		return nil
	}
	return svc
}

// configSecrets is the duck-typed interface used to extract the Slack token from
// platform config without importing the config package (avoids import cycles).
type configSecrets interface {
	GetSlackBotToken() string
}

// buildSecrets assembles the workflow runtime secret map from ERP config, so
// nodes can access external service keys without requiring the user to embed
// them in the workflow graph. Config is passed as any to avoid import cycles.
func buildSecrets(cfg any) map[string]string {
	cs, ok := cfg.(configSecrets)
	if !ok {
		return nil
	}
	if token := cs.GetSlackBotToken(); token != "" {
		return map[string]string{"SLACK_BOT_TOKEN": token}
	}
	return nil
}
