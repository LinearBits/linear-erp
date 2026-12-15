package types

import (
	"encoding/json"
	"testing"
	"time"
)

func TestCreateLeaveRequest_JSONRoundTrip(t *testing.T) {
	start := time.Date(2024, 5, 1, 15, 30, 0, 0, time.UTC)
	in := CreateLeaveRequest{
		EmployeeID: "e1", LeaveTypeID: "lt1",
		StartDate: start, EndDate: start.AddDate(0, 0, 3),
		Reason: "PTO",
	}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out CreateLeaveRequest
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.EmployeeID != in.EmployeeID || !out.StartDate.Equal(in.StartDate) || out.Reason != in.Reason {
		t.Fatalf("mismatch %+v vs %+v", out, in)
	}
}

func TestApproveLeaveRequest_JSON(t *testing.T) {
	in := ApproveLeaveRequest{ID: "l1"}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out ApproveLeaveRequest
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != "l1" {
		t.Fatal(out)
	}
}
