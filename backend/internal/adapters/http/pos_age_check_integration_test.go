//go:build integration

package http_test

import (
	"errors"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// TestPOSAgeCheckIntegration sells a restricted product: refused without the
// check, booked and audited with it, and accepted but marked when an offline
// till already handed it over.
func TestPOSAgeCheckIntegration(t *testing.T) {
	till := newTillFixture(t)
	plain, beer, spirits := till.product(t, "Bread", 10), till.product(t, "Beer", 10), till.product(t, "Spirits", 10)
	if _, err := till.db.Exec(till.ctx, `UPDATE products SET requires_age_verification = true, min_age = CASE WHEN id = $1 THEN NULL ELSE 21 END WHERE id = ANY($2)`,
		beer, []string{beer, spirits}); err != nil {
		t.Fatal(err)
	}
	sales := till.services.sales
	kept := func(saleID string) (minAge, verifiedAge int, verified bool, audits map[string]int) {
		t.Helper()
		if err := till.db.QueryRow(till.ctx, `SELECT COALESCE((raw_payload->'age_check'->>'min_age')::int, 0), COALESCE((raw_payload->'age_check'->>'verified_age')::int, 0),
			COALESCE((raw_payload->'age_check'->>'verified')::boolean, false) FROM sales WHERE id = $1`, saleID).Scan(&minAge, &verifiedAge, &verified); err != nil {
			t.Fatal(err)
		}
		rows, err := till.db.Query(till.ctx, `SELECT action, count(*)::int FROM audit_logs WHERE tenant_id = $1 AND entity_id = $2 AND action LIKE 'sale_age%' GROUP BY action`, till.tenantID, saleID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		audits = map[string]int{}
		for rows.Next() {
			var action string
			var n int
			if err := rows.Scan(&action, &n); err != nil {
				t.Fatal(err)
			}
			audits[action] = n
		}
		return
	}

	res, err := sales.ProcessSaleTransaction(till.scoped, till.cashSale(10, plain))
	if err != nil {
		t.Fatalf("an unrestricted sale: %v", err)
	}
	if minAge, _, _, audits := kept(res.SaleID); minAge != 0 || len(audits) != 0 {
		t.Fatalf("an unrestricted sale keeps an age check of %d, audits %v", minAge, audits)
	}

	refused := func(age int, wantMin int, products ...string) {
		t.Helper()
		req := till.cashSale(10, products...)
		req.VerifiedAge = age
		_, err := sales.ProcessSaleTransaction(till.scoped, req)
		var app *apperr.AppError
		if !errors.As(err, &app) {
			t.Fatalf("checked at %d: %v, want refused", age, err)
		}
		details, _ := app.Details.(map[string]any)
		if details["reason"] != "age_verification_required" || details["min_age"] != wantMin {
			t.Fatalf("refusal = %v (%v), want age_verification_required at %d", err, app.Details, wantMin)
		}
	}
	refused(0, 18, plain, beer)
	refused(18, 21, beer, spirits)

	checked := till.cashSale(10, beer, spirits)
	checked.VerifiedAge = 21
	if res, err = sales.ProcessSaleTransaction(till.scoped, checked); err != nil {
		t.Fatalf("checked sale: %v", err)
	}
	if _, err := sales.ProcessSaleTransaction(till.scoped, checked); err != nil {
		t.Fatalf("repeated checked sale: %v", err)
	}
	if minAge, verifiedAge, verified, audits := kept(res.SaleID); minAge != 21 || verifiedAge != 21 || !verified || audits["sale_age_checked"] != 1 {
		t.Fatalf("checked sale keeps %d/%d verified %v, audits %v; want 21/21 and one audit row", minAge, verifiedAge, verified, audits)
	}

	queuedAt := time.Now().Add(-time.Minute)
	offline := till.cashSale(10, beer)
	offline.QueuedAt = &queuedAt
	if res, err = sales.ProcessSaleTransaction(till.scoped, offline); err != nil {
		t.Fatalf("a beer handed over offline: %v", err)
	}
	if minAge, _, verified, audits := kept(res.SaleID); minAge != 18 || verified || audits["sale_age_not_checked"] != 1 {
		t.Fatalf("offline sale keeps %d verified %v, audits %v; want 18, not verified and one audit row", minAge, verified, audits)
	}
}
