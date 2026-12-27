package logicinvoke

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

type stubOwnRules struct {
	stubResolveExecutor
	own map[string]bool
	err error
}

func (s *stubOwnRules) Own(_ context.Context, key string) (bool, error) { return s.own[key], s.err }
func (s *stubOwnRules) Title(key string) string                         { return "The rule " + key }

func TestRefusedNamesTheCompanysRule(t *testing.T) {
	rules := &stubOwnRules{own: map[string]bool{"sales.credit_check": true}}
	runner.Register(rules)
	t.Cleanup(func() { runner.Register(nil) })
	named := func(rest map[string]any) map[string]any {
		out := map[string]any{"rule": "sales.credit_check", "rule_title": "The rule sales.credit_check"}
		for k, v := range rest {
			out[k] = v
		}
		return out
	}
	given := map[string]any{"approval_needed": true}
	held := errors.New("held")
	cases := []struct {
		name    string
		key     string
		err     error
		details any
	}{
		{"a refusal", "sales.credit_check", apperr.Validation("Over the limit."), named(nil)},
		{"a refusal of the domain", "sales.credit_check", apperr.Domain(apperr.CodeConflict, "Over the limit.", http.StatusConflict), named(nil)},
		{"a refusal with details", "sales.credit_check", apperr.Forbidden("Ask a manager.").WithDetails(given), named(given)},
		{"details of another kind", "sales.credit_check", apperr.Validation("Wrong lines.").WithDetails([]string{"a"}), []string{"a"}},
		{"the platform's example", "hr.leave.policy", apperr.Validation("Too long."), nil},
		{"a failure of the server", "sales.credit_check", apperr.Internal("No answer.", nil), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got *apperr.AppError
			if !errors.As(Refused(t.Context(), c.key, c.err), &got) {
				t.Fatal("the refusal is lost")
			}
			if !reflect.DeepEqual(got.Details, c.details) {
				t.Fatalf("details %v, want %v", got.Details, c.details)
			}
			if got.Message != apperr.ClientMessage(c.err) || got.Status != apperr.HTTPStatus(c.err) {
				t.Fatalf("the answer changed: %d %s", got.Status, got.Message)
			}
		})
	}
	if len(given) != 1 {
		t.Fatalf("the caller's details changed: %v", given)
	}

	wrapped := Refused(t.Context(), "sales.credit_check", fmt.Errorf("%w: %w", held, apperr.Validation("Over the limit.")))
	if !errors.Is(wrapped, held) || apperr.ClientMessage(wrapped) != "Over the limit." {
		t.Fatalf("what wrapped the refusal is gone: %v", wrapped)
	}
	if Refused(t.Context(), "sales.credit_check", nil) != nil || !errors.Is(Refused(t.Context(), "sales.credit_check", held), held) {
		t.Fatal("an error that is no refusal changed")
	}
	rules.err = errors.New("no database")
	var plain *apperr.AppError
	if errors.As(Refused(t.Context(), "sales.credit_check", apperr.Validation("Over the limit.")), &plain); plain.Details != nil {
		t.Fatalf("a rule nobody can look up is named: %v", plain.Details)
	}
}
