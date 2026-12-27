package catalog

import (
	"slices"
	"strings"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

const entityTagPrefix = "entity:"

// NoEntityLinksTag marks a graph whose entity links were all removed on
// purpose. A graph without entity tags gets the catalog defaults; this tag is
// what tells "unlinked" from "never linked", so the defaults stay off.
const NoEntityLinksTag = "entity-links:none"

// defaultEntityTypes maps logic keys to ERP entity types for hub cross-links.
// The names are the entity types the ERP registers (a POS session is a
// CashierSession), so a link opens on the records it is about.
var defaultEntityTypes = map[string][]string{
	"pos.session.open":      {"CashierSession"},
	"pos.session.close":     {"CashierSession"},
	"pos.checkout.validate": {"Sale", "CashierSession"},
	"pos.return.policy":     {"Return", "Sale"},
	"pos.overring.policy":   {"Sale", "CashierSession"},
	"approval.route": {
		"PurchaseOrder", "Expense", "SalesOrder", "StockAdjustment", "PayrollRun", "Customer",
		"LeaveRequest", "StockCount", "Timesheet", "JournalEntry", "Budget", "Invoice", "Payment",
	},
	"pricing.resolve":              {"Product", "Quotation", "SalesOrder", "Sale", "PriceList"},
	"pricing.min_price_guard":      {"Product", "Quotation", "SalesOrder", "Sale", "Invoice"},
	"loyalty.calculate":            {"Customer", "SalesOrder", "Sale", "LoyaltyAccount"},
	"loyalty.validate_redemption":  {"LoyaltyAccount", "Customer", "Sale"},
	"promotions.apply":             {"SalesOrder", "Quotation", "Sale", "Promotion"},
	"promotions.stack_policy":      {"Promotion", "SalesOrder", "Sale"},
	"promotions.gift_card.rules":   {"SalesOrder", "Sale"},
	"sales.credit_check":           {"Customer", "SalesOrder", "Sale", "Invoice"},
	"sales.discount_approval":      {"SalesOrder", "Quotation", "Sale", "Invoice"},
	"commissions.calculate":        {"Employee", "Sale", "Invoice", "CommissionEntry"},
	"finance.payment_terms":        {"Invoice", "Customer"},
	"finance.payment_allocation":   {"Payment", "Invoice"},
	"hr.leave.policy":              {"LeaveRequest", "LeaveType"},
	"inventory.reorder.policy":     {"Product", "ProductVariant"},
	"budgeting.overage_policy":     {"Budget", "BudgetLine", "PurchaseOrder", "Invoice", "Expense"},
	"inventory.adjustment_policy":  {"StockAdjustment", "StockCount", "StockTransfer"},
	"scheduling.roster_policy":     {"Schedule", "Shift"},
	"finance.expense_policy":       {"Expense"},
	"purchasing.po_policy":         {"PurchaseOrder", "RFQ"},
	"timesheets.overtime_policy":   {"Timesheet", "TimesheetEntry"},
	"rma.eligibility_policy":       {"RmaRequest", "RmaItem"},
	"support.sla_policy":           {"SupportCase", "Ticket"},
	"bookings.cancellation_policy": {"Appointment", "BookingService"},
	"subscriptions.dunning_policy": {"CustomerSubscription", "SubscriptionPlan"},
	"receiving.variance_policy":    {"GoodsReceipt", "PurchaseOrder"},
	"tax.determine_rate":           {"TaxRule", "TaxZone", "Invoice", "SalesOrder", "Sale", "Quotation", "PurchaseOrder"},
	"tips.guard_policy":            {"TipEntry", "Employee"},
	"commissions.clawback_policy":  {"CommissionEntry", "Return", "Sale", "Invoice"},
	"reservations.seating_policy":  {"Reservation", "TableLayout"},
	"memberships.tier_policy":      {"Member", "MembershipTier", "Customer"},
	"finance.credit_note_policy":   {"Invoice", "Customer"},
}

// DefaultEntityTypesForKey returns catalog default entity links for a logic key.
func DefaultEntityTypesForKey(logicKey string) []string {
	if types, ok := defaultEntityTypes[logicKey]; ok {
		out := make([]string, len(types))
		copy(out, types)
		return out
	}
	if entry := HookEntryForKey(logicKey, "", ""); entry != nil && entry.Hook.Entity != "" {
		return []string{entry.Hook.Entity}
	}
	return nil
}

// EntityTagsFromTypes builds entity:{Type} tags from entity type names.
func EntityTagsFromTypes(entityTypes []string) []string {
	out := make([]string, 0, len(entityTypes))
	seen := make(map[string]struct{}, len(entityTypes))
	for _, t := range entityTypes {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		tag := entityTagPrefix + t
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}

// EntityTypesFromTags extracts entity type names from entity tags on a graph.
func EntityTypesFromTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		if !hasEntityTagPrefix(tag) {
			continue
		}
		entityPart := strings.TrimSpace(tag[len(entityTagPrefix):])
		if entityPart == "" {
			continue
		}
		entityType := entityPart
		if idx := strings.Index(entityPart, ":"); idx > 0 {
			entityType = strings.TrimSpace(entityPart[:idx])
		}
		if entityType == "" {
			continue
		}
		if _, ok := seen[entityType]; ok {
			continue
		}
		seen[entityType] = struct{}{}
		out = append(out, entityType)
	}
	return out
}

