//go:build integration

package erp

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// openAppShop is a shop with a till and more apps on, and an importer for it.
func openAppShop(ctx context.Context, t *testing.T, apps ...string) (*checkoutShop, *importer) {
	t.Helper()
	registered := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(nil)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(registered) })
	till := openCheckoutShop(ctx, t)
	shop := &rolesShop{t: t, ctx: ctx, rt: till.rt, pool: till.pool, tenantID: till.tenantID, companyID: till.companyID}
	require.NoError(t, till.pool.QueryRow(ctx, `SELECT email, user_id::text FROM workspace_members WHERE tenant_id = $1 AND full_name = 'Checkout Owner'`, till.tenantID).Scan(&shop.owner, &shop.ownerProfile))
	im := openImporter(ctx, t, shop)
	for _, app := range apps {
		im.exec(`INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code, enabled, status, created_at, updated_at, raw_payload)
			SELECT gen_random_uuid()::text, $1::uuid, $2, m.id, $3, true, 'active', now(), now(), '{}'::jsonb FROM modules m WHERE m.code = $3
			ON CONFLICT DO NOTHING`, shop.tenantID, shop.companyID, app)
		im.exec(`UPDATE tenant_modules SET enabled = true, status = 'active' WHERE tenant_id = $1 AND module_code = $2`, shop.tenantID, app)
	}
	return till, im
}

func (im *importer) save(entity string, body map[string]any) map[string]any {
	im.at.Helper()
	if id, ok := body["id"].(string); ok {
		return im.ok(im.callIn(im.companyID, im.owner, http.MethodPut, "/api/v1/entities/"+entity+"/"+id, body))
	}
	return im.ok(im.callIn(im.companyID, im.owner, http.MethodPost, "/api/v1/entities/"+entity, body))
}

