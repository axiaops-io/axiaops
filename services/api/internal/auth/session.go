package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/google/uuid"

	"axiaops.io/shared/model"
	"axiaops.io/shared/observability"
	"axiaops.io/shared/storage"
)

// SessionMinter / SessionValidator are the surface this package exports for
// handlers and middleware. Bundled into one struct because they share the
// Store and the cache; splitting would just multiply constructor params.

// Default knobs. The plan §4.5 documents these as env-overridable; the
// composition root in cmd/main.go reads the env and passes a Config in.
const (
	// DefaultSessionTTL — see SESSION_TTL_HOURS (default 24h).
	DefaultSessionTTL = 24 * time.Hour
	// DefaultSessionsPerUserCap — architect C2 (SESSIONS_PER_USER_CAP).
	// 0 disables the cap entirely.
	DefaultSessionsPerUserCap = 10
	// sessionTokenBytes is the entropy of the plaintext token before
	// base64url-encoding. 32 bytes → 256 bits, far above the 128-bit
	// floor for capability tokens.
	sessionTokenBytes = 32
)

// RevokeReason is the metric label fed into AuthSessionRevocationsTotal.
type RevokeReason string

const (
	RevokeReasonLogout            RevokeReason = "logout"
	RevokeReasonPasswordReset     RevokeReason = "password_reset"
	RevokeReasonAdminRevoke       RevokeReason = "admin_revoke"
	RevokeReasonCapExceeded       RevokeReason = "cap_exceeded"
	RevokeReasonEnforcementChange RevokeReason = "enforcement_change"
	RevokeReasonOrgSwitch         RevokeReason = "org_switch"
	RevokeReasonPasswordChange    RevokeReason = "password_change"
	RevokeReasonEmailChange       RevokeReason = "email_change"
)

// Config tunes the session manager. The composition root in cmd/main.go
// reads env vars (SESSION_TTL_HOURS, SESSIONS_PER_USER_CAP) and populates
// this struct; tests construct it directly.
//
// Field semantics:
//   - TTL: session lifetime. Zero falls back to DefaultSessionTTL (24h).
//   - SessionsPerUser: max concurrent live sessions per user.
//     Zero = unlimited (matches plan §4.5 — `SESSIONS_PER_USER_CAP=0` disables the cap).
//     There is no auto-default to 10 — the composition root MUST set this
//     explicitly (defaulting to DefaultSessionsPerUserCap when the env var
//     is absent). Don't confuse "zero means default" with "zero means
//     unlimited"; they're different here, so the composition root carries
//     the policy choice.
type Config struct {
	TTL             time.Duration
	SessionsPerUser int
	NowFunc         func() time.Time
}

// Manager is the session orchestrator: minting, validation (cache-aside),
// revocation. Constructed once at startup; safe for concurrent use.
type Manager struct {
	store storage.NativeAuthStore
	cache *SessionCache
	cfg   Config
}

// NewManager wires the dependencies. The cache may be nil — Manager will
// then degrade to PG-only reads (architect C4: cache is optional).
//
// Only TTL has a default here (matches DefaultSessionTTL). SessionsPerUser
// is passed through verbatim — see Config doc for why the policy choice
// belongs in the composition root.
func NewManager(store storage.NativeAuthStore, cache *SessionCache, cfg Config) *Manager {
	if cfg.TTL == 0 {
		cfg.TTL = DefaultSessionTTL
	}
	return &Manager{store: store, cache: cache, cfg: cfg}
}

func (m *Manager) now() time.Time {
	if m.cfg.NowFunc != nil {
		return m.cfg.NowFunc()
	}
	return time.Now().UTC()
}

// MintRequest carries the per-mint inputs that aren't part of Manager state.
type MintRequest struct {
	UserID         string
	OrganizationID string
	AuthMode       model.AuthMode
	IP             net.IP
	UserAgent      string // raw header; Manager hashes it
	// IDTokenEncrypted is the AES-256-GCM ciphertext (hex-encoded) of the
	// raw OIDC id_token captured at SSO callback time. Used downstream as
	// id_token_hint for RP-Initiated Logout. Empty for native sessions and
	// for SSO sessions where encryption fell through (logout falls back to
	// the 204 shape rather than 500-ing).
	IDTokenEncrypted string
}

