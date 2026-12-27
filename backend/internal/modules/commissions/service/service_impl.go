package service

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salesperson"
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

// companyDay is at's calendar day for the scope's company, as a date column
// holds it.
func (s *Service) companyDay(ctx context.Context, at time.Time) string {
	return companyday.TodayString(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID, at)
}

func (s *Service) withTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return s.deps.TxMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return fn(txCtx)
	})
}

// RegisterSubscribers materializes commission entries from sales and reverses
// them on sale void and return completion, and keeps an invoice's entries what
// the invoice and its credit notes make them (invoice_commission.go). Handler
// errors are reported to the bus so the outbox redelivers; redeliveries are
// absorbed by the handlers' lookups and the partial unique indexes on
// commission_entries (000453).
//
// While commissions is off nothing new earns, but what a sale or an invoice
// earned before still follows it: a void or return that is skipped would leave
// commission owed on it for good.
func (s *Service) RegisterSubscribers(bus *events.Bus) {
	for evt, handler := range map[events.Type]events.Handler{
		events.SaleCreated:     events.WithSubscriberPluginGate("commissions", s.deps.PluginEnabled, s.onSaleCreated),
		events.SaleVoided:      s.onSaleVoided,
		events.ReturnCompleted: s.onReturnCompleted,
	} {
		bus.Subscribe(evt, "commissions.entries", handler)
	}
	for _, evt := range invoiceEvents {
		bus.Subscribe(evt, "commissions.invoice_entries", s.onInvoiceChanged)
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
	// The cashier earns it, unless the till named somebody else as having sold it.
	employeeID := strings.TrimSpace(crud.Stringify(evt.Payload[salesperson.Field]))
	if employeeID == "" {
		employeeID = strings.TrimSpace(crud.Stringify(evt.Payload["employee_id"]))
	}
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
		"earned_date":       s.companyDay(ctx, evt.Timestamp),
		"tenant_id":         scope.TenantID,
		"company_id":        scope.CompanyID,
	}
	calc.describe(payload)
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
	today := s.companyDay(ctx, now)
	sale, err := crudPort.Get(ctx, "Sale", evt.EntityID)
	if err != nil && !apperr.IsNotFound(err) {
		logCommissionFailure(ctx, "commissions.sale_lookup_failed", "on_sale_voided", "load_sale", evt.EntityID, err)
		return err
	}
	voided := clawbackCase{
		cause:  clawbackCauseSaleVoided,
		reason: cmp.Or(strings.TrimSpace(crud.Stringify(evt.Payload["reason"])), crud.Stringify(sale["void_reason"])),
		days:   daysBetween(firstNonZeroTime(sale["sale_date"], sale["created_at"]), firstNonZeroTime(sale["voided_at"], now)),
	}
	err = s.withTx(ctx, func(txCtx context.Context) error {
		entries, _, listErr := crudPort.ListForUpdate(txCtx, entityCommissionEntry, map[string]any{
			"tenant_id":  scope.TenantID,
			"company_id": scope.CompanyID,
			"sale_id":    evt.EntityID,
		}, 500, 0)
		if listErr != nil {
			return listErr
		}
		byID := rowsByID(entries)
		policies := map[string]clawbackPolicyResult{}
		plan := planSaleVoid(entries, decimals, func(e entryView, left float64) float64 {
			asked := voided
			asked.paid, asked.amount, asked.value = e.Settled(), left, e.Base
			policies[e.ID] = evaluateCommissionClawbackPolicy(txCtx, asked)
			return policies[e.ID].share()
		})
		for id, policy := range policies {
			if policy.share() == 0 {
				if err := s.keepCommission(txCtx, byID[id], reason, policy); err != nil {
					return err
				}
			}
		}
		for _, id := range plan.voidIDs {
			if err := s.voidOpenEntry(txCtx, byID[id], now, decimals, reason); err != nil {
				return err
			}
		}
		for _, c := range plan.clawbacks {
			payload := clawbackPayload(c, scope, today, commissionstypes.EntryTypeVoidClawback, "", reason)
			policies[c.SourceEntryID].sign(payload)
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

// voidOpenEntry voids a locked entry that is not paid, because of what happened
// to its document, and reverses its accrual if it was approved.
func (s *Service) voidOpenEntry(ctx context.Context, row map[string]any, now time.Time, decimals int, reason string) error {
	e := entryFields(row)
	if j := accrualReversalJournal(ctx, e, now, decimals); j != nil {
		if err := s.postJournal(ctx, *j); err != nil {
			return err
		}
	}
	before, patch := maps.Clone(row), voidPatch(now, "", reason)
	voided, err := s.deps.CRUD.Update(ctx, entityCommissionEntry, e.ID, patch)
	if err != nil {
		return err
	}
	if voided == nil {
		voided = patch
	}
	return crud.PublishStatusChange(ctx, entityCommissionEntry, e.ID, before, voided)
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
	back, err := s.completedReturn(ctx, newGiftCardProducts(crudPort, scope, decimals), saleID, ret, decimals)
	if err != nil {
		logCommissionFailure(ctx, "commissions.return_lines_failed", "on_return_completed", "gift_card_lines", saleID, err)
		return err
	}
	if back.asked.value <= 0 {
		return nil
	}
	err = s.withTx(ctx, func(txCtx context.Context) error {
		entries, _, listErr := crudPort.ListForUpdate(txCtx, entityCommissionEntry, map[string]any{
			"tenant_id":  scope.TenantID,
			"company_id": scope.CompanyID,
			"sale_id":    saleID,
		}, 500, 0)
		if listErr != nil {
			return listErr
		}
		_, bookErr := s.bookReturnClawbacks(txCtx, scope, entries, back, decimals)
		return bookErr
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

// completedReturn is a completed return as its sale's commission reads it.
type completedReturn struct {
	id, label string
	asked     clawbackCase
}

func (s *Service) completedReturn(ctx context.Context, giftCards *giftCardProducts, saleID string, ret map[string]any, decimals int) (completedReturn, error) {
	returnedGiftCards, err := returnGiftCardNet(ctx, giftCards, ret)
	if err != nil {
		return completedReturn{}, err
	}
	id := strings.TrimSpace(crud.Stringify(ret["id"]))
	label := "return " + cmp.Or(strings.TrimSpace(crud.Stringify(ret["return_number"])), id)
	days, reason := clawbackReturnContext(ctx, s.deps.CRUD, saleID, ret, label, s.deps.Now(ctx))
	return completedReturn{id: id, label: label, asked: clawbackCase{
		cause: clawbackCauseReturn, reason: reason, days: days,
		value: netOfGiftCards(returnNetAmount(ret), returnedGiftCards, decimals),
	}}, nil
}

// bookReturnClawbacks takes back a return's share of the sale's locked entries,
// as much of it as the clawback rule says, and returns the entries it wrote.
func (s *Service) bookReturnClawbacks(ctx context.Context, scope tenant.Scope, entries []map[string]any, back completedReturn, decimals int) ([]map[string]any, error) {
	today, byID := s.companyDay(ctx, s.deps.Now(ctx)), rowsByID(entries)
	var booked []map[string]any
	for _, c := range planReturnClawbacks(entries, back.id, back.asked.value, decimals) {
		source, asked := byID[c.SourceEntryID], back.asked
		asked.paid, asked.amount = entryFields(source).Settled(), -c.Amount
		policy := evaluateCommissionClawbackPolicy(ctx, asked)
		if c.Amount = money.Round(c.Amount*policy.share()/100, decimals); c.Amount == 0 {
			if err := s.keepCommission(ctx, source, back.label, policy); err != nil {
				return nil, err
			}
			continue
		}
		payload := clawbackPayload(c, scope, today, commissionstypes.EntryTypeReturnClawback, back.id, back.label)
		policy.sign(payload)
		created, err := s.deps.CRUD.Create(ctx, entityCommissionEntry, payload)
		if err != nil {
			return nil, err
		}
		if err := publishEntryCreated(ctx, created, payload); err != nil {
			return nil, err
		}
		if created == nil {
			created = payload
		}
		booked = append(booked, created)
	}
	return booked, nil
}

func rowsByID(rows []map[string]any) map[string]map[string]any {
	out := make(map[string]map[string]any, len(rows))
	for _, row := range rows {
		out[strings.TrimSpace(conv.AsString(row["id"]))] = row
	}
	return out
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
		back, err := s.completedReturn(ctx, giftCards, saleID, ret, decimals)
		if err != nil {
			return err
		}
		booked, err := s.bookReturnClawbacks(ctx, scope, entries, back, decimals)
		if err != nil {
			return err
		}
		entries = append(entries, booked...)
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

func clawbackPayload(c commissionClawback, scope tenant.Scope, day, entryType, returnID, reason string) map[string]any {
	payload := map[string]any{
		"employee_id":       c.EmployeeID,
		"commission_amount": c.Amount,
		"status":            "pending",
		"entry_type":        entryType,
		"sale_id":           c.SaleID,
		"source_entry_id":   c.SourceEntryID,
		"adjustment_reason": reason,
		"earned_date":       day,
		"tenant_id":         scope.TenantID,
		"company_id":        scope.CompanyID,
	}
	if returnID != "" {
		payload["return_id"] = returnID
	}
	return payload
}
