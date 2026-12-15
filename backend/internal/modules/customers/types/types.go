package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// ListCustomersRequest provides filters and pagination for customer listings.
type ListCustomersRequest struct {
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	Page      int    `json:"page"`
	Size      int    `json:"size"`
	Limit     int    `json:"limit"`
	Search    string `json:"search"`
}

func (r *ListCustomersRequest) Normalize() {
	if r.Size == 0 && r.Limit > 0 {
		r.Size = r.Limit
	}
}

// GetCustomerRequest is the typed input for retrieving a single customer.
type GetCustomerRequest struct {
	ID        string `json:"id"`
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
}

// CustomerResponse holds the result of a customer-related action.
// VisibleCustomerResponse is getCustomer's answer: the customer as the caller
// may read it (fields their role may not read are left out).
type VisibleCustomerResponse struct {
	Success  bool           `json:"success"`
	Customer map[string]any `json:"customer,omitempty"`
}

type CustomerResponse struct {
	Success  bool      `json:"success"`
	Customer *Customer `json:"customer,omitempty"`
	Message  string    `json:"message,omitempty"`
}

// ListCustomersResponse holds a paginated list of customers.
type ListCustomersResponse struct {
	Success   bool       `json:"success"`
	Customers []Customer `json:"customers"`
	Total     int64      `json:"total"`
}

// --- Interaction DTOs ---

// LogInteractionRequest creates a new CRM interaction.
type LogInteractionRequest struct {
	TenantID           string         `json:"tenant_id"`
	CompanyID          string         `json:"company_id"`
	EntityType         string         `json:"entity_type"` // customer|employee|supplier
	EntityID           string         `json:"entity_id"`
	Channel            string         `json:"channel"`   // call|email|sms|whatsapp|visit|meeting|support|note|other
	Direction          string         `json:"direction"` // inbound|outbound|internal
	Subject            string         `json:"subject"`
	Body               string         `json:"body"`
	Outcome            string         `json:"outcome"`
	FollowUpAt         *string        `json:"follow_up_at,omitempty"`
	PerformedBy        string         `json:"performed_by"`
	PerformedByName    string         `json:"performed_by_name"`
	SharedWithCustomer bool           `json:"shared_with_customer"`
	Metadata           map[string]any `json:"metadata,omitempty"`
}

// InteractionResponse wraps a single interaction.
type InteractionResponse struct {
	Success     bool                 `json:"success"`
	Interaction *CustomerInteraction `json:"interaction,omitempty"`
	Message     string               `json:"message,omitempty"`
}

// ListInteractionsRequest fetches interactions for an entity.
type ListInteractionsRequest struct {
	TenantID   string `json:"tenant_id"`
	CompanyID  string `json:"company_id"`
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
	Page       int    `json:"page"`
	Size       int    `json:"size"`
}

// ListInteractionsResponse is a paginated list of interactions.
type ListInteractionsResponse struct {
	Success      bool                  `json:"success"`
	Interactions []CustomerInteraction `json:"interactions"`
	Total        int64                 `json:"total"`
}

type BaseModel = store.BaseModel

type Pagination = store.Pagination

type ListResult[T any] = store.ListResult[T]

// IssueGoodwillStoreCreditRequest gives a customer store credit that no return
// or payment funds (a manager's goodwill gesture). IdempotencyKey makes a
// retried request a replay.
type IssueGoodwillStoreCreditRequest struct {
	CompanyID      string  `json:"company_id"`
	CustomerID     string  `json:"customer_id"`
	Amount         float64 `json:"amount"`
	Reason         string  `json:"reason"`
	IdempotencyKey string  `json:"idempotency_key"`
}

// IssueGoodwillStoreCreditResponse is the goodwill credit issued.
type IssueGoodwillStoreCreditResponse struct {
	Success            bool    `json:"success"`
	TransactionID      string  `json:"transaction_id"`
	JournalID          string  `json:"journal_id,omitempty"`
	StoreCreditBalance float64 `json:"store_credit_balance"`
	Idempotent         bool    `json:"idempotent,omitempty"`
}
