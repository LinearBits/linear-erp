package workflow

import (
	"errors"
	"net/http"

	workflowlifecycle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/lifecycle"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

// respondAPIError is the single error exit of the module's authenticated
// endpoints and of the share-link reader. Every failure leaves as the standard
// error envelope {error: {code, message, details?}}: a typed error keeps its
// status and message, and only an error nobody classified is a 500.
func respondAPIError(w http.ResponseWriter, r *http.Request, err error) {
	platformhttp.RespondError(w, r, clientError(err))
}

// publishValidationDetails is error.details of a rule that failed its publish
// checks. FailedChecks lists the ids of the failed checks so a client can
// translate them without reading the English labels in the report.
type publishValidationDetails struct {
	Validation   workflowlifecycle.ValidationReport `json:"validation"`
	FailedChecks []string                           `json:"failedChecks"`
}

// clientError classifies the errors that reach these endpoints untyped: a
// failed publish validation (422 carrying the report, on publish and on submit
// alike), an expired share link (410: gone for good, not merely missing) and
// the repository's bare not-found (404; handlers that know which resource is
// missing name it before the error gets here).
func clientError(err error) error {
	if errors.Is(err, workflowrepo.ErrShareLinkExpired) {
		return apperr.Domain(apperr.CodeNotFound, "share link has expired", http.StatusGone)
	}
	var failed *workflowlifecycle.PublishValidationError
	if errors.As(err, &failed) {
		details := publishValidationDetails{Validation: failed.Report, FailedChecks: []string{}}
		for _, check := range failed.Report.Checks {
			if check.Status == workflowlifecycle.StatusFail {
				details.FailedChecks = append(details.FailedChecks, check.ID)
			}
		}
		return apperr.Validation(failed.Error()).WithDetails(details)
	}
	return workflowrepo.MapRepoError(err)
}
