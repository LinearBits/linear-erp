package testutil

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/dbsafety"
)

// integrationDSN is a syntactically valid disposable target; these tests never connect.
const integrationDSN = "postgres://postgres:postgres@localhost:5432/linearbits_integration?sslmode=disable"

func TestIntegrationDatabaseURL(t *testing.T) {
	t.Setenv("INTEGRATION_DATABASE_URL", "")
	t.Setenv("DATABASE_URL", "postgres://custom@localhost:5432/linearbits_test?sslmode=disable")
	if got := IntegrationDatabaseURL(); got != "" {
		t.Fatalf("expected no fallback (DATABASE_URL ignored, no default DSN), got %q", got)
	}

	t.Setenv("INTEGRATION_DATABASE_URL", "REQUIRED")
	if got := IntegrationDatabaseURL(); got != "" {
		t.Fatalf("expected placeholder to count as unset, got %q", got)
	}

	t.Setenv("INTEGRATION_DATABASE_URL", " "+integrationDSN+" ")
	if got := IntegrationDatabaseURL(); got != integrationDSN {
		t.Fatalf("expected INTEGRATION_DATABASE_URL, got %q", got)
	}
}

type integrationSkipProbe struct{ testing.TB }

func (p integrationSkipProbe) Skip(args ...any) {
	panic(fmt.Sprint(args...))
}

func TestRequireIntegrationDB_SkipsWithoutExplicitURL(t *testing.T) {
	t.Setenv("DATABASE_URL", integrationDSN)
	t.Run("unset", func(t *testing.T) {
		t.Setenv("INTEGRATION_DATABASE_URL", "")
		want := "set INTEGRATION_DATABASE_URL to a dedicated disposable database"
		if testing.Short() {
			want = "skipping integration test in short mode"
		}
		require.PanicsWithValue(t, want, func() {
			RequireIntegrationDB(integrationSkipProbe{t})
		})
	})
	if !testing.Short() {
		t.Run("explicit", func(t *testing.T) {
			t.Setenv("INTEGRATION_DATABASE_URL", integrationDSN)
			require.Equal(t, integrationDSN, RequireIntegrationDB(integrationSkipProbe{t}))
		})
	}
}

