//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	"github.com/LinearBits/linear-erp/internal/platform/callscope"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type sentEmail struct{ to, subject, html string }

// noticeMailer keeps what it was asked to send, or refuses it.
type noticeMailer struct {
	mu   sync.Mutex
	down bool
	// gone is an address that does not exist, and limit what the installation
	// answers when the workspace sent enough today.
	gone  string
	limit error
	sent  []sentEmail
}

func (m *noticeMailer) Available() bool { return true }

func (m *noticeMailer) Send(_ context.Context, to, subject, html string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.down {
		return errors.New("mail server is down")
	}
	if m.limit != nil {
		return m.limit
	}
	if m.gone != "" && to == m.gone {
		return platformemail.Permanent(errors.New("550 no such user"))
	}
	m.sent = append(m.sent, sentEmail{to, subject, html})
	return nil
}

func (m *noticeMailer) switchOff(down bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.down = down
}

func (m *noticeMailer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

// newCollectionBooks is a company that can email its customers and keeps a log
// of them, with one that owes 1140.00 since twenty days ago.
func newCollectionBooks(t *testing.T, authz plugincaps.AuthorizationPort) (*financeBooks, *noticeMailer, string) {
	b := newFinanceBooks(t, authz)
	mailer := &noticeMailer{}
	b.deps.EmailSvc = platformemail.NewService(mailer)
	b.deps.Registry.Register(plugincaps.CapCollectionContacts, plugincaps.CollectionContactsPort(customersservice.NewService(b.deps)))
	b.fin = financeservice.NewService(b.deps, finrepo.NewRepository(b.db))
	b.reports = reportsservice.NewService(b.deps)
	b.registry = functions.NewRegistry()
	financeservice.RegisterFunctions(b.registry, b.fin)
	reportsservice.RegisterFunctions(b.registry, b.reports)
	return b, mailer, b.latePayer("Cairo Bakery", "ap@bakery.example")
}

func (b *financeBooks) latePayer(name, email string) string {
	b.t.Helper()
	customer := b.create("Customer", map[string]any{"full_name": name, "email": email})
	now := time.Now().UTC()
	b.issue(now.AddDate(0, 0, -50).Format(time.DateOnly), 1000, map[string]any{"customer_id": customer, "due_at": now.AddDate(0, 0, -20).Format(time.DateOnly)})
	b.issue(now.AddDate(0, 0, -5).Format(time.DateOnly), 300, map[string]any{"customer_id": customer, "due_at": now.AddDate(0, 0, 25).Format(time.DateOnly)})
	return customer
}

func (b *financeBooks) collectionSetting(key, value string) {
	b.t.Helper()
	b.exec(b.ctx, `INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value, data_type)
		VALUES (gen_random_uuid()::text, $1, $2, 'collections', $3, $4::jsonb, 'string')`, b.tenantID, b.companyID, key, value)
}

// A person reads the reminder, sends it once, and the worklist says so. A mail
// server that refuses it leaves a line that says that, and the next try goes.
func TestCollectionNoticeIsSentOnceAndKept(t *testing.T) {
	b, mailer, customer := newCollectionBooks(t, permissiveIntegrationAuthPort{})
	other := newFinanceBooks(t, permissiveIntegrationAuthPort{})

	draft := b.mustCall("previewCollectionNotice", map[string]any{"customer_id": customer})
	require.Equal(t, "second_notice", draft["stage"])
	require.Equal(t, "ap@bakery.example", draft["to"])
	require.Equal(t, true, draft["email_ready"])
	require.Contains(t, draft["message"], "1,140.00")
	totals := draft["totals"].([]any)
	require.Len(t, totals, 1)
	require.Len(t, totals[0].(map[string]any)["invoices"], 1, "an invoice not yet due is not asked for")
	require.Zero(t, mailer.count(), "reading it sends nothing")

	send := func(change map[string]any) (map[string]any, error) {
		payload := map[string]any{"customer_id": customer, "stage": "second_notice"}
		for k, v := range change {
			payload[k] = v
		}
		return b.call(b.ctx, "sendCollectionNotice", payload)
	}
	notice, err := send(map[string]any{"subject": "Your late invoice", "message": "Hello,\n\nplease pay."})
	b.must("send", err)
	require.Equal(t, "sent", notice["status"])
	require.Equal(t, 1, mailer.count())
	require.Equal(t, "ap@bakery.example", mailer.sent[0].to)
	require.Equal(t, "Your late invoice", mailer.sent[0].subject)
	require.Contains(t, mailer.sent[0].html, "please pay.")
	require.Contains(t, mailer.sent[0].html, "1,140.00")
	if _, err := send(nil); !apperr.IsConflict(err) {
		t.Fatalf("the same notice again today = %v, want refused", err)
	}
	require.Equal(t, 1, mailer.count())

	mailer.switchOff(true)
	if _, err := send(map[string]any{"stage": "reminder"}); err == nil {
		t.Fatal("a refused email was reported as sent")
	}
	mailer.switchOff(false)
	notice, err = send(map[string]any{"stage": "reminder"})
	b.must("send after a failure", err)
	require.EqualValues(t, 2, notice["attempts"])
	require.Equal(t, 2, mailer.count())

	var wins, refused int
	var mu sync.Mutex
	var group sync.WaitGroup
	for range 4 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := send(map[string]any{"stage": "final_notice"})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				wins++
			case apperr.IsConflict(err):
				refused++
			}
		}()
	}
	group.Wait()
	require.Equal(t, []int{1, 3}, []int{wins, refused}, "four people send the final notice at once")
	require.Equal(t, 3, mailer.count())

	history := b.mustCall("logCollectionContact", map[string]any{
		"customer_id": customer, "channel": "call", "outcome": "promised", "note": "Pays on Sunday",
		"promised_date": time.Now().UTC().AddDate(0, 0, 5).Format(time.DateOnly),
	})
	require.Len(t, history["notices"], 3)
	require.Len(t, history["contacts"], 1)
	require.Equal(t, 1, b.count(`SELECT count(*) FROM customer_interactions WHERE tenant_id = $1 AND entity_id = $2 AND outcome LIKE 'Promised to pay by %'`, b.tenantID, customer))
	account := b.mustCall("getCollectionsWorklist", nil)["accounts"].([]any)[0].(map[string]any)
	require.NotNil(t, account["last_notice"])
	require.Equal(t, "promised", account["last_contact"].(map[string]any)["outcome"])

	for name, payload := range map[string]map[string]any{
		"an unknown stage":   {"customer_id": customer, "stage": "lawsuit"},
		"two addresses":      {"customer_id": customer, "stage": "reminder", "to": "a@b.example, c@d.example"},
		"no customer":        {},
		"nothing past due":   {"customer_id": b.create("Customer", map[string]any{"full_name": "Pays on time", "email": "x@y.example"})},
		"a customer unknown": {"customer_id": "nobody"},
	} {
		if _, err := b.call(b.ctx, "sendCollectionNotice", payload); !apperr.IsClientStatus(err) {
			t.Errorf("%s = %v, want refused", name, err)
		}
	}
	if _, err := b.call(b.ctx, "logCollectionContact", map[string]any{"customer_id": customer, "outcome": "promised", "promised_date": "2020-01-01"}); !apperr.IsClientStatus(err) {
		t.Errorf("a promise for the past = %v, want refused", err)
	}
	if _, err := other.call(other.ctx, "previewCollectionNotice", map[string]any{"customer_id": customer}); !apperr.IsNotFound(err) {
		t.Errorf("another company reads the customer = %v, want not found", err)
	}
	require.Empty(t, other.mustCall("getCollectionHistory", map[string]any{"customer_id": customer})["notices"])
	b.onlyTenantRows("collection_notices", other.tenantID)
	require.Equal(t, 3, mailer.count())
}

