package service

import (
	"context"
	"log/slog"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/loyaltyprogram"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type DefaultService struct {
	*crud.CompositeService
	repo    types.Repository
	ledgers *crud.BaseService[types.LoyaltyLedger]
	txMgr   db.TxManager
}

func logLoyaltyInfraError(ctx context.Context, event, operation, step string, err error, attrs ...slog.Attr) error {
	return logging.LogModuleInfraError(ctx, "loyalty", event, operation, step, err, attrs...)
}

func resolveLoyaltyScope(ctx context.Context, requestedTenantID string) (context.Context, tenant.ResolvedScope, error) {
	resolved, err := tenant.ResolveScope(ctx, requestedTenantID, "")
	if err != nil {
		return ctx, tenant.ResolvedScope{}, err
	}
	if strings.TrimSpace(resolved.TenantID) == "" || strings.TrimSpace(resolved.CompanyID) == "" {
		return ctx, tenant.ResolvedScope{}, apperr.Forbidden("loyalty operations require tenant and company scope")
	}
	return tenant.WithScope(ctx, resolved.Scope), resolved, nil
}

func loyaltyScopeError(ctx context.Context, event, operation string, err error) error {
	if apperr.IsClientStatus(err) {
		return err
	}
	return logLoyaltyInfraError(ctx, event, operation, "resolve_scope", err)
}

func (s *DefaultService) withTx(ctx context.Context, fn func(context.Context) error) error {
	return s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		return fn(txCtx)
	})
}

func validPointAmount(points float64) bool {
	return points > 0 && !math.IsNaN(points) && !math.IsInf(points, 0)
}

// roundPoints keeps four decimals, the ledger's precision.
func roundPoints(v float64) float64 {
	return math.Round(v*1e4) / 1e4
}

func normalizePointAmount(points float64) (float64, error) {
	if !validPointAmount(points) {
		return 0, apperr.Validation("points must be finite and greater than zero")
	}
	points = roundPoints(points)
	if points <= 0 || !validate.NumericFitsScale(points, 10, 4) {
		return 0, apperr.Validation("points must fit the supported four-decimal range")
	}
	return points, nil
}

func canonicalLoyaltyReference(referenceType, referenceID string) (string, string) {
	return strings.ToUpper(strings.TrimSpace(referenceType)), strings.TrimSpace(referenceID)
}

func sameRecordedPoints(recorded, requested float64) bool {
	return math.Abs(recorded-requested) <= 1e-9
}

func NewService(deps pluginkit.ServiceDeps, repo types.Repository) types.Service {

	cfg := crud.EntityConfigWithNormalizers("LoyaltyAccount", "loyalty", NormalizeLoyaltyAccountCreate, nil)
	var cs *crud.CompositeService
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := NormalizeLoyaltyAccountUpdateAgainstStored(ctx, data, func(ctx context.Context) (map[string]any, error) {
			return cs.Get(ctx, id)
		}); err != nil {
			return err
		}
		return publishTierChange(ctx, cs, id, data)
	}
	cs = crud.NewCompositeServiceFromDeps(cfg, deps)

	ledgersCfg := crud.EntityConfigWithNormalizers(
		"LoyaltyLedger",
		"loyalty",
		func(_ context.Context, _ map[string]any) error {
			return apperr.Validation("loyalty ledger entries must be created via AwardPoints or RedeemPoints")
		},
		RejectLoyaltyLedgerAmountChange,
	)
	ledgersSvc := crud.NewBaseService[types.LoyaltyLedger](crud.NewCompositeServiceFromDeps(ledgersCfg, deps))

	return &DefaultService{
		CompositeService: cs,
		repo:             repo,
		ledgers:          ledgersSvc,
		txMgr:            deps.TxMgr,
	}
}

func (s *DefaultService) Ledgers() crud.Service {
	return s.ledgers
}

func (s *DefaultService) GetBalance(ctx context.Context, tenantID, customerID string) (*types.LoyaltyAccount, error) {
	if err := tenant.FromContext(ctx).RequireCustomer(customerID); err != nil {
		return nil, err
	}
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetBalance")
	defer span.End()
	ctx, resolved, err := resolveLoyaltyScope(ctx, tenantID)
	if err != nil {
		return nil, loyaltyScopeError(ctx, "loyalty.balance_scope_resolution_failed", "get_balance", err)
	}
	tenantID = resolved.TenantID
	acc, err := s.repo.GetAccount(ctx, tenantID, resolved.CompanyID, customerID)
	if err != nil {
		return nil, logLoyaltyInfraError(
			ctx, "loyalty.balance_lookup_failed", "get_balance", "lookup_account", err,
			slog.String("customer_id_hash", logging.EventID(customerID)),
		)
	}
	if acc == nil {
		// Return a typed not-found rather than fabricating an account: a
		// synthetic account with an empty ID/TenantID hides missing accounts and
		// would let callers write against an empty AccountID.
		return nil, apperr.NotFound("LoyaltyAccount", customerID)
	}
	balance := *acc
	if strings.EqualFold(strings.TrimSpace(acc.Status), "active") {
		balance.RedemptionRate, err = loyaltyprogram.RedemptionRate(ctx, s.Repo(), tenantID, resolved.CompanyID)
		if err != nil {
			return nil, logLoyaltyInfraError(ctx, "loyalty.balance_redemption_rate_failed", "get_balance", "lookup_program", err)
		}
	}
	return &balance, nil
}

// publishTierChange publishes loyalty.tier_changed, in the save's
// transaction, when an account save moves its tier.
func publishTierChange(ctx context.Context, cs *crud.CompositeService, id string, data map[string]any) error {
	_, hasTier := data["tier"]
	_, hasTierID := data["tier_id"]
	if !hasTier && !hasTierID {
		return nil
	}
	stored, err := cs.Get(ctx, id)
	if err != nil || stored == nil {
		return err
	}
	tierMoved := hasTier && !strings.EqualFold(strings.TrimSpace(conv.AsString(stored["tier"])), strings.TrimSpace(conv.AsString(data["tier"])))
	tierIDMoved := hasTierID && strings.TrimSpace(conv.AsString(stored["tier_id"])) != strings.TrimSpace(conv.AsString(data["tier_id"]))
	if !tierMoved && !tierIDMoved {
		return nil
	}
	payload := map[string]any{
		"loyalty_account_id": id,
		"customer_id":        stored["customer_id"],
		"previous_tier":      stored["tier"],
		"tier":               stored["tier"],
		"previous_tier_id":   stored["tier_id"],
		"tier_id":            stored["tier_id"],
		"total_points":       stored["total_points"],
	}
	if hasTier {
		payload["tier"] = data["tier"]
	}
	if hasTierID {
		payload["tier_id"] = data["tier_id"]
	}
	scope := tenant.FromContext(ctx)
	companyID := scope.CompanyID
	if companyID == "" {
		companyID = conv.AsString(stored["company_id"])
	}
	return cs.PublishEventTx(ctx, events.LoyaltyTierChanged, scope.TenantID, companyID, id, payload)
}
