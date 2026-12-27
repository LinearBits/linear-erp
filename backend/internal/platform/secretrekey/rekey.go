// Package secretrekey seals the ERP's stored secrets again after
// APP_ENCRYPTION_KEY was replaced, so the old key can be taken away.
//
// It reports counts only: never a row's id, a secret or a sealed value.
package secretrekey

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

// target is one place where sealed values are stored.
type target struct {
	table string
	idCol string
	// column holds the value itself, or JSON that holds it under jsonKey.
	column, jsonKey string
	idType          string
	purpose         string
	// scope is the SQL expression a value is bound to: the associated data its
	// writer sealed it with, byte for byte.
	scope string
}

func (t target) pkCol() string {
	if t.idCol != "" {
		return t.idCol
	}
	return "id"
}

func (t target) name() string {
	if t.jsonKey == "" {
		return t.table + "." + t.column
	}
	return t.table + "." + t.column + "." + t.jsonKey
}

var targets = []target{
	{table: "tenant_oidc_secrets", idCol: "tenant_id", column: "oidc_client_secret_enc", idType: "uuid", purpose: "workspace-secrets", scope: "tenant_id::text"},
	{table: "user_preferences", column: "security_settings", jsonKey: "totp_secret", idType: "text", purpose: "mfa-secrets", scope: "user_id::text"},
	{table: "user_preferences", column: "security_settings", jsonKey: "totp_secret_pending", idType: "text", purpose: "mfa-secrets", scope: "user_id::text"},
	{table: "company_mail_accounts", column: "password_sealed", idType: "text", purpose: "company-mail", scope: "company_id"},
	{table: "online_payment_accounts", column: "secret_key_sealed", idType: "text", purpose: "online-payments", scope: "company_id"},
	{table: "online_payment_accounts", column: "webhook_secret_sealed", idType: "text", purpose: "online-payments", scope: "company_id"},
	{table: "online_orders", column: "link_token_sealed", idType: "text", purpose: "online-order-links", scope: "company_id"},
	{table: "company_text_accounts", column: "auth_token_sealed", idType: "text", purpose: "company-text", scope: "company_id"},
	{table: "webhooks", column: "secret", idType: "text", purpose: "webhook-secrets", scope: "''"},
	{table: "webhook_delivery_queue", column: "secret", idType: "text", purpose: "webhook-secrets", scope: "''"},
	{table: "workflow_secrets", column: "encrypted_value", idType: "text", purpose: "workflow-secrets", scope: "company_id"},
	{table: "workflow_executions", column: "input_params", jsonKey: "trigger", idType: "text", purpose: "workflow-secrets", scope: "company_id"},
	{table: "workflow_run_waits", idCol: "execution_id", column: "sealed_outputs", idType: "text", purpose: "workflow-secrets", scope: "company_id"},
}

// Purposes names every key derived from APP_ENCRYPTION_KEY that something
// stored depends on.
func Purposes() []string {
	purposes := []string{platformidentity.PINFingerprintPurpose}
	for _, t := range targets {
		purposes = append(purposes, t.purpose)
	}
	return purposes
}

// Summary counts one kind of stored value.
type Summary struct {
	Target string
	// Checked is how many there are.
	Checked int64
	// Resealed were under a previous key and are now under the current one; in
	// a dry run, would be.
	Resealed int64
	// Current were already under the current key.
	Current int64
	// Unreadable open with none of the keys. They are left as they are.
	Unreadable int64
}

// Options says which keys to use and whether to write.
type Options struct {
	Current  []byte
	Previous [][]byte
	// TillStaff holds the PIN fingerprints.
	TillStaff TillStaff
	// Apply writes; without it nothing changes.
	Apply bool
	// BatchSize is how many rows one transaction holds.
	BatchSize int
	// Progress is told each summary as it is ready; optional.
	Progress func(Summary)
}

const maxBatch = 1000

