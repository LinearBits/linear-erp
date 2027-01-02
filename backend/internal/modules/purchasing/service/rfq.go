package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// RFQ statuses: a draft is edited and sent to suppliers; quotations are
// logged against a draft or sent RFQ; awardRfq awards one quotation and
// raises the purchase order. Awarded and cancelled RFQs are final.
const (
	rfqDraft     = "draft"
	rfqSent      = "sent"
	rfqAwarded   = "awarded"
	rfqCancelled = "cancelled"

	quotationReceived = "received"
	quotationAwarded  = "awarded"
	quotationRejected = "rejected"

	rfqMaxSuppliers = 50
	rfqMaxLineItems = 200
)

// rfqLine is one product an RFQ asks prices for.
type rfqLine struct {
	ProductID   string  `json:"product_id"`
	VariantID   string  `json:"product_variant_id,omitempty"`
	Description string  `json:"description,omitempty"`
	Quantity    float64 `json:"quantity"`
}

type rfqProductKey struct {
	productID string
	variantID string
}

func (l rfqLine) key() rfqProductKey {
	return rfqProductKey{productID: l.ProductID, variantID: l.VariantID}
}

func rfqQuantityFitsOrder(quantity float64) bool {
	// Purchase-order received_quantity is numeric(14,4), narrower than quantity.
	return quantity > 0 && validate.NumericFitsScale(quantity, 10, 4)
}

// rfqHooks keeps RFQs and their quotations consistent: numbers, suppliers and
// quotation totals are set on the server, quotations price every RFQ line,
// and awarding is only done by awardRfq.
type rfqHooks struct {
	deps pluginkit.ServiceDeps
	port plugincaps.CRUDPort
}

// decodeLines reads a jsonb list field (as sent, or as stored).
func decodeLines[T any](raw any, field string) ([]T, error) {
	var lines []T
	if raw == nil {
		return lines, nil
	}
	var encoded []byte
	var err error
	switch value := raw.(type) {
	case string:
		encoded = []byte(value)
	case json.RawMessage:
		encoded = value
	default:
		encoded, err = json.Marshal(raw)
	}
	if err != nil || json.Unmarshal(encoded, &lines) != nil || strings.TrimSpace(string(encoded)) == "null" {
		return nil, apperr.Validation(field + " must be a list")
	}
	return lines, nil
}

func storeLines[T any](data map[string]any, lines []T) error {
	rows, err := conv.ToMaps(lines)
	if err != nil {
		return err
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	data["items"] = rows
	return nil
}

func (h rfqHooks) normalizeRFQLines(ctx context.Context, data map[string]any) error {
	lines, err := decodeLines[rfqLine](data["items"], "items")
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return apperr.Validation("an RFQ needs at least one line")
	}
	if len(lines) > rfqMaxLineItems {
		return apperr.Validation(fmt.Sprintf("an RFQ has at most %d lines", rfqMaxLineItems))
	}
	seen := map[rfqProductKey]bool{}
	items := make([]map[string]any, 0, len(lines))
	for i := range lines {
		l := &lines[i]
		l.ProductID, l.VariantID, l.Description = strings.TrimSpace(l.ProductID), strings.TrimSpace(l.VariantID), strings.TrimSpace(l.Description)
		if l.ProductID == "" || !rfqQuantityFitsOrder(l.Quantity) {
			return apperr.Validation(fmt.Sprintf("line %d needs a product and a positive quantity fitting numeric(14,4)", i+1))
		}
		if seen[l.key()] {
			return apperr.Validation(fmt.Sprintf("line %d repeats a product; combine the quantities", i+1))
		}
		seen[l.key()] = true
		items = append(items, map[string]any{
			"product_id": l.ProductID, "product_variant_id": l.VariantID, "description": l.Description,
		})
	}
	if err := requireOrderableProducts(ctx, h.port, items); err != nil {
		return err
	}
	for i, item := range items {
		lines[i].Description = conv.AsString(item["description"])
	}
	return storeLines(data, lines)
}

// normalizeSuppliers checks that every newly invited supplier is active.
// Those already on the RFQ (invited, nil for a new one) stay as they are.
func (h rfqHooks) normalizeSuppliers(ctx context.Context, data map[string]any, invited any) error {
	ids, err := decodeLines[string](data["supplier_ids"], "supplier_ids")
	if err != nil {
		return err
	}
	kept, err := decodeLines[string](invited, "supplier_ids")
	if err != nil {
		return err
	}
	if len(ids) > rfqMaxSuppliers {
		return apperr.Validation(fmt.Sprintf("an RFQ invites at most %d suppliers", rfqMaxSuppliers))
	}
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		if !containsString(kept, id) {
			if _, err := h.activeVendor(ctx, id); err != nil {
				return err
			}
		}
		seen[id] = true
		out = append(out, id)
	}
	data["supplier_ids"] = out
	return nil
}

