package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

type recordingFlagWriter struct{ got map[string]bool }

func (w *recordingFlagWriter) SetCompanyFlags(_ context.Context, flags map[string]bool) error {
	w.got = flags
	return nil
}

// TestPosFeatureSwitches: the switches read the company's till features (gift
// cards, returns and discounts on, the customer display off by default) and a
// save writes only the switches it names.
func TestPosFeatureSwitches(t *testing.T) {
	reg := functions.NewRegistry()
	writer := &recordingFlagWriter{}
	RegisterPosFeatureSwitchFunctions(reg, writer)
	ctx := userCtx("owner", "company_admin")

	got, err := dispatchMap(t, reg, ctx, "getPosFeatureSwitches", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"gift_cards": true, "returns": true, "discounts": true, "customer_display": false, "hospitality_mode": false}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if _, err := dispatchMap(t, reg, ctx, "setPosFeatureSwitches", map[string]any{"returns": false, "customer_display": true, "hospitality_mode": true}); err != nil {
		t.Fatal(err)
	}
	if len(writer.got) != 3 || writer.got[posFlagReturns] != false || writer.got[posFlagCustomerDisplay] != true || writer.got[posFlagHospitalityMode] != true {
		t.Fatalf("saved flags = %v", writer.got)
	}
}
