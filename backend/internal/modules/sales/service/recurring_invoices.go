package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	maxRecurringName  = 120
	maxRecurringText  = 2000
	maxRecurringLines = 200
)

// recurringLineFields are what a line says for itself: what is billed, how
// many, and for how much. The rest of an invoice's line belongs to the one
// invoice (its serial numbers and batches, the order or booking it billed) or
// is worked out on each new one (totals, tax).
var recurringLineFields = []string{
	"product_id", "variant_id", "product_name", "description", "quantity", "unit_price",
	"discount", "discount_type", "unit_of_measure", "warehouse_id",
	packs.FieldSize, packs.FieldQuantity, packs.FieldPrice,
}

// recurringOwnFields are set by the server only.
var recurringOwnFields = []string{"anchor_day", "customer_name", "source_invoice_id", "last_invoice_id", "last_run_on", "problem"}

// RecurringInvoices keeps the invoices that repeat and makes them when they
// are due.
type RecurringInvoices struct {
	deps    pluginkit.ServiceDeps
	records *entityaccess.Service
	catalog plugincaps.CatalogLookupPort
	runs    *salesrepo.RecurringInvoiceRuns
	emails  *salesrepo.InvoiceEmails
	crud    *crud.CompositeService
	// invoices is finance's invoice service; tests set it.
	invoices func() orderInvoiceCreator
}

// NewRecurringInvoices builds the service over deps.
func NewRecurringInvoices(deps pluginkit.ServiceDeps) *RecurringInvoices {
	s := &RecurringInvoices{
		deps: deps, records: entityaccess.FromDeps(deps), catalog: pluginkit.CatalogLookupFromRegistry(deps.Registry),
		runs: salesrepo.NewRecurringInvoiceRuns(deps.DB), emails: salesrepo.NewInvoiceEmails(deps.DB, deps.TxMgr),
		invoices: func() orderInvoiceCreator {
			if svc := crud.Get("Invoice"); svc != nil {
				return svc
			}
			return nil
		},
	}
	cfg := crud.EntityConfigFor(types.EntityRecurringInvoice, "sales")
	cfg.EnableRevision = true
	cfg.NormalizeCreate = s.normalizeCreate
	cfg.NormalizeUpdate = s.normalizeUpdate
	s.crud = crud.NewCompositeServiceFromDeps(cfg, deps)
	return s
}

// CRUD is the entity service of recurring invoices.
func (s *RecurringInvoices) CRUD() crud.Service { return s.crud }

// RegisterRecurringInvoiceFunctions registers what recurring invoices do beyond
// their saves.
func RegisterRecurringInvoiceFunctions(registry *functions.Registry, s *RecurringInvoices) {
	functions.RegisterTyped(registry, "makeInvoiceRecurring", s.MakeInvoiceRecurring,
		functions.WithPermission("invoice", plugincaps.ActionCreate))
}

type (
	recurringSourceKey struct{}
	recurringRunKey    struct{}
)

func (s *RecurringInvoices) normalizeCreate(ctx context.Context, data map[string]any) error {
	for _, field := range recurringOwnFields {
		delete(data, field)
	}
	if source, ok := ctx.Value(recurringSourceKey{}).(string); ok {
		data["source_invoice_id"] = source
	}
	status := conv.AsString(data["status"])
	if status == "" {
		status = types.RecurringInvoiceActive
	}
	if status != types.RecurringInvoiceActive && status != types.RecurringInvoicePaused {
		return apperr.Validation("a new recurring invoice is active or paused")
	}
	data["status"] = status
	if data["auto_issue"] == nil {
		data["auto_issue"] = true
	}
	if strings.TrimSpace(conv.AsString(data["frequency"])) == "" {
		data["frequency"] = recurringMonthly
	}
	for _, field := range []string{"name", "customer_id", "items", "next_date"} {
		if _, ok := data[field]; !ok {
			data[field] = nil
		}
	}
	return s.check(ctx, nil, data)
}

