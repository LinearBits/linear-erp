package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/productfields"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
)

// reorderFactsSQL lists what the reorder rule is asked about catalog's items
// ($3) in the warehouses $4 (NULL: every one): each item over all of them, with
// the warehouse when one holds all there is, and each item in a warehouse that
// has a level of its own. $5 adds the items those warehouses hold nothing of.
var reorderFactsSQL = productfields.LowStockItemsCTE(3, 4) + `,
	held AS (
		SELECT product_id, product_variant_id, GROUPING(product_variant_id) = 1 AS whole,
			CASE WHEN COUNT(DISTINCT warehouse_id) = 1 THEN MIN(warehouse_id) END AS warehouse_id
		FROM stock_levels
		WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
			AND ($4::text[] IS NULL OR warehouse_id = ANY($4::text[]))
		GROUP BY GROUPING SETS ((product_id), (product_id, product_variant_id))
	)
	SELECT t.product_id, COALESCE(t.variant_id, ''), false, COALESCE(h.warehouse_id, ''),
		t.on_hand::float8, GREATEST(t.threshold, 0)::float8, 0::float8
	FROM totals t
	LEFT JOIN held h ON h.product_id = t.product_id
		AND CASE WHEN t.variant_id IS NULL THEN h.whole ELSE NOT h.whole AND h.product_variant_id = t.variant_id END
	UNION ALL
	SELECT product_id, COALESCE(variant_id, ''), true, warehouse_id,
		on_hand::float8, GREATEST(threshold, 0)::float8, CASE WHEN max_stock > threshold THEN max_stock ELSE 0 END::float8
	FROM warehouse_levels
	UNION ALL
	SELECT a.product_id, a.variant_id, false, CASE WHEN cardinality($4::text[]) = 1 THEN ($4::text[])[1] ELSE '' END,
		0::float8, COALESCE(NULLIF(a.threshold, 0), (SELECT threshold FROM company_level))::float8, 0::float8
	FROM jsonb_to_recordset($3::jsonb) AS a(product_id text, variant_id text, threshold numeric)
	WHERE $5 AND NOT EXISTS (
		SELECT 1 FROM stocked s WHERE s.product_id = a.product_id AND COALESCE(s.variant_id, '') = a.variant_id
	)`

// ruledItem is a stocked item for the low-stock query, with the levels the
// company's own reorder rule makes of its warehouses' own.
type ruledItem struct {
	plugincaps.StockedItem
	WarehouseLevels map[string]string `json:"warehouse_levels,omitempty"`
}

// neverLow is the level of an item the rule does not want ordered.
const neverLow = "-1"

// ReorderAnswers are the answers of the company's own reorder rule: about an
// item over every warehouse (WarehouseID empty), and in each that has a level of
// its own.
type ReorderAnswers map[types.StockKey]reorderAnswer

// Advice is the answer about an item. It is noted on the decisions ctx collects
// (logicinvoke.WithDecisions).
func (a ReorderAnswers) Advice(ctx context.Context, key types.StockKey) plugincaps.ReorderAdvice {
	answer := a[key]
	logicinvoke.ReplayDecisions(ctx, answer.decisions)
	return answer.ReorderAdvice
}

type reorderAnswer struct {
	plugincaps.ReorderAdvice
	decisions []logicinvoke.Decision
	// rule is the revision that answered.
	rule string
}

// A list asks about every stocked item of the company, and each time a rule is
// asked its history grows by one. So an answer is kept for as long as the rule
// and the item's figures stay as they are, the hours below at the most.
const (
	reorderAnswersTTL = 6 * time.Hour
	reorderAnswersMax = 50_000
)

var keptReorderAnswers = sync.OnceValue(func() *rulecache.Shared[reorderAnswer] {
	return rulecache.NewShared[reorderAnswer](reorderAnswersTTL, reorderAnswersMax)
})

var errReorderRuleUnread = errors.New("the reorder rule could not be read")

type rowsQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// RuledItemsParam is the stocked items as the parameter of
// productfields.LowStockItemsCTE, with the levels the company's own reorder rule
// gives them, and that rule's answers. Without such a rule, and where it cannot
// answer, the levels stay the items' own. branches are the warehouses that
// count, nil for every one.
func RuledItemsParam(
	ctx context.Context, q rowsQuerier, tenantID, companyID string, stocked []plugincaps.StockedItem, branches []string,
) (string, ReorderAnswers, error) {
	answers, err := askReorderRule(ctx, q, tenantID, companyID, stocked, branches, false)
	if err != nil {
		return "", nil, err
	}
	if answers == nil {
		param, err := LowStockItemsParam(stocked)
		return param, nil, err
	}
	ruled := make([]ruledItem, len(stocked))
	at := make(map[types.StockKey]int, len(stocked))
	for i, item := range stocked {
		ruled[i].StockedItem = item
		at[types.StockKey{ProductID: item.ProductID, VariantID: item.VariantID}] = i
	}
	for key, answer := range answers {
		level := strconv.FormatFloat(answer.Level, 'f', -1, 64)
		if answer.HeldBack {
			level = neverLow
		}
		item := &ruled[at[types.StockKey{ProductID: key.ProductID, VariantID: key.VariantID}]]
		if key.WarehouseID == "" {
			item.Threshold = level
			continue
		}
		if item.WarehouseLevels == nil {
			item.WarehouseLevels = map[string]string{}
		}
		item.WarehouseLevels[key.WarehouseID] = level
	}
	raw, err := json.Marshal(ruled)
	if err != nil {
		return "", nil, fmt.Errorf("encode ruled items: %w", err)
	}
	return string(raw), answers, nil
}

