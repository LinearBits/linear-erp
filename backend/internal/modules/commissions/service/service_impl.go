package service

import (
	"context"
	"log/slog"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const entityCommissionEntry = commissionstypes.EntityCommissionEntry

// Service handles commissions domain logic beyond CRUD.
type Service struct {
	deps        pluginkit.ServiceDeps
	financePost plugincaps.FinancePostPort
	posOps      plugincaps.POSSessionOpsPort
	authz       plugincaps.AuthorizationPort
}

// New constructs the commissions service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{
		deps:        deps,
		financePost: journalpost.DeferringPost(deps.Registry, deps.Outbox),
		posOps:      pluginkit.POSSessionOpsFromRegistry(deps.Registry),
		authz:       pluginkit.AuthorizationFromRegistry(deps.Registry),
	}
}

// companyDecimals is the decimals of the scope company's base currency, the
// currency every commission amount is in.
func (s *Service) companyDecimals(ctx context.Context) (int, error) {
	currency, err := plugincaps.CompanyCurrency(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return 0, err
	}
	return money.Decimals(currency), nil
}

func (s *Service) withTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return fn(txCtx)
	})
}

// CalculateCommissionInput is the payload for calculateCommission.
type CalculateCommissionInput struct {
	EmployeeID   string  `json:"employee_id"`
	SaleID       string  `json:"sale_id"`
	SaleTotal    float64 `json:"sale_total"`
	SalesChannel string  `json:"sales_channel"`
}

// CalculateCommission previews the commission for a pre-tax sale amount using
// the same rules/logic precedence as materialized entries. A calculation that
// fails is an error, not a preview of zero.
func (s *Service) CalculateCommission(ctx context.Context, in CalculateCommissionInput) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.CalculateCommission")
	defer span.End()
	decimals, err := s.companyDecimals(ctx)
	var calc commissionCalc
	if err == nil {
		calc, err = s.calculate(ctx, commissionCalcInput{
			EmployeeID:   in.EmployeeID,
			SaleID:       in.SaleID,
			SalesChannel: in.SalesChannel,
			Base:         in.SaleTotal,
			Decimals:     decimals,
		})
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "commissions.calculate_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "commissions.service.calculate_commission"),
		)
		return nil, err
	}
	out := map[string]any{
		"commission_amount":  calc.Amount,
		"tier":               calc.Tier,
		"rule_id":            calc.LogicRuleID,
		"commission_rule_id": calc.CommissionRuleID,
		"used_logic":         calc.UsedLogic,
		"source":             calc.Source,
	}
	// The applied CommissionRule, for the simulator: its name, its type and
	// what it pays (a percent, or a fixed amount per sale). A tiered rule's
	// rate is in its logic table, so it has none here.
	if calc.CommissionRuleID != "" {
		out["rule_name"] = calc.RuleName
		out["commission_type"] = calc.RuleType
		if calc.RuleType != commissionTypeTiered {
			out["rate"] = calc.RuleRate
		}
	}
	return out, nil
}

// RegisterSubscribers materializes commission entries from sales and reverses
// them on sale void and return completion. Handler errors are reported to the
// bus so the outbox redelivers; redeliveries are absorbed by the handlers'
// lookups and the partial unique indexes on commission_entries (000453).
func (s *Service) RegisterSubscribers(bus *events.Bus) {
	for evt, handler := range map[events.Type]events.Handler{
		events.SaleCreated:     s.onSaleCreated,
		events.SaleVoided:      s.onSaleVoided,
		events.ReturnCompleted: s.onReturnCompleted,
	} {
		bus.Subscribe(evt, "commissions.entries", events.WithSubscriberPluginGate("commissions", s.deps.PluginEnabled, handler))
	}
}

func eventScopeContext(ctx context.Context, evt events.Event) context.Context {
	companyID := strings.TrimSpace(evt.CompanyID)
	if companyID == "" {
		companyID = strings.TrimSpace(crud.Stringify(evt.Payload["company_id"]))
	}
	if strings.TrimSpace(evt.TenantID) == "" || companyID == "" {
		return ctx
	}
	return tenant.WithScope(ctx, tenant.Scope{TenantID: evt.TenantID, CompanyID: companyID})
}

