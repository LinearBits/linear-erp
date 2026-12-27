package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// maxPlanModels bounds one plan: the published forecasts it reads.
const maxPlanModels = 500

// incomingOrderStatuses are the purchase order statuses whose goods are still
// to come. A draft counts: an order drafted from the plan must not be
// suggested again.
var incomingOrderStatuses = []string{"draft", "submitted", "approved", "sent", "partially_received"}

// ReplenishmentRequest is the payload of planReplenishment. Zero values take
// the defaults (95% service level, a 7-day review, a 30-day order cycle).
type ReplenishmentRequest struct {
	// WarehouseID limits the plan to the forecasts made for one warehouse.
	WarehouseID  string  `json:"warehouse_id"`
	ServiceLevel float64 `json:"service_level"`
	ReviewDays   int     `json:"review_days"`
	CycleDays    int     `json:"cycle_days"`
}

// ReplenishmentPlan is what to buy, and when, to serve the published
// forecasts.
type ReplenishmentPlan struct {
	AsOf         string              `json:"as_of"`
	ServiceLevel float64             `json:"service_level"`
	ReviewDays   int                 `json:"review_days"`
	CycleDays    int                 `json:"cycle_days"`
	Items        []ReplenishmentItem `json:"items"`
	// Unpublished counts trained forecasts that are not published: the plan
	// leaves them out.
	Unpublished int `json:"unpublished"`
	// Outdated counts published forecasts with no predictions for the product
	// and warehouse they now name (either was changed after training): the
	// plan leaves them out until they are retrained.
	Outdated int `json:"outdated"`
	// Truncated: more published forecasts exist than one plan reads.
	Truncated bool `json:"truncated"`
}

// ReplenishmentItem is one published forecast's product in the plan.
type ReplenishmentItem struct {
	ModelID     string `json:"model_id"`
	ModelName   string `json:"model_name"`
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name"`
	SKU         string `json:"sku"`
	// WarehouseID is the warehouse the forecast covers; empty for all of them.
	WarehouseID string  `json:"warehouse_id"`
	SupplierID  string  `json:"supplier_id"`
	UnitCost    float64 `json:"unit_cost"`
	// LeadTimeDays is the product's lead time. LeadTimeSet is false when the
	// product has none: the plan then protects the review interval only.
	LeadTimeDays int  `json:"lead_time_days"`
	LeadTimeSet  bool `json:"lead_time_set"`
	// Stale: the forecast's last period has ended; the plan runs on its last
	// rate until the model is retrained.
	Stale bool `json:"stale"`
	// SpreadUnknown: the forecast was trained before its error was measured,
	// so no buffer can be sized and the plan holds none.
	SpreadUnknown bool `json:"spread_unknown"`

	Urgency           string  `json:"urgency"`
	SuggestedQuantity float64 `json:"suggested_quantity"`
	SuggestedValue    float64 `json:"suggested_value"`
	Expedite          bool    `json:"expedite"`
	// Capped: the product's maximum stock is below what the forecast needs.
	Capped bool `json:"capped"`
	// HeldBack: the company's own reorder rule says not to order the product.
	// RuleLevel is the level at which that rule calls it low, when it is, and
	// Priority how pressing the rule says that is.
	HeldBack  bool    `json:"held_back,omitempty"`
	RuleLevel float64 `json:"rule_level,omitempty"`
	Priority  string  `json:"priority,omitempty"`

	OnHand    float64 `json:"on_hand"`
	Reserved  float64 `json:"reserved"`
	Available float64 `json:"available"`
	OnOrder   float64 `json:"on_order"`
	// OnOrderShare is the share this forecast counts of the product's open
	// purchase orders that name no warehouse (1 unless the product has forecasts for several
	// warehouses); OverdueOnOrder and UndatedOnOrder are the parts of OnOrder
	// past their expected day and without one.
	OnOrderShare   float64 `json:"on_order_share"`
	OverdueOnOrder float64 `json:"overdue_on_order"`
	UndatedOnOrder float64 `json:"undated_on_order"`
	Position       float64 `json:"position"`
	DailyDemand    float64 `json:"daily_demand"`
	SafetyStock    float64 `json:"safety_stock"`
	ReorderPoint   float64 `json:"reorder_point"`
	OrderUpTo      float64 `json:"order_up_to"`

	CoverDays    *int    `json:"cover_days"`
	BufferBreach *string `json:"buffer_breach"`
	Stockout     *string `json:"stockout"`
	OrderBy      *string `json:"order_by"`

	Projection []ProjectionRow `json:"projection"`
}

