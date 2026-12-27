package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/localepack"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// SetUpLocaleTaxBrackets gives a new company the income-tax table of its
// country's locale pack, unless the company has tax brackets already. The
// table is written in one transaction, so a redelivery finds it whole or not
// at all. It returns how many brackets it created.
func (s *Service) SetUpLocaleTaxBrackets(ctx context.Context, tenantID, companyID string, brackets []localepack.PayrollBracket) (int, error) {
	if len(brackets) == 0 {
		return 0, nil
	}
	created := 0
	err := s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if tx := db.TxFromContext(txCtx); tx != nil {
			if _, err := tx.Exec(txCtx, "SELECT pg_advisory_xact_lock(hashtextextended('payroll-tax-brackets:' || $1::text || ':' || $2::text, 0))",
				tenantID, companyID); err != nil {
				return fmt.Errorf("lock tax brackets: %w", err)
			}
		}
		existing, err := s.deps.CRUD.Count(txCtx, payrollTaxBracketEntity, map[string]any{"tenant_id": tenantID, "company_id": companyID})
		if err != nil {
			return fmt.Errorf("count tax brackets: %w", err)
		}
		if existing > 0 {
			return nil
		}
		for i, b := range brackets {
			row := map[string]any{
				"id":         uuid.NewString(),
				"tenant_id":  tenantID,
				"company_id": companyID,
				"name":       b.Name,
				"rate":       b.Rate,
				"up_to":      nil,
				"sort_order": (i + 1) * 10,
				"is_active":  true,
			}
			if b.UpTo != nil {
				row["up_to"] = *b.UpTo
			}
			// The table is the country's, not a choice of the company.
			if _, err := createRecord(rulehooks.Settled(txCtx), s.deps.CRUD, payrollTaxBracketEntity, row); err != nil {
				return fmt.Errorf("create tax bracket %q: %w", b.Name, err)
			}
			created++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return created, nil
}
