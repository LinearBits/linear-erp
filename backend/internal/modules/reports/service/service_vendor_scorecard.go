package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

const (
	defaultScorecardDays = 180
	minScorecardDays     = 30
	maxScorecardDays     = 730
	defaultScoredVendors = 50
	maxScoredVendors     = 200
	// scorecardOrderReach is how long before the window an order may have
	// been placed and still be due inside it: a year.
	scorecardOrderReach = 365
	// scorecardPriceTolerance is how far above the ordered price a billed
	// line may be before it counts as charged more: rounding, not a rise.
	scorecardPriceTolerance = 1.0
)

// sentOrderStatuses are the purchase orders a supplier has been asked to
// deliver; stillOpen are the ones that still expect goods.
var (
	sentOrderStatuses = []any{"sent", "partially_received", "received", "closed"}
	stillOpen         = map[string]bool{"sent": true, "partially_received": true}

	scoreOrderFields   = []string{"id", "supplier_id", "status", "total", "exchange_rate", "issued_at", "created_at", "expected_at"}
	scoreLineFields    = []string{"id", "purchase_order_id", "quantity"}
	scoreReceiptFields = []string{"id", "purchase_order_id", "status", "items", "currency", "received_at", "receipt_date", "quality_check_passed", "discrepancy_noted"}
	scoreBillFields    = []string{"id", "supplier_id", "status", "currency", "discount", "items", "goods_receipt_id"}
	scoreVendorFields  = []string{"id", "name", "vendor_code", "status"}
)

// VendorScorecardRequest is the payload of getVendorScorecards. Left out, the
// scorecards cover the last 180 days and list the 50 suppliers that most need
// a look.
type VendorScorecardRequest struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
	// Days is the length of the window ending today (30 to 730).
	Days int `json:"days"`
	// Limit caps the suppliers listed (1 to 200).
	Limit int `json:"limit"`
}

// VendorScorecard is one supplier's score with who they are.
type VendorScorecard struct {
	VendorScore
	Name string `json:"name"`
	Code string `json:"code"`
	// Status is the supplier's own status (active, suspended, ...).
	Status string `json:"status"`
}

// ScorecardSummary is the supplier base at a glance.
type ScorecardSummary struct {
	// Suppliers had an order or a receipt in the window; Scored could be
	// measured on something.
	Suppliers int     `json:"suppliers"`
	Scored    int     `json:"scored"`
	Spend     float64 `json:"spend"`
	// Grades counts the scored suppliers in each band.
	Grades map[string]int `json:"grades"`
	// OverdueOrders are past their promised day, still open and short.
	OverdueOrders int `json:"overdue_orders"`
}

// VendorScorecards is how the company's suppliers have delivered.
type VendorScorecards struct {
	AsOf    string           `json:"as_of"`
	From    string           `json:"from"`
	Days    int              `json:"days"`
	Weights ScoreWeights     `json:"weights"`
	Summary ScorecardSummary `json:"summary"`
	// Suppliers come worst score first, the unscored last, cut to the limit.
	Suppliers []VendorScorecard `json:"suppliers"`
	Truncated bool              `json:"truncated"`
}

func flagOf(value any) *bool {
	if value == nil {
		return nil
	}
	flag := conv.ToBool(value)
	return &flag
}

