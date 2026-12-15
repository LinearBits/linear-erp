package types

import (
	"encoding/json"
	"testing"
	"time"
)

func TestHRDateColumnsDecode(t *testing.T) {
	want := time.Date(2026, 9, 25, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		raw  string
		ok   bool
		zero bool
	}{
		{"date column", `"2026-09-25"`, true, false},
		{"timestamp", `"2026-09-25T00:00:00Z"`, true, false},
		{"null", `null`, true, true},
		{"empty", `""`, true, true},
		{"garbage", `"25/09/2026"`, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var lr LeaveRequest
			err := json.Unmarshal([]byte(`{"id":"lr","status":"approved","start_date":`+tc.raw+`,"end_date":`+tc.raw+`,"created_at":"2026-09-25T10:00:00Z"}`), &lr)
			var att Attendance
			attErr := json.Unmarshal([]byte(`{"id":"a","employee_id":"e","work_date":`+tc.raw+`}`), &att)
			if (err == nil) != tc.ok || (attErr == nil) != tc.ok {
				t.Fatalf("errs = %v / %v", err, attErr)
			}
			if !tc.ok {
				return
			}
			if lr.ID != "lr" || lr.Status != "approved" || lr.CreatedAt.IsZero() || att.EmployeeID != "e" {
				t.Fatalf("other fields lost: %+v %+v", lr, att)
			}
			for _, got := range []time.Time{lr.StartDate, lr.EndDate, att.WorkDate} {
				if tc.zero != got.IsZero() || (!tc.zero && !got.Equal(want)) {
					t.Fatalf("date = %v", got)
				}
			}
		})
	}
}
