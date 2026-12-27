package types

import (
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const EntityTipEntry = "TipEntry"

// Tip entry statuses. A sale's checkout books an unpaid entry, the sale's void
// marks it voided and payoutTips marks it paid.
const (
	StatusUnpaid = "unpaid"
	StatusPaid   = "paid"
	StatusVoided = "voided"
)

// PluginSpec returns the tips entityplugin registration spec.
func PluginSpec() entityplugin.Spec {
	return entityplugin.Spec{
		ID:               "tips",
		Title:            "Tip Management",
		Description:      "Tips taken on sales and paid out to employees",
		CatalogStatus:    "production",
		EnabledByDefault: true,
		Entities: []entityplugin.EntitySpec{
			{
				// Entries are written only by the sale that books the tip, the
				// void that cancels it and payoutTips. No generic archive or
				// void either: those would desync the entry from its journal.
				Name:            EntityTipEntry,
				Table:           "tip_entries",
				ReadOnly:        true,
				PolicyFlags:     pluginkit.FlagStandardIsolation,
				AllowedStatuses: []string{StatusUnpaid, StatusPaid, StatusVoided},
				DefaultStatus:   StatusUnpaid,
				// The Tips report lists one employee's tips in a date range, voided ones left out.
				AllowedFilterFields: []string{"employee_id", "tip_date", "voided"},
			},
		},
		Permissions: []entityplugin.PermissionSpec{
			{Resource: "tipentry", Actions: []string{"edit"}},
		},
		Requires: []pluginkit.Capability{plugincaps.CapAuthorization},
		Uses: []pluginkit.Capability{
			pluginkit.Capability(plugincaps.CapFinancePost),
			pluginkit.Capability(plugincaps.CapPOSSessionOps),
		},
		Functions: []string{"payoutTips"},
	}
}

// PayoutTipsRequest pays an employee every unpaid tip dated on or before UpTo.
// IdempotencyKey makes a retried request a replay of the first payout.
type PayoutTipsRequest struct {
	EmployeeID string `json:"employee_id"`
	UpTo       string `json:"up_to"`
	Method     string `json:"method"`
	// RegisterID/SessionID are the open register session a cash payout is
	// paid from: the cash leaves that drawer.
	RegisterID     string `json:"register_id,omitempty"`
	SessionID      string `json:"session_id,omitempty"`
	Notes          string `json:"notes,omitempty"`
	IdempotencyKey string `json:"idempotency_key"`
}

// PayoutTipsResponse is the payout recorded. JournalPending: finance was not
// built or was off for the tenant, so the payout journal waits on the outbox
// and JournalID is empty; the entries get it once finance posts it.
type PayoutTipsResponse struct {
	PayoutID       string  `json:"payout_id"`
	Count          int     `json:"count"`
	Total          float64 `json:"total"`
	Currency       string  `json:"currency"`
	JournalID      string  `json:"journal_id,omitempty"`
	JournalPending bool    `json:"journal_pending,omitempty"`
	Idempotent     bool    `json:"idempotent,omitempty"`
}