// ProjectionRow is the stock one forecast period opens and closes with.
type ProjectionRow struct {
	PeriodStart string  `json:"period_start"`
	PeriodEnd   string  `json:"period_end"`
	Label       string  `json:"label"`
	Opening     float64 `json:"opening"`
	Demand      float64 `json:"demand"`
	Receipts    float64 `json:"receipts"`
	Closing     float64 `json:"closing"`
}

type planSettings struct {
	serviceLevel          float64
	reviewDays, cycleDays int
}

func (r ReplenishmentRequest) settings() (planSettings, error) {
	s := planSettings{serviceLevel: DefaultServiceLevel, reviewDays: DefaultReviewDays, cycleDays: DefaultCycleDays}
	if r.ServiceLevel != 0 {
		if r.ServiceLevel < 50 || r.ServiceLevel > 99.9 {
			return s, apperr.Validation("service_level must be from 50 to 99.9")
		}
		s.serviceLevel = r.ServiceLevel
	}
	if r.ReviewDays != 0 {
		if r.ReviewDays < 1 || r.ReviewDays > 90 {
			return s, apperr.Validation("review_days must be from 1 to 90")
		}
		s.reviewDays = r.ReviewDays
	}
	if r.CycleDays != 0 {
		if r.CycleDays < 1 || r.CycleDays > 365 {
			return s, apperr.Validation("cycle_days must be from 1 to 365")
		}
		s.cycleDays = r.CycleDays
	}
	return s, nil
}

// planModel is a published forecast with its predictions. sigma is nil for a
// model trained before the spread of its errors was kept.
type planModel struct {
	id, name, productID, warehouseID, period string
	sigma                                    *float64
	periods                                  []PlanPeriod
}

// forecastRate is the mean daily demand a warehouse's forecast predicts.
type forecastRate struct {
	modelID, productID, warehouseID string
	daily                           float64
}

// receiptShares divides each product's open purchase orders among the
// warehouses that forecast it when they name none of them: the forecasts of
// two warehouses would each count all of it and both look covered;
// instead each warehouse counts the share its forecast demand is of the
// product's (an even share when none predicts any demand).
//
// The share is the warehouse's, not the forecast's: two forecasts of one
// warehouse (a weekly and a monthly one) plan the same stock twice over, so
// each counts the whole of that warehouse's share, at the mean of what they
// predict. The result is keyed by model; a forecast not in it (one for all
// warehouses, or of the only warehouse that forecasts the product) counts
// every order.
func receiptShares(rates []forecastRate) map[string]float64 {
	type warehouse struct {
		total float64
		count int
	}
	type product struct {
		warehouses map[string]*warehouse
		order      []string
	}
	products := map[string]*product{}
	for _, r := range rates {
		p := products[r.productID]
		if p == nil {
			p = &product{warehouses: map[string]*warehouse{}}
			products[r.productID] = p
		}
		w := p.warehouses[r.warehouseID]
		if w == nil {
			w = &warehouse{}
			p.warehouses[r.warehouseID] = w
			p.order = append(p.order, r.warehouseID)
		}
		w.total += math.Max(0, r.daily)
		w.count++
	}
	shares := make(map[string]float64, len(rates))
	for _, r := range rates {
		p := products[r.productID]
		if len(p.warehouses) < 2 {
			continue
		}
		var demand float64
		for _, id := range p.order {
			w := p.warehouses[id]
			demand += w.total / float64(w.count)
		}
		w := p.warehouses[r.warehouseID]
		if demand > 0 {
			shares[r.modelID] = w.total / float64(w.count) / demand
		} else {
			shares[r.modelID] = 1 / float64(len(p.warehouses))
		}
	}
	return shares
}

type stockRow struct {
	productID, warehouseID string
	onHand, reserved       float64
}

type receiptRow struct {
	productID string
	// warehouseID is empty for an order that names no warehouse.
	warehouseID string
	Receipt
}

