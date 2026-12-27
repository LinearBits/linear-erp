// Package callscope holds a function call to the record rules an administrator
// set on the caller's roles: chosen branches, or only their own records. A
// permission opens a function; this keeps it on the records and branches the
// roles that give that permission cover.
package callscope

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Records reads one record of the caller's tenant and company.
type Records interface {
	Get(ctx context.Context, entity, id string) (map[string]any, error)
}

// find is the record, or nil when there is none: the function reports that.
func find(ctx context.Context, records Records, entity, id string) (map[string]any, error) {
	row, err := records.Get(ctx, entity, id)
	if apperr.HTTPStatus(err) == http.StatusNotFound {
		return nil, nil
	}
	return row, err
}

const (
	msgOtherBranch  = "Your role does not cover this branch."
	msgChooseBranch = "Choose one of your branches first."
	msgNoBranch     = "Your role is limited to chosen branches, and none is chosen yet. Ask an administrator."
	msgWholeCompany = "This covers the whole company, and your role covers some of its branches only."
	msgOutside      = "record outside data scope"
)

// recordKeys are the payload fields that name a record of the permission's
// own kind, for the functions that do not describe it as a lifecycle.
var recordKeys = map[string]map[string]string{
	"customer":      {"id": "Customer", "customer_id": "Customer"},
	"forecastmodel": {"id": "ForecastModel"},
	"invoice": {
		"invoice_id": "Invoice", "bill_id": "Invoice", "credit_note_id": "CreditNote", "purchase_order_id": "PurchaseOrder",
		"customer_id": "Customer",
	},
	"landedcost": {"id": "LandedCost", "goods_receipt_id": "GoodsReceipt"},
	"payment": {
		"payment_id": "Payment", "invoice_id": "Invoice", "customer_id": "Customer",
		"sales_order_id": "SalesOrder", "quotation_id": "Quotation",
	},
	"pos": {
		"ticket_id": "POSKitchenTicket", "ticket_ids": "POSKitchenTicket",
		"sales_order_id": "SalesOrder", "quotation_id": "Quotation",
	},
	"purchaseorder": {"purchase_order_id": "PurchaseOrder", "purchase_order_ids": "PurchaseOrder", "receipt_id": "GoodsReceipt"},
	"quotation":     {"quotation_id": "Quotation"},
	"return":        {"return_id": "Return"},
	"rmarequest":    {"id": "RmaRequest", "sale_id": "Sale", "invoice_id": "Invoice"},
	"sale":          {"sale_id": "Sale", "payment_id": "Payment"},
	"salesorder":    {"sales_order_id": "SalesOrder", "quotation_id": "Quotation"},
	"salesdelivery": {"sales_order_id": "SalesOrder", "delivery_id": "SalesDelivery"},
	"stockcount":    {"stock_count_id": "StockCount"},
}

// recordOwners are the records that carry no branch of their own but belong to
// one that does: whoever may not reach the owner may not act on them.
var recordOwners = map[string]struct{ key, entity string }{
	"LandedCost": {"goods_receipt_id", "GoodsReceipt"},
}

// Guard returns the check every function call passes (functions.CallGuard).
func Guard(records Records) functions.CallGuard {
	return func(ctx context.Context, call functions.Call) (json.RawMessage, error) {
		resource, action := call.Permission.Resource, authcore.NormalizeAction(call.Permission.Action)
		if call.Permission.AllowAll || resource == "" || !authcore.NarrowedByRole(ctx, resource, action) {
			return call.Payload, nil
		}
		payload, err := Decode(call.Payload)
		if err != nil {
			return nil, err
		}
		if err := checkRecords(ctx, records, call, action, payload); err != nil {
			return nil, err
		}
		branches, limited := authcore.BranchLimit(ctx, resource, action)
		if !limited {
			return call.Payload, nil
		}
		if err := checkPlaces(ctx, records, payload, branches); err != nil {
			return nil, err
		}
		return completeBranch(call, payload, branches)
	}
}

// completeBranch applies the function's own rule for a caller held to some
// branches: the only branch they have is filled in, several have to be chosen
// from, and what is about the whole company is refused.
func completeBranch(call functions.Call, payload map[string]any, branches []string) (json.RawMessage, error) {
	switch call.Branches {
	case functions.BranchRuleWholeCompany:
		return nil, apperr.Forbidden(msgWholeCompany)
	case functions.BranchRuleChoice:
		if text(payload["warehouse_id"]) != "" || text(payload["register_id"]) != "" {
			return call.Payload, nil
		}
		switch len(branches) {
		case 0:
			return nil, apperr.Forbidden(msgNoBranch)
		case 1:
			return withWarehouse(call.Payload, branches[0])
		}
		return nil, apperr.Validation(msgChooseBranch)
	}
	return call.Payload, nil
}

