package collectionsettings

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/collections"
)

type rows []map[string]any

func (r rows) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return r, int64(len(r)), nil
}

func row(key, value string) map[string]any {
	return map[string]any{"setting_key": key, "setting_value": value}
}

func TestLoad(t *testing.T) {
	got, err := Load(context.Background(), rows{}, "co")
	if err != nil || got.Automatic || got.Policy != collections.DefaultPolicy() || len(got.Messages) != 0 {
		t.Fatalf("a company that saved nothing: %+v, %v", got, err)
	}
	got, err = Load(context.Background(), rows{
		row(KeyAutomatic, "true"), row(KeyReminderDays, "3"), row(KeySecondNoticeDays, "10"),
		row(KeyFinalNoticeMessage, `"Pay now, {customer}."`), row(KeyReminderMessage, `"  "`), row("unknown", "1"),
	}, "co")
	if err != nil || !got.Automatic || got.Policy.ReminderDays != 3 || got.Policy.SecondNoticeDays != 10 || got.Policy.FinalNoticeDays != 45 {
		t.Fatalf("saved settings: %+v, %v", got, err)
	}
	if len(got.Messages) != 1 || got.Messages[collections.StageFinalNotice] != "Pay now, {customer}." {
		t.Fatalf("wording: %v", got.Messages)
	}
	got, _ = Load(context.Background(), rows{row(KeyReminderDays, "60")}, "co")
	if got.Policy != collections.DefaultPolicy() {
		t.Fatalf("days out of order were used: %+v", got.Policy)
	}
}

func TestValidate(t *testing.T) {
	for _, bad := range []struct {
		key   string
		value any
	}{
		{KeyReminderDays, 0.0}, {KeyReminderDays, 1.5}, {KeyEscalateDays, 366.0}, {KeyAutomatic, "maybe"}, {KeyReminderMessage, 3.0}, {"fee", 1.0},
	} {
		if Validate(bad.key, bad.value) == nil {
			t.Errorf("%s = %v was accepted", bad.key, bad.value)
		}
	}
	if err := ValidateRow("tax", "anything", "1"); err != nil {
		t.Errorf("another category: %v", err)
	}
	if err := ValidateDays(map[string]any{KeyReminderDays: "5", KeySecondNoticeDays: "5"}); err == nil {
		t.Error("two reminders on one day were accepted")
	}
	if err := ValidateDays(map[string]any{KeyReminderDays: "5"}); err != nil {
		t.Errorf("days in order: %v", err)
	}
}
