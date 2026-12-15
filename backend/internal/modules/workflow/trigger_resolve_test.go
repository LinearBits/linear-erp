package workflow

import (
	"testing"
)

func TestNormalizeTriggerKey(t *testing.T) {
	if got := normalizeTriggerKey("trigger:pos.session.closed", ""); got != "pos.session.closed" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeTriggerKey("wf-id", "inventory.stock_movement_recorded"); got != "inventory.stock_movement_recorded" {
		t.Fatalf("got %q", got)
	}
}

func TestIsTriggerKeyRequest(t *testing.T) {
	if !isTriggerKeyRequest("trigger:pos.session.closed", "pos.session.closed") {
		t.Fatal("expected trigger key request")
	}
	if isTriggerKeyRequest("wf-eod-report", "") {
		t.Fatal("expected direct workflow id request")
	}
}
