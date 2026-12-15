//go:build integration

package demorequests_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/demorequests"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The public form saves through the app's restricted role with no tenant
// scope; operators list it and mark it handled (and open again).
func TestDemoRequestStore(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	store := demorequests.NewStore(testutil.OpenIntegrationRLSPool(t, ctx))
	email := "lead-" + uuid.NewString()[:8] + "@shop.test"
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM platform_demo_requests WHERE email = $1`, email)
	})

	if err := store.Save(ctx, demorequests.Request{Name: "Mona", Email: email, Company: "Mona Store", Message: "Two branches"}); err != nil {
		t.Fatalf("save: %v", err)
	}
	list, err := store.List(ctx, 500)
	if err != nil {
		t.Fatal(err)
	}
	var saved *demorequests.Request
	for i := range list {
		if list[i].Email == email {
			saved = &list[i]
		}
	}
	if saved == nil || saved.Source != "public_site" || saved.HandledAt != nil {
		t.Fatalf("saved request = %+v", saved)
	}

	// The same request again within a day is kept once; a new message is kept.
	if err := store.Save(ctx, demorequests.Request{Name: "Mona", Email: email, Company: "Mona Store", Message: "Two branches"}); err != nil {
		t.Fatalf("repeat save: %v", err)
	}
	if err := store.Save(ctx, demorequests.Request{Name: "Mona", Email: email, Company: "Mona Store", Message: "Three branches now"}); err != nil {
		t.Fatalf("second message: %v", err)
	}
	var kept int
	if err := admin.QueryRow(ctx, `SELECT COUNT(*) FROM platform_demo_requests WHERE email = $1`, email).Scan(&kept); err != nil || kept != 2 {
		t.Fatalf("kept %d rows (err=%v), want 2", kept, err)
	}

	handled, err := store.SetHandled(ctx, saved.ID, "op-1", true)
	if err != nil || handled.HandledAt == nil || handled.HandledBy == nil || *handled.HandledBy != "op-1" {
		t.Fatalf("handled = %+v err=%v", handled, err)
	}
	reopened, err := store.SetHandled(ctx, saved.ID, "op-1", false)
	if err != nil || reopened.HandledAt != nil || reopened.HandledBy != nil {
		t.Fatalf("reopened = %+v err=%v", reopened, err)
	}
	if _, err := store.SetHandled(ctx, uuid.NewString(), "op-1", true); !apperr.IsNotFound(err) {
		t.Fatalf("unknown id: %v", err)
	}
	if _, err := store.SetHandled(ctx, "not-a-uuid", "op-1", true); !apperr.IsNotFound(err) {
		t.Fatalf("malformed id: %v", err)
	}

	if err := store.Delete(ctx, saved.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := store.Delete(ctx, saved.ID); !apperr.IsNotFound(err) {
		t.Fatalf("delete again: %v", err)
	}
	if err := store.Delete(ctx, "not-a-uuid"); !apperr.IsNotFound(err) {
		t.Fatalf("delete malformed id: %v", err)
	}
}
