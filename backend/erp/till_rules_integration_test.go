//go:build integration

package erp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

// What a role never allows holds at the till too: a PIN sign-in works by the
// built-in till role, and that role does not lift it.
func TestWhatARoleNeverAllowsHoldsAtTheTill(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	crud.SetDefaultRegistryForTest(nil) // its services keep an earlier test's pool
	till := openCheckoutShop(ctx, t)
	var cashier, builtIn string
	require.NoError(t, till.pool.QueryRow(ctx, `SELECT user_id FROM employees WHERE tenant_id = $1::uuid AND full_name = 'Cara Cashier'`, till.tenantID).Scan(&cashier))
	require.NoError(t, till.pool.QueryRow(ctx, `SELECT id FROM user_roles WHERE auth_user_id = $1`, cashier).Scan(&builtIn))
	shop := &rolesShop{t: t, ctx: ctx, rt: till.rt, pool: till.pool, tenantID: till.tenantID, companyID: till.companyID}
	boss, bossID := shop.person("boss")
	shop.insert("user_roles", map[string]any{"auth_user_id": bossID, "role_type": "tenant_admin", "status": "active", "is_active": true, "company_id": nil})
	shop.owner = boss

	at := func(method, path string, body any) (int, map[string]any) {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw)).WithContext(ctx)
		req.RemoteAddr = till.remoteAddr
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", testOrigin)
		for k, v := range till.till() {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		till.rt.Handler().ServeHTTP(rec, req)
		var out map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
		return rec.Code, out
	}
	addCustomer := func() int {
		code, out := at(http.MethodPost, "/api/v1/entities/Customer", map[string]any{"full_name": "Walk In"})
		require.Less(t, code, http.StatusInternalServerError, "%+v", out)
		return code
	}
	product := shop.insert("products", map[string]any{"name": "Kettle", "sku": "KETTLE-1", "price": 90, "cost_price": 73.19})
	openProduct := func() string {
		code, out := at(http.MethodGet, "/api/v1/entities/Product/"+product, nil)
		require.Equal(t, http.StatusOK, code, "%+v", out)
		return asJSON(t, out)
	}
	require.Contains(t, openProduct(), "73.19")
	require.Less(t, addCustomer(), 300, "a cashier adds customers")

	role := shop.roleWith(map[string]any{
		"restrictions": []map[string]any{{"resource": "customer", "action": "create"}},
		"field_rules":  []map[string]any{{"resource": "product", "field": "cost_price", "access": "hidden"}},
	}, "Till without new customers", "cashier", "product:view", "sale:view", "sale:create", "customer:view", "customer:create")
	shop.give(cashier, "cashier", map[string]any{"role_id": role})
	till.signIn(ctx, cashier)
	require.Equal(t, http.StatusForbidden, addCustomer())
	require.Contains(t, openProduct(), "73.19", "the built-in cashier role beside it shows costs")
	code, _ := shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": builtIn})
	require.Equal(t, http.StatusOK, code)
	till.signIn(ctx, cashier)
	require.NotContains(t, openProduct(), "73.19")
	require.Equal(t, http.StatusForbidden, addCustomer())
	till.cashSale(ctx)
	var may map[string]map[string]bool
	require.NoError(t, json.Unmarshal([]byte(till.permissions), &may))
	require.True(t, may["customer"]["view"], "%+v", may["customer"])
	require.False(t, may["customer"]["create"], "the till is told what the server answers")
}

// A supervisor of chosen branches who signs in with a PIN reaches no other
// branch's records than when they sign in with their password.
func TestATillSignInKeepsToThePersonsBranches(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	crud.SetDefaultRegistryForTest(nil) // its services keep an earlier test's pool
	till := openCheckoutShop(ctx, t)
	var cashier, builtIn string
	require.NoError(t, till.pool.QueryRow(ctx, `SELECT user_id FROM employees WHERE tenant_id = $1::uuid AND full_name = 'Cara Cashier'`, till.tenantID).Scan(&cashier))
	require.NoError(t, till.pool.QueryRow(ctx, `SELECT id FROM user_roles WHERE auth_user_id = $1`, cashier).Scan(&builtIn))
	shop := &rolesShop{t: t, ctx: ctx, rt: till.rt, pool: till.pool, tenantID: till.tenantID, companyID: till.companyID}
	boss, bossID := shop.person("boss")
	shop.insert("user_roles", map[string]any{"auth_user_id": bossID, "role_type": "tenant_admin", "status": "active", "is_active": true, "company_id": nil})
	shop.owner = boss
	south := shop.branch("South")
	register := shop.insert("registers", map[string]any{"name": "South till", "code": "SOUTH-1", "warehouse_id": south, "is_active": true})
	sale := shop.insert("sales", map[string]any{"sale_number": "S-SOUTH", "register_id": register, "status": "completed", "total": 88881, "subtotal": 88881, "currency": "USD", "sale_date": time.Now().Add(-time.Hour)})

	open := func() int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Sale/"+sale, nil).WithContext(ctx)
		req.RemoteAddr = till.remoteAddr
		for k, v := range till.till() {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		till.rt.Handler().ServeHTTP(rec, req)
		return rec.Code
	}
	shop.give(cashier, "supervisor")
	code, _ := shop.fn(shop.owner, "revokeUserRole", map[string]any{"assignment_id": builtIn})
	require.Equal(t, http.StatusOK, code)
	till.signIn(ctx, cashier)
	require.Equal(t, http.StatusOK, open(), "a supervisor of every branch")
	require.NoError(t, till.pool.QueryRow(ctx, `UPDATE user_roles SET warehouse_ids = ARRAY[$2] WHERE auth_user_id = $1 AND role_type = 'supervisor' RETURNING id`, cashier, till.id("warehouse")).Scan(&builtIn))
	till.signIn(ctx, cashier)
	require.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, open())
	till.cashSale(ctx)
}
