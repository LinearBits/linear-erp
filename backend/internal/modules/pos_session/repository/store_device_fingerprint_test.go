package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// deviceRowPool answers the device load with one active pos_devices row whose
// fingerprint_hash is fingerprint.
type deviceRowPool struct{ fingerprint string }

func (p deviceRowPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query")
}

func (p deviceRowPool) QueryRow(context.Context, string, ...any) pgx.Row {
	return deviceRow{values: []any{
		"dev-1", "t1", "c1", "reg-1", "", "Front till", "active", "admin",
		time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Time{}, p.fingerprint,
	}}
}

func (p deviceRowPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected Exec")
}

func (p deviceRowPool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("unexpected Begin")
}

func (p deviceRowPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("unexpected BeginTx")
}

// deviceRow scans values into the destinations in order.
type deviceRow struct{ values []any }

func (r deviceRow) Scan(dest ...any) error {
	for i, d := range dest {
		switch d := d.(type) {
		case *string:
			*d = r.values[i].(string)
		case *time.Time:
			*d = r.values[i].(time.Time)
		default:
			return errors.New("unexpected scan destination")
		}
	}
	return nil
}

// A device loaded from Postgres carries the fingerprint it was bound with, so
// a terminal whose tenant requires fingerprints must present that one: an
// empty hash would let any fingerprint through and replace the stored one.
func TestLoadDevice_ReturnsStoredFingerprint(t *testing.T) {
	s := NewStore(nil, deviceRowPool{fingerprint: "fp-hash"}, 30*24*time.Hour)
	device, err := s.LoadDevice(context.Background(), "t1", "", "dev-1")
	if err != nil || device == nil {
		t.Fatalf("LoadDevice: %v, %v", device, err)
	}
	if device.FingerprintHash != "fp-hash" {
		t.Fatalf("FingerprintHash = %q, want the stored fp-hash", device.FingerprintHash)
	}
}
