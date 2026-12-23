package loyalty

import (
	"context"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	loyaltysvc "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const customerEntity = "customer"

// RecordHooks extends the customer record: points a customer still holds can
// keep the record from being archived, and a new customer can start with some.
// Both follow the company's active loyalty program and are off until it says so.
func (m *Module) RecordHooks() []extensions.Hook {
	return []extensions.Hook{
		{Declaration: extensions.Declaration{Entity: customerEntity, Point: extensions.Before}, Run: m.beforeCustomerWrite},
		{Declaration: extensions.Declaration{Entity: customerEntity, Point: extensions.After}, Run: m.afterCustomerWrite},
	}
}

func (m *Module) beforeCustomerWrite(ctx context.Context, w extensions.Write) error {
	if w.Operation != extensions.Archive && w.Operation != extensions.Delete {
		return nil
	}
	scope := tenant.FromContext(ctx)
	rules, err := m.domain.CustomerRules(ctx, scope.TenantID, scope.CompanyID)
	if err != nil || !rules.BlockArchiveWithPoints {
		return err
	}
	account, err := m.svc.GetBalance(ctx, scope.TenantID, w.ID)
	if apperr.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if account.TotalPoints <= 0 {
		return nil
	}
	points := strconv.FormatFloat(account.TotalPoints, 'f', -1, 64)
	return apperr.Conflict("This customer still has " + points +
		" loyalty points. Let them use the points or take them back first.")
}

// afterCustomerWrite gives the welcome points at once, so the till shows them
// on the customer it just added. onCustomerCreated gives them when this failed.
func (m *Module) afterCustomerWrite(ctx context.Context, w extensions.Write) error {
	if w.Operation != extensions.Create {
		return nil
	}
	return m.giveWelcomePoints(ctx, w.ID)
}

func (m *Module) onCustomerCreated(ctx context.Context, event events.Event) error {
	companyID := eventCompanyID(event)
	if event.TenantID == "" || companyID == "" || event.EntityID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: event.TenantID, CompanyID: companyID})
	return retryable(m.giveWelcomePoints(ctx, strings.TrimSpace(event.EntityID)))
}

// giveWelcomePoints is safe to repeat: the customer is the award's reference.
func (m *Module) giveWelcomePoints(ctx context.Context, customerID string) error {
	scope := tenant.FromContext(ctx)
	rules, err := m.domain.CustomerRules(ctx, scope.TenantID, scope.CompanyID)
	if err != nil || rules.WelcomePoints <= 0 {
		return err
	}
	return m.svc.AwardPoints(ctx, scope.TenantID, customerID, rules.WelcomePoints, loyaltysvc.WelcomeReference, customerID)
}
