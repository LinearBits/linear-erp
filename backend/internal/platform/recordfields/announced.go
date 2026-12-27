package recordfields

import (
	"slices"
	"strings"
)

// AnnouncedType is a record type its module keeps for itself: the entity API
// does not serve it and no rule stands before it, but the module announces each
// change of one, so a company's workflows can start on it.
type AnnouncedType struct {
	Type   string
	Module string
	// With is the field that holds the record it belongs to: whoever may see
	// that record may see this one. When the field can hold any type of record,
	// WithType is the field that says which.
	With, WithType string
	// Right is the permission, as "resource:action", that shows one that belongs
	// to no record.
	Right string
	// Fields are what its event carries.
	Fields []Field
}

var announced = named([]AnnouncedType{
	{Type: "AccessReview", Module: "auth", Right: "accesscontrol:manage", Fields: []Field{
		{Name: "signed_off_by", Record: "User"}, {Name: "note", Kind: Text},
		{Name: "people_count", Kind: Number}, {Name: "conflict_count", Kind: Number},
	}},
	{Type: "ApiKey", Module: "apikeys", Right: "apikey:view", Fields: []Field{
		{Name: "name", Kind: Text}, {Name: "scopes", Kind: Data}, {Name: "expires_at", Kind: DateTime},
		{Name: "rate_limit_per_min", Kind: Number}, {Name: "created_by", Record: "User"}, {Name: "created_at", Kind: DateTime},
	}},
	{Type: "ApprovalStandIn", Module: "system", Right: "approvalworkflow:approve", Fields: []Field{
		{Name: "approver_id", Record: "User"}, {Name: "approver_name", Kind: Text},
		{Name: "stand_in_id", Record: "User"}, {Name: "stand_in_name", Kind: Text},
		{Name: "starts_on", Kind: Date}, {Name: "ends_on", Kind: Date}, {Name: "record_types", Kind: Data},
		{Name: "created_by_id", Record: "User"},
		{Name: "status", Kind: Text, Options: []string{"upcoming", "active", "over", "ended"}},
	}},
	{Type: "Attachment", Module: "attachments", With: "record_id", WithType: "record_type", Fields: []Field{
		{Name: "record_type", Kind: Text}, {Name: "record_id", Kind: Text}, {Name: "kind", Kind: Text},
		{Name: "file_name", Kind: Text}, {Name: "content_type", Kind: Text}, {Name: "size_bytes", Kind: Number},
		{Name: "uploaded_by_id", Record: "User"}, {Name: "created_at", Kind: DateTime},
		{Name: "removed_by_id", Record: "User"}, {Name: "removal_reason", Kind: Text},
	}},
	{Type: "CollectionNotice", Module: "finance", With: "customer_id", Fields: []Field{
		{Name: "customer_id", Record: "Customer"}, {Name: "stage", Kind: Text, Options: []string{"reminder", "second_notice", "final_notice"}},
		{Name: "status", Kind: Text, Options: []string{"sending", "sent", "failed"}}, {Name: "automatic", Kind: YesNo},
		{Name: "amount", Kind: Number}, {Name: "days_overdue", Kind: Number}, {Name: "oldest_invoice_id", Record: "Invoice"}, {Name: "invoice_ids", Kind: Data},
		{Name: "to_email", Kind: Text}, {Name: "subject", Kind: Text}, {Name: "message", Kind: Text}, {Name: "attempts", Kind: Number},
		{Name: "sent_at", Kind: DateTime}, {Name: "created_by_id", Record: "User"}, {Name: "created_at", Kind: DateTime}, {Name: "updated_at", Kind: DateTime},
	}},
	{Type: "EInvoice", Module: "finance", With: "invoice_id", Fields: []Field{
		{Name: "status", Kind: Text, Options: []string{"ready", "submitted", "accepted", "rejected", "withdrawn"}},
		{Name: "invoice_id", Record: "Invoice"}, {Name: "customer_id", Record: "Customer"},
		{Name: "document_type", Kind: Text, Options: []string{"invoice", "credit_note"}}, {Name: "document_number", Kind: Text}, {Name: "document_date", Kind: Date},
		{Name: "provider", Kind: Text}, {Name: "provider_reference", Kind: Text}, {Name: "provider_messages", Kind: Data},
		{Name: "made_by_id", Record: "User"}, {Name: "created_at", Kind: DateTime},
	}},
	{Type: "EmployeeCertification", Module: "hr", With: "employee_id", Fields: []Field{
		{Name: "employee_id", Record: "Employee"}, {Name: "profile_id", Kind: Text}, {Name: "credential_id", Kind: Text},
		{Name: "certification_slug", Kind: Text}, {Name: "title", Kind: Text}, {Name: "issuer", Kind: Text}, {Name: "verification_code", Kind: Text},
		{Name: "issued_at", Kind: DateTime}, {Name: "expires_at", Kind: DateTime},
		{Name: "status", Kind: Text, Options: []string{"active", "expired", "revoked"}}, {Name: "metadata", Kind: Data},
		{Name: "created_at", Kind: DateTime}, {Name: "updated_at", Kind: DateTime},
	}},
	{Type: "EmployeeChange", Module: "hr", With: "employee_id", Fields: []Field{
		{Name: "employee_id", Record: "Employee"}, {Name: "kind", Kind: Text, Options: []string{"pay", "job"}},
		{Name: "source", Kind: Text, Options: []string{"dated", "edit"}}, {Name: "effective_from", Kind: Date},
		{Name: "changes", Kind: Data}, {Name: "previous", Kind: Data}, {Name: "reason", Kind: Text},
		{Name: "status", Kind: Text, Options: []string{"scheduled", "applied", "cancelled"}}, {Name: "problem", Kind: Text},
		{Name: "applied_at", Kind: DateTime}, {Name: "created_by_id", Record: "User"}, {Name: "updated_by_id", Record: "User"},
		{Name: "created_at", Kind: DateTime}, {Name: "updated_at", Kind: DateTime},
	}},
	{Type: "IntercompanyPayment", Module: "finance", Right: "payment:view", Fields: []Field{
		{Name: "status", Kind: Text, Options: []string{"posted", "voided"}}, {Name: "kind", Kind: Text, Options: []string{"bill", "expense", "advance", "repayment"}},
		{Name: "paid", Kind: YesNo}, {Name: "payment_date", Kind: Date}, {Name: "amount", Kind: Number}, {Name: "currency", Kind: Text}, {Name: "base_amount", Kind: Number},
		{Name: "payment_number", Kind: Text}, {Name: "reference", Kind: Text}, {Name: "notes", Kind: Text}, {Name: "account_id", Record: "Account"},
		{Name: "bill_id", Record: "Invoice"}, {Name: "payment_id", Record: "Payment"}, {Name: "journal_id", Record: "JournalEntry"},
		{Name: "void_journal_id", Record: "JournalEntry"}, {Name: "void_reason", Kind: Text}, {Name: "voided_at", Kind: DateTime},
	}},
	{Type: "Invitation", Module: "invitations", Right: "invitation:view", Fields: []Field{
		{Name: "email", Kind: Text}, {Name: "role", Kind: Text}, {Name: "roles", Kind: Data},
		{Name: "status", Kind: Text, Options: []string{"pending", "accepted"}},
		{Name: "invited_by", Record: "User"}, {Name: "expires_at", Kind: DateTime},
		{Name: "user_id", Record: "User"}, {Name: "accepted_at", Kind: DateTime},
	}},
	{Type: "Layaway", Module: "sales", With: "sales_order_id", Fields: []Field{
		{Name: "status", Kind: Text, Options: []string{"open", "collected", "cancelled"}},
		{Name: "sales_order_id", Record: "SalesOrder"}, {Name: "order_number", Kind: Text},
		{Name: "customer_id", Record: "Customer"}, {Name: "customer_name", Kind: Text}, {Name: "total", Kind: Number},
		{Name: "register_id", Record: "Register"}, {Name: "collect_by", Kind: Date}, {Name: "keep_percent", Kind: Number},
		{Name: "cancel_reason", Kind: Text},
	}},
	{Type: "OnlineOrder", Module: "pos", Right: "pos:view", Fields: []Field{
		{Name: "order_number", Kind: Text},
		{Name: "status", Kind: Text, Options: []string{"new", "accepted", "ready", "completed", "declined", "cancelled"}},
		{Name: "order_type", Kind: Text, Options: []string{"takeaway", "delivery"}}, {Name: "lines", Kind: Data},
		{Name: "currency", Kind: Text}, {Name: "subtotal", Kind: Number}, {Name: "service_charge", Kind: Number},
		{Name: "tax", Kind: Number}, {Name: "total", Kind: Number},
		{Name: "wanted_at", Kind: DateTime}, {Name: "ready_at", Kind: DateTime}, {Name: "reason", Kind: Text},
		{Name: "warehouse_id", Record: "Warehouse"}, {Name: "register_id", Record: "Register"},
		{Name: "kitchen_ticket_id", Record: "POSKitchenTicket"}, {Name: "sale_id", Record: "Sale"}, {Name: "customer_id", Record: "Customer"},
		{Name: "pay_online", Kind: YesNo}, {Name: "pay_review", Kind: YesNo}, {Name: "paid_at", Kind: DateTime}, {Name: "paid_amount", Kind: Number},
		{Name: "refund_due_amount", Kind: Number}, {Name: "refunded_amount", Kind: Number}, {Name: "refund_problem", Kind: Text},
		{Name: "created_at", Kind: DateTime}, {Name: "accepted_at", Kind: DateTime}, {Name: "accepted_by_id", Record: "User"},
		{Name: "finished_at", Kind: DateTime}, {Name: "finished_by_id", Record: "User"},
	}},
	{Type: "PrivacyRequest", Module: "system", Right: "privacyrequest:view", Fields: []Field{
		{Name: "kind", Kind: Text, Options: []string{"export", "erase"}}, {Name: "status", Kind: Text},
		{Name: "person_kind", Kind: Text, Options: []string{"customer", "employee"}}, {Name: "person_id", Kind: Text},
		{Name: "received_on", Kind: Date}, {Name: "due_on", Kind: Date}, {Name: "requested_by_id", Record: "User"},
	}},
	{Type: "ReportSchedule", Module: "reports", Right: "report:view", Fields: []Field{
		{Name: "name", Kind: Text}, {Name: "report", Kind: Text}, {Name: "period", Kind: Text}, {Name: "frequency", Kind: Text},
		{Name: "weekday", Kind: Number}, {Name: "month_day", Kind: Number}, {Name: "send_time", Kind: Text}, {Name: "time_zone", Kind: Text},
		{Name: "recipients", Kind: Data}, {Name: "is_active", Kind: YesNo}, {Name: "runs_as_id", Record: "User"}, {Name: "next_run_at", Kind: DateTime},
	}},
	{Type: "ReportScheduleRun", Module: "reports", Right: "report:view", Fields: []Field{
		{Name: "schedule_id", Record: "ReportSchedule"}, {Name: "schedule_name", Kind: Text}, {Name: "report", Kind: Text},
		{Name: "recipients", Kind: Data}, {Name: "runs_as_id", Record: "User"}, {Name: "due_at", Kind: DateTime},
		{Name: "failed", Kind: YesNo}, {Name: "error", Kind: Text},
	}},
})

