// Package bookingsettings is what a company chose about email to customers
// with an appointment or a table reservation (Settings > Bookings):
// system_settings rows of the "bookings" category. Nothing is emailed until
// the company switches it on.
package bookingsettings

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/workflowsettings"
)

// Category is the system_settings category of these settings.
const Category = "bookings"

// Setting keys.
const (
	KeyAppointmentEmails = "appointment_emails"
	KeyReservationEmails = "reservation_emails"
	KeyReminderHours     = "reminder_hours"
)

const (
	DefaultReminderHours = 24
	// MaxReminderHours is two weeks.
	MaxReminderHours = 336
)

// Settings are one company's choices.
type Settings struct {
	// AppointmentEmails and ReservationEmails: the customer is emailed when it
	// is booked, moved or cancelled, and reminded.
	AppointmentEmails bool
	ReservationEmails bool
	// ReminderHours is how long before the time the reminder goes; 0 is none.
	ReminderHours int
}

// Lister reads system_settings rows (plugincaps.CRUDPort satisfies it).
type Lister interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// Load reads the company's settings; a value never saved keeps its default.
func Load(ctx context.Context, crud Lister, companyID string) (Settings, error) {
	out := Settings{ReminderHours: DefaultReminderHours}
	rows, _, err := crud.List(ctx, "SystemSetting", map[string]any{
		"category": Category, "company_id": companyID, "__skip_total": true,
	}, 100, 0)
	if err != nil {
		return out, fmt.Errorf("read the booking settings: %w", err)
	}
	for _, row := range rows {
		key, value := strings.TrimSpace(conv.AsString(row["setting_key"])), workflowsettings.DecodeValue(row["setting_value"])
		if Validate(key, value) != nil {
			continue
		}
		switch key {
		case KeyAppointmentEmails:
			out.AppointmentEmails = value.(bool)
		case KeyReservationEmails:
			out.ReservationEmails = value.(bool)
		case KeyReminderHours:
			out.ReminderHours, _ = wholeNumber(value)
		}
	}
	return out, nil
}

// Validate checks one setting's decoded value. A key this package does not
// know is refused.
func Validate(key string, value any) error {
	switch key {
	case KeyAppointmentEmails, KeyReservationEmails:
		if _, ok := value.(bool); !ok {
			return apperr.Validation("emails to customers are on or off")
		}
	case KeyReminderHours:
		if n, ok := wholeNumber(value); !ok || n < 0 || n > MaxReminderHours {
			return apperr.Validation(fmt.Sprintf("remind customers 0 to %d hours before", MaxReminderHours))
		}
	default:
		return apperr.Validation(fmt.Sprintf("unknown bookings setting %q", key))
	}
	return nil
}

// ValidateRow validates a system_settings write: rows of other categories
// pass untouched.
func ValidateRow(category, key string, raw any) error {
	if strings.TrimSpace(category) != Category {
		return nil
	}
	return Validate(strings.TrimSpace(key), workflowsettings.DecodeValue(raw))
}

func wholeNumber(value any) (int, bool) {
	switch v := value.(type) {
	case float64:
		return int(v), v == float64(int(v))
	case int:
		return v, true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		return n, err == nil
	}
	return 0, false
}
