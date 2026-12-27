package route

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CompanyRule answers approvalchain with the company's own approval.route rule,
// for the records that are submitted to a chain and not to the rule itself.
type CompanyRule struct{}

func (CompanyRule) Names(ctx context.Context, recordType string) (bool, error) {
	texts, err := runner.OwnTexts(ctx, ApprovalRouteLogicKey)
	if err != nil {
		return false, fmt.Errorf("read the approval rule: %w", err)
	}
	return slices.ContainsFunc(texts, func(text string) bool {
		return strings.EqualFold(strings.TrimSpace(text), recordType)
	}), nil
}

// Route is the rule's answer as a chain: one stage any of its approvers
// decides. A rule that cannot be worked out sends the record to the default
// approvers, as for a record that is submitted to it.
func (CompanyRule) Route(ctx context.Context, repo plugincaps.CRUDPort, recordType string, amount float64) (*approvalchain.Chain, error) {
	input := approvalRouteInput(recordType, approvalchain.RecordID(ctx), amount, tenant.FromContext(ctx).Role)
	decided := evaluateApprovalRouteTable(ctx, recordType, input, time.Now())
	if decided.AutoApprove {
		return nil, nil
	}
	approvers, err := approversOf(ctx, repo, recordType, decided.ApproverChain)
	if err != nil {
		return nil, err
	}
	return &approvalchain.Chain{
		ID: approvalchain.RuleRouteID, Name: "Approval rule", RecordType: recordType, Active: true,
		Stages: []approvalchain.Stage{{Name: "Approval", Approver: approvers[0], Others: approvers[1:], RequiredApprovals: 1}},
	}, nil
}

// approversOf are the roles a rule named that can decide, the default approvers
// when none of them can.
func approversOf(ctx context.Context, repo plugincaps.CRUDPort, recordType string, named []string) ([]approvalchain.Approver, error) {
	roles, err := approvalchain.LoadRoles(ctx, repo)
	if err != nil {
		return nil, err
	}
	var out []approvalchain.Approver
	for _, name := range named {
		approver, err := approvalchain.ResolveApproverRole(name, roles)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "approvalroute.role_cannot_approve",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "route.CompanyRule.Route"),
				slog.String(logging.FieldFailureStep, "resolve_role"),
				slog.String("record_type", recordType), slog.String("role", name),
			)
			continue
		}
		out = append(out, approver)
	}
	if len(out) > 0 {
		return out, nil
	}
	for _, role := range approvalchain.DefaultApproverRoles(ctx, recordType) {
		out = append(out, approvalchain.Approver{Type: approvalchain.ApproverRole, Role: role})
	}
	return out, nil
}
