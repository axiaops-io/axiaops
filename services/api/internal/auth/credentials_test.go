package auth_test

import (
	"context"
	"net/http"
	"testing"

	"axiaops.io/api/internal/auth"
	"axiaops.io/shared/cache"
	"axiaops.io/shared/model"
)

const credTestPassword = "correct horse battery staple"

// secondSession mints an extra live session for the seeded user (a "second
// device") and returns its plaintext token.
func secondSession(t *testing.T, mgr *auth.Manager, store *fakeStore, email string) string {
	t.Helper()
	store.mu.Lock()
	orgID := store.memberships["u-"+email][0].OrganizationID
	store.mu.Unlock()
	mint, err := mgr.MintSession(context.Background(), auth.MintRequest{
		UserID: "u-" + email, OrganizationID: orgID, AuthMode: model.AuthModePassword,
	})
	if err != nil {
		t.Fatalf("mint second session: %v", err)
	}
	return mint.PlaintextToken
}

func TestChangePassword_Success_RevokesOthersKeepsCurrent(t *testing.T) {
	h, store, mgr, audit := newHandlerTestWithAudit(t)
	seedAccount(t, store, "alice@example.com", credTestPassword, 1)
	cookie := mintSessionCookie(t, h, store, "alice@example.com", 0)
	other := secondSession(t, mgr, store, "alice@example.com")

	w := postJSON(t, mux(h), "/v1/auth/change-password", map[string]string{
		"current_password": credTestPassword,
		"new_password":     "a brand new long passphrase 42",
	}, cookie)
	if w.Code != http.StatusNoContent {
		t.Fatalf("status = %d; want 204; body = %s", w.Code, w.Body.String())
	}

	hash, _ := store.GetUserPasswordHash(context.Background(), "u-alice@example.com")
	if err := auth.Verify("a brand new long passphrase 42", hash); err != nil {
		t.Errorf("new password not stored: %v", err)
	}
	if err := auth.Verify(credTestPassword, hash); err == nil {
		t.Error("old password still verifies")
	}
	if _, err := mgr.ValidateSession(context.Background(), cookie.Value); err != nil {
		t.Errorf("current session was revoked: %v", err)
	}
	if _, err := mgr.ValidateSession(context.Background(), other); err == nil {
		t.Error("other session still valid; want revoked")
	}
	evs := audit.get()
	if len(evs) != 1 || evs[0].Action != model.AuditActionUserPasswordChanged || evs[0].UserID != "u-alice@example.com" {
		t.Errorf("audit events = %+v; want one user_password_changed", evs)
	}
}

func TestChangePassword_Rejections(t *testing.T) {
	cases := []struct {
		name     string
		body     map[string]string
		wantCode int
		wantErr  string
	}{
		{"wrong current", map[string]string{"current_password": "nope nope nope nope", "new_password": "a brand new long passphrase 42"}, 401, "invalid_credentials"},
		{"missing current", map[string]string{"new_password": "a brand new long passphrase 42"}, 400, "bad_request"},
		{"missing new", map[string]string{"current_password": credTestPassword}, 400, "bad_request"},
		{"same password", map[string]string{"current_password": credTestPassword, "new_password": credTestPassword}, 400, "same_password"},
		{"weak password", map[string]string{"current_password": credTestPassword, "new_password": "short"}, 400, "weak_password"},
		{"contains own email", map[string]string{"current_password": credTestPassword, "new_password": "xx-alice@example.com-2026"}, 400, "weak_password"},
		{"contains own email local-part", map[string]string{"current_password": credTestPassword, "new_password": "My-Alice-passphrase-2026"}, 400, "weak_password"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, store, _, audit := newHandlerTestWithAudit(t)
			seedAccount(t, store, "alice@example.com", credTestPassword, 1)
			cookie := mintSessionCookie(t, h, store, "alice@example.com", 0)
			w := postJSON(t, mux(h), "/v1/auth/change-password", tc.body, cookie)
			if w.Code != tc.wantCode {
				t.Fatalf("status = %d; want %d; body = %s", w.Code, tc.wantCode, w.Body.String())
			}
			if got := mustDecode[map[string]any](t, w)["error"]; got != tc.wantErr {
				t.Errorf("error = %v; want %s", got, tc.wantErr)
			}
			if len(audit.get()) != 0 {
				t.Errorf("audit emitted on rejected change: %+v", audit.get())
			}
		})
	}
}

