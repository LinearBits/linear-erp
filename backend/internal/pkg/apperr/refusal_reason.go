package apperr

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode"
)

// WithReason attaches a machine-readable refusal reason in Details["reason"]
// alongside any existing Details map fields.
func (e *AppError) WithReason(reason string) *AppError {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return e
	}
	cp := *e
	merged := map[string]any{}
	if m, ok := e.Details.(map[string]any); ok {
		for k, v := range m {
			merged[k] = v
		}
	}
	merged["reason"] = reason
	cp.Details = merged
	return &cp
}

var (
	quotedSegmentRe = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	numberTokenRe   = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
)

// CanonicalReason returns a stable machine-readable refusal code for client
// errors: explicit Details["reason"] first, then specific ErrorCode mappings,
// then a normalized snake_case code derived from the message template.
func CanonicalReason(err error) string {
	var appErr *AppError
	if !errors.As(err, &appErr) {
		return ""
	}
	if m, ok := appErr.Details.(map[string]any); ok {
		if r, ok := m["reason"].(string); ok && strings.TrimSpace(r) != "" {
			return strings.TrimSpace(r)
		}
	}
	if code := reasonFromErrorCode(appErr.ErrorCode); code != "" {
		return code
	}
	if appErr.Status >= http.StatusInternalServerError {
		return ""
	}
	return normalizeRefusalReason(appErr.Message, string(appErr.Code))
}

func reasonFromErrorCode(code int) string {
	switch code {
	case ErrCodeInvalidCredentials:
		return "invalid_credentials"
	case ErrCodeTokenExpired:
		return "token_expired"
	case ErrCodeTokenInvalid:
		return "token_invalid"
	case ErrCodeTokenMissing:
		return "token_missing"
	case ErrCodeWorkspaceNotFound:
		return "workspace_not_found"
	case ErrCodeWorkspaceInactive:
		return "workspace_inactive"
	case ErrCodeInsufficientRole:
		return "insufficient_role"
	case ErrCodePlatformAdminWrongSurface:
		return "platform_admin_surface_forbidden"
	case ErrCodePluginNotEnabled:
		return "plugin_not_enabled"
	case ErrCodeSubscriptionInactive:
		return "subscription_inactive"
	case ErrCodeSignInMethodNotAllowed:
		return "sign_in_method_not_allowed"
	case ErrCodeSignInTooOld:
		return "sign_in_too_old"
	case ErrCodeAlreadyExists:
		return "already_exists"
	case ErrCodeUnsupportedEntity:
		return "unsupported_entity"
	case ErrCodeInsufficientStock:
		return "insufficient_stock"
	case ErrCodeSessionClosed:
		return "session_closed"
	case ErrCodeVoidNotAllowed:
		return "void_not_allowed"
	case ErrCodeInsufficientBalance:
		return "insufficient_balance"
	default:
		return ""
	}
}

func normalizeRefusalReason(msg, fallback string) string {
	cleaned := quotedSegmentRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(msg)), " ")
	cleaned = numberTokenRe.ReplaceAllString(cleaned, " ")
	if head, _, hasColon := strings.Cut(cleaned, ":"); hasColon && len(strings.Fields(head)) >= 2 {
		cleaned = head
	}
	var b strings.Builder
	prevUnderscore := true
	for _, r := range cleaned {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevUnderscore = false
		case unicode.IsSpace(r) || r == '_' || r == '-' || r == '/' || r == '.':
			if !prevUnderscore {
				b.WriteByte('_')
				prevUnderscore = true
			}
		}
		if b.Len() >= 64 {
			break
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return fallback
	}
	return out
}
