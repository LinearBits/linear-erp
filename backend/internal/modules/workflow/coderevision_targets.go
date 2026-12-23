package workflow

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// RegisterCodeRevisionTargets wires workflow/automation publish pointer
// updates into a coderevision.Store so coderevision itself carries no direct
// SQL against automation-owned tables.
func RegisterCodeRevisionTargets(store *coderevision.Store) *coderevision.Store {
	if store == nil {
		return nil
	}
	updateRequired := func(ctx context.Context, q db.DBTX, query string, args ...any) error {
		tag, err := q.Exec(ctx, query, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperr.NotFoundMsg("published resource not found for revision (scope mismatch or soft-deleted)")
		}
		return nil
	}
	return store.
		WithPublishTarget(coderevision.ResourceLogic, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, tenantID, companyID string) error {
			// Decision-table-only logic rules have no workflows row, so zero rows is valid.
			const query = `UPDATE workflows SET published_revision_id = $1, logic_status = 'published', updated_at = NOW()
				WHERE logic_key = $2 AND kind = 'logic' AND tenant_id = $3 AND company_id = $4 AND deleted_at IS NULL`
			_, err := q.Exec(ctx, query, revisionID, resourceID, tenantID, companyID)
			return err
		}).
		WithPublishTarget(coderevision.ResourceWorkflow, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, tenantID, companyID string) error {
			const query = `UPDATE workflows SET published_revision_id = $1, draft_status = 'published',
				data = jsonb_set(COALESCE(data, '{}'::jsonb), '{status}', '"published"'::jsonb, true),
				updated_at = NOW()
				WHERE id = $2 AND tenant_id = $3 AND company_id = $4`
			return updateRequired(ctx, q, query, revisionID, resourceID, tenantID, companyID)
		}).
		WithPublishTarget(coderevision.ResourcePlatformLogicTemplate, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, _, _ string) error {
			const query = `UPDATE platform_logic_templates SET published_revision_id = $1, draft_status = 'published', status = 'published', updated_at = NOW()
				WHERE id = $2 AND deleted_at IS NULL`
			return updateRequired(ctx, q, query, revisionID, resourceID)
		}).
		WithPublishTarget(coderevision.ResourcePlatformWorkflowTemplate, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, _, _ string) error {
			const query = `UPDATE platform_workflow_templates SET published_revision_id = $1, draft_status = 'published', status = 'published', updated_at = NOW()
				WHERE id = $2 AND deleted_at IS NULL`
			return updateRequired(ctx, q, query, revisionID, resourceID)
		}).
		WithPublishTarget(coderevision.ResourceTenantLogicTemplate, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, tenantID, _ string) error {
			const query = `UPDATE tenant_logic_templates SET published_revision_id = $1, draft_status = 'published', status = 'published', updated_at = NOW()
				WHERE id = $2 AND tenant_id = $3 AND deleted_at IS NULL`
			return updateRequired(ctx, q, query, revisionID, resourceID, tenantID)
		}).
		WithPublishTarget(coderevision.ResourceTenantWorkflowTemplate, func(ctx context.Context, q db.DBTX, _, resourceID, revisionID, tenantID, _ string) error {
			const query = `UPDATE tenant_workflow_templates SET published_revision_id = $1, draft_status = 'published', status = 'published', updated_at = NOW()
				WHERE id = $2 AND tenant_id = $3 AND deleted_at IS NULL`
			return updateRequired(ctx, q, query, revisionID, resourceID, tenantID)
		})
}