func (s *RecurringInvoices) normalizeUpdate(ctx context.Context, id string, patch map[string]any) error {
	if ctx.Value(recurringRunKey{}) != nil {
		return nil
	}
	for _, field := range recurringOwnFields {
		delete(patch, field)
	}
	// Locked, as the job that makes the invoices locks it.
	stored, err := entityplugin.LockRow(ctx, s.deps.CRUD, types.EntityRecurringInvoice, id)
	if err != nil {
		return err
	}
	status := entityplugin.StatusOf(stored)
	if status == types.RecurringInvoiceEnded {
		return apperr.Conflict("this recurring invoice has ended; make a new one instead")
	}
	target := status
	if v, ok := patch["status"]; ok {
		target = strings.ToLower(strings.TrimSpace(conv.AsString(v)))
	}
	switch target {
	case types.RecurringInvoiceActive, types.RecurringInvoicePaused, types.RecurringInvoiceEnded:
	default:
		return apperr.Validation("a recurring invoice is active, paused or ended")
	}
	if status == types.RecurringInvoicePaused && target == types.RecurringInvoiceActive {
		if err := s.resumeFromToday(ctx, stored, patch); err != nil {
			return err
		}
	}
	if err := s.check(ctx, stored, patch); err != nil {
		return err
	}
	// What was wrong may be put right: it is tried again, and told again.
	patch["problem"] = nil
	return nil
}

// resumeFromToday moves the next date of a schedule that is resumed past the
// dates that went by while it was paused: they are not billed.
func (s *RecurringInvoices) resumeFromToday(ctx context.Context, stored, patch map[string]any) error {
	doc := maps.Clone(stored)
	maps.Copy(doc, patch)
	next, err := entityplugin.ParseDateOnly(doc["next_date"], "next_date")
	if err != nil {
		return err
	}
	frequency := conv.AsString(doc["frequency"])
	today := s.today(ctx, conv.AsString(stored["company_id"]))
	if !next.Before(today) || !isRecurringFrequency(frequency) {
		return nil
	}
	anchor := int(conv.ToFloat64(stored["anchor_day"]))
	next = recurringDayFrom(next, today, frequency, anchor)
	if end, ok, err := optionalDay(doc["end_date"], "end_date"); err != nil {
		return err
	} else if ok && next.After(end) {
		return apperr.Validation("its last date has gone by; choose a later one before you resume it")
	}
	patch["next_date"] = next.Format(time.DateOnly)
	return nil
}

func (s *RecurringInvoices) today(ctx context.Context, companyID string) time.Time {
	return companyday.Today(ctx, s.deps.CRUD, companyID, s.deps.Now(ctx))
}

// check normalizes the fields patch sets and refuses what no invoice could be
// made of. stored is the saved row, nil for a new one.
func (s *RecurringInvoices) check(ctx context.Context, stored, patch map[string]any) error {
	doc := maps.Clone(stored)
	if doc == nil {
		doc = map[string]any{}
	}
	maps.Copy(doc, patch)
	for field, limit := range map[string]int{"name": maxRecurringName, "reference": maxRecurringName, "notes": maxRecurringText, "terms": maxRecurringText} {
		raw, sent := patch[field]
		if !sent {
			continue
		}
		text := strings.TrimSpace(conv.AsString(raw))
		if utf8.RuneCountInString(text) > limit {
			return apperr.Validation(fmt.Sprintf("%s may have %d characters at most", field, limit))
		}
		if text == "" && field == "name" {
			return apperr.Validation("give the recurring invoice a name")
		}
		patch[field] = blankIsNil(text)
	}
	if err := s.checkSchedule(ctx, stored, doc, patch); err != nil {
		return err
	}
	if err := s.checkCustomer(ctx, stored, doc, patch); err != nil {
		return err
	}
	if _, sent := patch["items"]; sent {
		items, err := s.checkLines(ctx, patch["items"])
		if err != nil {
			return err
		}
		patch["items"] = items
	}
	if raw, sent := patch["payment_terms"]; sent {
		terms := strings.TrimSpace(conv.AsString(raw))
		if terms != "" && !salessettings.IsPaymentTerms(terms) {
			return apperr.Validation("choose one of the payment terms")
		}
		patch["payment_terms"] = blankIsNil(terms)
	}
	if raw, sent := patch["currency"]; sent {
		if strings.TrimSpace(conv.AsString(raw)) == "" {
			patch["currency"] = nil
		} else if err := entityplugin.NormalizeCurrency(patch, false); err != nil {
			return err
		}
	}
	if raw, sent := patch["discount"]; sent {
		if s, isStr := raw.(string); raw == nil || (isStr && strings.TrimSpace(s) == "") {
			patch["discount"] = 0.0
		} else {
			discount, ok := conv.AsFloat64(raw)
			if !ok || math.IsNaN(discount) || math.IsInf(discount, 0) || discount < 0 {
				return apperr.Validation("the discount must be an amount of zero or more")
			}
			patch["discount"] = discount
		}
	}
	if raw, sent := patch["warehouse_id"]; sent {
		patch["warehouse_id"] = blankIsNil(strings.TrimSpace(conv.AsString(raw)))
	}
	if raw, sent := patch[salesperson.Field]; sent {
		scope := tenant.FromContext(ctx)
		id := strings.TrimSpace(conv.AsString(raw))
		if _, err := salesperson.Check(ctx, s.deps.CRUD, scope.TenantID, scope.CompanyID, id); err != nil {
			return err
		}
		patch[salesperson.Field] = blankIsNil(id)
	}
	return nil
}

