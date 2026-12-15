package repository

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	customertypes "github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type errStubPool struct {
	queryErr error
	execErr  error
}

func (p *errStubPool) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return nil, p.queryErr
}

func (p *errStubPool) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return errRow{err: p.queryErr}
}

func (p *errStubPool) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(""), p.execErr
}

func (p *errStubPool) Begin(_ context.Context) (pgx.Tx, error) {
	return nil, errors.New("begin failed")
}

func (p *errStubPool) BeginTx(_ context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("begin failed")
}

type errRow struct{ err error }

func (e errRow) Scan(...any) error { return e.err }

type scanRow struct {
	fn func(dest ...any) error
}

func (r scanRow) Scan(dest ...any) error { return r.fn(dest...) }

type queryStubPool struct {
	queryRowFunc func(sql string, args ...any) pgx.Row
	queryFunc    func(sql string, args ...any) (pgx.Rows, error)
	execErr      error
}

func (p *queryStubPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	if p.queryFunc != nil {
		return p.queryFunc(sql, args...)
	}
	return nil, errors.New("query failed")
}

func (p *queryStubPool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if p.queryRowFunc != nil {
		return p.queryRowFunc(sql, args...)
	}
	return errRow{err: errors.New("query row failed")}
}

func (p *queryStubPool) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	if p.execErr != nil {
		return pgconn.NewCommandTag(""), p.execErr
	}
	return pgconn.NewCommandTag("INSERT 1"), nil
}

func (p *queryStubPool) Begin(_ context.Context) (pgx.Tx, error) {
	return nil, errors.New("begin failed")
}

func (p *queryStubPool) BeginTx(_ context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("begin failed")
}

var _ db.Pool = (*errStubPool)(nil)
var _ db.Pool = (*queryStubPool)(nil)

func TestNewRepository(t *testing.T) {
	if NewRepository(nil) == nil {
		t.Fatal("expected repository instance")
	}
}

func TestPostgresRepository_ErrorPaths(t *testing.T) {
	ctx := testutil.AdminContext(t)
	pool := &errStubPool{queryErr: errors.New("db down"), execErr: errors.New("exec down")}
	repo := NewRepository(pool)

	if _, err := repo.GetByPhone(ctx, "tenant-test", "company-test", "555"); err == nil {
		t.Fatal("expected GetByPhone error")
	}
	if _, err := repo.GetByEmail(ctx, "tenant-test", "company-test", "a@b.com"); err == nil {
		t.Fatal("expected GetByEmail error")
	}
	if _, err := repo.SearchCustomers(ctx, "tenant-test", "company-test", "x", store.QueryOptions{}); err == nil {
		t.Fatal("expected SearchCustomers error")
	}
	if _, err := repo.GetCustomerBalance(ctx, "tenant-test", "company-test", "c1"); err == nil {
		t.Fatal("expected GetCustomerBalance error")
	}
	if err := repo.AcquireCreditIdempotencyLock(ctx, "tenant-test", "company-test", "order", "r1"); err == nil {
		t.Fatal("expected lock error")
	}
	if err := repo.CreateTransaction(ctx, &customertypes.CustomerTransaction{
		BaseModel:  customertypes.BaseModel{ID: "tx1", TenantID: "tenant-test", CompanyID: "company-test"},
		CustomerID: "c1", Amount: 10,
	}); err == nil {
		t.Fatal("expected CreateTransaction error")
	}
	if _, err := repo.FindTransactionByReference(ctx, "tenant-test", "company-test", "order", "r1"); err == nil {
		t.Fatal("expected FindTransactionByReference error")
	}
	if err := repo.CreateInteraction(ctx, &customertypes.CustomerInteraction{
		ID: "i1", TenantID: "tenant-test", CompanyID: "company-test",
		EntityType: "customer", EntityID: "c1", Channel: "call",
	}); err == nil {
		t.Fatal("expected CreateInteraction error")
	}
	if _, err := repo.ListInteractions(ctx, "tenant-test", "company-test", "customer", "c1", store.QueryOptions{}); err == nil {
		t.Fatal("expected ListInteractions error")
	}
	if err := repo.DeleteInteraction(ctx, "tenant-test", "company-test", "i1"); err == nil {
		t.Fatal("expected DeleteInteraction error")
	}
	if err := repo.BulkCreate(ctx, nil); err != nil {
		t.Fatalf("BulkCreate empty: %v", err)
	}
	if err := repo.BulkUpdate(ctx, nil); err != nil {
		t.Fatalf("BulkUpdate empty: %v", err)
	}
}

func TestPostgresRepository_FindTransactionByReference_EmptyRef(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := NewRepository(&errStubPool{queryErr: errors.New("should not query")})
	out, err := repo.FindTransactionByReference(ctx, "tenant-test", "company-test", "", "")
	if err != nil || out != nil {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestPostgresRepository_GetByEmail_Success(t *testing.T) {
	ctx := testutil.AdminContext(t)
	payload, _ := json.Marshal(map[string]any{"id": "c1", "email": "a@b.com", "full_name": "Jane"})
	pool := &queryStubPool{
		queryRowFunc: func(_ string, _ ...any) pgx.Row {
			return scanRow{fn: func(dest ...any) error {
				*(dest[0].(*[]byte)) = payload
				return nil
			}}
		},
	}
	repo := NewRepository(pool)
	cust, err := repo.GetByEmail(ctx, "tenant-test", "company-test", "a@b.com")
	if err != nil || cust == nil || cust.ID != "c1" {
		t.Fatalf("cust=%+v err=%v", cust, err)
	}
}

func TestPostgresRepository_AcquireCreditIdempotencyLock_ExecPath(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := NewRepository(&queryStubPool{})
	_ = repo.AcquireCreditIdempotencyLock(ctx, "tenant-test", "company-test", "order", "r1")
}

func TestPostgresRepository_CreateInteraction_GeneratesID(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := NewRepository(&queryStubPool{})
	i := &customertypes.CustomerInteraction{
		TenantID: "tenant-test", CompanyID: "company-test",
		EntityType: "customer", EntityID: "c1", Channel: "note",
	}
	_ = repo.CreateInteraction(ctx, i)
	if i.ID == "" {
		t.Fatal("expected generated id")
	}
}
