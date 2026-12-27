package callscope

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type fakeRecords map[string]map[string]any

func (f fakeRecords) Get(_ context.Context, entity, id string) (map[string]any, error) {
	if id == "broken" {
		return nil, apperr.ServiceUnavailable("database is down")
	}
	if row, ok := f[entity+"/"+id]; ok {
		return row, nil
	}
	return nil, apperr.NotFoundMsg("not found")
}

type registers map[string]string

func (r registers) RegisterWarehouse(_ context.Context, _, _, registerID string) (string, bool, error) {
	warehouseID, ok := r[registerID]
	return warehouseID, ok, nil
}

func (r registers) RegistersIn(_ context.Context, _, _ string, warehouses []string) ([]string, error) {
	var out []string
	for register, warehouse := range r {
		if slices.Contains(warehouses, warehouse) {
			out = append(out, register)
		}
	}
	return out, nil
}

func useRegisters(t *testing.T) {
	t.Helper()
	authcore.SetBranchRegisters(func(context.Context) (plugincaps.POSRegistersPort, error) {
		return registers{"till-a": "branch-a", "till-b": "branch-b"}, nil
	})
	t.Cleanup(func() { authcore.SetBranchRegisters(nil) })
}

func as(role string, branches ...string) context.Context {
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: role}
	scope.Held = tenant.Held(branches, nil)
	return tenant.WithScope(context.Background(), scope)
}

var stored = fakeRecords{
	"StockTransfer/from-a":     {"id": "from-a", "company_id": "c1", "tenant_id": "t1", "from_warehouse_id": "branch-a", "to_warehouse_id": "branch-b"},
	"StockTransfer/b-to-c":     {"id": "b-to-c", "company_id": "c1", "tenant_id": "t1", "from_warehouse_id": "branch-b", "to_warehouse_id": "branch-c"},
	"CashierSession/session-a": {"id": "session-a", "register_id": "till-a"},
	"CashierSession/session-b": {"id": "session-b", "register_id": "till-b"},
	"Invoice/invoice-b":        {"id": "invoice-b", "company_id": "c1", "tenant_id": "t1", "warehouse_id": "branch-b"},
}

func call(resource, action, payload string) functions.Call {
	return functions.Call{
		Name: "fn", Permission: functions.Permission{Resource: resource, Action: action}, Payload: json.RawMessage(payload),
	}
}

func TestABranchLimitedCallerStaysInTheirBranches(t *testing.T) {
	useRegisters(t)
	manager := as("manager", "branch-a")
	transfer := func(id string) functions.Call {
		c := call("stocktransfer", "edit", `{"transfer_id":"`+id+`"}`)
		c.Record = &functions.LifecycleFunction{Entity: "StockTransfer", IDKey: "transfer_id"}
		return c
	}
	cases := map[string]struct {
		call functions.Call
		want int
	}{
		"their branch":                       {call("stocklevel", "edit", `{"warehouse_id":"branch-a"}`), 0},
		"another branch":                     {call("stocklevel", "edit", `{"warehouse_id":"branch-b"}`), http.StatusForbidden},
		"another branch, padded":             {call("stocklevel", "edit", `{"warehouse_id":" branch-b "}`), http.StatusForbidden},
		"another branch, other case":         {call("stocklevel", "edit", `{"Warehouse_ID":"branch-b"}`), http.StatusForbidden},
		"another branch, long s":             {call("stocklevel", "edit", `{"warehou\u017fe_id":"branch-b"}`), http.StatusForbidden},
		"named twice":                        {call("stocklevel", "edit", `{"warehouse_id":"branch-a","WAREHOUSE_ID":"branch-b"}`), http.StatusBadRequest},
		"another branch on a line":           {call("sale", "create", `{"items":[{"warehouse_id":"branch-a"},{"warehouse_id":"branch-b"}]}`), http.StatusForbidden},
		"one of several branches is another": {call("stocklevel", "view", `{"warehouse_ids":["branch-a","branch-b"]}`), http.StatusForbidden},
		"goods sent to another branch":       {call("stocktransfer", "create", `{"from_warehouse_id":"branch-a","to_warehouse_id":"branch-b"}`), 0},
		"goods taken from another branch":    {call("stocktransfer", "create", `{"from_warehouse_id":"branch-b","to_warehouse_id":"branch-a"}`), http.StatusForbidden},
		"goods to another branch, no source": {call("stocktransfer", "create", `{"to_warehouse_id":"branch-b"}`), http.StatusForbidden},
		"their till":                         {call("cashiersession", "create", `{"register_id":"till-a"}`), 0},
		"another branch's till":              {call("cashiersession", "create", `{"register_id":"till-b"}`), http.StatusForbidden},
		"a till nobody knows":                {call("cashiersession", "create", `{"register_id":"till-z"}`), http.StatusForbidden},
		"their till session":                 {call("sale", "create", `{"session_id":"session-a"}`), 0},
		"another branch's till session":      {call("sale", "create", `{"session_id":"session-b"}`), http.StatusForbidden},
		"a session that is not a till's":     {call("sale", "create", `{"session_id":"unknown"}`), 0},
		"a session that cannot be read":      {call("sale", "create", `{"session_id":"broken"}`), http.StatusServiceUnavailable},
		"a transfer of theirs":               {transfer("from-a"), 0},
		"a transfer between other branches":  {transfer("b-to-c"), http.StatusForbidden},
		"a transfer that does not exist":     {transfer("gone"), 0},
		"another branch's invoice":           {call("invoice", "edit", `{"invoice_id":"invoice-b"}`), http.StatusForbidden},
		"no payload":                         {call("stocklevel", "view", ``), 0},
		"not an object":                      {call("stocklevel", "view", `[1]`), 0},
	}
	for name, tc := range cases {
		payload, err := Guard(stored)(manager, tc.call)
		if got := apperr.HTTPStatus(err); (tc.want == 0) != (err == nil) || (tc.want != 0 && got != tc.want) {
			t.Errorf("%s: err = %v, want status %d", name, err, tc.want)
		}
		if err == nil && string(payload) != string(tc.call.Payload) {
			t.Errorf("%s: the payload changed to %s", name, payload)
		}
	}
}

