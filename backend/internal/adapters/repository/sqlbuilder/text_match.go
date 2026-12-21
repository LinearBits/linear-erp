package sqlbuilder

import "fmt"

// TextMatch is the free-text condition on one column against the term bound at
// $param: the column holds the term anywhere, or holds each of its words as a
// whole word. The term is taken literally (%, _ and \ match themselves).
//
// Splitting a column into words costs many times more than looking for text in
// it, so a row is split only when it holds the text of every word of the term.
// Both ways to match need that, so the first test never changes the answer; an
// unescaped % or _ in a word only lets more rows through to the exact tests.
// The words are the parser's own, read once per query, not once per row.
//
// The conditions run on the rows of the caller's company. No trigram index can
// serve them, or an ILIKE: row security applies to the API's database role, and
// Postgres does not hand an index a condition that is not leakproof before the
// tenant policy has been checked.
func TextMatch(column string, param int) string {
	text := fmt.Sprintf("lower(COALESCE(%s::text, ''))", column)
	return fmt.Sprintf(
		`(%[1]s LIKE ALL (ARRAY(SELECT '%%' || replace(word, E'\\', E'\\\\') || '%%' FROM unnest(tsvector_to_array(to_tsvector('simple', $%[2]d::text))) AS word)) `+
			`AND (strpos(%[1]s, lower($%[2]d::text)) > 0 OR to_tsvector('simple', COALESCE(%[3]s::text, '')) @@ plainto_tsquery('simple', $%[2]d::text)))`,
		text, param, column,
	)
}
