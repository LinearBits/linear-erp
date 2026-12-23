package pluginkit

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCustomerRecordsDeclarationIsChecked(t *testing.T) {
	good := CustomerRecords{Table: "comments", Column: "entity_id", Type: "entity_type", Label: "Comments"}
	require.NoError(t, validateManifestCustomerRecords(Manifest{ID: "notes"}.WithCustomerRecords(good)))

	for problem, change := range map[string]func(*CustomerRecords){
		"not a table and column name":    func(c *CustomerRecords) { c.Table = "comments; drop table comments" },
		"Where and Set go together":      func(c *CustomerRecords) { c.Where = "t.a = @joined" },
		"rows that stay are not changed": func(c *CustomerRecords) { c.Stays, c.Before = "history", []string{"DELETE FROM comments"} },
		"a condition and a reason":       func(c *CustomerRecords) { c.Blockers = []CustomerBlocker{{When: "true"}} },
	} {
		bad := good
		change(&bad)
		require.ErrorContains(t, validateManifestCustomerRecords(Manifest{ID: "notes"}.WithCustomerRecords(bad)), problem)
	}
}

func TestCustomerRecordsMatch(t *testing.T) {
	require.Equal(t, "t.customer_id = @joined", CustomerRecords{Table: "sales"}.Match())
	require.Equal(t, "lower(t.entity_type) = 'customer' AND t.entity_id = @joined", CustomerRecords{Table: "comments", Column: "entity_id", Type: "entity_type"}.Match())
	require.Equal(t, "t.a = @joined", CustomerRecords{Table: "x", Where: "t.a = @joined", Set: "a = @keep"}.Match())
}