func TestWhoIsNotLimitedIsNotChecked(t *testing.T) {
	useRegisters(t)
	unread := fakeRecords(nil)
	for name, ctx := range map[string]context.Context{
		"a manager of the whole company": as("manager"),
		"a cashier, own records only":    as("cashier"),
		"an administrator with branches": as("tenant_admin", "branch-a"),
	} {
		c := call("sale", "view", `{"warehouse_id":"branch-b","register_id":"till-b","sale_id":"broken"}`)
		c.Branches = functions.BranchRuleWholeCompany
		if _, err := Guard(unread)(ctx, c); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestBranchRules(t *testing.T) {
	useRegisters(t)
	guard := Guard(stored)
	choice := call("stocklevel", "view", `{"limit":5}`)
	choice.Branches = functions.BranchRuleChoice

	payload, err := guard(as("manager", "branch-a"), choice)
	if err != nil || string(payload) != `{"limit":5,"warehouse_id":"branch-a"}` {
		t.Errorf("one branch: payload %s, err %v", payload, err)
	}
	if _, err := guard(as("manager", "branch-a", "branch-b"), choice); err == nil || !strings.Contains(err.Error(), msgChooseBranch) {
		t.Errorf("two branches: err = %v", err)
	}
	choice.Payload = json.RawMessage(`{"WAREHOUSE_ID":""}`)
	if payload, err := guard(as("manager", "branch-a"), choice); err != nil || string(payload) != `{"warehouse_id":"branch-a"}` {
		t.Errorf("an empty choice under another spelling: payload %s, err %v", payload, err)
	}
	company := call("stocklevel", "view", `{"warehouse_id":"branch-a"}`)
	company.Branches = functions.BranchRuleWholeCompany
	if _, err := guard(as("manager", "branch-a"), company); apperr.HTTPStatus(err) != http.StatusForbidden {
		t.Errorf("a company-wide figure: err = %v", err)
	}
}

// One role covers the whole company, the other a branch: what only the second
// allows stays in that branch.
func TestAWideRoleDoesNotWidenANarrowOne(t *testing.T) {
	useRegisters(t)
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "accountant"}
	scope.Held = tenant.Held(nil, []tenant.RoleGrant{{Role: "cashier", CompanyID: "c1", WarehouseIDs: []string{"branch-a"}}})
	ctx := tenant.WithScope(context.Background(), scope)
	if _, err := Guard(stored)(ctx, call("cashiersession", "create", `{"register_id":"till-b"}`)); err == nil {
		t.Error("the accountant role let a branch cashier open another branch's till")
	}
	if _, err := Guard(stored)(ctx, call("cashiersession", "create", `{"register_id":"till-a"}`)); err != nil {
		t.Errorf("their own branch's till: %v", err)
	}
	if _, err := Guard(stored)(ctx, call("invoice", "edit", `{"invoice_id":"invoice-b"}`)); err != nil {
		t.Errorf("the accountant role covers every branch's invoices: %v", err)
	}
}

// A company's own rule fills fields in on a request. Whatever the request said
// under the name, in any spelling, is replaced; a part of an address joins the
// rest of it.
func TestFill(t *testing.T) {
	for name, tc := range map[string]struct {
		sent   string
		fields map[string]any
		want   string
	}{
		"nothing sent":          {``, map[string]any{"method": "card"}, `{"method":"card"}`},
		"null sent":             {`null`, map[string]any{"method": "card"}, `{"method":"card"}`},
		"another spelling":      {`{"METHOD":"cash","n":1.10}`, map[string]any{"method": "card"}, `{"method":"card","n":1.10}`},
		"a part of an object":   {`{"address":{"street":"Rainbow","City":"X"}}`, map[string]any{"address": map[string]any{"city": "Amman"}}, `{"address":{"city":"Amman","street":"Rainbow"}}`},
		"an object for nothing": {`{"address":null}`, map[string]any{"address": map[string]any{"city": "Amman"}}, `{"address":{"city":"Amman"}}`},
		"an object for a text":  {`{"address":"Rainbow"}`, map[string]any{"address": map[string]any{"city": "Amman"}}, `{"address":{"city":"Amman"}}`},
	} {
		if got, err := Fill(json.RawMessage(tc.sent), tc.fields); err != nil || string(got) != tc.want {
			t.Errorf("%s: %s, %v, want %s", name, got, err, tc.want)
		}
	}
}
