package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const (
	defaultMatchedBills = 100
	maxMatchedBills     = 500
	maxMatchTolerance   = 100
	// matchLookupChunk is how many ids one lookup of receipts or order lines
	// names (the repository takes 500 values in a list).
	matchLookupChunk = 400
)

// MatchCurrency: the bill is in another currency than its goods receipt, so
// its prices cannot be held against the order's.
const MatchCurrency = "currency"

// openBillStatuses are the supplier bills still to be checked or paid.
var openBillStatuses = []any{"draft", "sent", "partially_paid", "overdue"}

var (
	matchBillFields = []string{"id", "invoice_number", "reference", "supplier_id", "supplier_name", "supplier_invoice_ref", "status", "currency", "invoice_date", "created_at", "total", "discount", "items", "goods_receipt_id"}
	// receiptBillFields are what is read of every bill on a receipt, to know
	// what the others already charge for.
	receiptBillFields  = []string{"id", "status", "invoice_date", "created_at", "discount", "items", "goods_receipt_id"}
	matchReceiptFields = []string{"id", "receipt_number", "grn_number", "purchase_order_id", "po_number", "items", "currency", "received_at", "receipt_date"}
	matchOrderFields   = []string{"id", "quantity"}
)

// BillMatchRequest is the payload of getBillMatching. Left out, the tolerance
// is none at all and the list holds the 100 bills that most need a look.
type BillMatchRequest struct {
	TenantID  string `json:"tenant_id,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
	// Tolerance is how far a bill may differ before it is an exception: each
	// percentage from 0 to 100.
	Tolerance *MatchTolerance `json:"tolerance"`
	// Limit caps the bills listed (1 to 500).
	Limit int `json:"limit"`
	// OnlyExceptions leaves out the bills that match.
	OnlyExceptions bool `json:"only_exceptions"`
}

// BillMatch is one open supplier bill held against its goods receipt.
type BillMatch struct {
	BillID       string `json:"bill_id"`
	Number       string `json:"number"`
	SupplierID   string `json:"supplier_id"`
	SupplierName string `json:"supplier_name"`
	SupplierRef  string `json:"supplier_ref"`
	Status       string `json:"status"`
	Currency     string `json:"currency"`
	Date         string `json:"date"`
	// Total is the bill's total with tax; the match compares lines before tax.
	Total               float64 `json:"total"`
	ReceiptID           string  `json:"receipt_id"`
	ReceiptNumber       string  `json:"receipt_number"`
	PurchaseOrderID     string  `json:"purchase_order_id"`
	PurchaseOrderNumber string  `json:"purchase_order_number"`
	// DaysWaiting is how long a draft bill has waited since its goods were
	// received; 0 for an issued bill.
	DaysWaiting int `json:"days_waiting"`
	// EarlierBills are the other bills on the same receipt taken off what was
	// received before this one was held against the rest: the issued ones,
	// then the drafts entered before it.
	EarlierBills int `json:"earlier_bills"`
	LinesMatch
}

// BillMatchSummary counts the open supplier bills by how they match.
type BillMatchSummary struct {
	Bills      int `json:"bills"`
	Matched    int `json:"matched"`
	Exceptions int `json:"exceptions"`
	// NoReceipt are bills linked to no goods receipt: entered by hand or read
	// from a document, with nothing received to hold them against.
	NoReceipt int `json:"no_receipt"`
	// AwaitingBill are goods receipts whose bill is still a draft: received,
	// not yet invoiced.
	AwaitingBill int `json:"awaiting_bill"`
}

// BillMatching is the open supplier bills held against what was received.
type BillMatching struct {
	AsOf      string           `json:"as_of"`
	Tolerance MatchTolerance   `json:"tolerance"`
	Summary   BillMatchSummary `json:"summary"`
	// Bills are the exceptions first (the largest difference first), then
	// the bills with no receipt, then the matched ones, cut to the limit.
	Bills     []BillMatch `json:"bills"`
	Truncated bool        `json:"truncated"`
}

func (r BillMatchRequest) tolerance() (MatchTolerance, error) {
	if r.Tolerance == nil {
		return MatchTolerance{}, nil
	}
	t := *r.Tolerance
	for _, pct := range []float64{t.PricePercent, t.QuantityPercent} {
		if math.IsNaN(pct) || pct < 0 || pct > maxMatchTolerance {
			return t, apperr.Validation(fmt.Sprintf("each tolerance is a percentage from 0 to %d", maxMatchTolerance))
		}
	}
	return t, nil
}

func idsOf(rows []map[string]any, field string) []any {
	seen := map[string]bool{}
	var out []any
	for _, row := range rows {
		if id := strings.TrimSpace(crud.Stringify(row[field])); id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// lookup lists the rows of entity whose field is one of values, in chunks.
// A chunk with more rows than one read holds fails the run: figures worked
// out from part of the rows would be wrong without saying so.
func (s *DefaultReportService) lookup(ctx context.Context, scope map[string]any, entity, field string, values []any, fields []string) ([]map[string]any, error) {
	var out []map[string]any
	for chunk := range slices.Chunk(values, matchLookupChunk) {
		filters := make(map[string]any, len(scope)+2)
		for k, v := range scope {
			filters[k] = v
		}
		filters[field] = map[string]any{"$in": chunk}
		filters["__fields"] = fields
		rows, capped, err := s.listAll(ctx, entity, filters)
		if err != nil {
			return nil, err
		}
		if capped {
			return nil, apperr.Validation("there is more to read than one run can hold: ask for a shorter window or fewer records")
		}
		out = append(out, rows...)
	}
	return out, nil
}

// billLines reads a bill's lines at the price each charges per unit before
// tax, on the basis a goods receipt's unit cost is on: after the line's own
// discount, after the line's share of the bill's header discount, and with
// tax taken out when the supplier's prices include it (the line subtotal
// finance prices; a bill that was never priced falls back to quantity times
// unit price less the line discount).
func billLines(row map[string]any) []MatchBillLine {
	items := conv.ExtractItems(row["items"])
	type priced struct {
		line       MatchBillLine
		gross, net float64
	}
	lines := make([]priced, 0, len(items))
	var grossTotal float64
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		quantity := conv.ToFloat64(item["quantity"])
		gross := packs.Gross(item)
		if discount := conv.ToFloat64(item["discount"]); discount > 0 {
			if strings.EqualFold(crud.Stringify(item["discount_type"]), "percent") {
				gross -= gross * discount / 100
			} else {
				gross -= discount
			}
		}
		net := gross
		if subtotal, priced := conv.AsFloat64(item["subtotal"]); priced && item["subtotal"] != nil {
			net = subtotal
		}
		grossTotal += gross
		lines = append(lines, priced{gross: gross, net: net, line: MatchBillLine{
			ProductID: crud.Stringify(item["product_id"]), VariantID: firstNonEmpty(crud.Stringify(item["variant_id"]), crud.Stringify(item["product_variant_id"])),
			Description: firstNonEmpty(crud.Stringify(item["product_name"]), crud.Stringify(item["description"])),
			Quantity:    quantity,
		}})
	}
	// The header discount is an amount off the whole bill: each line carries
	// its share by value.
	keep := 1.0
	if header := conv.ToFloat64(row["discount"]); header > 0 && grossTotal > 0 {
		keep = math.Max(0, 1-header/grossTotal)
	}
	out := make([]MatchBillLine, 0, len(lines))
	for _, l := range lines {
		if l.line.Quantity != 0 {
			l.line.UnitPrice = l.net * keep / l.line.Quantity
		}
		out = append(out, l.line)
	}
	return out
}

// billRank orders the bills of one receipt: the issued ones first (they
// stand), then drafts, each group by its day and then by when it was
// entered. A bill is held against what the ones before it leave.
func billRank(rows []map[string]any) {
	issued := func(row map[string]any) bool { return !strings.EqualFold(crud.Stringify(row["status"]), "draft") }
	when := func(row map[string]any, field string) time.Time { return conv.ToTime(row[field]) }
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		switch {
		case issued(a) != issued(b):
			return issued(a)
		case !when(a, "invoice_date").Equal(when(b, "invoice_date")):
			return when(a, "invoice_date").Before(when(b, "invoice_date"))
		case !when(a, "created_at").Equal(when(b, "created_at")):
			return when(a, "created_at").Before(when(b, "created_at"))
		default:
			return crud.Stringify(a["id"]) < crud.Stringify(b["id"])
		}
	})
}

func receiptLines(row map[string]any, ordered map[string]float64) []MatchReceiptLine {
	items := conv.ExtractItems(row["items"])
	lines := make([]MatchReceiptLine, 0, len(items))
	// An order line received in several receipt lines is ordered once.
	counted := map[string]bool{}
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		line := MatchReceiptLine{
			ProductID: crud.Stringify(item["product_id"]), VariantID: crud.Stringify(item["variant_id"]),
			Description: crud.Stringify(item["product_name"]),
			Quantity:    conv.ToFloat64(item["quantity"]), UnitPrice: conv.ToFloat64(item["unit_cost"]),
		}
		if amount, ok := conv.AsFloat64(item["bill_amount"]); ok && amount >= 0 && line.Quantity > 0 && conv.ToFloat64(item["bill_unit_price"]) <= line.UnitPrice {
			line.UnitPrice = amount / line.Quantity
		}
		if orderLine := crud.Stringify(item["po_line_id"]); orderLine != "" && !counted[orderLine] {
			counted[orderLine] = true
			line.Ordered = ordered[orderLine]
		}
		lines = append(lines, line)
	}
	return lines
}

func rowDay(row map[string]any, loc *time.Location, fields ...string) (time.Time, bool) {
	for _, field := range fields {
		if at := conv.ToTime(row[field]); !at.IsZero() {
			return companyday.OfDocument(at, loc), true
		}
	}
	return time.Time{}, false
}

// matchRank orders the list: what needs a decision first.
func matchRank(verdict string) int {
	switch verdict {
	case MatchOK:
		return 2
	case MatchNoReceipt:
		return 1
	default:
		return 0
	}
}

// GetBillMatching holds every open supplier bill against the goods receipt
// it is for: quantities against what was received, prices against the
// purchase order's (the unit cost the receipt was posted at). A bill beyond
// the tolerance is an exception to settle before it is issued or paid; a
// bill linked to no receipt is listed as such. It reads; it changes no bill.
func (s *DefaultReportService) GetBillMatching(ctx context.Context, req BillMatchRequest) (*BillMatching, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultReportService.GetBillMatching")
	defer span.End()
	if err := s.requireCompanyWideScope(ctx); err != nil {
		return nil, err
	}
	tolerance, err := req.tolerance()
	if err != nil {
		return nil, err
	}
	limit := req.Limit
	if limit == 0 {
		limit = defaultMatchedBills
	}
	if limit < 1 || limit > maxMatchedBills {
		return nil, apperr.Validation(fmt.Sprintf("limit must be from 1 to %d", maxMatchedBills))
	}
	ctx = logging.WithOperation(ctx, "reports", "GetBillMatching")
	scope, resolved, err := s.buildScopeFilters(ctx, types.ReportRequest{TenantID: req.TenantID, CompanyID: req.CompanyID})
	if err != nil {
		return nil, err
	}
	loc := s.companyLocation(ctx, resolved.CompanyID)
	today := calendarDay(time.Now(), loc)
	base, err := plugincaps.CompanyCurrency(ctx, s.repo, resolved.CompanyID)
	if err != nil {
		return nil, err
	}

	billFilters := map[string]any{"invoice_type": "purchase", "status": map[string]any{"$in": openBillStatuses}, "is_opening": false, "__fields": matchBillFields}
	for k, v := range scope {
		billFilters[k] = v
	}
	bills, capped, err := s.listAll(ctx, "Invoice", billFilters)
	if err != nil {
		return nil, err
	}
	if capped {
		return nil, apperr.Validation("there are more open supplier bills than a matching run can hold; issue or cancel old drafts first")
	}

	receiptRows, err := s.lookup(ctx, scope, "GoodsReceipt", "id", idsOf(bills, "goods_receipt_id"), matchReceiptFields)
	if err != nil {
		return nil, err
	}
	receipts := make(map[string]map[string]any, len(receiptRows))
	for _, row := range receiptRows {
		receipts[crud.Stringify(row["id"])] = row
	}
	// Every bill on those receipts, open or not: a receipt already billed in
	// full leaves nothing for another bill to charge for.
	billScope := map[string]any{"invoice_type": "purchase"}
	for k, v := range scope {
		billScope[k] = v
	}
	receiptBills, err := s.lookup(ctx, billScope, "Invoice", "goods_receipt_id", idsOf(receiptRows, "id"), receiptBillFields)
	if err != nil {
		return nil, err
	}
	onReceipt := map[string][]map[string]any{}
	for _, row := range receiptBills {
		switch strings.ToLower(crud.Stringify(row["status"])) {
		case "cancelled", "voided":
			continue
		}
		receiptID := crud.Stringify(row["goods_receipt_id"])
		onReceipt[receiptID] = append(onReceipt[receiptID], row)
	}
	for _, rows := range onReceipt {
		billRank(rows)
	}
	orderRows, err := s.lookup(ctx, scope, "PurchaseOrderItem", "purchase_order_id", idsOf(receiptRows, "purchase_order_id"), matchOrderFields)
	if err != nil {
		return nil, err
	}
	ordered := make(map[string]float64, len(orderRows))
	for _, row := range orderRows {
		ordered[crud.Stringify(row["id"])] = conv.ToFloat64(row["quantity"])
	}

	out := &BillMatching{AsOf: today.Format(time.DateOnly), Tolerance: tolerance, Bills: []BillMatch{}}
	matches := make([]BillMatch, 0, len(bills))
	for _, row := range bills {
		currency := strings.ToUpper(strings.TrimSpace(crud.Stringify(row["currency"])))
		decimals := money.Decimals(firstNonEmpty(currency, base))
		match := BillMatch{
			BillID:       crud.Stringify(row["id"]),
			Number:       firstNonEmpty(crud.Stringify(row["invoice_number"]), crud.Stringify(row["reference"])),
			SupplierID:   crud.Stringify(row["supplier_id"]),
			SupplierName: crud.Stringify(row["supplier_name"]),
			SupplierRef:  crud.Stringify(row["supplier_invoice_ref"]),
			Status:       strings.ToLower(crud.Stringify(row["status"])),
			Currency:     currency,
			Total:        money.Round(conv.ToFloat64(row["total"]), decimals),
			ReceiptID:    crud.Stringify(row["goods_receipt_id"]),
		}
		if day, ok := rowDay(row, loc, "invoice_date"); ok {
			match.Date = day.Format(time.DateOnly)
		}
		lines := billLines(row)
		receipt := receipts[match.ReceiptID]
		switch {
		case receipt == nil:
			// Nothing received to hold it against: the bill's own lines, so
			// the reader sees what it charges.
			match.LinesMatch = MatchLines(lines, nil, tolerance, decimals)
			match.Verdict = MatchNoReceipt
			for i := range match.Lines {
				match.Lines[i].Issues, match.Lines[i].Exception = []string{}, false
			}
			match.Expected, match.Variance = 0, 0
			out.Summary.NoReceipt++
		default:
			match.ReceiptNumber = firstNonEmpty(crud.Stringify(receipt["receipt_number"]), crud.Stringify(receipt["grn_number"]))
			match.PurchaseOrderID = crud.Stringify(receipt["purchase_order_id"])
			match.PurchaseOrderNumber = crud.Stringify(receipt["po_number"])
			received := receiptLines(receipt, ordered)
			var earlier []MatchBillLine
			for _, other := range onReceipt[match.ReceiptID] {
				if crud.Stringify(other["id"]) == match.BillID {
					break
				}
				match.EarlierBills++
				earlier = append(earlier, billLines(other)...)
			}
			match.LinesMatch = MatchLines(lines, LessBilled(received, earlier), tolerance, decimals)
			if received := strings.ToUpper(crud.Stringify(receipt["currency"])); received != "" && match.Currency != "" && received != match.Currency {
				match.Verdict = MatchCurrency
			}
			if match.Status == "draft" {
				out.Summary.AwaitingBill++
				if day, ok := rowDay(receipt, loc, "receipt_date", "received_at"); ok && today.After(day) {
					match.DaysWaiting = int(today.Sub(day).Hours() / 24)
				}
			}
		}
		out.Summary.Bills++
		switch matchRank(match.Verdict) {
		case 2:
			out.Summary.Matched++
		case 0:
			out.Summary.Exceptions++
		}
		if req.OnlyExceptions && match.Verdict == MatchOK {
			continue
		}
		matches = append(matches, match)
	}
	sort.SliceStable(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if ra, rb := matchRank(a.Verdict), matchRank(b.Verdict); ra != rb {
			return ra < rb
		}
		if va, vb := math.Abs(a.Variance), math.Abs(b.Variance); va != vb {
			return va > vb
		}
		if a.DaysWaiting != b.DaysWaiting {
			return a.DaysWaiting > b.DaysWaiting
		}
		return a.BillID < b.BillID
	})
	if len(matches) > limit {
		matches, out.Truncated = matches[:limit], true
	}
	out.Bills = matches
	return out, nil
}
