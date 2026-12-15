package types

import "testing"

func TestReserveStockRequestNormalize(t *testing.T) {
	r := ReserveStockRequest{SessionID: "sess-1", Reason: "cart"}
	r.Normalize()
	if r.ReservationID != "sess-1" || r.Reason != "cart" {
		t.Fatalf("session hold: %+v", r)
	}

	r = ReserveStockRequest{ReservationID: "keep", SessionID: "sess-1", Reason: "manual"}
	r.Normalize()
	if r.ReservationID != "keep" || r.Reason != "manual" {
		t.Fatalf("should keep canonical fields: %+v", r)
	}
}
