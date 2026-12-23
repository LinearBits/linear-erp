//go:build integration

package http_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/customers"
	"github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// deskApp is a crmApp whose records are written the way the forms write them,
// with quotations.
type deskApp struct {
	*crmApp
	records *entityaccess.Service
}

func newDeskApp(t *testing.T) *deskApp {
	t.Helper()
	a := newCRMApp(t)
	customers.RegisterCRUDServices(crud.DefaultRegistry().Binder(), a.customers)
	sales.RegisterCRUDServices(crud.DefaultRegistry().Binder(), salesservice.NewService(a.deps))
	a.deps.Registry.Register(plugincaps.CapQuotationDrafts, sales.NewQuotationDrafts(a.deps))
	return &deskApp{crmApp: a, records: entityaccess.FromDeps(a.deps)}
}

func (d *deskApp) manager() tenant.Scope { return d.scope("boss", "manager") }

func (d *deskApp) enquiry(fields map[string]any) string {
	d.t.Helper()
	row, err := d.records.Create(d.as(d.manager()), "CustomerEnquiry", fields)
	require.NoError(d.t, err)
	return row["id"].(string)
}

func (d *deskApp) stage(id string) string {
	return d.text(`SELECT status || '/' || lost_reason || '/' || (closed_at IS NOT NULL) FROM customer_enquiries WHERE id = $1`, id)
}

// Someone who asked becomes a customer with a quotation, once however often it
// is asked for.
func TestEnquiry_BecomesACustomerAndAQuotation(t *testing.T) {
	d := newDeskApp(t)
	id := d.enquiry(map[string]any{
		"title": "  40 aprons with a logo ", "person_name": "Omar Said", "organisation": "Corner Bakery", "email": "Omar@Bakery.example", "phone": "+20 100 123 4567",
		"source": "website", "expected_value": 4000, "next_step": "Send prices", "next_step_on": "2026-12-22", "lost_reason": "no", "quotation_id": "q",
	})
	require.Equal(t, "40 aprons with a logo|omar@bakery.example|boss|new||none|4000.0000", d.text(`
		SELECT concat_ws('|', title, email, owner_id, status, lost_reason, COALESCE(quotation_id, 'none'), expected_value) FROM customer_enquiries WHERE id = $1`, id))

	var wg sync.WaitGroup
	answers := make([]map[string]any, 4)
	for i := range answers {
		wg.Go(func() {
			_, answers[i] = d.call(d.manager(), "convertEnquiry", map[string]any{"enquiry_id": id, "quotation": true})
		})
	}
	wg.Wait()
	for _, answer := range answers {
		require.Equal(t, answers[0]["customer_id"], answer["customer_id"])
		require.Equal(t, answers[0]["quotation_id"], answer["quotation_id"])
		require.Equal(t, "quoted", answer["status"])
	}
	customer := answers[0]["customer_id"].(string)
	require.Equal(t, "Corner Bakery|business|omar@bakery.example|Omar Said", d.text(`
		SELECT concat_ws('|', c.full_name, c.customer_type, c.email, p.name) FROM customers c JOIN customer_contacts p ON p.customer_id = c.id WHERE c.id = $1`, customer))
	require.EqualValues(t, 1, d.number(`SELECT count(*) FROM customers WHERE company_id = $1 AND full_name = 'Corner Bakery'`, d.companyID))
	require.Equal(t, "draft|40 aprons with a logo|Corner Bakery", d.text(`
		SELECT concat_ws('|', status, notes, customer_name) FROM quotations WHERE id = $1 AND customer_id = $2`, answers[0]["quotation_id"], customer))
	require.Len(t, d.log.said(id, "converted"), 1)
}

