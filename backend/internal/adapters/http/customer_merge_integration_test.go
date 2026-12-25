//go:build integration

package http_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/customers"
	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/modules/customers/service"
	"github.com/LinearBits/linear-erp/internal/platform/customermerge"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// sale is a sale from a till shift that is closed since.
func (a *crmApp) sale(customer string) string {
	a.t.Helper()
	register, session, cashier, id := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	a.exec(`INSERT INTO employees (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Rana')`, cashier, a.tenantID, a.companyID)
	a.exec(`INSERT INTO registers (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'Till', 'closed')`, register, a.tenantID, a.companyID)
	a.exec(`INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, cashier_id, status, opening_balance, opened_at) VALUES ($1, $2, $3, $4, $5, 'open', 0, now() - interval '4 days')`,
		session, a.tenantID, a.companyID, register, cashier)
	a.exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, session_id, customer_id, customer_name, sale_number, status, items, total, currency, sale_date)
		VALUES ($1, $2, $3, $4, $5, $6, 'Ana', $7, 'completed', $8::jsonb, 114, 'EGP', now() - interval '3 days')`,
		id, a.tenantID, a.companyID, register, session, customer, "S-"+id[:6], teaLine)
	a.exec(`UPDATE cashier_sessions SET status = 'closed', closed_at = now() - interval '2 days' WHERE id = $1`, session)
	return id
}

func (a *crmApp) points(customer string, points float64) string {
	a.t.Helper()
	account := uuid.NewString()
	a.exec(`INSERT INTO loyalty_accounts (id, tenant_id, company_id, customer_id, status, total_points, total_earned, total_redeemed, tier) VALUES ($1, $2, $3, $4, 'active', $5::numeric, $5::numeric + 5, 5, 'Silver')`,
		account, a.tenantID, a.companyID, customer, points)
	a.exec(`INSERT INTO loyalty_ledgers (id, tenant_id, company_id, account_id, customer_id, transaction_type, points, balance_after, reference_type, reference_id, status)
		VALUES ($1, $2, $3, $4, $5, 'EARN', $6, $6, 'WELCOME', 'first-visit', 'active')`, uuid.NewString(), a.tenantID, a.companyID, account, customer, points)
	a.exec(`UPDATE customers SET loyalty_points = $2::numeric, total_points_earned = $2::numeric + 5, total_points_redeemed = 5 WHERE id = $1`, customer, points)
	return account
}

type standing struct{ balance, credit, points float64 }

func (a *crmApp) standing(customer string) standing {
	a.t.Helper()
	var s standing
	require.NoError(a.t, a.owner.QueryRow(a.ctx, `SELECT account_balance::float8, store_credit_balance::float8, loyalty_points::float8 FROM customers WHERE id = $1`, customer).
		Scan(&s.balance, &s.credit, &s.points))
	return s
}

// Joining two cards gives one customer what both had: invoices, sales, credit,
// points and the details the kept card lacked. Nothing is made or lost.
func TestMergeCustomers_OneCardHasWhatBothHad(t *testing.T) {
	a := newCRMApp(t)
	keep, joined := a.customer("Ana Petrova", "ana@home.example"), a.customer("ANA PETROVA", "ana@work.example")
	older := a.customer("A. Petrova", "")
	a.exec(`UPDATE customers SET phone = '+201001234567', tax_id = '99-1', notes = 'Rings before noon', tags = '["vip","baker"]', store_credit_balance = 12.5,
		custom_fields = '{"cf_size":"M","cf_color":"red"}', total_orders = 2, total_purchases = 228, consent_marketing = true WHERE id = $1`, joined)
	a.exec(`UPDATE customers SET notes = 'Likes tea', tags = '["vip"]', store_credit_balance = 2.5, custom_fields = '{"cf_size":"L"}', total_orders = 1, total_purchases = 72 WHERE id = $1`, keep)
	a.boss("mergeCustomers", map[string]any{"keep_id": joined, "join_id": older})
	invoices := []string{a.openInvoice(keep), a.openInvoice(joined), a.openInvoice(joined)}
	sale := a.sale(joined)
	kept := a.points(keep, 100)
	a.points(joined, 40)
	a.boss("recordCustomerConsent", map[string]any{"customer_id": keep, "kind": "marketing", "granted": true, "source": "phone"})
	a.boss("recordCustomerConsent", map[string]any{"customer_id": joined, "kind": "marketing", "granted": false, "source": "phone"})
	a.boss("saveCustomerContact", map[string]any{"customer_id": joined, "name": "Paul", "email": "paul@work.example", "gets_invoices": true})
	a.boss("logInteraction", map[string]any{"entity_type": "customer", "entity_id": joined, "channel": "call", "direction": "inbound", "subject": "Wants bread"})

	preview := a.boss("previewCustomerMerge", map[string]any{"keep_id": keep, "join_id": joined})
	require.NotContains(t, preview, "blocked")
	require.Subset(t, preview["takes_over"], []any{"phone", "tax_id"})
	require.NotContains(t, preview["takes_over"], "email")
	counts := map[string]float64{}
	for _, r := range preview["records"].([]any) {
		row := r.(map[string]any)
		counts[row["label"].(string)] = row["count"].(float64)
	}
	require.Equal(t, map[string]float64{
		"Invoices": 2, "Sales": 1, "Loyalty points": 1, "Consent": 1, "People to speak to": 1, "Calls, messages and notes": 1,
	}, counts)
	require.Equal(t, float64(1), a.number(`SELECT count(*) FROM invoices WHERE customer_id = $1`, keep), "a preview moves nothing")

	a.boss("mergeCustomers", map[string]any{"keep_id": keep, "join_id": joined})

	require.Equal(t, standing{balance: 342, credit: 15, points: 140}, a.standing(keep))
	require.Equal(t, standing{}, a.standing(joined))
	require.Equal(t, float64(3), a.number(`SELECT count(*) FROM invoices WHERE customer_id = $1 AND id = ANY ($2)`, keep, invoices))
	require.Equal(t, keep, a.text(`SELECT customer_id FROM sales WHERE id = $1`, sale))
	require.Equal(t, float64(140), a.number(`SELECT total_points::float8 FROM loyalty_accounts WHERE id = $1`, kept))
	require.Equal(t, float64(2), a.number(`SELECT count(*) FROM loyalty_ledgers WHERE customer_id = $1 AND account_id = $2`, keep, kept))
	require.Equal(t, float64(1), a.number(`SELECT count(*) FROM loyalty_accounts WHERE customer_id = $1 AND NOT voided`, keep))
	require.Equal(t, "+201001234567|99-1|ana@home.example|3|300|f", a.text(
		`SELECT concat_ws('|', phone, tax_id, email, total_orders, total_purchases::float8, consent_marketing) FROM customers WHERE id = $1`, keep),
		"the kept card has what it lacked, and the latest answer about marketing is no")
	require.Equal(t, "Likes tea\n\nRings before noon", a.text(`SELECT notes FROM customers WHERE id = $1`, keep))
	require.Equal(t, `{"cf_size": "L", "cf_color": "red"}`, a.text(`SELECT custom_fields::text FROM customers WHERE id = $1`, keep))
	require.Equal(t, `["baker", "vip"]`, a.text(`SELECT tags::text FROM customers WHERE id = $1`, keep))
	var people []string
	for _, c := range a.contacts(a.scope("boss", "manager"), keep) {
		people = append(people, c.(map[string]any)["name"].(string)+" "+c.(map[string]any)["email"].(string))
	}
	require.ElementsMatch(t, []string{"Paul paul@work.example", "ANA PETROVA ana@work.example"}, people, "the second address is not lost")

	require.Equal(t, keep, a.text(`SELECT merged_into_id FROM customers WHERE id = $1 AND archived`, joined))
	require.Equal(t, keep, a.text(`SELECT merged_into_id FROM customers WHERE id = $1`, older), "what was joined earlier follows")
	require.Len(t, a.log.said(joined, "joined_with", "joined_to"), 2, "the card remembers both times")
	require.Len(t, a.log.said(keep, "joined_with"), 1)

	a.boss("mergeCustomers", map[string]any{"keep_id": keep, "join_id": joined})
	require.Equal(t, standing{balance: 342, credit: 15, points: 140}, a.standing(keep), "asking again changes nothing")
	require.Equal(t, "Likes tea\n\nRings before noon", a.text(`SELECT notes FROM customers WHERE id = $1`, keep))

	// Points for a sale that was on its way when the cards were joined.
	a.points(joined, 7)
	require.NoError(t, service.NewMerger(a.deps, repository.NewRepository(a.deps.DB), a.customers).CollectLate(a.ctx))
	require.Equal(t, standing{balance: 342, credit: 15, points: 147}, a.standing(keep))
	require.Equal(t, standing{}, a.standing(joined))
	require.Equal(t, float64(147), a.number(`SELECT total_points::float8 FROM loyalty_accounts WHERE id = $1`, kept))
	require.Equal(t, float64(0), a.number(`SELECT count(*) FROM loyalty_ledgers WHERE customer_id = $1`, joined))
}

// The kept card has no points of its own: it gets the other's account with them.
func TestMergeCustomers_PointsGoToACardWithoutAny(t *testing.T) {
	a := newCRMApp(t)
	keep, joined := a.customer("Ana", ""), a.customer("Ana", "")
	account := a.points(joined, 40)
	a.boss("mergeCustomers", map[string]any{"keep_id": keep, "join_id": joined})
	require.Equal(t, standing{points: 40}, a.standing(keep))
	require.Equal(t, keep+"|40", a.text(`SELECT customer_id || '|' || total_points::int FROM loyalty_accounts WHERE id = $1 AND NOT voided`, account))
	require.Equal(t, float64(1), a.number(`SELECT count(*) FROM loyalty_ledgers WHERE customer_id = $1 AND account_id = $2`, keep, account))
}

func TestMergeCustomers_RefusesWhatCannotBeOne(t *testing.T) {
	a := newCRMApp(t)
	ana, eva := a.customer("Ana", "ana@home.example"), a.customer("Eva", "eva@home.example")
	ask := func(keep, join string) map[string]any { return map[string]any{"keep_id": keep, "join_id": join} }

	a.refused(http.StatusUnprocessableEntity, "mergeCustomers", ask(ana, ana))
	a.refused(http.StatusNotFound, "mergeCustomers", ask(ana, uuid.NewString()))

	other := uuid.NewString()
	a.exec(`INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Other shop', 'EGP')`, other, a.tenantID)
	a.exec(`UPDATE customers SET company_id = $2 WHERE id = $1`, eva, other)
	a.refused(http.StatusNotFound, "mergeCustomers", ask(ana, eva))
	a.exec(`UPDATE customers SET company_id = $2 WHERE id = $1`, eva, a.companyID)

	for role, want := range map[string]int{"cashier": http.StatusForbidden, "accountant": http.StatusForbidden} {
		code, out := a.call(a.scope("someone", role), "mergeCustomers", ask(ana, eva))
		require.Equal(t, want, code, "%s: %v", role, out)
	}
	stranger := newCRMApp(t)
	code, _ := stranger.call(tenant.Scope{TenantID: stranger.tenantID, CompanyID: stranger.companyID, UserID: "boss", Role: "manager"}, "previewCustomerMerge", ask(ana, eva))
	require.Equal(t, http.StatusNotFound, code)

	for why, change := range map[string][2]string{
		"walk-in":                {`is_system = true`, `is_system = false`},
		"erased":                 {`anonymized_at = now()`, `anonymized_at = NULL`},
		"waits for approval":     {`requested_credit_limit = 500`, `requested_credit_limit = NULL`},
		"customer portal":        {`company = 'x'`, `company = NULL`},
		"was itself merged into": {`company = 'y'`, `company = NULL`},
	} {
		a.exec(`UPDATE customers SET `+change[0]+` WHERE id = $1`, eva)
		keep, join := ana, eva
		switch why {
		case "customer portal":
			for _, c := range []string{ana, eva} {
				a.exec(`INSERT INTO workspace_members (id, tenant_id, email, customer_id, status) VALUES ($1, $2, $3, $4, 'active')`, uuid.NewString(), a.tenantID, uuid.NewString()+"@x.example", c)
			}
		case "was itself merged into":
			third := a.customer("Third", "")
			a.boss("mergeCustomers", ask(ana, third))
			keep, join = third, eva
		}
		require.Contains(t, a.refused(http.StatusConflict, "mergeCustomers", ask(keep, join)), why)
		require.Contains(t, a.boss("previewCustomerMerge", ask(keep, join))["blocked"], why)
		a.exec(`UPDATE workspace_members SET customer_id = NULL WHERE tenant_id = $1`, a.tenantID)
		a.exec(`UPDATE customers SET `+change[1]+` WHERE id = $1`, eva)
	}
	require.Empty(t, a.text(`SELECT COALESCE(merged_into_id, '') FROM customers WHERE id = $1`, eva))
}