// A reminder that reached one of two addresses is kept as sent to that one.
func TestCollectionNoticeNamesWhoItDidNotReach(t *testing.T) {
	b, mailer, customer := newCollectionBooks(t, permissiveIntegrationAuthPort{})
	mailer.gone = "old@bakery.example"
	notice := b.mustCall("sendCollectionNotice", map[string]any{"customer_id": customer, "stage": "final_notice", "to": "ap@bakery.example; old@bakery.example"})
	require.Equal(t, "ap@bakery.example", notice["to_email"])
	require.Equal(t, "old@bakery.example", notice["not_delivered"])
	kept := b.mustCall("getCollectionHistory", map[string]any{"customer_id": customer})["notices"].([]any)
	require.Equal(t, "ap@bakery.example", kept[0].(map[string]any)["to_email"])
}

// Days on which the workspace had sent all the mail it may cost a reminder none
// of its tries.
func TestAutomaticReminderWaitsForTheDailyLimit(t *testing.T) {
	b, mailer, _ := newCollectionBooks(t, permissiveIntegrationAuthPort{})
	b.collectionSetting("automatic_reminders", "true")
	// From tomorrow: the kept reminder has the database's time, and one tried in
	// the afternoon is not due again at 10:00 the next day.
	today := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1).Add(10 * time.Hour)
	mailer.limit = &platformemail.Refusal{Reason: "Your workspace reached the 5 emails it may send in a day.", Again: today.AddDate(0, 0, 1)}
	for day := range 5 {
		if _, err := b.fin.SendDueReminders(context.Background(), b.tenantID, b.companyID, today.AddDate(0, 0, day)); err == nil {
			t.Fatal("a mail that did not leave was reported as sent")
		}
	}
	mailer.limit = nil
	sent, err := b.fin.SendDueReminders(context.Background(), b.tenantID, b.companyID, today.AddDate(0, 0, 5))
	b.must("the next day", err)
	require.Equal(t, 1, sent)
	require.True(t, strings.HasPrefix(mailer.sent[0].subject, "Payment reminder from "), mailer.sent[0].subject)
}