func TestValidateIntegrationDatabaseDSN(t *testing.T) {
	tests := []struct {
		name    string
		dsn     string
		wantErr bool
	}{
		{name: "dedicated integration database", dsn: integrationDSN},
		{name: "dedicated test database", dsn: "postgres://postgres@db.example.com/erp_test?sslmode=require"},
		{name: "shared development database", dsn: dbsafety.DefaultSharedDevelopmentDSN, wantErr: true},
		{name: "query overrides disposable path with shared database", dsn: "postgres://postgres@localhost:5432/safety_test?dbname=linearbits&sslmode=disable", wantErr: true},
		{name: "conflicting disposable database declarations", dsn: "postgres://postgres@localhost:5432/erp_test?dbname=other_test&sslmode=disable", wantErr: true},
		{name: "matching database declarations", dsn: "postgres://postgres@localhost:5432/erp_test?dbname=erp_test&sslmode=disable"},
		{name: "tokenized CI integration database", dsn: "postgres://postgres@localhost:5432/linearbits_integration_ci?sslmode=disable"},
		{name: "incidental test substring", dsn: "postgres://postgres@localhost:5432/contest?sslmode=disable", wantErr: true},
		{name: "production token overrides integration token", dsn: "postgres://postgres@localhost:5432/linearbits_integration_prod?sslmode=disable", wantErr: true},
		{name: "production-like database name", dsn: "postgres://postgres@db.example.com/erp?sslmode=require", wantErr: true},
		{name: "invalid DSN", dsn: "://not-a-dsn", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateIntegrationDatabaseDSN(tt.dsn)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateIntegrationDatabaseDSN() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestIntegrationPoolConfigForDatabasePinsParsedDatabase(t *testing.T) {
	cfg, err := IntegrationPoolConfigForDatabase(
		"postgres://postgres@localhost:5432/linearbits_integration?dbname=linearbits_integration&sslmode=disable",
		"lb_migrate_test_fresh",
	)
	if err != nil {
		t.Fatalf("IntegrationPoolConfigForDatabase: %v", err)
	}
	if cfg.ConnConfig.Database != "lb_migrate_test_fresh" {
		t.Fatalf("database = %q, want pinned throwaway database", cfg.ConnConfig.Database)
	}
	if _, err := IntegrationPoolConfigForDatabase(integrationDSN, "linearbits"); err == nil {
		t.Fatal("expected deriving the shared development database name to fail closed")
	}
}

func TestIntegrationRLSDatabaseURL(t *testing.T) {
	t.Setenv("INTEGRATION_DATABASE_URL", integrationDSN)
	t.Setenv("INTEGRATION_RLS_DATABASE_URL", "")

	got, err := IntegrationRLSDatabaseURL()
	if err != nil {
		t.Fatalf("IntegrationRLSDatabaseURL: %v", err)
	}
	cfg, err := pgx.ParseConfig(got)
	if err != nil {
		t.Fatalf("parse RLS DSN: %v", err)
	}
	if cfg.Database != "linearbits_integration" || cfg.User != "linearbits_rls_test" {
		t.Fatalf("unexpected derived RLS target: database=%q user=%q", cfg.Database, cfg.User)
	}
}

func TestIntegrationRLSDatabaseURLRejectsDifferentDatabase(t *testing.T) {
	t.Setenv("INTEGRATION_DATABASE_URL", integrationDSN)
	t.Setenv("INTEGRATION_RLS_DATABASE_URL", "postgres://linearbits_rls_test@localhost:5432/other_test?sslmode=disable")

	if _, err := IntegrationRLSDatabaseURL(); err == nil {
		t.Fatal("expected mismatched RLS database to fail closed")
	}
}

func TestIntegrationRLSDatabaseURLRejectsWrongEffectiveUser(t *testing.T) {
	t.Setenv("INTEGRATION_DATABASE_URL", integrationDSN)
	t.Setenv("INTEGRATION_RLS_DATABASE_URL", "postgres://linearbits_rls_test@localhost:5432/linearbits_integration?user=postgres&sslmode=disable")

	if _, err := IntegrationRLSDatabaseURL(); err == nil {
		t.Fatal("expected an RLS DSN whose query overrides the login to fail closed")
	}
}

func TestIntegrationRLSDatabaseURLRejectsDifferentEndpoint(t *testing.T) {
	t.Setenv("INTEGRATION_DATABASE_URL", integrationDSN)
	t.Setenv("INTEGRATION_RLS_DATABASE_URL", "postgres://linearbits_rls_test@127.0.0.1:5432/linearbits_integration?sslmode=disable")

	if _, err := IntegrationRLSDatabaseURL(); err == nil {
		t.Fatal("expected an RLS DSN targeting a different endpoint identity to fail closed")
	}
}

func TestIntegrationRLSDatabaseURLRemovesQueryCredentialOverrides(t *testing.T) {
	t.Setenv("INTEGRATION_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/linearbits_integration?user=postgres&password=admin&sslmode=disable")
	t.Setenv("INTEGRATION_RLS_DATABASE_URL", "")

	rlsURL, err := IntegrationRLSDatabaseURL()
	if err != nil {
		t.Fatalf("IntegrationRLSDatabaseURL: %v", err)
	}
	cfg, err := pgx.ParseConfig(rlsURL)
	if err != nil {
		t.Fatalf("parse RLS DSN: %v", err)
	}
	if cfg.User != "linearbits_rls_test" {
		t.Fatalf("effective RLS user = %q, want linearbits_rls_test", cfg.User)
	}
}

func TestIsSharedDevelopmentDatabaseDSN(t *testing.T) {
	for _, name := range []string{"PGHOST", "PGPORT", "PGDATABASE", "PGUSER", "PGPASSWORD", "PGSSLMODE", "PGSERVICE", "PGSERVICEFILE"} {
		t.Setenv(name, "")
	}
	tests := []struct {
		name string
		dsn  string
		want bool
	}{
		{
			name: "exact default",
			dsn:  dbsafety.DefaultSharedDevelopmentDSN,
			want: true,
		},
		{
			name: "loopback IP different credentials and query",
			dsn:  "postgres://other:secret@127.0.0.1/linearbits?application_name=contract&sslmode=require",
			want: true,
		},
		{
			name: "localhost trailing dot",
			dsn:  "postgresql://alias@localhost.:5432/linearbits?sslmode=prefer",
			want: true,
		},
		{
			name: "keyword DSN",
			dsn:  "host=127.0.0.1 port=5432 dbname=linearbits user=alias password=secret application_name=contract",
			want: true,
		},
		{
			name: "IPv6 loopback",
			dsn:  "postgres://alias@[::1]:5432/linearbits?sslmode=disable",
			want: true,
		},
		{
			name: "local Unix socket",
			dsn:  "host=/tmp port=5432 dbname=linearbits user=alias",
			want: true,
		},
		{
			name: "dedicated database",
			dsn:  "postgres://postgres@localhost:5432/linearbits_openapi_test?sslmode=disable",
			want: false,
		},
		{
			name: "different local port",
			dsn:  "postgres://postgres@127.0.0.1:5433/linearbits?sslmode=disable",
			want: false,
		},
		{
			name: "remote database",
			dsn:  "postgres://postgres@db.example.com:5432/linearbits?sslmode=require",
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := IsSharedDevelopmentDatabaseDSN(tt.dsn)
			if err != nil {
				t.Fatalf("IsSharedDevelopmentDatabaseDSN: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsSharedDevelopmentDatabaseDSN_InvalidDSN(t *testing.T) {
	if _, err := IsSharedDevelopmentDatabaseDSN("://not-a-dsn"); err == nil {
		t.Fatal("expected invalid DSN to fail closed")
	}
}
