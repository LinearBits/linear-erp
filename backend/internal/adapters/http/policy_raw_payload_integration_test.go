//go:build integration

package http_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// TestPolicyTablesSupportRawPayload guards the six ERP tables whose decision
// table hooks and renewal/dunning jobs store policy outputs and decision
// provenance in raw_payload. Unit tests run against MockEntityRepository, which
// accepts arbitrary map keys without checking PostgreSQL columns.
func TestPolicyTablesSupportRawPayload(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	scoped := tenant.WithScope(ctx, tenant.Scope{
		TenantID:  tenantID,
		CompanyID: companyID,
		UserID:    "it-policy-raw-payload",
		Role:      "tenant_admin",
	})

	tables := []string{
		"rma_requests",
		"timesheets",
		"appointments",
		"customer_subscriptions",
		"support_cases",
		"tickets",
	}
	for _, table := range tables {
		var dataType, isNullable string
		err := db.QueryRow(ctx, `
			SELECT data_type, is_nullable
			FROM information_schema.columns
			WHERE table_schema = ANY (current_schemas(false))
			  AND table_name = $1
			  AND column_name = 'raw_payload'
			LIMIT 1`, table).Scan(&dataType, &isNullable)
		if err != nil {
			t.Fatalf("table %s missing raw_payload column: %v", table, err)
		}
		if dataType != "jsonb" || isNullable != "NO" {
			t.Fatalf("table %s raw_payload = (%s, nullable=%s), want (jsonb, nullable=NO)", table, dataType, isNullable)
		}
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	policyPayload := map[string]any{
		"logic_applied": []any{map[string]any{"key": "qa.check", "version": 1}},
	}
	cases := []struct {
		entity string
		data   map[string]any
	}{
		{
			entity: "SupportCase",
			data: map[string]any{
				"subject":     "SLA raw_payload check",
				"priority":    "high",
				"status":      "open",
				"raw_payload": policyPayload,
			},
		},
		{
			entity: "Ticket",
			data: map[string]any{
				"subject":     "Ticket raw_payload check",
				"priority":    "high",
				"status":      "open",
				"raw_payload": policyPayload,
			},
		},
		{
			entity: "Appointment",
			data: map[string]any{
				"name":        "Booking raw_payload check",
				"status":      "scheduled",
				"raw_payload": policyPayload,
			},
		},
		{
			entity: "RmaRequest",
			data: map[string]any{
				"name":        "RMA raw_payload check",
				"status":      "draft",
				"raw_payload": policyPayload,
			},
		},
		{
			entity: "Timesheet",
			data: map[string]any{
				"name":         "Timesheet raw_payload check",
				"status":       "draft",
				"period_start": "2026-12-01",
				"period_end":   "2026-12-07",
				"raw_payload":  policyPayload,
			},
		},
		{
			entity: "CustomerSubscription",
			data: map[string]any{
				"name":        "Subscription raw_payload check",
				"status":      "pending",
				"currency":    "USD",
				"raw_payload": policyPayload,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.entity, func(t *testing.T) {
			created, err := entityRepo.Create(scoped, tc.entity, tc.data)
			if err != nil {
				t.Fatalf("Create %s with raw_payload: %v", tc.entity, err)
			}
			id, _ := created["id"].(string)
			if id == "" {
				t.Fatalf("Create %s returned empty id", tc.entity)
			}
			fetched, err := entityRepo.Get(scoped, tc.entity, id)
			if err != nil {
				t.Fatalf("Get %s: %v", tc.entity, err)
			}
			raw, ok := fetched["raw_payload"].(map[string]any)
			if !ok || raw["logic_applied"] == nil {
				t.Fatalf("%s fetched raw_payload = %#v, want logic_applied preserved", tc.entity, fetched["raw_payload"])
			}
		})
	}
}