// Two people who join the same pair in opposite directions at once end with one
// customer, and everything is still there.
func TestMergeCustomers_AtTheSameTime(t *testing.T) {
	a := newCRMApp(t)
	one, two := a.customer("Ana", ""), a.customer("Ana", "")
	a.exec(`UPDATE customers SET store_credit_balance = 10 WHERE id = ANY ($1)`, []string{one, two})
	a.openInvoice(one)
	a.openInvoice(two)
	codes := make([]int, 6)
	var wg sync.WaitGroup
	for i := range codes {
		pair := []string{one, two}
		if i%2 == 1 {
			pair = []string{two, one}
		}
		wg.Go(func() {
			codes[i], _ = a.call(a.scope("boss", "manager"), "mergeCustomers", map[string]any{"keep_id": pair[0], "join_id": pair[1]})
		})
	}
	wg.Wait()
	require.Contains(t, codes, http.StatusOK)
	for _, code := range codes {
		require.Contains(t, []int{http.StatusOK, http.StatusConflict}, code)
	}
	require.Equal(t, float64(1), a.number(`SELECT count(*) FROM customers WHERE id = ANY ($1) AND merged_into_id IS NULL`, []string{one, two}))
	keep := a.text(`SELECT id FROM customers WHERE id = ANY ($1) AND merged_into_id IS NULL`, []string{one, two})
	require.Equal(t, standing{balance: 228, credit: 20}, a.standing(keep))
}

