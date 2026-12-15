package audit

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestAuditRawEntryRedactsBeforePersistence(t *testing.T) {
	sink := &captureSink{ok: true}
	writer := NewWriterWithSink(sink)
	entry := Entry{TenantID: "T1", EntityType: "Webhook", EntityID: "W1", Action: "update", Metadata: map[string]any{"secret": "metadata-secret", "note": "Bearer sensitive-token"}, Changes: []ChangeSet{{Field: "password", OldValue: "previous-password", NewValue: "next-password"}, {Field: "note", NewValue: "Bearer sensitive-token"}}}
	writer.WriteEntry(context.Background(), entry)
	b, err := json.Marshal(sink.item.Payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"metadata-secret", "previous-password", "next-password", "sensitive-token"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("raw audit entry leaked: %s", b)
		}
	}
	if entry.Metadata["secret"] != "metadata-secret" || entry.Changes[0].NewValue != "next-password" {
		t.Fatal("audit redaction mutated caller state")
	}
}
