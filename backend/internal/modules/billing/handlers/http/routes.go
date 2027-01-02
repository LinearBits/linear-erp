package billinghttp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/billing/service"
	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Routes serves billing over HTTP: tenant billing reads, checkout and portal
// sessions, and the Stripe webhook.
type Routes struct {
	svc                 service.Service
	auth                plugincaps.AuthorizationPort
	stripeWebhookSecret string
}

// NewRoutes creates the billing HTTP handlers.
func NewRoutes(svc service.Service, stripeWebhookSecret string, auth plugincaps.AuthorizationPort) *Routes {
	return &Routes{svc: svc, auth: auth, stripeWebhookSecret: stripeWebhookSecret}
}

func requireTenantID(ctx context.Context) (string, error) {
	tenantID := strings.TrimSpace(tenant.FromContext(ctx).TenantID)
	if tenantID == "" {
		return "", apperr.Validation("tenant context is required")
	}
	return tenantID, nil
}

func (h *Routes) view(logAction string, load func(ctx context.Context, tenantID string) (any, error)) http.HandlerFunc {
	return platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "billing", Action: plugincaps.ActionView,
		LogModule: "billing", LogAction: logAction, Auth: h.auth,
	}, func(ctx context.Context, _ *http.Request) (any, error) {
		tenantID, err := requireTenantID(ctx)
		if err != nil {
			return nil, err
		}
		return load(ctx, tenantID)
	})
}

// HandleGetCustomer handles GET /billing/customer (null when none).
func (h *Routes) HandleGetCustomer(w http.ResponseWriter, r *http.Request) {
	h.view("get_customer", func(ctx context.Context, tenantID string) (any, error) {
		cust, err := h.svc.GetCustomer(ctx, tenantID)
		if err != nil || cust == nil {
			return nil, err
		}
		return cust, nil
	})(w, r)
}

// HandleGetSubscription handles GET /billing/subscription (null when none).
func (h *Routes) HandleGetSubscription(w http.ResponseWriter, r *http.Request) {
	h.view("get_subscription", func(ctx context.Context, tenantID string) (any, error) {
		sub, err := h.svc.GetActiveSubscription(ctx, tenantID)
		if err != nil || sub == nil {
			return nil, err
		}
		return sub, nil
	})(w, r)
}

// HandleListPaymentMethods handles GET /billing/payment-methods.
func (h *Routes) HandleListPaymentMethods(w http.ResponseWriter, r *http.Request) {
	h.view("list_payment_methods", func(ctx context.Context, tenantID string) (any, error) {
		return h.svc.ListPaymentMethods(ctx, tenantID)
	})(w, r)
}

// HandleListPlans handles GET /billing/plans: the plans a tenant can buy.
func (h *Routes) HandleListPlans(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "billing", Action: plugincaps.ActionView,
		LogModule: "billing", LogAction: "list_plans", Auth: h.auth,
	}, func(ctx context.Context, _ *http.Request) (any, error) {
		return h.svc.ListPlans(ctx)
	})(w, r)
}

// HandleListInvoices handles GET /billing/invoices?page=&size=.
func (h *Routes) HandleListInvoices(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "billing", "list_invoices")
	if err := h.auth.CheckPermission(r.Context(), "billing", plugincaps.ActionView); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	pageReq := platformhttp.PageRequest{
		Page: parseIntParam(r.URL.Query().Get("page"), 1, 1, 10000),
		Size: parseIntParam(r.URL.Query().Get("size"), platformhttp.DefaultPageSize, 1, platformhttp.MaxPageSize),
	}
	limit, offset := pageReq.Normalize()
	tenantID, err := requireTenantID(r.Context())
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	invoices, err := h.svc.ListInvoices(r.Context(), tenantID, int(limit), int(offset))
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	total, err := h.svc.CountInvoices(r.Context(), tenantID)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSONWithMeta(w, http.StatusOK, invoices, map[string]any{
		"page":  pageReq.NormalizedPage(),
		"size":  pageReq.NormalizedSize(),
		"total": total,
	})
}

