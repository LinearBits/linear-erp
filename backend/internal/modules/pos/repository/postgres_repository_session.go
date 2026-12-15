package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// TouchOpenSession records a heartbeat on an open session and returns the
// session's status. A session that is not open is left untouched; its current
// status is returned so the terminal can drop it.
func (r *PostgresRepository) TouchOpenSession(ctx context.Context, tenantID, companyID, sessionID string) (string, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return "", err
	}
	var status string
	err := r.Querier(ctx).QueryRow(ctx,
		`WITH touched AS (
			UPDATE cashier_sessions SET last_heartbeat = NOW(), updated_at = NOW()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3
			  AND deleted_at IS NULL AND status = 'open'
			RETURNING status
		)
		SELECT status FROM touched
		UNION ALL
		SELECT COALESCE(status, '') FROM cashier_sessions
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND deleted_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM touched)`,
		tenantID, companyID, sessionID).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", apperr.NotFound("CashierSession", sessionID)
		}
		return "", apperr.Wrap("pos.touch_open_session", err)
	}
	return status, nil
}

// SubmitBlindCount keeps the first count submitted for a blind close of an
// open session in raw_payload.blind_count and returns the count on record.
func (r *PostgresRepository) SubmitBlindCount(ctx context.Context, tenantID, companyID, sessionID string, counted float64) (float64, bool, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, false, err
	}
	var recorded *float64
	err := r.Querier(ctx).QueryRow(ctx,
		`WITH kept AS (
			UPDATE cashier_sessions
			SET raw_payload = jsonb_set(COALESCE(raw_payload, '{}'::jsonb), '{blind_count}', to_jsonb($4::numeric)),
			    updated_at = NOW()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3
			  AND deleted_at IS NULL AND status = 'open'
			  AND NOT (COALESCE(raw_payload, '{}'::jsonb) ? 'blind_count')
			RETURNING (raw_payload->>'blind_count')::float8 AS recorded
		)
		SELECT recorded FROM kept
		UNION ALL
		SELECT (raw_payload->>'blind_count')::float8 FROM cashier_sessions
		WHERE tenant_id = $1 AND company_id = $2 AND id = $3 AND deleted_at IS NULL
		  AND status = 'open' AND NOT EXISTS (SELECT 1 FROM kept)`,
		tenantID, companyID, sessionID, counted).Scan(&recorded)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, apperr.Wrap("pos.submit_blind_count", err)
	}
	if recorded == nil {
		return 0, false, nil
	}
	return *recorded, true, nil
}
