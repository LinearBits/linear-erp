package secretrekey

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

// TillStaff is the staff records a till PIN is kept in. They belong to the
// people suite, whose module reads and writes them.
type TillStaff interface {
	// PINWorkspaces lists the workspaces with a PIN.
	PINWorkspaces(ctx context.Context) ([]string, error)
	// HeldPINFingerprints counts the people of a workspace by fingerprint.
	HeldPINFingerprints(ctx context.Context, tenantID string) (map[string]int64, error)
	// ReplacePINFingerprint gives everyone who holds old the current one. It
	// returns how many keep the old one because a colleague in their company has
	// that PIN under the current key already.
	ReplacePINFingerprint(ctx context.Context, tenantID, old, current string) (taken int64, err error)
}

const pinTarget = "employees.pos_pin_fingerprint"

// Till PINs are 4 to 8 digits (credentials.ValidatePOSPIN).
const minPINDigits, maxPINDigits = 4, 8

// renewFingerprints makes the till PIN fingerprints again under the current
// key. A fingerprint cannot be opened like a sealed value, but there are few
// enough PINs to try each of them with the key it was made with. The PIN that
// matches is known to this process for as long as that takes, and to nobody.
func renewFingerprints(ctx context.Context, opts Options) (Summary, error) {
	summary := Summary{Target: pinTarget}
	keys := secretbox.DeriveKeys(opts.Current, opts.Previous, platformidentity.PINFingerprintPurpose)
	tenants, err := opts.TillStaff.PINWorkspaces(ctx)
	if err != nil {
		return summary, fmt.Errorf("list workspaces: %w", err)
	}
	for _, tenantID := range tenants {
		if err := renewWorkspace(ctx, opts, keys, tenantID, &summary); err != nil {
			return summary, err
		}
	}
	return summary, nil
}

func renewWorkspace(ctx context.Context, opts Options, keys [][]byte, tenantID string, summary *Summary) error {
	held, err := opts.TillStaff.HeldPINFingerprints(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("read fingerprints: %w", err)
	}
	// Companies of one workspace may hold one PIN each, so a fingerprint can
	// stand for several people.
	left := map[digest]int64{}
	for fingerprint, people := range held {
		summary.Checked += people
		var d digest
		if n, err := hex.Decode(d[:], []byte(fingerprint)); err != nil || n != len(d) {
			summary.Unreadable += people
			continue
		}
		left[d] = people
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
			if opts.Apply {
				taken, err := opts.TillStaff.ReplacePINFingerprint(ctx, tenantID, old.String(), want.String())
				if err != nil {
					return fmt.Errorf("store a fingerprint: %w", err)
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