func (h rfqHooks) activeVendor(ctx context.Context, id string) (*plugincaps.VendorInfo, error) {
	vendors, err := pluginkit.ResolveCapability(ctx, h.deps.Registry, pluginkit.VendorLookupCapability)
	if err != nil {
		return nil, err
	}
	v, err := vendors.GetVendor(ctx, id)
	if apperr.IsNotFound(err) || (err == nil && v == nil) {
		return nil, apperr.Validation("supplier " + id + " does not exist")
	}
	if err != nil {
		return nil, err
	}
	if !v.Active {
		return nil, apperr.Validation("supplier " + v.Name + " is not active")
	}
	return v, nil
}

func requireInvitedRFQSupplier(rfq map[string]any, supplierID string) error {
	invited, err := decodeLines[string](rfq["supplier_ids"], "supplier_ids")
	if err != nil {
		return err
	}
	if len(invited) > 0 && !containsString(invited, supplierID) {
		return apperr.Validation("the supplier was not invited to this RFQ")
	}
	return nil
}

func (h rfqHooks) normalizeRFQCreate(ctx context.Context, data map[string]any) error {
	delete(data, "awarded_quotation_id")
	delete(data, "awarded_supplier_id")
	if strings.TrimSpace(conv.AsString(data["title"])) == "" {
		return apperr.Validation("an RFQ needs a title")
	}
	status := conv.AsString(data["status"])
	if status == "" {
		status = rfqDraft
	}
	if status != rfqDraft && status != rfqSent {
		return apperr.Validation("a new RFQ is a draft or sent")
	}
	data["status"] = status
	if err := h.normalizeRFQLines(ctx, data); err != nil {
		return err
	}
	if err := h.normalizeSuppliers(ctx, data, nil); err != nil {
		return err
	}
	resolved, err := tenant.ResolveScope(ctx, conv.AsString(data["tenant_id"]), conv.AsString(data["company_id"]))
	if err != nil {
		return err
	}
	number, err := docnumber.NextFormatted(ctx, h.deps.DB, resolved.TenantID, resolved.CompanyID, "rfq", "RFQ")
	if err != nil {
		return err
	}
	data["rfq_number"] = number
	currency, err := rfqCurrency(ctx, h.port, resolved.CompanyID, data["currency"])
	if err != nil {
		return err
	}
	data["currency"] = currency
	return nil
}

// rfqCurrency is the currency an RFQ is quoted and awarded in: the one it
// names, else the company's. Its quotes take it, and so does the purchase
// order its award raises, so the prices and the order agree.
func rfqCurrency(ctx context.Context, port plugincaps.CRUDPort, companyID string, raw any) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(conv.AsString(raw)))
	if code == "" {
		return plugincaps.CompanyCurrency(ctx, port, companyID)
	}
	if len(code) != 3 || strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return "", apperr.Validation("currency must be a three-letter code")
	}
	return code, nil
}

func (h rfqHooks) normalizeRFQUpdate(ctx context.Context, id string, patch map[string]any) error {
	delete(patch, "awarded_quotation_id")
	delete(patch, "awarded_supplier_id")
	current, err := h.lockRFQ(ctx, id)
	if err != nil {
		return err
	}
	if number, supplied := patch["rfq_number"]; supplied && conv.AsString(number) != conv.AsString(current["rfq_number"]) {
		return apperr.Validation("rfq_number is server-assigned and cannot be changed")
	}
	status := conv.AsString(current["status"])
	if status == rfqAwarded || status == rfqCancelled {
		return apperr.Validation("an " + status + " RFQ cannot change")
	}
	if next, ok := patch["status"]; ok {
		switch conv.AsString(next) {
		case status, rfqSent, rfqCancelled:
		case rfqDraft:
			if status != rfqDraft {
				return apperr.Validation("a sent RFQ cannot go back to draft")
			}
		default:
			return apperr.Validation("award an RFQ with awardRfq")
		}
	}
	_, changingItems := patch["items"]
	if changingItems {
		// A client sending a saved RFQ back repeats its lines: unchanged lines are
		// dropped, not refused on sent or already-quoted draft RFQs.
		if len(entitypolicy.ChangedFields(current, patch, []string{"items"})) == 0 {
			delete(patch, "items")
			changingItems = false
		} else if status != rfqDraft {
			return apperr.Validation("the lines of a sent RFQ cannot change")
		}
	}
	currency, hasCurrency := patch["currency"]
	if hasCurrency {
		code, err := rfqCurrency(ctx, h.port, conv.AsString(current["company_id"]), currency)
		if err != nil {
			return err
		}
		patch["currency"], currency = code, code
	}
	changingCurrency := hasCurrency && conv.AsString(currency) != conv.AsString(current["currency"])
	if changingCurrency && status != rfqDraft {
		return apperr.Validation("the currency of a sent RFQ cannot change")
	}
	if changingItems || changingCurrency {
		quotes, _, err := h.port.List(ctx, types.EntityVendorQuotation, map[string]any{"rfq_id": id}, 1, 0)
		if err != nil {
			return err
		}
		if len(quotes) > 0 {
			return apperr.Validation("RFQ lines and currency cannot change after a quotation is received")
		}
	}
	if changingItems {
		if err := h.normalizeRFQLines(ctx, patch); err != nil {
			return err
		}
	} else if status == rfqDraft && conv.AsString(patch["status"]) == rfqSent {
		if err := h.normalizeRFQLines(ctx, current); err != nil {
			return err
		}
	}
	if _, ok := patch["supplier_ids"]; ok {
		if err := h.normalizeSuppliers(ctx, patch, current["supplier_ids"]); err != nil {
			return err
		}
	}
	// Cancelling closes the RFQ's quotations with it: none of them can be
	// awarded any more, so none stays "received".
	if conv.AsString(patch["status"]) == rfqCancelled {
		return setRFQQuotationStatuses(ctx, h.port, id, "")
	}
	return nil
}

