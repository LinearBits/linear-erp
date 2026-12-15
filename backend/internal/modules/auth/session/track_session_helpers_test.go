package session

import "testing"

func TestTrackSessionHeartbeatAction(t *testing.T) {
	if !isTrackSessionHeartbeatAction(" Heartbeat ") {
		t.Fatal("expected heartbeat")
	}
	if isTrackSessionHeartbeatAction("logout") {
		t.Fatal("logout is not a heartbeat")
	}
	if employeeIDMatchingTenant(map[string]any{"id": "emp-2", "tenant_id": "other"}, "t1") != "" {
		t.Fatal("cross-tenant employee must be rejected")
	}
	if employeeIDMatchingTenant(map[string]any{"id": " emp-2 "}, "t1") != "emp-2" {
		t.Fatal("blank tenant should keep the employee id")
	}
}
