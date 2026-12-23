package identity

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
)

// PINRekeyStore reads and replaces the till PIN fingerprints of every workspace
// for the command that rotates APP_ENCRYPTION_KEY (secretrekey.TillStaff). Its
// connection must see past row-level security.
type PINRekeyStore struct{ Conn *pgx.Conn }

// PINWorkspaces lists the workspaces with a till PIN.
func (s PINRekeyStore) PINWorkspaces(ctx context.Context) ([]string, error) {
	rows, err := s.Conn.Query(ctx, `SELECT DISTINCT tenant_id::text FROM employees WHERE pos_pin_fingerprint IS NOT NULL ORDER BY 1`)
	if err != nil {
		return nil, fmt.Errorf("list workspaces with a till PIN: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// HeldPINFingerprints counts the people of a workspace by fingerprint.
func (s PINRekeyStore) HeldPINFingerprints(ctx context.Context, tenantID string) (map[string]int64, error) {
	rows, err := s.Conn.Query(ctx, `SELECT pos_pin_fingerprint, count(*) FROM employees
		WHERE tenant_id = $1::uuid AND pos_pin_fingerprint IS NOT NULL GROUP BY 1`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("read PIN fingerprints: %w", err)
	}
	held := map[string]int64{}
	var fingerprint string
	var people int64
	_, err = pgx.ForEachRow(rows, []any{&fingerprint, &people}, func() error {
		held[fingerprint] = people
		return nil
	})
	return held, err
}

// ReplacePINFingerprint gives everyone who holds old the current fingerprint. It
// returns how many keep the old one because a colleague has the PIN under the
// current key already: the index allows a PIN once in a company.
func (s PINRekeyStore) ReplacePINFingerprint(ctx context.Context, tenantID, old, current string) (taken int64, err error) {
	rows, err := s.Conn.Query(ctx, `SELECT id FROM employees WHERE tenant_id = $1::uuid AND pos_pin_fingerprint = $2 ORDER BY id`, tenantID, old)
	if err != nil {
		return 0, fmt.Errorf("find a PIN fingerprint: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("find a PIN fingerprint: %w", err)
	}
	for _, id := range ids {
		// Compared again, because the PIN may have been set anew since.
		_, err := s.Conn.Exec(ctx, `UPDATE employees SET pos_pin_fingerprint = $3 WHERE id = $1 AND pos_pin_fingerprint = $2`, id, old, current)
		if pgerr.IsUniqueViolation(err) {
			taken++
			continue
		}
		if err != nil {
			return taken, fmt.Errorf("store a PIN fingerprint: %w", err)
		}
	}
	return taken, nil
}
