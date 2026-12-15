package logging

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
)

func TestAuditColorHandlerRedactsStructuredSecrets(t *testing.T) {
	var out bytes.Buffer
	payload := map[string]any{"secret": "actual-hook-credential", "name": "visible"}
	logger := slog.New(NewColorHandler(&out, nil)).With("password", "actual-password-value")
	logger.InfoContext(context.Background(), "webhook.created", slog.Any("payload", payload), slog.String("access_token", "actual-token-value"), slog.Group("nested", slog.String("secret", "nested-secret-value")), slog.Any("dynamic", auditLogValue{}))
	for _, secret := range []string{"actual-hook-credential", "actual-password-value", "actual-token-value", "nested-secret-value", "valuer-secret-value"} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("secret leaked: %s", out.String())
		}
	}
	if !strings.Contains(out.String(), "visible") || payload["secret"] != "actual-hook-credential" {
		t.Fatal("redaction removed useful context or mutated caller payload")
	}
}

type auditLogValue struct{}

func (auditLogValue) LogValue() slog.Value {
	return slog.GroupValue(slog.String("secret", "valuer-secret-value"))
}