var urgencyRank = map[string]int{UrgencyOverdue: 0, UrgencyOrderNow: 1, UrgencySoon: 2, UrgencyCovered: 3}

// assemblePlan plans each forecast against its product's stock, open orders
// and buying terms. A forecast for one warehouse counts that warehouse's
// stock, one for all warehouses counts all of it. A purchase order for a
// warehouse counts there alone; of those that name none, a forecast counts the
// share shares gives it (see receiptShares), all of them when it has none. A forecast whose
// product the catalog no longer holds is left out. rules is what the company's
// own reorder rule says about each forecast's product, by model.
//
// Items come most urgent first, then by the day to order by, then by the
// value of the order.
func assemblePlan(
	models []planModel,
	stock []stockRow,
	receipts []receiptRow,
	facts map[string]plugincaps.ProductSupplyFacts,
	shares map[string]float64,
	rules map[string]plugincaps.ReorderAdvice,
	s planSettings,
	today time.Time,
) []ReplenishmentItem {
	items := make([]ReplenishmentItem, 0, len(models))
	for _, m := range models {
		f, ok := facts[m.productID]
		if !ok {
			continue
		}
		leadTime := min(max(f.LeadTimeDays, 0), MaxLeadTimeDays)
		in := PlanInput{
			Today: today, Periods: m.periods,
			LeadTimeDays: leadTime, ReviewDays: s.reviewDays, CycleDays: s.cycleDays,
			ServiceLevel: s.serviceLevel, MinOrder: f.ReorderQuantity, MaxStock: f.MaxStockLevel,
		}
		if m.sigma != nil {
			in.Sigma = *m.sigma
		}
		share, shared := shares[m.id]
		if !shared || m.warehouseID == "" {
			share = 1
		}
		for _, row := range stock {
			if row.productID == m.productID && (m.warehouseID == "" || row.warehouseID == m.warehouseID) {
				in.OnHand += row.onHand
				in.Reserved += row.reserved
			}
		}
		for _, r := range receipts {
			if r.productID != m.productID {
				continue
			}
			counted := share
			if r.warehouseID != "" && m.warehouseID != "" {
				if r.warehouseID != m.warehouseID {
					continue
				}
				counted = 1
			}
			in.Receipts = append(in.Receipts, Receipt{Quantity: r.Quantity * counted, Due: r.Due})
		}
		plan := Plan(in).follow(rules[m.id], in)
		item := ReplenishmentItem{
			ModelID: m.id, ModelName: m.name, ProductID: m.productID, ProductName: f.Name, SKU: f.SKU,
			WarehouseID: m.warehouseID, SupplierID: f.SupplierID, UnitCost: f.UnitCost,
			LeadTimeDays: leadTime, LeadTimeSet: leadTime > 0,
			Stale:         len(m.periods) > 0 && m.periods[len(m.periods)-1].End.Before(today),
			SpreadUnknown: m.sigma == nil,
			Urgency:       plan.Urgency, SuggestedQuantity: plan.SuggestedQuantity,
			SuggestedValue: round4(plan.SuggestedQuantity * f.UnitCost), Expedite: plan.Expedite, Capped: plan.Capped,
			HeldBack: plan.HeldBack, RuleLevel: plan.RuleLevel, Priority: plan.Priority,
			OnHand: round4(in.OnHand), Reserved: round4(in.Reserved), Available: plan.Available,
			OnOrder: plan.OnOrder, OnOrderShare: round4(share),
			OverdueOnOrder: plan.OverdueOnOrder, UndatedOnOrder: plan.UndatedOnOrder,
			Position: plan.Position, DailyDemand: plan.DailyDemand,
			SafetyStock: plan.SafetyStock, ReorderPoint: plan.ReorderPoint, OrderUpTo: plan.OrderUpTo,
			CoverDays: plan.CoverDays, BufferBreach: dayString(plan.BufferBreach),
			Stockout: dayString(plan.Stockout), OrderBy: dayString(plan.OrderBy),
			Projection: make([]ProjectionRow, 0, len(plan.Projection)),
		}
		for _, p := range plan.Projection {
			item.Projection = append(item.Projection, ProjectionRow{
				PeriodStart: p.Start.Format(dayLayout), PeriodEnd: p.End.Format(dayLayout),
				Label:   PeriodLabel(p.Start, m.period),
				Opening: p.Opening, Demand: p.Demand, Receipts: p.Receipts, Closing: p.Closing,
			})
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if ra, rb := urgencyRank[a.Urgency], urgencyRank[b.Urgency]; ra != rb {
			return ra < rb
		}
		if oa, ob := derefDay(a.OrderBy), derefDay(b.OrderBy); oa != ob {
			return oa < ob
		}
		if a.SuggestedValue != b.SuggestedValue {
			return a.SuggestedValue > b.SuggestedValue
		}
		return a.ProductName < b.ProductName
	})
	return items
}