func TestEnquiry_ForACustomerWhoIsThere(t *testing.T) {
	d := newDeskApp(t)
	ana, other := d.customer("Ana", "ana@home.example"), d.customer("Other", "")
	d.exec(`UPDATE customers SET phone = '0100-123-4567' WHERE id = $1`, ana)
	id := d.enquiry(map[string]any{"title": "Cake", "person_name": "Ana", "phone": "+20 100 123 4567"})

	found := d.boss("findEnquiryCustomers", map[string]any{"enquiry_id": id})["customers"].([]any)
	require.Len(t, found, 1)
	require.Equal(t, ana, found[0].(map[string]any)["id"])

	out := d.boss("convertEnquiry", map[string]any{"enquiry_id": id, "customer_id": ana})
	require.Equal(t, ana, out["customer_id"])
	require.Equal(t, false, out["customer_added"])
	require.Equal(t, "contacted", out["status"])
	require.Contains(t, d.refused(http.StatusConflict, "convertEnquiry", map[string]any{"enquiry_id": id, "customer_id": other}), "another customer")
	require.EqualValues(t, 2, d.number(`SELECT count(*) FROM customers WHERE company_id = $1`, d.companyID))
}

func TestEnquiry_IsWonOrLostWithAReason(t *testing.T) {
	d := newDeskApp(t)
	id := d.enquiry(map[string]any{"title": "Cake", "person_name": "Ana"})
	as := d.as(d.manager())

	for _, status := range []string{"won", "lost"} {
		_, err := d.records.Update(as, "CustomerEnquiry", id, map[string]any{"status": status})
		require.Error(t, err, status)
	}
	_, err := d.records.Update(as, "CustomerEnquiry", id, map[string]any{"status": "contacted"})
	require.NoError(t, err)

	require.Contains(t, d.refused(http.StatusUnprocessableEntity, "settleEnquiry", map[string]any{"enquiry_id": id, "outcome": "lost"}), "say why")
	d.boss("settleEnquiry", map[string]any{"enquiry_id": id, "outcome": "lost", "reason": "Too dear"})
	require.Equal(t, "lost/Too dear/true", d.stage(id))
	require.Contains(t, d.refused(http.StatusConflict, "settleEnquiry", map[string]any{"enquiry_id": id, "outcome": "won"}), "open it again")
	require.Contains(t, d.refused(http.StatusConflict, "convertEnquiry", map[string]any{"enquiry_id": id}), "lost")
	_, err = d.records.Update(as, "CustomerEnquiry", id, map[string]any{"title": "Pie"})
	require.Error(t, err, "a closed enquiry does not change")

	require.Equal(t, "contacted", d.boss("settleEnquiry", map[string]any{"enquiry_id": id, "outcome": "open"})["status"])
	require.Equal(t, "contacted//false", d.stage(id))
	d.boss("settleEnquiry", map[string]any{"enquiry_id": id, "outcome": "won"})
	d.boss("settleEnquiry", map[string]any{"enquiry_id": id, "outcome": "won"})
	require.Equal(t, "won//true", d.stage(id))
	require.Len(t, d.log.said(id, "won", "lost", "reopened"), 3)
}

func TestEnquiry_ChecksWhatItIsGiven(t *testing.T) {
	d := newDeskApp(t)
	as := d.as(d.manager())
	for name, fields := range map[string]map[string]any{
		"nobody asked":      {"title": "Cake"},
		"nothing asked":     {"title": " ", "person_name": "Ana"},
		"a wrong address":   {"title": "Cake", "person_name": "Ana", "email": "ana at home"},
		"below zero":        {"title": "Cake", "person_name": "Ana", "expected_value": -1},
		"no such way":       {"title": "Cake", "person_name": "Ana", "source": "pigeon"},
		"no such day":       {"title": "Cake", "person_name": "Ana", "next_step_on": "soon"},
		"no such customer":  {"title": "Cake", "customer_id": uuid.NewString()},
		"starts out as won": {"title": "Cake", "person_name": "Ana", "status": "won"},
	} {
		_, err := d.records.Create(as, "CustomerEnquiry", fields)
		require.Truef(t, apperr.IsClientStatus(err), "%s: %v", name, err)
	}
	require.Zero(t, d.number(`SELECT count(*) FROM customer_enquiries WHERE company_id = $1`, d.companyID))
}

