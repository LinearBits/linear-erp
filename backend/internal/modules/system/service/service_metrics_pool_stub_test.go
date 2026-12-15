package service

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type metricsPoolStub struct{}

func (metricsPoolStub) Begin(context.Context) (pgx.Tx, error) { return nil, nil }

func (metricsPoolStub) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return metricsPoolStub{}.Begin(ctx)
}
func (metricsPoolStub) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (metricsPoolStub) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}
func (metricsPoolStub) QueryRow(context.Context, string, ...any) pgx.Row {
	return metricsRowStub{}
}

type metricsRowStub struct{}

func (metricsRowStub) Scan(dest ...any) error {
	switch d := dest[0].(type) {
	case *int:
		*d = 0
	case *int64:
		*d = 0
	case *float64:
		*d = 0
	default:
		// SELECT 1
		if p, ok := dest[0].(*int); ok {
			*p = 1
		}
	}
	return nil
}

var _ db.Pool = metricsPoolStub{}