// Automatic reminders are off until the company asks for them. Then each stage
// goes once for an invoice, in order, and a promise or a dispute holds them.
func TestAutomaticRemindersFollowTheCompanysRules(t *testing.T) {
	b, mailer, customer := newCollectionBooks(t, permissiveIntegrationAuthPort{})
	silent := b.latePayer("No Address", "")
	today := time.Now().UTC().Truncate(24 * time.Hour).Add(10 * time.Hour)
	run := func(step string, day, want int) {
		t.Helper()
		before := mailer.count()
		sent, err := b.fin.SendDueReminders(context.Background(), b.tenantID, b.companyID, today.AddDate(0, 0, day))
		b.must(step, err)
		require.Equal(t, want, sent, step)
		require.Equal(t, before+want, mailer.count(), step)
	}
	say := func(outcome, promised string) {
		t.Helper()
		b.mustCall("logCollectionContact", map[string]any{"customer_id": customer, "outcome": outcome, "promised_date": promised})
	}

	run("before it is switched on", 0, 0)
	b.collectionSetting("automatic_reminders", "true")
	b.collectionSetting("reminder_message", `"Dear {customer}, you owe {amount}."`)
	run("the first reminder", 0, 1)
	require.Contains(t, mailer.sent[0].html, "Dear Cairo Bakery, you owe")
	require.True(t, strings.HasPrefix(mailer.sent[0].subject, "Payment reminder from "), mailer.sent[0].subject)
	run("the same day", 0, 0)
	run("too soon for the second", 13, 0)

	say("disputed", "")
	run("a dispute", 14, 0)
	say("promised", time.Now().UTC().AddDate(0, 0, 14).Format(time.DateOnly))
	run("a promise for today", 14, 0)

	mailer.switchOff(true)
	if _, err := b.fin.SendDueReminders(context.Background(), b.tenantID, b.companyID, today.AddDate(0, 0, 15)); err == nil {
		t.Fatal("a refused email was reported as sent")
	}
	mailer.switchOff(false)
	require.Equal(t, 1, b.count(`SELECT count(*) FROM collection_notices WHERE tenant_id = $1 AND status = 'failed' AND stage = 'second_notice' AND automatic`, b.tenantID))
	run("the promise was not kept", 15, 1)
	require.Equal(t, 2, b.count(`SELECT attempts FROM collection_notices WHERE tenant_id = $1 AND stage = 'second_notice'`, b.tenantID))
	run("the final notice", 60, 1)
	run("nothing after it", 200, 0)
	require.Zero(t, b.count(`SELECT count(*) FROM collection_notices WHERE tenant_id = $1 AND customer_id = $2`, b.tenantID, silent))
	require.Equal(t, 3, b.count(`SELECT count(*) FROM audit_logs WHERE tenant_id = $1 AND action = 'collection_notice_sent'`, b.tenantID))
}

