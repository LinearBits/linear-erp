package approval

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// fakeNonceTable stands in for approval_token_nonces: an insert is visible to
// other transactions (as a unique-key conflict) as soon as it is made, and
// disappears again if its transaction rolls back.
type fakeNonceTable struct {
	mu    sync.Mutex
	owner map[string]*fakeNonceTx
	fail  error
}

type fakeNonceTx struct {
	pgx.Tx
	table *fakeNonceTable
	mine  []string
}

func (f *fakeNonceTable) begin() *fakeNonceTx { return &fakeNonceTx{table: f} }

func (tx *fakeNonceTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	f := tx.table
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return pgconn.CommandTag{}, f.fail
	}
	nonce := args[0].(string)
	if _, taken := f.owner[nonce]; taken {
		return pgconn.NewCommandTag("INSERT 0 0"), nil
	}
	f.owner[nonce] = tx
	tx.mine = append(tx.mine, nonce)
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (tx *fakeNonceTx) Commit(context.Context) error { return nil }

func (tx *fakeNonceTx) Rollback(context.Context) error {
	tx.table.mu.Lock()
	defer tx.table.mu.Unlock()
	for _, n := range tx.mine {
		delete(tx.table.owner, n)
	}
	tx.mine = nil
	return nil
}

func setupTxConsume(t *testing.T) (*fakeNonceTable, string) {
	t.Helper()
	SetSigningSecret("test-secret")
	SetNonceStore(nil)
	t.Cleanup(func() { SetSigningSecret(""); SetNonceStore(nil) })
	tok, err := Issue("mgr-1", "t1", "c1", voidSale, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return &fakeNonceTable{owner: map[string]*fakeNonceTx{}}, tok
}

func TestConsumeInTxRolledBackLeavesTokenUsable(t *testing.T) {
	table, tok := setupTxConsume(t)

	tx := table.begin()
	if _, err := Consume(db.ContextWithTx(context.Background(), tx), tok, "t1", "c1", voidSale, time.Now()); err != nil {
		t.Fatalf("consume in tx: %v", err)
	}
	_ = tx.Rollback(context.Background())

	retry := table.begin()
	if _, err := Consume(db.ContextWithTx(context.Background(), retry), tok, "t1", "c1", voidSale, time.Now()); err != nil {
		t.Fatalf("consume after rollback = %v, want the approval still usable", err)
	}
	_ = retry.Commit(context.Background())

	again := table.begin()
	if _, err := Consume(db.ContextWithTx(context.Background(), again), tok, "t1", "c1", voidSale, time.Now()); !errors.Is(err, ErrUsed) {
		t.Fatalf("consume after commit = %v, want ErrUsed", err)
	}
}

func TestConsumeInTxDoesNotMarkSharedStore(t *testing.T) {
	table, tok := setupTxConsume(t)
	tx := table.begin()
	if _, err := Consume(db.ContextWithTx(context.Background(), tx), tok, "t1", "c1", voidSale, time.Now()); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(context.Background())
	// The no-transaction path (shared store) must still accept it.
	if _, err := Consume(context.Background(), tok, "t1", "c1", voidSale, time.Now()); err != nil {
		t.Fatalf("store consume after rolled-back tx claim = %v", err)
	}
}

func TestConsumeInTxRefusesTokenSpentInSharedStore(t *testing.T) {
	table, tok := setupTxConsume(t)
	if _, err := Consume(context.Background(), tok, "t1", "c1", voidSale, time.Now()); err != nil {
		t.Fatal(err)
	}
	tx := table.begin()
	if _, err := Consume(db.ContextWithTx(context.Background(), tx), tok, "t1", "c1", voidSale, time.Now()); !errors.Is(err, ErrUsed) {
		t.Fatalf("tx consume of a store-spent token = %v, want ErrUsed", err)
	}
	if len(tx.mine) != 0 {
		t.Fatal("pre-check refusal still wrote a claim")
	}
}

func TestConsumeInTxConcurrentOnlyOneWins(t *testing.T) {
	table, tok := setupTxConsume(t)
	const n = 16
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins, used := 0, 0
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx := table.begin()
			_, err := Consume(db.ContextWithTx(context.Background(), tx), tok, "t1", "c1", voidSale, time.Now())
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				wins++
			case errors.Is(err, ErrUsed):
				used++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if wins != 1 || used != n-1 {
		t.Fatalf("wins=%d used=%d, want exactly one winner", wins, used)
	}
}

func TestConsumeInTxClaimErrorIsNotARefusal(t *testing.T) {
	table, tok := setupTxConsume(t)
	dbErr := &pgconn.PgError{Code: "40001"}
	table.fail = dbErr
	tx := table.begin()
	_, err := Consume(db.ContextWithTx(context.Background(), tx), tok, "t1", "c1", voidSale, time.Now())
	if !errors.Is(err, ErrNonceClaim) || !errors.Is(err, dbErr) {
		t.Fatalf("claim failure = %v, want ErrNonceClaim wrapping the database error", err)
	}
	table.fail = nil
	if _, err := Consume(db.ContextWithTx(context.Background(), table.begin()), tok, "t1", "c1", voidSale, time.Now()); err != nil {
		t.Fatalf("consume after a failed claim = %v", err)
	}
}
