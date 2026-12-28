package logicinvoke

import (
	"context"
	"errors"
	"maps"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// Refused names the company's own rule behind a refusal, so that the app leads
// whoever reads the message to that rule (the details RefusedBy and
// RefusedByTitle of rulehooks). err stays as it is when it is no answer to the
// caller, and while the platform's example decides: nobody in the company wrote
// that one.
func Refused(ctx context.Context, logicKey string, err error) error {
	var refusal *apperr.AppError
	if !errors.As(err, &refusal) || refusal.Status >= 500 {
		return err
	}
	details := map[string]any{}
	switch given := refusal.Details.(type) {
	case nil:
	case map[string]any:
		details = maps.Clone(given)
	default:
		return err
	}
	if own, lookup := runner.Own(ctx, logicKey); lookup != nil || !own {
		return err
	}
	details[rulehooks.RefusedBy], details[rulehooks.RefusedByTitle] = logicKey, runner.Title(logicKey)
	named := refusal.WithDetails(details)
	var domain *apperr.DomainError
	//nolint:errorlint // intentionally checks direct identity so wrapped errors stay preserved in named.Err.
	if err != error(refusal) && !errors.As(err, &domain) {
		// What wrapped the refusal is still found in it.
		named.Err = err
	}
	return named
}
