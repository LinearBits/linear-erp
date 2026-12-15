package workflowsettings

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type rows []map[string]any

func (r rows) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return r, int64(len(r)), nil
}

type failing struct{}

func (failing) List(context.Context, string, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, errors.New("db down")
}

func TestDefaultsAreTodaysBehaviour(t *testing.T) {
	d := Defaults()
	if d.RunHistoryRetentionDays != 0 || d.FailedRunNotify != NotifyOff || d.ApprovalReminderHours != 0 || d.ApprovalExpiryDays != 0 ||
		d.DefaultApprovers != ApproversSupervisorThenAdmin || !d.AllowAdminSelfApproval {
		t.Fatalf("defaults = %+v", d)
	}
}

func TestValidateRefusesValuesNothingCanRead(t *testing.T) {
	good := map[string]any{
		KeyRunHistoryRetentionDays: float64(90),
		KeyFailedRunNotify:         NotifyAdmins,
		KeyDefaultApprovers:        ApproversAdminOnly,
		KeyAllowAdminSelfApproval:  false,
		KeyApprovalReminderHours:   float64(24),
		KeyApprovalExpiryDays:      "14",
	}
	for key, value := range good {
		if err := Validate(key, value); err != nil {
			t.Errorf("Validate(%s, %v) = %v", key, value, err)
		}
	}
	bad := map[string]any{
		KeyRunHistoryRetentionDays: float64(7),
		KeyFailedRunNotify:         "everyone",
		KeyDefaultApprovers:        "cashier",
		KeyAllowAdminSelfApproval:  "maybe",
		KeyApprovalReminderHours:   float64(5),
		KeyApprovalExpiryDays:      float64(-1),
		"max_nodes":                float64(10),
	}
	for key, value := range bad {
		if err := Validate(key, value); err == nil {
			t.Errorf("Validate(%s, %v) accepted a bad value", key, value)
		}
	}
	if err := ValidateRow("workflow", KeyFailedRunNotify, `"admins"`); err != nil {
		t.Fatalf("JSON text from the settings page: %v", err)
	}
	if err := ValidateRow("pos", "anything", "x"); err != nil {
		t.Fatalf("another category must pass: %v", err)
	}
}

func TestLoadReadsTheCompanysRowsAndSkipsGarbage(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	got, err := Load(ctx, rows{
		{"company_id": "c1", "setting_key": KeyRunHistoryRetentionDays, "setting_value": json.RawMessage(`90`)},
		{"company_id": "c1", "setting_key": KeyFailedRunNotify, "setting_value": json.RawMessage(`"\"managers\""`)},
		{"company_id": "c1", "setting_key": KeyAllowAdminSelfApproval, "setting_value": json.RawMessage(`false`)},
		{"company_id": "c1", "setting_key": KeyDefaultApprovers, "setting_value": json.RawMessage(`"nobody"`)},
		{"company_id": "c2", "setting_key": KeyDefaultApprovers, "setting_value": json.RawMessage(`"admin_only"`)},
	}, "c1")
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{RunHistoryRetentionDays: 90, FailedRunNotify: NotifyManagers, DefaultApprovers: ApproversSupervisorThenAdmin, AllowAdminSelfApproval: false}
	if got != want {
		t.Fatalf("Load = %+v, want %+v", got, want)
	}
}

func TestCurrentFallsBackToDefaultsOnAFailedRead(t *testing.T) {
	SetReader(failing{})
	t.Cleanup(func() { SetReader(nil) })
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if got := Current(ctx); got != Defaults() {
		t.Fatalf("Current on a failed read = %+v", got)
	}
}
