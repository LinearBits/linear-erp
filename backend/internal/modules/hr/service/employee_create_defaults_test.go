package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// A new employee saved without a hire date starts on the company's today; a
// leaver created without one is not given a start after its end.
func TestFillHireDate_CompanysToday(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "approved", day(2030, 3, 3), day(2030, 3, 4))
	repo.Seed("Company", map[string]any{"id": "company-test", "tenant_id": "tenant-test", "currency": "EGP", "timezone": "Africa/Cairo"})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), TxMgr: testTxManager{},
		Clock: pluginkit.FixedClock{Fixed: time.Date(2030, 3, 2, 22, 30, 0, 0, time.UTC)},
	})).(*DefaultService)

	hired := map[string]any{"employment_status": "active"}
	svc.fillHireDate(ctx, hired)
	if hired["hire_date"] != "2030-03-03" {
		t.Fatalf("hire_date = %v, want the company's 2030-03-03", hired["hire_date"])
	}
	named := map[string]any{"hire_date": "2029-01-15"}
	svc.fillHireDate(ctx, named)
	if named["hire_date"] != "2029-01-15" {
		t.Fatalf("a named hire date was replaced: %v", named["hire_date"])
	}
	leaver := map[string]any{"employment_status": "terminated"}
	svc.fillHireDate(ctx, leaver)
	if _, ok := leaver["hire_date"]; ok {
		t.Fatalf("a leaver got a guessed hire date: %v", leaver["hire_date"])
	}
}

func TestEmployeeBeforeCreate_DefaultsFullTime(t *testing.T) {
	data := map[string]any{"full_name": "Mona", "email": "mona@example.com"}
	if err := employeeBeforeCreate(testutil.AdminContext(t), data); err != nil {
		t.Fatal(err)
	}
	if data["employment_type"] != "full_time" {
		t.Fatalf("employment_type = %v, want full_time", data["employment_type"])
	}
	partTime := map[string]any{"full_name": "Ali", "email": "ali@example.com", "employment_type": "part_time"}
	if err := employeeBeforeCreate(testutil.AdminContext(t), partTime); err != nil || partTime["employment_type"] != "part_time" {
		t.Fatalf("a chosen type was replaced: %v (%v)", partTime["employment_type"], err)
	}
}

// Moving a leaver back to active (a rehire) drops the old termination date and
// starts a new hire date today, unless the save names its own dates.
func TestRestartRehiredEmployment(t *testing.T) {
	ctx := testutil.AdminContext(t)
	repo := leaveFixture(t, "approved", day(2030, 3, 3), day(2030, 3, 4))
	repo.Seed("Employee", map[string]any{
		"id": "left", "tenant_id": "tenant-test", "company_id": "company-test",
		"employment_status": "terminated", "hire_date": "2025-01-10", "termination_date": "2029-06-30",
	})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), TxMgr: testTxManager{},
		Clock: pluginkit.FixedClock{Fixed: time.Date(2030, 3, 2, 10, 0, 0, 0, time.UTC)},
	})).(*DefaultService)

	form := map[string]any{"employment_status": "active", "hire_date": "2025-01-10", "termination_date": "2029-06-30"}
	if err := svc.restartRehiredEmployment(ctx, "left", form); err != nil {
		t.Fatal(err)
	}
	if form["termination_date"] != nil || form["hire_date"] != "2030-03-02" {
		t.Fatalf("rehire kept the old dates: %v", form)
	}

	named := map[string]any{"employment_status": "active", "hire_date": "2030-04-01"}
	if err := svc.restartRehiredEmployment(ctx, "left", named); err != nil {
		t.Fatal(err)
	}
	if named["hire_date"] != "2030-04-01" || named["termination_date"] != nil {
		t.Fatalf("a named rehire date was replaced: %v", named)
	}

	stillLeaver := map[string]any{"employment_status": "resigned"}
	if err := svc.restartRehiredEmployment(ctx, "left", stillLeaver); err != nil {
		t.Fatal(err)
	}
	if _, touched := stillLeaver["termination_date"]; touched {
		t.Fatalf("a leaver-to-leaver move changed dates: %v", stillLeaver)
	}
}