// MintResult is what MintSession returns to the handler. The handler drops
// PlaintextToken into a Set-Cookie header via auth.SetSession; the rest
// goes into the JSON body / audit row.
type MintResult struct {
	Session        model.Session
	PlaintextToken string
	ExpiresAt      time.Time
}

// MintSession creates a new session row and returns the plaintext token to
// the handler. Steps:
//
//  1. Generate 32 bytes of CSPRNG entropy → base64url plaintext.
//  2. Hash → SHA-256 hex (matches sessions.session_token_hash).
//  3. INSERT sessions row + (cap > 0) revoke OLDEST excess peer sessions
//     in the SAME transaction (architect C2 / audit M-7). If the insert or
//     the cap revoke fails, the whole tx rolls back — partial state is
//     impossible. The just-inserted row is excluded from the revoke
//     candidate set so the newest session always wins the seat.
//  4. Cache the new session.
//  5. Evict any cache entries for the sessions revoked by the cap step
//     (post-commit — the PG state is now the source of truth and the
//     cache is opportunistically aligned).
//
// Behaviour change vs the prior shape (audit M-7, 2026-05-09): cap-
// enforcement failures previously logged at warn and returned success,
// leaving an over-cap leftover until the next login / 5-minute sweep.
// They now propagate to the caller as a MintSession error — the login
// handler 5xx's and the client retries. The cap is part of the
// documented guarantee, so transient breakage of that guarantee is
// preferable to silently violating it.
func (m *Manager) MintSession(ctx context.Context, in MintRequest) (MintResult, error) {
	if in.UserID == "" || in.OrganizationID == "" {
		return MintResult{}, errors.New("auth: mint session: user_id and organization_id required")
	}
	if in.AuthMode == "" {
		return MintResult{}, errors.New("auth: mint session: auth_mode required")
	}

	plaintext, err := mintTokenPlaintext()
	if err != nil {
		return MintResult{}, fmt.Errorf("auth: mint session: %w", err)
	}
	hash := HashToken(plaintext)
	now := m.now()
	expires := now.Add(m.cfg.TTL)

	s := model.Session{
		ID:               uuid.New().String(),
		UserID:           in.UserID,
		OrganizationID:   in.OrganizationID,
		AuthMode:         in.AuthMode,
		SessionTokenHash: hash,
		ExpiresAt:        expires,
		IP:               in.IP,
		UserAgentHash:    hashUserAgent(in.UserAgent),
		IDTokenEncrypted: in.IDTokenEncrypted,
	}
	saved, revokedHashes, err := m.store.CreateSessionEnforcingCap(ctx, s, m.cfg.SessionsPerUser)
	if err != nil {
		// Post-M-7: cap-enforcement failures propagate as login 5xx instead
		// of slog.Warn-and-return-success. Structured-log with the context
		// an operator needs to debug a sudden login-5xx spike — without
		// this, the caller stack only sees "auth: mint session: <pg error>".
		observability.LogError(ctx, err,
			"operation", "mint_session",
			"user_id", in.UserID,
			"organization_id", in.OrganizationID,
			"auth_mode", string(in.AuthMode),
			"sessions_per_user_cap", m.cfg.SessionsPerUser,
		)
		return MintResult{}, fmt.Errorf("auth: mint session: %w", err)
	}
	// LastSeenAt is only present after the DB stamps it; copy back for cache.
	s = saved

	if m.cache != nil {
		m.cache.Put(ctx, s, now)
		// Post-commit cache eviction for sessions the cap revoked. The PG
		// rows are already marked revoked_at — the cache is opportunistic
		// alignment; a stale entry that survives this Delete still fails
		// Live() on the next ValidateSession's cached re-check (architect
		// C4). DeleteMany swallows per-key errors internally.
		if len(revokedHashes) > 0 {
			m.cache.DeleteMany(ctx, revokedHashes)
		}
	}
	// Reflect the cap-driven revocations in the observability counter so
	// the dashboard shows the same `reason="cap_exceeded"` series the
	// old post-commit path emitted.
	if len(revokedHashes) > 0 {
		observability.Global.AuthSessionRevocationsTotal.
			WithLabelValues(string(RevokeReasonCapExceeded)).
			Add(float64(len(revokedHashes)))
	}

	return MintResult{
		Session:        s,
		PlaintextToken: plaintext,
		ExpiresAt:      expires,
	}, nil
}

