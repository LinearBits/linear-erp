package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// journalSpans records the journal_date ranges the ledger review reads.
type journalSpans struct {
	testutil.StubEntityRepository
	mu    sync.Mutex
	spans []map[string]any
}

func (r *journalSpans) List(_ context.Context, entity string, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	if entity == "JournalEntry" {
		r.mu.Lock()
		r.spans = append(r.spans, filters["journal_date"].(map[string]any))
		r.mu.Unlock()
	}
	return nil, 0, nil
}

// A 90-day review is 90 days with today the last: it read 91, from the day
// 90 days ago.
func TestGetLedgerAnomalies_WindowIsTheDaysAskedFor(t *testing.T) {
	repo := &journalSpans{}
	svc := &DefaultReportService{repo: crud.NewCRUDPort(repo)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	out, err := svc.GetLedgerAnomalies(ctx, LedgerReviewRequest{Days: 90})
	if err != nil {
		t.Fatal(err)
	}
	today := calendarDay(time.Now(), time.UTC)
	from := today.AddDate(0, 0, -89).Format(time.DateOnly)
	if out.From != from || out.AsOf != today.Format(time.DateOnly) || out.Days != 90 {
		t.Fatalf("review %s to %s (%d days), want %s to %s", out.From, out.AsOf, out.Days, from, today.Format(time.DateOnly))
	}
	if len(repo.spans) != 2 || repo.spans[0]["$gte"] != from || repo.spans[1]["$lt"] != from {
		t.Fatalf("journal reads = %v, want the window from %s and its history before it", repo.spans, from)
	}
}

// A 180-day scorecard is 180 days with today the last, as the review is.
func TestGetVendorScorecards_WindowIsTheDaysAskedFor(t *testing.T) {
	svc := &DefaultReportService{repo: crud.NewCRUDPort(&journalSpans{})}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	out, err := svc.GetVendorScorecards(ctx, VendorScorecardRequest{Days: 180})
	if err != nil {
		t.Fatal(err)
	}
	today := calendarDay(time.Now(), time.UTC)
	if want := today.AddDate(0, 0, -179).Format(time.DateOnly); out.From != want || out.AsOf != today.Format(time.DateOnly) {
		t.Fatalf("scorecards %s to %s, want %s to %s", out.From, out.AsOf, want, today.Format(time.DateOnly))
	}
}
