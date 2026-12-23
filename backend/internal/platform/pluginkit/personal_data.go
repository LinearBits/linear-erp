package pluginkit

import (
	"fmt"
	"regexp"
	"slices"
)

// PersonKind is whose personal data a table holds.
type PersonKind string

const (
	PersonCustomer PersonKind = "customer"
	PersonEmployee PersonKind = "employee"
)

// PersonalTable declares what a table keeps about a customer or an employee, so
// one privacy request reaches every module's records without naming its tables
// elsewhere. A table that holds data of both kinds is declared twice.
//
// Where, Blocker.Where and Set are SQL on the row alias t. $1 is the workspace,
// $2 the person's id and $3 the ids of their sign-in accounts. They are written
// by the module and never built from input.
type PersonalTable struct {
	Table string
	Of    PersonKind
	// Label is what the privacy page calls these records.
	Label string
	// Person marks the table whose row is the person. Its first name column is
	// how they are called.
	Person bool
	// Where finds the person's rows. Empty: the customer_id or employee_id column.
	Where string
	// Account marks sign-in accounts: their ids are $3 everywhere else. It is
	// matched without $3.
	Account bool
	// Names are the columns that hold the person's name. They get the company's
	// replacement name.
	Names []string
	// Clear are the columns that are emptied.
	Clear []string
	// Set are columns that need something else than an empty value.
	Set map[string]string
	// Document is the date column of a record the law makes the business keep as
	// it was issued. Its Names and ClearWithName stay as long after that date as
	// the company's privacy settings say.
	Document      string
	ClearWithName []string
	// Files are columns that hold the address of uploaded files. They are
	// emptied and the files removed.
	Files []string
	// StorageKeys are columns that hold the key of a file kept out of the public
	// file route. The file is removed; Set says what stands there afterwards.
	StorageKeys []string
	// OfRecords marks a table whose rows hang on other records by entity_type
	// and entity_id: files, emails. Those on a person's records are the person's,
	// and those on a Document stay as long as the name on it.
	OfRecords bool
	// RecordHistory are the names under which the history of the record such a
	// row hangs on also keeps what is in it.
	RecordHistory []string
	// Record and RecordColumn do the same for a table that hangs on one kind of
	// record, which may be another module's: the entity, and the column with its id.
	Record, RecordColumn string
	// Work marks the shop's own work the person did or was given: files and emails
	// kept with it are about the work and stay.
	Work bool
	// OnlyNamed marks records about something else that carry the person's name:
	// it is replaced, and the record is not part of the person's copy.
	OnlyNamed bool
	// Internal are columns a copy leaves out: the business's own notes.
	Internal []string
	// Blockers are reasons not to erase yet.
	Blockers []PersonalBlocker
}

// PersonalBlocker is a state in which a person cannot be erased. Reason is shown
// on the privacy page, with the number of rows where it holds %d.
type PersonalBlocker struct {
	Where  string
	Reason string
}

// Match is the condition that finds the person's rows on alias t.
func (p PersonalTable) Match() string {
	if p.Where != "" {
		return p.Where
	}
	if p.Person {
		return "t.id::text = $2"
	}
	return "t." + string(p.Of) + "_id = $2"
}

// PersonalColumns lists every column an erasure changes.
func (p PersonalTable) PersonalColumns() []string {
	out := slices.Concat(p.Names, p.Clear, p.ClearWithName, p.Files, p.StorageKeys)
	for name := range p.Set {
		out = append(out, name)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// MadeAlong is a table with rows its plugin makes for a new record. Where is a
// SQL condition on such a row.
type MadeAlong struct{ Table, Where string }

// MadeAlong declares the rows the module makes by itself for a new record.
func (b *ManifestBuilder) MadeAlong(tables ...MadeAlong) *ManifestBuilder {
	b.m.MadeAlong = append(b.m.MadeAlong, tables...)
	return b
}

// PersonalData declares the personal data in the module's tables.
func (b *ManifestBuilder) PersonalData(tables ...PersonalTable) *ManifestBuilder {
	b.m.PersonalData = append(b.m.PersonalData, tables...)
	return b
}

// WithPersonalData returns the manifest with the module's personal data declared.
func (m Manifest) WithPersonalData(tables ...PersonalTable) Manifest {
	m.PersonalData = append(m.PersonalData[:len(m.PersonalData):len(m.PersonalData)], tables...)
	return m
}

var columnPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func validateManifestPersonalData(m Manifest) error {
	for _, p := range m.PersonalData {
		fail := func(problem string) error {
			return fmt.Errorf("plugin %q: personal data in %q: %s", m.ID, p.Table, problem)
		}
		if !columnPattern.MatchString(p.Table) {
			return fail("not a table name")
		}
		if p.Of != PersonCustomer && p.Of != PersonEmployee {
			return fail("say whose data it is")
		}
		if p.Label == "" {
			return fail("a label is required")
		}
		columns := append(p.PersonalColumns(), p.Internal...)
		if p.Document != "" {
			columns = append(columns, p.Document)
		}
		for _, column := range columns {
			if !columnPattern.MatchString(column) {
				return fail(fmt.Sprintf("%q is not a column name", column))
			}
		}
		if p.Person && len(p.Names) == 0 {
			return fail("the person needs a name column")
		}
		for _, column := range p.StorageKeys {
			if p.Set[column] == "" {
				return fail("say what stands in " + column + " once the file is gone")
			}
		}
		if (p.Record == "") != (p.RecordColumn == "") || (p.Record != "" && p.Where != "") {
			return fail("name the record and the column with its id, and no other condition")
		}
		if p.OfRecords && (p.Where != "" || p.Document != "" || p.Person || p.OnlyNamed) {
			return fail("rows of other records are found and kept by those records")
		}
		if p.Document == "" && len(p.ClearWithName) > 0 {
			return fail("ClearWithName needs a Document date")
		}
		for _, blocker := range p.Blockers {
			if blocker.Where == "" || blocker.Reason == "" {
				return fail("a blocker needs a condition and a reason")
			}
		}
	}
	return nil
}