// ValidateSession is the hot-path read invoked by the auth middleware. It
// is cache-aside: cache hit → re-check Live() and return; miss → SELECT PG,
// re-check Live(), populate cache, also TouchSessionLastSeen. last_seen_at
// is updated only on cache miss (architect N3 — write amplification check).
//
// Returns the Session on success. On any failure (not found, expired,
// revoked), returns storage.ErrSessionNotFound. Callers MUST treat all
// failures identically — never echo the internal reason to the client.
func (m *Manager) ValidateSession(ctx context.Context, plaintextToken string) (model.Session, error) {
	if plaintextToken == "" {
		return model.Session{}, storage.ErrSessionNotFound
	}
	hash := HashToken(plaintextToken)
	now := m.now()

	if m.cache != nil {
		if cached, err := m.cache.Get(ctx, hash); err == nil {
			if !cached.Live(now) {
				// The cached row is stale (revoked or expired between Put
				// and Get). Best-effort: drop the cache entry so the next
				// request takes the cold path. Don't try to re-fetch —
				// reading a known-dead session is the same as a miss.
				m.cache.Delete(ctx, hash)
				return model.Session{}, storage.ErrSessionNotFound
			}
			return cached, nil
		}
	}

	s, err := m.store.GetSessionByTokenHash(ctx, hash)
	if err != nil {
		return model.Session{}, err
	}
	if !s.Live(now) {
		return model.Session{}, storage.ErrSessionNotFound
	}

	// Cache-miss-only last_seen_at write (architect N3). The grain is
	// "every cache TTL" rather than "every request" — when REDIS_URL is
	// set this is a few minutes; with the in-memory cache it's per-pod.
	// Errors are logged but never fail the request.
	if err := m.store.TouchSessionLastSeen(ctx, s.ID); err != nil {
		slog.Warn("auth: touch last_seen_at failed", "err", err, "session_id", s.ID)
	}
	if m.cache != nil {
		// Update the in-memory copy so the cache write reflects the new
		// LastSeenAt (avoids a flicker where cache shows old timestamp).
		s.LastSeenAt = now
		m.cache.Put(ctx, s, now)
	}
	return s, nil
}

// RevokeSession revokes the session identified by sessionID and evicts any
// matching cache entry. Write-through invalidation: PG first, then cache.
// The PG write is the source of truth; if the cache delete fails, the
// next ValidateSession call falls through to PG and Live() rejects the
// already-revoked row.
func (m *Manager) RevokeSession(ctx context.Context, sessionID, tokenHash string, reason RevokeReason) error {
	if sessionID == "" {
		return errors.New("auth: revoke session: session_id required")
	}
	if err := m.store.RevokeSession(ctx, sessionID); err != nil {
		return fmt.Errorf("auth: revoke session: %w", err)
	}
	if m.cache != nil && tokenHash != "" {
		m.cache.Delete(ctx, tokenHash)
	}
	observability.Global.AuthSessionRevocationsTotal.WithLabelValues(string(reason)).Inc()
	return nil
}

// RotateSessionForOrg revokes the caller's current session and mints a new
// one bound to the target organization, in that order. Used by the
// /v1/auth/switch-org handler (Phase B1.5 slice 4) when a multi-org user
// flips between organizations they belong to.
//
// Ordering choice — revoke first, then mint:
//   - revoke succeeds, mint fails  → user is logged out, must re-auth.
//     Recoverable via /login.
//   - revoke fails                  → return error before any mint. Caller
//     keeps their current session.
//   - mint first, revoke second     → would briefly leave TWO live sessions
//     for the same user. Reject this ordering — it widens the window where
//     a stolen old token still authenticates.
//
// The plan calls this "single-tx revoke + mint." A literal DB transaction
// would require coupling the Manager to tx boundaries that today live in
// Store; the failure semantics above (worst case: user must re-auth) are
// the practical equivalent and avoid that coupling.
//
// Cache invalidation: the old session's token hash is deleted from the
// cache immediately after the PG revoke. The delete *minimises* the
// stale-hit window — between the PG UPDATE and the cache.Delete a
// parallel ValidateSession can still read the pre-revoke snapshot
// (RevokedAt was nil at Put time), see Live() return true, and
// authenticate with the old token. The fallback protection is that PG
// is the source of truth: as soon as the cache TTL expires (or is
// evicted), the next ValidateSession falls through to PG and the
// revoked row fails Live(). Window in production: a few microseconds.
// Plan §4.7.4 acceptance row 7.
//
// TOCTOU note: callers (handler.switchOrg) typically call
// ValidateSession first, then this. A concurrent revocation between
// those two calls is benign — store.RevokeSession's UPDATE on an
// already-revoked row is a no-op (no error), and we proceed to mint a
// fresh session for an already-authenticated user. Worst case: a user
// whose session was being revoked elsewhere (logout in another tab,
// admin revoke) gets a brand-new session bound to target. They were
// already logged in the moment switchOrg started; the rotation just
// rebinds their identity rather than terminating it.
//
// Records `axiaops_session_revocations_total{reason="org_switch"}` per
// plan §4.7.4 acceptance row 8 for every successful rotation.
// Delegates to m.RevokeSession so the cache + metric + error wrap
// logic stays in one place.
func (m *Manager) RotateSessionForOrg(ctx context.Context, currentSessionID, currentTokenHash string, mint MintRequest) (MintResult, error) {
	if currentSessionID == "" {
		return MintResult{}, errors.New("auth: rotate session: current session_id required")
	}
	if err := m.RevokeSession(ctx, currentSessionID, currentTokenHash, RevokeReasonOrgSwitch); err != nil {
		return MintResult{}, fmt.Errorf("auth: rotate session: %w", err)
	}
	return m.MintSession(ctx, mint)
}

