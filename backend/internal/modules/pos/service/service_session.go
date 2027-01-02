package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) GetPosUsers(ctx context.Context, req types.GetPosUsersRequest) (*types.PosUsersResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetPosUsers")
	defer span.End()
	resolved, err := s.ResolveScope(ctx, map[string]any{"tenant_id": req.TenantID, "company_id": req.CompanyID})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(resolved.CompanyID) == "" {
		return nil, tenant.MissingCompanyScopeError("employee")
	}
	ctx = tenant.WithScope(ctx, resolved.Scope)
	if !s.isPosAllowed(ctx) {
		return nil, s.Forbidden("insufficient permissions for POS access")
	}
	filters := map[string]any{
		"tenant_id":  resolved.TenantID,
		"company_id": resolved.CompanyID,
	}

	res := pagination.Resolve(req.Page, req.Size)

	// Till staff are picked out of every employee and then paged: paging
	// the employees first hid any cashier past the first page of a larger
	// company from the login picker.
	filters = pagination.SkipTotal(filters)
	rawEmployees, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, listErr := s.hrLookup.ListEmployees(ctx, filters, limit, offset)
		return page, listErr
	})
	if err != nil {
		return nil, s.LogInfraError(ctx, "users.list", err)
	}

	rawEmployees = slices.DeleteFunc(rawEmployees, func(row map[string]any) bool {
		return identity.EmploymentOver(ctx, s.deps.CRUD, row, s.deps.Now(ctx))
	})
	employees, err := conv.ToStructResult[[]types.Employee](rawEmployees)
	if err != nil {
		return nil, err
	}

	eligible := filterPosLoginEmployees(employees, func(userID string) bool {
		return s.authz.Authorize(ctx, plugincaps.AuthorizeRequest{
			UserID:    userID,
			TenantID:  resolved.TenantID,
			CompanyID: resolved.CompanyID,
			Resource:  "pos",
			Action:    plugincaps.ActionEdit,
		}).Allowed
	})
	tillFacts, err := s.tillStaffFacts(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "users.list_pins", err)
	}
	// Every till user reads this list to know who works the till and who can
	// approve there. Pay is read only with employee compensation rights, and
	// contact details, the badge and HR notes only with the employee list.
	readsEmployees := s.authz.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "employee", plugincaps.ActionView) == nil
	for i := range eligible {
		facts := tillFacts[eligible[i].ID]
		eligible[i].HasPIN = facts.PINHash != ""
		eligible[i].BadgeID = facts.BadgeID
		eligible[i].LastPosLoginAt = facts.LastPOSLoginAt
		eligible[i].AllowedWarehouseIDs = nonNil(facts.AllowedWarehouseIDs)
		eligible[i].AllowedRegisterIDs = nonNil(facts.AllowedRegisterIDs)
		eligible[i].Salary, eligible[i].HourlyRate = 0, nil
		if !readsEmployees {
			e := &eligible[i]
			e.Email, e.Phone, e.Mobile, e.BadgeID, e.Barcode, e.Notes, e.Tags, e.LastPosLoginAt = "", "", "", "", "", "", nil, nil
		}
	}
	s.fillAccountPosRoles(ctx, resolved.CompanyID, eligible)
	s.fillPINLocks(ctx, resolved.TenantID, eligible)
	scopedEmpID := strings.TrimSpace(resolved.EmployeeID)
	for i := range eligible {
		eligible[i].IsYou = (eligible[i].UserID != "" && eligible[i].UserID == resolved.UserID) ||
			(scopedEmpID != "" && eligible[i].ID == scopedEmpID && (eligible[i].UserID == "" || eligible[i].UserID == resolved.UserID))
	}

	return &types.PosUsersResponse{
		Success: true,
		Items:   pagination.Slice(eligible, int(res.Offset), int(res.Size)),
		Total:   int64(len(eligible)),
		Page:    int(res.Page),
		Size:    int(res.Size),
	}, nil
}

