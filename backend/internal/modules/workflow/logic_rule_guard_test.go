package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// logicRowPool serves the one workflow row of delegateWorkflowPool as a logic
// rule's draft row.
type logicRowPool struct{ delegateWorkflowPool }

func logicRowScan(dest ...any) error {
	if err := seedWorkflowScan(dest...); err != nil {
		return err
	}
	*(dest[9].(*string)) = "logic"
	return nil
}

func (p *logicRowPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "FROM workflows") && strings.Contains(sql, "LIMIT") {
		return &sliceRows{scan: logicRowScan}, nil
	}
	return p.delegateWorkflowPool.Query(ctx, sql, args...)
}

func (p *logicRowPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "FROM workflows") && !strings.Contains(sql, "COUNT(*)") {
		return mockRow{scanFunc: logicRowScan}
	}
	return p.delegateWorkflowPool.QueryRow(ctx, sql, args...)
}

// automator may read and manage automations; ruler may also read and edit
// logic rules.
func logicGuardAuthz(t *testing.T) {
	usePolicyAuthz(t, policyAuthz{grants: map[string]bool{
		"automator:workflow:view": true, "automator:workflow:edit": true, "automator:workflow:manage": true,
		"ruler:workflow:view": true, "ruler:workflowlogic:view": true, "ruler:workflowlogic:edit": true,
	}})
}

func roleCtx(role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u-" + role, Role: role})
}

// The automation routes answer a logic rule's row as not found to a caller
// who may read automations but not logic rules.
func TestAutomationRoutesHideLogicRulesWithoutTheLogicViewPermission(t *testing.T) {
	logicGuardAuthz(t)
	rules := &coreServiceBridge{svc: newDelegateTestHandler(t, txPool{&logicRowPool{delegateWorkflowPool{count: 1}}}).svc()}

	if _, err := rules.GetWorkflow(roleCtx("automator"), "wf-1"); !errors.Is(err, errNotFound) {
		t.Fatalf("GET logic row as automator err = %v, want not found", err)
	}
	if listed, err := rules.ListWorkflows(roleCtx("automator"), 1, 10); err != nil || len(listed) != 0 {
		t.Fatalf("list as automator = %d rows, %v: want the logic row left out", len(listed), err)
	}
	if wf, err := rules.GetWorkflow(roleCtx("ruler"), "wf-1"); err != nil || wf.Kind != "logic" {
		t.Fatalf("GET logic row as ruler = %+v, %v", wf, err)
	}
	if listed, err := rules.ListWorkflows(roleCtx("ruler"), 1, 10); err != nil || len(listed) != 1 {
		t.Fatalf("list as ruler = %d rows, %v: want the logic row", len(listed), err)
	}

	automations := &coreServiceBridge{svc: newDelegateTestHandler(t, txPool{&delegateWorkflowPool{count: 1}}).svc()}
	if wf, err := automations.GetWorkflow(roleCtx("automator"), "wf-1"); err != nil || wf.Kind != "automation" {
		t.Fatalf("GET automation as automator = %+v, %v", wf, err)
	}
}

// Only the logic edit permission changes a logic rule's row, whatever the
// caller may do to automations; the server itself (no user) is not asked.
func TestLogicRuleRowsChangeOnlyWithTheLogicEditPermission(t *testing.T) {
	logicGuardAuthz(t)
	svc := newUnitService()
	rule := &wftypes.Workflow{ID: "rule-1", Kind: "logic", CreatedBy: "u-automator"}

	if err := svc.mayChangeWorkflow(roleCtx("automator"), rule); !apperr.IsForbidden(err) {
		t.Fatalf("automator (its creator, workflow manager) err = %v, want forbidden", err)
	}
	if err := svc.mayChangeWorkflow(roleCtx("ruler"), rule); err != nil {
		t.Fatalf("ruler err = %v", err)
	}
	server := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if err := svc.mayChangeWorkflow(server, rule); err != nil {
		t.Fatalf("server err = %v", err)
	}
	if err := svc.workflowSvc().MayChangeWorkflow(roleCtx("automator"), rule); !apperr.IsForbidden(err) {
		t.Fatalf("service rule err = %v, want the host rule applied to logic rows", err)
	}
}
