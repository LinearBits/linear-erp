package crud

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
)

type auditCaptureRepo struct {
	entitystore.EntityRepository
	payload map[string]any
}

func (r *auditCaptureRepo) Create(_ context.Context, _ string, payload map[string]any) (map[string]any, error) {
	r.payload = payload
	return payload, nil
}

func TestAuditRepositoryWriterRedactsMetadata(t *testing.T) {
	repo := &auditCaptureRepo{}
	payload := map[string]any{"secret": "private-webhook-credential", "note": "Bearer private-token", "nested": map[string]any{"password": "private-password"}}
	NewRepoAuditWriter(repo).WriteCreate(context.Background(), "Webhook", "W1", payload)
	b, err := json.Marshal(repo.payload)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private-webhook-credential", "private-token", "private-password"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("secret persisted to audit log: %s", b)
		}
	}
	if payload["secret"] != "private-webhook-credential" {
		t.Fatal("redaction mutated business row")
	}
	NewRepoAuditWriter(repo).WriteEntry(context.Background(), audit.Entry{Metadata: payload})
	if strings.Contains(string(repo.payload["metadata"].(json.RawMessage)), "private-webhook-credential") {
		t.Fatal("raw entry bypassed audit redaction")
	}
}

func TestAuditRepositoryWriterUsesStoredImpersonationFields(t *testing.T) {
	repo := &auditCaptureRepo{}
	NewRepoAuditWriter(repo).WriteEntry(context.Background(), audit.Entry{
		UserID: "actor-id", ImpersonatorID: "operator-id", ImpersonatorRole: "platform_admin",
	})
	if repo.payload["actor_id"] != "actor-id" || repo.payload["impersonator_id"] != "operator-id" || repo.payload["impersonator_role"] != "platform_admin" {
		t.Fatalf("audit payload lost the actor or impersonator: %+v", repo.payload)
	}
	if _, exists := repo.payload["is_impersonated"]; exists {
		t.Fatal("audit payload includes an inferred field absent from storage")
	}
}
