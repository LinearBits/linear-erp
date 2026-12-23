package service

import (
	"bytes"
	"context"
	"html/template"
	"log/slog"
	"net/mail"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/postal"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// EmailPurchaseOrderRequest names the order to email; To defaults to the
// supplier's email address.
type EmailPurchaseOrderRequest struct {
	PurchaseOrderID string `json:"purchase_order_id"`
	To              string `json:"to,omitempty"`
}

// EmailPurchaseOrderResponse says where the order went and its status now
// (an approved order becomes sent).
type EmailPurchaseOrderResponse struct {
	To     string `json:"to"`
	Number string `json:"number"`
	Status string `json:"status"`
}

// poMailer is the transactional mail sender (deps.EmailSvc).
type poMailer interface {
	Available() bool
	SendRaw(ctx context.Context, to, subject, htmlBody string) error
}

// emailableOrderStatuses are the orders a supplier may receive: approved ones
// and the ones already sent or being delivered (a copy).
var emailableOrderStatuses = map[string]bool{
	"approved": true, "sent": true, "partially_received": true,
}

// EmailPurchaseOrder emails an approved order to its supplier and marks it
// sent. The mail goes first: an order is only marked sent once it left.
func (s *DomainService) EmailPurchaseOrder(ctx context.Context, req EmailPurchaseOrderRequest) (*EmailPurchaseOrderResponse, error) {
	if err := s.authz.CheckPermission(ctx, "purchaseorder", plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(req.PurchaseOrderID)
	if id == "" {
		return nil, apperr.Validation("purchase_order_id is required")
	}
	var mailer poMailer
	if s.deps.EmailSvc != nil {
		mailer = s.deps.EmailSvc
	}
	if s.mailer != nil {
		mailer = s.mailer
	}
	if mailer == nil || !mailer.Available() {
		return nil, apperr.NotImplemented("Email delivery is not configured")
	}
	to := strings.TrimSpace(req.To)
	if to != "" {
		if _, err := mail.ParseAddress(to); err != nil || strings.ContainsAny(to, "\r\n") {
			return nil, apperr.Validation("enter a valid email address")
		}
	}
	// The order row is locked while the mail goes out and the status is
	// written with it: two senders cannot both mail an approved order, and
	// an order is only marked sent in the transaction the mail left in.
	var out *EmailPurchaseOrderResponse
	_, err := crud.ApplyEntityActionLocked(ctx, s.deps, crud.ApplyActionConfig{
		EntityName: types.EntityPurchaseOrder,
		CRUD:       s.deps.CRUD,
		Actions: map[string]crud.ActionFunc{
			"email": func(ctx context.Context, po map[string]any) error {
				sent, err := s.emailLockedOrder(ctx, po, mailer, to)
				if err != nil {
					return err
				}
				out = sent
				return nil
			},
		},
	}, id, "email")
	if err != nil {
		return nil, err
	}
	return out, nil
}

// emailLockedOrder mails the locked order to the supplier (or the address
// asked for) and moves an approved order to sent.
func (s *DomainService) emailLockedOrder(ctx context.Context, po map[string]any, mailer poMailer, to string) (*EmailPurchaseOrderResponse, error) {
	status := strings.ToLower(conv.AsString(po["status"]))
	if !emailableOrderStatuses[status] {
		return nil, apperr.Conflict("approve the purchase order before sending it to the supplier")
	}
	supplier, err := s.deps.CRUD.Get(ctx, "Vendor", conv.AsString(po["supplier_id"]))
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if to == "" {
		to = strings.TrimSpace(conv.AsString(supplier["email"]))
	}
	if to == "" {
		return nil, apperr.Validation("the supplier has no email address; add one or enter the address to send to")
	}
	addr, err := mail.ParseAddress(to)
	if err != nil || strings.ContainsAny(to, "\r\n") {
		return nil, apperr.Validation("enter a valid email address")
	}
	id := conv.AsString(po["id"])
	items, err := listPurchaseOrderItems(ctx, s.deps.CRUD, id)
	if err != nil {
		return nil, err
	}
	company, err := s.deps.CRUD.Get(ctx, "Company", conv.AsString(po["company_id"]))
	if err != nil {
		return nil, err
	}
	html, number, err := renderPurchaseOrderEmail(po, items, company, supplier)
	if err != nil {
		return nil, err
	}
	// Two people pressing "Email to supplier" at once (or one pressing it
	// twice) wait on the order's row one after the other: the second finds
	// the order just mailed to the same address and sends nothing more.
	// "Email again" a little later, or to another address, still sends.
	now := time.Now()
	if lastTo, lastAt := lastOrderEmail(po); lastTo == addr.Address && now.Sub(lastAt) < poEmailRepeatWindow && now.Sub(lastAt) >= 0 {
		return &EmailPurchaseOrderResponse{To: addr.Address, Number: number, Status: status}, nil
	}
	if err := mailer.SendRaw(ctx, addr.Address, "Purchase order "+number+" from "+conv.AsString(company["name"]), html); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "purchasing.po.email_failed", slog.String("id", id), logging.ErrorAttr(err))
		return nil, apperr.Internal("email delivery failed", err)
	}
	raw := map[string]any{}
	if stored, ok := po["raw_payload"].(map[string]any); ok {
		for k, v := range stored {
			raw[k] = v
		}
	}
	raw["last_email"] = map[string]any{"to": addr.Address, "at": now.UTC().Format(time.RFC3339)}
	po["raw_payload"] = raw
	out := &EmailPurchaseOrderResponse{To: addr.Address, Number: number, Status: status}
	if status == "approved" {
		if err := s.send(ctx, po); err != nil {
			return nil, err
		}
		out.Status = strings.ToLower(conv.AsString(po["status"]))
	} else {
		// Persist last_email for re-sent orders so the duplicate-send guard holds.
		if _, err := s.deps.CRUD.Update(ctx, "PurchaseOrder", id, map[string]any{"raw_payload": raw}); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "purchasing.po.last_email_persist_failed", slog.String("id", id), logging.ErrorAttr(err))
		}
	}
	return out, nil
}

