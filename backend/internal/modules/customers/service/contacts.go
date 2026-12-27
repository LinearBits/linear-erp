package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const (
	customerEntity = "Customer"
	maxContacts    = 50
	maxContactText = 200
	// maxInvoiceContacts keeps an invoice from becoming a mailing.
	maxInvoiceContacts = 5
)

type contactStore interface {
	LockCustomer(ctx context.Context, customerID string) error
	Contacts(ctx context.Context, customerID string) ([]repository.Contact, error)
	SaveContact(ctx context.Context, c *repository.Contact) (found bool, err error)
	RemoveContact(ctx context.Context, customerID, id string) (removed bool, err error)
}

// Contacts keeps the people to speak to at a customer.
type Contacts struct {
	crud    plugincaps.CRUDPort
	records *entityaccess.Service
	store   contactStore
	tx      dbpkg.TxManager
	authz   plugincaps.AuthorizationPort
	audit   audit.Writer
}

// NewContacts returns the contacts service.
func NewContacts(deps pluginkit.ServiceDeps, store contactStore) *Contacts {
	return &Contacts{
		crud: deps.CRUD, records: entityaccess.FromDeps(deps), store: store, tx: deps.TxMgr,
		authz: pluginkit.AuthorizationFromRegistry(deps.Registry), audit: deps.Audit,
	}
}

type customerContactsRequest struct {
	CustomerID string `json:"customer_id"`
}

