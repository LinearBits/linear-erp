package outbox

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestListDeadLetters_DefaultLimitAndUnackedFilter(t *testing.T) {
	t.Parallel()

	failedAt := time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC)
	db := &deadLetterListDB{
		rows: []DeadLetterRow{{
			ID:            "dead-1",
			SourceID:      "source-1",
			EventType:     "ProductCreated",
			TenantID:      "tenant-1",
			PayloadJSON:   []byte(`{"id":"entity-1"}`),
			FailedAt:      failedAt,
			FailureReason: "boom",
		}},
	}

	got, err := NewPostgresOutbox(db).ListDeadLetters(context.Background(), 0, true)
	if err != nil {
		t.Fatalf("ListDeadLetters: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len=%d want 1", len(got))
	}
	if got[0].ID != "dead-1" || got[0].SourceID != "source-1" || got[0].EventType != "ProductCreated" ||
		got[0].TenantID != "tenant-1" || string(got[0].PayloadJSON) != `{"id":"entity-1"}` ||
		!got[0].FailedAt.Equal(failedAt) || got[0].FailureReason != "boom" {
		t.Fatalf("unexpected row: %+v", got[0])
	}
	if db.limitArg != 50 {
		t.Fatalf("limit arg=%d want default 50", db.limitArg)
	}
	if !strings.Contains(db.sql, "acknowledged_at IS NULL") {
		t.Fatalf("expected unacked filter in query, got %q", db.sql)
	}
}

func TestReplayDeadLetter_RequeuesAndAcknowledges(t *testing.T) {
	t.Parallel()

	tx := &deadLetterReplayTx{
		eventType: "ProductCreated",
		tenantID:  "tenant-1",
		companyID: "company-1",
		payload:   []byte(`{"entityId":"entity-1"}`),
		delivered: []string{"webhooks.delivery"},
		ackRows:   1,
	}
	pool := &deadLetterReplayPool{tx: tx}

	err := NewPostgresOutbox(pool).ReplayDeadLetter(context.Background(), " dead-1 ")
	if err != nil {
		t.Fatalf("ReplayDeadLetter: %v", err)
	}
	if !tx.committed {
		t.Fatal("expected transaction commit")
	}
	if tx.rolledBack {
		t.Fatal("did not expect rollback after commit")
	}
	if len(tx.execs) != 4 {
		t.Fatalf("exec count=%d want 4 (reopen, requeue, delivered set, ack)", len(tx.execs))
	}
	if tx.execArgs[0][0] != "source-1" {
		t.Fatalf("reopen id=%v want source-1", tx.execArgs[0][0])
	}
	tx.execs, tx.execArgs = tx.execs[1:], tx.execArgs[1:]
	insertArgs := tx.execArgs[0]
	if len(insertArgs) != 8 {
		t.Fatalf("insert arg count=%d want 8", len(insertArgs))
	}
	// The purged original's id is free again: the replay takes it, so the
	// event key (the row id when the producer set none) does not change.
	if insertArgs[0] != "source-1" {
		t.Fatalf("insert outbox id=%v, want the source event's id", insertArgs[0])
	}
	if insertArgs[1] != "ProductCreated" || insertArgs[2] != "tenant-1" ||
		insertArgs[3] != "company-1" || insertArgs[4] != "entity-1" ||
		string(insertArgs[5].([]byte)) != `{"entityId":"entity-1"}` || insertArgs[6] != 1 || insertArgs[7] != nil {
		t.Fatalf("unexpected insert args: %#v", insertArgs)
	}
	if !strings.Contains(tx.execs[1], outboxDeliveriesTable) || tx.execArgs[1][0] != "source-1" {
		t.Fatalf("expected delivered subscribers carried to the replayed row, got %q %#v", tx.execs[1], tx.execArgs[1])
	}
	if tx.execArgs[2][0] != "dead-1" {
		t.Fatalf("ack id=%v want dead-1", tx.execArgs[2][0])
	}
}

