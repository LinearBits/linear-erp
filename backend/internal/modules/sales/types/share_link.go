package types

import "time"

// What a customer answered to a quotation through its link.
const (
	QuotationAnswerAccepted = "accepted"
	QuotationAnswerDeclined = "declined"
)

// ShareLink is a link that shows one document, or a customer's statement for a
// period, to somebody without an account. Its token is not in it: only the
// token's hash is stored.
type ShareLink struct {
	ID       string `json:"id"`
	Document string `json:"document"`
	// EntityID is the document, or the customer of a statement.
	EntityID   string     `json:"entity_id"`
	CustomerID string     `json:"-"`
	PeriodFrom string     `json:"period_from,omitempty"`
	PeriodTo   string     `json:"period_to,omitempty"`
	SentTo     string     `json:"sent_to,omitempty"`
	CreatedBy  string     `json:"-"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	// Decision, DecidedAt, DecidedName, DecidedIP and DecisionNote are the
	// customer's answer to a quotation, given once.
	Decision     string          `json:"decision,omitempty"`
	DecidedAt    *time.Time      `json:"decided_at,omitempty"`
	DecidedName  string          `json:"decided_name,omitempty"`
	DecidedIP    string          `json:"decided_ip,omitempty"`
	DecisionNote string          `json:"decision_note,omitempty"`
	Opens        []ShareLinkOpen `json:"opens"`
}

// Works reports whether the link opens its document at now.
func (l *ShareLink) Works(now time.Time) bool { return l.RevokedAt == nil && now.Before(l.ExpiresAt) }

// ShareLinkOpen is one browser that opened a link.
type ShareLinkOpen struct {
	Device        string    `json:"device"`
	IPAddress     string    `json:"ip_address,omitempty"`
	Times         int       `json:"times"`
	FirstOpenedAt time.Time `json:"first_opened_at"`
	LastOpenedAt  time.Time `json:"last_opened_at"`
}