func TestChangePassword_NoCookie401(t *testing.T) {
	h, _, _ := newHandlerTest(t)
	w := postJSON(t, mux(h), "/v1/auth/change-password",
		map[string]string{"current_password": "x", "new_password": "y"}, nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d; want 401", w.Code)
	}
}

func TestChangeCredentials_SSOSessionForbidden(t *testing.T) {
	for _, path := range []string{"/v1/auth/change-password", "/v1/auth/change-email"} {
		t.Run(path, func(t *testing.T) {
			h, store, mgr := newHandlerTest(t)
			seedAccount(t, store, "alice@example.com", credTestPassword, 1)
			store.mu.Lock()
			orgID := store.memberships["u-alice@example.com"][0].OrganizationID
			store.mu.Unlock()
			mint, err := mgr.MintSession(context.Background(), auth.MintRequest{
				UserID: "u-alice@example.com", OrganizationID: orgID, AuthMode: model.AuthModeSSO,
			})
			if err != nil {
				t.Fatal(err)
			}
			cookie := &http.Cookie{Name: auth.SessionCookieName, Value: mint.PlaintextToken}
			w := postJSON(t, mux(h), path, map[string]string{
				"current_password": credTestPassword, "new_password": "a brand new long passphrase 42", "email": "new@example.com",
			}, cookie)
			if w.Code != http.StatusForbidden {
				t.Fatalf("status = %d; want 403; body = %s", w.Code, w.Body.String())
			}
			if got := mustDecode[map[string]any](t, w)["error"]; got != "sso_managed" {
				t.Errorf("error = %v; want sso_managed", got)
			}
		})
	}
}

func TestChangePassword_NoLocalPassword403(t *testing.T) {
	h, store, _ := newHandlerTest(t)
	seedAccount(t, store, "alice@example.com", credTestPassword, 1)
	cookie := mintSessionCookie(t, h, store, "alice@example.com", 0)
	store.mu.Lock()
	u := store.usersByID["u-alice@example.com"]
	u.PasswordHash = ""
	store.usersByID["u-alice@example.com"] = u
	store.mu.Unlock()
	w := postJSON(t, mux(h), "/v1/auth/change-password", map[string]string{
		"current_password": credTestPassword, "new_password": "a brand new long passphrase 42",
	}, cookie)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d; want 403; body = %s", w.Code, w.Body.String())
	}
}

func TestChangePassword_RateLimited(t *testing.T) {
	h, store, _ := newHandlerTest(t)
	seedAccount(t, store, "alice@example.com", credTestPassword, 1)
	cookie := mintSessionCookie(t, h, store, "alice@example.com", 0)
	mem := cache.New("")
	t.Cleanup(func() { _ = mem.Close() })
	h.WithLoginRateLimit(auth.NewLoginRateLimiter(mem).WithLimits(1, 1))

	body := map[string]string{"current_password": "wrong wrong wrong wrong", "new_password": "a brand new long passphrase 42"}
	if w := postJSON(t, mux(h), "/v1/auth/change-password", body, cookie); w.Code != http.StatusUnauthorized {
		t.Fatalf("first attempt status = %d; want 401", w.Code)
	}
	w := postJSON(t, mux(h), "/v1/auth/change-password", body, cookie)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second attempt status = %d; want 429", w.Code)
	}
	if w.Header().Get("Retry-After") == "" {
		t.Error("missing Retry-After header")
	}
}