// MergeEntityTags replaces entity tags while preserving non-entity tags. An
// empty entityTypes list unlinks the graph: it is tagged NoEntityLinksTag so
// the catalog defaults are not applied to it again.
func MergeEntityTags(existing []string, entityTypes []string) []string {
	nonEntity := make([]string, 0, len(existing)+1)
	for _, tag := range existing {
		if !hasEntityTagPrefix(tag) && tag != NoEntityLinksTag {
			nonEntity = append(nonEntity, tag)
		}
	}
	entityTags := EntityTagsFromTypes(entityTypes)
	if len(entityTags) == 0 {
		return append(nonEntity, NoEntityLinksTag)
	}
	return append(nonEntity, entityTags...)
}

// ApplyDefaultEntityTags adds default entity tags when the graph has none
// configured and was not unlinked on purpose.
func ApplyDefaultEntityTags(graph *wftypes.WorkflowGraph, logicKey string) {
	if graph == nil {
		return
	}
	if len(EntityTypesFromTags(graph.Tags)) > 0 || UnlinkedOnPurpose(graph.Tags) {
		return
	}
	defaults := DefaultEntityTypesForKey(logicKey)
	if len(defaults) == 0 {
		return
	}
	graph.Tags = MergeEntityTags(graph.Tags, defaults)
}

// FilterByEntityType returns catalog entries linked to the given entity type.
func FilterByEntityType(entries []Entry, entityType string) []Entry {
	entityType = strings.TrimSpace(entityType)
	if entityType == "" {
		return entries
	}
	typeTag := entityTagPrefix + entityType
	out := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		for _, tag := range entry.Tags {
			if tag == typeTag || strings.HasPrefix(tag, typeTag+":") {
				out = append(out, entry)
				break
			}
		}
	}
	return out
}

func hasEntityTagPrefix(tag string) bool {
	return strings.HasPrefix(tag, entityTagPrefix)
}

// ResolveBundleTags returns the tags a rule is shown with and found by: the
// tags of its graph, with the catalog's default entity links added when the
// graph links no entity and was not unlinked on purpose. The bundle and the
// catalog both read them here, so they cannot disagree about a rule's links.
// It never returns nil.
func ResolveBundleTags(graph wftypes.WorkflowGraph, logicKey string) []string {
	ApplyDefaultEntityTags(&graph, logicKey)
	if graph.Tags == nil {
		return []string{}
	}
	return graph.Tags
}

// UnlinkedOnPurpose reports whether the tags say that every entity link was
// removed deliberately.
func UnlinkedOnPurpose(tags []string) bool {
	return slices.Contains(tags, NoEntityLinksTag)
}
