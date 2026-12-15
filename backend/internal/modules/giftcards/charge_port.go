package giftcards

import (
	"context"

	giftcardtypes "github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type giftCardPort struct {
	svc giftcardtypes.Service
}

// NewGiftCardPort adapts the giftcards service to plugincaps.GiftCardPort.
func NewGiftCardPort(svc giftcardtypes.Service) plugincaps.GiftCardPort {
	return &giftCardPort{svc: svc}
}

func (p *giftCardPort) scopedCtx(ctx context.Context, tenantID, companyID string) (context.Context, string, error) {
	resolved, err := tenant.ResolveScope(ctx, tenantID, companyID)
	if err != nil {
		return nil, "", err
	}
	if resolved.TenantID == "" || resolved.CompanyID == "" {
		return nil, "", apperr.Forbidden("gift card operations require tenant and company scope")
	}
	return tenant.WithScope(ctx, resolved.Scope), resolved.TenantID, nil
}

func (p *giftCardPort) ChargeByID(ctx context.Context, tenantID, companyID, cardID, redemptionToken string, amount float64, referenceType, referenceID string) error {
	scoped, resolvedTenantID, err := p.scopedCtx(ctx, tenantID, companyID)
	if err != nil {
		return err
	}
	return p.svc.ChargeCardByID(scoped, resolvedTenantID, cardID, redemptionToken, amount, referenceType, referenceID)
}

func (p *giftCardPort) RefundCharges(ctx context.Context, tenantID, companyID, referenceType, referenceID string) (float64, error) {
	scoped, resolvedTenantID, err := p.scopedCtx(ctx, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	return p.svc.RefundCharges(scoped, resolvedTenantID, referenceType, referenceID)
}

func (p *giftCardPort) IssueCard(ctx context.Context, req plugincaps.GiftCardIssueRequest) (*plugincaps.GiftCardIssueResult, error) {
	scoped, resolvedTenantID, err := p.scopedCtx(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}
	res, err := p.svc.IssueForReference(scoped, resolvedTenantID, giftcardtypes.IssueRequest{
		Amount:        req.Amount,
		Currency:      req.Currency,
		CardNumber:    req.CardNumber,
		CustomerID:    req.CustomerID,
		ReferenceType: req.ReferenceType,
		ReferenceID:   req.ReferenceID,
		IssuedBy:      req.IssuedBy,
	})
	if err != nil {
		return nil, err
	}
	card := res.Card
	return &plugincaps.GiftCardIssueResult{
		CardID:      card.ID,
		CardNumber:  card.Code,
		PIN:         res.PIN,
		Balance:     card.CurrentBalance,
		Currency:    card.Currency,
		ExpiresAt:   card.ExpiresAt,
		Reloaded:    res.Reloaded,
		Idempotent:  res.Idempotent,
		PINWithheld: res.PINWithheld,
	}, nil
}

func (p *giftCardPort) VoidIssue(ctx context.Context, tenantID, companyID, referenceType, referenceID string) (float64, error) {
	scoped, resolvedTenantID, err := p.scopedCtx(ctx, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	return p.svc.VoidIssue(scoped, resolvedTenantID, referenceType, referenceID)
}

var _ plugincaps.GiftCardPort = (*giftCardPort)(nil)
