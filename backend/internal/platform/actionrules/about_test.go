package actionrules

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

func init() {
	for _, def := range []entityregistry.EntityDefinition{
		{Name: "salesorder", TableName: "sales_orders", AllowedStatuses: []string{"draft", "confirmed", "voided"}},
		{Name: "Customer", TableName: "customers"},
		{Name: "CustomerSegment", TableName: "customer_segments"},
		{Name: "StockTransfer", TableName: "stock_transfers"},
		{Name: "ServerJob", TableName: "server_jobs", Internal: true},
	} {
		entityregistry.Register(def)
		entitypolicy.Register(def.Name, entitypolicy.Behavior{TenantScoped: true, CompanyScoped: true})
	}
}

func on(resource, action string) functions.RegistryOption {
	return functions.WithPermission(resource, action)
}

func nothing[T any](context.Context, T) (any, error) { return nil, nil }

func loosely(context.Context, json.RawMessage) (any, error) { return nil, nil }

type byID struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

func TestWhichRecordAnActionIsAbout(t *testing.T) {
	r := functions.NewRegistry()
	functions.RegisterTyped(r, "approveOrder", nothing[byID], on("SalesOrder", "approve"))
	functions.RegisterTyped(r, "shipOrder", nothing[struct {
		SalesOrderID string `json:"sales_order_id"`
		CustomerID   string `json:"customer_id"`
	}], on("salesorder", "edit"))
	functions.RegisterTyped(r, "refreshSegment", nothing[struct {
		SegmentID string `json:"segment_id"`
	}], on("CustomerSegment", "edit"))
	functions.RegisterTyped(r, "createOrder", nothing[struct {
		CustomerID string `json:"customer_id"`
	}], on("SalesOrder", "create"))
	functions.RegisterTyped(r, "collectOrder", nothing[struct {
		LayawayID string `json:"layaway_id"`
	}], on("pos", "edit"), functions.WithRecord("SalesOrder", "layaway_id"))
	functions.RegisterTyped(r, "copyOrder", nothing[byID], on("SalesOrder", "create"), functions.WithoutRecord())
	functions.RegisterTyped(r, "receiveTransfer", nothing[struct {
		TransferID string `json:"transfer_id"`
		Action     string `json:"action"`
		Note       string `json:"note"`
	}], on("stocklevel", "edit"), functions.WithLifecycle(functions.Lifecycle{
		Entity: "StockTransfer", IDKey: "transfer_id", ReasonKey: "note", ActionKey: "action", Actions: []string{"receive", "refuse"},
	}))
	r.RegisterFunc("saveOrder", loosely, on("SalesOrder", "edit"))
	r.RegisterFunc("voidSaleQuickly", loosely, on("pos", "edit"), functions.WithRecord("SalesOrder", "sale_id"))
	functions.RegisterTyped(r, "runJob", nothing[byID], on("ServerJob", "edit"))
	functions.RegisterTyped(r, "listOrders", nothing[byID], on("SalesOrder", "view"), functions.WithReadOnly())
	functions.RegisterTyped(r, "saveModuleSettings", nothing[byID], on("SalesOrder", "edit"))

	for name, want := range map[string]struct {
		entity, id string
		loose      bool
	}{
		"approveOrder":    {"SalesOrder", "id", false},
		"shipOrder":       {"SalesOrder", "sales_order_id", false},
		"refreshSegment":  {"CustomerSegment", "segment_id", false},
		"createOrder":     {"SalesOrder", "", false},
		"copyOrder":       {"", "", false},
		"collectOrder":    {"SalesOrder", "layaway_id", false},
		"receiveTransfer": {"StockTransfer", "transfer_id", false},
		"saveOrder":       {"SalesOrder", "id", true},
		"voidSaleQuickly": {"SalesOrder", "sale_id", true},
		"runJob":          {"", "id", false},
	} {
		about, ok := About(r, name)
		if !ok || about.Entity != want.entity || about.ID != want.id || about.Loose != want.loose {
			t.Errorf("%s is about %q by %q (loose %v, %v), want %+v", name, about.Entity, about.ID, about.Loose, ok, want)
		}
		if entity, _ := Entity(r, name); entity != want.entity {
			t.Errorf("%s stands with the actions of %q, want %q", name, entity, want.entity)
		}
	}
	for _, name := range []string{"listOrders", "saveModuleSettings", "noSuchFunction"} {
		if _, ok := About(r, name); ok {
			t.Errorf("a rule can stand before %s", name)
		}
	}
	if about, _ := About(r, "receiveTransfer"); len(about.Request) != 3 || !slices.Equal(about.Request[1].Options, []string{"receive", "refuse"}) {
		t.Errorf("the action word of a transfer is one of its own words: %+v", about.Request)
	}
}

func TestWhatAnActionIsAskedWith(t *testing.T) {
	r := functions.NewRegistry()
	functions.RegisterTyped(r, "takePayment", nothing[struct {
		ID         string           `json:"id"`
		CustomerID *string          `json:"customer_id"`
		Amount     decimal.Decimal  `json:"amount"`
		Tip        *decimal.Decimal `json:"tip"`
		Count      int              `json:"count"`
		Partial    *bool            `json:"partial"`
		At         time.Time        `json:"at"`
		Lines      []byID           `json:"lines"`
		PIN        string           `json:"manager_pin"`
		Token      string           `json:"approval_token"`
	}], on("SalesOrder", "edit"))
	about, _ := About(r, "takePayment")
	kinds := map[string]recordfields.Kind{}
	for _, field := range about.Request {
		kinds[field.Name] = field.Kind
	}
	for name, want := range map[string]recordfields.Kind{
		"id": recordfields.Record, "customer_id": recordfields.Record, "amount": recordfields.Number, "tip": recordfields.Number,
		"count": recordfields.Number, "partial": recordfields.YesNo, "at": recordfields.DateTime, "lines": recordfields.Data,
	} {
		if kinds[name] != want {
			t.Errorf("%s is %q, want %q", name, kinds[name], want)
		}
	}
	for _, name := range []string{"manager_pin", "approval_token"} {
		if _, listed := kinds[name]; listed || about.Takes(name) {
			t.Errorf("a rule can read or fill in %s", name)
		}
	}
	if about.Takes("id") || !about.Takes("customer_id") || about.Takes("missing") {
		t.Error("a rule fills in what the action takes, and never which record it is about")
	}
	customer, _ := recordfields.Find(about.Request, "customer_id")
	if customer.Record != "Customer" || customer.Label != "Customer" {
		t.Errorf("customer_id is %+v", customer)
	}
}
