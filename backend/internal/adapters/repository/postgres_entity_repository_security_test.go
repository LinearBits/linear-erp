package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const testApprovalTable = "fake_approval_workflows"
const testApprovalWorkflowID = "11111111-1111-1111-1111-111111111111"

func registerTestApprovalWorkflowEntity(t *testing.T) {
	t.Helper()
	entityregistry.Register(entityregistry.EntityDefinition{Name: "ApprovalWorkflow", TableName: testApprovalTable})
	entitypolicy.Register("approvalworkflow", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
	})
}

func newApprovalWorkflowRepo(row map[string]any) *PostgresEntityRepository {
	repo := &PostgresEntityRepository{db: &approvalWorkflowGetPool{row: row}}
	seedTestTableColumns(repo, testApprovalTable, "id", "status", "required_approvers", "tenant_id", "company_id")
	return repo
}

func approvalWorkflowCtx(role string, breakGlass bool) context.Context {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t-1",
		CompanyID: "c-1",
		UserID:    "u-1",
		Role:      role,
	})
	if breakGlass {
		ctx = breakglass.WithContext(ctx, true, "incident response")
	}
	return ctx
}

func TestValidateApprovalWorkflowUpdate_PlatformAdminRequiresBreakGlass(t *testing.T) {
	registerTestApprovalWorkflowEntity(t)
	repo := newApprovalWorkflowRepo(map[string]any{
		"id":                 testApprovalWorkflowID,
		"status":             "pending",
		"required_approvers": []any{"manager"},
		"tenant_id":          "t-1",
		"company_id":         "c-1",
	})
	ctx := approvalWorkflowCtx("platform_admin", false)

	err := repo.validateApprovalWorkflowUpdate(ctx, testApprovalWorkflowID, map[string]any{"status": "approved"})
	if err == nil {
		t.Fatal("expected platform admin without break-glass to be forbidden")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	if !strings.Contains(err.Error(), "break-glass headers") {
		t.Fatalf("unexpected error message: %v", err)
	}
}

func TestValidateApprovalWorkflowUpdate_PlatformAdminBreakGlassAllows(t *testing.T) {
	registerTestApprovalWorkflowEntity(t)
	repo := newApprovalWorkflowRepo(map[string]any{
		"id":                 testApprovalWorkflowID,
		"status":             "pending",
		"required_approvers": []any{"manager"},
		"tenant_id":          "t-1",
		"company_id":         "c-1",
	})
	ctx := approvalWorkflowCtx("platform_admin", true)

	if err := repo.validateApprovalWorkflowUpdate(ctx, testApprovalWorkflowID, map[string]any{"status": "approved"}); err != nil {
		t.Fatalf("expected break-glass platform admin override to pass, got %v", err)
	}
}

func TestValidateApprovalWorkflowUpdate_RequiredApproverAllowed(t *testing.T) {
	registerTestApprovalWorkflowEntity(t)
	repo := newApprovalWorkflowRepo(map[string]any{
		"id":                 testApprovalWorkflowID,
		"status":             "pending",
		"required_approvers": []any{"manager", "accountant"},
		"tenant_id":          "t-1",
		"company_id":         "c-1",
	})
	ctx := approvalWorkflowCtx("manager", false)

	if err := repo.validateApprovalWorkflowUpdate(ctx, testApprovalWorkflowID, map[string]any{"status": "approved"}); err != nil {
		t.Fatalf("expected designated approver to pass, got %v", err)
	}
}

func TestValidateApprovalWorkflowUpdate_NonApproverRejected(t *testing.T) {
	registerTestApprovalWorkflowEntity(t)
	repo := newApprovalWorkflowRepo(map[string]any{
		"id":                 testApprovalWorkflowID,
		"status":             "pending",
		"required_approvers": []any{"manager"},
		"tenant_id":          "t-1",
		"company_id":         "c-1",
	})
	ctx := approvalWorkflowCtx("cashier", false)

	err := repo.validateApprovalWorkflowUpdate(ctx, testApprovalWorkflowID, map[string]any{"status": "approved"})
	if err == nil {
		t.Fatal("expected non-approver to be forbidden")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}

func TestParseApproverRoles_NormalizesMixedInputs(t *testing.T) {
	got := parseApproverRoles([]any{" Manager ", "accountant"})
	if len(got) != 2 || got[0] != "manager" || got[1] != "accountant" {
		t.Fatalf("unexpected parsed roles: %#v", got)
	}
	got = parseApproverRoles(`["supervisor","viewer"]`)
	if len(got) != 2 || got[0] != "supervisor" || got[1] != "viewer" {
		t.Fatalf("unexpected JSON string roles: %#v", got)
	}
}

type approvalWorkflowGetPool struct {
	row map[string]any
}

func (p *approvalWorkflowGetPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("not implemented")
}

func (p *approvalWorkflowGetPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("not implemented")
}

func (p *approvalWorkflowGetPool) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	return approvalWorkflowJSONRow{row: p.row}
}

func (p *approvalWorkflowGetPool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("not implemented")
}

func (p *approvalWorkflowGetPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

type approvalWorkflowJSONRow struct {
	row map[string]any
}

func (r approvalWorkflowJSONRow) Scan(dest ...any) error {
	raw, err := json.Marshal(r.row)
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
