package service

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type serializableTxSpy struct {
	txCalled           bool
	serializableCalled bool
	serializableCalls  int
}

type journalTxContextStub struct{ pgx.Tx }

func (s *serializableTxSpy) WithTx(ctx context.Context, fn db.TxFunc) error {
	s.txCalled = true
	return fn(ctx, nil)
}

func (s *serializableTxSpy) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	s.serializableCalled = true
	s.serializableCalls++
	return fn(ctx, nil)
}

// TestWithJournalPostingTx_UsesSerializableIsolation verifies ERP-A-03: journal
// postings run under SERIALIZABLE isolation via the tx manager.
func TestWithJournalPostingTx_UsesSerializableIsolation(t *testing.T) {
	spy := &serializableTxSpy{}
	svc := &DefaultService{txMgr: spy}
	if err := svc.withJournalPostingTx(context.Background(), func(ctx context.Context, _ db.Tx) error {
		return nil
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if spy.serializableCalls != 1 {
		t.Fatal("expected WithSerializableTx to be called for journal posting")
	}
}

func TestWithJournalPostingTxRetriesDedupeConflict(t *testing.T) {
	spy := &serializableTxSpy{}
	svc := &DefaultService{txMgr: spy}
	attempts := 0
	err := svc.withJournalPostingTx(context.Background(), func(context.Context, db.Tx) error {
		attempts++
		if attempts == 1 {
			return &pgconn.PgError{Code: "23505", ConstraintName: "ux_journals_dedupe_key"}
		}
		return nil
	})
	if err != nil || attempts != 2 || spy.serializableCalls != 2 {
		t.Fatalf("dedupe conflict was not retried in a new transaction: attempts=%d transactions=%d err=%v", attempts, spy.serializableCalls, err)
	}
}

func TestWithJournalPostingTxDoesNotRetryOtherUniqueConflict(t *testing.T) {
	spy := &serializableTxSpy{}
	svc := &DefaultService{txMgr: spy}
	err := svc.withJournalPostingTx(context.Background(), func(context.Context, db.Tx) error {
		return &pgconn.PgError{Code: "23505", ConstraintName: "journals_pkey"}
	})
	if err == nil || spy.serializableCalls != 1 {
		t.Fatalf("unrelated unique conflict was retried: transactions=%d err=%v", spy.serializableCalls, err)
	}
}

func TestWithJournalPostingTxDoesNotRetryInsideOuterTx(t *testing.T) {
	spy := &serializableTxSpy{}
	svc := &DefaultService{txMgr: spy}
	ctx := db.ContextWithTx(context.Background(), journalTxContextStub{})
	err := svc.withJournalPostingTx(ctx, func(context.Context, db.Tx) error {
		return &pgconn.PgError{Code: "23505", ConstraintName: "ux_journals_dedupe_key"}
	})
	if err == nil || spy.serializableCalls != 1 {
		t.Fatalf("nested posting retried an aborted outer transaction: transactions=%d err=%v", spy.serializableCalls, err)
	}
}

func TestWithTx_UsesTxManager(t *testing.T) {
	spy := &serializableTxSpy{}
	svc := &DefaultService{txMgr: spy}
	if err := svc.withTx(context.Background(), func(ctx context.Context, _ db.Tx) error {
		return nil
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !spy.txCalled {
		t.Fatal("expected WithTx to be called")
	}
}