// checkPlaces refuses a call that names a branch, a register or a till session
// outside branches, wherever in the payload it does. Goods may be sent from
// one of the caller's branches to any other.
func checkPlaces(ctx context.Context, records Records, node any, branches []string) error {
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			if err := checkPlaces(ctx, records, item, branches); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, value := range v {
			if err := checkPlace(ctx, records, v, key, value, branches); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkPlace(ctx context.Context, records Records, in map[string]any, key string, value any, branches []string) error {
	var outside func(id string) (bool, error)
	otherBranch := func(id string) (bool, error) { return !slices.Contains(branches, id), nil }
	switch key {
	case "warehouse_id", "from_warehouse_id", "default_warehouse_id", "stock_warehouse_id", "warehouse_ids":
		outside = otherBranch
	case "to_warehouse_id":
		if text(in["from_warehouse_id"]) != "" {
			return nil
		}
		outside = otherBranch
	case "register_id", "register_ids":
		outside = func(id string) (bool, error) { return !registerWithin(ctx, id, branches), nil }
	case "session_id":
		outside = func(id string) (bool, error) {
			session, err := find(ctx, records, "CashierSession", id)
			return session != nil && !registerWithin(ctx, text(session["register_id"]), branches), err
		}
	default:
		return checkPlaces(ctx, records, value, branches)
	}
	for _, id := range texts(value) {
		switch out, err := outside(id); {
		case err != nil:
			return err
		case out:
			return apperr.Forbidden(msgOtherBranch)
		}
	}
	return nil
}

func registerWithin(ctx context.Context, registerID string, branches []string) bool {
	scope := tenant.FromContext(ctx)
	warehouseID, known := authcore.RegisterBranch(ctx, scope.TenantID, scope.CompanyID, registerID)
	return known && slices.Contains(branches, warehouseID)
}

// checkRecords refuses a call on a record outside the caller's record scope.
// A record that does not exist is left to the function to report.
func checkRecords(ctx context.Context, records Records, call functions.Call, action authcore.Action, payload map[string]any) error {
	keys := map[string]string{}
	for key, entity := range recordKeys[entitypolicy.NormalizeEntity(call.Permission.Resource)] {
		keys[key] = entity
	}
	if call.Record != nil {
		keys[call.Record.IDKey] = call.Record.Entity
	}
	if strings.EqualFold(text(payload["entity_type"]), "customer") {
		keys["entity_id"] = "Customer"
	}
	ctx = plugincaps.WithRecordAction(ctx, string(action))
	for key, entity := range keys {
		for _, id := range texts(payload[key]) {
			row, err := find(ctx, records, entity, id)
			if err != nil {
				return err
			}
			if owner, belongs := recordOwners[entity]; belongs && row != nil {
				entity = owner.entity
				if row, err = find(ctx, records, entity, text(row[owner.key])); err != nil {
					return err
				}
			}
			if row != nil && !authcore.PassesDataScope(ctx, entity, row) {
				return apperr.Forbidden(msgOutside)
			}
		}
	}
	return nil
}

// Decode reads a call's payload with every field name in the one spelling the
// checks look for (PlainName): a function's own decoding matches names in any
// case, so a name spelled otherwise must not pass unseen. The same name twice
// is refused, since which of the two counts is not certain.
func Decode(raw json.RawMessage) (map[string]any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return map[string]any{}, nil
	}
	var node any
	if err := json.Unmarshal(raw, &node); err != nil {
		return nil, apperr.BadRequest("invalid request body")
	}
	named, ok := plainNames(node)
	if !ok {
		return nil, apperr.BadRequest("the same field is given twice")
	}
	payload, _ := named.(map[string]any)
	return payload, nil
}

func plainNames(node any) (any, bool) {
	switch v := node.(type) {
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			named, ok := plainNames(item)
			if !ok {
				return nil, false
			}
			out[i] = named
		}
		return out, true
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, value := range v {
			named, ok := plainNames(value)
			if !ok {
				return nil, false
			}
			key = PlainName(key)
			if _, twice := out[key]; twice {
				return nil, false
			}
			out[key] = named
		}
		return out, true
	}
	return node, true
}

// PlainName folds a name the way encoding/json does (the first rune of each
// case-folding orbit, so the long s counts as s), then lowers it.
func PlainName(name string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		for {
			next := unicode.SimpleFold(r)
			if next <= r {
				return next
			}
			r = next
		}
	}, name))
}

// withWarehouse adds the branch to the payload, keeping the rest as it came.
func withWarehouse(raw json.RawMessage, warehouseID string) (json.RawMessage, error) {
	return Fill(raw, map[string]any{"warehouse_id": warehouseID})
}

// Fill sets fields of a payload in place of whatever it names under them, in
// any spelling, and keeps the rest as it came. An object joins the one the
// payload has: filling in the country of an address keeps its street.
func Fill(raw json.RawMessage, fields map[string]any) (json.RawMessage, error) {
	payload := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &payload); err != nil || payload == nil {
			payload = map[string]json.RawMessage{}
		}
	}
	for name, value := range fields {
		var held json.RawMessage
		for key, there := range payload {
			if PlainName(key) == PlainName(name) {
				held = there
				delete(payload, key)
			}
		}
		var encoded json.RawMessage
		var err error
		if inside, ok := value.(map[string]any); ok {
			encoded, err = Fill(held, inside)
		} else {
			encoded, err = json.Marshal(value)
		}
		if err != nil {
			return nil, err
		}
		payload[name] = encoded
	}
	return json.Marshal(payload)
}

func text(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func texts(v any) []string {
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if id := text(item); id != "" {
			out = append(out, id)
		}
	}
	return out
}
