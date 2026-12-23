package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// SetCreateAccess tells the repository which fields the caller's roles let them
// set on a new record, so a required one they may not set is not asked of them.
func (r *PostgresEntityRepository) SetCreateAccess(may func(ctx context.Context, entityKey, field string) bool) {
	r.mayCreateWith = may
}

// checkCustomValues checks what payload writes to the custom_fields column
// against the company's own fields and puts it in the form it is stored in.
// Create, Update, UpdateMany and WriteEach all pass here, so no write that goes
// through the repository can store a value its field does not take.
func (r *PostgresEntityRepository) checkCustomValues(ctx context.Context, entityKey string, payload map[string]any, create bool) error {
	raw, ok := payload[customfields.Column]
	if !ok {
		return nil
	}
	if _, takes := customfields.RecordName(entityKey); !takes {
		return nil // the table has no such column, which the caller refuses
	}
	values, err := customfields.Values(raw)
	if err != nil {
		return err
	}
	if values == nil {
		delete(payload, customfields.Column)
		return nil
	}
	fields, err := customfields.Load(ctx, r.querier(ctx), entityKey)
	if err != nil {
		return err
	}
	switch snapshot, restores := raw.(customfields.Snapshot); {
	case restores:
		values = fields.Restore(snapshot)
	case create:
		values, err = fields.AskedOf(func(f customfields.Field) bool {
			return r.mayCreateWith == nil || r.mayCreateWith(ctx, entityKey, f.Name())
		}).ForCreate(values)
	default:
		values, err = fields.ForUpdate(values)
	}
	if err != nil {
		return err
	}
	if len(values) == 0 {
		delete(payload, customfields.Column)
		return nil
	}
	payload[customfields.Column] = values
	return nil
}

// assignColumn is one column of an UPDATE. A custom_fields write names only
// the values it changes: the rest stay, so two people filling in different
// fields of a record keep both, and so does the value of a retired field.
func assignColumn(column string, param int) string {
	if column == customfields.Column {
		return fmt.Sprintf("%[1]s = jsonb_strip_nulls(%[1]s || $%[2]d::jsonb)", column, param)
	}
	return fmt.Sprintf("%s = $%d", column, param)
}

// readCustomFilters replaces, in filters, what a client sent for a custom value
// ("custom_fields.delivery_area") with the checked condition the query is built
// from. A name with no such field is refused: dropping it would run the list
// without its filter.
func (r *PostgresEntityRepository) readCustomFilters(ctx context.Context, entity string, filters map[string]any) error {
	var fields customfields.Fields
	for name, raw := range filters {
		if !strings.HasPrefix(name, customfields.Prefix) {
			continue
		}
		if _, read := raw.(customfields.Filter); read {
			continue
		}
		if fields == nil {
			if r == nil || r.db == nil {
				return customfields.Unknown(name)
			}
			loaded, err := customfields.Load(ctx, r.querier(ctx), entity)
			if err != nil {
				return err
			}
			if len(loaded) == 0 {
				return customfields.Unknown(name)
			}
			fields = loaded
		}
		filter, err := fields.Filter(name, raw)
		if err != nil {
			return err
		}
		filters[name] = filter
	}
	return nil
}

// buildCustomFilter compiles a filter readCustomFilters checked; anything else
// under a custom field's name is refused.
func buildCustomFilter(name string, v any, baseIdx int, args []any) (string, []any, error) {
	filter, ok := v.(customfields.Filter)
	if !ok {
		return "", nil, apperr.BadRequest("invalid filter field: " + name)
	}
	part, err := filter.SQL(func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", baseIdx+len(args)-1)
	})
	return part, args, err
}
