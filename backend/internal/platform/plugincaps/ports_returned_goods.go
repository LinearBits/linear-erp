package plugincaps

import "context"

// Where returned goods go that do not stay in stock. The values are stock
// adjustment types.
const (
	ReturnedGoodsScrapped   = "write_off"
	ReturnedGoodsToSupplier = "supplier_return"
)

// ReturnedGoodsLine is goods a return or credit note put back in stock that
// leave it again.
type ReturnedGoodsLine struct {
	ProductID     string
	VariantID     string
	Quantity      float64
	To            string
	SerialNumbers []string
	Batches       []StockBatch
	// Parts are what one unit of a bundle was made of when it was sold, where
	// the sale recorded it. Without them it is what the document recorded.
	Parts []ProductPart
}

// ReturnedGoodsRequest names the document (a return or a credit note) whose
// stock movements brought the goods in.
type ReturnedGoodsRequest struct {
	DocumentType string
	DocumentID   string
	Reason       string
	Lines        []ReturnedGoodsLine
}

// ReturnedGoodsAdjustment is the stock adjustment that took goods of one line
// out. Pending says it waits for approval, with the goods still in stock.
type ReturnedGoodsAdjustment struct {
	Line     int     `json:"line"`
	ID       string  `json:"id"`
	Number   string  `json:"number"`
	To       string  `json:"to"`
	Pending  bool    `json:"pending,omitempty"`
	Quantity float64 `json:"quantity"`
}

// ReturnedGoodsPort takes goods that came back but cannot be sold out of
// stock, from the warehouses their document put them in, in the caller's
// transaction. A product that keeps no stock is left out. The CapInventoryStock
// provider serves it (pluginkit.ReturnedGoodsFromRegistry).
type ReturnedGoodsPort interface {
	TakeOutReturnedGoods(ctx context.Context, req ReturnedGoodsRequest) ([]ReturnedGoodsAdjustment, error)
}
