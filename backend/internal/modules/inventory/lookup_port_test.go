package inventory

import (
	"context"
	"testing"

	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestToStockInfo_LowStock(t *testing.T) {
	info := toStockInfo("p1", "", "wh1", 2, 0, 2, 5)
	if info.ProductID != "p1" || info.WarehouseID != "wh1" || !info.IsLowStock {
		t.Fatalf("info=%+v", info)
	}
}

// A warehouse's stock rows take each product's reorder point (stock rows have
// none), so low stock is flagged.
func TestGetWarehouseStocksUsesProductReorderPoint(t *testing.T) {
	svc := &reorderStockService{
		rows:    []map[string]any{{"product_id": "p2", "warehouse_id": "wh2", "quantity_on_hand": 2.0, "quantity_available": 2.0}},
		reorder: map[string]float64{"p2": 3},
	}
	infos, err := NewInventoryLookupPort(svc).GetWarehouseStocks(context.Background(), "wh2", 10)
	if err != nil || len(infos) != 1 {
		t.Fatalf("infos=%v err=%v", infos, err)
	}
	if info := infos[0]; info.OnHandQty != 2 || info.ReorderPoint != 3 || !info.IsLowStock {
		t.Fatalf("info=%+v, want reorder point 3 and low stock", info)
	}
}

type reorderStockService struct {
	inventoryservice.Service
	rows    []map[string]any
	reorder map[string]float64
}

func (s *reorderStockService) StockLevels() crud.Service { return stockRows{rows: s.rows} }

func (s *reorderStockService) ProductReorderPoint(_ context.Context, productID string) float64 {
	return s.reorder[productID]
}

type stockRows struct {
	crud.Service
	rows []map[string]any
}

func (r stockRows) List(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return r.rows, int64(len(r.rows)), nil
}

// The stock port hands the document number of each line on to the service,
// so a sale's or a receipt's movements can be found by it.
func TestStockPortPassesTheDocumentNumber(t *testing.T) {
	svc := &recordingStockService{}
	_, err := NewStockPort(svc).AtomicStockUpdate(context.Background(), plugincaps.StockUpdateRequest{
		TenantID: "t1", CompanyID: "c1",
		Items: []plugincaps.StockItem{{
			ProductID: "p1", WarehouseID: "w1", Delta: -1, MovementType: "sale",
			ReferenceID: "sale-1", ReferenceNumber: "S-000042", SerialNumbers: []string{" SN-1 ", "", "SN-2"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(svc.req.Items) != 1 || svc.req.Items[0].ReferenceID != "sale-1" || svc.req.Items[0].ReferenceNumber != "S-000042" {
		t.Fatalf("service request = %+v, want the line's reference id and number", svc.req)
	}
	if got := svc.req.Items[0].SerialNumbers; len(got) != 2 || got[0] != "SN-1" || got[1] != "SN-2" {
		t.Fatalf("serials handed on = %q, want SN-1 and SN-2", got)
	}
}

// A void or return puts stock back at the cost it left at, zero included: the
// port says the cost was given, so a line sold at no cost does not come back
// at the current average.
func TestStockPortPassesAGivenZeroCost(t *testing.T) {
	svc := &recordingStockService{}
	_, err := NewStockPort(svc).AtomicStockUpdate(context.Background(), plugincaps.StockUpdateRequest{
		TenantID: "t1", CompanyID: "c1",
		Items: []plugincaps.StockItem{
			{ProductID: "p1", WarehouseID: "w1", Delta: 1, MovementType: "void_reversal", UnitCostProvided: true},
			{ProductID: "p2", WarehouseID: "w1", Delta: 1, MovementType: "void_reversal"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(svc.req.Items) != 2 || !svc.req.Items[0].UnitCostProvided || svc.req.Items[1].UnitCostProvided {
		t.Fatalf("service request = %+v, want the given zero cost on the first line only", svc.req.Items)
	}
}

// recordingStockService records the stock update it is asked for.
type recordingStockService struct {
	inventoryservice.Service
	req types.AtomicStockUpdateRequest
}

func (s *recordingStockService) AtomicStockUpdate(_ context.Context, req types.AtomicStockUpdateRequest) (*types.AtomicStockUpdateResponse, error) {
	s.req = req
	return &types.AtomicStockUpdateResponse{}, nil
}
