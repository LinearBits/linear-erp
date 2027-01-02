package loyaltyhttp

import (
	"context"
	"math"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	loyaltytypes "github.com/LinearBits/linear-erp/internal/modules/loyalty/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxLoyaltyBodyBytes = 1 << 20 // 1 MiB

type redeemRequest struct {
	CustomerID    string  `json:"customer_id"`
	Points        float64 `json:"points"`
	ReferenceType string  `json:"reference_type"`
	ReferenceID   string  `json:"reference_id"`
}

type awardRequest struct {
	CustomerID    string  `json:"customer_id"`
	Points        float64 `json:"points"`
	ReferenceType string  `json:"reference_type"`
	ReferenceID   string  `json:"reference_id"`
}

// rejectReservedReference keeps manual postings off the sale and return
// references: the sale flow and the return/void reversals find a sale's points
// by them, so a hand-made "sale" row would pre-empt the real earn or be
// reversed as if the sale had moved it.
func rejectReservedReference(referenceType string) error {
	switch strings.ToLower(strings.TrimSpace(referenceType)) {
	case "sale", "return", "loyalty_reward", "welcome":
		return apperr.BadRequest("reference_type " + referenceType + " is reserved for automatic loyalty postings")
	}
	return nil
}

func validatePointsMutation(customerID, referenceType, referenceID string, points float64) (string, string, string, error) {
	customerID = strings.TrimSpace(customerID)
	referenceType = strings.TrimSpace(referenceType)
	referenceID = strings.TrimSpace(referenceID)
	if customerID == "" || math.IsNaN(points) || math.IsInf(points, 0) || points <= 0 {
		return "", "", "", apperr.BadRequest("invalid customer_id or points")
	}
	if referenceType == "" {
		return "", "", "", apperr.BadRequest("reference_type is required")
	}
	if referenceID == "" {
		return "", "", "", apperr.BadRequest("reference_id is required")
	}
	if err := rejectReservedReference(referenceType); err != nil {
		return "", "", "", err
	}
	return customerID, referenceType, referenceID, nil
}

// Routes mounts loyalty HTTP handlers.
type Routes struct {
	svc   loyaltytypes.Service
	authz plugincaps.AuthorizationPort
}

// NewRoutes returns the loyalty routes gated by authz.
func NewRoutes(svc loyaltytypes.Service, authz plugincaps.AuthorizationPort) *Routes {
	return &Routes{svc: svc, authz: authz}
}

func (h *Routes) Mount(r interface {
	Get(string, http.HandlerFunc)
	Post(string, http.HandlerFunc)
}) {
	r.Get("/points/{customerId}", platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "loyalty", Action: plugincaps.ActionView,
		LogModule: "loyalty", LogAction: "get_balance",
		Auth: h.authz,
	}, func(ctx context.Context, r *http.Request) (any, error) {
		customerID := strings.TrimSpace(chi.URLParam(r, "customerId"))
		if customerID == "" {
			return nil, apperr.BadRequest("customerId is required")
		}
		scope := tenant.FromContext(ctx)
		return h.svc.GetBalance(ctx, scope.TenantID, customerID)
	}))
	r.Post("/redeem", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "loyalty", Action: plugincaps.ActionEdit,
		LogModule: "loyalty", LogAction: "redeem_points",
		Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxLoyaltyBodyBytes,
	}, func(ctx context.Context, req redeemRequest) (any, error) {
		customerID, refType, refID, err := validatePointsMutation(req.CustomerID, req.ReferenceType, req.ReferenceID, req.Points)
		if err != nil {
			return nil, err
		}
		scope := tenant.FromContext(ctx)
		if err := h.svc.RedeemPoints(ctx, scope.TenantID, customerID, req.Points, refType, refID); err != nil {
			return nil, err
		}
		return map[string]string{"status": "success"}, nil
	}))
	r.Post("/award", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "loyalty", Action: plugincaps.ActionEdit,
		LogModule: "loyalty", LogAction: "award_points",
		Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxLoyaltyBodyBytes,
	}, func(ctx context.Context, req awardRequest) (any, error) {
		customerID, refType, refID, err := validatePointsMutation(req.CustomerID, req.ReferenceType, req.ReferenceID, req.Points)
		if err != nil {
			return nil, err
		}
		scope := tenant.FromContext(ctx)
		if err := h.svc.AwardPoints(ctx, scope.TenantID, customerID, req.Points, refType, refID); err != nil {
			return nil, err
		}
		return map[string]string{"status": "success"}, nil
	}))
	r.Post("/take-back", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "loyalty", Action: plugincaps.ActionEdit,
		LogModule: "loyalty", LogAction: "take_back_points",
		Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxLoyaltyBodyBytes,
	}, func(ctx context.Context, req awardRequest) (any, error) {
		customerID, refType, refID, err := validatePointsMutation(req.CustomerID, req.ReferenceType, req.ReferenceID, req.Points)
		if err != nil {
			return nil, err
		}
		scope := tenant.FromContext(ctx)
		if err := h.svc.TakeBackPoints(ctx, scope.TenantID, customerID, req.Points, refType, refID); err != nil {
			return nil, err
		}
		return map[string]string{"status": "success"}, nil
	}))
}
