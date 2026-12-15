package approvalchain

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// checkChainCompany refuses to save a chain outside a company: a chain routes
// the records of one company (approval_chains.company_id is required), and
// who may decide its stages is read from that company's members.
func checkChainCompany(ctx context.Context) error {
	if strings.TrimSpace(tenant.FromContext(ctx).CompanyID) == "" {
		return apperr.Validation("choose the company the approval chain is for: a chain routes the records of one company")
	}
	return nil
}

// checkStageCapacity refuses an active chain with a stage that asks for more
// approvals than there are people who may give them (UsersWhoMayDecide: its
// approver, and whom it escalates to). Each approval of a stage comes from a
// different user (Authorize), so such a stage would wait forever. An inactive
// chain routes nothing; it is checked when it is turned on.
func checkStageCapacity(ctx context.Context, q rowQuerier, doc map[string]any, stages []Stage) error {
	if active, set := doc["is_active"]; set && active != nil && !conv.ToBool(active) {
		return nil
	}
	for i, stage := range stages {
		// One approval can always be given: company administrators decide
		// every role stage, and a named approver was checked to be able to.
		if stage.RequiredApprovals <= 1 {
			continue
		}
		tokens := []string{stage.Approver.Token()}
		if stage.EscalateTo != nil {
			tokens = append(tokens, stage.EscalateTo.Token())
		}
		deciders, err := UsersWhoMayDecide(ctx, q, tokens, nil)
		if err != nil {
			return err
		}
		if len(deciders) < stage.RequiredApprovals {
			return apperr.Validation(fmt.Sprintf(
				"stage %d (%s) needs %d approvals, but only %d %s in this company can approve it: lower the approvals it needs, or give its role to more people",
				i+1, stage.Name, stage.RequiredApprovals, len(deciders), peopleNoun(len(deciders))))
		}
	}
	return nil
}

func peopleNoun(n int) string {
	if n == 1 {
		return "person"
	}
	return "people"
}