// saleCommissionBase is the sale's net_amount: pre-tax, post-discount (tax
// and grand_total are never a base).
func saleCommissionBase(payload map[string]any) float64 {
	return conv.ToFloat64(payload["net_amount"])
}

// saleChannel is "pos" for a sale rung on a register.
func saleChannel(payload map[string]any) string {
	if strings.TrimSpace(crud.Stringify(payload["register_id"])) != "" {
		return "pos"
	}
	return ""
}

func (s *Service) onSaleCreated(ctx context.Context, evt events.Event) error {
	if !events.IsCheckoutSale(evt.Payload) {
		return nil
	}
	employeeID := strings.TrimSpace(crud.Stringify(evt.Payload["employee_id"]))
	if employeeID == "" || evt.EntityID == "" {
		return nil
	}
	base := saleCommissionBase(evt.Payload)
	if base <= 0 {
		return nil
	}
	ctx = eventScopeContext(ctx, evt)
	scope := tenant.FromContext(ctx)
	crudPort := s.deps.CRUD
	existing, _, listErr := crudPort.List(ctx, entityCommissionEntry, map[string]any{
		"tenant_id":   scope.TenantID,
		"company_id":  scope.CompanyID,
		"sale_id":     evt.EntityID,
		"employee_id": employeeID,
		"entry_type":  commissionstypes.EntryTypeSale,
	}, 1, 0)
	if listErr != nil {
		logCommissionFailure(ctx, "commissions.lookup_failed", "on_sale_created", "dedupe_lookup", evt.EntityID, listErr)
		return listErr
	}
	if len(existing) > 0 {
		return nil
	}
	// A redelivered SaleCreated can arrive after the sale was voided or fully
	// refunded (and that event already found nothing to reverse): such a
	// sale earns no commission.
	sale, err := crudPort.Get(ctx, "Sale", evt.EntityID)
	switch {
	case err == nil:
		if saleEarnsNoCommission(sale) {
			return nil
		}
	case !apperr.IsNotFound(err):
		logCommissionFailure(ctx, "commissions.sale_lookup_failed", "on_sale_created", "load_sale", evt.EntityID, err)
		return err
	}
	decimals, err := s.companyDecimals(ctx)
	if err != nil {
		logCommissionFailure(ctx, "commissions.currency_lookup_failed", "on_sale_created", "company_currency", evt.EntityID, err)
		return err
	}
	giftCardProducts := newGiftCardProducts(crudPort, scope, decimals)
	giftCards, err := saleGiftCardNet(ctx, crudPort, giftCardProducts, evt.EntityID)
	if err != nil {
		logCommissionFailure(ctx, "commissions.sale_lines_failed", "on_sale_created", "gift_card_lines", evt.EntityID, err)
		return err
	}
	if base = netOfGiftCards(base, giftCards, decimals); base <= 0 {
		return nil
	}
	// The published commissions.calculate rule that decides the entry is
	// recorded on it (raw_payload.logic_applied), as on sales and invoices.
	calcCtx, decisions := logicinvoke.WithDecisions(ctx)
	calc, err := s.calculate(calcCtx, commissionCalcInput{
		EmployeeID:   employeeID,
		SaleID:       evt.EntityID,
		SalesChannel: saleChannel(evt.Payload),
		Base:         base,
		EffectiveAt:  evt.Timestamp,
		Decimals:     decimals,
	})
	if err != nil {
		logCommissionFailure(ctx, "commissions.calculate_failed", "on_sale_created", "calculate", evt.EntityID, err)
		return err
	}
	if calc.Amount <= 0 {
		return nil
	}
	payload := map[string]any{
		"employee_id":       employeeID,
		"commission_amount": calc.Amount,
		"commission_base":   money.Round(base, decimals),
		"status":            "pending",
		"entry_type":        commissionstypes.EntryTypeSale,
		"sale_id":           evt.EntityID,
		"tenant_id":         scope.TenantID,
		"company_id":        scope.CompanyID,
	}
	setIfNotEmpty(payload, "logic_tier", calc.Tier)
	setIfNotEmpty(payload, "logic_rule_id", calc.LogicRuleID)
	setIfNotEmpty(payload, "commission_rule_id", calc.CommissionRuleID)
	if raw, ok := logicinvoke.PayloadWithDecisions(nil, decisions.List()); ok {
		payload["raw_payload"] = raw
	}
	// The entry is written under a lock on the sale: a void committing while
	// the commission was being worked out either lands first (the locked
	// read sees it and nothing is written) or waits, and its own subscriber
	// then finds this entry to reverse.
	err = s.withTx(ctx, func(txCtx context.Context) error {
		locked, _, lockErr := crudPort.ListForUpdate(txCtx, "Sale", map[string]any{
			"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "id": evt.EntityID,
		}, 1, 0)
		if lockErr != nil {
			return lockErr
		}
		if len(locked) > 0 && saleEarnsNoCommission(locked[0]) {
			return nil
		}
		created, createErr := crudPort.Create(txCtx, entityCommissionEntry, payload)
		if createErr != nil {
			return createErr
		}
		if err := publishEntryCreated(txCtx, created, payload); err != nil {
			return err
		}
		return s.clawBackEarlierReturns(txCtx, giftCardProducts, scope, evt.EntityID, decimals)
	})
	if err != nil {
		if pgerr.IsUniqueConflict(err) {
			return nil
		}
		logCommissionFailure(ctx, "commissions.create_entry_failed", "on_sale_created", "create_entry", evt.EntityID, err)
		return err
	}
	return nil
}

