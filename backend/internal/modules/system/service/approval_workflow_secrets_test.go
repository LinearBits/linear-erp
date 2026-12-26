package service

import (
	"encoding/json"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestRejectForbiddenApprovalPayloadWrite(t *testing.T) {
	if err := rejectForbiddenApprovalPayloadWrite(
		map[string]any{"entity_type": "POSApproval"},
		map[string]any{"raw_payload": map[string]any{"note": "hi"}},
	); !apperr.IsForbidden(err) {
		t.Fatalf("POSApproval raw_payload write: got %v, want forbidden", err)
	}
	for _, key := range forbiddenApprovalPayloadKeys {
		if err := rejectForbiddenApprovalPayloadWrite(
			map[string]any{"entity_type": "expense"},
			map[string]any{"raw_payload": map[string]any{key: "forged"}},
		); !apperr.IsForbidden(err) {
			t.Fatalf("key %q: got %v, want forbidden", key, err)
		}
	}
	if err := rejectForbiddenApprovalPayloadWrite(
		map[string]any{"entity_type": "expense"},
		map[string]any{"raw_payload": map[string]any{"note": "safe"}},
	); err != nil {
		t.Fatalf("safe note update rejected: %v", err)
	}
}

func TestStripApprovalSecrets(t *testing.T) {
	rows := []map[string]any{
		{"id": "1", "approval_token": "tok-top", "raw_payload": map[string]any{"approval_token": "tok-map", "note": "ok"}},
		{"id": "2", "raw_payload": `{"approval_token":"tok-str","note":"ok"}`},
		{"id": "3", "raw_payload": []byte(`{"approval_token":"tok-bytes","note":"ok"}`)},
		{"id": "4", "raw_payload": json.RawMessage(`{"approval_token":"tok-raw","note":"ok"}`)},
	}
	stripApprovalSecrets(rows...)
	if _, ok := rows[0]["approval_token"]; ok {
		t.Fatal("top-level approval_token leaked")
	}
	if m := rows[0]["raw_payload"].(map[string]any); m["approval_token"] != nil || m["note"] != "ok" {
		t.Fatalf("map raw_payload = %+v", m)
	}
	if s := rows[1]["raw_payload"].(string); s != `{"note":"ok"}` {
		t.Fatalf("string raw_payload = %q", s)
	}
	if b := string(rows[2]["raw_payload"].([]byte)); b != `{"note":"ok"}` {
		t.Fatalf("bytes raw_payload = %q", b)
	}
	if r := string(rows[3]["raw_payload"].(json.RawMessage)); r != `{"note":"ok"}` {
		t.Fatalf("RawMessage raw_payload = %q", r)
	}
}
