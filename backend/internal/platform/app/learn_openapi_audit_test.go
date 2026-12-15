//go:build learn_openapi_audit

package app

import (
	"net/http/httptest"
	"os"
	"os/signal"
	"syscall"
	"testing"

	"github.com/alicebob/miniredis/v2"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/dbsafety"
)

func TestServeLearnAuditOpenAPI(t *testing.T) {
	originFile := os.Getenv("ERP_AUDIT_ORIGIN_FILE")
	if originFile == "" {
		t.Fatal("ERP_AUDIT_ORIGIN_FILE is required")
	}
	t.Setenv("REDIS_URL", "redis://"+miniredis.RunT(t).Addr())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := dbsafety.ValidateIntegrationDSN(cfg.DatabaseURL); err != nil {
		t.Fatal(err)
	}

	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := application.shutdown(); err != nil {
			t.Error(err)
		}
	}()
	server := httptest.NewServer(application.httpServer.Handler)
	defer server.Close()

	ctx, stop := signal.NotifyContext(t.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := os.WriteFile(originFile, []byte(server.URL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	<-ctx.Done()
}
