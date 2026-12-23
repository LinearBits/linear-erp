// Package extensions lets a module act when another module's record is
// written, without either module importing the other. A module declares the
// records and moments in its manifest (Extends) and returns the matching hooks
// (pluginkit.RecordExtender). The generic entity services run them, only for
// tenants that have the module on.
//
// A hook sees writes made through the entity services: screens, the API,
// imports and bulk edits. A module function that writes its own tables with
// SQL does not pass here; follow its event instead. Work that must never be
// lost belongs on the event too, because the outbox repeats an event and
// nothing repeats a hook.
package extensions

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// Point is a moment in a record's write.
type Point string

const (
	// Before runs inside the write's transaction, after the record's own module
	// has checked it. An error refuses the write and rolls it back.
	Before Point = "before"
	// After runs once the write has committed. An error is logged and leaves
	// the record as it was saved.
	After Point = "after"
)

// Operation is what a write does to the record.
type Operation string

const (
	Create  Operation = "create"
	Update  Operation = "update"
	Delete  Operation = "delete"
	Archive Operation = "archive"
	Restore Operation = "restore"
	Void    Operation = "void"
)

// Declaration names one point a module's manifest extends.
type Declaration struct {
	Entity string `json:"entity"`
	Point  Point  `json:"point"`
}

// Write is one record write as a hook sees it.
type Write struct {
	Entity    string
	Operation Operation
	ID        string
	// Values holds the new record on a create and the changed fields on an
	// update; it is empty otherwise. A hook may refuse a write but not rewrite
	// it: Values is a copy, so the record's own rules always have the last word.
	Values map[string]any
}

// Hook is a module's code for one declared point.
type Hook struct {
	Declaration
	Run func(context.Context, Write) error
}

// Error is a failed hook, naming the module it came from.
type Error struct {
	Module    string
	Entity    string
	Point     Point
	Operation Operation
	Err       error
}

func (e *Error) Error() string {
	return fmt.Sprintf("module %q failed %s %s of %s: %v", e.Module, e.Point, e.Operation, e.Entity, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

// ValidateDeclarations checks a module's manifest entries on their own.
func ValidateDeclarations(declared []Declaration) error {
	seen := make(map[Declaration]struct{}, len(declared))
	for _, d := range declared {
		if d.Entity == "" || entitypolicy.NormalizeEntity(d.Entity) != d.Entity {
			return fmt.Errorf("extends %q: name the entity in lower case, as its own manifest does", d.Entity)
		}
		if d.Point != Before && d.Point != After {
			return fmt.Errorf("extends %q: %q is not a point (before or after)", d.Entity, d.Point)
		}
		if _, dup := seen[d]; dup {
			return fmt.Errorf("extends %q %s twice", d.Entity, d.Point)
		}
		seen[d] = struct{}{}
	}
	return nil
}
