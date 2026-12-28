package dbsafety

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DefaultSharedDevelopmentDSN identifies the shared local development database,
// which must never be a test or migration-test target.
//
//nolint:gosec // G101: local dev default DSN constant.
const DefaultSharedDevelopmentDSN = "postgres://postgres:postgres@localhost:5432/linearbits?sslmode=disable"

type databaseEndpoint struct {
	host string
	port uint16
}

type databaseIdentity struct {
	database  string
	endpoints []databaseEndpoint
}

// ValidateIntegrationDSN rejects the shared development database and requires
// an unmistakably disposable effective database name.
func ValidateIntegrationDSN(dsn string) error {
	cfg, err := parseConfig(dsn)
	if err != nil {
		return err
	}
	if err := validateURLDatabaseRouting(dsn, cfg.Database); err != nil {
		return err
	}

	shared, err := IsSharedDevelopmentDSN(dsn)
	if err != nil {
		return err
	}
	if shared {
		return fmt.Errorf("integration tests must not use the shared development database %q", cfg.Database)
	}

	if !isDisposableDatabaseName(cfg.Database) {
		return fmt.Errorf("integration database name %q must contain a test or integration token and no production token", cfg.Database)
	}
	return nil
}

// IsSharedDevelopmentDSN compares the effective pgx connection identity while
// ignoring credentials and non-routing query parameters.
func IsSharedDevelopmentDSN(dsn string) (bool, error) {
	candidate, err := parseDatabaseIdentity(dsn, canonicalDatabaseHost)
	if err != nil {
		return false, err
	}
	shared, err := parseDatabaseIdentity(DefaultSharedDevelopmentDSN, canonicalDatabaseHost)
	if err != nil {
		return false, fmt.Errorf("parse shared development database DSN: %w", err)
	}
	return databaseIdentitiesOverlap(candidate, shared), nil
}

// SameDatabaseTarget requires the same effective database and ordered pgx
// endpoints. It is intentionally stricter than shared-development detection.
func SameDatabaseTarget(leftDSN, rightDSN string) (bool, error) {
	left, err := parseDatabaseIdentity(leftDSN, strictDatabaseHost)
	if err != nil {
		return false, err
	}
	right, err := parseDatabaseIdentity(rightDSN, strictDatabaseHost)
	if err != nil {
		return false, err
	}
	if left.database != right.database || len(left.endpoints) != len(right.endpoints) {
		return false, nil
	}
	for i := range left.endpoints {
		if left.endpoints[i] != right.endpoints[i] {
			return false, nil
		}
	}
	return true, nil
}

// ValidateRLSDSN requires the expected non-admin login and the exact same
// effective database target as the validated admin DSN.
func ValidateRLSDSN(adminDSN, rlsDSN, expectedUser string) error {
	if err := ValidateIntegrationDSN(adminDSN); err != nil {
		return fmt.Errorf("validate integration admin DSN: %w", err)
	}
	if err := ValidateIntegrationDSN(rlsDSN); err != nil {
		return fmt.Errorf("validate integration RLS DSN: %w", err)
	}

	rlsCfg, err := parseConfig(rlsDSN)
	if err != nil {
		return err
	}
	if rlsCfg.User != expectedUser {
		return fmt.Errorf("integration RLS DSN must authenticate as %q, got %q", expectedUser, rlsCfg.User)
	}
	same, err := SameDatabaseTarget(adminDSN, rlsDSN)
	if err != nil {
		return fmt.Errorf("compare integration database targets: %w", err)
	}
	if !same {
		return fmt.Errorf("integration RLS DSN must target the same database and endpoints as the admin DSN")
	}
	return nil
}

// PostgresURLWithCredentials replaces URL authority credentials and removes
// query credentials that pgx would otherwise apply afterward as overrides.
func PostgresURLWithCredentials(dsn, user, password string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(dsn))
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return "", fmt.Errorf("derive Postgres credentials: use a postgres URL")
	}
	query := parsed.Query()
	query.Del("user")
	query.Del("password")
	parsed.RawQuery = query.Encode()
	parsed.User = url.UserPassword(user, password)
	return parsed.String(), nil
}