type sessionResponse struct {
	URL string `json:"url"`
}

// HandleCheckout handles POST /billing/checkout: starts a subscription.
func (h *Routes) HandleCheckout(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "billing", Action: plugincaps.ActionEdit,
		LogModule: "billing", LogAction: "checkout", Auth: h.auth, StrictDecode: true,
	}, func(ctx context.Context, body types.CheckoutRequest) (any, error) {
		if err := requireWorkspaceOwner(ctx); err != nil {
			return nil, err
		}
		tenantID, err := requireTenantID(ctx)
		if err != nil {
			return nil, err
		}
		if err := requireSameOriginURL(body.SuccessURL, r); err != nil {
			return nil, apperr.Validation("success_url " + err.Error())
		}
		if err := requireSameOriginURL(body.CancelURL, r); err != nil {
			return nil, apperr.Validation("cancel_url " + err.Error())
		}
		sessionURL, err := h.svc.StartCheckout(ctx, tenantID, body)
		if err != nil {
			return nil, err
		}
		return sessionResponse{URL: sessionURL}, nil
	})(w, r)
}

type portalRequest struct {
	ReturnURL string `json:"return_url"`
}

// HandlePortal handles POST /billing/portal: opens the Stripe customer portal,
// where the subscription, cards and invoices are managed.
func (h *Routes) HandlePortal(w http.ResponseWriter, r *http.Request) {
	platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "billing", Action: plugincaps.ActionEdit,
		LogModule: "billing", LogAction: "portal", Auth: h.auth, StrictDecode: true,
	}, func(ctx context.Context, body portalRequest) (any, error) {
		if err := requireWorkspaceOwner(ctx); err != nil {
			return nil, err
		}
		tenantID, err := requireTenantID(ctx)
		if err != nil {
			return nil, err
		}
		if err := requireSameOriginURL(body.ReturnURL, r); err != nil {
			return nil, apperr.Validation("return_url " + err.Error())
		}
		sessionURL, err := h.svc.OpenPortal(ctx, tenantID, body.ReturnURL)
		if err != nil {
			return nil, err
		}
		return sessionResponse{URL: sessionURL}, nil
	})(w, r)
}

// requireWorkspaceOwner refuses a subscription change by anyone but the
// workspace owner. The subscription and the card pay for every company of the
// workspace, so the admin of one company (who holds billing:edit through the
// company_admin wildcard) must not start, cancel or change it in the portal.
func requireWorkspaceOwner(ctx context.Context) error {
	if !tenant.IsTenantAdminRole(tenant.FromContext(ctx).Role) {
		return apperr.Forbidden("only the workspace owner can change the subscription")
	}
	return nil
}

// requireSameOriginURL accepts only an absolute http(s) URL on the site the
// request came from, so Stripe never redirects a user off the workspace. That
// site is the request's Origin: the app is served from another host than the
// API, and the origin check has already admitted it. A client that sends no
// Origin gets the API's own host.
func requireSameOriginURL(raw string, r *http.Request) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return errors.New("must be an absolute URL on this site")
	}
	if origin, err := url.Parse(strings.TrimSpace(r.Header.Get("Origin"))); err == nil && origin.Host != "" && (origin.Scheme == "https" || origin.Scheme == "http") {
		if !strings.EqualFold(u.Host, origin.Host) || !strings.EqualFold(u.Scheme, origin.Scheme) {
			return errors.New("must be on this site")
		}
		return nil
	}
	if !strings.EqualFold(u.Host, r.Host) {
		return errors.New("must be on this site")
	}
	if platformhttp.RequestScheme(r) == "https" && !strings.EqualFold(u.Scheme, "https") {
		return errors.New("must use https on this site")
	}
	return nil
}

// parseIntParam parses a query parameter as int, clamped to [lo, hi].
func parseIntParam(raw string, def, lo, hi int) int {
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return min(max(v, lo), hi)
}
