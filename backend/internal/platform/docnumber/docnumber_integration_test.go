package docnumber_test

import (
	"context"
	"errors"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// sequenceCompany creates a tenant and company the series can belong to and
// removes them (with the series) after the test.
func sequenceCompany(t *testing.T, ctx context.Context, pool *pgxpool.Pool) (string, string) {
	t.Helper()
	tenantID, companyID := uuid.NewString(), "docnumber-test-"+uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'docnumber test')`, tenantID); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'docnumber test', 'USD')`, companyID, tenantID); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM document_sequences WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = pool.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	return tenantID, companyID
}

func requireContiguous(t *testing.T, numbers []int64) {
	t.Helper()
	sort.Slice(numbers, func(i, j int) bool { return numbers[i] < numbers[j] })
	for i, n := range numbers {
		if n != int64(i+1) {
			t.Fatalf("committed numbers are not 1..%d without gaps or duplicates: %v", len(numbers), numbers)
		}
	}
}

// Concurrent documents each take Next in their own transaction; a fifth of
// them roll back. The committed numbers are exactly 1..N: no duplicate, and
// a rolled-back document gives its number back instead of leaving a gap.
func TestNext_ConcurrentTransactionsGetGapFreeUniqueNumbers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool := testutil.OpenReadCommittedIntegrationPool(t, ctx)
	tenantID, companyID := sequenceCompany(t, ctx, pool)

	const workers = 40
	var (
		mu        sync.Mutex
		committed []int64
		wg        sync.WaitGroup
		failures  = make(chan error, workers)
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tx, err := pool.Begin(ctx)
			if err != nil {
				failures <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			n, err := docnumber.Next(ctx, tx, tenantID, companyID, "invoice")
			if err != nil {
				failures <- err
				return
			}
			time.Sleep(time.Duration(i%3) * time.Millisecond)
			if i%5 == 0 {
				return // the document fails: its number goes back
			}
			if err := tx.Commit(ctx); err != nil {
				failures <- err
				return
			}
			mu.Lock()
			committed = append(committed, n)
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Fatalf("allocation failed: %v", err)
	}
	if len(committed) != workers-workers/5 {
		t.Fatalf("committed %d documents, want %d", len(committed), workers-workers/5)
	}
	requireContiguous(t, committed)

	var next int64
	if err := pool.QueryRow(ctx, `SELECT next_value FROM document_sequences WHERE tenant_id = $1 AND company_id = $2 AND series = 'invoice'`,
		tenantID, companyID).Scan(&next); err != nil {
		t.Fatal(err)
	}
	if next != int64(len(committed)+1) {
		t.Fatalf("series next_value = %d, want %d", next, len(committed)+1)
	}
}

// Concurrent documents built on Peek take their number with Claim at the end
// of the transaction; the loser of a race gets ErrNumberTaken and retries.
// The committed numbers are exactly 1..N.
func TestPeekClaim_ConcurrentTransactionsRetryToGapFreeUniqueNumbers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool := testutil.OpenReadCommittedIntegrationPool(t, ctx)
	tenantID, companyID := sequenceCompany(t, ctx, pool)

	const workers = 25
	var (
		mu        sync.Mutex
		committed []int64
		retries   int
		wg        sync.WaitGroup
		failures  = make(chan error, workers)
	)
	claimOnce := func() (int64, error) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return 0, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		n, err := docnumber.Peek(ctx, tx, tenantID, companyID, "sale_invoice")
		if err != nil {
			return 0, err
		}
		if err := docnumber.Claim(ctx, tx, tenantID, companyID, "sale_invoice", n); err != nil {
			return 0, err
		}
		return n, tx.Commit(ctx)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for attempt := 0; attempt < 200; attempt++ {
				n, err := claimOnce()
				if errors.Is(err, docnumber.ErrNumberTaken) {
					mu.Lock()
					retries++
					mu.Unlock()
					continue
				}
				if err != nil {
					failures <- err
					return
				}
				mu.Lock()
				committed = append(committed, n)
				mu.Unlock()
				return
			}
			failures <- errors.New("no number after 200 attempts")
		}()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Fatalf("claim failed: %v", err)
	}
	if len(committed) != workers {
		t.Fatalf("committed %d documents, want %d", len(committed), workers)
	}
	requireContiguous(t, committed)
	t.Logf("%d documents, %d lost races retried", workers, retries)
}

// NextFrom never hands out less than the floor the caller found free (a
// number typed by hand), keeps concurrent callers unique, and later calls
// with a lower floor carry on from the series.
func TestNextFrom_HonoursTheFloorAndStaysUnique(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool := testutil.OpenReadCommittedIntegrationPool(t, ctx)
	tenantID, companyID := sequenceCompany(t, ctx, pool)

	first, err := docnumber.NextFrom(ctx, pool, tenantID, companyID, "register", 4)
	if err != nil || first != 4 {
		t.Fatalf("first NextFrom = %d, %v; want 4", first, err)
	}

	const workers = 20
	var (
		mu        sync.Mutex
		committed []int64
		wg        sync.WaitGroup
		failures  = make(chan error, workers)
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := pool.Begin(ctx)
			if err != nil {
				failures <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			n, err := docnumber.NextFrom(ctx, tx, tenantID, companyID, "register", 2)
			if err != nil {
				failures <- err
				return
			}
			if err := tx.Commit(ctx); err != nil {
				failures <- err
				return
			}
			mu.Lock()
			committed = append(committed, n)
			mu.Unlock()
		}()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Fatalf("allocation failed: %v", err)
	}
	sort.Slice(committed, func(i, j int) bool { return committed[i] < committed[j] })
	for i, n := range committed {
		if n != int64(5+i) {
			t.Fatalf("numbers after the floor are not 5..%d without gaps or duplicates: %v", 4+workers, committed)
		}
	}
}

// Production pools run at repeatable read, where every waiter on the series row
// fails to serialize when its holder commits. The transaction manager runs them
// again, so a burst of documents still gets 1..N.
func TestNext_BurstAtRepeatableReadIsRetriedToGapFreeNumbers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := sequenceCompany(t, ctx, pool)

	const workers = 40
	numbers := make([]int64, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			errs[i] = postgres.WithTxRetry(ctx, pool, func(tx pgx.Tx) error {
				n, err := docnumber.Next(ctx, tx, tenantID, companyID, "invoice")
				numbers[i] = n
				time.Sleep(2 * time.Millisecond)
				return err
			})
		})
	}
	wg.Wait()
	failed := 0
	for _, err := range errs {
		if err != nil {
			failed++
		}
	}
	if failed > 0 {
		t.Fatalf("%d of %d documents failed: %v", failed, workers, errors.Join(errs...))
	}
	requireContiguous(t, numbers)
}
