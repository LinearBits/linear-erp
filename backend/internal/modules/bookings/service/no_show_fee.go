package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/bookingsettings"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// missed reports a booking the customer did not come to. What it owes is kept
// where a cancelled booking's terms are, and settled the same way.
func missed(appt map[string]any) bool {
	return entityplugin.StatusOf(appt) == "no_show"
}

// missedNowKey carries the booking being marked no-show to the invoice that
// bills its fee: the stored booking still reads as kept until the mark is saved.
type missedNowKey struct{}

func missedNow(ctx context.Context, appointmentID string) bool {
	id, _ := ctx.Value(missedNowKey{}).(string)
	return id != "" && id == appointmentID
}

// feeName is what the fee of a cancelled or missed booking is called.
func feeName(appt map[string]any) string {
	if missed(appt) {
		return "No-show fee"
	}
	return "Cancellation fee"
}

// noShowFee is the part of price a customer who did not come owes, rounded as
// the booking's currency is.
func noShowFee(price, percent float64, currency string) float64 {
	if price <= 0 || percent <= 0 {
		return 0
	}
	return money.Round(price*min(percent, bookingsettings.MaxNoShowFeePercent)/100, money.Decimals(currency))
}

// noShowTerms records on data, a booking just marked no-show, the fee the
// company charges for one (Settings, Bookings). charge reports that an invoice
// can bill it now: the booking has a customer and nobody billed it. A booking
// already billed keeps the fee of what it was billed and staff give the rest
// back; one without a customer waits for staff too.
func noShowTerms(data map[string]any, price, percent float64, currency string) (fee float64, charge bool) {
	if fee = noShowFee(price, percent, currency); fee <= 0 {
		return 0, false
	}
	refund := max(0, 100-percent)
	data["cancellation_fee"], data["cancellation_refund_percent"] = fee, refund
	data["cancellation_status"] = cancellationOpen
	if alreadyBilled(data) != nil {
		if refund <= 0 {
			data["cancellation_status"] = cancellationSettled
		}
		return fee, false
	}
	return fee, strings.TrimSpace(conv.AsString(data["customer_id"])) != ""
}

// chargeNoShow bills the no-show fee of the booking just marked, as completing
// a booking bills its price: on an issued invoice, in the same transaction.
// The booking is marked whatever happens here. A fee that could not be worked
// out or billed is left for staff, who see why when they charge it.
func (s *Service) chargeNoShow(ctx context.Context, data map[string]any) {
	if data == nil || s.deps.CRUD == nil || cancellationStatus(data) != "" {
		return
	}
	err := db.WithSavepoint(ctx, func(ctx context.Context) error {
		settings, err := bookingsettings.Load(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
		if err != nil || settings.NoShowFeePercent <= 0 {
			return err
		}
		price, _, _, _, err := s.bookingPrice(ctx, data)
		if err != nil {
			return err
		}
		currency, err := s.bookingCurrency(ctx, data)
		if err != nil {
			return err
		}
		fee, charge := noShowTerms(data, price, settings.NoShowFeePercent, currency)
		if !charge {
			return nil
		}
		if err := pluginkit.AuthorizationFromRegistry(s.deps.Registry).CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
			//nolint:nilerr // intentional fallback/not-found return
			return nil
		}
		return s.chargeFee(context.WithValue(ctx, missedNowKey{}, conv.AsString(data["id"])), data, &Cancellation{Keep: fee})
	})
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "bookings.no_show_fee_not_charged",
			logging.ErrorAttr(err), slog.String("appointment_id", conv.AsString(data["id"])))
	}
}
