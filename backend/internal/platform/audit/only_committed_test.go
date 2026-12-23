package audit

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestOnlyCommittedWaitsForTheCommit(t *testing.T) {
	sink := &captureSink{ok: true}
	writer := NewWriterWithSink(sink)
	base := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1"})
	write := func(ctx context.Context) bool {
		sink.item = WorkItem{}
		writer.Write(ctx, "Product", "p", "create", map[string]any{"name": "Phone"})
		return sink.item.TenantID != ""
	}

	inTx, hooks := db.ContextWithCommitHooks(base)
	if !write(inTx) {
		t.Fatal("an entry is normally written at once")
	}
	if write(OnlyCommitted(inTx)) {
		t.Fatal("the change is not committed yet")
	}
	hooks.Run()
	if sink.item.TenantID != "tenant-1" {
		t.Fatal("the commit writes the entry")
	}
	if !write(OnlyCommitted(base)) {
		t.Fatal("outside a transaction there is nothing to wait for")
	}
}