// The company's rule on sending a reminder counts for the ones that go by
// themselves: what it refuses does not go, and the next customer gets theirs.
// While the rule cannot answer nobody gets one, and the run says so.
func TestAutomaticRemindersAskTheRuleOnSendingOne(t *testing.T) {
	b, mailer, spared := newCollectionBooks(t, permissiveIntegrationAuthPort{})
	b.latePayer("Alex Cafe", "alex@cafe.example")
	b.collectionSetting("automatic_reminders", "true")
	var says func(customer any) error
	b.registry.SetCallGuard(func(_ context.Context, call functions.Call) (json.RawMessage, error) {
		payload, err := callscope.Decode(call.Payload)
		b.must("read what the rule is asked", err)
		require.Equal(t, []any{"sendCollectionNotice", "reminder"}, []any{call.Name, payload["stage"]})
		return call.Payload, says(payload["customer_id"])
	})
	// The kept reminder has the database's time, so each run is a day later.
	run := func(day int) (int, error) {
		return b.fin.SendDueReminders(context.Background(), b.tenantID, b.companyID, time.Now().UTC().AddDate(0, 0, day))
	}
	kept := `SELECT count(*) FROM collection_notices WHERE tenant_id = $1`

	says = func(any) error { return apperr.ServiceUnavailable("the rule could not check this") }
	if sent, err := run(0); err == nil || sent != 0 || mailer.count() != 0 || b.count(kept, b.tenantID) != 0 {
		t.Fatalf("a rule that cannot answer: %d sent, %v", sent, err)
	}
	says = func(customer any) error {
		if customer != spared {
			return nil
		}
		return apperr.Domain(apperr.CodeValidation, "not this one", http.StatusUnprocessableEntity).
			WithDetails(map[string]any{rulehooks.RefusedBy: "action.sendCollectionNotice"})
	}
	sent, err := run(0)
	b.must("the rule spares one customer", err)
	require.Equal(t, []int{1, 1, 1}, []int{sent, mailer.count(), b.count(kept, b.tenantID)})
	require.Equal(t, "alex@cafe.example", mailer.sent[0].to)
	says = func(any) error { return nil }
	sent, err = run(1)
	b.must("without the rule", err)
	require.Equal(t, 1, sent)
	require.Equal(t, "ap@bakery.example", mailer.sent[1].to)
}