func TestFindDoubleCustomers(t *testing.T) {
	a := newCRMApp(t)
	one, two, three := a.customer("Ana Petrova", "ana@home.example"), a.customer("ana  petrova", "ANA@home.example"), a.customer("Bakery", "")
	a.exec(`UPDATE customers SET phone = '+20 100 123 4567' WHERE id = $1`, one)
	a.exec(`UPDATE customers SET mobile = '0100-123-4567' WHERE id = $1`, three)
	a.customer("Somebody else", "else@home.example")
	groups := a.boss("findDoubleCustomers", map[string]any{})["groups"].([]any)
	found := map[string][]any{}
	for _, g := range groups {
		group := g.(map[string]any)
		key := ""
		for _, c := range []string{one, two, three} {
			for _, in := range group["customers"].([]any) {
				if in.(map[string]any)["id"] == c {
					key += map[string]string{one: "1", two: "2", three: "3"}[c]
				}
			}
		}
		found[key] = group["by"].([]any)
	}
	require.Equal(t, map[string][]any{"12": {"email", "full_name"}, "13": {"phone"}}, found)

	clerk := a.scope("clerk", "employee")
	clerk.RoleID = seedCustomRole(a.ctx, t, a.owner, a.tenantID, `{"customer":{"email":false,"phone":false}}`, "customer:view", "customer:edit", "customer:archive")
	code, out := a.call(clerk, "findDoubleCustomers", map[string]any{})
	require.Equal(t, http.StatusOK, code, out)
	require.Len(t, out["groups"], 1, "a detail the role hides is not compared")
	require.NotContains(t, answers(t, out, nil), "ana@home.example")
}