// poEmailRepeatWindow is how long a second request to mail an order to the
// address it was just mailed to counts as the same send.
const poEmailRepeatWindow = time.Minute

// lastOrderEmail reads where and when the order was last mailed
// (raw_payload.last_email); the zero time when it never was.
func lastOrderEmail(po map[string]any) (string, time.Time) {
	raw, _ := po["raw_payload"].(map[string]any)
	last, _ := raw["last_email"].(map[string]any)
	at, err := time.Parse(time.RFC3339, conv.AsString(last["at"]))
	if err != nil {
		return "", time.Time{}
	}
	return conv.AsString(last["to"]), at
}

// poEmailLine's Amount is net of its Discount, shown when it has one, so
// each line reads quantity x unit cost less discount. Code is the supplier's
// own code for the item.
type poEmailLine struct{ Name, Code, Quantity, Unit, Price, Discount, Amount string }

// poEmailParty is the buyer or the supplier: the tax and registration
// numbers a tax invoice for the order must carry, and the address.
type poEmailParty struct{ Name, Address, TaxID, Registration string }

func orderParty(record map[string]any) poEmailParty {
	field := func(key string) string { return strings.TrimSpace(conv.AsString(record[key])) }
	return poEmailParty{
		Name:         firstNonBlank(field("legal_name"), field("name")),
		Address:      postal.Of(record),
		TaxID:        field("tax_id"),
		Registration: field("registration_number"),
	}
}

