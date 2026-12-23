package secretrekey

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

const pinTarget = "employees.pos_pin_fingerprint"

// Till PINs are 4 to 8 digits (credentials.ValidatePOSPIN).
const minPINDigits, maxPINDigits = 4, 8

// renewFingerprints makes the till PIN fingerprints again under the current
// key. A fingerprint cannot be opened like a sealed value, but there are few
// enough PINs to try each of them with the key it was made with. The PIN that
// matches is known to this process for as long as that takes, and to nobody.
func renewFingerprints(ctx context.Context, conn *pgx.Conn, opts Options) (Summary, error) {
	summary := Summary{Target: pinTarget}
	keys := secretbox.DeriveKeys(opts.Current, opts.Previous, platformidentity.PINFingerprintPurpose)
	rows, err := conn.Query(ctx, `SELECT DISTINCT tenant_id::text FROM employees WHERE pos_pin_fingerprint IS NOT NULL ORDER BY 1`)
	if err != nil {
		return summary, fmt.Errorf("list workspaces: %w", err)
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return summary, fmt.Errorf("list workspaces: %w", err)
	}
	for _, tenantID := range tenants {
		if err := renewWorkspace(ctx, conn, keys, tenantID, opts.Apply, &summary); err != nil {
			return summary, err
		}
	}
	return summary, nil
}

func renewWorkspace(ctx context.Context, conn *pgx.Conn, keys [][]byte, tenantID string, apply bool, summary *Summary) error {
	rows, err := conn.Query(ctx, `SELECT pos_pin_fingerprint, count(*) FROM employees
		WHERE tenant_id = $1::uuid AND pos_pin_fingerprint IS NOT NULL GROUP BY 1`, tenantID)
	if err != nil {
		return fmt.Errorf("read fingerprints: %w", err)
	}
	// Companies of one workspace may hold one PIN each, so a fingerprint can
	// stand for several people.
	left := map[digest]int64{}
	var fingerprint string
	var people int64
	if _, err := pgx.ForEachRow(rows, []any{&fingerprint, &people}, func() error {
		summary.Checked += people
		var d digest
		if n, err := hex.Decode(d[:], []byte(fingerprint)); err != nil || n != len(d) {
			summary.Unreadable += people
			return nil
		}
		left[d] = people
		return nil
	}); err != nil {
		return fmt.Errorf("read fingerprints: %w", err)
	}

	current := platformidentity.PINDigester(keys[0], tenantID)
	var older []func([]byte) [sha256.Size]byte
	for _, key := range keys[1:] {
		older = append(older, platformidentity.PINDigester(key, tenantID))
	}
	tried := 0
	for pin := range allPINs() {
		if len(left) == 0 {
			return nil
		}
		if tried++; tried%65536 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		want := digest(current(pin))
		if n, ok := left[want]; ok {
			summary.Current += n
			delete(left, want)
		}
		for _, previous := range older {
			old := digest(previous(pin))
			n, ok := left[old]
			if !ok {
				continue
			}
			delete(left, old)
			if apply {
				taken, err := replaceFingerprint(ctx, conn, tenantID, old.String(), want.String())
				if err != nil {
					return err
				}
				summary.Unreadable += taken
				n -= taken
			}
			summary.Resealed += n
		}
	}
	for _, n := range left {
		summary.Unreadable += n
	}
	return nil
}

type digest [sha256.Size]byte

func (d digest) String() string { return hex.EncodeToString(d[:]) }

// replaceFingerprint stores the new fingerprint for everyone who holds the old
// one. It returns how many keep the old one because a colleague has the PIN
// under the current key already: the index allows a PIN once in a company.
func replaceFingerprint(ctx context.Context, conn *pgx.Conn, tenantID, old, current string) (taken int64, err error) {
	rows, err := conn.Query(ctx, `SELECT id FROM employees WHERE tenant_id = $1::uuid AND pos_pin_fingerprint = $2 ORDER BY id`, tenantID, old)
	if err != nil {
		return 0, fmt.Errorf("find a fingerprint: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("find a fingerprint: %w", err)
	}
	for _, id := range ids {
		// Compared again, because the PIN may have been set anew since.
		_, err := conn.Exec(ctx, `UPDATE employees SET pos_pin_fingerprint = $3 WHERE id = $1 AND pos_pin_fingerprint = $2`, id, old, current)
		if pgerr.IsUniqueViolation(err) {
			taken++
			continue
		}
		if err != nil {
			return taken, fmt.Errorf("store a fingerprint: %w", err)
		}
	}
	return taken, nil
}

// allPINs yields every PIN a till accepts, the short ones first. The slice is
// reused from one to the next.
func allPINs() func(yield func([]byte) bool) {
	return func(yield func([]byte) bool) {
		for digits := minPINDigits; digits <= maxPINDigits; digits++ {
			pin := bytes.Repeat([]byte{'0'}, digits)
			for more := true; more; more = next(pin) {
				if !yield(pin) {
					return
				}
			}
		}
	}
}

// next counts pin up by one and reports false when it was the last one.
func next(pin []byte) bool {
	for i := len(pin) - 1; i >= 0; i-- {
		if pin[i] < '9' {
			pin[i]++
			return true
		}
		pin[i] = '0'
	}
	return false
}