// saleEarnsNoCommission reports a sale that was voided, cancelled or fully
// refunded.
func saleEarnsNoCommission(sale map[string]any) bool {
	switch strings.ToLower(strings.TrimSpace(crud.Stringify(sale["status"]))) {
	case "voided", "cancelled", "refunded":
		return true
	}
	return false
}

// publishEntryCreated publishes an entry written past its service as its
// record change (entity.created), so a workflow on "commission entry created"
// starts for the subscribers' entries as it does for a manual one.
func publishEntryCreated(ctx context.Context, created, payload map[string]any) error {
	row := created
	if row == nil {
		row = payload
	}
	return crud.PublishCreated(ctx, entityCommissionEntry, strings.TrimSpace(conv.AsString(row["id"])), row)
}

func setIfNotEmpty(m map[string]any, key, value string) {
	if strings.TrimSpace(value) != "" {
		m[key] = value
	}
}

func logCommissionFailure(ctx context.Context, event, location, step, saleID string, err error) {
	logging.InfraEvent(ctx, slog.LevelError, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "commissions.service."+location),
		slog.String(logging.FieldFailureStep, step),
		slog.String(logging.FieldErrorKind, string(logging.ErrorKindTransient)),
		slog.String("sale_id", saleID),
		slog.String("module", "commissions"),
	)
}

