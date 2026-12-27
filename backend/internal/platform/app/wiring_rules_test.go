package app

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// A rule reads the fields a company added under custom_fields, in the kind they
// are stored in. A field that was retired is no longer offered: records keep
// its old values and new ones never have it.
func TestCustomRecordFieldsAreWhatARuleCanRead(t *testing.T) {
	defined := customfields.Fields{
		{Key: "area", Label: "Delivery area", Type: customfields.Choice, Options: []string{"North", "South"}},
		{Key: "floor", Label: "Floor", Type: customfields.Number},
		{Key: "since", Label: "Customer since", Type: customfields.Date},
		{Key: "vip", Label: "VIP", Type: customfields.YesNo},
		{Key: "note", Label: "Gate code", Type: customfields.Text},
		{Key: "old", Label: "Old", Type: customfields.Text, Retired: true},
	}
	got := customRecordFields(defined)
	want := []recordfields.Field{
		{Name: "custom_fields.area", Label: "Delivery area", Kind: recordfields.Text, Options: []string{"North", "South"}},
		{Name: "custom_fields.floor", Label: "Floor", Kind: recordfields.Number},
		{Name: "custom_fields.since", Label: "Customer since", Kind: recordfields.Date},
		{Name: "custom_fields.vip", Label: "VIP", Kind: recordfields.YesNo},
		{Name: "custom_fields.note", Label: "Gate code", Kind: recordfields.Text},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fields = %+v, want %+v", got, want)
	}
	got[0].Options[0] = "West"
	if defined[0].Options[0] != "North" {
		t.Fatal("the guide of a rule shares the choices of the field with everybody else who reads it")
	}
}

func rulesOver(pool *mockPool, zone string) *rulehooks.Judge {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": zone})
	return companyRules(repo, pool, nil)
}

func inShop() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
}

// The day and the hour a rule goes by are those of the company, not of the
// server.
func TestTheClockOfARuleIsTheCompanys(t *testing.T) {
	const kiritimati = "Pacific/Kiritimati" // fourteen hours ahead: another day for most of ours
	home, err := time.LoadLocation(kiritimati)
	if err != nil {
		t.Skip("no time zones on this machine")
	}
	pool := &mockPool{queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) { return &sliceRows{}, nil }}
	facts := func() map[string]any {
		t.Helper()
		facts, err := rulesOver(pool, kiritimati).Facts(inShop(), rulehooks.Record("SalesOrder", rulehooks.Create),
			rulehooks.Rule{Reads: []string{"now.date", "now.hour"}}, rulehooks.Subject{Record: map[string]any{"status": "draft"}})
		if err != nil {
			t.Fatal(err)
		}
		now, _ := facts[rulehooks.FactNow].(map[string]any)
		return now
	}
	before := time.Now().In(home)
	now := facts()
	if before.Hour() != time.Now().In(home).Hour() {
		before, now = time.Now().In(home), facts()
	}
	if now["date"] != before.Format(time.DateOnly) || now["hour"] != before.Hour() {
		t.Fatalf("a rule reads %v, the company has %s", now, before)
	}
}

// Fields that cannot be read are an error: taken for "the company added none",
// a rule on one would never match and let everything through.
func TestCustomFieldsThatCannotBeReadAreAnError(t *testing.T) {
	broken := &mockPool{queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) {
		return nil, errors.New("connection reset")
	}}
	judge := rulesOver(broken, "")
	_, err := judge.Facts(inShop(), rulehooks.Record("Customer", rulehooks.Create), rulehooks.Rule{Reads: []string{"custom_fields.floor"}},
		rulehooks.Subject{Record: map[string]any{"custom_fields": map[string]any{"floor": "3"}}})
	if err == nil {
		t.Fatal("the facts of a rule on a custom field were put together without the field's definition")
	}
	if fields, err := judge.Fields(inShop(), "Customer"); err == nil {
		t.Fatalf("the guide lists %d fields without an error while they cannot be read", len(fields))
	}
}