// While the original outbox row exists the replay reopens it: the event keeps
// its id and dedup key, and no second row is enqueued.
func TestReplayDeadLetter_ReopensTheOriginalRow(t *testing.T) {
	t.Parallel()

	tx := &deadLetterReplayTx{
		eventType: "ProductCreated", tenantID: "tenant-1", companyID: "company-1",
		payload: []byte(`{"entityId":"entity-1"}`), delivered: []string{"webhooks.delivery"},
		ackRows: 1, reopenRows: 1,
	}
	if err := NewPostgresOutbox(&deadLetterReplayPool{tx: tx}).ReplayDeadLetter(context.Background(), "dead-1"); err != nil {
		t.Fatalf("ReplayDeadLetter: %v", err)
	}
	if len(tx.execs) != 2 {
		t.Fatalf("execs = %q, want reopen and ack only", tx.execs)
	}
	if !strings.Contains(tx.execs[0], outboxTable) || tx.execArgs[0][0] != "source-1" || tx.execArgs[1][0] != "dead-1" {
		t.Fatalf("unexpected statements: %q %#v", tx.execs, tx.execArgs)
	}
	if !tx.committed {
		t.Fatal("expected transaction commit")
	}
}

func TestReplayDeadLetter_ValidationAndRollback(t *testing.T) {
	t.Parallel()

	if err := NewPostgresOutbox(&stubDBTX{}).ReplayDeadLetter(context.Background(), " "); err == nil ||
		!strings.Contains(err.Error(), "dead-letter id is required") {
		t.Fatalf("expected missing id error, got %v", err)
	}
	if err := NewPostgresOutbox(&stubDBTX{}).ReplayDeadLetter(context.Background(), "dead-1"); err == nil ||
		!strings.Contains(err.Error(), "requires a db.Pool") {
		t.Fatalf("expected pool requirement error, got %v", err)
	}

	tx := &deadLetterReplayTx{rowErr: pgx.ErrNoRows}
	err := NewPostgresOutbox(&deadLetterReplayPool{tx: tx}).ReplayDeadLetter(context.Background(), "dead-1")
	if err == nil || !strings.Contains(err.Error(), "not found or already acknowledged") {
		t.Fatalf("expected not found error, got %v", err)
	}
	if !tx.rolledBack {
		t.Fatal("expected rollback when replay cannot load row")
	}
	if tx.committed {
		t.Fatal("did not expect commit on missing row")
	}
}

func TestReplayDeadLetter_AcknowledgementMustAffectRow(t *testing.T) {
	t.Parallel()

	tx := &deadLetterReplayTx{
		eventType: "ProductCreated",
		tenantID:  "tenant-1",
		payload:   []byte(`{"id":"entity-1"}`),
		ackRows:   0,
	}
	err := NewPostgresOutbox(&deadLetterReplayPool{tx: tx}).ReplayDeadLetter(context.Background(), "dead-1")
	if err == nil || !strings.Contains(err.Error(), "was not acknowledged") {
		t.Fatalf("expected acknowledgement error, got %v", err)
	}
	if !tx.rolledBack {
		t.Fatal("expected rollback when acknowledgement updates no rows")
	}
}

type deadLetterListDB struct {
	stubDBTX
	rows     []DeadLetterRow
	sql      string
	limitArg int
}

func (db *deadLetterListDB) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	db.sql = sql
	if len(args) > 0 {
		if limit, ok := args[0].(int); ok {
			db.limitArg = limit
		}
	}
	return &deadLetterRows{rows: db.rows, idx: -1}, nil
}

type deadLetterRows struct {
	rows   []DeadLetterRow
	idx    int
	closed bool
	err    error
}

func (r *deadLetterRows) Close() {
	r.closed = true
}

func (r *deadLetterRows) Err() error {
	return r.err
}

func (r *deadLetterRows) CommandTag() pgconn.CommandTag {
	return pgconn.CommandTag{}
}

func (r *deadLetterRows) FieldDescriptions() []pgconn.FieldDescription {
	return nil
}

func (r *deadLetterRows) Next() bool {
	if r.closed {
		return false
	}
	r.idx++
	if r.idx >= len(r.rows) {
		r.Close()
		return false
	}
	return true
}

