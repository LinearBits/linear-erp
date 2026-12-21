//go:build integration

package erp

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/stretchr/testify/require"
)

// holdEventDelivery waits until the shop's events are delivered, then keeps the
// outbox poller from delivering more until the returned func runs, so a
// snapshot holds the sale's writes and nothing its subscribers write after it.
func (s *checkoutShop) holdEventDelivery(ctx context.Context) func() {
	s.t.Helper()
	require.Eventually(s.t, func() bool {
		var waiting int
		err := s.pool.QueryRow(ctx, `SELECT count(*) FROM event_outbox WHERE company_id = $1 AND delivered_at IS NULL`, s.companyID).Scan(&waiting)
		return err == nil && waiting == 0
	}, time.Minute, 50*time.Millisecond, "the shop's events were not delivered")
	tx, err := s.pool.Begin(ctx)
	require.NoError(s.t, err)
	_, err = tx.Exec(ctx, `LOCK TABLE event_outbox_deliveries IN ACCESS EXCLUSIVE MODE`)
	require.NoError(s.t, err)
	release := func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }
	s.t.Cleanup(release) // a failed test must not leave the poller waiting
	return release
}

// written returns every row the sale's transaction inserted or updated, in any
// table, with ids replaced by the shop's names and times by placeholders. The
// journal is posted inside a savepoint, which has a transaction id of its own.
func (s *checkoutShop) written(ctx context.Context, saleID string, since time.Time) map[string][]string {
	t := s.t
	t.Helper()
	rows, err := s.pool.Query(ctx, `
		SELECT c.table_schema, c.table_name FROM information_schema.columns c
		JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE c.column_name = 'company_id' AND t.table_type = 'BASE TABLE' AND c.table_name <> 'event_outbox'
		  AND c.table_schema NOT IN ('pg_catalog', 'information_schema') ORDER BY 1, 2`)
	require.NoError(t, err)
	type table struct{ schema, name string }
	var tables []table
	for rows.Next() {
		var x table
		require.NoError(t, rows.Scan(&x.schema, &x.name))
		tables = append(tables, x)
	}
	require.NoError(t, rows.Err())

	out := map[string][]string{}
	collect := func(name, query string, args ...any) {
		found, err := s.pool.Query(ctx, query, args...)
		require.NoError(t, err)
		for found.Next() {
			var raw []byte
			require.NoError(t, found.Scan(&raw))
			out[name] = append(out[name], s.normalizeRow(raw))
		}
		require.NoError(t, found.Err(), name)
		sort.Strings(out[name])
	}
	const saleTransaction = `(SELECT xmin::text FROM sales WHERE id = $1 UNION SELECT xmin::text FROM journals WHERE dedupe_key = 'sale:' || $1)`
	for _, x := range tables {
		collect(x.name, fmt.Sprintf(`SELECT row_to_json(r) FROM %q.%q r WHERE r.company_id = $2 AND r.xmin::text IN %s`, x.schema, x.name, saleTransaction), saleID, s.companyID)
	}
	// The poller claims an event as soon as it is committed, which rewrites the
	// row, so events are told by when they were made: with delivery held and the
	// outbox empty before the sale, they are all its own.
	events, err := s.pool.Query(ctx, `SELECT json_build_object('type', event_type, 'entity', entity_id, 'payload', payload_json, 'version', schema_version, 'dedup', dedup_key)
		FROM event_outbox WHERE company_id = $1 AND created_at >= $2 ORDER BY created_at`, s.companyID, since)
	require.NoError(t, err)
	for events.Next() {
		var raw []byte
		require.NoError(t, events.Scan(&raw))
		out["event_outbox"] = append(out["event_outbox"], s.normalizeRow(raw))
	}
	require.NoError(t, events.Err())
	return out
}

var (
	checkoutUUID = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	checkoutHash = regexp.MustCompile(`"request_hash":"[0-9a-f]{64}"`)
	checkoutTime = regexp.MustCompile(`\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}(:?\d{2})?)?`)
)

func (s *checkoutShop) normalizeText(text string) string {
	for id, label := range s.labels {
		if id != "" {
			text = strings.ReplaceAll(text, id, "<"+label+">")
		}
	}
	text = checkoutUUID.ReplaceAllString(text, "<uuid>")
	text = checkoutHash.ReplaceAllString(text, `"request_hash":"<hash>"`) // covers the shop's ids
	text = checkoutTime.ReplaceAllString(text, "<time>")
	return strings.ReplaceAll(text, time.Now().UTC().Format(time.DateOnly), "<today>")
}

// normalizeRow is a row as sorted JSON without its empty columns.
func (s *checkoutShop) normalizeRow(raw []byte) string {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	var row map[string]any
	require.NoError(s.t, decoder.Decode(&row))
	for column, value := range row {
		if value == nil {
			delete(row, column)
		}
	}
	clean, err := json.Marshal(row)
	require.NoError(s.t, err)
	var text strings.Builder
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	require.NoError(s.t, encoder.Encode(json.RawMessage(s.normalizeText(string(clean)))))
	return strings.TrimSpace(text.String())
}

var (
	checkoutRowLock = regexp.MustCompile(`\bFOR (NO KEY )?(UPDATE|SHARE|KEY SHARE)\b`)
	checkoutWrite   = regexp.MustCompile(`(?i)^(?:-- name: \w+ :\w+ )?(INSERT INTO|UPDATE|DELETE FROM) (?:"?\w+"?\.)?"?(\w+)"?`)
	checkoutFrom    = regexp.MustCompile(`FROM (?:"?\w+"?\.)?"?(\w+)"?`)
)

// lockSteps lists, in order, what the statements lock: advisory locks and row
// locks with the ids they name, and each write.
func (s *checkoutShop) lockSteps(statements []tracedStatement) []string {
	var out []string
	for _, st := range statements {
		sql := compactSQL(st.SQL)
		switch write := checkoutWrite.FindStringSubmatch(sql); {
		case strings.Contains(sql, "pg_advisory_xact_lock"):
			lock := "advisory lock "
			if strings.Contains(sql, "_shared") {
				lock = "shared advisory lock "
			}
			if kind := regexp.MustCompile(`hashtextextended\('([^']+)'`).FindStringSubmatch(sql); kind != nil {
				lock += kind[1]
			}
			out = append(out, lock+s.normalizeText(fmt.Sprint(st.Args...)))
		case write != nil:
			step := strings.ToLower(strings.Fields(write[1])[0]) + " " + write[2]
			if strings.HasPrefix(step, "update ") {
				step += s.rowsNamed(st.Args)
			}
			// Rows added by one statement or by several take the same locks.
			if len(out) == 0 || out[len(out)-1] != step {
				out = append(out, step)
			}
		case checkoutRowLock.MatchString(sql):
			table := ""
			if from := checkoutFrom.FindAllStringSubmatch(sql, -1); len(from) > 0 {
				table = from[len(from)-1][1]
			}
			out = append(out, checkoutRowLock.FindString(sql)+" "+table+" "+s.normalizeText(fmt.Sprint(st.Args)))
		}
	}
	return out
}

// rowsNamed lists the shop's rows among args.
func (s *checkoutShop) rowsNamed(args []any) string {
	var out string
	for _, arg := range args {
		if id, ok := arg.(string); ok && id != s.tenantID && id != s.companyID && s.labels[id] != "" {
			out += " " + s.labels[id]
		}
	}
	return out
}
