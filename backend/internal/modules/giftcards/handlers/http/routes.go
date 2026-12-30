package giftcardshttp

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	giftcardstypes "github.com/LinearBits/linear-erp/internal/modules/giftcards/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const maxGiftCardBodyBytes = 1 << 20 // 1 MiB

// fundingFields say how value added outside a sale is funded: a payment
// (payment_method cash|card|bank, optional payment_reference; cash must name
// the open POS session whose drawer takes it) or a manager's goodwill grant
// (funding "goodwill" with a reason).
type fundingFields struct {
	Funding          string `json:"funding,omitempty"`
	PaymentMethod    string `json:"payment_method,omitempty"`
	PaymentReference string `json:"payment_reference,omitempty"`
	Reason           string `json:"reason,omitempty"`
	SessionID        string `json:"session_id,omitempty"`
}

func (f fundingFields) toFunding() giftcardstypes.Funding {
	return giftcardstypes.Funding{
		Mode: f.Funding, PaymentMethod: f.PaymentMethod, PaymentReference: f.PaymentReference, Reason: f.Reason,
		SessionID: f.SessionID,
	}
}

// issueRequest issues a funded card in the company base currency; the
// idempotency key makes a retry return the card it already issued.
type issueRequest struct {
	CustomerID     string  `json:"customer_id"`
	Amount         float64 `json:"amount"`
	IdempotencyKey string  `json:"idempotency_key"`
	fundingFields
}

// issueResponse is the issued card; the plaintext PIN is returned once.
type issueResponse struct {
	*giftcardstypes.GiftCard
	PIN            string `json:"pin,omitempty"`
	PINWithheld    bool   `json:"pin_withheld,omitempty"`
	Idempotent     bool   `json:"idempotent,omitempty"`
	PaymentID      string `json:"payment_id,omitempty"`
	JournalEntryID string `json:"journal_entry_id,omitempty"`
}

type loadRequest struct {
	Amount        float64 `json:"amount"`
	ReferenceType string  `json:"reference_type"`
	ReferenceID   string  `json:"reference_id"`
	fundingFields
}

type loadResponse struct {
	Status         string  `json:"status"`
	Balance        float64 `json:"balance"`
	Idempotent     bool    `json:"idempotent,omitempty"`
	PaymentID      string  `json:"payment_id,omitempty"`
	JournalEntryID string  `json:"journal_entry_id,omitempty"`
}

type resetPINRequest struct {
	// ApprovalToken is a manager's approval (action reset_gift_card_pin,
	// resource = card id); not needed when the caller is a manager.
	ApprovalToken string `json:"approval_token,omitempty"`
}

type replaceRequest struct {
	Reason string `json:"reason,omitempty"`
}

type replaceResponse struct {
	ID                 string  `json:"id"`
	Code               string  `json:"card_number"`
	PIN                string  `json:"pin"`
	Balance            float64 `json:"balance"`
	ReplacedID         string  `json:"replaced_id"`
	ReplacedCardNumber string  `json:"replaced_card_number"`
}

// reservedTopUpReferences are the ledger references the system writes; a
// manual top-up under one would be undone or matched by that flow (a sale
// void reverses every funding row whose reference is the sale).
var reservedTopUpReferences = map[string]bool{
	"sale": true, "return": true, "manual_issue": true, "card_replacement": true,
}

type resetPINResponse struct {
	ID         string `json:"id"`
	Code       string `json:"card_number"`
	PIN        string `json:"pin"`
	ApprovedBy string `json:"approved_by,omitempty"`
}

type verifyRequest struct {
	Code string `json:"code"`
	PIN  string `json:"pin"`
}

// verifyResponse is what a till needs to apply a card; the PIN never leaves
// the server. RedemptionToken (single use, short-lived, bound to the card and
// the caller) goes with the card on the sale's gift_card_redemptions.
type verifyResponse struct {
	ID              string  `json:"id"`
	Code            string  `json:"card_number"`
	Balance         float64 `json:"balance"`
	Currency        string  `json:"currency"`
	Status          string  `json:"status"`
	ExpiresAt       any     `json:"expiry_date,omitempty"`
	RedemptionToken string  `json:"redemption_token"`
}

