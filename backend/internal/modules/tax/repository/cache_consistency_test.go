package repository

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/tax/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type taxZoneRow struct{ id string }

func (r taxZoneRow) Scan(dest ...any) error {
	*dest[0].(*string) = r.id
	*dest[1].(*string) = "tenant-1"
	*dest[2].(*string) = "company-1"
	*dest[3].(*string) = "Standard"
	for _, field := range dest[4:8] {
		*field.(*string) = ""
	}
	*dest[8].(*bool) = true
	return nil
}

type taxZonePool struct {
	db.Pool
	id      string
	calls   int
	started chan struct{}
	resume  chan struct{}
}

func (p *taxZonePool) QueryRow(context.Context, string, ...any) pgx.Row {
	p.calls++
	id := p.id
	if p.started != nil && p.calls == 1 {
		close(p.started)
		<-p.resume
	}
	return taxZoneRow{id: id}
}

type taxFakeTx struct{ pgx.Tx }

func TestInvalidationDoesNotCacheAnOlderInFlightZoneRead(t *testing.T) {
	pool := &taxZonePool{id: "old", started: make(chan struct{}), resume: make(chan struct{})}
	repo := &postgresRepository{pool: pool}
	type result struct {
		zone *types.TaxZone
		err  error
	}
	first := make(chan result, 1)
	go func() {
		zone, err := repo.GetDefaultZone(context.Background(), "tenant-1", "company-1")
		first <- result{zone: zone, err: err}
	}()
	<-pool.started
	repo.InvalidateTaxCache("tenant-1")
	pool.id = "new"
	close(pool.resume)
	got := <-first
	if got.err != nil || got.zone == nil || got.zone.ID != "old" {
		t.Fatalf("in-flight zone = %+v, err = %v", got.zone, got.err)
	}
	if _, ok := repo.zoneCache.Load("tenant-1:company-1"); ok {
		t.Fatal("in-flight read repopulated the invalidated cache")
	}
	zone, err := repo.GetDefaultZone(context.Background(), "tenant-1", "company-1")
	if err != nil || zone == nil || zone.ID != "new" || pool.calls != 2 {
		t.Fatalf("next zone = %+v, calls = %d, err = %v", zone, pool.calls, err)
	}
}

func TestTransactionReadBypassesSharedTaxZoneCache(t *testing.T) {
	pool := &taxZonePool{id: "uncommitted"}
	repo := &postgresRepository{pool: pool}
	old := &types.TaxZone{}
	old.ID = "old"
	repo.zoneCache.Store("tenant-1:company-1", cachedZone{zone: old, expiresAt: time.Now().Add(time.Minute)})
	ctx := db.ContextWithTx(context.Background(), taxFakeTx{})
	zone, err := repo.GetDefaultZone(ctx, "tenant-1", "company-1")
	if err != nil || zone == nil || zone.ID != "uncommitted" || pool.calls != 1 {
		t.Fatalf("transaction zone = %+v, calls = %d, err = %v", zone, pool.calls, err)
	}
	stored, _ := repo.zoneCache.Load("tenant-1:company-1")
	if stored.(cachedZone).zone.ID != "old" {
		t.Fatalf("transaction read entered shared cache: %+v", stored)
	}
}

func TestInvalidationWithoutAWorkspaceDropsEveryTaxRule(t *testing.T) {
	repo := &postgresRepository{}
	repo.zoneCache.Store("tenant-1:company-1", cachedZone{expiresAt: time.Now().Add(time.Minute)})
	repo.rulesCache.Store("tenant-2:company-1:zone", cachedRules{expiresAt: time.Now().Add(time.Minute)})
	repo.InvalidateTaxCache("")
	_, zone := repo.zoneCache.Load("tenant-1:company-1")
	_, rules := repo.rulesCache.Load("tenant-2:company-1:zone")
	if zone || rules {
		t.Fatalf("still cached: zone %v, rules %v", zone, rules)
	}
}
