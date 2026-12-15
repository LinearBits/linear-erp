package service

import (
	"context"
	"testing"
)

func TestGenericEndOfDaySnapshotWritesAreGuarded(t *testing.T) {
	if err := rejectEndOfDaySnapshotCreate(context.Background(), map[string]any{"status": "completed", "total_sales": 10}); err == nil {
		t.Fatal("create must be refused")
	}
	if err := rejectEndOfDaySnapshotUpdate(context.Background(), "snap-1", map[string]any{"total_sales": 1}); err == nil {
		t.Fatal("update must be refused")
	}
	if err := rejectEndOfDaySnapshotDelete(context.Background(), "snap-1"); err == nil {
		t.Fatal("delete must be refused")
	}

	f := newCloseFixture(t, map[string]any{"status": "closed"})
	f.repo.Seed("endofdaysnapshot", map[string]any{
		"id": "snap-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1",
		"status": "completed", "total_sales": 80.0,
	})
	if _, err := f.svc.EndOfDaySnapshots().Create(f.ctx, map[string]any{
		"session_id": "sess-1", "status": "completed", "total_sales": 1,
	}); err == nil {
		t.Fatal("generic create of a snapshot must be refused")
	}
	if _, err := f.svc.EndOfDaySnapshots().Update(f.ctx, "snap-1", map[string]any{"total_sales": 1, "status": "pending"}); err == nil {
		t.Fatal("generic update of a snapshot must be refused")
	}
	if err := f.svc.EndOfDaySnapshots().Delete(f.ctx, "snap-1"); err == nil {
		t.Fatal("generic delete of a snapshot must be refused")
	}
	if _, err := f.svc.EndOfDaySnapshots().Archive(f.ctx, "snap-1"); err == nil {
		t.Fatal("generic archive of a snapshot must be refused")
	}
	row, _ := f.repo.Get(f.ctx, "endofdaysnapshot", "snap-1")
	if row["total_sales"] != 80.0 || row["status"] != "completed" {
		t.Fatalf("snapshot changed to %#v", row)
	}
}
