package catalog

import (
	"strings"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// Hook says when a rule is asked. A rule of the company's own on a record or an
// action also says where it stands (platform/rulehooks).
type Hook struct {
	// When is the moment in words: "When a sales order is created".
	When string `json:"when"`
	// Entity is the record type the rule is about, "" for an action that is
	// about none.
	Entity string `json:"entity,omitempty"`
	// Moment is set for a record hook, Function for an action hook.
	Moment   string `json:"moment,omitempty"`
	Function string `json:"function,omitempty"`
}

// Place is what a hook stands before, as the running ERP has it.
type Place struct {
	// Entity is the record type as it is spelled for people: "SalesOrder".
	Entity string
	// Module is the module the record or the action belongs to.
	Module string
}

var places atomic.Pointer[func(rulehooks.Hook) (Place, bool)]

// UsePlaces sets how a hook is looked up: false for a record type or a
// function the ERP does not have. Until it is set every hook is taken as it is
// written.
func UsePlaces(find func(rulehooks.Hook) (Place, bool)) { places.Store(&find) }

func placeOf(hook rulehooks.Hook) (Place, bool) {
	if find := places.Load(); find != nil {
		return (*find)(hook)
	}
	return Place{Entity: hook.Entity}, true
}

const hookDescription = "Your own rule. It decides before the change is saved; when none of its rows match, nothing changes."

// HookEntryForKey is the catalog entry of a rule on a record or an action, nil
// for any other key and for a place the ERP does not have. The title is the
// company's own name for the rule, the place itself without one.
func HookEntryForKey(key, title, description string) *Entry {
	hook, ok := rulehooks.Parse(key)
	if !ok {
		return nil
	}
	place, ok := placeOf(hook)
	if !ok {
		return nil
	}
	when := hook.When(place.Entity)
	if title = strings.TrimSpace(title); title == "" {
		title = when
	}
	if description = strings.TrimSpace(description); description == "" {
		description = hookDescription
	}
	return &Entry{
		Key:            key,
		Title:          title,
		Description:    description,
		Module:         place.Module,
		Kind:           "logic",
		Representation: "table",
		Source:         "company",
		Hook:           &Hook{When: when, Entity: place.Entity, Moment: string(hook.Moment), Function: hook.Function},
	}
}

// IsCompanyLogicKey reports whether key names a rule a company makes itself: a
// standalone table or a rule on a record or an action. Nothing is inherited for
// one, and production has it only while the company has published it.
func IsCompanyLogicKey(key string) bool { return IsCustomLogicKey(key) || rulehooks.Is(key) }

// StandsBeforeAChange reports whether the rule decides on a record or an action
// of the ERP. The ERP asks it itself, with the change it is about, so no
// workflow step runs it.
func (e *Entry) StandsBeforeAChange() bool {
	return e != nil && e.Hook != nil && (e.Hook.Moment != "" || e.Hook.Function != "")
}

// CompanyEntryForKey is the catalog entry of a rule a company makes itself, nil
// for any other key.
func CompanyEntryForKey(key, title, description string) *Entry {
	if entry := CustomEntryForKey(key, title, description); entry != nil {
		return entry
	}
	return HookEntryForKey(key, title, description)
}
