package service

import (
	"context"
	"fmt"
	"strings"

	reservationstypes "github.com/LinearBits/linear-erp/internal/modules/reservations/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/bookingsettings"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/visitmail"
)

// CustomerMail is the desk that emails guests about their table. A pending or
// draft reservation is not one the house agreed to yet, nor is one whose
// deposit is still to be paid, so its guest hears nothing until it is.
func CustomerMail(deps pluginkit.ServiceDeps) visitmail.Desk {
	return visitmail.Desk{
		Deps: deps, Entity: reservationstypes.EntityReservation, Noun: "reservation",
		On:      func(s bookingsettings.Settings) bool { return s.ReservationEmails },
		TextsOn: func(s bookingsettings.Settings) bool { return s.ReservationTexts },
		Read: func(_ context.Context, row map[string]any) (visitmail.Visit, error) {
			status := strings.ToLower(strings.TrimSpace(conv.AsString(row["status"])))
			v := visitmail.Visit{
				Title:    fmt.Sprintf("Table for %d", max(conv.ToInt(row["party_size"]), 1)),
				Expected: (status == "scheduled" || status == "confirmed") && depositStatus(row) != depositDue, Cancelled: status == "cancelled",
				Name: conv.AsString(row["name"]), Email: conv.AsString(row["contact_email"]),
				CustomerID: strings.TrimSpace(conv.AsString(row["customer_id"])),
				Phone:      conv.AsString(row["contact_phone"]),
			}
			at, ok := reservationTime(row["reservation_time"])
			if !ok {
				v.Expected, v.Cancelled = false, false
				return v, nil
			}
			v.Start, v.End = at, at.Add(turnOf(row))
			return v, nil
		},
	}
}
