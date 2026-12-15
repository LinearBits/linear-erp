package service

import (
	"context"
	"fmt"
	"testing"
)

// Whoever sent a record for approval is found on both kinds of request: one a
// chain routes (requesters in the chain snapshot) and one a rule routes
// (requesters in the payload).
func TestRequestedBy(t *testing.T) {
	chain := map[string]any{"chain": map[string]any{
		"id": "default:leave_request", "name": "Leave approval",
		"stages":        []any{map[string]any{"name": "Company admin", "approver": map[string]any{"type": "role", "role": "company_admin"}, "required_approvals": 1}},
		"requester_ids": []any{"hr-officer", "employee"},
	}}
	if !requestedBy(chain, "employee") || !requestedBy(chain, "hr-officer") {
		t.Fatal("a chain request's requesters must be recognised")
	}
	if requestedBy(chain, "someone-else") {
		t.Fatal("another user is not the requester")
	}
	routed := map[string]any{"raw_payload": map[string]any{"requester_ids": []any{"payroll-officer"}}}
	if !requestedBy(routed, "payroll-officer") || requestedBy(routed, "someone-else") {
		t.Fatal("a routed request's requesters come from its payload")
	}
	if !requestedBy(map[string]any{"created_by_id": "u1"}, "u1") {
		t.Fatal("whoever created the request row is its requester")
	}
}

type pagedRequests struct{ rows []map[string]any }

func (p pagedRequests) ListData(_ context.Context, _ map[string]any, limit, offset int32) ([]map[string]any, error) {
	if int(offset) >= len(p.rows) {
		return nil, nil
	}
	return p.rows[offset:min(int(offset+limit), len(p.rows))], nil
}

// In a busy company the caller's request may be older than the newest page of
// the company's requests: it is still found.
func TestListMyApprovalRequests_ReadsPastTheNewestPage(t *testing.T) {
	var rows []map[string]any
	for i := range 450 {
		rows = append(rows, map[string]any{"id": fmt.Sprintf("r%d", i), "created_by_id": "someone-else"})
	}
	rows = append(rows, map[string]any{"id": "mine", "created_by_id": "me"})
	items, err := listMyApprovalRequests(context.Background(), pagedRequests{rows: rows}, nil, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0]["id"] != "mine" {
		t.Fatalf("my requests = %+v, want the one past the newest pages", items)
	}
}
