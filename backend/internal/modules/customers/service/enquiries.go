package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Enquiries takes an enquiry further: to a customer, to a quotation, and to
// won or lost.
type Enquiries struct {
	deps       pluginkit.ServiceDeps
	records    *entityaccess.Service
	store      *repository.PostgresRepository
	tx         dbpkg.TxManager
	authz      plugincaps.AuthorizationPort
	audit      audit.Writer
	quotations func(context.Context) (plugincaps.QuotationDraftPort, bool, error)
	users      func(context.Context) (plugincaps.UserLookupPort, bool, error)
}

// NewEnquiries returns the enquiries service.
func NewEnquiries(deps pluginkit.ServiceDeps, store *repository.PostgresRepository) *Enquiries {
	return &Enquiries{
		deps: deps, records: entityaccess.FromDeps(deps), store: store, tx: deps.TxMgr,
		authz: pluginkit.AuthorizationFromRegistry(deps.Registry), audit: deps.Audit,
		quotations: func(ctx context.Context) (plugincaps.QuotationDraftPort, bool, error) {
			return pluginkit.ResolveOptional(ctx, deps.Registry, pluginkit.QuotationDraftsCapability)
		},
		users: func(ctx context.Context) (plugincaps.UserLookupPort, bool, error) {
			return pluginkit.ResolveOptional(ctx, deps.Registry, pluginkit.UserLookupCapability)
		},
	}
}

// enquiryReopened is the outcome that opens a closed enquiry again.
const enquiryReopened = "open"

// RegisterEnquiryFunctions registers what an enquiry's page does.
func RegisterEnquiryFunctions(registry *functions.Registry, e *Enquiries) {
	functions.RegisterTyped(registry, "findEnquiryCustomers", e.Likely,
		functions.WithPermission(enquiryResource, plugincaps.ActionEdit), functions.WithReadOnly())
	functions.RegisterTyped(registry, "convertEnquiry", e.Convert, functions.WithPermission(enquiryResource, plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{Entity: enquiryEntity, Verb: "convert", IDKey: "enquiry_id"}))
	functions.RegisterTyped(registry, "settleEnquiry", e.Settle, functions.WithPermission(enquiryResource, plugincaps.ActionEdit),
		functions.WithLifecycle(functions.Lifecycle{
			Entity: enquiryEntity, IDKey: "enquiry_id", ReasonKey: "reason",
			ActionKey: "outcome", Actions: []string{enquiryWon, enquiryLost, enquiryReopened},
		}))
	functions.RegisterTyped(registry, "listFollowUps", e.FollowUps,
		functions.WithPermission(enquiryResource, plugincaps.ActionView), functions.WithReadOnly())
	functions.RegisterTyped(registry, "finishFollowUp", e.Finish,
		functions.WithPermission(enquiryResource, plugincaps.ActionEdit))
}

type enquiryRequest struct {
	EnquiryID string `json:"enquiry_id"`
}

type likelyCustomersResponse struct {
	Customers []map[string]any `json:"customers"`
}

// Likely finds the customers who may be the one who asked. A detail the
// caller's role hides is not compared, since a match would give it away.
func (e *Enquiries) Likely(ctx context.Context, req enquiryRequest) (likelyCustomersResponse, error) {
	out := likelyCustomersResponse{Customers: []map[string]any{}}
	enquiry, err := e.records.Open(ctx, enquiryEntity, strings.TrimSpace(req.EnquiryID))
	if err != nil {
		return out, err
	}
	enquiry = e.records.Readable(ctx, enquiryEntity, enquiry)
	shown := e.authz.StripReadRestrictedFields(ctx, customerEntity, map[string]any{"email": "", "phone": "", "mobile": "", "whatsapp": ""})
	email, phone := "", ""
	if _, ok := shown["email"]; ok {
		email = conv.AsString(enquiry["email"])
	}
	if _, ok := shown["email"]; len(shown) == 4 || (!ok && len(shown) == 3) {
		phone = conv.AsString(enquiry["phone"])
	}
	ids, err := e.store.LikelyCustomers(ctx, email, phone)
	if err != nil {
		return out, err
	}
	for _, id := range ids {
		row, err := e.records.Open(ctx, customerEntity, id)
		if apperr.IsNotFound(err) || apperr.IsForbidden(err) {
			continue
		}
		if err != nil {
			return out, err
		}
		out.Customers = append(out.Customers, card(e.records.Readable(ctx, customerEntity, row)))
	}
	return out, nil
}

