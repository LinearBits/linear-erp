package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type capturingSaleRepo struct {
	sale *types.Sale
}

func (r *capturingSaleRepo) CreateSaleWithItems(_ context.Context, sale *types.Sale, _ []types.SaleItem) error {
	r.sale = sale
	return nil
}

// Dashboards narrow an "own records" cashier's sales to created_by, so the
// sale records the user who rang it up.
func TestCreateSaleRecord_StampsCreatedBy(t *testing.T) {
	repo := &capturingSaleRepo{}
	svc := newService(depstest.New(crud.NewCRUDPort(testutil.NewMockEntityRepository())), repo)
	if _, err := svc.createSaleRecordTyped(journalCtx(), nil, cashSaleParams()); err != nil {
		t.Fatal(err)
	}
	if repo.sale == nil || repo.sale.CreatedBy != "u1" {
		t.Fatalf("created_by = %+v, want the caller u1", repo.sale)
	}
}
