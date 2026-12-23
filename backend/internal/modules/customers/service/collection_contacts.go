package service

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var collectionOutcomes = map[string]string{
	plugincaps.CollectionPromised: "Promised to pay",
	plugincaps.CollectionDisputed: "Says the invoice is wrong",
	plugincaps.CollectionNoAnswer: "No answer",
	plugincaps.CollectionOther:    "Spoke about a late payment",
}

// LogCollectionContact implements plugincaps.CollectionContactsPort: the
// contact is a line of the customer's own log, so their page shows it too.
func (s *DefaultService) LogCollectionContact(ctx context.Context, contact plugincaps.CollectionContact) error {
	label, ok := collectionOutcomes[contact.Outcome]
	if !ok {
		return apperr.Validation("choose what came of it: promised, disputed, no_answer or other")
	}
	if _, err := s.GetTyped(ctx, contact.CustomerID); err != nil {
		return err
	}
	var promised any
	if contact.Outcome == plugincaps.CollectionPromised {
		day, err := time.Parse(time.DateOnly, contact.PromisedDate)
		if err != nil {
			return apperr.Validation("enter the day the customer promised to pay")
		}
		promised, label = day, label+" by "+day.Format("2 Jan 2006")
	}
	userID := tenant.FromContext(ctx).UserID
	_, err := s.interactions.Create(withInteractionDomainWrite(ctx), map[string]any{
		"entity_type":        "customer",
		"entity_id":          contact.CustomerID,
		"channel":            contact.Channel,
		"direction":          "outbound",
		"subject":            "Late payment",
		"body":               contact.Note,
		"outcome":            label,
		"collection_outcome": contact.Outcome,
		"promised_date":      promised,
		"performed_by":       userID,
		"performed_by_name":  s.userDisplayName(ctx, userID),
		"metadata":           map[string]any{},
	})
	if err != nil && !customersDomainOnly(err) {
		return logging.LogInfraErrorAndReturn(ctx, "customers.log_collection_contact.create_failed", "customers.service.LogCollectionContact", "create", err)
	}
	return err
}

// CollectionContacts implements plugincaps.CollectionContactsPort.
func (s *DefaultService) CollectionContacts(ctx context.Context, tenantID, companyID string, customerIDs []string, perCustomer int) ([]plugincaps.CollectionContact, error) {
	rows, err := s.custRepo.CollectionContacts(ctx, tenantID, companyID, customerIDs, perCustomer)
	if err != nil {
		return nil, err
	}
	out := make([]plugincaps.CollectionContact, len(rows))
	for i, row := range rows {
		out[i] = collectionContact(row)
	}
	return out, nil
}

func collectionContact(row types.CustomerInteraction) plugincaps.CollectionContact {
	contact := plugincaps.CollectionContact{
		CustomerID: row.EntityID, Channel: row.Channel, Note: row.Body, By: row.PerformedByName, At: row.CreatedAt,
	}
	if row.CollectionOutcome != nil {
		contact.Outcome = *row.CollectionOutcome
	}
	if row.PromisedDate != nil {
		contact.PromisedDate = *row.PromisedDate
	}
	return contact
}
