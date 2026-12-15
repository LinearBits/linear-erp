package types

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// jsonDate decodes a DATE column as JSON: the entity repository and
// row_to_json render it "2006-01-02", which time.Time cannot decode.
type jsonDate struct{ t *time.Time }

func (d jsonDate) UnmarshalJSON(b []byte) error {
	var raw string
	if err := json.Unmarshal(b, &raw); err != nil {
		if string(b) == "null" {
			*d.t = time.Time{}
			return nil
		}
		return err
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		*d.t = time.Time{}
		return nil
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		*d.t = t
		return nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return fmt.Errorf("date %q: %w", raw, err)
	}
	*d.t = t
	return nil
}

// UnmarshalJSON accepts start_date/end_date as dates or timestamps.
func (m *LeaveRequest) UnmarshalJSON(b []byte) error {
	type plain LeaveRequest
	aux := struct {
		*plain
		StartDate jsonDate `json:"start_date"`
		EndDate   jsonDate `json:"end_date"`
	}{plain: (*plain)(m), StartDate: jsonDate{&m.StartDate}, EndDate: jsonDate{&m.EndDate}}
	return json.Unmarshal(b, &aux)
}

// UnmarshalJSON accepts work_date as a date or a timestamp.
func (m *Attendance) UnmarshalJSON(b []byte) error {
	type plain Attendance
	aux := struct {
		*plain
		WorkDate jsonDate `json:"work_date"`
	}{plain: (*plain)(m), WorkDate: jsonDate{&m.WorkDate}}
	return json.Unmarshal(b, &aux)
}
