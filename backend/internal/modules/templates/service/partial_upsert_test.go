package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/templates/types"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// savedPartials records the partials the service writes.
type savedPartials struct {
	types.Repository
	saved []templateengine.TemplatePartial
}

func (r *savedPartials) UpsertPartial(_ context.Context, p templateengine.TemplatePartial) error {
	r.saved = append(r.saved, p)
	return nil
}

// A partial the database would refuse (no company to keep it under, a name
// longer than its column) is refused as the caller's mistake, not a server
// error; a description is saved with it.
func TestUpsertPartial_RefusesWhatTheTableCannotHold(t *testing.T) {
	repo := &savedPartials{}
	svc := &serviceImpl{repo: repo, engine: templateengine.NewHandlebarsEngine(templateengine.NewPartialRegistry())}
	ctx := context.Background()
	ok := templateengine.TemplatePartial{TenantID: "t1", CompanyID: "c1", Name: " bank_details ", Content: "<p>{{company.name}}</p>", Description: " Bank account "}

	noCompany := ok
	noCompany.CompanyID = ""
	if err := svc.UpsertPartial(ctx, noCompany); !apperr.IsForbidden(err) {
		t.Fatalf("partial without a company: %v, want forbidden", err)
	}
	long := ok
	long.Name = strings.Repeat("n", maxPartialName+1)
	if err := svc.UpsertPartial(ctx, long); !apperr.IsBadRequest(err) {
		t.Fatalf("partial name of %d characters: %v, want a validation error", maxPartialName+1, err)
	}
	if len(repo.saved) != 0 {
		t.Fatalf("refused partials were written: %v", repo.saved)
	}
	fits := ok
	fits.Name = strings.Repeat("ن", maxPartialName)
	if err := svc.UpsertPartial(ctx, fits); err != nil {
		t.Fatalf("a %d-letter Arabic name: %v", maxPartialName, err)
	}
	if err := svc.UpsertPartial(ctx, ok); err != nil {
		t.Fatal(err)
	}
	if got := repo.saved[len(repo.saved)-1]; got.Name != "bank_details" || got.Description != "Bank account" {
		t.Fatalf("saved %+v, want the trimmed name and description", got)
	}
}

func TestCompanyPartialsHandlesEmptyScope(t *testing.T) {
	repo := &savedPartials{}
	svc := &serviceImpl{repo: repo, engine: templateengine.NewHandlebarsEngine(templateengine.NewPartialRegistry())}
	got, err := svc.companyPartials(context.Background(), "", "")
	if err != nil || len(got) != 0 {
		t.Fatalf("companyPartials with empty scope = %#v, err=%v; want empty map without querying DB", got, err)
	}
}