// Run checks every target. A run that stops part of the way loses nothing: what
// it sealed stays sealed, and the next run finds only what is left.
func Run(ctx context.Context, conn *pgx.Conn, opts Options) ([]Summary, error) {
	if len(opts.Previous) == 0 {
		return nil, errors.New("no previous key is given: there is nothing to seal again")
	}
	if opts.TillStaff == nil {
		return nil, errors.New("the till staff records are needed to renew the PIN fingerprints")
	}
	if opts.BatchSize < 1 || opts.BatchSize > maxBatch {
		return nil, fmt.Errorf("the batch size must be between 1 and %d", maxBatch)
	}
	var done []Summary
	finish := func(s Summary) {
		done = append(done, s)
		if opts.Progress != nil {
			opts.Progress(s)
		}
	}
	for _, t := range targets {
		s, err := resealTarget(ctx, conn, t, opts)
		if err != nil {
			return done, fmt.Errorf("%s: %w", t.name(), err)
		}
		finish(s)
	}
	s, err := renewFingerprints(ctx, opts)
	if err != nil {
		return done, fmt.Errorf("%s: %w", s.Target, err)
	}
	finish(s)
	return done, nil
}

func (t target) value() string {
	if t.jsonKey == "" {
		return t.column
	}
	return t.column + " ->> '" + t.jsonKey + "'"
}

func (t target) selectSQL(first, lock bool) string {
	pk := t.pkCol()
	after := "$1::text IS NULL AND "
	if !first {
		after = pk + " > $1::text::" + t.idType + " AND "
	}
	sql := `SELECT ` + pk + `::text, ` + t.scope + `, ` + t.value() + ` FROM ` + t.table + `
		WHERE ` + after + `COALESCE(` + t.value() + `, '') <> '' ORDER BY ` + pk + ` LIMIT $2`
	if lock {
		sql += ` FOR UPDATE`
	}
	return sql
}

func (t target) updateSQL() string {
	set := t.column + ` = $2::text`
	if t.jsonKey != "" {
		set = t.column + ` = jsonb_set(` + t.column + `, '{` + t.jsonKey + `}', to_jsonb($2::text))`
	}
	// updated_at stays: the record did not change for anyone who looks at it.
	return `UPDATE ` + t.table + ` SET ` + set + ` WHERE ` + t.pkCol() + ` = $1::text::` + t.idType
}

func resealTarget(ctx context.Context, conn *pgx.Conn, t target, opts Options) (Summary, error) {
	box := secretbox.NewWithRotation(opts.Current, opts.Previous, t.purpose)
	summary := Summary{Target: t.name()}
	var after *string
	for {
		last, read, err := resealBatch(ctx, conn, t, box, opts, after, &summary)
		if err != nil {
			return summary, err
		}
		if read < opts.BatchSize {
			return summary, nil
		}
		after = &last
	}
}

type sealedRow struct{ id, scope, value string }

func resealBatch(ctx context.Context, conn *pgx.Conn, t target, box *secretbox.Box, opts Options, after *string, summary *Summary) (last string, read int, err error) {
	var counted Summary
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '10s'`); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, t.selectSQL(after == nil, opts.Apply), after, opts.BatchSize)
		if err != nil {
			return fmt.Errorf("read a batch: %w", err)
		}
		batch, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sealedRow, error) {
			var r sealedRow
			err := row.Scan(&r.id, &r.scope, &r.value)
			return r, err
		})
		if err != nil {
			return fmt.Errorf("read a batch: %w", err)
		}
		read = len(batch)
		for _, row := range batch {
			last = row.id
			counted.Checked++
			sealed, changed, err := box.Reencrypt(row.value, row.scope)
			switch {
			case err != nil:
				counted.Unreadable++
				continue
			case !changed:
				counted.Current++
				continue
			}
			counted.Resealed++
			if !opts.Apply {
				continue
			}
			if _, err := tx.Exec(ctx, t.updateSQL(), row.id, sealed); err != nil {
				return fmt.Errorf("store a value: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	summary.Checked += counted.Checked
	summary.Resealed += counted.Resealed
	summary.Current += counted.Current
	summary.Unreadable += counted.Unreadable
	return last, read, nil
}