func TestChangeEmail_Success(t *testing.T) {
	h, store, mgr, audit := newHandlerTestWithAudit(t)
	seedAccount(t, store, "alice@example.com", credTestPassword, 1)
	cookie := mintSessionCookie(t, h, store, "alice@example.com", 0)
	other := secondSession(t, mgr, store, "alice@example.com")

	w := postJSON(t, mux(h), "/v1/auth/change-email", map[string]string{
		"current_password": credTestPassword, "email": "  Alice.New@Example.com ",
	}, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; want 200; body = %s", w.Code, w.Body.String())
	}
	if got := mustDecode[map[string]any](t, w)["email"]; got != "Alice.New@Example.com" {
		t.Errorf("email = %v; want trimmed new address", got)
	}
	u, _, err := store.LookupUserByEmail(context.Background(), "alice.new@example.com")
	if err != nil || u.ID != "u-alice@example.com" {
		t.Errorf("lookup by new email: u=%+v err=%v", u, err)
	}
	if _, err := mgr.ValidateSession(context.Background(), cookie.Value); err != nil {
		t.Errorf("current session was revoked: %v", err)
	}
	if _, err := mgr.ValidateSession(context.Background(), other); err == nil {
		t.Error("other session still valid; want revoked")
	}
	evs := audit.get()
	if len(evs) != 1 || evs[0].Action != model.AuditActionUserEmailChanged {
		t.Fatalf("audit events = %+v; want one user_email_changed", evs)
	}
	if evs[0].Metadata["old_email"] != "alice@example.com" || evs[0].Metadata["new_email"] != "Alice.New@Example.com" {
		t.Errorf("audit metadata = %+v", evs[0].Metadata)
	}
}

func TestChangeEmail_Rejections(t *testing.T) {
	cases := []struct {
		name     string
		body     map[string]string
		wantCode int
		wantErr  string
	}{
		{"wrong password", map[string]string{"current_password": "nope nope nope nope", "email": "new@example.com"}, 401, "invalid_credentials"},
		{"missing email", map[string]string{"current_password": credTestPassword}, 400, "bad_request"},
		{"invalid email", map[string]string{"current_password": credTestPassword, "email": "not-an-email"}, 400, "invalid_email"},
		{"taken", map[string]string{"current_password": credTestPassword, "email": "BOB@example.com"}, 409, "email_taken"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, store, _, audit := newHandlerTestWithAudit(t)
			seedAccount(t, store, "alice@example.com", credTestPassword, 1)
			seedAccount(t, store, "bob@example.com", credTestPassword, 1)
			cookie := mintSessionCookie(t, h, store, "alice@example.com", 0)
			w := postJSON(t, mux(h), "/v1/auth/change-email", tc.body, cookie)
			if w.Code != tc.wantCode {
				t.Fatalf("status = %d; want %d; body = %s", w.Code, tc.wantCode, w.Body.String())
			}
			if got := mustDecode[map[string]any](t, w)["error"]; got != tc.wantErr {
				t.Errorf("error = %v; want %s", got, tc.wantErr)
			}
			if len(audit.get()) != 0 {
				t.Errorf("audit emitted on rejected change: %+v", audit.get())
			}
		})
	}
}

func TestChangeEmail_UnchangedIsNoOp(t *testing.T) {
	h, store, mgr, audit := newHandlerTestWithAudit(t)
	seedAccount(t, store, "alice@example.com", credTestPassword, 1)
	cookie := mintSessionCookie(t, h, store, "alice@example.com", 0)
	other := secondSession(t, mgr, store, "alice@example.com")
	w := postJSON(t, mux(h), "/v1/auth/change-email", map[string]string{
		"current_password": credTestPassword, "email": "alice@example.com",
	}, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; want 200; body = %s", w.Code, w.Body.String())
	}
	if _, err := mgr.ValidateSession(context.Background(), other); err != nil {
		t.Errorf("no-op change revoked another session: %v", err)
	}
	if len(audit.get()) != 0 {
		t.Errorf("audit emitted for unchanged email: %+v", audit.get())
	}
}
