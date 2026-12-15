package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type auditInsertPool struct {
	lastSQL  string
	lastArgs []any
}

func (p *auditInsertPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("not implemented")
}

func (p *auditInsertPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("not implemented")
}

func (p *auditInsertPool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.lastSQL = sql
	p.lastArgs = append([]any{}, args...)
	return auditJSONRow{}
}

func (p *auditInsertPool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("not implemented")
}

func (p *auditInsertPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

type auditJSONRow struct{}

func (auditJSONRow) Scan(dest ...any) error {
	raw, err := json.Marshal(map[string]any{
		"id": "audit-1", "tenant_id": "t1", "action": "login",
	})
	if err != nil {
		return err
	}
	ptr, ok := dest[0].(*[]byte)
	if !ok {
		return errors.New("expected *[]byte dest")
	}
	*ptr = raw
	return nil
}

func TestCreate_AuditLog_NormalizesJSONBColumns(t *testing.T) {
	const entity = "auditlog"
	const table = "audit_logs_fake_test"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})
	entitypolicy.Register(entity, entitypolicy.Behavior{TenantScoped: true})

	pool := &auditInsertPool{}
	repo := &PostgresEntityRepository{db: pool}
	seedTestTableColumns(repo, table, "id", "tenant_id", "action", "changes", "permission_changes", "created_at", "updated_at")

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "tenant_admin",
	})
	got, err := repo.Create(ctx, entity, map[string]any{
		"action":  "login",
		"changes": nil,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got["action"] != "login" {
		t.Fatalf("got %#v", got)
	}
	if !strings.Contains(pool.lastSQL, "changes") {
		t.Fatalf("expected changes column in SQL, got %q", pool.lastSQL)
	}
	foundEmptyMap := false
	for _, arg := range pool.lastArgs {
		if m, ok := arg.(map[string]any); ok && len(m) == 0 {
			foundEmptyMap = true
			break
		}
	}
	if !foundEmptyMap {
		t.Fatalf("expected empty map arg for JSONB defaults, args=%#v", pool.lastArgs)
	}
}

func TestEntityRowPolicy_BeforeCreate_UserRoleValidation(t *testing.T) {
	repo := &PostgresEntityRepository{}
	hook := &entityRowPolicy{repo: repo}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{Role: "cashier"})
	err := hook.BeforeCreate(ctx, "userrole", map[string]any{"role_type": "manager"})
	if err == nil {
		t.Fatal("cashier should not assign manager role")
	}
}

func TestEntityRowPolicy_BeforeCreate_AllowsValidAssignment(t *testing.T) {
	repo := &PostgresEntityRepository{}
	hook := &entityRowPolicy{repo: repo}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{Role: "manager", CompanyID: "c1"})
	err := hook.BeforeCreate(ctx, "userrole", map[string]any{"role_type": "cashier"})
	if err != nil {
		t.Fatalf("manager assigning cashier should pass: %v", err)
	}
}

func TestEntityRowPolicy_BeforeCreate_ApprovalWorkflowRequiresEntity(t *testing.T) {
	repo := &PostgresEntityRepository{}
	hook := &entityRowPolicy{repo: repo}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{Role: "manager"})
	err := hook.BeforeCreate(ctx, "approvalworkflow", map[string]any{"status": "pending"})
	if err == nil {
		t.Fatal("expected validation error for missing entity_type/entity_id")
	}
	err = hook.BeforeCreate(ctx, "approvalworkflow", map[string]any{
		"entity_type": "PurchaseOrder",
		"entity_id":   "po-1",
	})
	if err != nil {
		t.Fatalf("valid approval workflow create should pass: %v", err)
	}
}

