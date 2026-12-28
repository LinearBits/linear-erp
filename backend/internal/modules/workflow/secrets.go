package workflow

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Secret is a named encrypted value scoped to a company.
type Secret struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Value     string    `json:"value,omitempty"` // only populated on create
	TenantID  string    `json:"-"`
	CompanyID string    `json:"-"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// triggerSecretPrefix reserves the workflow_secrets names that hold the
// signing secrets of public workflow triggers. Those rows authenticate inbound
// calls: only the trigger secret methods below write them, and neither the
// company secret API nor the secret map handed to running workflows sees them,
// so a workflow cannot read (and an editor cannot overwrite) the secret that
// guards another workflow's webhook.
const triggerSecretPrefix = "trigger:"

// userSecretsOnly is the SQL predicate that leaves trigger secrets out.
const userSecretsOnly = `NOT starts_with(name, '` + triggerSecretPrefix + `')`

// webhookSecretName is the workflow_secrets name of one workflow's webhook
// signing secret.
func webhookSecretName(workflowID string) string {
	return triggerSecretPrefix + "webhook:" + workflowID
}

func rejectReservedSecretName(name string) error {
	if strings.HasPrefix(name, triggerSecretPrefix) {
		return apperr.Validation(fmt.Sprintf("secret names starting with %q are reserved", triggerSecretPrefix))
	}
	return nil
}

func (r *Repository) ListSecrets(ctx context.Context) ([]Secret, error) {
	s := tenant.FromContext(ctx)
	const q = `SELECT id, name, created_at, updated_at
		FROM workflow_secrets
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL AND ` + userSecretsOnly + `
		ORDER BY name, id`
	return pagination.SelectPage(ctx, func(limit, offset int32) ([]Secret, error) {
		paged, args := pagination.AppendLimitOffset(q, []any{s.TenantID, s.CompanyID}, limit, offset)
		rows, err := r.querier(ctx).Query(ctx, paged, args...)
		if err != nil {
			return nil, fmt.Errorf("list secrets: %w", err)
		}
		defer rows.Close()
		var out []Secret
		for rows.Next() {
			var sec Secret
			if err := rows.Scan(&sec.ID, &sec.Name, &sec.CreatedAt, &sec.UpdatedAt); err != nil {
				return nil, err
			}
			out = append(out, sec)
		}
		return out, rows.Err()
	})
}

func (r *Repository) GetSecret(ctx context.Context, id string) (*Secret, error) {
	s := tenant.FromContext(ctx)
	const q = `SELECT id, name, created_at, updated_at
		FROM workflow_secrets
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL AND ` + userSecretsOnly
	var sec Secret
	err := r.querier(ctx).QueryRow(ctx, q, id, s.TenantID, s.CompanyID).
		Scan(&sec.ID, &sec.Name, &sec.CreatedAt, &sec.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get secret: %w", err)
	}
	return &sec, nil
}

// CreateSecret stores a new company secret. It never replaces a stored one:
// the unique index on (tenant, company, name) refuses a name already in use,
// and that violation is returned for the service to report as a conflict.
func (r *Repository) CreateSecret(ctx context.Context, sec *Secret, encrypted string) error {
	// A rule evaluated later in the same operation must see this.
	defer rulecache.Forget(ctx)
	if err := rejectReservedSecretName(sec.Name); err != nil {
		return err
	}
	const q = `INSERT INTO workflow_secrets
		(id, tenant_id, company_id, name, encrypted_value, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`
	if _, err := r.querier(ctx).Exec(ctx, q,
		sec.ID, sec.TenantID, sec.CompanyID, sec.Name, encrypted, sec.CreatedAt, sec.UpdatedAt); err != nil {
		return fmt.Errorf("create secret: %w", err)
	}
	return nil
}

func (r *Repository) upsertSecret(ctx context.Context, sec *Secret, encrypted string) error {
	const q = `INSERT INTO workflow_secrets
		(id, tenant_id, company_id, name, encrypted_value, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (tenant_id, company_id, name) WHERE deleted_at IS NULL
		DO UPDATE SET
			encrypted_value = EXCLUDED.encrypted_value,
			updated_at = EXCLUDED.updated_at`
	_, err := r.querier(ctx).Exec(ctx, q,
		sec.ID, sec.TenantID, sec.CompanyID, sec.Name, encrypted, sec.CreatedAt, sec.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create secret: %w", err)
	}
	return nil
}

func (r *Repository) UpdateSecret(ctx context.Context, id, name, encrypted string) error {
	// A rule evaluated later in the same operation must see this.
	defer rulecache.Forget(ctx)
	if err := rejectReservedSecretName(name); err != nil {
		return err
	}
	s := tenant.FromContext(ctx)
	const q = `UPDATE workflow_secrets
		SET name = COALESCE(NULLIF($4,''), name),
		    encrypted_value = COALESCE(NULLIF($5,''), encrypted_value),
		    updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL AND ` + userSecretsOnly
	ct, err := r.querier(ctx).Exec(ctx, q, id, s.TenantID, s.CompanyID, name, encrypted)
	if err != nil {
		return fmt.Errorf("update secret: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

func (r *Repository) DeleteSecret(ctx context.Context, id string) error {
	// A rule evaluated later in the same operation must see this.
	defer rulecache.Forget(ctx)
	s := tenant.FromContext(ctx)
	// A deleted secret is gone: the row stays as the trace that it existed,
	// without the value. Kept, the ciphertext would outlive the deletion and
	// stay readable to whoever holds the key and a backup.
	const q = `UPDATE workflow_secrets SET deleted_at = NOW(), updated_at = NOW(), encrypted_value = ''
		WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL AND ` + userSecretsOnly
	ct, err := r.querier(ctx).Exec(ctx, q, id, s.TenantID, s.CompanyID)
	if err != nil {
		return fmt.Errorf("delete secret: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return errNotFound
	}
	return nil
}

// TriggerSecretCiphertext returns the encrypted trigger secret stored under
// name for the current company, or errNotFound.
func (r *Repository) TriggerSecretCiphertext(ctx context.Context, name string) (string, error) {
	s := tenant.FromContext(ctx)
	const q = `SELECT encrypted_value FROM workflow_secrets
		WHERE tenant_id = $1 AND company_id = $2 AND name = $3 AND deleted_at IS NULL`
	var encrypted string
	err := r.querier(ctx).QueryRow(ctx, q, s.TenantID, s.CompanyID, name).Scan(&encrypted)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get trigger secret: %w", err)
	}
	return encrypted, nil
}

// PutTriggerSecret stores (or replaces) the encrypted trigger secret under
// name for the current company.
func (r *Repository) PutTriggerSecret(ctx context.Context, name, encrypted string) error {
	if !strings.HasPrefix(name, triggerSecretPrefix) {
		return fmt.Errorf("put trigger secret: %q is not a trigger secret name", name)
	}
	s := tenant.FromContext(ctx)
	now := time.Now()
	return r.upsertSecret(ctx, &Secret{
		ID: uuid.New().String(), Name: name,
		TenantID: s.TenantID, CompanyID: s.CompanyID,
		CreatedAt: now, UpdatedAt: now,
	}, encrypted)
}

// DeleteTriggerSecret removes the trigger secret stored under name for the
// current company. Key material is not kept: the row is deleted, and a secret
// that was never issued is not an error.
func (r *Repository) DeleteTriggerSecret(ctx context.Context, name string) error {
	if !strings.HasPrefix(name, triggerSecretPrefix) {
		return fmt.Errorf("delete trigger secret: %q is not a trigger secret name", name)
	}
	s := tenant.FromContext(ctx)
	const q = `DELETE FROM workflow_secrets WHERE tenant_id = $1 AND company_id = $2 AND name = $3`
	if _, err := r.querier(ctx).Exec(ctx, q, s.TenantID, s.CompanyID, name); err != nil {
		return fmt.Errorf("delete trigger secret: %w", err)
	}
	return nil
}

// SecretMap decrypts the company secrets a workflow may read. Trigger secrets
// are not among them.
func (r *Repository) SecretMap(ctx context.Context, crypto *SecretCrypto) (map[string]string, error) {
	s := tenant.FromContext(ctx)
	const q = `SELECT id, name, encrypted_value FROM workflow_secrets
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL AND ` + userSecretsOnly + `
		ORDER BY id`
	type secretRow struct {
		id, name, enc string
	}
	rowsPage, err := pagination.ScanCapped(0, func(limit, offset int32) ([]secretRow, error) {
		paged, args := pagination.AppendLimitOffset(q, []any{s.TenantID, s.CompanyID}, limit, offset)
		rows, err := r.querier(ctx).Query(ctx, paged, args...)
		if err != nil {
			return nil, fmt.Errorf("load secret map: %w", err)
		}
		defer rows.Close()
		var page []secretRow
		for rows.Next() {
			var row secretRow
			if err := rows.Scan(&row.id, &row.name, &row.enc); err != nil {
				return nil, err
			}
			page = append(page, row)
		}
		return page, rows.Err()
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rowsPage))
	for _, row := range rowsPage {
		plain, err := crypto.Decrypt(row.enc, s.CompanyID)
		if err != nil {
			// Surface decryption failures (key rotation, corrupted ciphertext)
			// instead of silently dropping the secret — a workflow running with a
			// missing credential should be diagnosable by operators.
			// Log only the opaque ID, not the human-readable name, to avoid
			// leaking sensitive secret names into shared log aggregators.
			logging.InfraEvent(
				ctx,
				slog.LevelError,
				"workflow.secrets.decrypt_failed",
				logging.ErrorAttr(err),
				slog.String("secret_id_hash", logging.EventID(row.id)),
				slog.String("tenant_id", s.TenantID),
				slog.String("company_id", s.CompanyID),
				slog.String("failure_location", "workflow.repository.SecretMap"),
				slog.String("error_kind", string(logging.ErrorKindInfra)),
			)
			continue
		}
		out[row.name] = plain
	}
	return out, nil
}