type saveContactRequest struct {
	CustomerID string `json:"customer_id"`
	// ID names the contact to change; empty adds one.
	ID           string `json:"id"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	Email        string `json:"email"`
	Phone        string `json:"phone"`
	GetsInvoices bool   `json:"gets_invoices"`
}

type removeContactRequest struct {
	CustomerID string `json:"customer_id"`
	ID         string `json:"id"`
}

type customerContactsResponse struct {
	Contacts []repository.Contact `json:"contacts"`
}

// RegisterContactFunctions registers reading and keeping a customer's contacts.
func RegisterContactFunctions(registry *functions.Registry, c *Contacts) {
	functions.RegisterTyped(registry, "listCustomerContacts", c.List,
		functions.WithPermission("customer", plugincaps.ActionView), functions.WithReadOnly())
	aboutCustomer := functions.WithRecord(customerEntity, "customer_id")
	functions.RegisterTyped(registry, "saveCustomerContact", c.Save,
		functions.WithPermission("customer", plugincaps.ActionEdit), aboutCustomer)
	functions.RegisterTyped(registry, "removeCustomerContact", c.Remove,
		functions.WithPermission("customer", plugincaps.ActionEdit), aboutCustomer)
}

// List returns the people at a customer the caller may open.
func (c *Contacts) List(ctx context.Context, req customerContactsRequest) (customerContactsResponse, error) {
	id := strings.TrimSpace(req.CustomerID)
	if _, err := c.open(ctx, id); err != nil {
		return customerContactsResponse{}, err
	}
	return c.shown(ctx, id)
}

// Save adds a contact or changes one.
func (c *Contacts) Save(ctx context.Context, req saveContactRequest) (customerContactsResponse, error) {
	contact := repository.Contact{
		ID: strings.TrimSpace(req.ID), CustomerID: strings.TrimSpace(req.CustomerID), Name: mailqueue.SingleLine(req.Name),
		Role: mailqueue.SingleLine(req.Role), Email: strings.ToLower(strings.TrimSpace(req.Email)), Phone: mailqueue.SingleLine(req.Phone),
		GetsInvoices: req.GetsInvoices,
	}
	if err := checkContact(contact); err != nil {
		return customerContactsResponse{}, err
	}
	hidden, err := c.editable(ctx, contact.CustomerID)
	if err != nil {
		return customerContactsResponse{}, err
	}
	err = c.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		if err := c.store.LockCustomer(ctx, contact.CustomerID); err != nil {
			return err
		}
		others, err := c.store.Contacts(ctx, contact.CustomerID)
		if err != nil {
			return err
		}
		action := "contact_changed"
		if contact.ID == "" {
			action = "contact_added"
			// A second click on the same form is the same person.
			for _, o := range others {
				if o.Name == contact.Name && o.Email == contact.Email && o.Phone == contact.Phone {
					return nil
				}
			}
			if len(others) >= maxContacts {
				return apperr.Validation(fmt.Sprintf("a customer has at most %d contacts", maxContacts))
			}
		}
		getInvoices := 0
		for _, o := range others {
			if o.ID == contact.ID {
				if err := hidden.keep(&contact, o); err != nil {
					return err
				}
			} else if o.GetsInvoices {
				getInvoices++
			}
		}
		if contact.GetsInvoices && getInvoices >= maxInvoiceContacts {
			return apperr.Validation(fmt.Sprintf("invoices go to at most %d people", maxInvoiceContacts))
		}
		found, err := c.store.SaveContact(ctx, &contact)
		if err != nil {
			return err
		}
		if !found {
			return apperr.NotFound("contact", contact.ID)
		}
		c.audit.Write(ctx, customerEntity, contact.CustomerID, action, map[string]any{"contact_id": contact.ID, "gets_invoices": contact.GetsInvoices})
		_, err = announceCustomer(ctx, c.crud, contact.CustomerID)
		return err
	})
	if err != nil {
		return customerContactsResponse{}, err
	}
	return c.shown(ctx, contact.CustomerID)
}

// Remove takes a person off the customer. Their details are not kept.
func (c *Contacts) Remove(ctx context.Context, req removeContactRequest) (customerContactsResponse, error) {
	customerID, id := strings.TrimSpace(req.CustomerID), strings.TrimSpace(req.ID)
	if _, err := c.editable(ctx, customerID); err != nil {
		return customerContactsResponse{}, err
	}
	err := c.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		removed, err := c.store.RemoveContact(ctx, customerID, id)
		if err != nil || !removed {
			return err
		}
		c.audit.Write(ctx, customerEntity, customerID, "contact_removed", map[string]any{"contact_id": id})
		_, err = announceCustomer(ctx, c.crud, customerID)
		return err
	})
	if err != nil {
		return customerContactsResponse{}, err
	}
	return c.shown(ctx, customerID)
}

// announceCustomer tells the company's workflows of a change of a customer that
// no save of the customer made, with the record as it is now.
func announceCustomer(ctx context.Context, records plugincaps.CRUDPort, id string) (map[string]any, error) {
	row, err := records.Get(ctx, customerEntity, id)
	if err != nil {
		return nil, err
	}
	return row, crud.PublishUpdated(ctx, customerEntity, id, nil, row)
}

// InvoiceContacts implements plugincaps.InvoiceContactsPort.
func (c *Contacts) InvoiceContacts(ctx context.Context, customerID string) ([]string, error) {
	contacts, err := c.store.Contacts(ctx, customerID)
	if err != nil {
		return nil, err
	}
	var to []string
	for _, contact := range contacts {
		if contact.GetsInvoices && contact.Email != "" {
			to = append(to, contact.Email)
		}
	}
	return to, nil
}

func checkContact(contact repository.Contact) error {
	switch {
	case contact.Name == "":
		return apperr.Validation("enter the person's name").WithDetails(map[string]any{"field": "name"})
	case contact.Email != "" && mailqueue.ValidAddress(contact.Email) == "":
		return apperr.Validation("enter a valid email address").WithDetails(map[string]any{"field": "email"})
	case contact.GetsInvoices && contact.Email == "" && contact.ID == "":
		return apperr.Validation("enter an email address to send invoices to").WithDetails(map[string]any{"field": "email"})
	}
	for field, value := range map[string]string{"name": contact.Name, "role": contact.Role, "phone": contact.Phone} {
		if utf8.RuneCountInString(value) > maxContactText {
			return apperr.Validation(fmt.Sprintf("the %s is at most %d characters", field, maxContactText)).WithDetails(map[string]any{"field": field})
		}
	}
	return nil
}

func (c *Contacts) open(ctx context.Context, id string) (map[string]any, error) {
	if id == "" {
		return nil, apperr.Validation("customer_id is required")
	}
	return c.records.Open(ctx, customerEntity, id)
}

// editable checks that the caller may change this customer's contacts and says
// which of their details the caller's role hides.
func (c *Contacts) editable(ctx context.Context, id string) (hiddenDetails, error) {
	row, err := c.open(ctx, id)
	if err != nil {
		return hiddenDetails{}, err
	}
	switch {
	case !c.records.InScopeFor(ctx, customerEntity, row, plugincaps.ActionEdit):
		return hiddenDetails{}, apperr.Forbidden("record outside data scope")
	case row[personaldata.ErasedColumn] != nil:
		return hiddenDetails{}, apperr.Conflict("this person's details were erased at their request; add them as new instead")
	case conv.ToBool(row["archived"]):
		return hiddenDetails{}, apperr.Conflict("this customer is archived; restore them first")
	}
	return c.hidden(ctx), nil
}

// hiddenDetails are the details of a customer the caller's role hides; it
// hides them of the people at the customer too.
type hiddenDetails struct{ email, phone bool }

func (c *Contacts) hidden(ctx context.Context) hiddenDetails {
	left := c.authz.StripReadRestrictedFields(ctx, customerEntity, map[string]any{"email": "", "phone": ""})
	_, email := left["email"]
	_, phone := left["phone"]
	return hiddenDetails{email: !email, phone: !phone}
}

// keep carries what the caller could not see of the stored contact into their
// change, which would clear it otherwise.
func (h hiddenDetails) keep(change *repository.Contact, stored repository.Contact) error {
	if h.email {
		change.Email = stored.Email
	}
	if h.phone {
		change.Phone = stored.Phone
	}
	if change.GetsInvoices && change.Email == "" {
		return apperr.Validation("enter an email address to send invoices to").WithDetails(map[string]any{"field": "email"})
	}
	return nil
}

func (c *Contacts) shown(ctx context.Context, customerID string) (customerContactsResponse, error) {
	contacts, err := c.store.Contacts(ctx, customerID)
	if err != nil {
		return customerContactsResponse{}, err
	}
	out := customerContactsResponse{Contacts: make([]repository.Contact, 0, len(contacts))}
	hidden := c.hidden(ctx)
	for _, contact := range contacts {
		if hidden.email {
			contact.Email = ""
		}
		if hidden.phone {
			contact.Phone = ""
		}
		out.Contacts = append(out.Contacts, contact)
	}
	return out, nil
}
