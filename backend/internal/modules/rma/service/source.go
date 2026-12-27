package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	rmatypes "github.com/LinearBits/linear-erp/internal/modules/rma/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const quantityEpsilon = 0.00005

type getRmaSourceRequest struct {
	ID        string `json:"id,omitempty"`
	SaleID    string `json:"sale_id,omitempty"`
	InvoiceID string `json:"invoice_id,omitempty"`
}

// rmaSource is the sale or invoice of a request, with what is left to return
// of it, and the restocking fee and outcome the return policy asks for.
type rmaSource struct {
	*plugincaps.ReturnDocument
	RestockingFeePercent float64 `json:"restocking_fee_percent"`
	Resolution           string  `json:"suggested_outcome,omitempty"`
}

// GetRmaSource reads the document a request returns goods of, or one a new
// request would.
func (s *Service) GetRmaSource(ctx context.Context, req getRmaSourceRequest) (*rmaSource, error) {
	source := plugincaps.ReturnSource{SaleID: strings.TrimSpace(req.SaleID), InvoiceID: strings.TrimSpace(req.InvoiceID)}
	out := &rmaSource{}
	skip := ""
	var terms rmaEligibilityResult
	ruled := false
	if id := strings.TrimSpace(req.ID); id != "" {
		request, err := s.deps.CRUD.Get(ctx, rmatypes.EntityRmaRequest, id)
		if err != nil {
			return nil, err
		}
		scope := tenant.FromContext(ctx)
		if request == nil || conv.AsString(request["tenant_id"]) != scope.TenantID || conv.AsString(request["company_id"]) != scope.CompanyID {
			return nil, apperr.NotFound("RMA request", id)
		}
		source, skip = requestSource(request), id
		out.RestockingFeePercent, out.Resolution = policyTerms(request)
		items, err := s.requestItems(ctx, id)
		if err != nil {
			return nil, err
		}
		if terms, ruled, err = s.askOwnRmaRule(ctx, request, items); err != nil {
			return nil, err
		}
	}
	port, err := s.salesPort(ctx)
	if err != nil {
		return nil, err
	}
	if out.ReturnDocument, err = port.ReturnDocument(ctx, source); err != nil {
		return nil, err
	}
	if ruled {
		out.RestockingFeePercent, out.Resolution = terms.restockingFeePct, terms.outcome(out.ReturnDocument)
	}
	return out, s.lessOpenRequests(ctx, out.ReturnDocument, skip)
}

