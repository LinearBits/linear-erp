//go:build integration

package identity

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Somebody whose last working day is over signs in at no till, by badge or by
// PIN, although their employment was not ended yet. The day is the company's.
func TestLastWorkingDayEndsTillAccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, userID, employeeID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Last day", "Last day")
	t.Cleanup(func() {
		for _, table := range []string{"employees", "workspace_members", "companies"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := pool.Exec(ctx, q, args...)
		require.NoError(t, err)
	}
	// Cairo is ahead of UTC: 30 June ends there at 21:00 UTC.
	exec(`UPDATE companies SET timezone = 'Africa/Cairo' WHERE id = $1`, companyID)
	exec(`INSERT INTO workspace_members (id, tenant_id, email, status) VALUES ($1, $2, $3, 'active')`, userID, tenantID, userID+"@example.test")
	exec(`INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, employment_status, leaving_status, pos_role, badge_id, pos_pin_fingerprint, termination_date)
		VALUES ($1, $2, $3, $4, 'Leaver', 'active', 'resigned', 'cashier', 'B-1', 'fp-1', '2026-06-30')`, employeeID, tenantID, companyID, userID)

	port := New(pool)
	for _, tc := range []struct {
		at    string
		works bool
	}{{"2026-06-30T20:59:00Z", true}, {"2026-06-30T21:00:00Z", false}, {"2026-07-02T00:00:00Z", false}} {
		at, err := time.Parse(time.RFC3339, tc.at)
		require.NoError(t, err)
		port.now = func() time.Time { return at }
		want := ""
		if tc.works {
			want = userID
		}
		byBadge, err := port.UserIDByBadge(ctx, tenantID, companyID, "B-1")
		require.NoError(t, err)
		require.Equal(t, want, byBadge, tc.at)
		byPIN, err := port.UserIDByPINFingerprint(ctx, tenantID, companyID, []string{"fp-under-the-new-key", "fp-1"})
		require.NoError(t, err)
		require.Equal(t, want, byPIN, tc.at)
		roster, err := port.TillStaff(ctx, plugincaps.TillStaffQuery{TenantID: tenantID, CompanyID: companyID})
		require.NoError(t, err)
		require.Equal(t, tc.works, len(roster) == 1, tc.at)
		if tc.works {
			require.NotNil(t, roster[0].AccessEndsAt)
			require.Equal(t, "2026-06-30T21:00:00Z", roster[0].AccessEndsAt.UTC().Format(time.RFC3339))
		}
		jobs, err := port.AccountEmployments(ctx, tenantID, userID, "")
		require.NoError(t, err)
		require.Len(t, jobs, 1)
		require.Equal(t, !tc.works, jobs[0].Over)
	}
}

// A last day of months ago that nobody marked as a departure is an old record
// of somebody who stayed: the job leaves their employment alone, and the till
// and their login do too.
func TestAnOldUnmarkedLastDayDoesNotCloseTheTill(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, userID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Stayed on", "Stayed on")
	t.Cleanup(func() {
		for _, table := range []string{"employees", "workspace_members", "companies"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	_, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, status) VALUES ($1, $2, $3, 'active')`, userID, tenantID, userID+"@example.test")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, employment_status, pos_role, badge_id, termination_date)
		VALUES ($1, $2, $3, $4, 'Contract renewed', 'active', 'cashier', 'B-2', '2025-12-31')`, uuid.NewString(), tenantID, companyID, userID)
	require.NoError(t, err)

	port := New(pool)
	for at, works := range map[string]bool{"2025-12-31T12:00:00Z": true, "2026-01-03T12:00:00Z": false, "2026-06-10T12:00:00Z": true} {
		now, err := time.Parse(time.RFC3339, at)
		require.NoError(t, err)
		port.now = func() time.Time { return now }
		roster, err := port.TillStaff(ctx, plugincaps.TillStaffQuery{TenantID: tenantID, CompanyID: companyID})
		require.NoError(t, err)
		require.Equal(t, works, len(roster) == 1, at)
		byBadge, err := port.UserIDByBadge(ctx, tenantID, companyID, "B-2")
		require.NoError(t, err)
		require.Equal(t, works, byBadge == userID, at)
		jobs, err := port.AccountEmployments(ctx, tenantID, userID, "")
		require.NoError(t, err)
		require.Equal(t, !works, jobs[0].Over, at)
	}
}
