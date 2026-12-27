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
	// Fields are what its event carries.
	Fields []Field
}

var announced = named([]AnnouncedType{
	{Type: "AccessReview", Module: "auth", Fields: []Field{
		{Name: "signed_off_by", Record: "User"}, {Name: "note", Kind: Text},
		{Name: "people_count", Kind: Number}, {Name: "conflict_count", Kind: Number},
	}},
	{Type: "ApiKey", Module: "apikeys", Fields: []Field{
		{Name: "name", Kind: Text}, {Name: "scopes", Kind: Data}, {Name: "expires_at", Kind: DateTime},
		{Name: "rate_limit_per_min", Kind: Number}, {Name: "created_by", Record: "User"}, {Name: "created_at", Kind: DateTime},
	}},
	{Type: "ApprovalStandIn", Module: "system", Fields: []Field{
		{Name: "approver_id", Record: "User"}, {Name: "approver_name", Kind: Text},
		{Name: "stand_in_id", Record: "User"}, {Name: "stand_in_name", Kind: Text},
		{Name: "starts_on", Kind: Date}, {Name: "ends_on", Kind: Date}, {Name: "record_types", Kind: Data},
		{Name: "created_by_id", Record: "User"},
		{Name: "status", Kind: Text, Options: []string{"upcoming", "active", "over", "ended"}},
	}},
	{Type: "Attachment", Module: "attachments", Fields: []Field{
		{Name: "record_type", Kind: Text}, {Name: "record_id", Kind: Text}, {Name: "kind", Kind: Text},
		{Name: "file_name", Kind: Text}, {Name: "content_type", Kind: Text}, {Name: "size_bytes", Kind: Number},
		{Name: "uploaded_by_id", Record: "User"}, {Name: "created_at", Kind: DateTime},
		{Name: "removed_by_id", Record: "User"}, {Name: "removal_reason", Kind: Text},
	}},
	{Type: "Invitation", Module: "invitations", Fields: []Field{
		{Name: "email", Kind: Text}, {Name: "role", Kind: Text}, {Name: "roles", Kind: Data},
		{Name: "status", Kind: Text, Options: []string{"pending", "accepted"}},
		{Name: "invited_by", Record: "User"}, {Name: "expires_at", Kind: DateTime},
		{Name: "user_id", Record: "User"}, {Name: "accepted_at", Kind: DateTime},
	}},
	{Type: "PrivacyRequest", Module: "system", Fields: []Field{
		{Name: "kind", Kind: Text, Options: []string{"export", "erase"}}, {Name: "status", Kind: Text},
		{Name: "person_kind", Kind: Text, Options: []string{"customer", "employee"}}, {Name: "person_id", Kind: Text},
		{Name: "received_on", Kind: Date}, {Name: "due_on", Kind: Date}, {Name: "requested_by_id", Record: "User"},
	}},
	{Type: "ReportSchedule", Module: "reports", Fields: []Field{
		{Name: "name", Kind: Text}, {Name: "report", Kind: Text}, {Name: "period", Kind: Text}, {Name: "frequency", Kind: Text},
		{Name: "weekday", Kind: Number}, {Name: "month_day", Kind: Number}, {Name: "send_time", Kind: Text}, {Name: "time_zone", Kind: Text},
		{Name: "recipients", Kind: Data}, {Name: "is_active", Kind: YesNo}, {Name: "runs_as_id", Record: "User"}, {Name: "next_run_at", Kind: DateTime},
	}},
	{Type: "ReportScheduleRun", Module: "reports", Fields: []Field{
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

// AnnouncedFields are the fields of such a type, false for any other name.
func AnnouncedFields(entity string) ([]Field, bool) {
	i := slices.IndexFunc(announced, func(a AnnouncedType) bool { return strings.EqualFold(a.Type, strings.TrimSpace(entity)) })
	if i < 0 {
		return nil, false
	}
	return slices.Clone(announced[i].Fields), true
}