type convertEnquiryRequest struct {
	EnquiryID string `json:"enquiry_id"`
	// CustomerID is a customer who is there already; empty adds a new one.
	CustomerID string `json:"customer_id"`
	// Quotation also starts a quotation for them.
	Quotation bool `json:"quotation"`
}

type convertEnquiryResponse struct {
	CustomerID      string `json:"customer_id"`
	CustomerAdded   bool   `json:"customer_added"`
	QuotationID     string `json:"quotation_id,omitempty"`
	QuotationNumber string `json:"quotation_number,omitempty"`
	Status          string `json:"status"`
}

// hold locks the enquiry for the caller to change.
func (e *Enquiries) hold(ctx context.Context, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, apperr.Validation("enquiry_id is required")
	}
	rows, _, err := e.deps.CRUD.ListForUpdate(ctx, enquiryEntity, map[string]any{"id": id}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0]["deleted_at"] != nil || !e.records.InScope(ctx, enquiryEntity, rows[0]) {
		return nil, apperr.NotFound("enquiry", id)
	}
	if !e.records.InScopeFor(ctx, enquiryEntity, rows[0], plugincaps.ActionEdit) {
		return nil, apperr.Forbidden("record outside data scope")
	}
	return rows[0], nil
}

// Convert makes the one who asked a customer, and starts their quotation when
// asked to. What was made before is kept: asking twice makes nothing twice.
func (e *Enquiries) Convert(ctx context.Context, req convertEnquiryRequest) (convertEnquiryResponse, error) {
	var out convertEnquiryResponse
	err := dbpkg.WithReadCommittedTx(ctx, e.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		enquiry, err := e.hold(ctx, req.EnquiryID)
		if err != nil {
			return err
		}
		out = convertEnquiryResponse{
			CustomerID: conv.AsString(enquiry["customer_id"]), QuotationID: conv.AsString(enquiry["quotation_id"]),
			QuotationNumber: conv.AsString(enquiry["quotation_number"]), Status: conv.AsString(enquiry["status"]),
		}
		if out.Status == enquiryLost {
			return apperr.Conflict("this enquiry is lost; open it again first")
		}
		changes := map[string]any{}
		wanted := strings.TrimSpace(req.CustomerID)
		before := out
		switch {
		case out.CustomerID != "" && wanted != "" && wanted != out.CustomerID:
			return apperr.Conflict("this enquiry already belongs to another customer")
		case out.CustomerID != "":
		case wanted != "":
			if err := e.checkOpenCustomer(ctx, wanted); err != nil {
				return err
			}
			out.CustomerID = wanted
		default:
			if out.CustomerID, err = e.addCustomer(ctx, enquiry); err != nil {
				return err
			}
			out.CustomerAdded = true
		}
		changes["customer_id"] = out.CustomerID
		if out.Status == enquiryNew {
			out.Status = enquiryContacted
		}
		if req.Quotation && out.QuotationID == "" {
			quotation, err := e.startQuotation(ctx, enquiry, out.CustomerID)
			if err != nil {
				return err
			}
			out.QuotationID, out.QuotationNumber = quotation.ID, quotation.Number
			changes["quotation_id"], changes["quotation_number"] = quotation.ID, quotation.Number
			if out.Status == enquiryContacted {
				out.Status = enquiryQuoted
			}
		}
		if out == before {
			return nil
		}
		changes["status"] = out.Status
		return e.write(ctx, enquiry, changes, "converted", map[string]any{
			"customer_id": out.CustomerID, "customer_added": out.CustomerAdded, "quotation_id": out.QuotationID,
		})
	})
	if err != nil {
		return convertEnquiryResponse{}, err
	}
	return out, nil
}

func (e *Enquiries) checkOpenCustomer(ctx context.Context, id string) error {
	row, err := e.records.Open(ctx, customerEntity, id)
	if err != nil {
		return err
	}
	if archived, _ := row["archived"].(bool); archived {
		return apperr.Conflict("that customer is archived; restore them or choose another")
	}
	return nil
}

