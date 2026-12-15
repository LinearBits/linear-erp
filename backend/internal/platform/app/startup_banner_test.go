package app

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestMaskSecret(t *testing.T) {
	if maskSecret("") != "not set" {
		t.Fatal()
	}
	// No character of the secret may reach the log.
	if got := maskSecret("QZQZ9876KJKJ"); strings.ContainsAny(got, "QZ9876KJ") || got != "set (12 chars)" {
		t.Fatalf("maskSecret leaked part of the secret: %q", got)
	}
}

func TestMaskDSN(t *testing.T) {
	if maskDSN("") != "not set" {
		t.Fatal()
	}
	if maskDSN("postgres://user:pass@host:5432/db") == "" {
		t.Fatal()
	}
	if maskDSN("nope") != "****" {
		t.Fatal()
	}
}

// A password may contain "@"; the driver reads the credentials up to the last
// one, and so must the mask.
func TestMaskDSN_PasswordWithAtSign(t *testing.T) {
	cases := map[string]string{
		"postgres://app:p@ssw0rd@10.0.0.5:5432/erp": "postgres://****:****@10.0.0.5:5432/erp",
		"redis://default:pa@ss@10.0.0.6:6379":       "redis://****:****@10.0.0.6:6379",
		"host=db user=app password=p@ssw0rd":        "****",
	}
	for dsn, want := range cases {
		if got := maskDSN(dsn); got != want {
			t.Errorf("maskDSN(%q) = %q, want %q", dsn, got, want)
		}
		if got := maskURL(dsn); got != want {
			t.Errorf("maskURL(%q) = %q, want %q", dsn, got, want)
		}
	}
}

func TestMaskURL(t *testing.T) {
	if maskURL("") != "not configured" {
		t.Fatal()
	}
	if maskURL("redis://u:p@h:6379") == "" {
		t.Fatal()
	}
}

func TestEnabledStrNonEmpty(t *testing.T) {
	if enabledStr(true) != "enabled" || enabledStr(false) != "disabled" {
		t.Fatal()
	}
	if nonEmpty("", "fb") != "fb" || nonEmpty("x", "fb") != "x" {
		t.Fatal()
	}
}

func TestLogStartupBanner(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(logging.NewContextAttrsHandler(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))))
	t.Cleanup(func() { slog.SetDefault(prev) })

	LogStartupBanner(platformcfg.Config{
		AppEnv: "test", AppName: "n", HTTPPort: "8080", LogLevel: "info",
	})

	logs := buf.String()
	if !strings.Contains(logs, `"event":"server.startup.banner"`) {
		t.Fatalf("expected startup banner log, got: %s", logs)
	}
	if !strings.Contains(logs, `"event":"server.startup.banner_end"`) {
		t.Fatalf("expected startup banner_end log, got: %s", logs)
	}
}
