//go:build integration

package erp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestE2E_MultiWorkspaceSubdomainBulkUploadMultiLocationPOSAndReports proves
// the full retail/POS lifecycle end-to-end against Postgres with NO Redis
// (exercising the pos_ephemeral_kv fallback):
//
//  1. Create multiple workspaces with custom subdomains under a single account,
//     verify cap enforcement and wildcard subdomain host resolution.
//  2. Configure two shop locations (warehouses) and two POS registers.
//  3. Bulk upload products (dry-run + commit) with auto-created categories,
//     barcodes, prices/cost, and per-location opening stock.
//  4. Generate pairing codes, pair two POS terminals (HttpOnly device cookie),
//     and verify cold-start device verification returns register & warehouse.
//  5. Create location-scoped POS-only staff (blocked from back-office login)
//     and a float cashier; verify terminal cashier bundle filtering and 403
//     rejection when a cashier tries to unlock an unauthorized shop terminal.
//  6. Ring up sales across both locations, switch cashiers on the same paired
//     terminal without unpairing, verify independent per-location stock
//     deduction, and close shifts with immutable EOD snapshots.
//  7. Query Hourly, Daily, Weekly (multi-year historical), Location-filtered,
//     Register-filtered, and Period-Comparison sales analytics.
func TestE2E_MultiWorkspaceSubdomainBulkUploadMultiLocationPOSAndReports(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)

	// Allow 2 owned workspaces for this test, restoring the default afterward.
	rt.SetMaxOwnedWorkspaces(2)
	t.Cleanup(func() { rt.SetMaxOwnedWorkspaces(5) })

	profileID := uuid.NewString()
	ownerEmail := uniqueEmail("retail-owner")
	_, err := pool.Exec(ctx, `INSERT INTO identity.users (id, email, display_name) VALUES ($1, $2, 'Retail Owner')`, profileID, ownerEmail)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM identity.users WHERE id = $1`, profileID) })

	// -------------------------------------------------------------------------
	// 1. Multi-workspace creation with custom subdomains + host resolution
	// -------------------------------------------------------------------------
	rate, inclusive := 10.0, false
	slugA := "roastery-" + strings.ToLower(uuid.NewString()[:6])
	slugB := "bistro-" + strings.ToLower(uuid.NewString()[:6])

	wsA, err := rt.ProvisionWorkspaceForPadUser(ctx, ProvisionWorkspaceRequest{
		ProfileID: profileID, Email: ownerEmail, DisplayName: "Retail Owner",
		StoreName: "Alpha Roastery", Host: slugA,
		Currency: "USD", Timezone: "UTC", Country: "US",
		SalesTaxRate: &rate, PricesIncludeTax: &inclusive, OwnerPOSPIN: "9999",
	})
	require.NoError(t, err, "provision workspace A")

	wsB, err := rt.ProvisionWorkspaceForPadUser(ctx, ProvisionWorkspaceRequest{
		ProfileID: profileID, Email: ownerEmail, DisplayName: "Retail Owner",
		StoreName: "Beta Bistro", Host: slugB,
		Currency: "USD", Timezone: "UTC", Country: "US",
		SalesTaxRate: &rate, PricesIncludeTax: &inclusive, OwnerPOSPIN: "8888",
	})
	require.NoError(t, err, "provision workspace B")
	require.NotEqual(t, wsA.TenantID, wsB.TenantID)
	require.NotEqual(t, wsA.ERPUserID, wsB.ERPUserID)

	// Third workspace exceeds cap(2) -> 409 Conflict.
	_, err = rt.ProvisionWorkspaceForPadUser(ctx, ProvisionWorkspaceRequest{
		ProfileID: profileID, Email: ownerEmail, DisplayName: "Retail Owner",
		StoreName: "Gamma Over Cap", Host: "gamma-" + strings.ToLower(uuid.NewString()[:6]),
		Currency: "USD", Timezone: "UTC", Country: "US",
	})
	var clientErr *ClientError
	require.True(t, errors.As(err, &clientErr), "expected ClientError, got %v", err)
	require.Equal(t, http.StatusConflict, clientErr.Status)

	// Subdomain host resolution maps <slug>.localhost to each workspace.
	hostInfoA, err := rt.ResolveWorkspaceHost(ctx, slugA+".localhost:5173")
	require.NoError(t, err)
	require.True(t, hostInfoA.Matched)
	require.Equal(t, wsA.TenantID, hostInfoA.TenantID)
	require.Equal(t, slugA, hostInfoA.Host)

	hostInfoB, err := rt.ResolveWorkspaceHost(ctx, slugB+".localhost:5173")
	require.NoError(t, err)
	require.True(t, hostInfoB.Matched)
	require.Equal(t, wsB.TenantID, hostInfoB.TenantID)

	// Subdomain-based authentication works without explicit X-Tenant-ID, and
	// rejects mismatched X-Tenant-ID across subdomains.
	{
		subReq := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context?surface=tenant", nil)
		subReq.Host = slugA + ".localhost:5173"
		subReq.Header.Set("X-Test-Pad-Email", ownerEmail)
		subReq.Header.Set("X-Test-Pad-Profile", profileID)
		subReq.Header.Set("Origin", testOrigin)
		subRec := httptest.NewRecorder()
		rt.Handler().ServeHTTP(subRec, subReq)
		require.Equal(t, http.StatusOK, subRec.Code, "subdomain bootstrap without X-Tenant-ID: %s", subRec.Body.String())

		mismatchReq := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context?surface=tenant", nil)
		mismatchReq.Host = slugA + ".localhost:5173"
		mismatchReq.Header.Set("X-Test-Pad-Email", ownerEmail)
		mismatchReq.Header.Set("X-Test-Pad-Profile", profileID)
		mismatchReq.Header.Set("X-Tenant-ID", wsB.TenantID)
		mismatchReq.Header.Set("Origin", testOrigin)
		mismatchRec := httptest.NewRecorder()
		rt.Handler().ServeHTTP(mismatchRec, mismatchReq)
		require.Equal(t, http.StatusForbidden, mismatchRec.Code, "cross-subdomain X-Tenant-ID must be rejected")
	}

	// HTTP helpers for workspace A.
	ownerJSON := func(method, path string, body any) (int, map[string]any, []*http.Cookie) {
		t.Helper()
		var raw []byte
		if body != nil {
			var mErr error
			raw, mErr = json.Marshal(body)
			require.NoError(t, mErr)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Pad-Email", ownerEmail)
		req.Header.Set("X-Test-Pad-Profile", profileID)
		req.Header.Set("X-Tenant-ID", wsA.TenantID)
		req.Header.Set("X-Company-ID", wsA.CompanyID)
		req.Header.Set("Origin", testOrigin)
		rec := httptest.NewRecorder()
		rt.Handler().ServeHTTP(rec, req)
		var parsed map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
		return rec.Code, parsed, rec.Result().Cookies()
	}

	fpPayload := `{"timezone_offset":0,"user_agent":"e2e-pos-tablet"}`
	fpHeader := base64.StdEncoding.EncodeToString([]byte(fpPayload))

	posPublicJSON := func(path string, body any, cookies []*http.Cookie) (int, map[string]any, []*http.Cookie) {
		t.Helper()
		raw, mErr := json.Marshal(body)
		require.NoError(t, mErr)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-POS-Device-Fingerprint", fpHeader)
		req.Header.Set("Origin", testOrigin)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		rt.Handler().ServeHTTP(rec, req)
		var parsed map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
		return rec.Code, parsed, rec.Result().Cookies()
	}

	cashierJSON := func(token, method, path string, body any) (int, map[string]any) {
		t.Helper()
		raw, mErr := json.Marshal(body)
		require.NoError(t, mErr)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Tenant-ID", wsA.TenantID)
		req.Header.Set("X-Company-ID", wsA.CompanyID)
		req.Header.Set("Origin", testOrigin)
		rec := httptest.NewRecorder()
		rt.Handler().ServeHTTP(rec, req)
		var parsed map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
		return rec.Code, parsed
	}

	unwrap := func(m map[string]any) map[string]any {
		if d, ok := m["data"].(map[string]any); ok {
			return d
		}
		if r, ok := m["result"].(map[string]any); ok {
			return r
		}
		return m
	}

	// -------------------------------------------------------------------------
	// 2. Configure two shop locations (warehouses) and two POS registers
	// -------------------------------------------------------------------------
	whDowntownID := uuid.NewString()
	whMallID := uuid.NewString()
	_, err = pool.Exec(ctx, `
		INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active, created_at, updated_at)
		VALUES ($1, $3::uuid, $4, 'Downtown Shop', 'WH-DT', true, now(), now()),
		       ($2, $3::uuid, $4, 'Mall Kiosk',    'WH-ML', true, now(), now())`,
		whDowntownID, whMallID, wsA.TenantID, wsA.CompanyID)
	require.NoError(t, err)

	regDowntownID := uuid.NewString()
	regMallID := uuid.NewString()
	_, err = pool.Exec(ctx, `
		INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, code, is_active, status, created_at, updated_at)
		VALUES ($1, $3::uuid, $4, $5, 'Downtown Till 1', 'REG-DT1', true, 'active', now(), now()),
		       ($2, $3::uuid, $4, $6, 'Mall Till 1',     'REG-ML1', true, 'active', now(), now())`,
		regDowntownID, regMallID, wsA.TenantID, wsA.CompanyID, whDowntownID, whMallID)
	require.NoError(t, err)

	// -------------------------------------------------------------------------
	// 3. Bulk upload products (dry-run + commit) with opening stock per location
	// -------------------------------------------------------------------------
	importPayload := map[string]any{
		"company_id": wsA.CompanyID,
		"mode":       "upsert",
		"dry_run":    true,
		"products": []map[string]any{
			{
				"sku":           "COF-LATTE",
				"name":          "Oat Latte",
				"category_name": "Specialty Coffee",
				"barcode":       "6223000111001",
				"price":         5.0,
				"cost_price":    1.5,
				"stock_by_location": map[string]float64{
					"Downtown Shop": 30,
					"Mall Kiosk":    20,
				},
			},
			{
				"sku":           "BAK-CROIS",
				"name":          "Almond Croissant",
				"category_name": "Artisan Bakery",
				"barcode":       "6223000111002",
				"price":         4.0,
				"cost_price":    1.2,
				"stock_by_location": map[string]float64{
					"Downtown Shop": 15,
					"Mall Kiosk":    10,
				},
			},
		},
	}

	code, body, _ := ownerJSON(http.MethodPost, "/api/v1/functions/importProducts", importPayload)
	require.Equal(t, http.StatusOK, code, "dry-run importProducts: %+v", body)
	dryRes := unwrap(body)
	require.Equal(t, true, dryRes["dry_run"])
	require.EqualValues(t, 2, dryRes["created"])
	require.EqualValues(t, 0, dryRes["failed"])

	importPayload["dry_run"] = false
	code, body, _ = ownerJSON(http.MethodPost, "/api/v1/functions/importProducts", importPayload)
	require.Equal(t, http.StatusOK, code, "commit importProducts: %+v", body)
	commitRes := unwrap(body)
	require.EqualValues(t, 2, commitRes["created"])
	require.EqualValues(t, 4, commitRes["stock_lines_posted"])

	rows, ok := commitRes["rows"].([]any)
	require.True(t, ok && len(rows) == 2)
	latteID := rows[0].(map[string]any)["product_id"].(string)
	croissantID := rows[1].(map[string]any)["product_id"].(string)
	require.NotEmpty(t, latteID)
	require.NotEmpty(t, croissantID)

	// Confirm per-location stock balances were seeded independently.
	stockQty := func(productID, warehouseID string) float64 {
		t.Helper()
		var qty float64
		qErr := pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(quantity_on_hand), 0) FROM stock_levels
			 WHERE tenant_id = $1::uuid AND company_id = $2 AND product_id = $3 AND warehouse_id = $4 AND deleted_at IS NULL`,
			wsA.TenantID, wsA.CompanyID, productID, warehouseID).Scan(&qty)
		require.NoError(t, qErr)
		return qty
	}
	require.InDelta(t, 30.0, stockQty(latteID, whDowntownID), 0.001)
	require.InDelta(t, 20.0, stockQty(latteID, whMallID), 0.001)

	// -------------------------------------------------------------------------
	// 4. Pair two POS terminals (Postgres fallback pos_ephemeral_kv, NO Redis!)
	// -------------------------------------------------------------------------
	pairRegister := func(registerID, registerName string) ([]*http.Cookie, map[string]any) {
		t.Helper()
		st, genBody, _ := ownerJSON(http.MethodPost, "/api/v1/auth/device-link/generate", map[string]any{
			"register_id":   registerID,
			"register_name": registerName,
			"method":        "numeric",
		})
		require.Equal(t, http.StatusOK, st, "generate device link: %+v", genBody)
		gen := unwrap(genBody)
		pairingToken, _ := gen["pairing_token"].(string)
		if pairingToken == "" {
			if disp, ok := gen["display"].(map[string]any); ok {
				pairingToken, _ = disp["numeric_code"].(string)
			}
		}
		require.NotEmpty(t, pairingToken, "expected pairing code in %+v", gen)

		st, claimBody, cookies := posPublicJSON("/api/v1/public/auth/device-link/claim", map[string]any{
			"pairing_token": strings.ReplaceAll(pairingToken, " ", ""),
			"fingerprint":   map[string]any{"timezone_offset": 0, "user_agent": "e2e-pos-tablet"},
		}, nil)
		require.Equal(t, http.StatusOK, st, "claim device link: %+v", claimBody)
		require.NotEmpty(t, cookies, "claim must set HttpOnly device cookie")

		// Cold-start verify confirms register_name & warehouse_id.
		st, verifyBody, verifyCookies := posPublicJSON("/api/v1/public/pos/device/verify", map[string]any{}, cookies)
		require.Equal(t, http.StatusOK, st, "verify device: %+v", verifyBody)
		if len(verifyCookies) > 0 {
			cookies = verifyCookies
		}
		return cookies, unwrap(verifyBody)
	}

	dtCookies, dtVerified := pairRegister(regDowntownID, "Downtown Till 1")
	require.Equal(t, "Downtown Till 1", dtVerified["register_name"])
	require.Equal(t, whDowntownID, dtVerified["warehouse_id"])

	mallCookies, mallVerified := pairRegister(regMallID, "Mall Till 1")
	require.Equal(t, "Mall Till 1", mallVerified["register_name"])
	require.Equal(t, whMallID, mallVerified["warehouse_id"])

	// -------------------------------------------------------------------------
	// 5. Create POS-only staff with location scoping + verify back-office block
	// -------------------------------------------------------------------------
	createStaff := func(name, pin, badge string, warehouses []string) (string, string) {
		t.Helper()
		st, resBody, _ := ownerJSON(http.MethodPost, "/api/v1/functions/createPosStaff", map[string]any{
			"company_id":            wsA.CompanyID,
			"full_name":             name,
			"pos_role":              "cashier",
			"pin":                   pin,
			"badge_id":              badge,
			"allowed_warehouse_ids": warehouses,
		})
		require.Equal(t, http.StatusOK, st, "createPosStaff %s: %+v", name, resBody)
		d := unwrap(resBody)
		userID, _ := d["user_id"].(string)
		empID, _ := d["employee_id"].(string)
		require.NotEmpty(t, userID)
		require.NotEmpty(t, empID)
		return userID, empID
	}

	cashierDtUser, _ := createStaff("Dana Downtown", "1111", "BADGE-DT", []string{whDowntownID})
	cashierMallUser, _ := createStaff("Mona Mall", "2222", "BADGE-ML", []string{whMallID})
	cashierFloatUser, _ := createStaff("Fadi Float", "3333", "BADGE-FL", nil)

	// Confirm POS-only staff have users.pos_only = true and do not show up in back-office workspace listings.
	var posOnlyEmail string
	var isPosOnly bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT email, pos_only FROM workspace_members WHERE id = $1`, cashierDtUser).Scan(&posOnlyEmail, &isPosOnly))
	require.True(t, isPosOnly)
	posWorkspaces, err := rt.ListWorkspacesForEmail(ctx, posOnlyEmail)
	require.NoError(t, err)
	require.Empty(t, posWorkspaces, "POS-only staff must not appear as back-office ERP workspaces")

	// Downtown terminal cashier bundle includes Dana + Fadi (+ owner) and excludes Mona (Mall-only).
	code, bundleBody, _ := posPublicJSON("/api/v1/public/pos/device/cashier-bundle", map[string]any{}, dtCookies)
	require.Equal(t, http.StatusOK, code, "cashier-bundle downtown: %+v", bundleBody)
	rawCashiers, _ := unwrap(bundleBody)["cashiers"].([]any)
	dtCashierIDs := map[string]bool{}
	for _, c := range rawCashiers {
		if m, ok := c.(map[string]any); ok {
			if uid, ok := m["user_id"].(string); ok {
				dtCashierIDs[uid] = true
			}
		}
	}
	require.True(t, dtCashierIDs[cashierDtUser], "Downtown cashier must appear in Downtown terminal bundle")
	require.True(t, dtCashierIDs[cashierFloatUser], "Float cashier must appear in Downtown terminal bundle")
	require.False(t, dtCashierIDs[cashierMallUser], "Mall-only cashier must NOT appear in Downtown terminal bundle")

	// Mall-only cashier trying to PIN-login at Downtown terminal is rejected with 403.
	code, deniedBody, _ := posPublicJSON("/api/v1/public/pos/sessions/cashier-login", map[string]any{
		"user_id": cashierMallUser,
		"pin":     "2222",
	}, dtCookies)
	require.Equal(t, http.StatusForbidden, code, "Mall cashier at Downtown terminal must be forbidden: %+v", deniedBody)

	// -------------------------------------------------------------------------
	// 6. Sell across locations, switch cashiers on same terminal, close shifts
	// -------------------------------------------------------------------------
	unlockTerminal := func(cookies []*http.Cookie, userID, pin string) string {
		t.Helper()
		st, loginBody, _ := posPublicJSON("/api/v1/public/pos/sessions/cashier-login", map[string]any{
			"user_id": userID,
			"pin":     pin,
		}, cookies)
		require.Equal(t, http.StatusOK, st, "cashier login %s: %+v", userID, loginBody)
		tok, _ := unwrap(loginBody)["session_token"].(string)
		require.NotEmpty(t, tok)
		return tok
	}

	openShiftAndSell := func(token, registerID, productID, productName string, qty float64, unitPrice float64) (string, string) {
		t.Helper()
		st, openBody := cashierJSON(token, http.MethodPost, "/api/v1/functions/openPosSession", map[string]any{
			"register_id":     registerID,
			"opening_balance": 100.0,
		})
		require.Equal(t, http.StatusOK, st, "openPosSession: %+v", openBody)
		sess, _ := unwrap(openBody)["session"].(map[string]any)
		sessID, _ := sess["id"].(string)
		require.NotEmpty(t, sessID)

		subtotal := qty * unitPrice
		tax := subtotal * 0.10
		total := subtotal + tax
		st, saleBody := cashierJSON(token, http.MethodPost, "/api/v1/functions/processSaleTransaction", map[string]any{
			"register_id":     registerID,
			"session_id":      sessID,
			"customer_name":   "Walk-in customer",
			"currency":        "USD",
			"payment_method":  "cash",
			"subtotal":        subtotal,
			"discount":        0,
			"tax":             tax,
			"total":           total,
			"amount_received": total,
			"change_given":    0,
			"idempotency_key": "e2e-" + uuid.NewString(),
			"items": []map[string]any{
				{
					"product_id":     productID,
					"product_name":   productName,
					"quantity":       qty,
					"unit_price":     unitPrice,
					"discount_total": 0,
					"tax_total":      tax,
					"line_total":     total,
				},
			},
		})
		require.Equal(t, http.StatusOK, st, "processSaleTransaction: %+v", saleBody)
		sd := unwrap(saleBody)
		saleID, _ := sd["sale_id"].(string)
		if saleID == "" {
			saleID, _ = sd["id"].(string)
		}
		require.NotEmpty(t, saleID, "expected sale_id in %+v", sd)
		return sessID, saleID
	}

	// Sale 1: Dana Downtown sells 3 Oat Lattes at Downtown Till 1 ($16.50 incl 10% tax).
	dtToken1 := unlockTerminal(dtCookies, cashierDtUser, "1111")
	dtSess1, _ := openShiftAndSell(dtToken1, regDowntownID, latteID, "Oat Latte", 3, 5.0)

	// Close Dana's shift before Fadi takes over Downtown Till 1 (without unpairing!).
	code, closeBody := cashierJSON(dtToken1, http.MethodPost, "/api/v1/functions/sessionOperations", map[string]any{
		"action":     "close_session",
		"session_id": dtSess1,
		"session_update": map[string]any{
			"closing_balance": 116.5,
			"notes":           "End of morning shift",
		},
	})
	require.Equal(t, http.StatusOK, code, "close Dana shift: %+v", closeBody)

	// Lock Dana out & switch to Float Cashier on the EXACT SAME paired Downtown terminal.
	code, _, _ = posPublicJSON("/api/v1/public/pos/sessions/cashier-logout", map[string]any{"session_token": dtToken1}, dtCookies)
	require.Equal(t, http.StatusOK, code)

	dtToken2 := unlockTerminal(dtCookies, cashierFloatUser, "3333")
	dtSess2, _ := openShiftAndSell(dtToken2, regDowntownID, croissantID, "Almond Croissant", 2, 4.0)
	code, _ = cashierJSON(dtToken2, http.MethodPost, "/api/v1/functions/sessionOperations", map[string]any{
		"action":     "close_session",
		"session_id": dtSess2,
		"session_update": map[string]any{
			"closing_balance": 108.8,
		},
	})
	require.Equal(t, http.StatusOK, code)

	// Sale 3: Mona Mall sells 5 Oat Lattes at Mall Till 1 ($27.50 incl 10% tax).
	mallToken := unlockTerminal(mallCookies, cashierMallUser, "2222")
	mallSess, _ := openShiftAndSell(mallToken, regMallID, latteID, "Oat Latte", 5, 5.0)
	code, _ = cashierJSON(mallToken, http.MethodPost, "/api/v1/functions/sessionOperations", map[string]any{
		"action":     "close_session",
		"session_id": mallSess,
		"session_update": map[string]any{
			"closing_balance": 127.5,
		},
	})
	require.Equal(t, http.StatusOK, code)

	// Verify independent per-location stock deduction:
	// Downtown Latte: 30 - 3 = 27; Mall Latte: 20 - 5 = 15; Downtown Croissant: 15 - 2 = 13.
	require.InDelta(t, 27.0, stockQty(latteID, whDowntownID), 0.001)
	require.InDelta(t, 15.0, stockQty(latteID, whMallID), 0.001)
	require.InDelta(t, 13.0, stockQty(croissantID, whDowntownID), 0.001)

	// Verify closed sessions and EOD historical records are preserved.
	var closedSessions int
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT count(*) FROM cashier_sessions
		 WHERE tenant_id = $1::uuid AND company_id = $2 AND status = 'closed'`,
		wsA.TenantID, wsA.CompanyID).Scan(&closedSessions))
	require.Equal(t, 3, closedSessions)

	// Seed one historical sale from 2 years ago + one from yesterday (previous period)
	// so multi-year weekly reports & period-over-period comparisons have real SQL data.
	nowUTC := time.Now().UTC()
	todayStr := nowUTC.Format(time.DateOnly)
	yesterday := nowUTC.AddDate(0, 0, -1)
	twoYearsAgo := nowUTC.AddDate(-2, 0, 0)
	for i, hist := range []struct {
		at       time.Time
		total    float64
		regID    string
		invoice  string
	}{
		{at: yesterday, total: 20.0, regID: regDowntownID, invoice: "INV-HIST-YEST"},
		{at: twoYearsAgo, total: 100.0, regID: regMallID, invoice: "INV-HIST-2Y"},
	} {
		_, err = pool.Exec(ctx, `
			INSERT INTO sales (id, tenant_id, company_id, register_id, invoice_number, sale_date, subtotal, tax, total, status, payment_method, created_at, updated_at)
			VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, 0, $7, 'completed', 'cash', $6, $6)`,
			uuid.NewString(), wsA.TenantID, wsA.CompanyID, hist.regID, fmt.Sprintf("%s-%d", hist.invoice, i), hist.at, hist.total)
		require.NoError(t, err)
	}

	// -------------------------------------------------------------------------
	// 7. Verify Hourly, Daily, Weekly (multi-year), Location, Register & Comparison reports
	// -------------------------------------------------------------------------
	// 7a. Hourly report for today across all locations + compare_previous (vs yesterday's $20.00).
	code, hourlyBody, _ := ownerJSON(http.MethodPost, "/api/v1/functions/getSalesAnalytics", map[string]any{
		"date_from":        todayStr,
		"date_to":          todayStr,
		"granularity":      "hourly",
		"compare_previous": true,
	})
	require.Equal(t, http.StatusOK, code, "hourly getSalesAnalytics: %+v", hourlyBody)
	hourlyRes := unwrap(hourlyBody)
	require.Equal(t, "hourly", hourlyRes["granularity"])
	// Today's sales: 16.50 + 8.80 + 27.50 = 52.80 across 3 transactions.
	require.InDelta(t, 52.80, hourlyRes["net"].(float64), 0.01)
	require.EqualValues(t, 3, hourlyRes["transactions"])
	require.NotEmpty(t, hourlyRes["hourly"], "expected hourly buckets for today")
	byLoc, _ := hourlyRes["by_location"].([]any)
	require.Len(t, byLoc, 2, "expected 2 locations in by_location breakdown")
	byReg, _ := hourlyRes["by_register"].([]any)
	require.Len(t, byReg, 2, "expected 2 registers in by_register breakdown")
	prev, ok := hourlyRes["previous_period"].(map[string]any)
	require.True(t, ok, "expected previous_period comparison block")
	require.InDelta(t, 20.0, prev["net"].(float64), 0.01)

	// 7b. Daily report filtered to Downtown location only (16.50 + 8.80 = 25.30).
	code, dtRepBody, _ := ownerJSON(http.MethodPost, "/api/v1/functions/getSalesAnalytics", map[string]any{
		"date_from":    todayStr,
		"date_to":      todayStr,
		"granularity":  "daily",
		"warehouse_id": whDowntownID,
	})
	require.Equal(t, http.StatusOK, code, "downtown daily report: %+v", dtRepBody)
	dtRep := unwrap(dtRepBody)
	require.InDelta(t, 25.30, dtRep["net"].(float64), 0.01)
	require.EqualValues(t, 2, dtRep["transactions"])

	// 7c. Daily report filtered to Mall Register only (27.50).
	code, mallRepBody, _ := ownerJSON(http.MethodPost, "/api/v1/functions/getSalesAnalytics", map[string]any{
		"date_from":   todayStr,
		"date_to":     todayStr,
		"granularity": "daily",
		"register_id": regMallID,
	})
	require.Equal(t, http.StatusOK, code, "mall register report: %+v", mallRepBody)
	mallRep := unwrap(mallRepBody)
	require.InDelta(t, 27.50, mallRep["net"].(float64), 0.01)
	require.EqualValues(t, 1, mallRep["transactions"])

	// 7d. Multi-year Weekly historical report (> 2 years span: includes $100 historical + $20 yesterday + $52.80 today = $172.80).
	code, weeklyBody, _ := ownerJSON(http.MethodPost, "/api/v1/functions/getSalesAnalytics", map[string]any{
		"date_from":   twoYearsAgo.AddDate(0, 0, -7).Format(time.DateOnly),
		"date_to":     todayStr,
		"granularity": "weekly",
	})
	require.Equal(t, http.StatusOK, code, "multi-year weekly report: %+v", weeklyBody)
	weeklyRes := unwrap(weeklyBody)
	require.Equal(t, "weekly", weeklyRes["granularity"])
	require.InDelta(t, 172.80, weeklyRes["net"].(float64), 0.01)
	require.EqualValues(t, 5, weeklyRes["transactions"])
	weeklyBuckets, _ := weeklyRes["weekly"].([]any)
	require.GreaterOrEqual(t, len(weeklyBuckets), 2, "expected multiple historical weekly buckets across years")
}
