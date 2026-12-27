package coderevision

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func scanRevisionRows(ctx context.Context, rows pgx.Rows) ([]Revision, error) {
	var out []Revision
	for rows.Next() {
		var r Revision
		var submittedAt, decidedAt *time.Time
		var decidedBy string
		if err := rows.Scan(
			&r.ID, &r.TenantID, &r.CompanyID, &r.ScopeLevel, &r.ResourceType, &r.ResourceID,
			&r.RevisionNumber, &r.Content, &r.ContentHash, &r.ChangeSummary, &r.Status,
			&r.SubmittedByID, &submittedAt, &decidedBy, &decidedAt,
			&r.RejectionReason, &r.ParentRevisionID, &r.CreatedByID, &r.CreatedAt,
		); err != nil {
			logging.LogInfraFailure(ctx, "coderevision.scan_row_failed", "coderevision.scanRevisionRows", "scan", err)
			return nil, err
		}
		r.SubmittedAt = submittedAt
		r.decided(decidedBy, decidedAt)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		logging.LogInfraFailure(ctx, "coderevision.rows_err", "coderevision.scanRevisionRows", "rows_err", err)
		return out, err
	}
	return out, nil
}
