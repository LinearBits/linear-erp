package pluginkit

import "fmt"

// CustomerRecords declares a column that names a customer, so that joining two
// customer cards moves every module's records in one transaction without
// anybody else naming its tables.
//
// Where, Set, Before and Blockers are SQL written by the module and never built
// from input. @tenant is the workspace, @keep the customer that is kept and
// @joined the one joined to it. Where and Set speak of the row as t.
type CustomerRecords struct {
	Table string
	// Column holds the customer's id. Empty: customer_id.
	Column string
	// Type is the column that says what kind of record Column names, when it can
	// name others than customers.
	Type string
	// Label is what the person joining two cards sees the records called. Empty:
	// they move without a word.
	Label string
	// Where and Set replace the column for an id kept inside another value.
	Where, Set string
	// Before makes room for the rows: it runs first, one statement at a time.
	Before []string
	// Blockers are conditions under which the two cards cannot be joined.
	Blockers []CustomerBlocker
	// Stays is why the rows stay with the card that was joined to the other.
	Stays string
}

// CustomerBlocker is a condition on the two customers, and what to tell the
// person who wants to join them when it holds.
type CustomerBlocker struct{ When, Reason string }

// Match is the condition that finds the rows of the customer that is joined.
func (c CustomerRecords) Match() string {
	switch {
	case c.Where != "":
		return c.Where
	case c.Type != "":
		return fmt.Sprintf("lower(t.%s) = 'customer' AND t.%s = @joined", c.Type, c.ColumnName())
	}
	return fmt.Sprintf("t.%s = @joined", c.ColumnName())
}

// ColumnName is the column that holds the customer's id.
func (c CustomerRecords) ColumnName() string {
	if c.Column == "" {
		return "customer_id"
	}
	return c.Column
}

// CustomerRecords declares the columns that name a customer in the module's tables.
func (b *ManifestBuilder) CustomerRecords(records ...CustomerRecords) *ManifestBuilder {
	b.m.CustomerRecords = append(b.m.CustomerRecords, records...)
	return b
}

// WithCustomerRecords returns the manifest with the module's customer columns declared.
func (m Manifest) WithCustomerRecords(records ...CustomerRecords) Manifest {
	m.CustomerRecords = append(m.CustomerRecords[:len(m.CustomerRecords):len(m.CustomerRecords)], records...)
	return m
}

func validateManifestCustomerRecords(m Manifest) error {
	for _, c := range m.CustomerRecords {
		fail := func(problem string) error {
			return fmt.Errorf("plugin %q: customer records in %q: %s", m.ID, c.Table, problem)
		}
		if !columnPattern.MatchString(c.Table) || !columnPattern.MatchString(c.ColumnName()) || (c.Type != "" && !columnPattern.MatchString(c.Type)) {
			return fail("not a table and column name")
		}
		if (c.Where == "") != (c.Set == "") {
			return fail("Where and Set go together")
		}
		if c.Stays != "" && (c.Set != "" || len(c.Before) > 0) {
			return fail("rows that stay are not changed")
		}
		for _, b := range c.Blockers {
			if b.When == "" || b.Reason == "" {
				return fail("a blocker needs a condition and a reason")
			}
		}
	}
	return nil
}
