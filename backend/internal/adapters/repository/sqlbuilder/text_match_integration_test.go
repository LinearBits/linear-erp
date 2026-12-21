//go:build integration

package sqlbuilder_test

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/sqlbuilder"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// wordsOrText is the meaning a search has: the text anywhere, or every word of
// it. TextMatch must answer the same while splitting far fewer rows into words.
const wordsOrText = `(to_tsvector('simple', COALESCE(name::text, '')) @@ plainto_tsquery('simple', $1::text)
	OR strpos(lower(COALESCE(name::text, '')), lower($1::text)) > 0)`

func TestTextMatch_FindsWhatWordsOrTextFind(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	names := []string{
		"Green Tea", "Tea, green (loose)", "Evergreen steamer", "GREEN-TEA", "tea-green", "green_tea", "Green",
		"100% Cotton", "100 cotton", "50%_off", "50 off", "A_B", "AXB", "a b", `C:\tea\green`, `back\slash`, `slash back`,
		"شاي أخضر", "أخضر شاي", "شاي بالنعناع", "قهوة", "شَاي", "Café Crème", "creme cafe", "CAFÉ",
		"SKU-012345", "012345 SKU", "SKU 012345", "-012345 sku", "S-19999", "INV-19999", "12.5kg flour", "kg 12.5", "5kg 12", "1e5", "v1.2.3",
		"mona@example.test", "example.test mona", "http://example.test/tea?x=1%20y", "example.test /tea", "Fish &amp; chips", "chips fish",
		"<b>Tea</b>", "tea b", "AT&T", "at t", "O'Brien", "o brien", "Wi-Fi router", "wi fi", "fi-wi", "ΟΔΟΣ", "οδος", "İstanbul", "istanbul", "tea  green", "",
	}
	terms := append([]string{
		"tea", "TEA", "green tea", "tea green", "gre", "een te", "%", "_", "100%", "0%_", "50%_off", "a_b", `\`, `tea\green`, `back\slash`, "slash back",
		"شاي", "أخضر شاي", "شاي أخضر", "نعناع", "12.5kg", "kg 12.5", "5kg", "example.test", "http://example.test/tea", "fish &amp; chips", "&amp;", "<b>tea</b>",
		"at&t", "o'brien", "wi-fi", "fi wi", "...", "- -", "1.2", "tea, green", "οδος", "ΟΔΟΣ", "İ", "zzz",
	}, names...)
	find := func(condition, term string) []string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT COALESCE(name, '<null>') FROM unnest($2::text[] || NULL::text) AS name WHERE `+condition+` ORDER BY 1`, term, names)
		if err != nil {
			t.Fatalf("%q: %v", term, err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			out = append(out, name)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("%q: %v", term, err)
		}
		return out
	}
	found := 0
	for _, term := range terms {
		if term == "" {
			continue
		}
		want, got := find(wordsOrText, term), find(sqlbuilder.TextMatch("name", 1), term)
		found += len(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q finds %q; want %q", term, got, want)
		}
	}
	if found < len(names) {
		t.Fatalf("the terms found %d names in all: the fixture no longer exercises the search", found)
	}
}