// Erasing the customer who was kept erases the cards joined to them as well.
func TestMergedCard_IsErasedWithTheCustomer(t *testing.T) {
	a := newCRMApp(t)
	keep, joined := a.customer("Ana Petrova", ""), a.customer("Ana Petrova", "ana@home.example")
	a.exec(`UPDATE customers SET address = 'Lipova 4' WHERE id = $1`, joined)
	a.exec(`INSERT INTO customer_enquiries (tenant_id, company_id, title, person_name, email) VALUES ($1, $2, 'Wedding of the Petrovas', 'Ana Petrova', 'ana@home.example')`, a.tenantID, a.companyID)
	a.boss("mergeCustomers", map[string]any{"keep_id": keep, "join_id": joined})
	svc := personaldata.New(a.deps.Config, a.deps.DB, a.deps.TxMgr, nil)
	ask := func(id string) (personaldata.Request, error) {
		r, err := svc.Create(a.as(a.scope("boss", "admin")), personaldata.NewRequest{PersonKind: pluginkit.PersonCustomer, PersonID: id, Kind: personaldata.KindErase})
		require.NoError(t, err)
		return svc.Erase(a.as(a.scope("chief", "admin")), r.ID, "")
	}
	_, err := ask(joined)
	require.ErrorContains(t, err, "merged into another customer")
	_, err = ask(keep)
	require.NoError(t, err)
	require.Zero(t, a.number(`SELECT count(*) FROM customers WHERE id = ANY ($1) AND (full_name LIKE '%Petrova%' OR email IS NOT NULL OR address IS NOT NULL OR anonymized_at IS NULL)`, []string{keep, joined}))
	require.Zero(t, a.number(`SELECT count(*) FROM customer_enquiries WHERE tenant_id = $1 AND (person_name LIKE '%Petrova%' OR title LIKE '%Petrova%' OR email <> '')`, a.tenantID),
		"an enquiry that came from the address of the joined card")
}

func TestMergedCard_StaysClosed(t *testing.T) {
	a := newCRMApp(t)
	keep, joined := a.customer("Ana", ""), a.customer("Ana", "")
	a.boss("mergeCustomers", map[string]any{"keep_id": keep, "join_id": joined})
	pair := customermerge.Pair{TenantID: a.tenantID, Keep: keep, Joined: joined}
	found, err := customermerge.Any(a.ctx, a.owner, pair)
	require.NoError(t, err)
	require.False(t, found)
	ctx := a.as(a.scope("boss", "manager"))
	_, err = a.customers.Update(ctx, joined, map[string]any{"full_name": "Eva"})
	require.ErrorContains(t, err, "merged into another")
	_, err = a.customers.Restore(ctx, joined)
	require.ErrorContains(t, err, "merged into another")
	info, err := customers.NewCustomerLookupPort(a.customers).GetCustomer(ctx, joined)
	require.NoError(t, err)
	require.Equal(t, keep, info.MergedInto)
}
