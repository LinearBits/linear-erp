package service

import (
	"context"
	"errors"
	"strings"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const privacyResource = "privacyrequest"

type privacyListRequest struct {
	Status string `json:"status"`
	Offset int    `json:"offset"`
}

type privacyIDRequest struct {
	ID string `json:"id"`
}

type privacyDecisionRequest struct {
	ID       string `json:"id"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type privacyDetailsResponse struct {
	personaldata.Details
	// CanApprove tells the page whether the caller may carry out this erasure,
	// and NeedsReason whether they must say why because nobody else can check it.
	CanApprove  bool `json:"can_approve"`
	NeedsReason bool `json:"needs_reason"`
}

type privacyCopyLinkResponse struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// RegisterPrivacyFunctions registers the requests of customers and employees
// for a copy of their data or for its erasure.
func RegisterPrivacyFunctions(registry *functions.Registry, privacy *personaldata.Service, authz plugincaps.AuthorizationPort) {
	may := func(action string) functions.RegistryOption {
		return functions.WithPermission(privacyResource, action)
	}
	company := functions.WithWholeCompany()

	functions.RegisterTyped(registry, "listPrivacyRequests",
		func(ctx context.Context, req privacyListRequest) (personaldata.Page, error) {
			return privacy.List(ctx, strings.TrimSpace(req.Status), req.Offset)
		}, may(plugincaps.ActionView), functions.WithReadOnly(), company)

	functions.RegisterTyped(registry, "getPrivacyRequest",
		func(ctx context.Context, req privacyIDRequest) (privacyDetailsResponse, error) {
			details, err := privacy.Get(ctx, strings.TrimSpace(req.ID))
			if err != nil {
				return privacyDetailsResponse{}, err
			}
			out := privacyDetailsResponse{Details: details}
			if details.Kind == personaldata.KindErase && details.Status == "open" {
				out.CanApprove, out.NeedsReason, err = mayErase(ctx, authz, details.Request)
			}
			return out, err
		}, may(plugincaps.ActionView), functions.WithReadOnly(), company)

	functions.RegisterTyped(registry, "createPrivacyRequest", withTelemetry("createPrivacyRequest",
		func(ctx context.Context, req personaldata.NewRequest) (personaldata.Request, error) {
			return privacy.Create(ctx, req)
		}), may(plugincaps.ActionCreate), company)

	functions.RegisterTyped(registry, "decidePrivacyRequest", withTelemetry("decidePrivacyRequest",
		func(ctx context.Context, req privacyDecisionRequest) (personaldata.Request, error) {
			id, reason := strings.TrimSpace(req.ID), strings.TrimSpace(req.Reason)
			switch req.Decision {
			case "refuse":
				return privacy.Refuse(ctx, id, reason)
			case "erase":
			default:
				return personaldata.Request{}, apperr.Validation("decision is erase or refuse")
			}
			details, err := privacy.Get(ctx, id)
			if err != nil {
				return personaldata.Request{}, err
			}
			allowed, needsReason, err := mayErase(ctx, authz, details.Request)
			if err != nil {
				return personaldata.Request{}, err
			}
			if !allowed {
				return personaldata.Request{}, apperr.Forbidden("someone other than the person who recorded this request must approve the erasure")
			}
			if needsReason && len([]rune(reason)) < 3 {
				return personaldata.Request{}, apperr.Validation("you are the only one who can approve this: give a reason (at least 3 characters)").
					WithDetails(map[string]any{"reason": "self_approval_reason_required"})
			}
			return privacy.Erase(ctx, id, reason)
		}), may(plugincaps.ActionApprove), company)

	functions.RegisterTyped(registry, "getPrivacyCopyLink", withTelemetry("getPrivacyCopyLink",
		func(ctx context.Context, req privacyIDRequest) (privacyCopyLinkResponse, error) {
			link, until, err := privacy.CopyLink(ctx, strings.TrimSpace(req.ID),
				func(ctx context.Context, entity string, columns []string) bool {
					row := make(map[string]any, len(columns))
					for _, column := range columns {
						row[column] = 0
					}
					return len(authz.StripReadRestrictedFields(ctx, entity, row)) == len(columns)
				})
			return privacyCopyLinkResponse{URL: link, ExpiresAt: until}, err
		}), may(plugincaps.ActionExport), company)

	functions.RegisterTyped(registry, "getPrivacySettings",
		func(ctx context.Context, _ struct{}) (personaldata.Settings, error) {
			return privacy.Settings(ctx)
		}, may(plugincaps.ActionView), functions.WithReadOnly(), company)

	functions.RegisterTyped(registry, "savePrivacySettings", withTelemetry("savePrivacySettings",
		func(ctx context.Context, req personaldata.Settings) (personaldata.Settings, error) {
			return privacy.SaveSettings(ctx, req)
		}), may(plugincaps.ActionConfigure), company)
}

// mayErase decides who carries out an erasure: anyone who may approve except the
// one who recorded the request, unless that is the owner of a business where
// nobody else can approve. Then they say why.
func mayErase(ctx context.Context, authz plugincaps.AuthorizationPort, request personaldata.Request) (allowed, needsReason bool, err error) {
	if err := authz.CheckPermission(ctx, privacyResource, plugincaps.ActionApprove); err != nil {
		return false, false, nil //nolint:nilerr // Not allowed is an answer here, not a failure.
	}
	scope := tenant.FromContext(ctx)
	if scope.UserID == "" {
		return false, false, nil
	}
	if request.RequestedByID != scope.UserID {
		return true, false, nil
	}
	if !tenant.IsTenantAdminRole(scope.Role) {
		return false, false, nil
	}
	others, err := plugincaps.CountCompanyApprovers(ctx, authz, plugincaps.AuthorizeRequest{
		UserID: scope.UserID, TenantID: scope.TenantID, CompanyID: scope.CompanyID,
		Resource: privacyResource, Action: plugincaps.ActionApprove,
	}, 1)
	if errors.Is(err, plugincaps.ErrApproverCountUnavailable) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return others == 0, others == 0, nil
}
