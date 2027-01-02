//go:build integration

package erp

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	exportservice "github.com/LinearBits/linear-erp/internal/modules/export/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// importer drives imports of a shop over the API, with the job run by hand.
type importer struct {
	*rolesShop
	at  *testing.T
	job *exportservice.ImportService
}

func openImporter(ctx context.Context, t *testing.T, shop *rolesShop) *importer {
	t.Helper()
	deps := shop.rt.app.ModuleServices().Deps
	return &importer{rolesShop: shop, at: t, job: exportservice.NewImportService(deps, deps.DB)}
}

func (im *importer) ok(code int, body map[string]any) map[string]any {
	im.at.Helper()
	require.Contains(im.at, []int{http.StatusOK, http.StatusCreated}, code, "%v", body)
	if data, found := body["data"].(map[string]any); found {
		return data
	}
	return body
}

func (im *importer) refused(want int, contains string) func(code int, body map[string]any) {
	return func(code int, body map[string]any) {
		im.at.Helper()
		require.Equal(im.at, want, code, "%v", body)
		require.Contains(im.at, body["detail"], contains, "%v", body)
	}
}

func (im *importer) one(sql string, args ...any) string {
	im.at.Helper()
	var out string
	require.NoError(im.at, im.pool.QueryRow(im.ctx, sql, args...).Scan(&out), sql)
	return out
}

// eventually waits for what the server does in the background.
func (im *importer) eventually(want, sql string, args ...any) {
	im.at.Helper()
	require.EventuallyWithT(im.at, func(c *assert.CollectT) {
		var got string
		if assert.NoError(c, im.pool.QueryRow(im.ctx, sql, args...).Scan(&got)) {
			assert.Equal(c, want, got)
		}
	}, 30*time.Second, 50*time.Millisecond, sql)
}

func (im *importer) exec(sql string, args ...any) {
	im.at.Helper()
	_, err := im.pool.Exec(im.ctx, sql, args...)
	require.NoError(im.at, err, sql)
}

// open uploads rows (line 2 on) and has the server check them.
func (im *importer) open(who, entity, onMatch, field string, rows ...map[string]any) (string, map[string]any) {
	im.at.Helper()
	run := im.ok(im.fn(who, "createImport", map[string]any{
		"entity": entity, "entity_label": entity + "s", "file_name": "list.csv", "total_rows": len(rows),
		"on_match": onMatch, "match_field": field, "request_key": uuid.NewString(),
	}))
	id := run["id"].(string)
	sent := make([]map[string]any, len(rows))
	for i, row := range rows {
		sent[i] = map[string]any{"line": i + 2, "data": row}
	}
	for start := 0; start < len(sent); start += 200 {
		im.ok(im.fn(who, "addImportRows", map[string]any{"id": id, "rows": sent[start:min(start+200, len(sent))]}))
	}
	for {
		run = im.ok(im.fn(who, "checkImport", map[string]any{"id": id}))
		if im.count(run, "unchecked") == 0 {
			return id, run
		}
	}
}

func (im *importer) count(run map[string]any, name string) int {
	return int(run["counts"].(map[string]any)[name].(float64))
}

func (im *importer) counts(run map[string]any) string {
	return fmt.Sprintf("created %d updated %d skipped %d refused %d undone %d kept %d", im.count(run, "created"), im.count(run, "updated"),
		im.count(run, "skipped"), im.count(run, "refused"), im.count(run, "undone"), im.count(run, "kept"))
}

func (im *importer) note(run map[string]any, line int) string {
	for _, raw := range run["notes"].([]any) {
		if note := raw.(map[string]any); int(note["line"].(float64)) == line {
			return fmt.Sprint(note["status"], ": ", note["message"])
		}
	}
	return ""
}

func (im *importer) get(who, id string) map[string]any {
	im.at.Helper()
	return im.ok(im.fn(who, "getImport", map[string]any{"id": id}))
}

