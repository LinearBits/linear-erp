//go:build integration

package platformadmin

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestPlatformAuditLogs(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantIDs := []string{uuid.NewString(), uuid.NewString()}
	for _, tenantID := range tenantIDs {
		if _, err := admin.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Audit test')`, tenantID); err != nil {
			t.Fatal(err)
		}
	}
	eventIDs := []string{uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM audit_logs WHERE id = ANY($1)`, eventIDs)
		_, _ = admin.Exec(context.Background(), `DELETE FROM tenants WHERE id::text = ANY($1)`, tenantIDs)
	})
	baseTime := time.Now().UTC().Add(time.Hour)
	var latest time.Time
	if err := admin.QueryRow(ctx, `SELECT COALESCE(MAX(created_at), NOW()) FROM audit_logs`).Scan(&latest); err != nil {
		t.Fatal(err)
	}
	if !latest.Before(baseTime) {
		baseTime = latest.UTC().Add(time.Hour)
	}
	for i, id := range eventIDs {
		tenantID := tenantIDs[0]
		if i == 1 {
			tenantID = tenantIDs[1]
		}
		var deletedAt any
		if i == 3 {
			deletedAt = baseTime
		}
		if _, err := admin.Exec(ctx, `
			INSERT INTO audit_logs (id, tenant_id, actor_id, action, entity_name, created_at, deleted_at)
			VALUES ($1, $2, 'operator-1', 'password_change_failed', 'User', $3, $4)`,
			id, tenantID, baseTime.Add(time.Duration(i)*time.Minute), deletedAt); err != nil {
			t.Fatal(err)
		}
	}
	reg := functions.NewRegistry()
	RegisterFunctions(reg, testutil.OpenIntegrationRLSDBPool(t, ctx), nil, nil, nil)
	call := func(scope tenant.Scope, payload any) ([]map[string]any, error) {
		raw, _ := json.Marshal(payload)
		result, err := reg.Dispatch(tenant.WithScope(ctx, scope), "getPlatformAuditLogs", raw)
		if err != nil {
			return nil, err
		}
		return result.([]map[string]any), nil
	}
	operator := tenant.Scope{UserID: "operator-1", Role: "platform_admin"}
	for _, role := range []string{"tenant_admin", "company_admin", "cashier", "setup_admin"} {
		if _, err := call(tenant.Scope{TenantID: tenantIDs[0], UserID: "user-1", Role: role}, auditLogsRequest{}); !apperr.IsForbidden(err) {
			t.Fatalf("%s read platform logs: %v", role, err)
		}
	}
	rows, err := call(operator, auditLogsRequest{Limit: 2})
	if err != nil || len(rows) != 2 || rows[0]["id"] != eventIDs[2] || rows[1]["id"] != eventIDs[1] {
		t.Fatalf("unscoped newest-first bounded read: %v, %v", rows, err)
	}
	operator.TenantID = tenantIDs[0]
	since := baseTime.Add(time.Minute)
	rows, err = call(operator, auditLogsRequest{Limit: 20, Actions: []string{"password_change_failed"}, Since: &since})
	if err != nil || len(rows) != 1 || rows[0]["id"] != eventIDs[2] || rows[0]["actor_id"] != "operator-1" {
		t.Fatalf("tenant/action/time scope or deleted exclusion: %v, %v", rows, err)
	}
	rows, err = call(operator, auditLogsRequest{Actions: []string{"missing-action"}})
	if err != nil || len(rows) != 0 {
		t.Fatalf("unmatched actions returned data: %v, %v", rows, err)
	}
	if _, err := call(operator, auditLogsRequest{Limit: 501}); err == nil {
		t.Fatal("unbounded audit query accepted")
	}

	// A period with more events than one page is read to its end with the
	// cursor: no event twice, none skipped, newest first throughout.
	operator.TenantID = ""
	period := baseTime.Add(-time.Second)
	var seen []string
	var before *time.Time
	beforeID := ""
	for page := 0; page < 10; page++ {
		rows, err := call(operator, auditLogsRequest{Limit: 1, Since: &period, Before: before, BeforeID: beforeID})
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		if len(rows) == 0 {
			break
		}
		last := rows[len(rows)-1]
		seen = append(seen, last["id"].(string))
		at, parseErr := time.Parse(time.RFC3339Nano, last["created_at"].(string))
		if parseErr != nil {
			t.Fatalf("created_at %v: %v", last["created_at"], parseErr)
		}
		before, beforeID = &at, last["id"].(string)
	}
	want := []string{eventIDs[2], eventIDs[1], eventIDs[0]}
	if len(seen) != len(want) || seen[0] != want[0] || seen[1] != want[1] || seen[2] != want[2] {
		t.Fatalf("paged read = %v, want %v (soft-deleted event left out)", seen, want)
	}
	if _, err := call(operator, auditLogsRequest{Before: &period}); err == nil {
		t.Fatal("a cursor without its id was accepted")
	}
	if _, err := call(operator, auditLogsRequest{BeforeID: eventIDs[0]}); err == nil {
		t.Fatal("a cursor id without its time was accepted")
	}
}
