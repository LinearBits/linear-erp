package recordfields

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

func init() {
	for _, def := range []entityregistry.EntityDefinition{
		{Name: "salesorder", TableName: "sales_orders", AllowedStatuses: []string{"draft", "confirmed"}},
		{Name: "taxcategory", TableName: "tax_categories"},
		{Name: "priceaccess", TableName: "price_accesses"},
		{Name: "pricenotes", TableName: "price_notes"},
		{Name: "accountingperiod", TableName: "fiscal_periods"},
		{Name: "Customer", TableName: "customers"},
		{Name: "ProductVariant", TableName: "product_variants"},
		{Name: "Vendor", TableName: "vendors"},
		{Name: "ServerJob", TableName: "server_jobs", Internal: true},
		{Name: "NoTable"},
	} {
		entityregistry.Register(def)
	}
}

// Half of the modules declare their record types in lower case, and "a
// salesorder" is nothing a person reads.
func TestSpelled(t *testing.T) {
	for entity, want := range map[string]string{
		"salesorder": "SalesOrder", "sales_order": "SalesOrder", "SalesOrder": "SalesOrder", "taxcategory": "TaxCategory",
		"priceaccess": "PriceAccess", "pricenotes": "PriceNotes", "customer": "Customer", "accountingperiod": "accountingperiod", "NoSuchType": "NoSuchType",
	} {
		if got := Spelled(entity); got != want {
			t.Errorf("Spelled(%q) = %q, want %q", entity, got, want)
		}
	}
}

func TestInside(t *testing.T) {
	for name, want := range map[string]string{"SalesOrder": "sales order", "POSCheckout": "POS checkout", "expense": "expense", "RFQ": "RFQ", "": ""} {
		if got := Inside(name); got != want {
			t.Errorf("Inside(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestConnectedRecord(t *testing.T) {
	for name, want := range map[string]string{
		"customer_id": "Customer", "billed_customer_id": "Customer", "sales_order_id": "SalesOrder", "supplier_id": "Vendor", "variant_id": "ProductVariant",
		"server_job_id": "", "external_id": "", "customer": "", "_id": "", "id": "",
	} {
		if got := ConnectedRecord(name); got != want {
			t.Errorf("%q names a %q, want %q", name, got, want)
		}
	}
}

func TestWhatAColumnIs(t *testing.T) {
	def, _ := entityregistry.Get("SalesOrder")
	for _, tc := range []struct {
		name, typed string
		parents     []string
		want        Field
	}{
		{"status", "text", nil, Field{Name: "status", Label: "Status", Kind: Text, Options: []string{"draft", "confirmed"}}},
		{"grand_total", "numeric", nil, Field{Name: "grand_total", Label: "Grand total", Kind: Number}},
		{"lines", "jsonb", nil, Field{Name: "lines", Label: "Lines", Kind: Data}},
		{"tags", "text[]", nil, Field{Name: "tags", Label: "Tags", Kind: Data}},
		{"due_date", "date", nil, Field{Name: "due_date", Label: "Due date", Kind: Date}},
		{"sent_at", "timestamp with time zone", nil, Field{Name: "sent_at", Label: "Sent at", Kind: DateTime}},
		{"customer_id", "text", nil, Field{Name: "customer_id", Label: "Customer", Kind: Record, Record: "Customer"}},
		{"buyer_id", "text", []string{"customers"}, Field{Name: "buyer_id", Label: "Buyer", Kind: Record, Record: "Customer"}},
		{"customer_id", "text", []string{"vendors"}, Field{Name: "customer_id", Label: "Customer", Kind: Record, Record: "Vendor"}},
		{"owner_id", "text", []string{"people_nobody_registered"}, Field{Name: "owner_id", Label: "Owner ID", Kind: Text}},
		{"external_id", "text", nil, Field{Name: "external_id", Label: "External ID", Kind: Text}},
	} {
		if got, ok := fieldOf(def, tc.name, tc.typed, tc.parents); !ok || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s %s %v is %+v, want %+v", tc.name, tc.typed, tc.parents, got, tc.want)
		}
	}
	for name, typed := range map[string]string{"tenant_id": "text", "company_id": "text", "password_hash": "text", "access_token": "text", "logo": "bytea", "search_vector": "tsvector", "deleted_at": "date"} {
		if field, ok := fieldOf(def, name, typed, nil); ok {
			t.Errorf("a rule can read %s: %+v", name, field)
		}
	}
}

// What a customer bought is counted from sales and invoices. The columns that
// once held it are empty, and a rule that read one would take 0 for a fact.
func TestAColumnNothingFillsIsNoField(t *testing.T) {
	customer, _ := entityregistry.Get("Customer")
	order, _ := entityregistry.Get("SalesOrder")
	if field, ok := fieldOf(customer, "total_purchases", "numeric", nil); ok {
		t.Errorf("a rule can read %+v of a customer", field)
	}
	if _, ok := fieldOf(order, "total_purchases", "numeric", nil); !ok {
		t.Error("a column of another record type is hidden too")
	}
	log := entityregistry.EntityDefinition{Name: "timelog", TableName: "time_logs"}
	if _, ok := fieldOf(log, "minutes", "numeric", nil); ok {
		t.Error("a rule can read the minutes of a time log, which only has hours")
	}
}

// columns answers the query for the fields of a table and counts how often it
// is asked.
type columns struct {
	names []string
	err   error
	asked int
}

func (c *columns) Query(context.Context, string, ...any) (pgx.Rows, error) {
	c.asked++
	if c.err != nil {
		return nil, c.err
	}
	return &columnRows{names: c.names}, nil
}

type columnRows struct {
	pgx.Rows
	names []string
	at    int
}

func (r *columnRows) Next() bool { r.at++; return r.at <= len(r.names) }
func (r *columnRows) Scan(dest ...any) error {
	*dest[0].(*string), *dest[1].(*string) = r.names[r.at-1], "text"
	return nil
}
func (*columnRows) Close()                        {}
func (*columnRows) Err() error                    { return nil }
func (*columnRows) CommandTag() pgconn.CommandTag { return pgconn.CommandTag{} }

// The fields of a type are read once, however its name is spelled. A failure
// and a table that is not there yet are asked about again.
func TestFieldsAreReadOnce(t *testing.T) {
	db := &columns{err: errors.New("connection lost")}
	reader := NewReader(db)
	if _, err := reader.Fields(context.Background(), "SalesOrder"); err == nil {
		t.Fatal("a failure passes for a type without fields")
	}
	db.err = nil
	if fields, err := reader.Fields(context.Background(), "SalesOrder"); err != nil || len(fields) != 0 {
		t.Fatalf("%v, %v", fields, err)
	}
	db.names = []string{"id", "note"}
	for _, spelling := range []string{"SalesOrder", "salesorder", "sales_order"} {
		if fields, err := reader.Fields(context.Background(), spelling); err != nil || len(fields) != 2 {
			t.Fatalf("%s: %v, %v", spelling, fields, err)
		}
	}
	if db.asked != 3 {
		t.Errorf("the table was read %d times, want 3", db.asked)
	}
	for _, name := range []string{"NoTable", "NoSuchType", ""} {
		if fields, err := reader.Fields(context.Background(), name); err != nil || fields != nil || db.asked != 3 {
			t.Errorf("%q: %v, %v after %d reads", name, fields, err, db.asked)
		}
	}
	if fields, err := (*Reader)(nil).Fields(context.Background(), "SalesOrder"); err != nil || fields != nil {
		t.Errorf("no reader: %v, %v", fields, err)
	}
}
