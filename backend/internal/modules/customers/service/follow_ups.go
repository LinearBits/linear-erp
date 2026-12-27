package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	interactionEntity  = "CustomerInteraction"
	followUpEnquiry    = "enquiry"
	followUpContact    = "contact"
	defaultFollowUps   = 200
	maxFollowUpsPage   = 500
	maxFollowUpDays    = 31
)

type followUpsRequest struct {
	// Mine keeps the caller's own.
	Mine bool `json:"mine"`
	// Days also shows what is due in the days after today.
	Days int `json:"days"`
	// Limit and Offset paginate beyond the default page size of 200.
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

type followUp struct {
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	CustomerID string `json:"customer_id,omitempty"`
	Name       string `json:"name"`
	Phone      string `json:"phone,omitempty"`
	Email      string `json:"email,omitempty"`
	About      string `json:"about"`
	Todo       string `json:"todo,omitempty"`
	DueOn      string `json:"due_on"`
	OwnerID    string `json:"owner_id,omitempty"`
	OwnerName  string `json:"owner_name,omitempty"`
}

type followUpsResponse struct {
	Today     string     `json:"today"`
	FollowUps []followUp `json:"follow_ups"`
	Total     int64      `json:"total"`
}

// FollowUps lists what was promised for today or before: the next steps of
// open enquiries, and the follow-ups logged with calls and visits. The second
// kind needs the customers' permission.
func (e *Enquiries) FollowUps(ctx context.Context, req followUpsRequest) (followUpsResponse, error) {
	if req.Days < 0 || req.Days > maxFollowUpDays {
		return followUpsResponse{}, apperr.Validation("days must be between 0 and 31").WithDetails(map[string]any{"field": "days"})
	}
	if req.Offset < 0 {
		return followUpsResponse{}, apperr.Validation("offset must be zero or positive").WithDetails(map[string]any{"field": "offset"})
	}
	limit := req.Limit
	if limit <= 0 {
		limit = defaultFollowUps
	}
	if limit > maxFollowUpsPage {
		limit = maxFollowUpsPage
	}
	scope := tenant.FromContext(ctx)
	today := companyday.Today(ctx, e.deps.CRUD, scope.CompanyID, e.deps.Now(ctx))
	filter := repository.FollowUpFilter{
		Until: today.AddDate(0, 0, req.Days), Timezone: companyday.Location(ctx, e.deps.CRUD, scope.CompanyID).String(),
		Enquiries: true, Contacts: e.authz.CheckPermission(ctx, "customer", plugincaps.ActionView) == nil,
		Limit: limit, Offset: req.Offset,
	}
	if req.Mine {
		filter.OwnerID = scope.UserID
	}
	if plugincaps.SeesPartOfCompany(ctx, e.authz, enquiryResource) || plugincaps.SeesPartOfCompany(ctx, e.authz, "customer") {
		filter.OwnerID = scope.UserID
	}
	found, total, err := e.store.FollowUps(ctx, filter)
	if err != nil {
		return followUpsResponse{}, err
	}
	out := followUpsResponse{Today: dayText(today), FollowUps: make([]followUp, 0, len(found)), Total: total}
	names := e.namer(ctx)
	for _, f := range found {
		out.FollowUps = append(out.FollowUps, e.shown(ctx, f, names))
	}
	return out, nil
}

// shown is a follow-up without what the caller's role hides on its records.
func (e *Enquiries) shown(ctx context.Context, f repository.FollowUp, name func(string) string) followUp {
	out := followUp{Kind: f.Kind, ID: f.ID, CustomerID: f.CustomerID, DueOn: dayText(f.DueOn), OwnerID: f.OwnerID, OwnerName: f.OwnerName}
	person := map[string]any{"full_name": f.Name, "phone": f.Phone, "email": f.Email}
	note := map[string]any{"subject": f.About, "outcome": f.Todo}
	entity, noteEntity := customerEntity, interactionEntity
	if f.Kind == followUpEnquiry {
		entity, noteEntity = enquiryEntity, enquiryEntity
		person = map[string]any{"person_name": f.Name, "phone": f.Phone, "email": f.Email}
		note = map[string]any{"title": f.About, "next_step": f.Todo}
		if out.OwnerName == "" && f.OwnerID != "" {
			out.OwnerName = name(f.OwnerID)
		}
	}
	person, note = e.authz.StripReadRestrictedFields(ctx, entity, person), e.authz.StripReadRestrictedFields(ctx, noteEntity, note)
	out.Name = strings.TrimSpace(conv.AsString(conv.FirstNonNil(person["full_name"], person["person_name"])))
	out.Phone, out.Email = conv.AsString(person["phone"]), conv.AsString(person["email"])
	out.About = conv.AsString(conv.FirstNonNil(note["subject"], note["title"]))
	out.Todo = conv.AsString(conv.FirstNonNil(note["outcome"], note["next_step"]))
	return out
}

// namer gives the names of the people who answer, each looked up once.
func (e *Enquiries) namer(ctx context.Context) func(string) string {
	known := map[string]string{}
	users, on, err := e.users(ctx)
	return func(id string) string {
		if err != nil || !on {
			return ""
		}
		name, seen := known[id]
		if !seen {
			if user, err := users.FindByID(ctx, id); err == nil {
				name = conv.AsString(user["full_name"])
			}
			known[id] = name
		}
		return name
	}
}

type finishFollowUpRequest struct {
	// Kind is enquiry or contact.
	Kind string `json:"kind"`
	ID   string `json:"id"`
	// NextStep and NextStepOn are what follows, for an enquiry. Empty: nothing
	// is planned.
	NextStep   string `json:"next_step"`
	NextStepOn string `json:"next_step_on"`
}

type finishFollowUpResponse struct {
	Done bool `json:"done"`
}

// Finish takes a follow-up off the list. An enquiry gets its next step.
func (e *Enquiries) Finish(ctx context.Context, req finishFollowUpRequest) (finishFollowUpResponse, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return finishFollowUpResponse{}, apperr.Validation("id is required")
	}
	switch req.Kind {
	case followUpEnquiry:
		_, err := e.records.Update(ctx, enquiryEntity, id, map[string]any{"next_step": req.NextStep, "next_step_on": req.NextStepOn})
		return finishFollowUpResponse{Done: err == nil}, err
	case followUpContact:
		return finishFollowUpResponse{Done: true}, e.finishContact(ctx, id)
	}
	return finishFollowUpResponse{}, apperr.Validation("kind must be enquiry or contact").WithDetails(map[string]any{"field": "kind"})
}

func (e *Enquiries) finishContact(ctx context.Context, id string) error {
	if err := e.authz.CheckPermission(ctx, "customer", plugincaps.ActionEdit); err != nil {
		return err
	}
	return e.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		row, err := e.deps.CRUD.Get(ctx, interactionEntity, id)
		if err != nil && !apperr.IsNotFound(err) {
			return err
		}
		if row == nil || conv.AsString(row["entity_type"]) != "customer" {
			return apperr.NotFound("follow-up", id)
		}
		customerID := conv.AsString(row["entity_id"])
		customer, err := e.records.Open(ctx, customerEntity, customerID)
		if err != nil {
			return err
		}
		if !e.records.InScopeFor(ctx, customerEntity, customer, plugincaps.ActionEdit) {
			return apperr.Forbidden("your role lets you see this customer but not change it")
		}
		changed, err := e.store.MarkFollowedUp(ctx, row)
		if err != nil || !changed {
			return err
		}
		e.audit.Write(ctx, interactionEntity, id, "followed_up", map[string]any{"customer_id": customerID})
		return nil
	})
}
