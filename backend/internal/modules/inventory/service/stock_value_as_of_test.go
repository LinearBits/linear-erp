package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type limitedAuth struct {
	permissiveInventoryAuthPort
	refused, scope string
}

func (a limitedAuth) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == a.refused {
		return errors.New("refused")
	}
	return nil
}

func (a limitedAuth) DataScopeType(context.Context) string { return a.scope }

func TestStockValueKeepsTheLedgerToThoseWhoMaySeeIt(t *testing.T) {
	s := &DefaultService{auth: limitedAuth{refused: "journalentry"}}
	accounts, err := s.stockValueAccounts(context.Background(), tenant.ResolvedScope{}, "2026-12-31", map[string]float64{"inventory": 5}, 2)
	if err != nil || accounts != nil {
		t.Fatalf("accounts = %v, %v; want none", accounts, err)
	}
	s.auth = limitedAuth{scope: "own"}
	if _, err := s.GetStockValueAsOf(context.Background(), types.GetStockValueAsOfRequest{AsOf: "2026-12-31"}); apperr.HTTPStatus(err) != 403 {
		t.Fatalf("a role limited to its own records = %v, want forbidden", err)
	}
}