func (s *RecurringInvoices) checkSchedule(ctx context.Context, stored, doc, patch map[string]any) error {
	_, dateSent := patch["next_date"]
	_, endSent := patch["end_date"]
	_, frequencySent := patch["frequency"]
	if !dateSent && !endSent && !frequencySent {
		return nil
	}
	frequency := strings.ToLower(strings.TrimSpace(conv.AsString(doc["frequency"])))
	if !isRecurringFrequency(frequency) {
		return apperr.Validation("choose how often it repeats: weekly, monthly, quarterly or yearly")
	}
	next, given, err := optionalDay(doc["next_date"], "next_date")
	if err != nil {
		return err
	}
	if !given {
		return apperr.Validation("choose the date of the next invoice")
	}
	moved := true
	if stored != nil {
		before, err := entityplugin.ParseDateOnly(stored["next_date"], "next_date")
		moved = err != nil || !before.Equal(next)
	}
	if moved && next.Before(s.today(ctx, conv.AsString(conv.FirstNonNil(doc["company_id"], tenant.FromContext(ctx).CompanyID)))) {
		return apperr.Validation("the next invoice date cannot be in the past")
	}
	if moved && stored != nil {
		made, err := s.runs.Made(ctx, conv.AsString(stored["id"]), next)
		if err != nil {
			return err
		}
		if made {
			return apperr.Conflict("the invoice of " + next.Format(time.DateOnly) + " was made already; choose a later date for the next one")
		}
	}
	end, hasEnd, err := optionalDay(doc["end_date"], "end_date")
	if err != nil {
		return err
	}
	if hasEnd && end.Before(next) {
		return apperr.Validation("the last date cannot be before the next invoice")
	}
	if frequencySent {
		patch["frequency"] = frequency
	}
	if dateSent {
		patch["next_date"] = next.Format(time.DateOnly)
	}
	if endSent {
		patch["end_date"] = nil
		if hasEnd {
			patch["end_date"] = end.Format(time.DateOnly)
		}
	}
	// A date the job or a resume moved keeps the day it runs on; one a person
	// chose starts from that day.
	anchor := int(conv.ToFloat64(doc["anchor_day"]))
	if anchor > 0 && frequency != recurringWeekly && next.Day() == min(anchor, daysInMonth(next.Year(), next.Month())) {
		return nil
	}
	patch["anchor_day"] = nil
	if anchor = recurringAnchor(next, frequency); anchor > 0 {
		patch["anchor_day"] = anchor
	}
	return nil
}

