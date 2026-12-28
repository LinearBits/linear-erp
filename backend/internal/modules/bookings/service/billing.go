package service

import (
	"context"
	"fmt"
	"maps"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const entityAppointment = "Appointment"

var _ plugincaps.SourceBillingPort = (*Service)(nil)

// billingFields are the columns naming the one document that billed a booking.
var billingFields = []string{"sale_id", "invoice_id"}

func billingField(src plugincaps.BillingSource) (string, error) {
	switch src.Type {
	case plugincaps.BillingSourceSale:
		return "sale_id", nil
	case plugincaps.BillingSourceInvoice:
		return "invoice_id", nil
	}
	return "", apperr.Internal("unknown billing source "+src.Type, nil)
}

// BillSource claims each booking a line names for the document: a booking is
// billed once, by one till sale or one invoice. A repeat claim by the same
// document is a no-op.
func (s *Service) BillSource(ctx context.Context, src plugincaps.BillingSource, lines []plugincaps.BillingLine) ([]plugincaps.BilledItem, error) {
	field, err := billingField(src)
	if err != nil {
		return nil, err
	}
	var out []plugincaps.BilledItem
	for _, line := range lines {
		if line.AppointmentID == "" {
			continue
		}
		if math.Abs(line.Quantity-1) > 0.00005 {
			return nil, apperr.Validation(fmt.Sprintf("line %d bills a booking; bill it as one unit", line.Line+1))
		}
		appt, err := s.lockAppointment(ctx, line.AppointmentID)
		if err != nil {
			return nil, err
		}
		fee := false
		switch entityplugin.StatusOf(appt) {
		default:
			if line.NoStock && !missedNow(ctx, line.AppointmentID) {
				return nil, apperr.Validation("line " + fmt.Sprint(line.Line+1) + " bills a booking that was kept; only a cancellation or no-show fee can leave its goods in stock")
			}
		case "cancelled", "canceled", "no_show":
			if conv.AsString(appt[field]) == src.ID {
				break
			}
			if fee = src.Type == plugincaps.BillingSourceInvoice && feeIsOpen(appt); !fee {
				return nil, apperr.Validation("the booking on line " + fmt.Sprint(line.Line+1) + " was cancelled or missed; it can't be billed")
			}
			if want := conv.ToFloat64(appt["cancellation_fee"]); math.Abs(line.UnitNet-want) > 0.00005 {
				what := "cancelled"
				if missed(appt) {
					what = "missed"
				}
				return nil, apperr.Validation(fmt.Sprintf("the booking on line %d was %s; bill its %s of %s, no other amount",
					line.Line+1, what, strings.ToLower(feeName(appt)), money.ExactText(want)))
			}
		}
		if customer := strings.TrimSpace(conv.AsString(appt["customer_id"])); customer != "" && src.CustomerID != "" && customer != src.CustomerID {
			return nil, apperr.Validation("the booking on line " + fmt.Sprint(line.Line+1) + " is another customer's")
		}
		if conv.AsString(appt[field]) != src.ID {
			if err := alreadyBilled(appt); err != nil {
				return nil, err
			}
			patch := map[string]any{field: src.ID, "billed_at": s.deps.Now(ctx).UTC().Format(time.RFC3339Nano)}
			if fee {
				maps.Copy(patch, settledBy(settledByFeeInvoice, src.ID))
			}
			if err := s.writeBooking(ctx, appt, patch); err != nil {
				return nil, err
			}
		}
		out = append(out, plugincaps.BilledItem{ID: line.AppointmentID, Name: conv.AsString(appt["name"]), Line: line.Line})
	}
	return out, nil
}

// ReverseSource releases the bookings a return, credit note or void gives
// back, so they can be billed again. One credited in part stays billed.
func (s *Service) ReverseSource(ctx context.Context, src plugincaps.BillingSource, rev plugincaps.BillingReversal) error {
	return s.rebill(ctx, src, rev, false)
}

// UndoReversal claims again the bookings a voided credit note had released,
// or refuses when one was billed elsewhere since.
func (s *Service) UndoReversal(ctx context.Context, src plugincaps.BillingSource, rev plugincaps.BillingReversal) error {
	return s.rebill(ctx, src, rev, true)
}

func (s *Service) rebill(ctx context.Context, src plugincaps.BillingSource, rev plugincaps.BillingReversal, claim bool) error {
	field, err := billingField(src)
	if err != nil {
		return err
	}
	var ids []string
	switch {
	case rev.AppointmentID != "":
		ids = []string{rev.AppointmentID}
	case claim || rev.Line != nil || rev.ProductID != "":
		return nil
	default:
		rows, _, err := s.deps.CRUD.ListForUpdate(ctx, entityAppointment, map[string]any{field: src.ID}, 1000, 0)
		if err != nil {
			return err
		}
		for _, row := range rows {
			ids = append(ids, conv.AsString(row["id"]))
		}
	}
	for _, id := range ids {
		appt, err := s.lockAppointment(ctx, id)
		if apperr.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		billedHere := conv.AsString(appt[field]) == src.ID
		if cancellationStatus(appt) != "" {
			if patch := afterCancellation(appt, field, src, rev, claim); billedHere && patch != nil {
				if err := s.writeBooking(ctx, appt, patch); err != nil {
					return err
				}
			}
			continue
		}
		switch {
		case claim && billedHere:
		case claim:
			if err := alreadyBilled(appt); err != nil {
				return err
			}
			if err := s.writeBooking(ctx, appt, map[string]any{
				field: src.ID, "billed_at": s.deps.Now(ctx).UTC().Format(time.RFC3339Nano),
			}); err != nil {
				return err
			}
		case billedHere && rev.Left < 0.0005:
			if err := s.writeBooking(ctx, appt, map[string]any{field: nil, "billed_at": nil}); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeBooking stores what a document changes on the locked booking appt and
// tells of it, unless an action is about to save that booking.
func (s *Service) writeBooking(ctx context.Context, appt, patch map[string]any) error {
	id := conv.AsString(appt["id"])
	row, err := s.deps.CRUD.Update(ctx, entityAppointment, id, patch)
	if err != nil {
		return err
	}
	if saved, _ := ctx.Value(savedByActionKey{}).(string); saved == id {
		return nil
	}
	return crud.PublishUpdated(ctx, entityAppointment, id, appt, row)
}

type savedByActionKey struct{}

// savedByAction marks ctx with the booking the running action saves when it is
// done: the documents it makes on the way write on that booking too, and its
// save tells of both.
func savedByAction(ctx context.Context, appt map[string]any) context.Context {
	return context.WithValue(ctx, savedByActionKey{}, conv.AsString(appt["id"]))
}

func alreadyBilled(appt map[string]any) error {
	for _, f := range billingFields {
		if id := strings.TrimSpace(conv.AsString(appt[f])); id != "" {
			doc := "an invoice"
			if f == "sale_id" {
				doc = "a till sale"
			}
			return apperr.Conflict("This booking was already billed on " + doc + ".").
				WithDetails(map[string]any{"reason": "already_billed", f: id})
		}
	}
	return nil
}

func (s *Service) lockAppointment(ctx context.Context, id string) (map[string]any, error) {
	rows, _, err := s.deps.CRUD.ListForUpdate(ctx, entityAppointment, map[string]any{"id": id}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0] == nil {
		return nil, apperr.NotFound(entityAppointment, id)
	}
	return rows[0], nil
}

// bookingPrice is what the booking is billed at: its own price, else its
// service's; the service names the product it sells as and the line's name.
func (s *Service) bookingPrice(ctx context.Context, appt map[string]any) (price float64, currency, productID, name string, err error) {
	name = strings.TrimSpace(conv.AsString(appt["name"]))
	if id := strings.TrimSpace(conv.AsString(appt["service_id"])); id != "" {
		svc, err := s.deps.CRUD.Get(ctx, "BookingService", id)
		if err != nil && !apperr.IsNotFound(err) {
			return 0, "", "", "", err
		}
		if svc != nil {
			price = conv.ToFloat64(svc["price"])
			productID = strings.TrimSpace(conv.AsString(svc["product_id"]))
			if n := strings.TrimSpace(conv.AsString(svc["name"])); n != "" {
				name = n
			}
		}
	}
	if own, set := conv.AsFloat64(appt["price"]); set {
		price = own
	}
	currency = strings.TrimSpace(conv.AsString(appt["currency"]))
	if name == "" {
		name = "Booking"
	}
	return price, currency, productID, name, nil
}

// LineUnitPrice charges a booking on a till line what an invoice bills it at
// (bookingPrice), so both ways of selling it agree.
func (s *Service) LineUnitPrice(ctx context.Context, line plugincaps.BillingLine) (float64, bool, error) {
	if line.AppointmentID == "" {
		return 0, false, nil
	}
	appt, err := s.deps.CRUD.Get(ctx, entityAppointment, line.AppointmentID)
	if apperr.IsNotFound(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	price, _, _, _, err := s.bookingPrice(ctx, appt)
	if err != nil || price <= 0 {
		return 0, false, err
	}
	return price, true, nil
}

// billBooking raises the issued sales invoice for a priced booking nobody has
// billed yet. The invoice claims the booking for its line (BillSource), and
// data, the locked row the caller saves, records it too. units are the ones
// staff named for a service sold as a tracked product.
func (s *Service) billBooking(ctx context.Context, data map[string]any, units plugincaps.UnitPick) error {
	if alreadyBilled(data) != nil {
		//nolint:nilerr // intentional fallback/not-found return
		return nil
	}
	price, currency, productID, name, err := s.bookingPrice(ctx, data)
	if err != nil || price <= 0 {
		return err
	}
	invoice, err := s.raiseInvoice(ctx, data, bookingLine{
		label: "Booking: " + name, price: price, currency: currency, productID: productID, units: units,
	})
	if err != nil {
		return err
	}
	data["invoice_id"] = conv.AsString(invoice["id"])
	data["billed_at"] = s.deps.Now(ctx).UTC().Format(time.RFC3339Nano)
	if data["price"] == nil {
		data["price"] = price
	}
	return nil
}

// bookingLine is the one line of a booking's invoice.
type bookingLine struct {
	label     string
	price     float64
	currency  string
	productID string
	// fee bills what a cancelled or missed booking owes. The product still
	// names the line's tax, but nothing is handed over: no stock leaves.
	fee bool
	// units are the warehouse and the serial numbers or batches the line
	// ships; inventory chooses what is left out (pluginkit.NameLineUnits).
	units plugincaps.UnitPick
}

// raiseInvoice issues the sales invoice with one line for a booking.
func (s *Service) raiseInvoice(ctx context.Context, data map[string]any, in bookingLine) (map[string]any, error) {
	authz := pluginkit.AuthorizationFromRegistry(s.deps.Registry)
	if err := authz.CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
		return nil, err
	}
	if wid := strings.TrimSpace(in.units.WarehouseID); wid != "" {
		wh, err := s.deps.CRUD.Get(ctx, "Warehouse", wid)
		if err != nil {
			return nil, err
		}
		if wh == nil || conv.AsString(wh["company_id"]) != tenant.FromContext(ctx).CompanyID {
			return nil, apperr.NotFound("Warehouse", wid)
		}
		if allowed, limited := plugincaps.StrictBranchLimit(ctx, authz, "invoice", plugincaps.ActionCreate); limited {
			ok := false
			for _, id := range allowed {
				if id == wid {
					ok = true
					break
				}
			}
			if !ok {
				return nil, apperr.Forbidden("this warehouse is outside your scope")
			}
		}
		if !authz.PassesDataScope(ctx, "warehouse", wh) {
			return nil, apperr.Forbidden("this warehouse is outside your scope")
		}
	}
	customerID := strings.TrimSpace(conv.AsString(data["customer_id"]))
	if customerID == "" {
		return nil, apperr.Validation("This booking has a price. Add its customer so it can be billed.").
			WithDetails(map[string]any{"reason": "customer_required"})
	}
	creator, err := s.invoiceCreator()
	if err != nil {
		return nil, err
	}
	label := in.label
	if start, err := parseAppointmentTime(data, "appointment_start"); err == nil && start != nil {
		loc := companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
		label += " on " + start.In(loc).Format("2 Jan 2006 15:04")
	}
	line := map[string]any{
		"appointment_id": conv.AsString(data["id"]),
		"description":    label,
		"quantity":       1,
		"unit_price":     in.price,
	}
	if in.productID != "" {
		line["product_id"] = in.productID
		if in.fee {
			line["no_stock"] = true
		} else if err := pluginkit.NameLineUnits(ctx, s.deps.Registry, line, in.units); err != nil {
			return nil, err
		}
	}
	payload := map[string]any{
		"invoice_type": "sales",
		"status":       "sent",
		"customer_id":  customerID,
		"items":        []any{line},
	}
	if in.currency != "" {
		payload["currency"] = in.currency
	}
	return creator.Create(savedByAction(ctx, data), payload)
}

// CompleteBooking marks a scheduled or confirmed booking completed and bills
// it when it has a price and was not billed at the till.
func (s *Service) CompleteBooking(ctx context.Context, data map[string]any) error {
	return s.completeBooking(ctx, data, plugincaps.UnitPick{})
}

func (s *Service) completeBooking(ctx context.Context, data map[string]any, units plugincaps.UnitPick) error {
	if data != nil && db.TxFromContext(ctx) == nil {
		return apperr.Internal("completing a booking requires a transaction", nil)
	}
	if err := s.applyBookingTransition(ctx, "CompleteBooking", data, entityplugin.LifecycleTransition{
		From:           []string{"scheduled", "confirmed"},
		To:             "completed",
		DefaultFrom:    "scheduled",
		AlreadyMessage: "the booking is already completed",
		FromMessage:    "only a scheduled or confirmed booking can be completed",
	}); err != nil {
		return err
	}
	return s.billBooking(ctx, data, units)
}

// BillBooking bills a completed booking that has no invoice or sale: its
// invoice was voided or credited, or it was completed before it had a price.
func (s *Service) BillBooking(ctx context.Context, data map[string]any) error {
	return s.billCompleted(ctx, data, plugincaps.UnitPick{})
}

func (s *Service) billCompleted(ctx context.Context, data map[string]any, units plugincaps.UnitPick) error {
	if data == nil {
		return apperr.Validation("appointment is required")
	}
	if db.TxFromContext(ctx) == nil {
		return apperr.Internal("billing a booking requires a transaction", nil)
	}
	if entityplugin.StatusOf(data) != "completed" {
		return apperr.Validation("complete the booking to bill it")
	}
	if err := alreadyBilled(data); err != nil {
		return err
	}
	price, _, _, _, err := s.bookingPrice(ctx, data)
	if err != nil {
		return err
	}
	if price <= 0 {
		return apperr.Validation("this booking has no price to bill")
	}
	return s.billBooking(ctx, data, units)
}

func (s *Service) invoiceCreator() (InvoiceCreator, error) {
	if s.invoices != nil {
		return s.invoices, nil
	}
	svc := crud.Get("Invoice")
	if svc == nil {
		return nil, apperr.ServiceUnavailable("Turn the Finance app on to bill bookings.")
	}
	return svc, nil
}
