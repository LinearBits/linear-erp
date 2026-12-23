package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestWorkspacePoliciesDBPaths(t *testing.T) {
	ctx := workspaceTenantContext()
	pool := &workspacePhase2Pool{
		row: workspacePhase2Row{values: []any{"admins", (*int)(nil)}},
		tag: pgconn.NewCommandTag("UPDATE 1"),
	}
	svc := &DefaultService{dbPool: pool}

	got, err := svc.GetTenantWorkspacePolicies(ctx, struct{}{})
	if err != nil {
		t.Fatalf("get policies: %v", err)
	}
	if got.MfaEnforcement != "admins" {
		t.Fatalf("unexpected policies: %+v", got)
	}

	mfa := "all"
	updated, err := svc.UpdateTenantWorkspacePolicies(ctx, types.UpdateWorkspacePoliciesRequest{MfaEnforcement: &mfa})
	if err != nil {
		t.Fatalf("update policies: %v", err)
	}
	if updated.MfaEnforcement != "all" || !strings.Contains(pool.lastExecSQL, "mfa_enforcement = $2") {
		t.Fatalf("expected update query and response, sql=%q res=%+v", pool.lastExecSQL, updated)
	}

	bad := "owners"
	if _, err := svc.UpdateTenantWorkspacePolicies(ctx, types.UpdateWorkspacePoliciesRequest{MfaEnforcement: &bad}); err == nil {
		t.Fatal("expected invalid mfa error")
	}
	if _, err := svc.GetTenantWorkspacePolicies(context.Background(), struct{}{}); err == nil {
		t.Fatal("expected missing tenant error")
	}
}

// The delete itself, the typed name and the restore are covered on a real
// database by TestWorkspaceLifecycle in package erp.
func TestDeleteTenantWorkspaceRefusals(t *testing.T) {
	manager := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "user-2", Role: "manager"})
	owner := &DefaultService{dbPool: &workspacePhase2Pool{row: workspacePhase2Row{values: []any{""}}}}
	if _, err := owner.DeleteTenantWorkspace(manager, types.DeleteTenantWorkspaceRequest{ConfirmationName: "Acme"}); !apperr.IsForbidden(err) {
		t.Fatalf("a non-owner deleted the workspace: %v", err)
	}
	for _, status := range []string{"active", "trialing", "past_due", "unpaid", "paused", "incomplete"} {
		open := &DefaultService{dbPool: &workspacePhase2Pool{row: workspacePhase2Row{values: []any{status}}}}
		if _, err := open.DeleteTenantWorkspace(workspaceTenantContext(), types.DeleteTenantWorkspaceRequest{ConfirmationName: "Acme"}); !apperr.IsConflict(err) {
			t.Fatalf("a workspace whose subscription is %s was deleted while Stripe can still bill it: %v", status, err)
		}
	}
}

func TestWorkspaceCopyIsForTheOwnerAlone(t *testing.T) {
	scope := tenant.Scope{TenantID: "tenant-1", UserID: "user-1", Role: "tenant_admin"}
	if _, err := requireWorkspaceOwner(tenant.WithScope(context.Background(), scope)); err != nil {
		t.Fatalf("owner: %v", err)
	}
	for name, change := range map[string]func(*tenant.Scope){
		"company admin":    func(s *tenant.Scope) { s.Role = "company_admin" },
		"operator":         func(s *tenant.Scope) { s.Role = "platform_admin" },
		"impersonated":     func(s *tenant.Scope) { s.ImpersonatorID = "support-1" },
		"without a tenant": func(s *tenant.Scope) { s.TenantID = "" },
	} {
		changed := scope
		change(&changed)
		if _, err := requireWorkspaceOwner(tenant.WithScope(context.Background(), changed)); err == nil {
			t.Errorf("%s can take a copy of the workspace", name)
		}
	}
}