func (s *RecurringInvoices) checkCustomer(ctx context.Context, stored, doc, patch map[string]any) error {
	_, customerSent := patch["customer_id"]
	_, emailSent := patch["auto_email"]
	_, issueSent := patch["auto_issue"]
	email := conv.ToBool(doc["auto_email"])
	if (emailSent || issueSent) && email && !conv.ToBool(doc["auto_issue"]) {
		return apperr.Validation("only an issued invoice can be emailed; issue them automatically, or do not email them")
	}
	if emailSent {
		patch["auto_email"] = email
	}
	if issueSent {
		patch["auto_issue"] = conv.ToBool(doc["auto_issue"])
	}
	id := strings.TrimSpace(conv.AsString(doc["customer_id"]))
	changed := customerSent && (stored == nil || id != conv.AsString(stored["customer_id"]))
	if !changed && (!emailSent || !email) {
		return nil
	}
	if id == "" {
		return apperr.Validation("a customer is required")
	}
	scope := tenant.FromContext(ctx)
	name, err := salesDocumentCustomerName(ctx, s.deps.CRUD, id, scope.TenantID, scope.CompanyID)
	if err != nil {
		return err
	}
	if changed {
		patch["customer_id"], patch["customer_name"] = id, name
	}
	if email && (stored == nil || changed || !conv.ToBool(stored["auto_email"])) {
		customer, err := s.deps.CRUD.Get(ctx, "Customer", id)
		if err != nil {
			return err
		}
		if strings.TrimSpace(conv.AsString(customer["email"])) == "" {
			return apperr.Validation(name + " has no email address; add one to the customer first, or do not email the invoices")
		}
	}
	return nil
}

// checkLines are the lines as they are kept: named by the catalog, with what
// belongs to one invoice left out.
func (s *RecurringInvoices) checkLines(ctx context.Context, raw any) ([]any, error) {
	items := conv.ExtractItems(raw)
	if len(items) == 0 {
		return nil, apperr.Validation("add what it bills")
	}
	if len(items) > maxRecurringLines {
		return nil, apperr.Validation(fmt.Sprintf("a recurring invoice may have %d lines at most", maxRecurringLines))
	}
	lines, probe := make([]any, 0, len(items)), make([]any, 0, len(items))
	for i, item := range items {
		sent, ok := item.(map[string]any)
		if !ok {
			return nil, apperr.Validation("items must be a list of lines")
		}
		line := map[string]any{}
		for _, field := range recurringLineFields {
			if v := sent[field]; v != nil && v != "" {
				line[field] = v
			}
		}
		at := fmt.Sprintf("line %d: ", i+1)
		product := strings.TrimSpace(conv.AsString(line["product_id"]))
		if product != "" {
			// The catalog names it, so a line whose product changed does not
			// keep the old name.
			delete(line, "product_name")
		} else {
			delete(line, "variant_id")
			if strings.TrimSpace(conv.AsString(conv.FirstNonNil(line["description"], line["product_name"]))) == "" {
				return nil, apperr.Validation(at + "choose a product or say what it is for")
			}
		}
		quantity, ok := conv.AsFloat64(line["quantity"])
		if !ok || math.IsNaN(quantity) || math.IsInf(quantity, 0) || quantity <= 0 {
			return nil, apperr.Validation(at + "the quantity must be more than zero")
		}
		price, ok := conv.AsFloat64(line["unit_price"])
		if !ok || math.IsNaN(price) || math.IsInf(price, 0) || price < 0 {
			return nil, apperr.Validation(at + "enter a price of zero or more")
		}
		keepPacks(line, quantity, price)
		if err := checkLineDiscount(line, packs.Gross(line)); err != nil {
			return nil, apperr.Validation(at + err.Error())
		}
		lines = append(lines, line)
		probe = append(probe, map[string]any{"product_id": line["product_id"], "product_variant_id": line["variant_id"]})
	}
	if err := checkSalesDocumentLines(ctx, s.catalog, map[string]any{"items": probe}); err != nil {
		return nil, err
	}
	for i := range lines {
		if name := conv.AsString(probe[i].(map[string]any)["product_name"]); name != "" {
			lines[i].(map[string]any)["product_name"] = name
		}
	}
	return lines, nil
}

