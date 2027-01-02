package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type DefaultService struct {
	*crud.CompositeService
	repo    types.Repository
	ledgers *crud.BaseService[types.GiftCardLedger]
	txMgr   db.TxManager
	authz   plugincaps.AuthorizationPort
	finance plugincaps.FinancePostPort
	posOps  plugincaps.POSSessionOpsPort
	outbox  events.OutboxWriter
	now     func() time.Time
	// salesSettings reads the company's sales settings (gift card validity
	// and automatic breakage); nil reads them from system settings.
	salesSettings func(ctx context.Context, companyID string) (salessettings.Settings, error)
}

func logGiftCardInfraError(ctx context.Context, event, operation, step string, err error, attrs ...slog.Attr) error {
	return logging.LogModuleInfraError(ctx, "giftcards", event, operation, step, err, attrs...)
}

// withTx keeps no audit entry of a change that a rule of the company refuses.
func (s *DefaultService) withTx(ctx context.Context, fn func(context.Context) error) error {
	return s.txMgr.WithTx(audit.OnlyCommitted(ctx), func(txCtx context.Context, _ db.Tx) error {
		return fn(txCtx)
	})
}

func NewService(deps pluginkit.ServiceDeps, repo types.Repository) types.Service {

	svc := &DefaultService{
		repo:    repo,
		txMgr:   deps.TxMgr,
		authz:   pluginkit.AuthorizationFromRegistry(deps.Registry),
		finance: journalpost.DeferringPost(deps.Registry, deps.Outbox),
		posOps:  pluginkit.POSSessionOpsFromRegistry(deps.Registry),
		outbox:  deps.Outbox,
		now:     time.Now,
	}
	cardsCfg := crud.EntityConfigFor("GiftCard", "giftcards")
	cardsCfg.NormalizeCreate = svc.normalizeGiftCardCreate
	cardsCfg.NormalizeUpdate = svc.normalizeGiftCardUpdate
	cardsCfg.AfterCreate = svc.writeOpeningLedger
	cardsCfg.BeforeDelete = svc.refuseLiveGiftCardDelete
	cardsCfg.EventPayload = withoutCardNumber
	svc.CompositeService = crud.NewCompositeServiceFromDeps(cardsCfg, deps)

	ledgersCfg := crud.EntityConfigWithNormalizers(
		"GiftCardTransaction",
		"giftcards",
		func(_ context.Context, _ map[string]any) error {
			return apperr.Validation("gift card ledger entries must be created via IssueCard, ChargeCard, or LoadCard")
		},
		nil,
	)
	svc.ledgers = crud.NewBaseService[types.GiftCardLedger](crud.NewCompositeServiceFromDeps(ledgersCfg, deps))
	return svc
}

func (s *DefaultService) Ledgers() crud.Service {
	return s.ledgers
}

// generateCode produces a 16-char bearer credential using crypto/rand. The
// code is a secret that gates access to the card balance, so it must be drawn
// from a cryptographically secure source (not math/rand, which is predictable
// and would let an attacker enumerate codes).
func generateCode() (string, error) {
	const charset = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	max := big.NewInt(int64(len(charset)))
	var sb strings.Builder
	for i := 0; i < 16; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		sb.WriteByte(charset[n.Int64()])
	}
	return sb.String(), nil
}

// manualIssueReferenceType is the ledger reference of cards issued outside a
// sale (admin issue, generic create); the idempotency key is its reference id.
const manualIssueReferenceType = "MANUAL_ISSUE"

func resolveGiftCardTenant(ctx context.Context, requestedTenantID string) (string, error) {
	resolved, err := tenant.ResolveScope(ctx, requestedTenantID, "")
	if err != nil {
		return "", err
	}
	if resolved.TenantID == "" {
		return "", apperr.Forbidden("gift card operations require tenant scope")
	}
	return resolved.TenantID, nil
}

