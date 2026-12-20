package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"sort"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type reminderStore struct {
	settings []map[string]any
	requests []map[string]any
	updates  map[string]map[string]any
	// moved holds requests whose version changed after the scan read them.
	moved map[string]bool
}

func (s *reminderStore) List(_ context.Context, entity string, filters map[string]any, _, offset int32) ([]map[string]any, int64, error) {
	if entity == "SystemSetting" {
		return s.settings, int64(len(s.settings)), nil
	}
	var out []map[string]any
	for _, r := range s.requests {
		if r["status"] == filters["status"] {
			out = append(out, r)
		}
	}
	if offset > 0 {
		return nil, int64(len(out)), nil
	}
	return out, int64(len(out)), nil
}

func (s *reminderStore) Update(_ context.Context, _ string, id string, payload map[string]any) (map[string]any, error) {
	if s.moved[id] && payload["version"] != nil {
		return nil, apperr.Conflict("this record was changed by someone else")
	}
	if s.updates == nil {
		s.updates = map[string]map[string]any{}
	}
	s.updates[id] = payload
	return map[string]any{"id": id, "status": "pending"}, nil
}

func setting(key, value string) map[string]any {
	return map[string]any{"company_id": "c1", "setting_key": key, "setting_value": json.RawMessage(value)}
}

func captureApprovalEvents(t *testing.T) (*[]string, *[]string) {
	t.Helper()
	var published, expired []string
	approvalchain.SetPublisher(func(_ context.Context, eventType events.Type, id string, _ map[string]any) error {
		published = append(published, string(eventType)+":"+id)
		return nil
	})
	approvalchain.SetExpirer(func(_ context.Context, id, reason string) error {
		expired = append(expired, id+":"+reason)
		return nil
	})
	t.Cleanup(func() {
		approvalchain.SetPublisher(nil)
		approvalchain.SetExpirer(nil)
	})
	return &published, &expired
}

func TestScanApprovalReminders(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	requests := func() []map[string]any {
		return []map[string]any{
			// Submitted 9 days ago: past a 7-day limit.
			{"id": "old", "status": "pending", "created_at": now.Add(-9 * 24 * time.Hour)},
			// Waiting 25 hours, never reminded: due a 24-hour reminder.
			{"id": "due", "status": "pending", "created_at": now.Add(-25 * time.Hour), "raw_payload": map[string]any{"reference": "PO-7"}},
			// Reminded 2 hours ago: not due again yet.
			{"id": "recent", "status": "pending", "created_at": now.Add(-50 * time.Hour),
				"raw_payload": map[string]any{approvalchain.ReminderAtKey: now.Add(-2 * time.Hour).Format(time.RFC3339)}},
			// Waiting 3 hours: not due.
			{"id": "new", "status": "pending", "created_at": now.Add(-3 * time.Hour)},
			// A till request the cashier sent 9 days ago: the till dropped it
			// after ten minutes; it is neither reminded nor rejected here.
			{"id": "till", "status": "pending", "entity_type": approvalchain.POSApprovalEntity, "created_at": now.Add(-9 * 24 * time.Hour)},
		}
	}

	t.Run("off by default: nothing is reminded or rejected", func(t *testing.T) {
		published, expired := captureApprovalEvents(t)
		store := &reminderStore{requests: requests()}
		if failed := scanApprovalReminders(ctx, store, nil, now); failed {
			t.Fatal("scan failed")
		}
		if len(*published) != 0 || len(*expired) != 0 || len(store.updates) != 0 {
			t.Fatalf("published=%v expired=%v updates=%v", *published, *expired, store.updates)
		}
	})

	t.Run("reminders and expiry follow the company's settings", func(t *testing.T) {
		published, expired := captureApprovalEvents(t)
		store := &reminderStore{
			settings: []map[string]any{setting("approval_reminder_hours", `24`), setting("approval_expiry_days", `"7"`)},
			requests: requests(),
		}
		if failed := scanApprovalReminders(ctx, store, nil, now); failed {
			t.Fatal("scan failed")
		}
		if len(*expired) != 1 || (*expired)[0] != "old:No decision within 7 days, so the request was rejected automatically." {
			t.Fatalf("expired = %v", *expired)
		}
		sort.Strings(*published)
		if len(*published) != 1 || (*published)[0] != "approval.reminded:due" {
			t.Fatalf("published = %v, want one reminder for the due request", *published)
		}
		raw, _ := store.updates["due"]["raw_payload"].(map[string]any)
		if raw["reference"] != "PO-7" || raw[approvalchain.ReminderAtKey] != now.Format(time.RFC3339) {
			t.Fatalf("reminder patch = %v, want the payload kept and the reminder time set", store.updates["due"])
		}
		if _, touched := store.updates["recent"]; touched {
			t.Fatal("a request reminded 2 hours ago was reminded again")
		}
		if _, touched := store.updates["till"]; touched {
			t.Fatal("a stale POS till request was reminded")
		}
	})
}

// A request decided after the scan read it keeps its decision: the reminder
// is written against the version read, and a newer version skips it.
func TestScanApprovalReminders_SkipsARequestDecidedMeanwhile(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	published, _ := captureApprovalEvents(t)
	store := &reminderStore{
		settings: []map[string]any{setting("approval_reminder_hours", `24`)},
		requests: []map[string]any{{"id": "due", "status": "pending", "version": 3, "created_at": now.Add(-25 * time.Hour)}},
		moved:    map[string]bool{"due": true},
	}
	if failed := scanApprovalReminders(ctx, store, nil, now); failed {
		t.Fatal("a request decided meanwhile counted as a failure")
	}
	if len(*published) != 0 || len(store.updates) != 0 {
		t.Fatalf("published=%v updates=%v, want the request left alone", *published, store.updates)
	}
}

// rollbackTx undoes the store's writes when the body fails, as a transaction does.
type rollbackTx struct {
	db.TxManager
	store *reminderStore
}

func (r rollbackTx) WithTx(ctx context.Context, fn db.TxFunc) error {
	before := maps.Clone(r.store.updates)
	err := fn(ctx, nil)
	if err != nil {
		r.store.updates = before
	}
	return err
}

// A reminder whose event is lost is not recorded as sent: the next scan sends it.
func TestScanApprovalReminders_LostEventIsSentByTheNextScan(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	store := &reminderStore{
		settings: []map[string]any{setting("approval_reminder_hours", `24`)},
		requests: []map[string]any{{"id": "due", "status": "pending", "created_at": now.Add(-25 * time.Hour)}},
	}
	approvalchain.SetPublisher(func(context.Context, events.Type, string, map[string]any) error {
		return errors.New("outbox down")
	})
	t.Cleanup(func() { approvalchain.SetPublisher(nil) })
	if failed := scanApprovalReminders(ctx, store, rollbackTx{store: store}, now); !failed {
		t.Fatal("a lost event must fail the scan")
	}
	if len(store.updates) != 0 {
		t.Fatalf("updates = %v, want the reminder left unrecorded", store.updates)
	}
	published, _ := captureApprovalEvents(t)
	if failed := scanApprovalReminders(ctx, store, rollbackTx{store: store}, now); failed || len(*published) != 1 || len(store.updates) != 1 {
		t.Fatalf("failed=%v published=%v updates=%v, want the reminder sent and recorded", failed, *published, store.updates)
	}
}