func named(types []AnnouncedType) []AnnouncedType {
	for _, t := range types {
		for i := range t.Fields {
			t.Fields[i].Label = Label(t.Fields[i].Name)
			if t.Fields[i].Record != "" {
				t.Fields[i].Kind = Record
			}
		}
	}
	return types
}

// Announced lists the record types only workflows know of, by name.
func Announced() []AnnouncedType { return slices.Clone(announced) }

func announcedType(entity string) (AnnouncedType, bool) {
	i := slices.IndexFunc(announced, func(a AnnouncedType) bool { return strings.EqualFold(a.Type, strings.TrimSpace(entity)) })
	if i < 0 {
		return AnnouncedType{}, false
	}
	return announced[i], true
}

// AnnouncedFields are the fields of such a type, false for any other name.
func AnnouncedFields(entity string) ([]Field, bool) {
	kept, known := announcedType(entity)
	return slices.Clone(kept.Fields), known
}

// Seen is what lets somebody see a record: a record they may see, or a
// permission ("resource:action").
type Seen struct{ Record, ID, Right string }

// SeenBy tells what lets somebody see a record of a type only workflows know
// of, going by its event; false for any other type.
func SeenBy(entity string, event map[string]any) (Seen, bool) {
	kept, known := announcedType(entity)
	if !known || kept.With == "" {
		return Seen{Right: kept.Right}, known
	}
	seen := Seen{}
	seen.ID, _ = event[kept.With].(string)
	if kept.WithType != "" {
		seen.Record, _ = event[kept.WithType].(string)
		return seen, true
	}
	for _, field := range kept.Fields {
		if field.Name == kept.With {
			seen.Record = field.Record
		}
	}
	return seen, true
}