func TestImportMeetsOtherApps(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	till, im := openAppShop(ctx, t, "bookings", "hr", "vendors", "inventory", "purchasing", "collaboration")

	t.Run("the company's own fields come in, change and go back one by one", func(t *testing.T) {
		im.at = t
		for _, field := range []map[string]any{
			{"entity": "Customer", "label": "Area", "type": "text"}, {"entity": "Customer", "label": "Size", "type": "number"},
		} {
			im.ok(im.fn(im.owner, "saveCustomField", field))
		}
		old := im.save("Customer", map[string]any{"full_name": "Old", "phone": "+201550000001", "custom_fields": map[string]any{"area": "North"}})["id"].(string)
		own := func(values map[string]any) map[string]any { return map[string]any{"custom_fields": values} }
		line := func(name, phone string, values map[string]any) map[string]any {
			row := own(values)
			row["full_name"], row["phone"] = name, phone
			return row
		}
		id, run := im.open(im.owner, "Customer", "update", "phone",
			line("Old", "+201550000001", map[string]any{"size": "5"}), line("New", "+201550000002", map[string]any{"area": "South", "size": "7"}),
			line("Wrong", "+201550000003", map[string]any{"size": "big"}))
		require.Equal(t, "to_update: Changes size.", im.note(run, 2), "%v", run)
		require.Equal(t, "refused: Size needs a number", im.note(run, 4))
		require.Empty(t, run["ignored_fields"])
		run = im.startAndRun(im.owner, id)
		require.Equal(t, "created 1 updated 1 skipped 0 refused 1 undone 0 kept 0", im.counts(run))
		require.JSONEq(t, `{"area": "North", "size": 5}`, im.one(`SELECT custom_fields::text FROM customers WHERE id = $1`, old), "what the file does not name stays")
		_, run = im.open(im.owner, "Customer", "update", "phone", line("Old", "+201550000001", map[string]any{"size": "5.0", "area": "North"}))
		require.Equal(t, "skipped: It already says the same.", im.note(run, 2))

		im.save("Customer", map[string]any{"id": old, "custom_fields": map[string]any{"area": "West"}})
		run = im.undoAndRun(im.owner, id)
		require.Equal(t, "created 0 updated 0 skipped 0 refused 1 undone 2 kept 0", im.counts(run), "%v", run)
		require.JSONEq(t, `{"area": "West"}`, im.one(`SELECT custom_fields::text FROM customers WHERE id = $1`, old), "a field somebody else filled in stays")

		code, _ := im.fn(im.owner, "addImportRows", map[string]any{"id": id, "rows": []map[string]any{{"line": 9, "data": map[string]any{"custom_fields": map[string]any{"area": map[string]any{"a": 1}}}}}})
		require.Equal(t, http.StatusUnprocessableEntity, code)
	})

	t.Run("welcome points do not keep an import from being undone", func(t *testing.T) {
		im.at = t
		// The customers added above are announced in the background, and one that
		// is announced after this change would be welcomed too.
		im.eventually("0", `SELECT count(*)::text FROM event_outbox WHERE tenant_id = $1 AND delivered_at IS NULL`, im.tenantID)
		im.exec(`UPDATE loyalty_programs SET welcome_points = 50, status = 'active' WHERE tenant_id = $1`, im.tenantID)
		defer im.exec(`UPDATE loyalty_programs SET welcome_points = 0 WHERE tenant_id = $1`, im.tenantID)
		rows := make([]map[string]any, 60)
		for i := range rows {
			rows[i] = map[string]any{"full_name": fmt.Sprintf("Welcome %02d", i), "phone": fmt.Sprintf("+2015600%05d", i)}
		}
		id, _ := im.open(im.owner, "Customer", "skip", "phone", rows...)
		require.Equal(t, "0", im.one(`SELECT count(*)::text FROM loyalty_ledgers l JOIN customers c ON c.id = l.customer_id WHERE l.tenant_id = $1 AND c.full_name LIKE 'Welcome %'`, im.tenantID), "a check gives nobody points")
		im.startAndRun(im.owner, id)
		im.eventually("60 3000", `SELECT count(*) || ' ' || trim_scale(sum(points)) FROM loyalty_ledgers WHERE customer_id IN (SELECT record_id FROM import_rows WHERE import_id = $1)`, id)
		im.exec(`UPDATE loyalty_accounts SET total_redeemed = 10 WHERE customer_id = (SELECT record_id FROM import_rows WHERE import_id = $1 AND line = 2)`, id)
		run := im.undoAndRun(im.owner, id)
		require.Equal(t, "created 0 updated 0 skipped 0 refused 0 undone 59 kept 1", im.counts(run), "%v", run)
	})

	t.Run("what the shop put to use stays", func(t *testing.T) {
		im.at = t
		product := func(sku string) string {
			return im.one(`SELECT id FROM products WHERE tenant_id = $1 AND sku = $2`, im.tenantID, sku)
		}
		id, _ := im.open(im.owner, "Product", "skip", "sku", map[string]any{"name": "Sold as a visit", "sku": "USE-S", "price": 10},
			map[string]any{"name": "Asked for", "sku": "USE-R", "price": 10}, map[string]any{"name": "Billed monthly", "sku": "USE-I", "price": 10}, map[string]any{"name": "Free", "sku": "USE-F", "price": 10})
		require.Equal(t, 4, im.count(im.startAndRun(im.owner, id), "created"))
		im.save("BookingService", map[string]any{"name": "Visit", "duration_minutes": 30, "price": 100, "product_id": product("USE-S")})
		im.exec(`INSERT INTO purchase_requests (id, tenant_id, company_id, request_number, items) VALUES (gen_random_uuid()::text, $1::uuid, $2, 'PR-USE', jsonb_build_array(jsonb_build_object('product_id', $3::text, 'quantity', 1)))`, im.tenantID, im.companyID, product("USE-R"))
		im.exec(`INSERT INTO recurring_invoices (tenant_id, company_id, name, customer_id, next_date, items) VALUES ($1::uuid, $2, 'Monthly', $4, current_date, jsonb_build_array(jsonb_build_object('product_id', $3::text, 'quantity', 1)))`, im.tenantID, im.companyID, product("USE-I"), till.customerID)
		run := im.undoAndRun(im.owner, id)
		require.Equal(t, "created 0 updated 0 skipped 0 refused 0 undone 1 kept 3", im.counts(run), "%v", run)
		require.Equal(t, "kept: It is already used (booking services).", im.note(run, 2))
	})

	t.Run("a record older ones were moved to stays", func(t *testing.T) {
		im.at = t
		older := im.save("Product", map[string]any{"name": "Long here", "sku": "OLD-1", "price": 5})["id"].(string)
		id, _ := im.open(im.owner, "Brand", "skip", "code", map[string]any{"name": "Worn", "code": "WORN"}, map[string]any{"name": "Empty", "code": "EMPTY"})
		require.Equal(t, 2, im.count(im.startAndRun(im.owner, id), "created"))
		im.save("Product", map[string]any{"id": older, "brand_id": im.one(`SELECT id FROM brands WHERE tenant_id = $1 AND code = 'WORN'`, im.tenantID)})
		run := im.undoAndRun(im.owner, id)
		require.Equal(t, "created 0 updated 0 skipped 0 refused 0 undone 1 kept 1", im.counts(run), "%v", run)
	})
}
