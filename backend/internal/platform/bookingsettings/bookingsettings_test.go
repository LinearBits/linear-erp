package bookingsettings

import (
	"context"
	"testing"
)

type rows []map[string]any

func (r rows) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return r, 0, nil
}

func TestValidateRow(t *testing.T) {
	for key, raw := range map[string]any{
		KeyAppointmentEmails: "true", KeyReservationEmails: "false", KeyReminderHours: "0", KeyDepositReturn: "720", KeyNoShowFeePercent: "100",
	} {
		if err := ValidateRow(Category, key, raw); err != nil {
			t.Errorf("%s=%v: %v", key, raw, err)
		}
	}
	for key, raw := range map[string]any{KeyAppointmentEmails: `"yes"`, KeyReminderHours: "337", KeyDepositReturn: "721", "sms": "true"} {
		if ValidateRow(Category, key, raw) == nil {
			t.Errorf("%s=%v accepted", key, raw)
		}
	}
	for _, raw := range []any{"0", "12.5", float64(50), 100, `"25"`} {
		if err := ValidateRow(Category, KeyNoShowFeePercent, raw); err != nil {
			t.Errorf("a no-show fee of %v percent: %v", raw, err)
		}
	}
	for _, raw := range []any{"-1", "100.01", "true", `"half"`, "NaN", nil} {
		if ValidateRow(Category, KeyNoShowFeePercent, raw) == nil {
			t.Errorf("a no-show fee of %v percent accepted", raw)
		}
	}
	if err := ValidateRow("sales", "sms", "true"); err != nil {
		t.Errorf("another category's row: %v", err)
	}
}

func TestLoad(t *testing.T) {
	got, err := Load(context.Background(), rows{}, "c1")
	if err != nil || got != (Settings{ReminderHours: DefaultReminderHours, DepositReturnHours: DefaultDepositReturnHours}) {
		t.Fatalf("a company that chose nothing = %+v, %v; want no emails", got, err)
	}
	got, _ = Load(context.Background(), rows{
		{"setting_key": KeyReservationEmails, "setting_value": "true"},
		{"setting_key": KeyReminderHours, "setting_value": float64(3)},
		{"setting_key": KeyDepositReturn, "setting_value": "48"},
		{"setting_key": KeyAppointmentEmails, "setting_value": "broken"},
		{"setting_key": KeyNoShowFeePercent, "setting_value": "12.5"},
	}, "c1")
	if got != (Settings{ReservationEmails: true, ReminderHours: 3, DepositReturnHours: 48, NoShowFeePercent: 12.5}) {
		t.Fatalf("settings = %+v", got)
	}
	got, _ = Load(context.Background(), rows{{"setting_key": KeyNoShowFeePercent, "setting_value": "250"}}, "c1")
	if got.NoShowFeePercent != 0 {
		t.Fatalf("a fee past the whole price was kept: %+v", got)
	}
}
