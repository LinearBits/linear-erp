package entityplugin

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// A record that names a member of staff (the employee who takes an
// appointment, the user a ticket is assigned to) stores an id with no foreign
// key. PartyRef checks, when the id is set or changed, that it names someone
// of the caller's own company: an id typed by hand or taken from another
// workspace is refused instead of stored.

// PartyKind says what a staff reference points at.
type PartyKind int

const (
	// PartyEmployee is an Employee of the caller's company.
	PartyEmployee PartyKind = iota
	// PartyUser is a user who holds a role in the caller's company.
	PartyUser
)

// PartyRef is one checked reference field of an entity.
type PartyRef struct {
	Field string
	Kind  PartyKind
	// Label names the field in the refusal ("staff member", "assignee").
	Label string
}

// partyReader is the part of plugincaps.CRUDPort the checks read through.
type partyReader interface {
	Get(ctx context.Context, entity string, id string) (map[string]any, error)
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// WithPartyRefs adds the checks to an entity's create and update hooks, after
// any hook already set. On update only a reference that changes is checked: a
// record assigned to someone who has since left stays editable.
func WithPartyRefs(port plugincaps.CRUDPort, entity string, refs ...PartyRef) EntityConfigMutator {
	if port == nil {
		return func(*crud.EntityConfig) {}
	}
	return withPartyRefs(port, entity, refs...)
}

func withPartyRefs(port partyReader, entity string, refs ...PartyRef) EntityConfigMutator {
	return func(cfg *crud.EntityConfig) {
		beforeCreate, beforeUpdate := cfg.BeforeCreate, cfg.BeforeUpdate
		cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
			if beforeCreate != nil {
				if err := beforeCreate(ctx, data); err != nil {
					return err
				}
			}
			for _, ref := range refs {
				if err := checkPartyRef(ctx, port, ref, refValue(data, ref.Field)); err != nil {
					return err
				}
			}
			return nil
		}
		cfg.BeforeUpdate = func(ctx context.Context, id string, data map[string]any) error {
			if beforeUpdate != nil {
				if err := beforeUpdate(ctx, id, data); err != nil {
					return err
				}
			}
			var stored map[string]any
			for _, ref := range refs {
				next := refValue(data, ref.Field)
				if next == "" {
					continue
				}
				if stored == nil {
					row, err := port.Get(ctx, entity, id)
					if err != nil {
						return err
					}
					stored = row
					if stored == nil {
						stored = map[string]any{}
					}
				}
				if next == refValue(stored, ref.Field) {
					continue
				}
				if err := checkPartyRef(ctx, port, ref, next); err != nil {
					return err
				}
			}
			return nil
		}
	}
}

func refValue(data map[string]any, field string) string {
	if data == nil || data[field] == nil {
		return ""
	}
	return strings.TrimSpace(conv.AsString(data[field]))
}

func checkPartyRef(ctx context.Context, port partyReader, ref PartyRef, id string) error {
	if id == "" {
		return nil
	}
	label := ref.Label
	if label == "" {
		label = ref.Field
	}
	refused := apperr.Validation("the " + label + " is not someone of this company")
	switch ref.Kind {
	case PartyEmployee:
		// The read is scoped to the caller's tenant and company.
		row, err := port.Get(ctx, "Employee", id)
		if err != nil {
			if apperr.IsNotFound(err) || apperr.IsBadRequest(err) {
				return refused
			}
			return err
		}
		if row == nil {
			return refused
		}
	case PartyUser:
		rows, _, err := port.List(ctx, "UserRole", map[string]any{"auth_user_id": id}, 1, 0)
		if err != nil {
			if apperr.IsBadRequest(err) {
				return refused
			}
			return err
		}
		if len(rows) == 0 {
			return refused
		}
	}
	return nil
}
