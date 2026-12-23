package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// consentFields are the consents a customer record shows, by kind.
var consentFields = map[string]string{
	"marketing":       "consent_marketing",
	"data_processing": "consent_data_processing",
}

// consentSources are the ways a customer can say yes or no. "email" is one
// more: the link in a campaign mail records it.
var consentSources = []string{"in_person", "paper", "phone", "message", "website"}

// consentNotStated is the source of an answer that came with a saved record.
const consentNotStated = "not_stated"

type consentStore interface {
	Consents(ctx context.Context, customerID string) ([]repository.Consent, error)
	LastConsent(ctx context.Context, customerID, kind string) (granted, found bool, err error)
	AddConsent(ctx context.Context, customerID, kind string, granted bool, source string) error
}

type customerConsentRequest struct {
	CustomerID string `json:"customer_id"`
	Kind       string `json:"kind"`
	Granted    bool   `json:"granted"`
	Source     string `json:"source"`
}

type customerConsentsRequest struct {
	CustomerID string `json:"customer_id"`
}

type customerConsentsResponse struct {
	Consents []repository.Consent `json:"consents"`
}

// RegisterConsentFunctions registers recording what a customer agreed to and
// reading it back.
func RegisterConsentFunctions(registry *functions.Registry, svc Service, store consentStore, tx dbpkg.TxManager) {
	// The history is as visible as the customer: a role that cannot open them
	// gets the same refusal here.
	visible := func(ctx context.Context, id string) error {
		if id == "" {
			return apperr.Validation("customer_id is required")
		}
		_, err := svc.GetCustomerVisible(ctx, types.GetCustomerRequest{ID: id})
		return err
	}
	list := func(ctx context.Context, id string) (customerConsentsResponse, error) {
		consents, err := store.Consents(ctx, id)
		if consents == nil {
			consents = []repository.Consent{}
		}
		return customerConsentsResponse{Consents: consents}, err
	}

	functions.RegisterTyped(registry, "listCustomerConsents",
		func(ctx context.Context, req customerConsentsRequest) (customerConsentsResponse, error) {
			id := strings.TrimSpace(req.CustomerID)
			if err := visible(ctx, id); err != nil {
				return customerConsentsResponse{}, err
			}
			return list(ctx, id)
		}, functions.WithPermission("customer", plugincaps.ActionView), functions.WithReadOnly())

	functions.RegisterTyped(registry, "recordCustomerConsent",
		func(ctx context.Context, req customerConsentRequest) (customerConsentsResponse, error) {
			id := strings.TrimSpace(req.CustomerID)
			field, known := consentFields[req.Kind]
			if !known {
				return customerConsentsResponse{}, apperr.Validation("kind is marketing or data_processing")
			}
			if !slices.Contains(consentSources, req.Source) {
				return customerConsentsResponse{}, apperr.Validation("say how the customer answered: in_person, paper, phone, message or website")
			}
			if err := visible(ctx, id); err != nil {
				return customerConsentsResponse{}, err
			}
			err := tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
				// The history comes first, so the save's own hook finds this
				// answer recorded and adds no second one.
				if err := store.AddConsent(ctx, id, req.Kind, req.Granted, req.Source); err != nil {
					return err
				}
				_, err := svc.Update(ctx, id, map[string]any{field: req.Granted})
				return err
			})
			if err != nil {
				return customerConsentsResponse{}, err
			}
			return list(ctx, id)
		}, functions.WithPermission("customer", plugincaps.ActionEdit))
}

// recordSavedConsents keeps the history when a customer is saved with a consent
// in it: a new answer is recorded, the same one again is not. It runs in the
// save's transaction.
func recordSavedConsents(ctx context.Context, store consentStore, id string, data map[string]any) error {
	for kind, field := range consentFields {
		raw, saved := data[field]
		if !saved || raw == nil {
			continue
		}
		granted := conv.ToBool(raw)
		last, found, err := store.LastConsent(ctx, id, kind)
		if err != nil {
			return err
		}
		if last == granted && (found || !granted) {
			continue
		}
		if err := store.AddConsent(ctx, id, kind, granted, consentNotStated); err != nil {
			return err
		}
	}
	return nil
}
