package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

type tenderChunkPool struct {
	saleQueries   int
	returnQueries int
	maxChunkLen   int
}

func (p *tenderChunkPool) Begin(context.Context) (pgx.Tx, error)                  { return nil, nil }
func (p *tenderChunkPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return nil, nil }
func (p *tenderChunkPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (p *tenderChunkPool) QueryRow(context.Context, string, ...any) pgx.Row { return nil }
func (p *tenderChunkPool) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	ids, _ := args[2].([]string)
	if len(ids) > p.maxChunkLen {
		p.maxChunkLen = len(ids)
	}
	if strings.Contains(sql, "sale_payment") {
		p.saleQueries++
		return &staticTenderRows{rows: []tenderRow{{method: "cash", amt: float64(len(ids))}}}, nil
	}
	p.returnQueries++
	return &staticTenderRows{rows: []tenderRow{{method: "cash", amt: float64(len(ids))}}}, nil
}

type tenderRow struct {
	method string
	amt    float64
}

type staticTenderRows struct {
	rows []tenderRow
	idx  int
}

func (r *staticTenderRows) Close()                                       {}
func (r *staticTenderRows) Err() error                                   { return nil }
func (r *staticTenderRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *staticTenderRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *staticTenderRows) Next() bool {
	if r.idx >= len(r.rows) {
		return false
	}
	r.idx++
	return true
}
func (r *staticTenderRows) Scan(dest ...any) error {
	cur := r.rows[r.idx-1]
	*(dest[0].(*string)) = cur.method
	*(dest[1].(*float64)) = cur.amt
	return nil
}
func (r *staticTenderRows) Values() ([]any, error) { return nil, nil }
func (r *staticTenderRows) RawValues() [][]byte    { return nil }
func (r *staticTenderRows) Conn() *pgx.Conn        { return nil }
func (r *staticTenderRows) TypeMap() *pgtype.Map   { return pgtype.NewMap() }

var _ db.Pool = (*tenderChunkPool)(nil)

func TestDocumentsPort_TenderRevenueChunksLargeArrays(t *testing.T) {
	pool := &tenderChunkPool{}
	port := NewDocumentsPort(pool)

	saleIDs := make([]string, tenderRevenueIDChunk*2+10)
	returnIDs := make([]string, tenderRevenueIDChunk+5)
	got, err := port.TenderRevenue(context.Background(), "t1", "c1", saleIDs, returnIDs)
	if err != nil {
		t.Fatalf("TenderRevenue: %v", err)
	}
	if pool.saleQueries != 3 || pool.returnQueries != 2 {
		t.Fatalf("queries = sales:%d returns:%d, want 3 and 2", pool.saleQueries, pool.returnQueries)
	}
	if pool.maxChunkLen > tenderRevenueIDChunk {
		t.Fatalf("max chunk len = %d > %d", pool.maxChunkLen, tenderRevenueIDChunk)
	}
	if len(got) != 1 || got[0].Taken != float64(len(saleIDs)) || got[0].Refunded != float64(len(returnIDs)) || got[0].Net != float64(len(saleIDs)-len(returnIDs)) {
		t.Fatalf("unexpected aggregated tenders: %+v", got)
	}
}
