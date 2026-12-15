package store

import (
	"encoding/json"
	"testing"
	"time"
)

func TestBaseModel_JSONRoundTrip(t *testing.T) {
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	m := BaseModel{
		ID: "id-1", TenantID: "t1", CompanyID: "c1",
		CreatedAt: now, UpdatedAt: now,
		CreatedByID: "u1", CreatedBy: "User", IsSample: true,
		Version: 3, Archived: true, ArchiveReason: "r",
	}
	b, err := json.Marshal(&m)
	if err != nil {
		t.Fatal(err)
	}
	var out BaseModel
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != m.ID || out.TenantID != m.TenantID || out.Version != m.Version {
		t.Fatalf("round-trip mismatch: %+v vs %+v", out, m)
	}
}

func TestPaginationAndFilter_JSON(t *testing.T) {
	p := Pagination{Page: 1, Size: 10, Limit: 10, Offset: 0}
	b, _ := json.Marshal(p)
	var p2 Pagination
	if err := json.Unmarshal(b, &p2); err != nil {
		t.Fatal(err)
	}
	f := FilterOption{Field: "x", Op: "eq", Value: 1.0}
	b2, _ := json.Marshal(f)
	var f2 FilterOption
	if err := json.Unmarshal(b2, &f2); err != nil {
		t.Fatal(err)
	}
}