func (s *DefaultService) IssueCard(ctx context.Context, tenantID string, req types.ManualIssueRequest) (*types.IssueResult, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.IssueCard")
	defer span.End()
	if !validAmount(req.Amount) {
		return nil, apperr.Validation("amount must be greater than zero")
	}
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	tenantID, err := resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	companyID := strings.TrimSpace(scope.CompanyID)
	if companyID == "" {
		return nil, apperr.Validation("company_id is required")
	}
	plan, err := s.resolveFunding(ctx, req.Funding)
	if err != nil {
		return nil, err
	}
	currency, err := s.cardCurrency(ctx, tenantID, companyID, "")
	if err != nil {
		return nil, err
	}
	decimals := money.Decimals(currency)
	amount := money.Round(req.Amount, decimals)
	if amount <= 0 {
		return nil, apperr.Validation("amount must be greater than zero")
	}
	customerID := strings.TrimSpace(req.CustomerID)
	var result *types.IssueResult
	err = s.withTx(ctx, func(txCtx context.Context) error {
		result = nil
		if err := s.repo.LockKey(txCtx, referenceLockKey(tenantID, companyID, manualIssueReferenceType, key)); err != nil {
			return err
		}
		prior, err := s.repo.ListFundingForReference(txCtx, tenantID, manualIssueReferenceType, key, false)
		if err != nil {
			return err
		}
		if len(prior) > 0 {
			if len(prior) != 1 || prior[0].TransactionType != "ISSUE" {
				return apperr.Conflict("this idempotency key was already used for another gift card operation")
			}
			card, err := s.repo.GetByID(txCtx, tenantID, prior[0].GiftCardID)
			if err != nil {
				return err
			}
			if card == nil || card.CompanyID != companyID {
				return apperr.Conflict("the gift card issued for this request no longer exists")
			}
			if !sameAmount(prior[0].Amount, amount, decimals) {
				return apperr.Conflict("this idempotency key was already used for a different amount")
			}
			if !plan.matchesLedger(prior[0], "Issued", customerID) {
				return apperr.Conflict("this idempotency key was already used with different funding or customer")
			}
			result = &types.IssueResult{Card: card, Idempotent: true, PINWithheld: true}
			return nil
		}
		issuedAt := s.now().UTC()
		expiresAt, err := s.policyExpiry(txCtx, tenantID, companyID, issuedAt)
		if err != nil {
			return err
		}
		card, pin, err := s.issueNewCard(txCtx, tenantID, companyID, newCardSpec{
			amount: amount, currency: currency, customerID: customerID,
			issuedBy: scope.UserID, referenceType: manualIssueReferenceType, referenceID: key,
			notes: plan.ledgerNote("Issued"), fundingRequestHash: plan.requestHash(customerID),
			expiresAt: expiresAt,
		}, issuedAt)
		if err != nil {
			return err
		}
		paymentID, journalID, err := s.recordFunding(txCtx, tenantID, companyID, card, amount, plan, "issue", "giftcard-issue:"+card.ID)
		if err != nil {
			return err
		}
		result = &types.IssueResult{Card: card, PIN: pin, PaymentID: paymentID, JournalEntryID: journalID}
		return nil
	})
	if err != nil {
		var appErr *apperr.AppError
		if errors.As(err, &appErr) {
			return nil, err
		}
		if strings.Contains(err.Error(), "unique gift card code") {
			return nil, err
		}
		return nil, logGiftCardInfraError(ctx, "giftcards.issue_transaction_failed", "issue_card", "create_card_and_ledger", err)
	}
	if !result.Idempotent {
		s.auditFunding(ctx, "issue", result.Card, amount, plan, result.PaymentID)
	}
	return result, nil
}

func (s *DefaultService) GetBalance(ctx context.Context, tenantID, code string) (*types.GiftCard, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetBalance")
	defer span.End()
	tenantID, err := resolveGiftCardTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	if strings.TrimSpace(scope.CompanyID) == "" {
		return nil, apperr.Forbidden("gift card operations require company scope")
	}
	card, err := s.repo.GetByCode(ctx, tenantID, scope.CompanyID, code)
	if err != nil {
		return nil, logGiftCardInfraError(ctx, "giftcards.balance_lookup_failed", "get_balance", "lookup_code", err)
	}
	if card == nil {
		return nil, apperr.NotFound("GiftCard", code)
	}
	// Defense in depth: GetByCode is now company-scoped, but keep the
	// explicit check so a future caller that forgets to pass companyID still
	// fails closed instead of trusting whatever row came back.
	if err := assertGiftCardCompanyScope(ctx, card); err != nil {
		return nil, err
	}
	return card, nil
}

// assertGiftCardCompanyScope rejects cross-company redemption inside a tenant.
func assertGiftCardCompanyScope(ctx context.Context, card *types.GiftCard) error {
	if card == nil {
		return fmt.Errorf("gift card not found")
	}
	scope := tenant.FromContext(ctx)
	companyID := strings.TrimSpace(scope.CompanyID)
	cardCompany := strings.TrimSpace(card.CompanyID)
	if companyID == "" {
		return apperr.Forbidden("gift card operations require company scope")
	}
	if cardCompany == "" || cardCompany != companyID {
		return apperr.NotFound("GiftCard", card.ID)
	}
	return nil
}
