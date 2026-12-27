package authhttp

import (
	"net/http"

	"github.com/LinearBits/linear-erp/internal/modules/auth/mfa"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

func (h *AuthHandler) HandleMFAStatus(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "mfa_status")
	userID := currentAuthUserID(r)
	if userID == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}
	out, err := h.mfa.Status(r.Context(), userID)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, out)
}

func (h *AuthHandler) HandleMFASetup(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "mfa_setup")
	userID := currentAuthUserID(r)
	if userID == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}
	out, err := h.mfa.Begin(r.Context(), userID)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, out)
}

func (h *AuthHandler) HandleMFAConfirm(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "mfa_confirm")
	userID := currentAuthUserID(r)
	if userID == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}
	var req authtypes.MFAEnrollmentConfirmRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := validation.OTPCode("code", req.Code, 6); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest(apperr.ClientMessage(err)))
		return
	}
	out, err := h.mfa.Confirm(r.Context(), userID, req.Code)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, out)
}

func (h *AuthHandler) HandleMFADisable(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "mfa_disable")
	userID := currentAuthUserID(r)
	if userID == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}
	var req authtypes.MFAEnrollmentConfirmRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	// A lost authenticator is turned off with one of its recovery codes.
	if !mfa.IsRecoveryCode(req.Code) {
		if err := validation.OTPCode("code", req.Code, 6); err != nil {
			platformhttp.RespondError(w, r, apperr.BadRequest(apperr.ClientMessage(err)))
			return
		}
	}
	out, err := h.mfa.Disable(r.Context(), userID, req.Code)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, out)
}

// HandleMFARecoveryCodes issues a new set of recovery codes (the earlier ones
// stop working) after checking a current authenticator code.
func (h *AuthHandler) HandleMFARecoveryCodes(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "mfa_recovery_codes")
	userID := currentAuthUserID(r)
	if userID == "" {
		platformhttp.RespondError(w, r, apperr.Unauthorized("not authenticated"))
		return
	}
	var req authtypes.MFAEnrollmentConfirmRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := validation.OTPCode("code", req.Code, 6); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest(apperr.ClientMessage(err)))
		return
	}
	out, err := h.mfa.RegenerateRecoveryCodes(r.Context(), userID, req.Code)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, out)
}

// HandleLoginMFAEnrollmentBegin starts authenticator setup for a user whose
// login returned mfa_enrollment_required (public route; the enrollment token
// is the credential).
func (h *AuthHandler) HandleLoginMFAEnrollmentBegin(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "login_mfa_enrollment_begin")
	var req authtypes.LoginMFAEnrollmentRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	out, err := h.mfa.BeginLogin(r.Context(), req.EnrollmentToken)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, out)
}

// HandleLoginMFAEnrollmentConfirm activates the authenticator; the user then
// signs in again with a code from it.
func (h *AuthHandler) HandleLoginMFAEnrollmentConfirm(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "auth", "login_mfa_enrollment_confirm")
	var req authtypes.LoginMFAEnrollmentRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := validation.OTPCode("code", req.Code, 6); err != nil {
		platformhttp.RespondError(w, r, apperr.BadRequest(apperr.ClientMessage(err)))
		return
	}
	out, err := h.mfa.ConfirmLogin(r.Context(), req.EnrollmentToken, req.Code)
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, out)
}

func currentAuthUserID(r *http.Request) string {
	claims := platformhttp.UserFromContext(r.Context())
	if claims == nil {
		return ""
	}
	return claims.UserID
}