// GetVendorScorecards scores each supplier on the purchase orders, goods
// receipts and supplier bills of the window (see ScoreVendors): whether goods
// came by the day they were promised for and in full, whether bills charged
// the ordered prices, and what receiving recorded about quality. It reads; it
// changes no supplier.
func (s *DefaultReportService) GetVendorScorecards(ctx context.Context, req VendorScorecardRequest) (*VendorScorecards, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetVendorScorecards")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	days, limit := req.Days, req.Limit
	if days == 0 {
		days = defaultScorecardDays
	}
	if days < minScorecardDays || days > maxScorecardDays {
		return nil, apperr.Validation(fmt.Sprintf("days must be from %d to %d", minScorecardDays, maxScorecardDays))
	}
	if limit == 0 {
		limit = defaultScoredVendors
	}
	if limit < 1 || limit > maxScoredVendors {
		return nil, apperr.Validation(fmt.Sprintf("limit must be from 1 to %d", maxScoredVendors))
	}
	ctx = logging.WithOperation(ctx, "reports", "GetVendorScorecards")
	scope, resolved, err := s.buildScopeFilters(ctx, types.ReportRequest{TenantID: req.TenantID, CompanyID: req.CompanyID})
	if err != nil {
		return nil, err
	}
	if resolved.CompanyID == "" {
		return nil, apperr.Validation("company_id is required")
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	today := calendarDay(time.Now(), loc)
	// The window is days long with today its last day.
	from := today.AddDate(0, 0, 1-days)

	orderFilters := map[string]any{
		"status":     map[string]any{"$in": sentOrderStatuses},
		"created_at": map[string]any{"$gte": from.AddDate(0, 0, -scorecardOrderReach).Format(time.RFC3339)},
		"__fields":   scoreOrderFields,
	}
	for k, v := range scope {
		orderFilters[k] = v
	}
	orderRows, capped, err := s.listAll(ctx, "PurchaseOrder", orderFilters)
	if err != nil {
		return nil, err
	}
	if capped {
		return nil, apperr.Validation("there are more purchase orders than one scorecard run can hold: ask for a shorter window")
	}
	orders := make([]ScoreOrder, 0, len(orderRows))
	index := map[string]int{}
	for _, row := range orderRows {
		order := ScoreOrder{
			ID: crud.Stringify(row["id"]), SupplierID: crud.Stringify(row["supplier_id"]),
			Open: stillOpen[strings.ToLower(crud.Stringify(row["status"]))], Lines: map[string]float64{},
		}
		order.Issued, _ = rowDay(row, loc, "issued_at", "created_at")
		order.Expected, _ = rowDay(row, loc, "expected_at")
		// An order placed and promised before the window is kept: what was
		// received against it inside the window still counts (late days,
		// inspection, the bill's prices). ScoreVendors windows each measure.
		if order.ID == "" {
			continue
		}
		rate := conv.ToFloat64(row["exchange_rate"])
		if rate <= 0 {
			rate = 1
		}
		order.Spend = conv.ToFloat64(row["total"]) * rate
		index[order.ID] = len(orders)
		orders = append(orders, order)
	}
	orderIDs := make([]any, len(orders))
	for i, order := range orders {
		orderIDs[i] = order.ID
	}

	lineRows, err := s.lookup(ctx, scope, "PurchaseOrderItem", "purchase_order_id", orderIDs, scoreLineFields)
	if err != nil {
		return nil, err
	}
	ordered := make(map[string]float64, len(lineRows))
	for _, row := range lineRows {
		lineID, quantity := crud.Stringify(row["id"]), conv.ToFloat64(row["quantity"])
		ordered[lineID] = quantity
		if i, ok := index[crud.Stringify(row["purchase_order_id"])]; ok && lineID != "" {
			orders[i].Lines[lineID] = quantity
		}
	}

	receiptRows, err := s.lookup(ctx, scope, "GoodsReceipt", "purchase_order_id", orderIDs, scoreReceiptFields)
	if err != nil {
		return nil, err
	}
	receipts := make([]ScoreReceipt, 0, len(receiptRows))
	posted := make(map[string]map[string]any, len(receiptRows))
	for _, row := range receiptRows {
		// Only goods that were taken into stock were delivered.
		if !strings.EqualFold(crud.Stringify(row["status"]), "received") {
			continue
		}
		day, dated := rowDay(row, loc, "receipt_date", "received_at")
		if !dated {
			continue
		}
		receipt := ScoreReceipt{
			OrderID: crud.Stringify(row["purchase_order_id"]), Day: day,
			Inspected: flagOf(row["quality_check_passed"]), Discrepancy: conv.ToBool(row["discrepancy_noted"]),
		}
		for _, raw := range conv.ExtractItems(row["items"]) {
			if item, ok := raw.(map[string]any); ok {
				receipt.Lines = append(receipt.Lines, ScoreReceiptLine{
					OrderLineID: crud.Stringify(item["po_line_id"]), Quantity: conv.ToFloat64(item["quantity"]),
				})
			}
		}
		receipts = append(receipts, receipt)
		if !day.Before(from) {
			posted[crud.Stringify(row["id"])] = row
		}
	}

	pricing, err := s.scorePricing(ctx, scope, posted, ordered)
	if err != nil {
		return nil, err
	}

	scores := ScoreVendors(orders, receipts, pricing, from, today, DefaultScoreWeights())
	out := &VendorScorecards{
		AsOf: today.Format(time.DateOnly), From: from.Format(time.DateOnly), Days: days, Weights: DefaultScoreWeights(),
		Summary:   ScorecardSummary{Grades: map[string]int{GradeA: 0, GradeB: 0, GradeC: 0, GradeD: 0}},
		Suppliers: make([]VendorScorecard, 0, min(limit, len(scores))),
	}
	for _, score := range scores {
		out.Summary.Suppliers++
		out.Summary.Spend += score.Spend
		out.Summary.OverdueOrders += score.OverdueOrders
		if score.Score != nil {
			out.Summary.Scored++
			out.Summary.Grades[score.Grade]++
		}
	}
	out.Summary.Spend = money.Round(out.Summary.Spend, money.MaxDecimals)
	if len(scores) > limit {
		scores, out.Truncated = scores[:limit], true
	}
	supplierIDs := make([]any, len(scores))
	for i, score := range scores {
		supplierIDs[i] = score.SupplierID
	}
	// A supplier deleted since keeps their figures without a name.
	vendorRows, err := s.lookup(ctx, scope, "Vendor", "id", supplierIDs, scoreVendorFields)
	if err != nil {
		return nil, err
	}
	vendors := make(map[string]map[string]any, len(vendorRows))
	for _, row := range vendorRows {
		vendors[crud.Stringify(row["id"])] = row
	}
	for _, score := range scores {
		card := VendorScorecard{VendorScore: score}
		if vendor := vendors[score.SupplierID]; vendor != nil {
			card.Name = strings.TrimSpace(crud.Stringify(vendor["name"]))
			card.Code = strings.TrimSpace(crud.Stringify(vendor["vendor_code"]))
			card.Status = strings.ToLower(strings.TrimSpace(crud.Stringify(vendor["status"])))
		}
		out.Suppliers = append(out.Suppliers, card)
	}
	return out, nil
}

// scorePricing holds the supplier bills raised against the window's receipts
// to the prices those receipts were posted at (the purchase order's): per
// supplier, the billed lines that could be compared and those charged more.
// Only issued bills count, and a bill in another currency than its receipt
// cannot be compared.
func (s *DefaultReportService) scorePricing(ctx context.Context, scope map[string]any, receipts map[string]map[string]any, ordered map[string]float64) ([]ScorePricing, error) {
	receiptIDs := make([]any, 0, len(receipts))
	for id := range receipts {
		receiptIDs = append(receiptIDs, id)
	}
	billScope := map[string]any{"invoice_type": "purchase"}
	for k, v := range scope {
		billScope[k] = v
	}
	bills, err := s.lookup(ctx, billScope, "Invoice", "goods_receipt_id", receiptIDs, scoreBillFields)
	if err != nil {
		return nil, err
	}
	bySupplier := map[string]*ScorePricing{}
	var suppliers []string
	for _, bill := range bills {
		status := strings.ToLower(crud.Stringify(bill["status"]))
		supplier := crud.Stringify(bill["supplier_id"])
		receipt := receipts[crud.Stringify(bill["goods_receipt_id"])]
		// A draft is the bill receiving wrote at the order's own prices, or one
		// nobody has checked against the supplier's invoice yet: it says
		// nothing about what the supplier charged.
		if supplier == "" || receipt == nil || status == "cancelled" || status == "voided" || status == "draft" {
			continue
		}
		billed, received := strings.ToUpper(crud.Stringify(bill["currency"])), strings.ToUpper(crud.Stringify(receipt["currency"]))
		if billed != "" && received != "" && billed != received {
			continue
		}
		match := MatchLines(billLines(bill), receiptLines(receipt, ordered), MatchTolerance{PricePercent: scorecardPriceTolerance}, money.MaxDecimals)
		tally := bySupplier[supplier]
		if tally == nil {
			tally = &ScorePricing{SupplierID: supplier}
			bySupplier[supplier] = tally
			suppliers = append(suppliers, supplier)
		}
		for _, line := range match.Lines {
			if line.Billed <= 0 || line.Received <= 0 {
				continue
			}
			tally.Compared++
			for _, issue := range line.Issues {
				if issue == IssuePriceAbove {
					tally.Above++
				}
			}
		}
	}
	out := make([]ScorePricing, 0, len(suppliers))
	for _, supplier := range suppliers {
		out = append(out, *bySupplier[supplier])
	}
	return out, nil
}