func (h rfqHooks) beforeRFQDelete(ctx context.Context, id string) error {
	current, err := h.lockRFQ(ctx, id)
	if err != nil {
		return err
	}
	if conv.AsString(current["status"]) != rfqDraft {
		return apperr.Validation("only a draft RFQ can be deleted; cancel it instead")
	}
	quotes, _, err := h.port.List(ctx, types.EntityVendorQuotation, map[string]any{"rfq_id": id}, 1, 0)
	if err != nil {
		return err
	}
	if len(quotes) > 0 {
		return apperr.Validation("an RFQ with quotations cannot be deleted; cancel it instead")
	}
	return nil
}

// quotationFor loads the RFQ a quotation answers and checks it still takes
// quotations.
func (h rfqHooks) lockRFQ(ctx context.Context, rfqID string) (map[string]any, error) {
	if strings.TrimSpace(rfqID) == "" {
		return nil, apperr.Validation("rfq_id is required")
	}
	rows, _, err := h.port.ListForUpdate(ctx, types.EntityRFQ, map[string]any{"id": rfqID}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("rfq", rfqID)
	}
	return rows[0], nil
}

func (h rfqHooks) openRFQ(ctx context.Context, rfqID string) (map[string]any, error) {
	rfq, err := h.lockRFQ(ctx, rfqID)
	if err != nil {
		return nil, err
	}
	if status := conv.AsString(rfq["status"]); status != rfqDraft && status != rfqSent {
		return nil, apperr.Validation("the RFQ is " + status + " and takes no more quotations")
	}
	return rfq, nil
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// NewRFQServices builds the RFQ and vendor quotation CRUD services.
func NewRFQServices(deps pluginkit.ServiceDeps) (rfq, quotation *crud.CompositeService) {
	h := rfqHooks{deps: deps, port: deps.CRUD}
	rfqCfg := crud.EntityConfigFor(types.EntityRFQ, "purchasing")
	rfqCfg.NormalizeCreate = h.normalizeRFQCreate
	rfqCfg.NormalizeUpdate = h.normalizeRFQUpdate
	rfqCfg.BeforeDelete = h.beforeRFQDelete
	// An RFQ is created as a draft (or sent at once) and later sent or
	// cancelled through the entity API; awardRfq persists the award through
	// the raw CRUD port and publishes awarded with crud.PublishStatusChange.
	rfqCfg.EventCreated = events.RFQCreated
	rfqCfg.StatusEvents = map[string]events.Type{
		"sent":      events.RFQSent,
		"awarded":   events.RFQAwarded,
		"cancelled": events.RFQCancelled,
	}
	qCfg := crud.EntityConfigFor(types.EntityVendorQuotation, "purchasing")
	qCfg.NormalizeCreate = h.normalizeQuotationCreate
	qCfg.NormalizeUpdate = h.normalizeQuotationUpdate
	qCfg.BeforeDelete = h.beforeQuotationDelete
	// A quotation is logged as received; awardRfq moves it to awarded or
	// rejected through the raw port and publishes the move (entity.status_changed).
	qCfg.EventCreated = events.VendorQuotationReceived
	return crud.NewCompositeServiceFromDeps(rfqCfg, deps), crud.NewCompositeServiceFromDeps(qCfg, deps)
}
