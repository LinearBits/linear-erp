package postgres

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// pgx may reuse its wire buffer on Next. Use its JSON codec and overwrite that
// buffer between rows to check that retained results are independent.
type jsonPageRows struct {
	pgx.Rows
	codec *pgtype.Map
	wire  []byte
	left  int
}

func (r *jsonPageRows) Next() bool {
	if r.left == 0 {
		return false
	}
	r.left--
	r.wire[7] = 'a' + byte(r.left%26)
	return true
}

func (r *jsonPageRows) Scan(dest ...any) error {
	if len(dest) == 2 {
		*dest[1].(*int64) = 250
	}
	return r.codec.Scan(pgtype.JSONOID, pgtype.TextFormatCode, r.wire, dest[0])
}

func (r *jsonPageRows) Err() error { return nil }

func TestScanJSONPageOwnsEachRow(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		scan  func(pgx.Rows) ([]json.RawMessage, int64, error)
		total int64
	}{
		{"data", func(rows pgx.Rows) ([]json.RawMessage, int64, error) { return scanJSONRows(rows, 2) }, 0},
		{"counted", scanJSONRowsWithTotal, 250},
	} {
		t.Run(test.name, func(t *testing.T) {
			rows := &jsonPageRows{codec: pgtype.NewMap(), wire: []byte(`{"id":"x"}`), left: 2}
			got, total, err := test.scan(rows)
			clear(rows.wire)
			if err != nil || total != test.total || len(got) != 2 || string(got[0]) != `{"id":"b"}` || string(got[1]) != `{"id":"a"}` {
				t.Fatalf("rows %s, total %d, error %v", got, total, err)
			}
		})
	}
}

func BenchmarkScanJSONPage(b *testing.B) {
	rows := &jsonPageRows{codec: pgtype.NewMap(), wire: []byte(`{"id":"x","notes":"` + strings.Repeat("z", 1000) + `"}`)}
	b.ReportAllocs()
	for b.Loop() {
		rows.left = 100
		if _, _, err := scanJSONRows(rows, 100); err != nil {
			b.Fatal(err)
		}
	}
}