// Routes mounts gift card HTTP handlers.
type Routes struct {
	svc   giftcardstypes.Service
	authz plugincaps.AuthorizationPort
}

// NewRoutes returns the gift card routes gated by authz.
func NewRoutes(svc giftcardstypes.Service, authz plugincaps.AuthorizationPort) *Routes {
	return &Routes{svc: svc, authz: authz}
}

func (h *Routes) Mount(r interface {
	Get(string, http.HandlerFunc)
	Post(string, http.HandlerFunc)
}) {
	r.Post("/issue", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "giftcard", Action: plugincaps.ActionCreate,
		LogModule: "giftcard", LogAction: "issue",
		Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxGiftCardBodyBytes,
	}, func(ctx context.Context, req issueRequest) (any, error) {
		if req.Amount <= 0 {
			return nil, apperr.BadRequest("amount must be positive")
		}
		scope := tenant.FromContext(ctx)
		res, err := h.svc.IssueCard(ctx, scope.TenantID, giftcardstypes.ManualIssueRequest{
			CustomerID: req.CustomerID, Amount: req.Amount,
			IdempotencyKey: req.IdempotencyKey, Funding: req.toFunding(),
		})
		if err != nil {
			return nil, err
		}
		return issueResponse{
			GiftCard: res.Card, PIN: res.PIN, PINWithheld: res.PINWithheld, Idempotent: res.Idempotent,
			PaymentID: res.PaymentID, JournalEntryID: res.JournalEntryID,
		}, nil
	}))
	r.Get("/balance/{code}", platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "giftcard", Action: plugincaps.ActionView,
		LogModule: "giftcard", LogAction: "get_balance",
		Auth: h.authz,
	}, func(ctx context.Context, r *http.Request) (any, error) {
		code := chi.URLParam(r, "code")
		if code == "" {
			return nil, apperr.BadRequest("code is required")
		}
		scope := tenant.FromContext(ctx)
		return h.svc.GetBalance(ctx, scope.TenantID, code)
	}))
	// What the company still owes on its cards: active, unexpired cards with
	// value left (OutstandingSummary), and the value left on expired ones.
	r.Get("/outstanding", platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "giftcard", Action: plugincaps.ActionView,
		LogModule: "giftcard", LogAction: "outstanding",
		Auth: h.authz,
	}, func(ctx context.Context, _ *http.Request) (any, error) {
		return h.svc.OutstandingSummary(ctx, tenant.FromContext(ctx).TenantID)
	}))
	// Breakage: the value left on cards whose expiry has passed is recognised
	// as income, card by card (managers only; the service checks).
	r.Post("/breakage", platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
		Resource: "giftcard", Action: plugincaps.ActionEdit,
		LogModule: "giftcard", LogAction: "recognize_breakage",
		Auth: h.authz,
	}, func(ctx context.Context, _ *http.Request) (any, error) {
		return h.svc.RecognizeBreakage(ctx, tenant.FromContext(ctx).TenantID)
	}))
	r.Post("/breakage/reviewed", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "giftcard", Action: plugincaps.ActionEdit, LogModule: "giftcard", LogAction: "recognize_reviewed_breakage",
		Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxGiftCardBodyBytes,
	}, func(ctx context.Context, review giftcardstypes.BreakageReview) (any, error) {
		return h.svc.RecognizeReviewedBreakage(ctx, tenant.FromContext(ctx).TenantID, review)
	}))
	r.Post("/verify", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "giftcard", Action: plugincaps.ActionView,
		LogModule: "giftcard", LogAction: "verify",
		Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxGiftCardBodyBytes,
	}, func(ctx context.Context, req verifyRequest) (any, error) {
		if req.Code == "" {
			return nil, apperr.BadRequest("code is required")
		}
		scope := tenant.FromContext(ctx)
		res, err := h.svc.VerifyCard(ctx, scope.TenantID, req.Code, req.PIN)
		if err != nil {
			return nil, err
		}
		card := res.Card
		resp := verifyResponse{
			ID: card.ID, Code: card.Code, Balance: card.CurrentBalance, Currency: card.Currency,
			Status: strings.ToLower(card.Status), RedemptionToken: res.RedemptionToken,
		}
		if card.ExpiresAt != nil {
			resp.ExpiresAt = card.ExpiresAt
		}
		return resp, nil
	}))
	r.Post("/load/{code}", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "giftcard", Action: plugincaps.ActionEdit,
		LogModule: "giftcard", LogAction: "load",
		Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxGiftCardBodyBytes,
	}, func(ctx context.Context, req loadRequest) (any, error) {
		code := chi.URLParamFromCtx(ctx, "code")
		if code == "" {
			return nil, apperr.BadRequest("code is required")
		}
		if req.Amount <= 0 {
			return nil, apperr.BadRequest("amount must be positive")
		}
		if req.ReferenceType == "" {
			return nil, apperr.BadRequest("reference_type is required")
		}
		if req.ReferenceID == "" {
			return nil, apperr.BadRequest("reference_id is required")
		}
		if reservedTopUpReferences[strings.ToLower(strings.TrimSpace(req.ReferenceType))] {
			return nil, apperr.BadRequest("reference_type " + req.ReferenceType + " is reserved for automatic gift card postings; use MANUAL_TOPUP")
		}
		scope := tenant.FromContext(ctx)
		res, err := h.svc.LoadCard(ctx, scope.TenantID, giftcardstypes.LoadRequest{
			Code: code, Amount: req.Amount, ReferenceType: req.ReferenceType, ReferenceID: req.ReferenceID,
			Funding: req.toFunding(),
		})
		if err != nil {
			return nil, err
		}
		return loadResponse{
			Status: "success", Balance: res.Card.CurrentBalance, Idempotent: res.Idempotent,
			PaymentID: res.PaymentID, JournalEntryID: res.JournalEntryID,
		}, nil
	}))
	r.Post("/replace/{id}", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "giftcard", Action: plugincaps.ActionEdit,
		LogModule: "giftcard", LogAction: "replace",
		Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxGiftCardBodyBytes,
	}, func(ctx context.Context, req replaceRequest) (any, error) {
		id := chi.URLParamFromCtx(ctx, "id")
		if id == "" {
			return nil, apperr.BadRequest("gift card id is required")
		}
		scope := tenant.FromContext(ctx)
		res, err := h.svc.ReplaceCard(ctx, scope.TenantID, giftcardstypes.ReplaceCardRequest{CardID: id, Reason: req.Reason})
		if err != nil {
			return nil, err
		}
		return replaceResponse{
			ID: res.Card.ID, Code: res.Card.Code, PIN: res.PIN, Balance: res.Card.CurrentBalance,
			ReplacedID: res.Replaced.ID, ReplacedCardNumber: res.Replaced.Code,
		}, nil
	}))
	r.Post("/reset-pin/{id}", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "giftcard", Action: plugincaps.ActionEdit,
		LogModule: "giftcard", LogAction: "reset_pin",
		Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxGiftCardBodyBytes,
	}, func(ctx context.Context, req resetPINRequest) (any, error) {
		id := chi.URLParamFromCtx(ctx, "id")
		if id == "" {
			return nil, apperr.BadRequest("gift card id is required")
		}
		scope := tenant.FromContext(ctx)
		res, err := h.svc.ResetPIN(ctx, scope.TenantID, giftcardstypes.ResetPINRequest{CardID: id, ApprovalToken: req.ApprovalToken})
		if err != nil {
			return nil, err
		}
		return resetPINResponse{ID: res.Card.ID, Code: res.Card.Code, PIN: res.PIN, ApprovedBy: res.ApprovedBy}, nil
	}))
}
