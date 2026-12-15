package service

import (
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// matchResolvedBadgeUser applies a badge-resolved user onto the requested user id.
// An empty resolved id is not recognised. A blank requested id adopts the badge
// user. A different requested id is rejected so a badge cannot impersonate another user.
func matchResolvedBadgeUser(requested, resolved, missing, mismatch string) (string, error) {
	if resolved == "" {
		return "", apperr.Unauthorized(missing)
	}
	if requested == "" {
		return resolved, nil
	}
	if !strings.EqualFold(requested, resolved) {
		return "", apperr.Unauthorized(mismatch)
	}
	return requested, nil
}