// ReorderAdvice is what the company's own reorder rule says about each of items,
// in their order, on their stock in the warehouses branches (nil for every one);
// nil without such a rule.
func ReorderAdvice(
	ctx context.Context, q rowsQuerier, tenantID, companyID string, items []plugincaps.StockedItem, branches []string,
) ([]plugincaps.ReorderAdvice, error) {
	answers, err := askReorderRule(ctx, q, tenantID, companyID, items, branches, true)
	if err != nil || answers == nil {
		return nil, err
	}
	out := make([]plugincaps.ReorderAdvice, len(items))
	for i, item := range items {
		key := types.StockKey{ProductID: item.ProductID, VariantID: item.VariantID}
		if len(branches) == 1 {
			// A warehouse with a level of its own goes by that.
			own := key
			own.WarehouseID = branches[0]
			if _, ok := answers[own]; ok {
				key = own
			}
		}
		out[i] = answers.Advice(ctx, key)
	}
	return out, nil
}

// askReorderRule asks the company's own reorder rule about items in the
// warehouses branches (nil for every one); unstocked also about those they hold
// nothing of. It returns nil without such a rule.
func askReorderRule(
	ctx context.Context, q rowsQuerier, tenantID, companyID string, items []plugincaps.StockedItem, branches []string, unstocked bool,
) (ReorderAnswers, error) {
	if len(items) == 0 || !ownReorderRule(ctx) {
		return nil, nil
	}
	asked, err := reorderQuestions(ctx, q, tenantID, companyID, items, branches, unstocked)
	if err != nil {
		return nil, err
	}
	answers := make(ReorderAnswers, len(asked))
	ctx = rulecache.With(ctx)
	rule := ""
	for i, f := range asked {
		var answer reorderAnswer
		if i == 0 {
			// Asked each time: it names the revision that the kept answers are of.
			answer, _ = f.answer(ctx)
			if rule = answer.rule; rule == "" {
				return nil, nil
			}
		} else if answer, err = keptReorderAnswers().Load(ctx, fmt.Sprintf("%s %#v", rule, f), func() (reorderAnswer, error) {
			return f.answer(ctx)
		}); err != nil {
			continue
		}
		key := types.StockKey{ProductID: f.productID, VariantID: f.variantID}
		if f.atWarehouse {
			key.WarehouseID = f.warehouseID
		}
		answers[key] = answer
	}
	return answers, nil
}

// ownReorderRule reports whether the company wrote its own reorder rule. The
// platform's only says what to order when an item runs low, so the lists do not
// ask it.
func ownReorderRule(ctx context.Context) bool {
	own, err := runner.Own(ctx, inventoryReorderPolicyLogicKey)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "inventory.reorder_policy.read_failed", logging.ErrorAttr(err),
			slog.String("logic_key", inventoryReorderPolicyLogicKey))
	}
	return own
}

// reorderQuestions reads the figures of the items the rule is asked about.
func reorderQuestions(
	ctx context.Context, q rowsQuerier, tenantID, companyID string, items []plugincaps.StockedItem, branches []string, unstocked bool,
) ([]reorderFacts, error) {
	param, err := LowStockItemsParam(items)
	if err != nil {
		return nil, err
	}
	terms := make(map[stockItem]plugincaps.StockedItem, len(items))
	for _, item := range items {
		terms[stockItem{item.ProductID, item.VariantID}] = item
	}
	rows, err := q.Query(ctx, reorderFactsSQL, tenantID, companyID, param, branches, unstocked)
	if err != nil {
		return nil, fmt.Errorf("read what the reorder rule decides on: %w", err)
	}
	var out []reorderFacts
	var f reorderFacts
	if _, err := pgx.ForEachRow(rows, []any{
		&f.productID, &f.variantID, &f.atWarehouse, &f.warehouseID, &f.onHand, &f.reorderPoint, &f.warehouseMax,
	}, func() error {
		item := terms[stockItem{f.productID, f.variantID}]
		f.sku, f.reorderQuantity, f.maxStockLevel = item.SKU, item.ReorderQuantity, item.MaxStockLevel
		f.leadTimeDays, f.unitCost = float64(item.LeadTimeDays), item.UnitCost
		out = append(out, f)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read what the reorder rule decides on: %w", err)
	}
	return out, nil
}

// answer asks the company's own rule. One that has no answer for the item leaves
// it its own level; the error means that there was no such rule to ask.
func (f reorderFacts) answer(ctx context.Context) (reorderAnswer, error) {
	ctx, decided := logicinvoke.WithDecisions(ctx)
	advice, r := f.decide(ctx)
	if !r.Source.Own() {
		return reorderAnswer{}, errReorderRuleUnread
	}
	return reorderAnswer{advice, decided.List(), fmt.Sprint(r.Source, r.Trace["revision_id"], r.Trace["revision"])}, nil
}