// lockSource makes requests for the goods of one sale or invoice wait for each
// other, so two at once cannot both ask for its last units.
func lockSource(ctx context.Context, source plugincaps.ReturnSource) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('rma-source:' || $1::text || ':' || $2::text, 0))`,
		tenant.FromContext(ctx).TenantID, source.SaleID+source.InvoiceID)
	return err
}

// policyTerms are the fee and the outcome the return policy decided when the
// request was submitted.
func policyTerms(request map[string]any) (float64, string) {
	payload, _ := conv.JSONObject(request["raw_payload"])
	policy, _ := conv.JSONObject(payload["eligibility_policy"])
	return conv.ToFloat64(policy["restocking_fee_pct"]), conv.AsString(policy["resolution"])
}

// lessOpenRequests takes off a document's lines what other requests still ask
// to return.
func (s *Service) lessOpenRequests(ctx context.Context, doc *plugincaps.ReturnDocument, except string) error {
	filters := companyFilter(ctx, map[string]any{
		"status": map[string]any{"$in": []string{rmatypes.StatusDraft, rmatypes.StatusSubmitted, rmatypes.StatusApproved, rmatypes.StatusReceived}},
	})
	if doc.SaleID != "" {
		filters["sale_id"] = doc.SaleID
	} else {
		filters["invoice_id"] = doc.InvoiceID
	}
	requests, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, err := s.deps.CRUD.List(ctx, rmatypes.EntityRmaRequest, filters, limit, offset)
		return page, err
	})
	if err != nil {
		return fmt.Errorf("list the open return requests: %w", err)
	}
	for _, request := range requests {
		id := conv.AsString(request["id"])
		if id == except || conv.ToBool(request["archived"]) {
			continue
		}
		items, err := s.requestItems(ctx, id)
		if err != nil {
			return err
		}
		for _, item := range items {
			line, known := conv.AsFloat64(item["source_line"])
			if item["source_line"] == nil || !known || int(line) >= len(doc.Lines) {
				continue
			}
			l := &doc.Lines[int(line)]
			l.Returnable = money.Round(max(0, l.Returnable-conv.ToFloat64(item["quantity"])), money.MaxDecimals)
		}
	}
	return nil
}

type createRmaLine struct {
	Line      int     `json:"line"`
	Quantity  float64 `json:"quantity"`
	Condition string  `json:"condition,omitempty"`
}

type createRmaFromDocumentRequest struct {
	// ID is the client's own id for the request: a retry of a save whose
	// answer was lost finds what was saved.
	ID          string          `json:"id,omitempty"`
	SaleID      string          `json:"sale_id,omitempty"`
	InvoiceID   string          `json:"invoice_id,omitempty"`
	Reason      string          `json:"reason"`
	Description string          `json:"description,omitempty"`
	Priority    string          `json:"priority,omitempty"`
	Lines       []createRmaLine `json:"lines"`
}

// CreateFromDocument opens a draft request for goods of one sale or invoice.
func (s *Service) CreateFromDocument(ctx context.Context, req createRmaFromDocumentRequest) (map[string]any, error) {
	reason, err := givenReason(req.Reason, "RMA reason is required")
	if err != nil {
		return nil, err
	}
	if len(req.Lines) == 0 {
		return nil, apperr.Validation("choose at least one item to return")
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = uuid.NewString()
	} else if _, err := uuid.Parse(id); err != nil {
		return nil, apperr.Validation("id must be a UUID")
	}
	var out map[string]any
	err = s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		saved, _, err := s.deps.CRUD.List(txCtx, rmatypes.EntityRmaRequest, companyFilter(txCtx, map[string]any{"id": id}), 1, 0)
		if err != nil {
			return err
		}
		if len(saved) > 0 {
			out = saved[0]
			return nil
		}
		source := getRmaSourceRequest{SaleID: strings.TrimSpace(req.SaleID), InvoiceID: strings.TrimSpace(req.InvoiceID)}
		if err := lockSource(txCtx, plugincaps.ReturnSource{SaleID: source.SaleID, InvoiceID: source.InvoiceID}); err != nil {
			return err
		}
		doc, err := s.GetRmaSource(txCtx, source)
		if err != nil {
			return err
		}
		seen := map[int]bool{}
		for _, l := range req.Lines {
			if l.Line < 0 || l.Line >= len(doc.Lines) {
				return apperr.Validation(fmt.Sprintf("line %d is not on %s; reload the page and try again", l.Line+1, doc.Number))
			}
			sold := doc.Lines[l.Line]
			if seen[l.Line] {
				return apperr.Validation(sold.Name + " is listed twice")
			}
			seen[l.Line] = true
			if sold.ProductID == "" {
				return apperr.Validation(sold.Name + " is not a product, so it cannot be sent back; credit it on the invoice")
			}
			if l.Quantity > sold.Returnable+quantityEpsilon {
				return apperr.Validation(fmt.Sprintf("only %s of %s is left to return", quantityText(sold.Returnable), sold.Name))
			}
		}
		requests := crud.Get(rmatypes.EntityRmaRequest)
		lines := crud.Get(rmatypes.EntityRmaItem)
		if requests == nil || lines == nil {
			return apperr.ServiceUnavailable("return requests are not available")
		}
		data := map[string]any{"id": id, "reason": reason, "customer_id": nilIfBlank(doc.CustomerID), "customer_name": nilIfBlank(doc.CustomerName)}
		if text := strings.TrimSpace(req.Description); text != "" {
			data["description"] = text
		}
		if priority := strings.TrimSpace(req.Priority); priority != "" {
			data["priority"] = priority
		}
		if _, err := requests.Create(txCtx, data); err != nil {
			return err
		}
		for _, l := range req.Lines {
			sold := doc.Lines[l.Line]
			item := map[string]any{
				"rma_request_id": id, "product_id": sold.ProductID, "product_name": sold.Name, "sku": sold.SKU,
				"quantity": l.Quantity, "unit_price": money.Round(sold.UnitPrice, money.MaxDecimals), "product_variant_id": nilIfBlank(sold.VariantID),
			}
			if l.Condition != "" {
				item["condition"] = l.Condition
			}
			row, err := lines.Create(txCtx, item)
			if err != nil {
				return err
			}
			if _, err := s.deps.CRUD.Update(txCtx, rmatypes.EntityRmaItem, conv.AsString(row["id"]), map[string]any{"source_line": l.Line}); err != nil {
				return err
			}
		}
		out, err = s.deps.CRUD.Update(txCtx, rmatypes.EntityRmaRequest, id, sourceFields(doc.ReturnDocument))
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func sourceFields(doc *plugincaps.ReturnDocument) map[string]any {
	return map[string]any{
		"sale_id": nilIfBlank(doc.SaleID), "invoice_id": nilIfBlank(doc.InvoiceID),
		"source_number": nilIfBlank(doc.Number), "currency": nilIfBlank(doc.Currency), "updated_at": time.Now(),
	}
}

type linkRmaDocumentRequest struct {
	ID        string `json:"id"`
	SaleID    string `json:"sale_id,omitempty"`
	InvoiceID string `json:"invoice_id,omitempty"`
}

// LinkDocument says what a request written by hand was bought on, matching
// each of its lines to a line of the sale or invoice.
func (s *Service) LinkDocument(ctx context.Context, req linkRmaDocumentRequest) (map[string]any, error) {
	var out map[string]any
	err := s.withLockedRequest(ctx, req.ID, func(ctx context.Context, request map[string]any, items []map[string]any) error {
		switch requestStatus(request) {
		case rmatypes.StatusRejected, rmatypes.StatusClosed:
			return apperr.Conflict("a " + requestStatus(request) + " RMA request can no longer be linked")
		}
		port, err := s.salesPort(ctx)
		if err != nil {
			return err
		}
		source := plugincaps.ReturnSource{SaleID: strings.TrimSpace(req.SaleID), InvoiceID: strings.TrimSpace(req.InvoiceID)}
		if err := lockSource(ctx, source); err != nil {
			return err
		}
		doc, err := port.ReturnDocument(ctx, source)
		if err != nil {
			return err
		}
		if err := s.lessOpenRequests(ctx, doc, req.ID); err != nil {
			return err
		}
		if customer := conv.AsString(request["customer_id"]); customer != "" && customer != doc.CustomerID {
			return apperr.Validation(doc.Number + " is another customer's")
		}
		patch := sourceFields(doc)
		if conv.AsString(request["customer_id"]) == "" && doc.CustomerID != "" {
			patch["customer_id"], patch["customer_name"] = doc.CustomerID, nilIfBlank(doc.CustomerName)
		}
		for _, item := range items {
			at, err := matchSourceLine(item, doc)
			if err != nil {
				return err
			}
			doc.Lines[at].Returnable -= conv.ToFloat64(item["quantity"])
			if _, err := s.deps.CRUD.Update(ctx, rmatypes.EntityRmaItem, conv.AsString(item["id"]), map[string]any{
				"source_line": at, "product_variant_id": nilIfBlank(doc.Lines[at].VariantID), "updated_at": time.Now(),
			}); err != nil {
				return err
			}
		}
		out, err = s.writeRequest(ctx, request, patch, "link")
		return err
	})
	return out, err
}

func matchSourceLine(item map[string]any, doc *plugincaps.ReturnDocument) (int, error) {
	product, variant := strings.TrimSpace(conv.AsString(item["product_id"])), strings.TrimSpace(conv.AsString(item["product_variant_id"]))
	most := 0.0
	for i, l := range doc.Lines {
		if l.ProductID == "" || l.ProductID != product || (variant != "" && l.VariantID != variant) {
			continue
		}
		if l.Returnable+quantityEpsilon >= conv.ToFloat64(item["quantity"]) {
			return i, nil
		}
		most = max(most, l.Returnable)
	}
	if most > 0 {
		return 0, apperr.Validation(fmt.Sprintf("%s has only %s of %s left to return", doc.Number, quantityText(most), itemName(item)))
	}
	return 0, apperr.Validation(doc.Number + " has no " + itemName(item) + " left to return")
}

// assignRequestNumber numbers a request that was given no number.
func (s *Service) assignRequestNumber(ctx context.Context, data map[string]any) error {
	scope := tenant.FromContext(ctx)
	if data == nil || s.deps.DB == nil || scope.CompanyID == "" || strings.TrimSpace(conv.AsString(data["request_number"])) != "" {
		return nil
	}
	number, err := docnumber.NextFormatted(ctx, s.deps.DB, scope.TenantID, scope.CompanyID, "rma_request", "RMA")
	if err != nil {
		return fmt.Errorf("number the return request: %w", err)
	}
	data["request_number"] = number
	return nil
}

func quantityText(q float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", q), "0"), ".")
}

func nilIfBlank(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
