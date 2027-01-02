//go:build integration

package erp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TestPlatformWorkspaceSession_EnsuresOwnerEmployeeAndOpensTill proves that a
// Platform Owner (or delegated erp-platform:manage admin) opening the platform
// workspace receives an active linked employee in the selected company, carries
// EmployeeID on session claims, and can open a POS till without hitting
// "your user is not linked to an employee of this company". A view-only
// delegated admin (erp-platform:view) must remain read-only and must NOT be
// provisioned an employee row.
func TestPlatformWorkspaceSession_EnsuresOwnerEmployeeAndOpensTill(t *testing.T) {
	ctx := context.Background()
	rt, pool := openIntegrationRuntime(ctx, t)

	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	registerID := uuid.NewString()
	ownerProfileID := uuid.NewString()
	viewerProfileID := uuid.NewString()
	ownerEmail := uniqueEmail("platform-owner-till")
	viewerEmail := uniqueEmail("platform-viewer-till")

	t.Cleanup(func() {
		bctx := tenant.BypassContext(context.Background())
		_, _ = pool.Exec(bctx, `DELETE FROM cashier_sessions WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(bctx, `DELETE FROM registers WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(bctx, `DELETE FROM employees WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(bctx, `DELETE FROM user_roles WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(bctx, `DELETE FROM workspace_members WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(bctx, `DELETE FROM companies WHERE tenant_id = $1::uuid`, tenantID)
		_, _ = pool.Exec(bctx, `DELETE FROM tenants WHERE id = $1::uuid`, tenantID)
	})

	bctx := tenant.BypassContext(ctx)
	_, err := pool.Exec(bctx, `
		INSERT INTO tenants (id, name, code, tenant_type, is_active, archived, created_at, updated_at)
		VALUES ($1::uuid, 'Platform Till Test', 'PLTILL', 'organization', true, false, NOW(), NOW())`,
		tenantID)
	require.NoError(t, err)
	_, err = pool.Exec(bctx, `
		INSERT INTO companies (id, tenant_id, name, code, currency, is_active, archived, created_at, updated_at)
		VALUES ($1, $2::uuid, 'Noor Shop Test', 'NOOR-TEST', 'EGP', true, false, NOW(), NOW())`,
		companyID, tenantID)
	require.NoError(t, err)
	_, err = pool.Exec(bctx, `
		INSERT INTO registers (id, tenant_id, company_id, name, register_number, status, is_active, archived, created_at, updated_at)
		VALUES ($1, $2::uuid, $3, 'Noor Shop Register', 'REG-1', 'closed', true, false, NOW(), NOW())`,
		registerID, tenantID, companyID)
	require.NoError(t, err)

	ownerIdentity := &PadIdentity{
		ProfileID:       ownerProfileID,
		Email:           ownerEmail,
		DisplayName:     "Community Admin",
		EmailVerified:   true,
		IsPlatformOwner: true,
	}
	ownerClaims, err := rt.resolvePlatformWorkspaceSessionClaims(ctx, ownerIdentity, tenantID, companyID)
	require.NoError(t, err)
	require.NotNil(t, ownerClaims)
	require.Equal(t, "tenant_admin", ownerClaims.Role)
	require.NotEmpty(t, ownerClaims.EmployeeID, "platform owner claims must include ensured company employee_id")

	var empCount int
	var empUserID, empStatus string
	err = pool.QueryRow(bctx, `
		SELECT COUNT(*), COALESCE(MIN(user_id::text), ''), COALESCE(MIN(employment_status), '')
		  FROM employees
		 WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND deleted_at IS NULL`,
		tenantID, companyID, ownerClaims.EmployeeID).Scan(&empCount, &empUserID, &empStatus)
	require.NoError(t, err)
	require.Equal(t, 1, empCount)
	require.Equal(t, ownerClaims.UserID, empUserID)
	require.Equal(t, "active", empStatus)

	// Configure PadSessionResolver to authenticate as the platform owner and call openPosSession over HTTP.
	rt.padSessionResolver = func(_ context.Context, _ *http.Request) (*PadIdentity, int, string) {
		return ownerIdentity, http.StatusOK, ""
	}
	// Pin platform tenant cache to this test tenant so resolveRequestSessionClaims routes through resolvePlatformWorkspaceSessionClaims.
	rt.platformCacheMu.Lock()
	rt.platformTenantIDCache = tenantID
	rt.platformTenantExp = ownerClaims.ExpiresAt.Time
	rt.platformCacheMu.Unlock()

	reqBody := `{"register_id":"` + registerID + `","opening_balance":0,"session_data":{}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/functions/openPosSession", strings.NewReader(reqBody))
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-ID", tenantID)
	req.Header.Set("X-Company-ID", companyID)
	rec := httptest.NewRecorder()
	rt.Handler().ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, "openPosSession response: %s", rec.Body.String())

	var payload map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	sessionObj, _ := payload["session"].(map[string]any)
	if sessionObj == nil {
		if dataObj, ok := payload["data"].(map[string]any); ok {
			sessionObj, _ = dataObj["session"].(map[string]any)
		}
	}
	require.NotNil(t, sessionObj, "expected session object in openPosSession response: %s", rec.Body.String())
	require.Equal(t, ownerClaims.EmployeeID, sessionObj["cashier_id"])

	// A view-only delegate must NOT be provisioned an employee row.
	viewerIdentity := &PadIdentity{
		ProfileID:          viewerProfileID,
		Email:              viewerEmail,
		DisplayName:        "View Admin",
		EmailVerified:      true,
		CanViewERPPlatform: true,
	}
	viewerClaims, err := rt.resolvePlatformWorkspaceSessionClaims(ctx, viewerIdentity, tenantID, companyID)
	require.NoError(t, err)
	require.NotNil(t, viewerClaims)
	require.Equal(t, "viewer", viewerClaims.Role)
	require.Empty(t, viewerClaims.EmployeeID, "view-only delegate must not be provisioned an employee record")

	var viewerEmpCount int
	err = pool.QueryRow(bctx, `
		SELECT COUNT(*) FROM employees
		 WHERE tenant_id = $1::uuid AND company_id = $2 AND user_id::text = $3 AND deleted_at IS NULL`,
		tenantID, companyID, viewerClaims.UserID).Scan(&viewerEmpCount)
	require.NoError(t, err)
	require.Equal(t, 0, viewerEmpCount)
}
