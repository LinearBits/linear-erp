package seed

import (
	"strings"
	"testing"
)

func TestSealedAccountingRow(t *testing.T) {
	t.Parallel()
	cases := []struct {
		table  string
		status any
		want   bool
	}{
		{"journals", "posted", true},
		{"journals", "Reversed", true},
		{"transaction_ledgers", "posted", true},
		{"transaction_ledgers", "voided", true},
		{"journals", "draft", false},
		{"transaction_ledgers", nil, false},
		{"invoices", "posted", false},
	}
	for _, c := range cases {
		rec := map[string]any{"status": c.status}
		if got := sealedAccountingRow(c.table, rec); got != c.want {
			t.Errorf("sealedAccountingRow(%s, %v) = %v, want %v", c.table, c.status, got, c.want)
		}
	}
}

func TestGenericSeedUpsertGuardsExistingAccountingStatus(t *testing.T) {
	quotedCols := []string{`"id"`, `"status"`}
	placeholders := []string{"$1", "$2"}
	updates := []string{`"status" = EXCLUDED."status"`}
	for _, table := range []string{"journals", "transaction_ledgers"} {
		sql := buildGenericSeedUpsertSQL(table, quotedCols, placeholders, updates, "id")
		want := ` WHERE lower(btrim(COALESCE("` + table + `"."status"::text, ''))) NOT IN ('posted', 'reversed', 'voided')`
		if !strings.HasSuffix(sql, want) {
			t.Errorf("stored accounting status is unguarded: %s", sql)
		}
	}
	if sql := buildGenericSeedUpsertSQL("journals", quotedCols, placeholders, nil, "id"); !strings.HasSuffix(sql, "DO NOTHING") {
		t.Errorf("insert-only statement does not end in DO NOTHING: %s", sql)
	}
	if sql := buildGenericSeedUpsertSQL("invoices", quotedCols, placeholders, updates, "id"); strings.Contains(sql, " WHERE ") {
		t.Errorf("non-accounting upsert gained a stored-status guard: %s", sql)
	}
}