// addCustomer files whoever asked as a customer, a business with the person
// who asked among its people.
func (e *Enquiries) addCustomer(ctx context.Context, enquiry map[string]any) (string, error) {
	if err := entityaccess.CheckPermission(ctx, e.authz, customerEntity, plugincaps.ActionCreate); err != nil {
		return "", err
	}
	person, business := conv.AsString(enquiry["person_name"]), conv.AsString(enquiry["organisation"])
	data := map[string]any{
		"full_name": person, "customer_type": "individual", "status": "active",
		"email": enquiry["email"], "phone": enquiry["phone"],
	}
	if business != "" {
		data["full_name"], data["customer_type"] = business, "business"
	}
	if data["full_name"] == "" {
		return "", apperr.Validation("write down who asked before adding them as a customer").WithDetails(map[string]any{"field": "person_name"})
	}
	row, err := e.records.Create(ctx, customerEntity, data)
	if err != nil {
		return "", err
	}
	id := conv.AsString(row["id"])
	if err := crud.PublishCreated(ctx, customerEntity, id, row); err != nil {
		return "", err
	}
	if business != "" && person != "" {
		if _, err := e.store.SaveContact(ctx, &repository.Contact{
			CustomerID: id, Name: person, Email: conv.AsString(enquiry["email"]), Phone: conv.AsString(enquiry["phone"]),
		}); err != nil {
			return "", err
		}
	}
	return id, nil
}

func (e *Enquiries) startQuotation(ctx context.Context, enquiry map[string]any, customerID string) (plugincaps.QuotationRef, error) {
	port, on, err := e.quotations(ctx)
	if err != nil {
		return plugincaps.QuotationRef{}, err
	}
	if !on {
		return plugincaps.QuotationRef{}, apperr.Validation("quotations are not available in this workspace")
	}
	return port.DraftQuotation(ctx, plugincaps.QuotationDraft{CustomerID: customerID, Notes: conv.AsString(enquiry["title"])})
}

type settleEnquiryRequest struct {
	EnquiryID string `json:"enquiry_id"`
	// Outcome is won, lost or open.
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
}

type settleEnquiryResponse struct {
	Status string `json:"status"`
}

// Settle closes an enquiry as won or lost, or opens a closed one again.
func (e *Enquiries) Settle(ctx context.Context, req settleEnquiryRequest) (settleEnquiryResponse, error) {
	outcome, reason := strings.ToLower(strings.TrimSpace(req.Outcome)), strings.TrimSpace(req.Reason)
	switch {
	case outcome != enquiryWon && outcome != enquiryLost && outcome != enquiryReopened:
		return settleEnquiryResponse{}, apperr.Validation("outcome must be won, lost or open").WithDetails(map[string]any{"field": "outcome"})
	case outcome == enquiryLost && reason == "":
		return settleEnquiryResponse{}, apperr.Validation("say why it was lost").WithDetails(map[string]any{"field": "reason"})
	case len([]rune(reason)) > 1000:
		return settleEnquiryResponse{}, apperr.Validation("the reason has at most 1000 characters").WithDetails(map[string]any{"field": "reason"})
	}
	status := outcome
	err := dbpkg.WithReadCommittedTx(ctx, e.tx, func(ctx context.Context, _ dbpkg.Tx) error {
		enquiry, err := e.hold(ctx, req.EnquiryID)
		if err != nil {
			return err
		}
		stored := conv.AsString(enquiry["status"])
		closed := stored == enquiryWon || stored == enquiryLost
		changes := map[string]any{"lost_reason": "", "closed_at": nil}
		switch {
		case outcome == enquiryReopened && !closed, outcome == stored:
			status = stored
			return nil
		case outcome == enquiryReopened:
			if status = enquiryContacted; conv.AsString(enquiry["quotation_id"]) != "" {
				status = enquiryQuoted
			}
		case closed:
			return apperr.Conflict("this enquiry is " + stored + " already; open it again first")
		default:
			changes["closed_at"] = e.deps.Now(ctx).UTC()
			if outcome == enquiryLost {
				changes["lost_reason"] = reason
			}
		}
		changes["status"] = status
		return e.write(ctx, enquiry, changes, map[string]string{enquiryWon: "won", enquiryLost: "lost", enquiryReopened: "reopened"}[outcome],
			map[string]any{"from": stored, "reason": changes["lost_reason"]})
	})
	return settleEnquiryResponse{Status: status}, err
}

// write stores what an action changed, past the entity's own rules.
func (e *Enquiries) write(ctx context.Context, before, changes map[string]any, action string, details map[string]any) error {
	id := conv.AsString(before["id"])
	stored, err := e.deps.CRUD.Update(ctx, enquiryEntity, id, changes)
	if err != nil {
		return err
	}
	if err := crud.PublishUpdated(ctx, enquiryEntity, id, before, merged(changes, stored)); err != nil {
		return err
	}
	e.audit.Write(ctx, enquiryEntity, id, action, details)
	return nil
}

func dayText(t time.Time) string { return t.Format(time.DateOnly) }
