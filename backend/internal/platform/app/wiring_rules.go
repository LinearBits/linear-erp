package app

import (
	"context"
	"slices"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/recordfields"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// companyRules is the judge that puts a company's own rules to every record
// change and every action. The entity services, the outbox and the function
// registry ask it; the workflow module gives it the rules that are live.
// services writes what a rule fills in on a record a module made itself. The
// company's approval rule speaks for the records no approval chain covers.
func companyRules(
	entityRepo repository.EntityRepository,
	pool db.Pool,
	services func() *entityaccess.Resolver,
) *rulehooks.Judge {
	approvalchain.SetRule(route.CompanyRule{})
	return rulehooks.New(rulehooks.Config{
		Records: entityRepo,
		Fields:  recordfields.NewReader(pool).Fields,
		Custom: func(ctx context.Context, entity string) ([]recordfields.Field, error) {
			defined, err := customfields.Load(ctx, db.Querier(ctx, pool), entity)
			if err != nil {
				return nil, err
			}
			return customRecordFields(defined), nil
		},
		Stored: func(ctx context.Context, entity string, values map[string]any) (map[string]any, error) {
			defined, err := customfields.Load(ctx, db.Querier(ctx, pool), entity)
			return defined.Stored(values), err
		},
		Zone: func(ctx context.Context) *time.Location {
			return companyday.Location(ctx, entityRepo, tenant.FromContext(ctx).CompanyID)
		},
		Write: func(ctx context.Context, entity, id string, fields map[string]any) (map[string]any, error) {
			return services().Service(entity).Update(crud.WithOwnRecordEvent(ctx), id, fields)
		},
	})
}

var customKinds = map[customfields.Type]recordfields.Kind{
	customfields.Text:   recordfields.Text,
	customfields.Number: recordfields.Number,
	customfields.Date:   recordfields.Date,
	customfields.YesNo:  recordfields.YesNo,
	customfields.Choice: recordfields.Text,
}

func customRecordFields(defined customfields.Fields) []recordfields.Field {
	var out []recordfields.Field
	for _, field := range defined {
		if field.Retired {
			continue
		}
		out = append(out, recordfields.Field{
			Name: field.Name(), Label: field.Label, Kind: customKinds[field.Type], Options: slices.Clone(field.Options),
		})
	}
	return out
}
