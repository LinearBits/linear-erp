package repository

import (
	"fmt"
	"testing"
	"time"
)

type loyaltyScanRow struct {
	values []any
}

func (r loyaltyScanRow) Scan(dest ...any) error {
	if len(dest) != len(r.values) {
		return fmt.Errorf("scan destinations=%d values=%d", len(dest), len(r.values))
	}
	for i, value := range r.values {
		switch target := dest[i].(type) {
		case *string:
			text, ok := value.(string)
			if !ok {
				return fmt.Errorf("value %d is %T, want string", i, value)
			}
			*target = text
		case **string:
			if value == nil {
				*target = nil
				continue
			}
			text, ok := value.(string)
			if !ok {
				return fmt.Errorf("value %d is %T, want nullable string", i, value)
			}
			*target = &text
		case *time.Time:
			instant, ok := value.(time.Time)
			if !ok {
				return fmt.Errorf("value %d is %T, want time.Time", i, value)
			}
			*target = instant
		case *float64:
			number, ok := value.(float64)
			if !ok {
				return fmt.Errorf("value %d is %T, want float64", i, value)
			}
			*target = number
		default:
			return fmt.Errorf("unsupported destination %d: %T", i, dest[i])
		}
	}
	return nil
}

func TestScanLoyaltyAccountAllowsNullCreatedByID(t *testing.T) {
	now := time.Now().UTC()
	account, err := scanLoyaltyAccount(loyaltyScanRow{values: []any{
		"account-1", "tenant-1", "company-1", now, now, nil,
		"customer-1", "Customer", "active", 25.0, "Bronze", 30.0, 5.0,
	}})
	if err != nil {
		t.Fatalf("scan account: %v", err)
	}
	if account.CreatedByID != "" {
		t.Fatalf("created_by_id = %q, want empty", account.CreatedByID)
	}
}

func TestScanLoyaltyLedgerAllowsNullCreatedByID(t *testing.T) {
	now := time.Now().UTC()
	ledger, err := scanLoyaltyLedger(loyaltyScanRow{values: []any{
		"ledger-1", "tenant-1", "company-1", now, now, nil,
		"account-1", "customer-1", "award", 10.0, 35.0, "order", "order-1", "", "sale-1",
	}})
	if err != nil {
		t.Fatalf("scan ledger: %v", err)
	}
	if ledger.CreatedByID != "" {
		t.Fatalf("created_by_id = %q, want empty", ledger.CreatedByID)
	}
	if ledger.TransactionID != "sale-1" {
		t.Fatalf("transaction_id = %q, want sale-1", ledger.TransactionID)
	}
}
