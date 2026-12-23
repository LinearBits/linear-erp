package service

import (
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/collections"
	"github.com/LinearBits/linear-erp/internal/platform/collectionsettings"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestDueStage(t *testing.T) {
	today := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	sent := func(stage, invoice string, daysAgo int) types.CollectionNotice {
		at := today.AddDate(0, 0, -daysAgo).Add(10 * time.Hour)
		return types.CollectionNotice{Stage: stage, OldestInvoiceID: invoice, SentAt: &at}
	}
	for name, tc := range map[string]struct {
		late int
		sent []types.CollectionNotice
		want string
	}{
		"not late enough":                   {late: 0},
		"the first day":                     {late: 1, want: collections.StageReminder},
		"already reminded":                  {late: 10, sent: []types.CollectionNotice{sent("reminder", "a", 9)}},
		"the second notice's day":           {late: 15, sent: []types.CollectionNotice{sent("reminder", "a", 14)}, want: collections.StageSecondNotice},
		"reminded late, so it waits":        {late: 15, sent: []types.CollectionNotice{sent("reminder", "a", 3)}},
		"switched on over an old debt":      {late: 200, want: collections.StageReminder},
		"an old debt goes one step a time":  {late: 200, sent: []types.CollectionNotice{sent("reminder", "a", 1)}},
		"the final notice":                  {late: 45, sent: []types.CollectionNotice{sent("reminder", "a", 44), sent("second_notice", "a", 30)}, want: collections.StageFinalNotice},
		"everything sent":                   {late: 90, sent: []types.CollectionNotice{sent("final_notice", "a", 45)}},
		"a final notice sent by hand early": {late: 20, sent: []types.CollectionNotice{sent("final_notice", "a", 15)}},
		"another invoice starts over":       {late: 20, sent: []types.CollectionNotice{sent("final_notice", "b", 15)}, want: collections.StageReminder},
		"written to yesterday about it":     {late: 20, sent: []types.CollectionNotice{sent("final_notice", "b", 1)}},
	} {
		if got := dueStage(collections.DefaultPolicy(), "a", tc.late, tc.sent, today, time.UTC); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestRemindersPaused(t *testing.T) {
	today := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		last *plugincaps.CollectionContact
		want bool
	}{
		"nothing said":          {},
		"a dispute":             {&plugincaps.CollectionContact{Outcome: "disputed"}, true},
		"a promise for today":   {&plugincaps.CollectionContact{Outcome: "promised", PromisedDate: "2026-12-22"}, true},
		"a promise not kept":    {&plugincaps.CollectionContact{Outcome: "promised", PromisedDate: "2026-12-21"}, false},
		"nobody answered":       {&plugincaps.CollectionContact{Outcome: "no_answer"}, false},
		"an unreadable promise": {&plugincaps.CollectionContact{Outcome: "promised"}, false},
	} {
		if got := remindersPaused(tc.last, today); got != tc.want {
			t.Errorf("%s: paused %v, want %v", name, got, tc.want)
		}
	}
}

func TestNoticeWordingAndEmail(t *testing.T) {
	draft := &types.CollectionNoticeDraft{
		CustomerName: "Tea & <Sons>", Stage: collections.StageSecondNotice, DaysOverdue: 20,
		Totals: []types.CollectionNoticeTotal{
			{Currency: "EGP", Decimals: 2, Overdue: 1250, Credits: 50, Invoices: []types.CollectionNoticeInvoice{{Number: "INV-7", Due: "2026-12-02", DaysOverdue: 20, Amount: 1250}}},
			{Currency: "KWD", Decimals: 3, Overdue: 5, Invoices: []types.CollectionNoticeInvoice{{Number: "INV-9", Due: "2026-12-12", DaysOverdue: 10, Amount: 5}}},
		},
	}
	company := &collectionCompany{name: "Cairo Foods", settings: collectionsettings.Defaults()}
	text := noticeWording(draft, company)
	if text.subject != "Second notice: payment due to Cairo Foods" || !strings.Contains(text.message, "EGP 1,250.00 and KWD 5.000") || !strings.Contains(text.message, "20 days late") || strings.Contains(text.message, "{") {
		t.Fatalf("standard wording: %q\n%s", text.subject, text.message)
	}
	company.settings.Messages[collections.StageSecondNotice] = "Dear {customer}: {amount}."
	draft.Message = noticeWording(draft, company).message
	if draft.Message != "Dear Tea & <Sons>: EGP 1,250.00 and KWD 5.000." {
		t.Fatalf("own wording: %q", draft.Message)
	}
	html, err := renderNoticeEmail(draft, company)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Dear Tea &amp; &lt;Sons&gt;", "INV-7", "2 Dec 2026", "Your payments and credits of EGP 50.00", "KWD 5.000"} {
		if !strings.Contains(html, want) {
			t.Errorf("the email lacks %q:\n%s", want, html)
		}
	}
}

func TestNoticeAddresses(t *testing.T) {
	for _, bad := range []string{"", "nobody", "a@b.example, nobody", "a@b.example\r\nBcc: x@y.example"} {
		if _, err := noticeAddresses(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	for given, want := range map[string]string{
		"Accounts <ap@bakery.example>":            "ap@bakery.example",
		"ap@bakery.example; owner@bakery.example": "ap@bakery.example, owner@bakery.example",
	} {
		if got, err := noticeAddresses(given); err != nil || got != want {
			t.Errorf("%q: %q, %v", given, got, err)
		}
	}
}

// Each currency is asked for on its own, credits come off the invoices of their
// currency only, and what is not due yet is left out.
func TestCollectionTotalsByCurrency(t *testing.T) {
	today := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	company := &collectionCompany{base: "EGP", loc: time.UTC, now: today, today: today, settings: collectionsettings.Defaults()}
	late, later := today.AddDate(0, 0, -20), today.AddDate(0, 0, 5)
	items := []types.OpenItemRow{
		{ID: "u1", Number: "INV-U", Currency: "USD", Date: late, DueDate: late, Amount: 5000, ForeignAmount: 100},
		{ID: "e1", Number: "INV-1", Currency: "EGP", Date: late, DueDate: late, Amount: 700, ForeignAmount: 700},
		{ID: "e2", Number: "INV-2", Date: late, DueDate: later, Amount: 900, ForeignAmount: 900},
		{ID: "c1", Number: "CN-1", Currency: "EGP", Date: late, DueDate: late, Amount: -200, ForeignAmount: -200},
		{ID: "r1", Number: "CN-2", Currency: "EUR", Date: late, DueDate: late, Amount: -50, ForeignAmount: -1},
	}
	totals := collectionTotals(items, company)
	if len(totals) != 2 || totals[0].Currency != "EGP" || totals[1].Currency != "USD" {
		t.Fatalf("totals = %+v", totals)
	}
	if egp := totals[0]; egp.Overdue != 500 || egp.Credits != 200 || len(egp.Invoices) != 1 || egp.Invoices[0].Amount != 500 {
		t.Errorf("EGP = %+v", egp)
	}
	if usd := totals[1]; usd.Overdue != 100 || usd.Credits != 0 {
		t.Errorf("USD = %+v", usd)
	}
}