// keepPacks keeps the packs of a line that was entered in them while its
// quantity and price still say the same. The form changes both in the
// product's own unit, and a line changed there is billed by the unit.
func keepPacks(line map[string]any, quantity, price float64) {
	p, err := packs.FromLine(line)
	if err == nil && !p.Used() {
		return
	}
	packPrice := conv.ToFloat64(line[packs.FieldPrice])
	same := err == nil && p.Check() == nil && p.Units() == money.Round(quantity, money.MaxDecimals) &&
		money.Round(p.UnitPrice(packPrice), money.MaxDecimals) == money.Round(price, money.MaxDecimals)
	if same {
		return
	}
	for _, field := range []string{packs.FieldUnit, packs.FieldSize, packs.FieldQuantity, packs.FieldPrice} {
		delete(line, field)
	}
}

func checkLineDiscount(line map[string]any, gross float64) error {
	kind := strings.ToLower(strings.TrimSpace(conv.AsString(line["discount_type"])))
	discount, ok := conv.AsFloat64(line["discount"])
	if line["discount"] == nil {
		delete(line, "discount_type")
		return nil
	}
	switch {
	case !ok || discount < 0:
		return errors.New("the discount must be zero or more")
	case kind == "percent" && discount > 100:
		return errors.New("a discount cannot be more than 100 percent")
	case kind != "percent" && kind != "fixed" && kind != "":
		return errors.New("a discount is an amount or a percentage")
	case kind != "percent" && discount > gross:
		return errors.New("the discount is more than the line")
	}
	return nil
}

// MakeInvoiceRecurring repeats an invoice the caller may see. The invoice
// itself stays as it is; the first new one is made on NextDate.
func (s *RecurringInvoices) MakeInvoiceRecurring(ctx context.Context, req types.MakeInvoiceRecurringRequest) (*types.RecurringInvoiceMade, error) {
	invoice, err := s.records.Open(ctx, "Invoice", req.InvoiceID)
	if err != nil {
		return nil, err
	}
	if kind, ok := invoicekind.Parse(conv.AsString(invoice["invoice_type"])); ok && kind != invoicekind.Sales {
		return nil, apperr.Validation("only a customer's invoice can be made recurring")
	}
	if status := entityplugin.StatusOf(invoice); status == "cancelled" || status == "voided" || conv.ToBool(invoice["is_opening"]) {
		return nil, apperr.Validation("this invoice cannot be repeated; start from one that stands")
	}
	id := conv.AsString(invoice["id"])
	data := map[string]any{
		"name": req.Name, "frequency": req.Frequency, "next_date": req.NextDate, "end_date": req.EndDate,
		"auto_issue": req.AutoIssue == nil || *req.AutoIssue, "auto_email": req.AutoEmail, "items": invoice["items"],
	}
	if strings.TrimSpace(req.Name) == "" {
		data["name"] = invoice["customer_name"]
	}
	for _, field := range []string{"customer_id", "discount", "currency", "warehouse_id", "reference", "notes", "terms", salesperson.Field} {
		data[field] = invoice[field]
	}
	if terms := conv.AsString(invoice["payment_terms"]); salessettings.IsPaymentTerms(terms) {
		data["payment_terms"] = terms
	}
	made, err := s.crud.Create(context.WithValue(ctx, recurringSourceKey{}, id), data)
	if pgerr.IsUniqueViolationOf(err, "recurring_invoices_source_key") {
		return nil, apperr.Conflict("this invoice already repeats; change its schedule under Recurring invoices")
	}
	if err != nil {
		return nil, err
	}
	next, err := entityplugin.ParseDateOnly(made["next_date"], "next_date")
	if err != nil {
		return nil, err
	}
	return &types.RecurringInvoiceMade{
		ID: conv.AsString(made["id"]), Name: conv.AsString(made["name"]),
		Status: conv.AsString(made["status"]), NextDate: next.Format(time.DateOnly),
	}, nil
}

// optionalDay reads a date that may be left out.
func optionalDay(raw any, field string) (time.Time, bool, error) {
	if text, ok := raw.(string); raw == nil || ok && strings.TrimSpace(text) == "" {
		return time.Time{}, false, nil
	}
	day, err := entityplugin.ParseDateOnly(raw, field)
	return day, err == nil, err
}

func blankIsNil(text string) any {
	if text == "" {
		return nil
	}
	return text
}