func (d *deskApp) contact(customer, by, due string, ago time.Duration) string {
	d.t.Helper()
	id := uuid.NewString()
	d.exec(`INSERT INTO customer_interactions (id, tenant_id, company_id, entity_type, entity_id, channel, direction, subject, performed_by, performed_by_name, follow_up_at, created_at)
		VALUES ($1, $2, $3, 'customer', $4, 'call', 'outbound', 'Call about the cake', $5, 'Rana', NULLIF($6, '')::timestamptz, $7)`,
		id, d.tenantID, d.companyID, customer, by, due, time.Now().Add(-ago))
	return id
}

func (d *deskApp) due(sc tenant.Scope, payload map[string]any) []string {
	d.t.Helper()
	code, out := d.call(sc, "listFollowUps", payload)
	require.Equal(d.t, http.StatusOK, code, out)
	list := []string{}
	for _, raw := range out["follow_ups"].([]any) {
		list = append(list, raw.(map[string]any)["id"].(string))
	}
	return list
}

// seesOnly lets its caller see every customer and change none.
type seesOnly struct{ plugincaps.AuthorizationPort }

func (s seesOnly) PassesDataScope(ctx context.Context, entity string, row map[string]any) bool {
	if entity == "Customer" && plugincaps.RecordAction(ctx) == plugincaps.ActionEdit {
		return false
	}
	return s.AuthorizationPort.PassesDataScope(ctx, entity, row)
}

// Seeing a customer is not enough to take a promise made to them off the list.
func TestFollowUp_IsFinishedByWhoMayChangeTheCustomer(t *testing.T) {
	d := newDeskApp(t)
	call := d.contact(d.customer("Ana", ""), "rana", time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly), time.Hour)
	auth := authztest.RealAuthorizationPort()
	d.deps.Registry.Register(plugincaps.CapAuthorization, seesOnly{auth})
	code, out := d.call(d.manager(), "finishFollowUp", map[string]any{"kind": "contact", "id": call})
	require.Equal(t, http.StatusForbidden, code, out)
	require.Equal(t, []string{call}, d.due(d.manager(), nil))
	d.deps.Registry.Register(plugincaps.CapAuthorization, auth)
	d.boss("finishFollowUp", map[string]any{"kind": "contact", "id": call})
	require.Empty(t, d.due(d.manager(), nil))
}

// What was promised for today or before is on one list: the next steps of
// open enquiries and the follow-ups logged with a call.
func TestFollowUps_AreWhatIsDueToday(t *testing.T) {
	d := newDeskApp(t)
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	ana, omar, spoken := d.customer("Ana", "ana@home.example"), d.customer("Omar", ""), d.customer("Zeina", "")

	today := d.enquiry(map[string]any{"title": "Cake", "person_name": "Mona", "phone": "+20 1", "next_step": "Send prices", "next_step_on": day(0)})
	late := d.enquiry(map[string]any{"title": "Pie", "person_name": "Mona", "next_step": "Call", "next_step_on": day(-9)})
	soon := d.enquiry(map[string]any{"title": "Bread", "person_name": "Mona", "next_step": "Call", "next_step_on": day(3)})
	lost := d.enquiry(map[string]any{"title": "Rolls", "person_name": "Mona", "next_step": "Call", "next_step_on": day(-1)})
	d.boss("settleEnquiry", map[string]any{"enquiry_id": lost, "outcome": "lost", "reason": "Closed down"})
	call := d.contact(ana, "rana", day(-1), 72*time.Hour)
	d.contact(omar, "rana", day(5), time.Hour)
	d.contact(spoken, "rana", day(-2), 72*time.Hour)
	d.contact(spoken, "rana", "", time.Minute)

	require.Equal(t, []string{today, call, late}, d.due(d.manager(), nil))
	require.Equal(t, []string{soon, today, call, late}, d.due(d.manager(), map[string]any{"days": 3}))
	require.Equal(t, []string{today, late}, d.due(d.manager(), map[string]any{"mine": true}))
	require.Equal(t, []string{call}, d.due(d.scope("rana", "sales_rep"), map[string]any{"mine": true}))
	require.Equal(t, []string{call}, d.due(d.scope("rana", "sales_rep"), map[string]any{"mine": true}))

	d.boss("finishFollowUp", map[string]any{"kind": "contact", "id": call})
	d.boss("finishFollowUp", map[string]any{"kind": "contact", "id": call})
	d.boss("finishFollowUp", map[string]any{"kind": "enquiry", "id": late, "next_step": "Call again", "next_step_on": day(1)})
	d.boss("finishFollowUp", map[string]any{"kind": "enquiry", "id": today})
	require.Empty(t, d.due(d.manager(), nil))
	require.Equal(t, "Call again "+day(1), d.text(`SELECT next_step || ' ' || next_step_on FROM customer_enquiries WHERE id = $1`, late))
	require.Len(t, d.log.said(call, "followed_up"), 1)
}

