//go:build integration

package erp

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A reply and an order keep the address they were emailed to. A role that hides
// the customer's or the supplier's address does not read it there: not on the
// record, in a list, by filtering, in the audit log or in the answer to a reply
// of its own.
func TestAHiddenAddressStaysHiddenWhereMailsKeepIt(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Hidden address")
	shop.insert("tenant_modules", map[string]any{"module_code": "tickets", "enabled": true, "status": "active", "company_id": nil})
	const mona, acme = "mona@hidden.example", "orders@acme.example"
	customer := shop.insert("customers", map[string]any{"full_name": "Mona", "email": mona})
	ticket := shop.insert("tickets", map[string]any{"subject": "Late", "status": "open", "ticket_origin": "erp", "customer_id": customer})
	supplier := shop.insert("vendors", map[string]any{"name": "Acme", "email": acme})
	order := shop.insert("purchase_orders", map[string]any{"supplier_id": supplier, "order_number": "PO-1", "status": "sent", "currency": "USD",
		"raw_payload": map[string]any{"last_email": map[string]any{"to": acme, "at": "2026-12-01T10:00:00Z"}, "note": "by the side door"}})
	code, reply := shop.record("TicketComment", "", "", map[string]any{"ticket_id": ticket, "body": "On its way"})
	require.Less(t, code, 300, "%v", reply)
	require.Contains(t, asJSON(t, reply), mona)
	var comment string
	require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM ticket_comments WHERE tenant_id = $1 AND email_to = $2`, shop.tenantID, mona).Scan(&comment))

	grants := []string{"ticket:view", "ticketcomment:view", "ticketcomment:create", "purchaseorder:view", "auditlog:view"}
	read := func(rules map[string]any, name string) (map[string]string, int) {
		email, id := shop.person(name)
		shop.give(id, "employee", map[string]any{"role_id": shop.roleWith(rules, name, "employee", grants...)})
		out := map[string]string{}
		ask := func(what, method, path string, body any) {
			code, answer := shop.callIn(shop.companyID, email, method, "/api/v1/entities/"+path, body)
			require.Less(t, code, 300, "%s: %v", what, answer)
			out[what] = asJSON(t, answer)
		}
		list := map[string]any{"filters": map[string]any{}, "limit": 100}
		ask("the reply", http.MethodGet, "TicketComment/"+comment, nil)
		ask("the replies", http.MethodPost, "TicketComment/filter", list)
		ask("a reply of their own", http.MethodPost, "TicketComment", map[string]any{"ticket_id": ticket, "body": "Sorry"})
		ask("the audit log", http.MethodPost, "AuditLog/filter", list)
		ask("the order", http.MethodGet, "PurchaseOrder/"+order, nil)
		ask("the orders", http.MethodPost, "PurchaseOrder/filter", list)
		code, _ := shop.callIn(shop.companyID, email, http.MethodPost, "/api/v1/entities/TicketComment/filter", map[string]any{"filters": map[string]any{"email_to": mona}, "limit": 1})
		return out, code
	}

	told, filtered := read(map[string]any{"field_rules": []map[string]any{
		{"resource": "customer", "field": "email", "access": "hidden"}, {"resource": "vendor", "field": "email", "access": "hidden"},
	}}, "blind")
	for what, answer := range told {
		require.NotContains(t, answer, mona, what)
		require.NotContains(t, answer, acme, what)
	}
	require.Contains(t, told["the reply"], "On its way")
	require.Contains(t, told["the order"], "by the side door")
	require.Equal(t, http.StatusForbidden, filtered)

	var queued int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM ticket_comments WHERE tenant_id = $1 AND body = 'Sorry' AND email_to = $2`, shop.tenantID, mona).Scan(&queued))
	require.Equal(t, 1, queued, "their reply still goes to the customer")

	told, _ = read(map[string]any{}, "sighted")
	require.Contains(t, told["the reply"], mona)
	require.Contains(t, told["the replies"], mona)
	require.Contains(t, told["a reply of their own"], mona)
	require.Contains(t, told["the order"], acme)
}