// ConfigForDatabase derives a pgx config from a validated integration DSN and
// overwrites the parsed database field, so query parameters cannot reroute it.
func ConfigForDatabase(dsn, database string) (*pgxpool.Config, error) {
	if err := ValidateIntegrationDSN(dsn); err != nil {
		return nil, err
	}
	database = strings.TrimSpace(database)
	if database == "" || strings.ContainsRune(database, '\x00') {
		return nil, fmt.Errorf("derived database name must not be empty")
	}
	if strings.ToLower(database) != "postgres" && !isDisposableDatabaseName(database) {
		return nil, fmt.Errorf("derived database name %q must be postgres or use a disposable test/integration name", database)
	}
	cfg, err := pgxpool.ParseConfig(strings.TrimSpace(dsn))
	if err != nil {
		return nil, fmt.Errorf("parse database pool DSN: %w", err)
	}
	cfg.ConnConfig.Database = database
	return cfg, nil
}

func parseConfig(dsn string) (*pgx.ConnConfig, error) {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return nil, fmt.Errorf("database DSN must not be empty")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database DSN: %w", err)
	}
	if strings.TrimSpace(cfg.Database) == "" {
		return nil, fmt.Errorf("database DSN must select a database")
	}
	return cfg, nil
}

func validateURLDatabaseRouting(dsn, effectiveDatabase string) error {
	parsed, err := url.Parse(strings.TrimSpace(dsn))
	//nolint:nilerr // intentional fallback/not-found return
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return nil
	}
	values, present := parsed.Query()["dbname"]
	if !present {
		return nil
	}
	if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
		return fmt.Errorf("database DSN must contain exactly one non-empty dbname query value")
	}
	pathDatabase := strings.TrimPrefix(parsed.Path, "/")
	if pathDatabase != "" && pathDatabase != values[0] {
		return fmt.Errorf("database DSN has conflicting path database %q and dbname query value %q", pathDatabase, values[0])
	}
	if effectiveDatabase != values[0] {
		return fmt.Errorf("database DSN dbname query value %q does not match effective database %q", values[0], effectiveDatabase)
	}
	return nil
}

func parseDatabaseIdentity(dsn string, normalizeHost func(string) string) (databaseIdentity, error) {
	cfg, err := parseConfig(dsn)
	if err != nil {
		return databaseIdentity{}, err
	}
	if err := validateURLDatabaseRouting(dsn, cfg.Database); err != nil {
		return databaseIdentity{}, err
	}
	identity := databaseIdentity{
		database: cfg.Database,
		endpoints: []databaseEndpoint{{
			host: normalizeHost(cfg.Host),
			port: cfg.Port,
		}},
	}
	for _, fallback := range cfg.Fallbacks {
		identity.endpoints = append(identity.endpoints, databaseEndpoint{
			host: normalizeHost(fallback.Host),
			port: fallback.Port,
		})
	}
	return identity, nil
}

func databaseIdentitiesOverlap(left, right databaseIdentity) bool {
	if left.database != right.database {
		return false
	}
	for _, leftEndpoint := range left.endpoints {
		for _, rightEndpoint := range right.endpoints {
			if leftEndpoint == rightEndpoint {
				return true
			}
		}
	}
	return false
}

func canonicalDatabaseHost(host string) string {
	host = strictDatabaseHost(host)
	if host == "" || host == "localhost" || strings.HasPrefix(host, "/") {
		return "local"
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip != nil && ip.IsLoopback() {
		return "local"
	}
	return host
}

func strictDatabaseHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

func isDisposableDatabaseName(database string) bool {
	tokens := strings.FieldsFunc(strings.ToLower(strings.TrimSpace(database)), func(r rune) bool {
		return r == '_' || r == '-' || r == '.'
	})
	foundDisposableToken := false
	for _, token := range tokens {
		switch token {
		case "prod", "production", "staging", "development", "dev":
			return false
		case "test", "integration":
			foundDisposableToken = true
		}
	}
	return foundDisposableToken
}

// IntegrationDatabaseURL returns INTEGRATION_DATABASE_URL, or "" when unset
// or placeholder ("REQUIRED"). It never falls back to DATABASE_URL.
func IntegrationDatabaseURL() string {
	u := strings.TrimSpace(os.Getenv("INTEGRATION_DATABASE_URL"))
	if strings.Contains(u, "REQUIRED") {
		return ""
	}
	return u
}
