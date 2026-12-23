package entityplugin

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// MaxRejectionReasonRunes bounds a reviewer's rejection reason.
const MaxRejectionReasonRunes = 2000

// RejectionRequest is the payload of a reject function: the id of the record
// sent back and the reviewer's reason.
type RejectionRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// Parse returns the trimmed id and reason. Both are required and the reason is
// at most MaxRejectionReasonRunes long.
func (r RejectionRequest) Parse() (id, reason string, err error) {
	id = strings.TrimSpace(r.ID)
	if id == "" {
		return "", "", apperr.Validation("id is required")
	}
	reason = strings.TrimSpace(r.Reason)
	if reason == "" {
		return "", "", apperr.Validation("reason is required when rejecting")
	}
	if utf8.RuneCountInString(reason) > MaxRejectionReasonRunes {
		return "", "", apperr.Validation(fmt.Sprintf("reason must be at most %d characters", MaxRejectionReasonRunes))
	}
	return id, reason, nil
}

// RejectSelfRejectionOfStored applies the self-approval rule to a rejection:
// reviewing (either way) your own record is forbidden.
func RejectSelfRejectionOfStored(ctx context.Context, reviewers Reviewers, entity string, data map[string]any, label string) error {
	if err := RejectSelfApprovalOfStored(ctx, reviewers, entity, data, label); err != nil {
		if apperr.IsForbidden(err) {
			return apperr.Forbidden(strings.Replace(apperr.ClientMessage(err), "approve", "reject", 1))
		}
		return err
	}
	return nil
}
