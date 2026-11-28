package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"axiaops.io/api/internal/httpip"
	"axiaops.io/api/internal/httpjson"
	"axiaops.io/shared/model"
	"axiaops.io/shared/storage"
)

// Self-service credential changes (issue #107). Both endpoints live under
// /v1/auth/ so they bypass WrapNative (same as switch-org) and read the
// session cookie inline. Both require the caller's CURRENT password: a stolen
// session cookie alone must not be enough to take over the account or change
// its login identifier. On success every OTHER session of the user is revoked
// and the caller's own session is kept.

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type changeEmailRequest struct {
	CurrentPassword string `json:"current_password"`
	Email           string `json:"email"`
}

// credentialSession authenticates the cookie, rejects SSO-managed sessions,
// applies the shared login rate limit, decodes the body into req and verifies
// currentPassword. On any failure it has already written the response and
// returns ok=false.
func (h *Handler) credentialSession(w http.ResponseWriter, r *http.Request, req any, currentPassword func() string) (model.Session, bool) {
	token := ReadSession(r)
	if token == "" {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "no session")
		return model.Session{}, false
	}
	sess, err := h.sessions.ValidateSession(r.Context(), token)
	if err != nil {
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "no session")
		return model.Session{}, false
	}
	if sess.AuthMode == model.AuthModeSSO {
		writeAuthError(w, http.StatusForbidden, "sso_managed",
			"credentials are managed by your identity provider")
		return model.Session{}, false
	}

	// Rate limit BEFORE any argon2 work. Keyed on the user ID (not an
	// attacker-supplied email) so the per-account budget can't be sidestepped,
	// and shared with login so this can't be used as a password-guessing oracle.
	if h.loginLimit != nil {
		outcome := h.loginLimit.Allow(r.Context(), httpip.Request(r), "user:"+sess.UserID)
		if !outcome.Allowed {
			retry := int(outcome.RetryAfter.Seconds())
			if retry < 1 {
				retry = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeAuthError(w, http.StatusTooManyRequests, "rate_limited",
				"too many attempts; please retry shortly")
			return model.Session{}, false
		}
	}

	if err := httpjson.Decode(w, r, req); err != nil {
		writeAuthError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return model.Session{}, false
	}
	current := currentPassword()
	if current == "" {
		writeAuthError(w, http.StatusBadRequest, "bad_request", "current_password required")
		return model.Session{}, false
	}

	hash, err := h.store.GetUserPasswordHash(r.Context(), sess.UserID)
	switch {
	case errors.Is(err, storage.ErrUserNotFound):
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "no session")
		return model.Session{}, false
	case err != nil:
		slog.Error("auth: credential change hash lookup failed", "err", err, "user_id", sess.UserID)
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return model.Session{}, false
	}
	if hash == "" {
		writeAuthError(w, http.StatusForbidden, "no_local_password",
			"this account has no local password")
		return model.Session{}, false
	}
	if err := Verify(current, hash); err != nil {
		writeAuthError(w, http.StatusUnauthorized, "invalid_credentials", "current password is incorrect")
		return model.Session{}, false
	}
	return sess, true
}

// revokeOthers signs out every other device. Failures are logged, not
// surfaced: the credential change has already committed and a stale session
// cannot outlive its own ExpiresAt.
func (h *Handler) revokeOthers(r *http.Request, sess model.Session, reason RevokeReason) {
	n, err := h.sessions.RevokeOtherUserSessions(r.Context(), sess.UserID, sess.ID, reason)
	if err != nil {
		slog.Error("auth: credential change — revoke other sessions failed",
			"err", err, "user_id", sess.UserID, "reason", string(reason))
		return
	}
	slog.Info("auth: credential change — other sessions revoked",
		"user_id", sess.UserID, "count", n, "reason", string(reason))
}

// POST /v1/auth/change-password
func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	sess, ok := h.credentialSession(w, r, &req, func() string { return req.CurrentPassword })
	if !ok {
		return
	}
	if req.NewPassword == "" {
		writeAuthError(w, http.StatusBadRequest, "bad_request", "new_password required")
		return
	}
	if req.NewPassword == req.CurrentPassword {
		writeAuthError(w, http.StatusBadRequest, "same_password",
			"new password must differ from the current password")
		return
	}
	// Identity-aware screen (rejects passwords containing the user's own email
	// or display name), as on bootstrap and invite redemption. The lookup is
	// best-effort: on failure fall back to the length + breach checks rather
	// than blocking the change.
	var identity PolicyContext
	if _, email, name, err := h.store.LookupMembership(r.Context(), sess.OrganizationID, sess.UserID); err != nil {
		slog.Warn("auth: change password identity lookup failed", "err", err, "user_id", sess.UserID)
	} else {
		identity = PolicyContext{Email: email, Name: name}
	}
	if err := CheckPolicyWithIdentity(req.NewPassword, identity); err != nil {
		writeAuthError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}
	newHash, err := Hash(req.NewPassword)
	if err != nil {
		slog.Error("auth: change password hash failed", "err", err)
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	if err := h.store.UpdateUserPassword(r.Context(), sess.UserID, newHash); err != nil {
		slog.Error("auth: change password update failed", "err", err, "user_id", sess.UserID)
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	h.revokeOthers(r, sess, RevokeReasonPasswordChange)
	if h.auditFn != nil {
		h.auditFn(r.Context(), sess.OrganizationID, sess.UserID,
			model.AuditActionUserPasswordChanged, nil)
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /v1/auth/change-email
func (h *Handler) changeEmail(w http.ResponseWriter, r *http.Request) {
	var req changeEmailRequest
	sess, ok := h.credentialSession(w, r, &req, func() string { return req.CurrentPassword })
	if !ok {
		return
	}
	email := strings.TrimSpace(req.Email)
	if email == "" {
		writeAuthError(w, http.StatusBadRequest, "bad_request", "email required")
		return
	}
	if err := model.ValidateInvitableEmail(email); err != nil {
		writeAuthError(w, http.StatusBadRequest, "invalid_email", err.Error())
		return
	}
	oldEmail, err := h.store.UpdateUserEmail(r.Context(), sess.UserID, email)
	switch {
	case errors.Is(err, storage.ErrUserEmailExists):
		writeAuthError(w, http.StatusConflict, "email_taken", "that email is already registered")
		return
	case errors.Is(err, storage.ErrUserNotFound):
		writeAuthError(w, http.StatusUnauthorized, "unauthorized", "no session")
		return
	case err != nil:
		slog.Error("auth: change email update failed", "err", err, "user_id", sess.UserID)
		writeAuthError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	if oldEmail == email {
		// Unchanged: nothing to revoke or audit.
		writeJSON(w, http.StatusOK, map[string]any{"email": email})
		return
	}
	h.revokeOthers(r, sess, RevokeReasonEmailChange)
	if h.auditFn != nil {
		h.auditFn(r.Context(), sess.OrganizationID, sess.UserID,
			model.AuditActionUserEmailChanged,
			map[string]any{"old_email": oldEmail, "new_email": email})
	}
	writeJSON(w, http.StatusOK, map[string]any{"email": email})
}