func dayString(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(dayLayout)
	return &s
}

// derefDay orders a missing day after every real one.
func derefDay(s *string) string {
	if s == nil {
		return "9999-12-31"
	}
	return *s
}

// PlanReplenishment plans what to buy for every published forecast of the
// caller's company: each forecast's product is projected day by day from its
// stock, its open purchase orders and the forecast (see Plan), with the
// product's lead time, order size and stock ceiling from the catalog. A reorder
// rule of the company's own (inventory.reorder.policy) comes before the forecast.
func (s *Service) PlanReplenishment(ctx context.Context, req ReplenishmentRequest) (*ReplenishmentPlan, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.PlanReplenishment")
	defer span.End()
	// The plan prices every line at the product's cost.
	if !plugincaps.SeesProductCost(ctx, pluginkit.AuthorizationFromRegistry(s.deps.Registry)) {
		return nil, plugincaps.ErrProductCostHidden
	}
	out, err := s.planReplenishment(ctx, req)
	if err != nil {
		observability.RecordSpanError(span, err)
		return nil, err
	}
	return out, nil
}

func (s *Service) planReplenishment(ctx context.Context, req ReplenishmentRequest) (*ReplenishmentPlan, error) {
	settings, err := req.settings()
	if err != nil {
		return nil, err
	}
	scope, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	if scope.TenantID == "" || scope.CompanyID == "" {
		return nil, apperr.Validation("a company is required to plan replenishment")
	}
	warehouseID := strings.TrimSpace(req.WarehouseID)
	out := &ReplenishmentPlan{
		ServiceLevel: settings.serviceLevel, ReviewDays: settings.reviewDays, CycleDays: settings.cycleDays,
		Items: []ReplenishmentItem{},
	}
	err = s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		q := db.TxFromContext(txCtx)
		if q == nil {
			return apperr.ServiceUnavailable("replenishment planning requires a database transaction")
		}
		loc, err := companyLocation(txCtx, q, scope)
		if err != nil {
			return err
		}
		now := s.deps.Now(txCtx).In(loc)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		out.AsOf = today.Format(dayLayout)

		models, outdated, truncated, err := loadPlanModels(txCtx, q, scope, warehouseID)
		if err != nil {
			return err
		}
		out.Truncated, out.Outdated = truncated, outdated
		if err := q.QueryRow(txCtx, `SELECT count(*) FROM forecast_models
			WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL
			  AND COALESCE(archived, false) = false AND status = $3
			  AND ($4::text IS NULL OR warehouse_id = $4)`,
			scope.TenantID, scope.CompanyID, StatusTrained, nullableString(warehouseID)).Scan(&out.Unpublished); err != nil {
			return fmt.Errorf("count unpublished forecasts: %w", err)
		}
		if len(models) == 0 {
			return nil
		}
		productIDs := make([]string, 0, len(models))
		seen := map[string]bool{}
		for _, m := range models {
			if !seen[m.productID] {
				seen[m.productID] = true
				productIDs = append(productIDs, m.productID)
			}
		}
		facts, err := s.productSupplyFacts(txCtx, scope, productIDs)
		if err != nil {
			return err
		}
		stock, err := loadPlanStock(txCtx, q, scope, productIDs)
		if err != nil {
			return err
		}
		receipts, err := loadPlanReceipts(txCtx, q, scope, productIDs, loc, today)
		if err != nil {
			return err
		}
		rates, err := loadWarehouseRates(txCtx, q, scope, productIDs)
		if err != nil {
			return err
		}
		rules, err := s.reorderRules(txCtx, scope, models, facts)
		if err != nil {
			return err
		}
		out.Items = assemblePlan(models, stock, receipts, facts, receiptShares(rates), rules, settings, today)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
