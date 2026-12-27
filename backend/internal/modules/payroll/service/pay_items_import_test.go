package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type answeringOutbox struct{ answer error }

func (o answeringOutbox) Enqueue(context.Context, events.Event) error { return o.answer }

type failingCreate struct {
	plugincaps.CRUDPort
	err error
}

func (f failingCreate) Create(ctx context.Context, entity string, row map[string]any) (map[string]any, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.CRUDPort.Create(ctx, entity, row)
}

// What the rules of the company refuse is listed by row, for the person to mend
// the file. A row that cannot be saved, or judged, fails the whole import: a
// database that stopped does not turn into advice about row 2.
func TestWriteImportTellsARefusalFromAFailure(t *testing.T) {
	previous := crud.DefaultRegistry()
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
	for name, tc := range map[string]struct {
		save, answer error
		refused      int
		fails        bool
	}{
		"nobody objects":           {nil, nil, 0, false},
		"a rule refuses the rows":  {nil, apperr.Validation("The owner says no."), 2, false},
		"the rule cannot be asked": {nil, apperr.ServiceUnavailable("the rule cannot be asked"), 0, true},
		"a row cannot be saved":    {apperr.Validation("value too long"), nil, 0, true},
	} {
		registry := crud.NewServiceRegistry()
		registry.SetOutbox(answeringOutbox{tc.answer})
		crud.SetDefaultRegistryForTest(registry)
		port := &payrollRunPort{crud: failingCreate{crud.NewCRUDPort(testutil.NewMockEntityRepository()), tc.save}}
		refused, err := port.writeImport(testutil.AdminContext(t), []map[string]any{{"id": "a", "amount": 10.0}, {"id": "b", "amount": 20.0}})
		if len(refused) != tc.refused || (err != nil) != tc.fails {
			t.Errorf("%s: refused %+v, error %v", name, refused, err)
		}
		if tc.refused > 0 && (refused[1].Row != 2 || refused[1].Message != "The owner says no.") {
			t.Errorf("%s: row 2 says %+v", name, refused[1])
		}
	}
}
