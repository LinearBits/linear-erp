package main

import (
	"os"
	"testing"
)

func TestValidateIntegrationMigrationTarget(t *testing.T) {
	const integrationDSN = "postgres://postgres@localhost:5432/linearbits_integration?sslmode=disable"
	t.Setenv("INTEGRATION_DATABASE_URL", integrationDSN)

	if err := validateIntegrationMigrationTarget(integrationDSN); err != nil {
		t.Fatalf("expected matching integration target to pass: %v", err)
	}
}

func TestValidateIntegrationMigrationTargetFailsClosed(t *testing.T) {
	tests := []struct {
		name      string
		requested string
		effective string
	}{
		{
			name:      "missing requested target",
			effective: "postgres://postgres@localhost:5432/linearbits_integration?sslmode=disable",
		},
		{
			name:      "effective shared database",
			requested: "postgres://postgres@localhost:5432/linearbits_integration?sslmode=disable",
			effective: "postgres://postgres@localhost:5432/linearbits?sslmode=disable",
		},
		{
			name:      "different disposable database",
			requested: "postgres://postgres@localhost:5432/linearbits_integration?sslmode=disable",
			effective: "postgres://postgres@localhost:5432/other_test?sslmode=disable",
		},
		{
			name:      "query database override",
			requested: "postgres://postgres@localhost:5432/safety_test?dbname=linearbits&sslmode=disable",
			effective: "postgres://postgres@localhost:5432/safety_test?dbname=linearbits&sslmode=disable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("INTEGRATION_DATABASE_URL", tt.requested)
			if err := validateIntegrationMigrationTarget(tt.effective); err == nil {
				t.Fatal("expected unsafe migration target to fail closed")
			}
		})
	}
}

// These invocations run against real databases. One the command would misread
// stops before anything is opened.
func TestCheckArgs(t *testing.T) {
	orig := os.Args
	defer func() { os.Args = orig }()

	for _, ok := range [][]string{{"migrate"}, {"migrate", "--dry-run"}} {
		os.Args = ok
		if err := checkArgs(); err != nil {
			t.Errorf("%v refused: %v", ok, err)
		}
	}
	for _, bad := range [][]string{
		{"migrate", "--dryrun"},
		{"migrate", "--table", "erp_schema_migrations"},
		{"migrate", "up"},
	} {
		os.Args = bad
		if err := checkArgs(); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}
