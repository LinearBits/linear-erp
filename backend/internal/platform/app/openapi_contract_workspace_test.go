package app

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openAPIWorkspaceCreateFixtures(
	t *testing.T, ctx context.Context, pool *pgxpool.Pool, tenantID, companyID, userID string,
) map[string]map[string]any {
	t.Helper()
	documentID := uuid.NewString()
	eventID := uuid.NewString()
	ticketID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO documents (id, tenant_id, company_id, title, content, status)
		VALUES ($1, $2, $3, 'Contract reference document', 'Template instructions for the contract test.', 'draft')`,
		documentID, tenantID, companyID); err != nil {
		t.Fatalf("seed contract reference document: %v", err)
	}
	startsAt := time.Now().UTC().AddDate(0, 0, 7)
	if _, err := pool.Exec(ctx, `INSERT INTO events (id, tenant_id, company_id, name, starts_at, ends_at, capacity)
		VALUES ($1, $2, $3, 'Contract reference event', $4, $5, 30)`,
		eventID, tenantID, companyID, startsAt, startsAt.Add(time.Hour)); err != nil {
		t.Fatalf("seed contract reference event: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tickets (id, tenant_id, company_id, subject, description, status)
		VALUES ($1, $2, $3, 'Contract reference support ticket', 'Local fixture for ticket replies.', 'open')`,
		ticketID, tenantID, companyID); err != nil {
		t.Fatalf("seed contract reference ticket: %v", err)
	}
	return map[string]map[string]any{
		"approvalchain": {
			"name": "Contract purchase review", "record_type": "purchase_order",
			"stages": []map[string]any{{
				"name": "Supervisor", "required_approvals": 1,
				"approver": map[string]string{"type": "role", "role": "supervisor"},
			}},
		},
		"comment": {
			"content": "Contract discussion", "entity_type": "document", "entity_id": documentID,
		},
		"document": {"title": "New contract reference", "content": "Contract test content"},
		"documentversion": {
			"document_id": documentID, "version_number": "2", "title": "Second draft",
			"content": []map[string]any{{"type": "paragraph", "content": "Updated contract instructions"}},
		},
		"kbbookmark": {"document_id": documentID, "list_id": "contract-reading"},
		"notification": {
			"auth_user_id": userID, "title": "Contract notification", "message": "Review the contract fixture.",
		},
		"supportarticle": {
			"name": "Contract support article", "slug": "contract-support-article", "body": "Instructions for this contract fixture.",
		},
		"systemsetting": {
			"category": "workspace", "setting_key": "openapi_contract_fixture", "data_type": "json",
			"setting_value": map[string]bool{"enabled": true},
		},
		"template":      {"name": "Contract invoice", "category": "invoice", "content": "<p>Contract invoice</p>"},
		"ticketcomment": {"ticket_id": ticketID, "body": "Contract support reply"},
		"tickettype":    {"event_id": eventID, "name": "Contract event admission", "price": 5, "currency": "USD", "quantity_available": 10},
	}
}