func TestEnquiries_StayInTheirCompany(t *testing.T) {
	d, other := newDeskApp(t), newDeskApp(t)
	id := other.enquiry(map[string]any{"title": "Cake", "person_name": "Ana", "next_step_on": "2026-12-01"})
	for fn, payload := range map[string]map[string]any{
		"convertEnquiry":       {"enquiry_id": id},
		"settleEnquiry":        {"enquiry_id": id, "outcome": "won"},
		"findEnquiryCustomers": {"enquiry_id": id},
		"finishFollowUp":       {"kind": "enquiry", "id": id},
	} {
		d.refused(http.StatusNotFound, fn, payload)
	}
	require.Empty(t, d.due(d.manager(), nil))
	rows, total, err := d.records.List(d.as(d.manager()), "CustomerEnquiry", nil, 10, 0)
	require.NoError(t, err)
	require.Empty(t, rows)
	require.Zero(t, total)
	require.Equal(t, "new//false", other.stage(id))

	for _, role := range []string{"customer", "cashier"} {
		code, _ := other.call(other.scope("u", role), "listFollowUps", nil)
		require.Equal(t, http.StatusForbidden, code, role)
	}
}

// A customer who asks to be erased is erased from what they asked for too,
// also when nobody linked the enquiry to them.
func TestEnquiry_IsPartOfAPrivacyRequest(t *testing.T) {
	d := newDeskApp(t)
	ana := d.customer("Ana Petrova", "ana@home.example")
	linked := d.enquiry(map[string]any{"title": "Cake for Ana", "customer_id": ana, "notes": "Rings before noon"})
	loose := d.enquiry(map[string]any{"title": "Pie for Ana", "person_name": "Ana Petrova", "email": "ANA@home.example"})
	someone := d.enquiry(map[string]any{"title": "Bread", "person_name": "Mona", "email": "mona@home.example"})
	d.boss("settleEnquiry", map[string]any{"enquiry_id": loose, "outcome": "lost", "reason": "Ana moved away"})

	svc := personaldata.New(d.deps.Config, d.deps.DB, d.deps.TxMgr, nil)
	r, err := svc.Create(d.as(d.scope("boss", "admin")), personaldata.NewRequest{PersonKind: pluginkit.PersonCustomer, PersonID: ana, Kind: personaldata.KindErase})
	require.NoError(t, err)
	_, err = svc.Erase(d.as(d.scope("chief", "admin")), r.ID, "")
	require.NoError(t, err)
	require.Zero(t, d.number(`SELECT count(*) FROM customer_enquiries e WHERE id = ANY ($1) AND (to_jsonb(e)::text ILIKE '%ana%' OR email <> '')`, []string{linked, loose}))
	require.Equal(t, "Bread Mona", d.text(`SELECT title || ' ' || person_name FROM customer_enquiries WHERE id = $1`, someone))
}