// finish runs the job until the import is over. The server's own job may have
// taken it, and then a run by hand finds nothing to do.
func (im *importer) finish(who, id string) map[string]any {
	im.at.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		im.job.RunDue(im.ctx)
		run := im.get(who, id)
		switch run["status"] {
		case "pending", "in_progress", "rolling_back":
			if time.Now().Before(deadline) {
				continue
			}
		}
		return run
	}
}

func (im *importer) startAndRun(who, id string) map[string]any {
	im.at.Helper()
	im.ok(im.fn(who, "startImport", map[string]any{"id": id}))
	return im.finish(who, id)
}

func (im *importer) undoAndRun(who, id string) map[string]any {
	im.at.Helper()
	im.ok(im.fn(who, "undoImport", map[string]any{"id": id}))
	return im.finish(who, id)
}

func TestFileImport(t *testing.T) {
	// The services of the first server of a test run stay registered, and its
	// audit log is closed by now.
	registered := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(nil)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(registered) })
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	till := openCheckoutShopWithout(ctx, t, "bookings")
	shop := &rolesShop{t: t, ctx: ctx, rt: till.rt, pool: till.pool, tenantID: till.tenantID, companyID: till.companyID}
	require.NoError(t, till.pool.QueryRow(ctx, `SELECT email, user_id::text FROM workspace_members WHERE tenant_id = $1 AND full_name = 'Checkout Owner'`, till.tenantID).Scan(&shop.owner, &shop.ownerProfile))
	other := openRolesShop(ctx, t, till.rt, till.pool, "Shop Next Door")
	im := openImporter(ctx, t, shop)
	manager, managerID := shop.person("Manager")
	shop.give(managerID, "manager")
	cashier, cashierID := shop.person("Cashier")
	shop.give(cashierID, "cashier")
	customers := func() string {
		return im.one(`SELECT count(*)::text FROM customers WHERE tenant_id = $1`, shop.tenantID)
	}
	person := func(name, phone string) map[string]any { return map[string]any{"full_name": name, "phone": phone} }

	t.Run("a file is checked first and nothing is written until it starts", func(t *testing.T) {
		im.at = t
		im.ok(im.callIn(im.companyID, im.owner, http.MethodPost, "/api/v1/entities/Customer", person("Old Friend", "+201000000001")))
		before := customers()
		outbox := im.one(`SELECT count(*)::text FROM event_outbox WHERE tenant_id = $1`, shop.tenantID)
		id, run := im.open(manager, "Customer", "skip", "phone",
			person("Amira", "+201000000002"), person("Old Friend", "+201000000001"), person("Amira again", "+201000000002"),
			person("", "+201000000003"), map[string]any{"full_name": "No Phone"})
		require.Equal(t, 2, im.count(run, "to_create"), "%v", run)
		require.Equal(t, 2, im.count(run, "skipped"))
		require.Equal(t, 1, im.count(run, "refused"))
		require.Equal(t, "skipped: There is already one with this phone.", im.note(run, 3))
		require.Equal(t, "skipped: Line 2 has the same phone.", im.note(run, 4))
		require.Contains(t, im.note(run, 5), "refused: ")
		require.Equal(t, before, customers(), "the check wrote nothing")
		require.Equal(t, outbox, im.one(`SELECT count(*)::text FROM event_outbox WHERE tenant_id = $1`, shop.tenantID), "and told nobody")

		run = im.startAndRun(manager, id)
		require.Equal(t, "partial", run["status"], "%v", run)
		require.Equal(t, "created 2 updated 0 skipped 2 refused 1 undone 0 kept 0", im.counts(run))
		require.Equal(t, "2 1 100", im.one(`SELECT successful_records || ' ' || failed_records || ' ' || progress_percentage::int FROM import_histories WHERE id = $1`, id))
		require.Equal(t, managerID, im.one(`SELECT created_by_id FROM customers WHERE tenant_id = $1 AND full_name = 'No Phone'`, shop.tenantID), "the record is the manager's")
		require.Equal(t, "0", im.one(`SELECT count(*)::text FROM import_rows WHERE import_id = $1 AND data <> '{}'::jsonb AND status = 'created'`, id), "the file's values are not kept twice")
		require.Eventually(t, func() bool {
			return im.one(`SELECT count(*)::text FROM audit_logs a JOIN customers c ON c.id = a.entity_id WHERE a.tenant_id = $1 AND a.entity_type = 'Customer' AND a.action = 'create' AND c.full_name IN ('Amira', 'No Phone')`, shop.tenantID) == "2"
		}, 10*time.Second, 100*time.Millisecond, "the log has the new records")
		require.Equal(t, "0", im.one(`SELECT count(*)::text FROM audit_logs a WHERE a.tenant_id = $1 AND a.entity_type = 'Customer' AND NOT EXISTS (SELECT 1 FROM customers c WHERE c.id = a.entity_id)`, shop.tenantID), "and not those of the check")
	})

	t.Run("a repeated call is the same import", func(t *testing.T) {
		im.at = t
		body := map[string]any{"entity": "Customer", "file_name": "twice.csv", "total_rows": 1, "on_match": "add", "request_key": "the-same-click"}
		id := im.ok(im.fn(manager, "createImport", body))["id"].(string)
		require.Equal(t, id, im.ok(im.fn(manager, "createImport", body))["id"])
		im.refused(http.StatusConflict, "another import")(im.fn(im.owner, "createImport", body))
		im.refused(http.StatusConflict, "only 0 of 1")(im.fn(manager, "startImport", map[string]any{"id": id}))
		rows := map[string]any{"id": id, "rows": []map[string]any{{"line": 2, "data": person("Twice", "+201000000020")}}}
		im.ok(im.fn(manager, "addImportRows", rows))
		im.ok(im.fn(manager, "addImportRows", rows))
		im.refused(http.StatusUnprocessableEntity, "more rows")(im.fn(manager, "addImportRows", map[string]any{"id": id, "rows": []map[string]any{{"line": 3, "data": person("Extra", "")}}}))
		im.refused(http.StatusConflict, "not checked")(im.fn(manager, "startImport", map[string]any{"id": id}))
		im.ok(im.fn(manager, "checkImport", map[string]any{"id": id}))
		var both sync.WaitGroup
		for range 2 {
			both.Add(1)
			go func() {
				defer both.Done()
				_, _ = im.fn(manager, "startImport", map[string]any{"id": id})
				im.job.RunDue(ctx)
			}()
		}
		both.Wait()
		im.job.RunDue(ctx)
		require.Equal(t, "completed", im.get(manager, id)["status"])
		require.Equal(t, "1", im.one(`SELECT count(*)::text FROM customers WHERE tenant_id = $1 AND full_name = 'Twice'`, shop.tenantID))
		im.refused(http.StatusConflict, "already finished")(im.fn(manager, "startImport", map[string]any{"id": id}))
	})

	t.Run("an import does what its owner may do and is nobody else's", func(t *testing.T) {
		im.at = t
		open := map[string]any{"entity": "Employee", "total_rows": 1, "on_match": "add", "request_key": uuid.NewString()}
		im.refused(http.StatusForbidden, "")(im.fn(cashier, "createImport", open))
		open["entity"] = "Invoice"
		im.refused(http.StatusUnprocessableEntity, "cannot be imported")(im.fn(im.owner, "createImport", open))
		open["entity"], open["on_match"], open["match_field"] = "Customer", "update", "credit_limit"
		im.refused(http.StatusUnprocessableEntity, "which column")(im.fn(im.owner, "createImport", open))

		id, _ := im.open(manager, "Customer", "add", "", person("Mine", "+201000000030"))
		im.refused(http.StatusNotFound, "")(im.fn(im.owner, "startImport", map[string]any{"id": id}))
		im.refused(http.StatusNotFound, "")(im.fn(cashier, "getImport", map[string]any{"id": id}))
		for _, step := range []string{"getImport", "checkImport", "startImport", "cancelImport", "undoImport"} {
			code, _ := other.fn(other.owner, step, map[string]any{"id": id})
			require.Equal(t, http.StatusNotFound, code, step)
		}
		im.refused(http.StatusForbidden, "server runs this import")(im.callIn(im.companyID, im.owner, http.MethodPut, "/api/v1/entities/ImportHistory/"+id, map[string]any{"processed_records": 1}))
		row := im.ok(im.callIn(im.companyID, im.owner, http.MethodPost, "/api/v1/entities/ImportHistory", map[string]any{"import_type": "customer", "entity": "Customer", "started_by_id": managerID}))
		require.Equal(t, "", im.one(`SELECT COALESCE(entity, '') || COALESCE(started_by_id, '') FROM import_histories WHERE id = $1`, row["id"]), "a client cannot name whom the server acts for")

		im.ok(im.fn(manager, "startImport", map[string]any{"id": id}))
		im.exec(`UPDATE user_roles SET is_active = false, is_default = false WHERE member_id = $1`, managerID)
		im.job.RunDue(ctx)
		run := im.get(im.owner, id)
		require.Equal(t, "failed", run["status"], "%v", run)
		require.NotEmpty(t, run["problem"])
		require.Equal(t, "0", im.one(`SELECT count(*)::text FROM customers WHERE tenant_id = $1 AND full_name = 'Mine'`, shop.tenantID))
		im.exec(`UPDATE user_roles SET is_active = true WHERE member_id = $1`, managerID)
		require.Equal(t, "completed", im.startAndRun(manager, id)["status"], "it goes on once they are back")
	})

	t.Run("an interrupted import goes on where it was", func(t *testing.T) {
		im.at = t
		rows := make([]map[string]any, 120)
		for i := range rows {
			rows[i] = map[string]any{"full_name": fmt.Sprintf("Bulk %03d", i), "phone": fmt.Sprintf("+2011000%05d", i)}
		}
		id, run := im.open(manager, "Customer", "skip", "phone", rows...)
		require.Equal(t, 120, im.count(run, "to_create"))
		im.exec(`CREATE FUNCTION public.fail_bulk_070() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'disk full' USING ERRCODE = '53100'; END $$`)
		im.exec(`CREATE TRIGGER fail_bulk_070 BEFORE INSERT ON customers FOR EACH ROW WHEN (NEW.full_name = 'Bulk 070') EXECUTE FUNCTION public.fail_bulk_070()`)
		im.ok(im.fn(manager, "startImport", map[string]any{"id": id}))
		im.job.RunDue(ctx)
		run = im.get(manager, id)
		require.Equal(t, "in_progress", run["status"], "%v", run)
		require.Equal(t, 50, im.count(run, "created"), "the first rows are in, the failed ones are not half in")
		im.exec(`DROP TRIGGER fail_bulk_070 ON customers`)
		im.exec(`DROP FUNCTION public.fail_bulk_070()`)

		im.ok(im.fn(im.owner, "cancelImport", map[string]any{"id": id}))
		im.job.RunDue(ctx)
		require.Equal(t, "cancelled", im.get(manager, id)["status"], "somebody who may change import records can stop it")
		run = im.startAndRun(manager, id)
		require.Equal(t, "completed", run["status"], "%v", run)
		require.Equal(t, "120 120", im.one(`SELECT count(*) || ' ' || count(DISTINCT phone) FROM customers WHERE tenant_id = $1 AND full_name LIKE 'Bulk %'`, shop.tenantID))

		im.refused(http.StatusForbidden, "")(im.fn(manager, "undoImport", map[string]any{"id": id}))
		require.Equal(t, false, im.get(manager, id)["can_undo"])
		require.Equal(t, true, im.get(im.owner, id)["can_undo"])
		require.Equal(t, true, im.get(manager, id)["mine"])
		require.Equal(t, false, im.get(im.owner, id)["mine"])
		var both sync.WaitGroup
		for range 2 {
			both.Add(1)
			go func() {
				defer both.Done()
				_, _ = im.fn(im.owner, "undoImport", map[string]any{"id": id})
				im.job.RunDue(ctx)
			}()
		}
		both.Wait()
		im.job.RunDue(ctx)
		run = im.get(im.owner, id)
		require.Equal(t, "rolled_back", run["status"], "%v", run)
		require.Equal(t, 120, im.count(run, "undone"))
		require.Equal(t, "0", im.one(`SELECT count(*)::text FROM customers WHERE tenant_id = $1 AND full_name LIKE 'Bulk %' AND archived IS NOT TRUE`, shop.tenantID))
		im.refused(http.StatusConflict, "nothing to undo")(im.fn(im.owner, "undoImport", map[string]any{"id": id}))
	})

	t.Run("an undo leaves what was used or changed since", func(t *testing.T) {
		im.at = t
		id, _ := im.open(im.owner, "Customer", "skip", "phone", person("Buyer", "+201000000041"), person("Edited", "+201000000042"), person("Untouched", "+201000000043"), person("Gone", "+201000000044"))
		run := im.startAndRun(im.owner, id)
		require.Equal(t, 4, im.count(run, "created"))
		record := func(name string) string {
			return im.one(`SELECT id FROM customers WHERE tenant_id = $1 AND full_name = $2`, shop.tenantID, name)
		}
		sale := till.cashSale(ctx)
		sale["customer_id"], sale["customer_name"] = record("Buyer"), "Buyer"
		till.checkout(ctx, sale)
		edited := record("Edited")
		im.ok(im.callIn(im.companyID, im.owner, http.MethodPut, "/api/v1/entities/Customer/"+edited, map[string]any{"phone": "+201000000099"}))
		im.exec(`DELETE FROM customers WHERE id = $1`, record("Gone"))

		run = im.undoAndRun(im.owner, id)
		require.Equal(t, "rolled_back", run["status"], "%v", run)
		require.Equal(t, "created 0 updated 0 skipped 0 refused 0 undone 2 kept 2", im.counts(run))
		require.Contains(t, im.note(run, 2), "kept: It is already used")
		require.Equal(t, "kept: It was changed after the import.", im.note(run, 3))
		require.Equal(t, "undone: It was already deleted.", im.note(run, 5))
		require.Equal(t, "2", im.one(`SELECT count(*)::text FROM customers WHERE tenant_id = $1 AND full_name IN ('Buyer', 'Edited', 'Untouched') AND archived IS NOT TRUE`, shop.tenantID))

		im.ok(im.callIn(im.companyID, im.owner, http.MethodPut, "/api/v1/entities/Customer/"+edited, map[string]any{"phone": "+201000000042"}))
		run = im.undoAndRun(im.owner, id)
		require.Equal(t, "created 0 updated 0 skipped 0 refused 0 undone 3 kept 1", im.counts(run), "the kept ones are tried again")
	})

	t.Run("an import that updates gives the old values back", func(t *testing.T) {
		im.at = t
		first := im.ok(im.callIn(im.companyID, im.owner, http.MethodPost, "/api/v1/entities/Customer", map[string]any{"full_name": "Laila", "phone": "+201000000051", "email": "laila@example.test", "credit_limit": 100}))["id"].(string)
		second := im.ok(im.callIn(im.companyID, im.owner, http.MethodPost, "/api/v1/entities/Customer", map[string]any{"full_name": "Maged", "phone": "+201000000052"}))["id"].(string)
		id, run := im.open(im.owner, "Customer", "update", "phone",
			map[string]any{"full_name": "Laila Nour", "phone": "+201000000051", "credit_limit": 250.5},
			map[string]any{"full_name": "Maged", "phone": "+201000000052", "email": "maged@example.test"},
			map[string]any{"full_name": "Newcomer", "phone": "+201000000053"})
		require.Equal(t, 2, im.count(run, "to_update"), "%v", run)
		require.Equal(t, "to_update: Changes credit limit, full name.", im.note(run, 2))
		require.Equal(t, 1, im.count(run, "to_create"))
		run = im.startAndRun(im.owner, id)
		require.Equal(t, "created 1 updated 2 skipped 0 refused 0 undone 0 kept 0", im.counts(run))
		require.Equal(t, "Laila Nour 250.5 laila@example.test", im.one(`SELECT full_name || ' ' || trim_scale(credit_limit) || ' ' || email FROM customers WHERE id = $1`, first))

		again, run := im.open(im.owner, "Customer", "update", "phone", map[string]any{"full_name": "Laila Nour", "phone": "+201000000051", "credit_limit": 250.5})
		require.Equal(t, "skipped: It already says the same.", im.note(run, 2), "%v", run)
		im.refused(http.StatusConflict, "no row")(im.fn(im.owner, "startImport", map[string]any{"id": again}))

		im.ok(im.callIn(im.companyID, im.owner, http.MethodPut, "/api/v1/entities/Customer/"+second, map[string]any{"email": "newer@example.test"}))
		run = im.undoAndRun(im.owner, id)
		require.Equal(t, "created 0 updated 0 skipped 0 refused 0 undone 2 kept 1", im.counts(run), "%v", run)
		require.Equal(t, "Laila 100 laila@example.test", im.one(`SELECT full_name || ' ' || trim_scale(credit_limit) || ' ' || email FROM customers WHERE id = $1`, first))
		require.Equal(t, "newer@example.test", im.one(`SELECT email FROM customers WHERE id = $1`, second), "a later change wins")
	})

	t.Run("an erased person leaves the import too", func(t *testing.T) {
		im.at = t
		id, _ := im.open(im.owner, "Customer", "update", "phone", map[string]any{"full_name": "Laila Private", "phone": "+201000000051"})
		im.startAndRun(im.owner, id)
		customer := im.one(`SELECT id FROM customers WHERE tenant_id = $1 AND phone = '+201000000051'`, shop.tenantID)
		request := im.ok(im.fn(im.owner, "createPrivacyRequest", map[string]any{"person_kind": "customer", "person_id": customer, "kind": "erase"}))
		im.ok(im.fn(im.owner, "decidePrivacyRequest", map[string]any{"id": request["id"], "decision": "erase", "reason": "the only owner"}))
		require.Equal(t, "0", im.one(`SELECT count(*)::text FROM import_rows r WHERE r.tenant_id = $1 AND to_jsonb(r)::text LIKE '%Laila%'`, shop.tenantID))
		im.refused(http.StatusConflict, "nothing to undo")(im.fn(im.owner, "undoImport", map[string]any{"id": id}))
		require.Equal(t, "1", im.one(`SELECT count(*)::text FROM customers WHERE id = $1`, customer))
	})

	t.Run("every kind of record comes in and goes out again", func(t *testing.T) {
		im.at = t
		im.refused(http.StatusForbidden, "switched off")(im.fn(im.owner, "createImport", map[string]any{"entity": "BookingService", "total_rows": 1, "on_match": "add", "request_key": uuid.NewString()}))
		for _, module := range []string{"bookings", "timesheets", "hr", "vendors", "inventory", "catalog"} {
			im.exec(`INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code, enabled, status, created_at, updated_at, raw_payload)
				SELECT gen_random_uuid()::text, $1::uuid, $2, m.id, $3, true, 'active', now(), now(), '{}'::jsonb FROM modules m WHERE m.code = $3
				ON CONFLICT DO NOTHING`, shop.tenantID, shop.companyID, module)
			im.exec(`UPDATE tenant_modules SET enabled = true, status = 'active' WHERE tenant_id = $1 AND module_code = $2`, shop.tenantID, module)
		}
		for entity, row := range map[string]map[string]any{
			"Customer":       {"full_name": "Kind Customer", "email": "kind@example.test", "customer_type": "business", "credit_limit": 10.5},
			"Vendor":         {"name": "Kind Vendor", "currency": "USD", "vendor_code": "KV-1", "iban": "EG380019000500000000263180002"},
			"Employee":       {"full_name": "Kind Employee", "employee_number": "K-77", "email": "kind.employee@example.test", "hire_date": "2026-01-15"},
			"Department":     {"name": "Kind Department", "code": "KD", "budget": 1000},
			"Product":        {"name": "Kind Product", "sku": "KIND-1", "barcode": "6221234567890", "price": 12.5, "cost_price": 8, "reorder_level": 3},
			"Category":       {"name": "Kind Category", "code": "KC"},
			"Brand":          {"name": "Kind Brand", "code": "KB"},
			"Warehouse":      {"name": "Kind Warehouse", "code": "KW", "city": "Cairo"},
			"CustomerGroup":  {"name": "Kind Group", "discount_percentage": 5},
			"BookingService": {"name": "Kind Service", "duration_minutes": 30, "price": 100},
			"Project":        {"name": "Kind Project", "priority": "high", "budget": 500},
		} {
			field := map[string]string{"Vendor": "vendor_code", "Employee": "employee_number", "Product": "sku", "Department": "code", "Warehouse": "code", "Customer": "email"}[entity]
			if field == "" {
				field = "name"
			}
			for round := range 2 { // the second round shows nothing of the first is in the way
				id, run := im.open(im.owner, entity, "skip", field, row)
				require.Equal(t, 1, im.count(run, "to_create"), "%s round %d: %v", entity, round, run)
				require.Empty(t, run["ignored_fields"], entity)
				run = im.startAndRun(im.owner, id)
				require.Equal(t, "completed", run["status"], "%s: %v", entity, run)
				_, run = im.open(im.owner, entity, "skip", field, row)
				require.Equal(t, 1, im.count(run, "skipped"), "%s is found again: %v", entity, run)
				run = im.undoAndRun(im.owner, id)
				require.Equal(t, "rolled_back", run["status"], "%s: %v", entity, run)
				require.Equal(t, 1, im.count(run, "undone"), "%s: %v", entity, run)
			}
		}
	})

	t.Run("the rows go when the time to undo is over", func(t *testing.T) {
		im.at = t
		id, _ := im.open(im.owner, "Customer", "add", "", person("Late", "+201000000061"))
		im.startAndRun(im.owner, id)
		draft, _ := im.open(im.owner, "Customer", "add", "", person("Never", "+201000000062"))
		im.exec(`UPDATE import_histories SET undo_until = now() - interval '1 minute' WHERE id = $1`, id)
		im.refused(http.StatusConflict, "30 days")(im.fn(im.owner, "undoImport", map[string]any{"id": id}))
		im.exec(`UPDATE import_histories SET created_at = now() - interval '2 days' WHERE id = $1`, draft)
		im.job.RunDue(ctx)
		require.Equal(t, "0", im.one(`SELECT count(*)::text FROM import_rows WHERE import_id IN ($1, $2)`, id, draft))
		require.Equal(t, "1", im.one(`SELECT count(*)::text FROM import_histories WHERE id IN ($1, $2)`, id, draft))
		im.refused(http.StatusConflict, "30 days")(im.fn(im.owner, "undoImport", map[string]any{"id": id}))
		require.Equal(t, "completed", im.get(im.owner, id)["status"])
		require.Equal(t, "1", im.one(`SELECT count(*)::text FROM customers WHERE tenant_id = $1 AND full_name = 'Late'`, shop.tenantID))
	})
}
