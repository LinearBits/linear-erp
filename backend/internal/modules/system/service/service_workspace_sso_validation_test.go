package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type ssoValidationPool struct {
	metricsPoolStub
	readErr   error
	enabled   bool
	issuer    string
	clientID  string
	hasSecret bool
	writes    int
}

func (p *ssoValidationPool) QueryRow(context.Context, string, ...any) pgx.Row {
	return ssoValidationRow{pool: p}
}

func (p *ssoValidationPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	p.writes++
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

type ssoValidationRow struct{ pool *ssoValidationPool }

func (r ssoValidationRow) Scan(dest ...any) error {
	if r.pool.readErr != nil {
		return r.pool.readErr
	}
	*dest[0].(*bool) = r.pool.enabled
	*dest[2].(*string) = r.pool.issuer
	*dest[3].(*string) = r.pool.clientID
	if r.pool.hasSecret {
		*dest[4].(*string) = "stored-secret"
	}
	*dest[5].(*json.RawMessage) = json.RawMessage(`[]`)
	return nil
}

func TestSsoUpdateRefusesUnreadableOrMissingIssuerBeforeWriting(t *testing.T) {
	enabled := true
	blank := "  "
	for _, tc := range []struct {
		name    string
		pool    ssoValidationPool
		req     types.UpdateTenantSsoConfigRequest
		message string
	}{
		{"stored read failure", ssoValidationPool{readErr: errors.New("database unavailable")}, types.UpdateTenantSsoConfigRequest{Enabled: &enabled}, "database unavailable"},
		{"enable without issuer", ssoValidationPool{}, types.UpdateTenantSsoConfigRequest{Enabled: &enabled}, "issuer is required"},
		{"clear active issuer", ssoValidationPool{enabled: true, issuer: "https://issuer.example"}, types.UpdateTenantSsoConfigRequest{Issuer: &blank}, "issuer is required"},
		{"enable without client ID", ssoValidationPool{issuer: "https://issuer.example", hasSecret: true}, types.UpdateTenantSsoConfigRequest{Enabled: &enabled}, "client_id is required"},
		{"enable without secret", ssoValidationPool{issuer: "https://issuer.example", clientID: "client-1"}, types.UpdateTenantSsoConfigRequest{Enabled: &enabled}, "client_secret is required"},
		{"clear active client ID", ssoValidationPool{enabled: true, issuer: "https://issuer.example", clientID: "client-1", hasSecret: true}, types.UpdateTenantSsoConfigRequest{ClientID: &blank}, "client_id is required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewService(depstest.Complete(pluginkit.ServiceDeps{DB: &tc.pool}), nil, nil).(*DefaultService)
			ctx := tenant.WithScope(t.Context(), tenant.Scope{TenantID: "tenant-1", Role: "tenant_admin"})
			if _, err := svc.UpdateTenantSsoConfig(ctx, tc.req); err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("SSO update must refuse invalid or unreadable provider configuration before discovery: %v", err)
			}
			if tc.pool.writes != 0 {
				t.Fatalf("invalid SSO update wrote %d times", tc.pool.writes)
			}
		})
	}
}
