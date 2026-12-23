// Package sourcebilling is how a till sale or a sales invoice bills the event
// tickets, bookings and memberships on its lines, without depending on the
// app that keeps them being built or on. It calls each app's
// plugincaps.SourceBillingPort in the caller's transaction. When an app is
// off, a line that names what it bills (a ticket type, a booking) refuses the
// document; a line of a product a ticket type is sold as sells as a plain
// product. Giving the money back reaches the app also while it is off.
package sourcebilling

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Line fields a document line names what it bills with.
const (
	FieldTicketType       = "ticket_type_id"
	FieldAppointment      = "appointment_id"
	FieldMembershipPeriod = "membership_period_id"
)

type app struct {
	capability string
	name       string
	names      func(plugincaps.BillingLine) bool
	// byProduct is an app that also fulfils a line which only has the product
	// it sells under. The others are asked only for a line that names them.
	byProduct bool
}

var apps = []app{
	{plugincaps.CapTicketBilling, "Event Ticketing", func(l plugincaps.BillingLine) bool { return l.TicketTypeID != "" }, true},
	{plugincaps.CapBookingBilling, "Appointment Bookings", func(l plugincaps.BillingLine) bool { return l.AppointmentID != "" }, false},
	{plugincaps.CapMembershipBilling, "Member Management", func(l plugincaps.BillingLine) bool { return l.MembershipPeriodID != "" }, false},
}

// ItemLines reads a document's stored items into billing lines, each with
// its net per unit after its own discount.
func ItemLines(items any) ([]plugincaps.BillingLine, error) {
	parsed, err := orderbilling.ParseLines(items)
	if err != nil {
		return nil, err
	}
	raw := conv.ExtractItems(items)
	out := make([]plugincaps.BillingLine, 0, len(parsed))
	for i, l := range parsed {
		var row map[string]any
		if i < len(raw) {
			row, _ = raw[i].(map[string]any)
		}
		line := plugincaps.BillingLine{
			Line:               i,
			ProductID:          l.ProductID,
			TicketTypeID:       strings.TrimSpace(conv.AsString(row[FieldTicketType])),
			AppointmentID:      strings.TrimSpace(conv.AsString(row[FieldAppointment])),
			MembershipPeriodID: strings.TrimSpace(conv.AsString(row[FieldMembershipPeriod])),
			Quantity:           l.Quantity,
		}
		if l.Quantity > 0 {
			line.UnitNet = l.Net(4) / l.Quantity
		}
		out = append(out, line)
	}
	return out, nil
}

// Bill fulfils the tickets, bookings and memberships the source's lines sell.
func Bill(ctx context.Context, reg pluginkit.ServiceRegistry, src plugincaps.BillingSource, lines []plugincaps.BillingLine) ([]plugincaps.BilledItem, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	var out []plugincaps.BilledItem
	for _, a := range apps {
		named := names(lines, a)
		if !named && !a.byProduct {
			continue
		}
		port, err := pluginkit.Resolve[plugincaps.SourceBillingPort](ctx, reg, a.capability)
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			if named {
				return nil, appOff(src, a)
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		items, err := port.BillSource(ctx, src, lines)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	return out, nil
}

// Reverse takes units of the source back from every app that billed them.
func Reverse(ctx context.Context, reg pluginkit.ServiceRegistry, src plugincaps.BillingSource, rev plugincaps.BillingReversal) error {
	return each(ctx, reg, func(port plugincaps.SourceBillingPort) error {
		return port.ReverseSource(ctx, src, rev)
	})
}

// Undo puts back what Reverse took under rev.Ref.
func Undo(ctx context.Context, reg pluginkit.ServiceRegistry, src plugincaps.BillingSource, rev plugincaps.BillingReversal) error {
	return each(ctx, reg, func(port plugincaps.SourceBillingPort) error {
		return port.UndoReversal(ctx, src, rev)
	})
}

// each asks every app that is built in, on or off: what an app sold while it
// was on has to end with the money that was given back, and nothing asks again
// when it is switched on.
func each(ctx context.Context, reg pluginkit.ServiceRegistry, fn func(plugincaps.SourceBillingPort) error) error {
	for _, a := range apps {
		svc, err := reg.Get(ctx, a.capability)
		if errors.Is(err, pluginkit.ErrNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("capability %q: %w", a.capability, err)
		}
		port, ok := svc.(plugincaps.SourceBillingPort)
		if !ok {
			return apperr.Internal(fmt.Sprintf("capability %q is %T, not a source billing port", a.capability, svc), nil)
		}
		if err := fn(port); err != nil {
			return err
		}
	}
	return nil
}

func names(lines []plugincaps.BillingLine, a app) bool {
	for _, l := range lines {
		if a.names(l) {
			return true
		}
	}
	return false
}

func appOff(src plugincaps.BillingSource, a app) error {
	doc := "This invoice"
	if src.Type == plugincaps.BillingSourceSale {
		doc = "This sale"
	}
	return apperr.Validation(doc + " bills " + strings.ToLower(a.name) + ". Turn the " + a.name + " app on to issue it.").
		WithDetails(map[string]any{"reason": "app_off", "app": a.name})
}
