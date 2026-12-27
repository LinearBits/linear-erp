package workflow

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	logicdefaults "github.com/LinearBits/linear-erp/internal/modules/workflow/logic_defaults"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
)

const approvalRuleKind = "entity_type"

var approverAnswers = []string{"primary_approver_role", "secondary_approver_role"}

// lintApprovers warns of the roles the approval rule names that cannot decide
// what it sends them: a role that approves nothing, and one that may not open
// such a record. The company's administrators decide every request, so a rule
// with such a row still works, and so does one that could not be checked.
func (s *Service) lintApprovers(ctx context.Context, bundle *workflowbundle.Bundle) []decisiontable.LintIssue {
	if s.people.crud == nil {
		return nil
	}
	roles, err := approvalchain.LoadRoles(ctx, s.people.crud)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.approver_roles_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "workflow.lintApprovers"),
			slog.String(logging.FieldFailureStep, "list_roles"),
		)
		return []decisiontable.LintIssue{{
			Code: decisiontable.LintApproverRole, Severity: decisiontable.SeverityWarning,
			Message: "The approvers were not checked, because the roles of your company could not be read. Check again in a moment",
		}}
	}
	var issues []decisiontable.LintIssue
	for _, table := range bundle.Tables {
		issues = append(issues, lintApproverRows(ctx, sentForApproval(table.Content), roles)...)
	}
	return issues
}

func lintApproverRows(ctx context.Context, sent []sentRow, roles approvalchain.Roles) []decisiontable.LintIssue {
	usual := usualApprovers()
	var issues []decisiontable.LintIssue
	for _, row := range sent {
		warn := func(message string) {
			issues = append(issues, decisiontable.LintIssue{
				Code: decisiontable.LintApproverRole, Severity: decisiontable.SeverityWarning,
				Table: row.Table, Row: row.Number, Message: message,
			})
		}
		for _, name := range row.approvers {
			approver, err := approvalchain.ResolveApproverRole(name, roles)
			if err != nil {
				warn(apperr.ClientMessage(err))
				continue
			}
			var closed []string
			for _, kind := range row.kinds {
				if !usual[[2]string{approver.Role, kind}] && !roleMayOpen(ctx, approver, approvalchain.EntityOf(kind)) {
					closed = append(closed, recordfields.Noun(kind))
				}
			}
			if len(closed) > 0 {
				warn(fmt.Sprintf("“%s” may not open %s, so whoever has that role cannot look at what they approve. Name another role, or let this one see it",
					approverTitle(approver), strings.Join(closed, " or ")))
			}
		}
	}
	return issues
}

// sentRow is a row of the approval rule that sends records to somebody.
type sentRow struct {
	decisiontable.Row
	kinds, approvers []string
}

// sentForApproval lists the rows of a table that send something, with the kinds
// of records that reach them. The rule is put before some kinds only when it
// names them.
func sentForApproval(jdm []byte) []sentRow {
	named, err := plogic.DocumentTexts(jdm)
	if err != nil {
		return nil
	}
	asked := slices.DeleteFunc(slices.Clone(approvalchain.RecordTypes), func(kind string) bool {
		return approvalchain.AskedOnceNamed(kind) && !slices.Contains(named, kind)
	})
	var sent []sentRow
	table, left := "", asked
	for _, row := range decisiontable.Rows(jdm) {
		if row.Table != table {
			table, left = row.Table, asked
		}
		kinds := kindsSentBy(row, left)
		if onlyByKind(row) {
			left = slices.DeleteFunc(slices.Clone(left), func(kind string) bool { return slices.Contains(kinds, kind) })
		}
		if !strings.EqualFold(row.Answers["auto_approve"], "true") {
			sent = append(sent, sentRow{row, kinds, rolesNamedBy(row)})
		}
	}
	return sent
}

// usualApprovers are the roles the ERP's own rule sends a kind of record to.
// That one of them may not open it is nothing the company chose.
var usualApprovers = sync.OnceValue(func() map[[2]string]bool {
	usual := map[[2]string]bool{}
	for _, row := range sentForApproval(logicdefaults.ApprovalRouteJDM) {
		for _, role := range row.approvers {
			for _, kind := range row.kinds {
				usual[[2]string{role, kind}] = true
			}
		}
	}
	return usual
})

// kindsSentBy are the kinds of records among left that a row speaks of.
func kindsSentBy(row decisiontable.Row, left []string) []string {
	condition := row.Conditions[approvalRuleKind]
	if condition == "" {
		if row.AfterStep {
			return nil
		}
		return left
	}
	texts := plogic.TextsIn(condition)
	except := strings.Contains(condition, "!=") || strings.Contains(condition, "not ")
	var kinds []string
	for _, kind := range left {
		if slices.Contains(texts, kind) != except {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

// onlyByKind reports a row that asks for nothing but the kind of record, so
// that no such record reaches a row below it.
func onlyByKind(row decisiontable.Row) bool {
	return len(row.Conditions) == 0 || (len(row.Conditions) == 1 && row.Conditions[approvalRuleKind] != "")
}

func rolesNamedBy(row decisiontable.Row) []string {
	var names []string
	for _, answer := range approverAnswers {
		for _, name := range plogic.TextsIn(row.Answers[answer]) {
			if name = strings.TrimSpace(name); name != "" && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// roleMayOpen reports whether somebody with only this role may open records of
// entity.
func roleMayOpen(ctx context.Context, approver approvalchain.Approver, entity string) bool {
	role, custom := approver.Role, ""
	if approver.BaseRole != "" {
		role, custom = approver.BaseRole, approver.Role
	}
	return slices.ContainsFunc(append([]string{entity}, entitypolicy.ParentPermissionResources(entity)...), func(resource string) bool {
		return authcore.CheckPermissionForRole(ctx, role, custom, role, resource, authcore.ActionView)
	})
}

func approverTitle(approver approvalchain.Approver) string {
	if approver.Name != "" {
		return approver.Name
	}
	return recordfields.Phrase(approver.Role)
}