func firstNonBlank(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

type poEmailView struct {
	Buyer, Supplier                                 poEmailParty
	Number, Date, Expected, Terms, DeliverTo, Notes string
	Lines                                           []poEmailLine
	// Discount is the order discount, shown when there is one: the lines
	// add up to the subtotal before it.
	Discount             string
	Subtotal, Tax, Total string
	// TaxIncluded marks supplier prices that include tax: the lines (less
	// the discount) add up to the total, and the tax is part of it.
	TaxIncluded bool
}

var purchaseOrderEmailTemplate = template.Must(template.New("po").Parse(`<!doctype html>
<html><body style="font-family:Arial,sans-serif;font-size:14px;color:#111">
<h2 style="margin:0 0 4px">Purchase order {{.Number}}</h2>
<p style="margin:0 0 16px;color:#555">From {{.Buyer.Name}} to {{.Supplier.Name}}</p>
<table style="margin-bottom:16px;font-size:13px;width:100%"><tr>
<td style="vertical-align:top;padding-right:24px">{{template "party" .Buyer}}</td>
<td style="vertical-align:top">{{template "party" .Supplier}}</td>
</tr></table>
<table style="margin-bottom:16px;font-size:13px">
<tr><td style="padding-right:16px;color:#555">Order date</td><td>{{.Date}}</td></tr>
{{if .Expected}}<tr><td style="padding-right:16px;color:#555">Deliver by</td><td>{{.Expected}}</td></tr>{{end}}
{{if .DeliverTo}}<tr><td style="padding-right:16px;color:#555;vertical-align:top">Deliver to</td><td>{{.DeliverTo}}</td></tr>{{end}}
{{if .Terms}}<tr><td style="padding-right:16px;color:#555">Payment terms</td><td>{{.Terms}}</td></tr>{{end}}
</table>
<table style="border-collapse:collapse;width:100%;font-size:13px">
<thead><tr style="border-bottom:1px solid #ccc;text-align:left"><th style="padding:6px">Item</th><th style="padding:6px;text-align:right">Qty</th><th style="padding:6px;text-align:right">Unit cost</th><th style="padding:6px;text-align:right">Amount</th></tr></thead>
<tbody>{{range .Lines}}<tr style="border-bottom:1px solid #eee"><td style="padding:6px">{{.Name}}{{if .Code}}<br><span style="color:#555;font-size:12px">Your code {{.Code}}</span>{{end}}</td><td style="padding:6px;text-align:right">{{.Quantity}} {{.Unit}}</td><td style="padding:6px;text-align:right">{{.Price}}</td><td style="padding:6px;text-align:right">{{.Amount}}{{if .Discount}}<br><span style="color:#555;font-size:12px">after {{.Discount}} off</span>{{end}}</td></tr>{{end}}</tbody>
</table>
<table style="margin-top:12px;margin-left:auto;font-size:13px">
{{if .Discount}}<tr><td style="padding:2px 12px;color:#555">Discount</td><td style="text-align:right">-{{.Discount}}</td></tr>{{end}}
<tr><td style="padding:2px 12px;color:#555">Subtotal{{if .TaxIncluded}} before tax{{end}}</td><td style="text-align:right">{{.Subtotal}}</td></tr>
<tr><td style="padding:2px 12px;color:#555">Tax{{if .TaxIncluded}} included{{end}}</td><td style="text-align:right">{{.Tax}}</td></tr>
<tr><td style="padding:2px 12px"><strong>Total</strong></td><td style="text-align:right"><strong>{{.Total}}</strong></td></tr>
</table>
{{if .Notes}}<p style="margin-top:16px">{{.Notes}}</p>{{end}}
</body></html>
{{define "party"}}<strong>{{.Name}}</strong>{{if .Address}}<br>{{.Address}}{{end}}{{if .TaxID}}<br>Tax ID: {{.TaxID}}{{end}}{{if .Registration}}<br>Reg. No: {{.Registration}}{{end}}{{end}}`))

func renderPurchaseOrderEmail(po map[string]any, items []map[string]any, company, supplier map[string]any) (string, string, error) {
	currency := strings.TrimSpace(conv.AsString(po["currency"]))
	// Amounts in the order currency's own minor units (KWD 3, JPY 0).
	decimals := money.Decimals(currency)
	if currency == "" {
		decimals = 2
	}
	amount := func(v float64) string {
		return strings.TrimSpace(currency + " " + strconv.FormatFloat(money.Round(v, decimals), 'f', decimals, 64))
	}
	// A unit cost may carry up to four decimals (6.125 a can); it keeps them.
	unitPrice := func(v float64) string {
		places := decimals
		for places < money.MaxDecimals && money.Round(v, places) != money.Round(v, money.MaxDecimals) {
			places++
		}
		return strings.TrimSpace(currency + " " + strconv.FormatFloat(money.Round(v, places), 'f', places, 64))
	}
	number := strings.TrimSpace(conv.AsString(po["order_number"]))
	view := poEmailView{
		Buyer:     orderParty(company),
		Supplier:  orderParty(supplier),
		Number:    number,
		Date:      poEmailDate(firstPresent(po["issued_at"], po["created_at"])),
		Expected:  poEmailDate(po["expected_at"]),
		Terms:     poTermsLabel(conv.AsString(po["payment_terms"])),
		DeliverTo: postal.Delivery(po, company),
		Notes:     strings.TrimSpace(conv.AsString(po["notes"])),
		Subtotal:  amount(conv.ToFloat64(po["subtotal"])),
		Tax:       amount(conv.ToFloat64(po["tax_total"])),
		Total:     amount(conv.ToFloat64(po["total"])),
	}
	if discount := conv.ToFloat64(po["discount_total"]); discount > 0 {
		view.Discount = amount(discount)
	}
	// Exclusive prices add the tax on top of the subtotal; inclusive ones
	// carry it, so the subtotal and tax add up to the total.
	subtotal, tax, total := conv.ToFloat64(po["subtotal"]), conv.ToFloat64(po["tax_total"]), conv.ToFloat64(po["total"])
	view.TaxIncluded = tax > 0 && money.ToMinor(subtotal+tax, decimals) == money.ToMinor(total, decimals) &&
		money.ToMinor(subtotal, decimals) != money.ToMinor(linesLessDiscount(items, decimals, conv.ToFloat64(po["discount_total"])), decimals)
	// Lines in the order they were entered.
	sort.SliceStable(items, func(i, j int) bool {
		return conv.AsString(items[i]["created_at"]) < conv.AsString(items[j]["created_at"])
	})
	for _, it := range items {
		quantity, unit, price := packs.Printed(it)
		if unit == "unit" {
			unit = ""
		}
		view.Lines = append(view.Lines, poEmailLine{
			Name:     conv.AsString(it["description"]),
			Code:     strings.TrimSpace(conv.AsString(it["supplier_sku"])),
			Quantity: strconv.FormatFloat(quantity, 'f', -1, 64),
			Unit:     unit,
			Price:    unitPrice(price),
			Discount: lineDiscount(it, amount),
			Amount:   amount(purchaseOrderLineNet(it, decimals)),
		})
	}
	var buf bytes.Buffer
	if err := purchaseOrderEmailTemplate.Execute(&buf, view); err != nil {
		return "", "", apperr.Internal("render purchase order email", err)
	}
	return buf.String(), number, nil
}

// poTermsLabel turns a stored term ("net_30") into what a supplier reads ("Net 30").
func poTermsLabel(terms string) string {
	terms = strings.TrimSpace(strings.ReplaceAll(terms, "_", " "))
	if terms == "" {
		return ""
	}
	return strings.ToUpper(terms[:1]) + terms[1:]
}

// firstPresent is the first value that is not nil or blank.
func firstPresent(values ...any) any {
	for _, v := range values {
		if v != nil && strings.TrimSpace(conv.AsString(v)) != "" {
			return v
		}
	}
	return nil
}

func poEmailDate(v any) string {
	switch t := v.(type) {
	case time.Time:
		return t.Format("2 Jan 2006")
	case *time.Time:
		if t != nil {
			return t.Format("2 Jan 2006")
		}
	case string:
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05-07", "2006-01-02"} {
			if parsed, err := time.Parse(layout, t); err == nil {
				return parsed.Format("2 Jan 2006")
			}
		}
		return t
	}
	return ""
}

func lineDiscount(item map[string]any, amount func(float64) string) string {
	if d := conv.ToFloat64(item["discount_amount"]); d > 0 {
		return amount(d)
	}
	return ""
}

func linesLessDiscount(items []map[string]any, decimals int, discount float64) float64 {
	var lines float64
	for _, it := range items {
		lines += purchaseOrderLineNet(it, decimals)
	}
	return lines - discount
}
