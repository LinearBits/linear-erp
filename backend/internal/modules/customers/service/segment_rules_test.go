package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
)

func TestBirthdaySegmentRules_NormalAndSQL(t *testing.T) {
	rules, err := normalRules([]SegmentRule{
		{Field: "birthday", Op: "this_month"},
		{Field: "birthday", Op: "in_month", Value: []string{"12", "1", "12"}},
		{Field: "birthday", Op: "within", Days: 7},
		{Field: "birthday", Op: "filled"},
	}, customfields.Fields{})
	if err != nil {
		t.Fatalf("unexpected normalRules error: %v", err)
	}
	gotMonths, _ := rules[1].Value.([]string)
	if len(gotMonths) != 2 || gotMonths[0] != "12" || gotMonths[1] != "1" {
		t.Fatalf("expected deduplicated months [12 1], got %v", gotMonths)
	}

	aud, err := audienceOf(context.Background(), rules, matchAll, customfields.Fields{}, "2026-02-27", func(context.Context, int) ([]repository.Bought, error) {
		return nil, nil
	})
	if err != nil {
		t.Fatalf("audienceOf failed: %v", err)
	}
	if !strings.Contains(aud.Where, "c.date_of_birth") {
		t.Fatalf("expected date_of_birth predicate, got %q", aud.Where)
	}
	if len(aud.Args) != 3 {
		t.Fatalf("expected 3 SQL args (today, months, mmdd), got %d: %#v", len(aud.Args), aud.Args)
	}
	mmdd, _ := aud.Args[2].([]string)
	if len(mmdd) < 7 || mmdd[0] != "02-27" || mmdd[1] != "02-28" || mmdd[2] != "02-29" {
		t.Fatalf("expected leap-day inclusive MM-DD window, got %v", mmdd)
	}

	if _, err := normalRules([]SegmentRule{{Field: "birthday", Op: "in_month", Value: []string{"13"}}}, customfields.Fields{}); err == nil {
		t.Fatal("expected error for month > 12")
	}
	if _, err := normalRules([]SegmentRule{{Field: "birthday", Op: "within", Days: 400}}, customfields.Fields{}); err == nil {
		t.Fatal("expected error for days > 365")
	}
}
