package repository

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy/rowpolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type entityRowPolicy struct {
	repo *PostgresEntityRepository
}

func (h *entityRowPolicy) BeforeCreate(ctx context.Context, entityKey string, data map[string]any) error {
	key := entitypolicy.NormalizeEntity(entityKey)
	if isCompanyEntity(key) {
		applyDefaultCompanyLogo(data)
		return normalizeCompanyCurrency(data, true)
	}
	if rowpolicy.IsGovernedMutation(ctx, entityKey) {
		return nil
	}
	switch key {
	case "userrole":
		return validateUserRoleAssignment(tenant.FromContext(ctx), data)
	case "approvalworkflow":
		return validateApprovalWorkflowCreate(data)
	case "document":
		return guardDocumentReviewCreate(data)
	default:
		return nil
	}
}

func (h *entityRowPolicy) BeforeUpdate(ctx context.Context, entityKey, id string, data map[string]any) error {
	key := entitypolicy.NormalizeEntity(entityKey)
	if isCompanyEntity(key) {
		return normalizeCompanyCurrency(data, false)
	}
	if rowpolicy.IsGovernedMutation(ctx, entityKey) {
		return nil
	}
	scope := tenant.FromContext(ctx)
	switch key {
	case "userrole":
		if len(data) == 0 {
			return nil
		}
		if err := validateUserRoleAssignment(scope, data); err != nil {
			return err
		}
		if h == nil || h.repo == nil {
			return apperr.Forbidden("user role update policy unavailable")
		}
		if err := h.repo.validateUserRoleMutationCompanyScope(ctx, id, scope); err != nil {
			return logRowPolicyInfraErr(ctx, "db.rowpolicy.userrole_scope_failed", "BeforeUpdate", err)
		}
		if err := h.repo.validateUserRoleStatusActivation(ctx, id, scope, data); err != nil {
			return logRowPolicyInfraErr(ctx, "db.rowpolicy.userrole_activation_failed", "BeforeUpdate", err)
		}
		return nil
	case "approvalworkflow":
		if h == nil || h.repo == nil {
			return apperr.Forbidden("approval workflow update policy unavailable")
		}
		if err := h.repo.validateApprovalWorkflowUpdate(ctx, id, data); err != nil {
			return logRowPolicyInfraErr(ctx, "db.rowpolicy.approval_update_failed", "BeforeUpdate", err)
		}
		return nil
	case "document", "task":
		if h == nil || h.repo == nil {
			return apperr.Forbidden("record outside data scope")
		}
		if err := h.repo.validateScopedEntityWrite(ctx, key, id, scope); err != nil {
			return logRowPolicyInfraErr(ctx, "db.rowpolicy.scoped_write_failed", "BeforeUpdate", err)
		}
		if key == "document" {
			if err := h.repo.validateDocumentReview(ctx, id, scope, data); err != nil {
				return logRowPolicyInfraErr(ctx, "db.rowpolicy.document_review_failed", "BeforeUpdate", err)
			}
		}
		return nil
	default:
		return nil
	}
}

func (h *entityRowPolicy) BeforeDelete(ctx context.Context, entityKey, id string) error {
	key := entitypolicy.NormalizeEntity(entityKey)
	switch key {
	case "document", "task":
		if h == nil || h.repo == nil {
			return apperr.Forbidden("record outside data scope")
		}
		if err := h.repo.validateScopedEntityWrite(ctx, key, id, tenant.FromContext(ctx)); err != nil {
			return logRowPolicyInfraErr(ctx, "db.rowpolicy.scoped_delete_failed", "BeforeDelete", err)
		}
		return nil
	case "userrole":
		if h == nil || h.repo == nil {
			return apperr.Forbidden("user role delete policy unavailable")
		}
		return h.repo.validateUserRoleDelete(ctx, id, tenant.FromContext(ctx))
	default:
		return nil
	}
}

func logRowPolicyInfraErr(ctx context.Context, event, step string, err error) error {
	if apperr.IsClientStatus(err) {
		return err
	}
	return logging.LogInfraErrorAndReturn(ctx, event, "repository.entityRowPolicy."+step, "validate", err)
}

// rowPolicy is the repository's row-level write policy: company currency,
// user-role hierarchy, approval workflows, and document/task data scope. It
// runs on every create, update and delete.
func (r *PostgresEntityRepository) rowPolicy() *entityRowPolicy {
	return &entityRowPolicy{repo: r}
}

// documentReviewDecisions are the approval_status values only a reviewer sets.
var documentReviewDecisions = map[string]bool{"approved": true, "rejected": true, "changes_requested": true}

// documentReviewStamps are recorded by the server when a review decision lands.
var documentReviewStamps = []string{"reviewed_by", "review_date"}

func documentReviewDecision(data map[string]any) string {
	raw, ok := data["approval_status"]
	if !ok {
		return ""
	}
	if decision := strings.ToLower(strings.TrimSpace(asString(raw))); documentReviewDecisions[decision] {
		return decision
	}
	return ""
}

// guardDocumentReviewCreate stops a document from being created already
// reviewed (an author approving their own work in one step).
func guardDocumentReviewCreate(data map[string]any) error {
	if documentReviewDecision(data) != "" {
		return apperr.Forbidden("a document can only be reviewed after it is submitted for review")
	}
	for _, f := range documentReviewStamps {
		delete(data, f)
	}
	return nil
}

func (r *PostgresEntityRepository) validateDocumentReview(ctx context.Context, id string, scope tenant.Scope, data map[string]any) error {
	if documentReviewDecision(data) == "" {
		return checkDocumentReview(nil, scope, data, time.Time{})
	}
	stored, err := r.Get(ctx, "document", id)
	if err != nil {
		return err
	}
	return checkDocumentReview(stored, scope, data, time.Now())
}

// checkDocumentReview enforces the knowledge-base approval rules on a document
// patch: a decision (approve/reject/request changes) needs a pending review
// and a reviewer who is neither the author nor the creator, and the reviewer
// and date are stamped from the session rather than taken from the client.
func checkDocumentReview(stored map[string]any, scope tenant.Scope, data map[string]any, now time.Time) error {
	decision := documentReviewDecision(data)
	current := strings.ToLower(strings.TrimSpace(asString(stored["approval_status"])))
	if decision == "" || decision == current {
		for _, f := range documentReviewStamps {
			delete(data, f)
		}
		return nil
	}
	if current != "pending_review" {
		return apperr.Forbidden("only a document pending review can be approved or rejected")
	}
	reviewer := strings.TrimSpace(scope.UserID)
	if reviewer == "" {
		return apperr.Forbidden("document review requires a signed-in reviewer")
	}
	for _, f := range []string{"author_id", "created_by_id"} {
		if strings.TrimSpace(asString(stored[f])) == reviewer {
			return apperr.Forbidden("you cannot review your own document")
		}
	}
	data["reviewed_by"] = reviewer
	data["review_date"] = now.UTC()
	return nil
}