func (s *DefaultService) GetSessions(ctx context.Context, req types.GetSessionsRequest) (*types.GetSessionsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetSessions")
	defer span.End()
	scopePayload := map[string]any{
		"tenant_id":  req.TenantID,
		"company_id": req.CompanyID,
	}
	if req.RegisterID != "" {
		scopePayload["register_id"] = req.RegisterID
	}
	var err error
	ctx, err = s.sessionScopeContext(ctx, scopePayload)
	if err != nil {
		return nil, err
	}
	if !s.isPosAllowed(ctx) {
		return nil, apperr.Forbidden("insufficient permissions for POS access")
	}

	filtersMap := map[string]any{}
	if req.Status != "" {
		filtersMap["status"] = req.Status
	}
	if req.RegisterID != "" {
		filtersMap["register_id"] = req.RegisterID
	}
	if req.CashierID != "" {
		filtersMap["cashier_id"] = req.CashierID
	}
	// A cashier lists the sessions they worked; managers and supervisors, every till's.
	if !s.canManageSessions(ctx) && !s.canApproveSessions(ctx) {
		cashierID, err := s.callerCashierID(ctx)
		if err != nil {
			return nil, err
		}
		filtersMap["cashier_id"] = cashierID
	}

	filtersMap = plugincaps.RoleRecordFilters(ctx, s.authz, "CashierSession", filtersMap)
	res := pagination.Resolve(req.Page, req.Size)

	items, total, err := s.sessions.ListTyped(ctx, pagination.IncludeTotal(filtersMap), res.Size, res.Offset)
	if err != nil {
		return nil, s.LogInfraError(ctx, "sessions.list", err)
	}

	resSessions := make([]types.SessionResponse, 0, len(items))
	openings := make(map[string]float64)
	openIDs := make([]string, 0, len(items))
	for _, sess := range items {
		m, err := conv.ToSingleMap(sess)
		if err != nil {
			return nil, s.LogInfraError(ctx, "sessions.map", err)
		}
		r := types.ToSessionResponse(m)
		if r == nil {
			continue
		}
		if sessionIsOpen(m) {
			openings[r.ID] = conv.ToFloat64(m["opening_balance"])
			openIDs = append(openIDs, r.ID)
		}
		resSessions = append(resSessions, *r)
	}
	if len(openIDs) > 0 {
		scope := tenant.FromContext(ctx)
		cash, err := s.posRepo.SumSessionsCashSales(ctx, scope.TenantID, scope.CompanyID, openIDs)
		if err != nil {
			return nil, s.LogInfraError(ctx, "sessions.expected_cash", err)
		}
		cashIn, cashOut, err := s.posRepo.SumSessionsCashMovements(ctx, scope.TenantID, scope.CompanyID, openIDs)
		if err != nil {
			return nil, s.LogInfraError(ctx, "sessions.expected_cash", err)
		}
		for i := range resSessions {
			opening, ok := openings[resSessions[i].ID]
			if !ok {
				continue
			}
			resSessions[i].DisplayBalance = expectedCashFromLedger(opening, cash[resSessions[i].ID], cashIn[resSessions[i].ID], cashOut[resSessions[i].ID])
		}
	}

	if len(openIDs) > 0 && !s.canApproveSessions(ctx) && !s.canManageSessions(ctx) {
		rules, err := s.posSettingsFor(ctx, "")
		if err != nil {
			return nil, s.LogInfraError(ctx, "sessions.blind_settings", err)
		}
		// Blind close: a cashier's open session lists without its running figures.
		for i := range resSessions {
			if _, open := openings[resSessions[i].ID]; open && rules.BlindClose {
				resSessions[i].DisplayBalance, resSessions[i].TotalCash, resSessions[i].TotalSales = 0, 0, 0
				resSessions[i].ExpectedBalance, resSessions[i].ClosingBalance = 0, 0
			}
		}
	}

	return &types.GetSessionsResponse{
		Sessions: resSessions,
		Total:    total,
		Page:     int(res.Page),
		Size:     int(res.Size),
	}, nil
}