func TestEntityRowPolicy_BeforeDelete_DocumentRequiresFetch(t *testing.T) {
	const entity = "document"
	const table = "documents_fake_rowpolicy"
	const id = "11111111-1111-1111-1111-111111111111"
	entityregistry.Register(entityregistry.EntityDefinition{Name: entity, TableName: table})

	repo := &PostgresEntityRepository{
		db: &recordingPool{
			queryRow: jsonScanRow{data: map[string]any{
				"id": id, "tenant_id": "t1", "company_id": "c1",
			}},
		},
	}
	seedTestTableColumns(repo, table, "id", "tenant_id", "company_id")
	hook := &entityRowPolicy{repo: repo}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", Role: "manager",
	})
	if err := hook.BeforeDelete(ctx, entity, id); err != nil {
		t.Fatalf("expected scoped delete to pass: %v", err)
	}
}

func TestEntityRowPolicy_BeforeDelete_UserRoleFailsClosedWithoutRepository(t *testing.T) {
	hook := &entityRowPolicy{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", Role: "company_admin",
	})
	if err := hook.BeforeDelete(ctx, "userrole", "11111111-1111-1111-1111-111111111111"); err == nil || !apperr.IsForbidden(err) {
		t.Fatalf("expected unavailable user role delete policy to fail closed, got %v", err)
	}
}

func TestCheckDocumentReview(t *testing.T) {
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	reviewer := tenant.Scope{TenantID: "t1", UserID: "rev"}
	pending := map[string]any{"approval_status": "pending_review", "author_id": "auth", "created_by_id": "auth"}
	cases := []struct {
		name    string
		stored  map[string]any
		scope   tenant.Scope
		patch   map[string]any
		wantErr bool
		stamped bool
	}{
		{"reviewer approves", pending, reviewer, map[string]any{"approval_status": "approved", "reviewed_by": "someone"}, false, true},
		{"author approves own", pending, tenant.Scope{UserID: "auth"}, map[string]any{"approval_status": "approved"}, true, false},
		{"creator approves with spoofed author", map[string]any{"approval_status": "pending_review", "author_id": "other", "created_by_id": "rev"}, reviewer, map[string]any{"approval_status": "rejected"}, true, false},
		{"not pending", map[string]any{"approval_status": "draft", "author_id": "auth"}, reviewer, map[string]any{"approval_status": "approved"}, true, false},
		{"no session user", pending, tenant.Scope{}, map[string]any{"approval_status": "changes_requested"}, true, false},
		{"echoed decision", map[string]any{"approval_status": "approved", "author_id": "auth"}, tenant.Scope{UserID: "auth"}, map[string]any{"approval_status": "approved", "reviewed_by": "auth"}, false, false},
		{"submit for review", map[string]any{"approval_status": "draft", "author_id": "auth"}, tenant.Scope{UserID: "auth"}, map[string]any{"approval_status": "pending_review", "review_date": "x"}, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := checkDocumentReview(tc.stored, tc.scope, tc.patch, now)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if tc.stamped {
				if tc.patch["reviewed_by"] != tc.scope.UserID || tc.patch["review_date"] != now {
					t.Fatalf("review not stamped from session: %#v", tc.patch)
				}
				return
			}
			if _, ok := tc.patch["reviewed_by"]; ok {
				t.Fatalf("reviewed_by must not be client-set: %#v", tc.patch)
			}
			if _, ok := tc.patch["review_date"]; ok {
				t.Fatalf("review_date must not be client-set: %#v", tc.patch)
			}
		})
	}
}

func TestGuardDocumentReviewCreate(t *testing.T) {
	if err := guardDocumentReviewCreate(map[string]any{"title": "x", "approval_status": "approved"}); err == nil {
		t.Fatal("expected a pre-approved create to be rejected")
	}
	data := map[string]any{"title": "x", "approval_status": "draft", "reviewed_by": "u", "review_date": "d"}
	if err := guardDocumentReviewCreate(data); err != nil {
		t.Fatalf("draft create: %v", err)
	}
	if _, ok := data["reviewed_by"]; ok {
		t.Fatal("reviewed_by must be stripped on create")
	}
}