// RevokeUserSessions revokes EVERY live session for userID and clears the
// cache for each. Used by password-reset, admin "log out everywhere",
// SESSIONS_PER_USER_CAP enforcement, and SSO enforcement-change flips.
//
// The cache eviction enumerates token hashes returned by
// store.RevokeUserSessions (architect C4: no scan/wildcard — the cache
// abstraction has no such operation, and inventing one would couple us to
// Redis-specific semantics).
func (m *Manager) RevokeUserSessions(ctx context.Context, userID string, reason RevokeReason) (int, error) {
	if userID == "" {
		return 0, errors.New("auth: revoke user sessions: user_id required")
	}
	hashes, err := m.store.RevokeUserSessions(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("auth: revoke user sessions: %w", err)
	}
	if m.cache != nil && len(hashes) > 0 {
		m.cache.DeleteMany(ctx, hashes)
	}
	if len(hashes) > 0 {
		observability.Global.AuthSessionRevocationsTotal.
			WithLabelValues(string(reason)).
			Add(float64(len(hashes)))
	}
	return len(hashes), nil
}

// RevokeOtherUserSessions revokes every live session of userID except
// keepSessionID (the caller's own) and evicts their cache entries. Used by
// self-service change-password / change-email: the caller stays signed in,
// every other device is signed out.
func (m *Manager) RevokeOtherUserSessions(ctx context.Context, userID, keepSessionID string, reason RevokeReason) (int, error) {
	if userID == "" {
		return 0, errors.New("auth: revoke other user sessions: user_id required")
	}
	hashes, err := m.store.RevokeOtherUserSessions(ctx, userID, keepSessionID)
	if err != nil {
		return 0, fmt.Errorf("auth: revoke other user sessions: %w", err)
	}
	if m.cache != nil && len(hashes) > 0 {
		m.cache.DeleteMany(ctx, hashes)
	}
	if len(hashes) > 0 {
		observability.Global.AuthSessionRevocationsTotal.
			WithLabelValues(string(reason)).
			Add(float64(len(hashes)))
	}
	return len(hashes), nil
}

// (Per-user cap enforcement moved into the storage layer for atomicity
// — see store.CreateSessionEnforcingCap. Audit M-7 closed the
// post-insert log-and-move-on path that this function used to host.
// `CountSessionsForUser` and `ListUserSessionTokenHashes` remain on the
// NativeAuthStore interface as observability hooks for the test harness
// and any future admin tool that wants a read-only peek.)

// mintTokenPlaintext generates a CSPRNG token. base64url is chosen so the
// value is cookie-safe without percent-encoding.
func mintTokenPlaintext() (string, error) {
	buf := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// hashUserAgent SHA-256s the User-Agent header into a hex string. Empty
// header → empty hash (sessions.user_agent_hash is nullable in spirit; we
// store empty string for absence). The hash is for forensics — operators
// can correlate "is this same client" without storing the raw UA.
func hashUserAgent(ua string) string {
	if ua == "" {
		return ""
	}
	return HashToken(ua)
}