func (r *deadLetterRows) Scan(dest ...any) error {
	if r.idx < 0 || r.idx >= len(r.rows) {
		return errors.New("scan called without current row")
	}
	row := r.rows[r.idx]
	*(dest[0].(*string)) = row.ID
	*(dest[1].(*string)) = row.SourceID
	*(dest[2].(*string)) = row.EventType
	*(dest[3].(*string)) = row.TenantID
	*(dest[4].(*[]byte)) = row.PayloadJSON
	*(dest[5].(*time.Time)) = row.FailedAt
	*(dest[6].(*string)) = row.FailureReason
	return nil
}

func (r *deadLetterRows) Values() ([]any, error) {
	return nil, nil
}

func (r *deadLetterRows) RawValues() [][]byte {
	return nil
}

func (r *deadLetterRows) Conn() *pgx.Conn {
	return nil
}
func (r *deadLetterRows) TypeMap() *pgtype.Map { return pgtype.NewMap() }

type deadLetterReplayPool struct {
	stubDBTX
	tx *deadLetterReplayTx
}

func (p *deadLetterReplayPool) Begin(context.Context) (pgx.Tx, error) {
	return p.tx, nil
}

func (p *deadLetterReplayPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return p.tx, nil
}

type deadLetterReplayTx struct {
	companyID string
	delivered []string
	eventType string
	tenantID  string
	payload   []byte
	rowErr    error
	ackRows   int64
	// reopenRows is how many original outbox rows the replay reopens (1 while
	// the original still exists, 0 once it was purged).
	reopenRows int64
	execs      []string
	execArgs   [][]any
	committed  bool
	rolledBack bool
}

func (tx *deadLetterReplayTx) Begin(context.Context) (pgx.Tx, error) {
	return tx, nil
}

func (tx *deadLetterReplayTx) Commit(context.Context) error {
	tx.committed = true
	return nil
}

func (tx *deadLetterReplayTx) Rollback(context.Context) error {
	tx.rolledBack = true
	return nil
}

func (tx *deadLetterReplayTx) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	return 0, nil
}

func (tx *deadLetterReplayTx) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults {
	return nil
}

func (tx *deadLetterReplayTx) LargeObjects() pgx.LargeObjects {
	return pgx.LargeObjects{}
}

func (tx *deadLetterReplayTx) Prepare(context.Context, string, string) (*pgconn.StatementDescription, error) {
	return nil, nil
}

func (tx *deadLetterReplayTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	tx.execs = append(tx.execs, sql)
	tx.execArgs = append(tx.execArgs, args)
	if strings.Contains(sql, "delivered_at = NULL") {
		return pgconn.NewCommandTag("UPDATE " + string(rune('0'+tx.reopenRows))), nil
	}
	if strings.HasPrefix(strings.TrimSpace(sql), "UPDATE ") {
		return pgconn.NewCommandTag("UPDATE " + string(rune('0'+tx.ackRows))), nil
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (tx *deadLetterReplayTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func (tx *deadLetterReplayTx) QueryRow(context.Context, string, ...any) pgx.Row {
	return deadLetterReplayRow{tx: tx}
}

func (tx *deadLetterReplayTx) Conn() *pgx.Conn {
	return nil
}

type deadLetterReplayRow struct {
	tx *deadLetterReplayTx
}

func (r deadLetterReplayRow) Scan(dest ...any) error {
	if r.tx.rowErr != nil {
		return r.tx.rowErr
	}
	*(dest[0].(*string)) = r.tx.eventType
	*(dest[1].(*string)) = r.tx.tenantID
	*(dest[2].(*string)) = r.tx.companyID
	*(dest[3].(*string)) = ""
	*(dest[4].(*int)) = 1
	*(dest[5].(*[]byte)) = r.tx.payload
	*(dest[6].(*[]string)) = r.tx.delivered
	*(dest[7].(*string)) = "source-1"
	if len(dest) > 8 {
		*(dest[8].(*string)) = ""
	}
	return nil
}
