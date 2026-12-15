// Package defaultwarehouse picks the warehouse a sale or a register without
// its own warehouse falls back to. The POS product list, the sale and its stock
// decrement all call it, so they always agree on one warehouse.
package defaultwarehouse

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

// Lister reads a page of warehouse rows (the inventory lookup's ListWarehouses).
type Lister func(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)

const page = int32(200)

// ID returns the company's default warehouse id, or "" when it has none: the
// oldest active warehouse (created_at), then the lowest id. An inactive or
// archived warehouse is chosen only when no active one exists.
func ID(ctx context.Context, companyID string, list Lister) (string, error) {
	var rows []map[string]any
	for offset := int32(0); ; offset += page {
		batch, _, err := list(ctx, map[string]any{"company_id": companyID, "__skip_total": true}, page, offset)
		if err != nil {
			return "", err
		}
		rows = append(rows, batch...)
		if len(batch) < int(page) {
			break
		}
	}
	return Pick(rows), nil
}

// Pick chooses the default among warehouse rows (see ID).
func Pick(rows []map[string]any) string {
	type candidate struct {
		id      string
		active  bool
		created time.Time
	}
	cands := make([]candidate, 0, len(rows))
	for _, row := range rows {
		id := strings.TrimSpace(conv.StringifyID(row["id"]))
		if id == "" {
			continue
		}
		active := true
		if v, ok := row["is_active"].(bool); ok && !v {
			active = false
		}
		if v, ok := row["archived"].(bool); ok && v {
			active = false
		}
		cands = append(cands, candidate{id: id, active: active, created: conv.ToTime(row["created_at"])})
	}
	if len(cands) == 0 {
		return ""
	}
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if a.active != b.active {
			return a.active
		}
		// A row without a readable created_at sorts after every dated one.
		if a.created.IsZero() != b.created.IsZero() {
			return !a.created.IsZero()
		}
		if !a.created.Equal(b.created) {
			return a.created.Before(b.created)
		}
		return a.id < b.id
	})
	return cands[0].id
}
