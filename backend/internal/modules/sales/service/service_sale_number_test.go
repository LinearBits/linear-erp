package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// failingTxManager fails its first transactions with the given errors, then
// runs fn.
type failingTxManager struct {
	stubTxManager
	failures []error
	runs     int
}

func (m *failingTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	m.runs++
	if len(m.failures) > 0 {
		err := m.failures[0]
		m.failures = m.failures[1:]
		return err
	}
	return m.stubTxManager.WithTx(ctx, fn)
}

// Two tills that peek the same invoice number collide on the number's unique
// index before either claims it: the loser's checkout runs again, as it does
// when the claim itself finds the number taken.
func TestWithSaleNumberTxRetriesWhenTheNumberWasTaken(t *testing.T) {
	duplicate := func(constraint string) error {
		pgErr := &pgconn.PgError{Code: "23505", ConstraintName: constraint}
		return fmt.Errorf("transaction failed: %w", apperr.Internal("sales.stage.create_sale.failed", pgErr))
	}
	for name, failure := range map[string]error{
		"claim":          fmt.Errorf("transaction failed: %w", docnumber.ErrNumberTaken),
		"sale number":    duplicate(saleNumberConstraint),
		"invoice number": duplicate(invoiceNumberConstraint),
	} {
		t.Run(name, func(t *testing.T) {
			tx := &failingTxManager{failures: []error{failure}}
			svc := &DefaultService{txMgr: tx}
			ran := 0
			if err := svc.withSaleNumberTx(context.Background(), func(context.Context, db.Tx) error {
				ran++
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if tx.runs != 2 || ran != 1 {
				t.Fatalf("transactions = %d, completed = %d; want a second attempt", tx.runs, ran)
			}
		})
	}

	other := fmt.Errorf("transaction failed: %w", &pgconn.PgError{Code: "23505", ConstraintName: "idx_sales_idempotency_key"})
	tx := &failingTxManager{failures: []error{other}}
	if err := (&DefaultService{txMgr: tx}).withSaleNumberTx(context.Background(), func(context.Context, db.Tx) error { return nil }); !errors.Is(err, other) || tx.runs != 1 {
		t.Fatalf("another unique violation: err = %v after %d transactions; want it returned at once", err, tx.runs)
	}

	always := make([]error, saleNumberAttempts+1)
	for i := range always {
		always[i] = duplicate(saleNumberConstraint)
	}
	tx = &failingTxManager{failures: always}
	if err := (&DefaultService{txMgr: tx}).withSaleNumberTx(context.Background(), func(context.Context, db.Tx) error { return nil }); err == nil || tx.runs != saleNumberAttempts {
		t.Fatalf("a number that stays taken: err = %v after %d transactions; want an error after %d", err, tx.runs, saleNumberAttempts)
	}
}