func TestTenantSsoConfigDBPaths(t *testing.T) {
	ctx := workspaceTenantContext()
	row := workspacePhase2Row{values: []any{true, "Okta", "https://issuer.example", "cid", "enc:v1:secret", json.RawMessage(`["example.com"]`), true, "nile"}}
	pool := &workspacePhase2Pool{row: row, tag: pgconn.NewCommandTag("UPDATE 1")}
	svc := &DefaultService{dbPool: pool}
	svc.cfg.AppBaseURL, svc.cfg.AppBaseDomain = "https://app.example.com", "example.com"

	cfg, err := svc.GetTenantSsoConfig(ctx, struct{}{})
	if err != nil {
		t.Fatalf("get sso: %v", err)
	}
	if !cfg.Enabled || !cfg.HasClientSecret || len(cfg.DomainAllowlist) != 1 || cfg.DomainAllowlist[0] != "example.com" || !cfg.TrustProviderEmail {
		t.Fatalf("unexpected sso config: %+v", cfg)
	}
	// The address to register with the identity provider: the sign-in page
	// on the workspace's own address.
	if cfg.SignInRedirectURI != "https://nile.example.com/login" {
		t.Fatalf("sign-in redirect URI = %q", cfg.SignInRedirectURI)
	}

	enabled := false
	label, clientID := " Workforce ", " client "
	allowlist := []string{"example.com", "linearbits.com"}
	if _, err := svc.UpdateTenantSsoConfig(ctx, types.UpdateTenantSsoConfigRequest{
		Enabled:         &enabled,
		ProviderLabel:   &label,
		ClientID:        &clientID,
		DomainAllowlist: allowlist,
	}); err != nil {
		t.Fatalf("update sso: %v", err)
	}
	if !strings.Contains(pool.lastExecSQL, "oidc_enabled") || !strings.Contains(pool.lastExecSQL, "oidc_domain_allowlist") {
		t.Fatalf("expected sso update SQL, got %q", pool.lastExecSQL)
	}
	if strings.Contains(pool.lastExecSQL, "oidc_trust_provider_email") {
		t.Fatalf("an update without trust_provider_email must keep the saved setting: %q", pool.lastExecSQL)
	}
	trust := true
	if _, err := svc.UpdateTenantSsoConfig(ctx, types.UpdateTenantSsoConfigRequest{TrustProviderEmail: &trust}); err != nil {
		t.Fatalf("update trust_provider_email: %v", err)
	}
	if !strings.Contains(pool.lastExecSQL, "oidc_trust_provider_email = $2") {
		t.Fatalf("expected trust_provider_email update SQL, got %q", pool.lastExecSQL)
	}

	if _, err := svc.DeleteTenantSsoConfig(ctx, struct{}{}); err != nil {
		t.Fatalf("delete sso: %v", err)
	}
	if !strings.Contains(pool.lastExecSQL, "oidc_client_secret_enc = NULL") || !strings.Contains(pool.lastExecSQL, "oidc_trust_provider_email = FALSE") {
		t.Fatalf("expected delete sso SQL, got %q", pool.lastExecSQL)
	}
}

func TestLoadTenantOIDCCarriesTrustProviderEmail(t *testing.T) {
	boxSvc := testWorkspaceService()
	enc, err := boxSvc.encryptWorkspaceSecret("tenant-1", "client-secret")
	if err != nil {
		t.Fatal(err)
	}
	for _, trust := range []bool{false, true} {
		row := workspacePhase2Row{values: []any{true, "Entra ID", "https://login.microsoftonline.com/x/v2.0", "cid", enc, json.RawMessage(`[]`), trust}}
		svc := &DefaultService{dbPool: &workspacePhase2Pool{row: row}, workspaceSecrets: boxSvc.workspaceSecrets}
		cfg, err := svc.LoadTenantOIDCForTenantID(context.Background(), "tenant-1")
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if cfg.TrustProviderEmail != trust {
			t.Fatalf("TrustProviderEmail = %v, want %v", cfg.TrustProviderEmail, trust)
		}
	}
}

func workspaceTenantContext() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "user-1",
		Role:      "tenant_admin",
	})
}

type workspacePhase2Pool struct {
	row         workspacePhase2Row
	rows        *workspaceRows
	tag         pgconn.CommandTag
	err         error
	lastExecSQL string
}