// A reminder that was cut off on its way, or that never got through, does not
// end the reminders for its invoice: the next stage goes when it is due.
func TestAutomaticRemindersGoOnAfterOneIsLost(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour).Add(10 * time.Hour)
	for name, lose := range map[string]func(b *financeBooks, mailer *noticeMailer){
		"the server stopped": func(b *financeBooks, _ *noticeMailer) {
			_, err := b.fin.SendDueReminders(context.Background(), b.tenantID, b.companyID, today)
			b.must("the first reminder", err)
			b.exec(b.ctx, `UPDATE collection_notices SET status = 'sending', sent_at = NULL, updated_at = now() - interval '1 hour' WHERE tenant_id = $1`, b.tenantID)
		},
		"every try failed": func(b *financeBooks, mailer *noticeMailer) {
			mailer.switchOff(true)
			for day := range 5 {
				_, _ = b.fin.SendDueReminders(context.Background(), b.tenantID, b.companyID, today.AddDate(0, 0, day))
			}
			mailer.switchOff(false)
			require.Equal(b.t, 3, b.count(`SELECT max(attempts) FROM collection_notices WHERE tenant_id = $1 AND status = 'failed'`, b.tenantID))
		},
	} {
		t.Run(name, func(t *testing.T) {
			b, mailer, _ := newCollectionBooks(t, permissiveIntegrationAuthPort{})
			b.collectionSetting("automatic_reminders", "true")
			lose(b, mailer)
			for _, step := range []struct{ day, want int }{{5, 0}, {16, 1}, {17, 0}, {60, 1}, {200, 0}} {
				sent, err := b.fin.SendDueReminders(context.Background(), b.tenantID, b.companyID, today.AddDate(0, 0, step.day))
				b.must(name, err)
				require.Equal(t, step.want, sent, "day %d", step.day)
			}
			require.Equal(t, 1, b.count(`SELECT count(*) FROM collection_notices WHERE tenant_id = $1 AND stage = 'second_notice' AND status = 'sent'`, b.tenantID))
		})
	}
}

// The job reaches a company only in its own working day.
func TestReminderJobKeepsToWorkingHours(t *testing.T) {
	b, mailer, _ := newCollectionBooks(t, permissiveIntegrationAuthPort{})
	b.collectionSetting("automatic_reminders", "true")
	b.exec(b.ctx, `UPDATE companies SET timezone = 'Asia/Tokyo' WHERE id = $1`, b.companyID)
	day := time.Now().UTC().Truncate(24 * time.Hour)
	job := financeservice.NewCollectionRemindersJob(b.db, b.fin, func(_ context.Context, tenantID, _ string) bool { return tenantID == b.tenantID })
	b.must("at 19:00 in Tokyo", job.RunAt(context.Background(), day.Add(10*time.Hour)))
	require.Zero(t, mailer.count())
	b.must("at 11:00 in Tokyo", job.RunAt(context.Background(), day.Add(2*time.Hour)))
	require.Equal(t, 1, mailer.count())
	b.must("at noon in Tokyo", job.RunAt(context.Background(), day.Add(3*time.Hour)))
	require.Equal(t, 1, mailer.count())
}

// A role held to one branch does not write to customers for the company.
func TestCollectionNoticesNeedTheWholeCompany(t *testing.T) {
	b, mailer, customer := newCollectionBooks(t, permissiveIntegrationAuthPort{})
	b.registry.SetCallGuard(callscope.Guard(repository.NewPostgresEntityRepository(b.db)))
	warehouse := b.warehouse("MAIN")
	scope := tenant.Scope{TenantID: b.tenantID, CompanyID: b.companyID, UserID: "it-manager", Role: "manager"}
	scope.Held = tenant.Held([]string{warehouse}, nil)
	limited := tenant.WithScope(b.ctx, scope)
	for name, payload := range map[string]map[string]any{
		"previewCollectionNotice": {"customer_id": customer},
		"sendCollectionNotice":    {"customer_id": customer},
		"logCollectionContact":    {"customer_id": customer, "outcome": "other"},
		"getCollectionHistory":    {"customer_id": customer},
	} {
		if _, err := b.call(limited, name, payload); !apperr.IsForbidden(err) {
			t.Errorf("%s = %v, want refused", name, err)
		}
	}
	require.Zero(t, mailer.count())
	require.Zero(t, b.count(`SELECT count(*) FROM customer_interactions WHERE tenant_id = $1`, b.tenantID))
}