func (s *Service) onSaleVoided(ctx context.Context, evt events.Event) error {
	if evt.EntityID == "" {
		return nil
	}
	ctx = eventScopeContext(ctx, evt)
	scope := tenant.FromContext(ctx)
	crudPort := s.deps.CRUD
	reason := "sale voided"
	if r := strings.TrimSpace(crud.Stringify(evt.Payload["reason"])); r != "" {
		reason += ": " + r
	}
	decimals, err := s.companyDecimals(ctx)
	if err != nil {
		logCommissionFailure(ctx, "commissions.currency_lookup_failed", "on_sale_voided", "company_currency", evt.EntityID, err)
		return err
	}
	now := s.deps.Now(ctx)
	err = s.withTx(ctx, func(txCtx context.Context) error {
		entries, _, listErr := crudPort.ListForUpdate(txCtx, entityCommissionEntry, map[string]any{
			"tenant_id":  scope.TenantID,
			"company_id": scope.CompanyID,
			"sale_id":    evt.EntityID,
		}, 500, 0)
		if listErr != nil {
			return listErr
		}
		plan := planSaleVoid(entries, decimals)
		byID := make(map[string]map[string]any, len(entries))
		for _, row := range entries {
			byID[strings.TrimSpace(conv.AsString(row["id"]))] = row
		}
		for _, id := range plan.voidIDs {
			row := byID[id]
			if j := accrualReversalJournal(txCtx, entryFields(row), now, decimals); j != nil {
				if postErr := s.postJournal(txCtx, *j); postErr != nil {
					return postErr
				}
			}
			before := maps.Clone(row)
			voided, updErr := crudPort.Update(txCtx, entityCommissionEntry, id, voidPatch(now, "", reason))
			if updErr != nil {
				return updErr
			}
			if voided == nil {
				voided = voidPatch(now, "", reason)
			}
			if err := crud.PublishStatusChange(txCtx, entityCommissionEntry, id, before, voided); err != nil {
				return err
			}
		}
		for _, c := range plan.clawbacks {
			payload := clawbackPayload(c, scope, commissionstypes.EntryTypeVoidClawback, "", reason)
			created, createErr := crudPort.Create(txCtx, entityCommissionEntry, payload)
			if createErr != nil {
				return createErr
			}
			if err := publishEntryCreated(txCtx, created, payload); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if pgerr.IsUniqueConflict(err) {
			// A concurrent delivery of the same void already wrote the clawback.
			return nil
		}
		logCommissionFailure(ctx, "commissions.void_entries_failed", "on_sale_voided", "void_entries", evt.EntityID, err)
		return err
	}
	return nil
}

func (s *Service) onReturnCompleted(ctx context.Context, evt events.Event) error {
	returnID := strings.TrimSpace(evt.EntityID)
	if returnID == "" {
		returnID = strings.TrimSpace(crud.Stringify(evt.Payload["return_id"]))
	}
	if returnID == "" {
		return nil
	}
	ctx = eventScopeContext(ctx, evt)
	scope := tenant.FromContext(ctx)
	crudPort := s.deps.CRUD
	ret, err := crudPort.Get(ctx, "Return", returnID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil
		}
		logCommissionFailure(ctx, "commissions.return_lookup_failed", "on_return_completed", "load_return", "", err)
		return err
	}
	if !rowInScope(ret, scope) {
		return nil
	}
	saleID := strings.TrimSpace(crud.Stringify(ret["sale_id"]))
	if saleID == "" {
		return nil
	}
	decimals, err := s.companyDecimals(ctx)
	if err != nil {
		logCommissionFailure(ctx, "commissions.currency_lookup_failed", "on_return_completed", "company_currency", saleID, err)
		return err
	}
	giftCards := newGiftCardProducts(crudPort, scope, decimals)
	returnedGiftCards, err := returnGiftCardNet(ctx, giftCards, ret)
	if err != nil {
		logCommissionFailure(ctx, "commissions.return_lines_failed", "on_return_completed", "gift_card_lines", saleID, err)
		return err
	}
	returnNet := netOfGiftCards(returnNetAmount(ret), returnedGiftCards, decimals)
	if returnNet <= 0 {
		return nil
	}
	reason := "return " + returnID
	if num := strings.TrimSpace(crud.Stringify(ret["return_number"])); num != "" {
		reason = "return " + num
	}
	daysSinceSale, returnReason := clawbackReturnContext(ctx, crudPort, saleID, ret, reason, s.deps.Now(ctx))
	err = s.withTx(ctx, func(txCtx context.Context) error {
		entries, _, listErr := crudPort.ListForUpdate(txCtx, entityCommissionEntry, map[string]any{
			"tenant_id":  scope.TenantID,
			"company_id": scope.CompanyID,
			"sale_id":    saleID,
		}, 500, 0)
		if listErr != nil {
			return listErr
		}
		entryStatus := make(map[string]string, len(entries))
		for _, entry := range entries {
			if id := strings.TrimSpace(crud.Stringify(entry["id"])); id != "" {
				entryStatus[id] = strings.ToLower(strings.TrimSpace(crud.Stringify(entry["status"])))
			}
		}
		policyCtx, decisions := logicinvoke.WithDecisions(txCtx)
		for _, c := range planReturnClawbacks(entries, returnID, returnNet, decimals) {
			alreadyPaid := entryStatus[c.SourceEntryID] == "paid"
			policy := evaluateCommissionClawbackPolicy(policyCtx, daysSinceSale, alreadyPaid, returnReason, -c.Amount)
			if policy.usedLogic {
				if !policy.allowed || policy.pct <= 0 {
					continue
				}
				if policy.pct < 100 {
					c.Amount = money.Round(c.Amount*(policy.pct/100), decimals)
					if c.Amount == 0 {
						continue
					}
				}
			}
			payload := clawbackPayload(c, scope, commissionstypes.EntryTypeReturnClawback, returnID, reason)
			if raw, ok := logicinvoke.PayloadWithDecisions(payload["raw_payload"], decisions.List()); ok {
				payload["raw_payload"] = raw
			}
			created, createErr := crudPort.Create(txCtx, entityCommissionEntry, payload)
			if createErr != nil {
				return createErr
			}
			if err := publishEntryCreated(txCtx, created, payload); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if pgerr.IsUniqueConflict(err) {
			return nil
		}
		logCommissionFailure(ctx, "commissions.return_clawback_failed", "on_return_completed", "create_clawbacks", saleID, err)
		return err
	}
	return nil
}

// clawBackEarlierReturns books, inside the transaction that just wrote a
// sale's commission entry, the clawbacks of the sale's returns that completed
// before the entry existed. Their ReturnCompleted found nothing to claw back:
// subscribers are not ordered, and a SaleCreated redelivery can book the entry
// long after. A return already clawed back for the entry is skipped, so a late
// ReturnCompleted redelivery and this agree (planReturnClawbacks).
func (s *Service) clawBackEarlierReturns(ctx context.Context, giftCards *giftCardProducts, scope tenant.Scope, saleID string, decimals int) error {
	crudPort := s.deps.CRUD
	listed, _, err := crudPort.List(ctx, "Return", map[string]any{
		"tenant_id":  scope.TenantID,
		"company_id": scope.CompanyID,
		"sale_id":    saleID,
		"status":     plugincaps.ReturnStatusCompleted,
	}, 500, 0)
	if err != nil || len(listed) == 0 {
		return err
	}
	entries, _, err := crudPort.ListForUpdate(ctx, entityCommissionEntry, map[string]any{
		"tenant_id":  scope.TenantID,
		"company_id": scope.CompanyID,
		"sale_id":    saleID,
	}, 500, 0)
	if err != nil {
		return err
	}
	for _, row := range listed {
		returnID := strings.TrimSpace(crud.Stringify(row["id"]))
		if returnID == "" {
			continue
		}
		// A Return list leaves the lines out; the gift card share needs them.
		ret, err := crudPort.Get(ctx, "Return", returnID)
		if err != nil {
			return err
		}
		if !rowInScope(ret, scope) || ret["voided_at"] != nil || conv.ToBool(ret["voided"]) {
			continue
		}
		returnedGiftCards, err := returnGiftCardNet(ctx, giftCards, ret)
		if err != nil {
			return err
		}
		reason := "return " + returnID
		if num := strings.TrimSpace(crud.Stringify(ret["return_number"])); num != "" {
			reason = "return " + num
		}
		net := netOfGiftCards(returnNetAmount(ret), returnedGiftCards, decimals)
		for _, c := range planReturnClawbacks(entries, returnID, net, decimals) {
			payload := clawbackPayload(c, scope, commissionstypes.EntryTypeReturnClawback, returnID, reason)
			created, err := crudPort.Create(ctx, entityCommissionEntry, payload)
			if err != nil {
				return err
			}
			if err := publishEntryCreated(ctx, created, payload); err != nil {
				return err
			}
			if created == nil {
				created = payload
			}
			entries = append(entries, created)
		}
	}
	return nil
}

func rowInScope(row map[string]any, scope tenant.Scope) bool {
	if tid := strings.TrimSpace(crud.Stringify(row["tenant_id"])); tid != "" && scope.TenantID != "" && tid != scope.TenantID {
		return false
	}
	if cid := strings.TrimSpace(crud.Stringify(row["company_id"])); cid != "" && scope.CompanyID != "" && cid != scope.CompanyID {
		return false
	}
	return true
}

func clawbackPayload(c commissionClawback, scope tenant.Scope, entryType, returnID, reason string) map[string]any {
	payload := map[string]any{
		"employee_id":       c.EmployeeID,
		"commission_amount": c.Amount,
		"status":            "pending",
		"entry_type":        entryType,
		"sale_id":           c.SaleID,
		"source_entry_id":   c.SourceEntryID,
		"adjustment_reason": reason,
		"tenant_id":         scope.TenantID,
		"company_id":        scope.CompanyID,
	}
	if returnID != "" {
		payload["return_id"] = returnID
	}
	return payload
}
