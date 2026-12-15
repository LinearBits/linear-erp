package features

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type inTxKey struct{}

type countingTxManager struct{ runs int }

func (m *countingTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	m.runs++
	return fn(context.WithValue(ctx, inTxKey{}, true), nil)
}

func (m *countingTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

// racingSettings is a company whose first feature_flags row is created by
// another save between this save's read and its insert.
type racingSettings struct {
	row          map[string]any
	unlockedRead bool
	saved        map[string]bool
}

func (s *racingSettings) List(_ context.Context, entity string, _ map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	if entity == "Company" {
		return []map[string]any{{"id": "c1"}}, 1, nil
	}
	s.unlockedRead = true
	return nil, 0, nil
}

func (s *racingSettings) ListForUpdate(ctx context.Context, _ string, _ map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	if ctx.Value(inTxKey{}) != true {
		s.unlockedRead = true
	}
	if s.row == nil {
		return nil, 0, nil
	}
	return []map[string]any{s.row}, 1, nil
}

func (s *racingSettings) Create(context.Context, string, map[string]any) (map[string]any, error) {
	s.row = map[string]any{"id": "other-save", "value": map[string]any{"pos_returns": true}}
	return nil, &pgconn.PgError{Code: "23505", ConstraintName: "ux_company_settings_scope_key_active"}
}

func (s *racingSettings) Update(_ context.Context, _ string, _ string, payload map[string]any) (map[string]any, error) {
	s.saved = parseCompanyFlagMap(payload["value"])
	return payload, nil
}

func TestSetCompanyFlags_LocksTheRowAndMergesIntoAConcurrentFirstSave(t *testing.T) {
	txMgr := &countingTxManager{}
	UseTxManager(txMgr)
	t.Cleanup(func() { UseTxManager(nil) })

	settings := &racingSettings{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	if err := NewService(settings).SetCompanyFlags(ctx, map[string]bool{"pos_gift_cards": true}); err != nil {
		t.Fatalf("SetCompanyFlags: %v", err)
	}
	if settings.unlockedRead {
		t.Fatal("the feature_flags row was read without a lock, outside the save's transaction")
	}
	if txMgr.runs != 2 {
		t.Fatalf("transaction runs = %d, want 2 (the save retried after the concurrent insert)", txMgr.runs)
	}
	if !settings.saved["pos_returns"] || !settings.saved["pos_gift_cards"] {
		t.Fatalf("saved flags %v, want the other save's pos_returns kept beside pos_gift_cards", settings.saved)
	}
}

func TestSetFlags_RunsEveryCompanyInOneLockedTransaction(t *testing.T) {
	txMgr := &countingTxManager{}
	UseTxManager(txMgr)
	t.Cleanup(func() { UseTxManager(nil) })

	settings := &racingSettings{row: map[string]any{"id": "c1-flags", "value": map[string]any{"pos_returns": true}}}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "op"})
	if err := NewService(settings).SetFlags(ctx, map[string]bool{"pos_discounts": false}); err != nil {
		t.Fatalf("SetFlags: %v", err)
	}
	if settings.unlockedRead || txMgr.runs != 1 {
		t.Fatalf("unlocked read = %v, transaction runs = %d; want a locked read in 1 transaction", settings.unlockedRead, txMgr.runs)
	}
	if !settings.saved["pos_returns"] || settings.saved["pos_discounts"] {
		t.Fatalf("saved flags %v", settings.saved)
	}
}