func (p *workspacePhase2Pool) Begin(context.Context) (pgx.Tx, error) {
	return workspacePhase2Tx{pool: p}, nil
}

// workspacePhase2Tx runs on the pool, whose lastExecSQL keeps the change and not
// its audit entry.
type workspacePhase2Tx struct {
	pgx.Tx
	pool *workspacePhase2Pool
}

func (tx workspacePhase2Tx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "INSERT INTO audit_logs") {
		return pgconn.NewCommandTag("INSERT 0 1"), tx.pool.err
	}
	return tx.pool.Exec(ctx, sql, args...)
}

func (tx workspacePhase2Tx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return tx.pool.QueryRow(ctx, sql, args...)
}

func (workspacePhase2Tx) Commit(context.Context) error   { return nil }
func (workspacePhase2Tx) Rollback(context.Context) error { return nil }

func (p *workspacePhase2Pool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

func (p *workspacePhase2Pool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.lastExecSQL = sql
	if p.err != nil {
		return pgconn.CommandTag{}, p.err
	}
	if p.tag.String() == "" {
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	return p.tag, nil
}

func (p *workspacePhase2Pool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if p.err != nil {
		return nil, p.err
	}
	if p.rows == nil {
		return &workspaceRows{}, nil
	}
	p.rows.idx = -1
	return p.rows, nil
}

func (p *workspacePhase2Pool) QueryRow(context.Context, string, ...any) pgx.Row {
	if p.err != nil {
		return workspacePhase2Row{err: p.err}
	}
	return p.row
}

type workspacePhase2Row struct {
	values []any
	err    error
}

func (r workspacePhase2Row) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return assignWorkspaceValues(dest, r.values)
}

type workspaceRows struct {
	rows [][]any
	idx  int
	err  error
}

func (r *workspaceRows) Close() {}
func (r *workspaceRows) Err() error {
	return r.err
}
func (r *workspaceRows) CommandTag() pgconn.CommandTag { return pgconn.NewCommandTag("SELECT 1") }
func (r *workspaceRows) FieldDescriptions() []pgconn.FieldDescription {
	return nil
}
func (r *workspaceRows) Next() bool {
	r.idx++
	return r.idx < len(r.rows)
}
func (r *workspaceRows) Scan(dest ...any) error {
	if r.idx < 0 || r.idx >= len(r.rows) {
		return errors.New("row index out of range")
	}
	return assignWorkspaceValues(dest, r.rows[r.idx])
}
func (r *workspaceRows) Values() ([]any, error) {
	if r.idx < 0 || r.idx >= len(r.rows) {
		return nil, errors.New("row index out of range")
	}
	return r.rows[r.idx], nil
}
func (r *workspaceRows) RawValues() [][]byte  { return nil }
func (r *workspaceRows) Conn() *pgx.Conn      { return nil }
func (r *workspaceRows) TypeMap() *pgtype.Map { return pgtype.NewMap() }

func assignWorkspaceValues(dest []any, values []any) error {
	if len(dest) > len(values) {
		return errors.New("not enough values")
	}
	for i := range dest {
		switch d := dest[i].(type) {
		case *string:
			switch v := values[i].(type) {
			case string:
				*d = v
			case json.RawMessage:
				*d = string(v)
			}
		case *bool:
			if v, ok := values[i].(bool); ok {
				*d = v
			}
		case *float64:
			if v, ok := values[i].(float64); ok {
				*d = v
			}
		case *json.RawMessage:
			switch v := values[i].(type) {
			case json.RawMessage:
				*d = append((*d)[:0], v...)
			case string:
				*d = json.RawMessage(v)
			}
		case *time.Time:
			if v, ok := values[i].(time.Time); ok {
				*d = v
			}
		case **int:
			if v, ok := values[i].(*int); ok {
				*d = v
			}
		case **time.Time:
			if v, ok := values[i].(*time.Time); ok {
				*d = v
			}
		default:
			return errors.New("unsupported scan destination")
		}
	}
	return nil
}

var _ db.Pool = (*workspacePhase2Pool)(nil)
