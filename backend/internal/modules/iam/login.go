package iam

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/helivanta/internal/modules/iam/loginclient"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/platform/requestid"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/audit"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/ratelimit"
	"github.com/tesserix/helivanta/pkg/session"
	"github.com/tesserix/onboarding-service/api/customercontract"
)

// noAccessibleTenantMessage is POST /v1/auth/renew's refusal (renew.go),
// byte-for-byte the same whether the subject has never held a role in
// Helivanta, once held one and lost it, or no longer belongs to the
// session's tenant: OpenFGA's ListRoles is the one signal, and it cannot
// tell those apart, so the answer must not either. The sign-in decision
// below refuses the same cases with the stage "no_accessible_tenant",
// which the callback answers like every other refusal.
//
// The status code is 404, not 403 (#838 Task 5, docs/standards/backend.md:
// "404, never 403 ... 403 would confirm the subject exists somewhere"): a
// 403 for one case and a 404 for another would leak through the status
// what the body hides.
const noAccessibleTenantMessage = "no accessible hospital for this account"

// MFARecoveryAdmitter verifies a signed native session with the credential owner.
type MFARecoveryAdmitter interface {
	AdmitStaffMFASession(context.Context, customercontract.StaffMFAAdmissionInput) (customercontract.StaffMFAAdmissionReceipt, error)
}

// LoginHandlers holds the sign-in decision (issueSession) the server-side
// OIDC callback runs once it has verified Zitadel's id_token (#915 spec
// D1): resolve tenant membership from OpenFGA, check the native credential
// evidence, and mint a Helivanta session. It runs before any Helivanta
// session exists, so neither authn.Middleware nor authz.RequireMembership
// can gate it: membership is exactly what it determines. Its HTTP surface
// is OIDCHandshakeHandlers.Callback; the browser-era POST /v1/auth/login
// that also ran it took an id_token in its body and was removed in #915
// slice 4.
type LoginHandlers struct {
	verifier          authn.TokenVerifier
	roles             platform.RoleLister
	signer            *session.Signer
	currentIdentity   UserStateChecker
	recoveryAdmission MFARecoveryAdmitter
	// sessions verifies the caller's EXISTING Helivanta session cookie, if it
	// sent one. It is not an authentication gate — sign-in has no
	// session to authenticate — it is how issueSession tells a re-sign-in
	// apart from a genuine sign-in, which is the whole of spec D3. See
	// idleDeadlineFor.
	sessions *session.Verifier
	ttl      time.Duration
	// idleTimeout is cfg.IdleTimeout, the window a GENUINELY NEW login
	// opens. It is deliberately not read anywhere on the renewal path:
	// renewal carries the deadline it already had (D3).
	idleTimeout time.Duration
	// now is the clock idleDeadlineFor reads, time.Now in production.
	//
	// It exists for ONE reason, and it is not general testability: the D3
	// regression test has to observe a renewal that happens LATER than the
	// login it renews. idle_deadline travels as a Unix timestamp, so a
	// test that logs in and renews within the same wall-clock second
	// computes the identical "now + IdleTimeout" for both — and therefore
	// PASSES against an implementation that resets the deadline on every
	// renewal, which is precisely the bug it exists to catch. That was
	// observed, not theorised (see the task report for #848 Task 3): the
	// first version of this handler was mutated to reset unconditionally
	// and the test still went green. A sleep would work and would make the
	// suite slower and flakier for no gain; an injectable clock makes the
	// test deterministic and the assertion real.
	now func() time.Time
	// secureCookie mirrors the `secure` cookie flag apps/shell's
	// app/api/session/route.ts used to set (secure only outside
	// development) — see this field's use in issueSession for the exact
	// mapping. The API now sets this cookie itself (spec D1: Helivanta mints
	// its own session, and it is the only thing holding the signing
	// key), where the shell used to.
	secureCookie bool
	// limiter and limit are #841's per-subject sign-in budget, keyed on
	// the verified Zitadel subject — see issueSession's own comment on
	// exactly where the check runs and why. limiter may be nil (see its
	// fail-open comment at the check itself);
	// docs/superpowers/specs/2026-08-16-login-rate-limit-design.md is
	// the full design.
	limiter ratelimit.Limiter
	limit   ratelimit.Rule
}

// LoginDeps are LoginHandlers' dependencies, passed as a struct rather than a
// positional argument list.
//
// That is not a style preference. #848 added a SECOND time.Duration
// (IdleTimeout) beside the existing TTL, and the two default to the same
// value — 15 minutes — for entirely unrelated reasons (config.go's
// IdleTimeout doc comment). Positionally, transposing them compiles,
// passes every test, and silently couples the two clocks spec D3 requires
// to stay independent: exactly the class of mistake this codebase asks to
// be made unrepresentable rather than remembered
// (docs/standards/engineering-principles.md — "compile error > boot
// failure > CI failure > documented convention"). Named fields make the
// transposition impossible to write.
type LoginDeps struct {
	// Zitadel authenticates the caller (pkg/authn.NewZitadelVerifier —
	// the SAME verifier instance #838 Task 3 built, reused rather than
	// duplicated).
	Zitadel authn.TokenVerifier
	// Roles resolves tenant membership from OpenFGA exactly the way
	// meHandlers.tenants does (see roles' doc comment on Deps.Roles).
	Roles platform.RoleLister
	// Signer mints the Helivanta session itself.
	Signer *session.Signer
	// Sessions verifies the caller's existing session cookie — the
	// renewal-vs-login discriminator (spec D3, see idleDeadlineFor).
	// issueSession refuses to mint without it rather than defaulting to "treat
	// everything as a genuine login", which would reset the idle deadline
	// on every renewal and disable the timeout entirely.
	Sessions *session.Verifier
	// CurrentIdentity supplies native credential-change evidence for the chosen tenant.
	CurrentIdentity   UserStateChecker
	RecoveryAdmission MFARecoveryAdmitter
	// TTL is this token's own lifetime (cfg.SessionTTL).
	TTL time.Duration
	// IdleTimeout is the window a genuinely new login opens
	// (cfg.IdleTimeout). NEVER applied to a renewal.
	IdleTimeout time.Duration
	// SecureCookie is threaded from config rather than decided here, so
	// this file has no direct environment dependency to get wrong.
	SecureCookie bool
	// Limiter is the SAME ratelimit.Limiter instance cmd/api/main.go
	// builds for bootstrap.V1Chain — reused, not duplicated, per #841 —
	// and Limit is bootstrap.LoginRateLimitRule(cfg).
	Limiter ratelimit.Limiter
	Limit   ratelimit.Rule
	// Now is the clock, defaulting to time.Now when nil. Production
	// leaves it unset; see LoginHandlers.now for the one reason it is
	// injectable at all.
	Now func() time.Time
}

// NewLoginHandlers wires the sign-in decision's dependencies. See LoginDeps for what
// each one is and why the parameter is a struct.
func NewLoginHandlers(d LoginDeps) *LoginHandlers {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	return &LoginHandlers{
		now:               now,
		verifier:          d.Zitadel,
		roles:             d.Roles,
		signer:            d.Signer,
		sessions:          d.Sessions,
		currentIdentity:   d.CurrentIdentity,
		recoveryAdmission: d.RecoveryAdmission,
		ttl:               d.TTL,
		idleTimeout:       d.IdleTimeout,
		secureCookie:      d.SecureCookie,
		limiter:           d.Limiter,
		limit:             d.Limit,
	}
}

// loginRefusal is why issueSession minted nothing. stage is a fixed word
// for logs (never a token or identity); the callback answers every stage
// with the same start-again redirect (#915 spec D1).
type loginRefusal struct{ stage string }

func refuse(stage string) *loginRefusal { return &loginRefusal{stage: stage} }

// issueSession is the sign-in decision for an already-verified Zitadel
// principal, run by the server-side OIDC callback (#915 spec D1).
// requestedTenant is "" to take the subject's first binding, or the tenant
// the handshake pinned. On success the session cookie is set, the
// discovery and recovery cookies cleared and the issuance audited; the
// caller writes only its own answer.
func (h *LoginHandlers) issueSession(c *gin.Context, principal authn.Principal, requestedTenant string) *loginRefusal {
	// #841: the budget sits HERE — after Verify succeeded (there is no
	// subject to key on before it) and before ListRoles (the OpenFGA
	// call every tenant's login traffic shares; refusing after it would
	// let a flood exhaust OpenFGA before anything was refused, the exact
	// mistake #689's TestThrottledRequestMakesNoOpenFGACall exists to
	// catch for the /v1 chain — TestLoginThrottledMakesNoRolesListCall is
	// sign-in's equivalent). Keyed "login:"+subject, deliberately
	// NOT the plain "subject:"+subject bucket ratelimit.Middleware's
	// Principal rule reads: sharing it would let logging in drain the
	// budget every other authenticated route reads from, and vice versa.
	//
	// A nil limiter fails OPEN (admits, warns) rather than refusing to
	// mint a session: per
	// docs/standards/engineering-principles.md §3, this is a capacity
	// control, and a limiter that cannot decide must not take sign-in
	// down for a hospital — denying every login here would time out
	// every open tab's renewal within one SessionTTL, a worse outage than
	// the flood this budget exists to bound.
	// TestLoginAdmitsWhenLimiterUnavailable pins this direction; see
	// design spec D3 for why there is currently no other "cannot decide"
	// path (pkg/ratelimit.Memory.Allow has no error return).
	if h.limiter != nil {
		if d := h.limiter.Allow("login:"+principal.Subject, h.limit, time.Now()); !d.Allowed {
			slog.WarnContext(c.Request.Context(), "login rate limited",
				"subject", principal.Subject, "retry_after_ms", d.RetryAfter.Milliseconds())
			return refuse("rate_limited")
		}
	} else {
		requestid.Logger(c).WarnContext(c.Request.Context(), "login: rate limiter unavailable, admitting (fail open)")
	}

	bindings, err := h.roles.ListRoles(c.Request.Context(), principal.Subject)
	if err != nil {
		requestid.Logger(c).ErrorContext(c.Request.Context(), "login: list roles failed", "err", err)
		return refuse("authz_unavailable")
	}
	if len(bindings) == 0 {
		return refuse("no_accessible_tenant")
	}

	// Default to the first binding's tenant — ListRoles returns bindings
	// sorted by tenant then role, so this is deterministic across calls
	// for the same subject/binding-set, not an arbitrary map-iteration
	// pick. A caller that already knows which tenant it wants (returning
	// from a previous /v1/iam/me/tenants call, say) may name it
	// explicitly; hasBindingForTenant is the SAME membership check
	// switchTenant uses, reused rather than re-implemented, and its
	// failure is folded into the identical noAccessibleTenantMessage so
	// naming a tenant the caller does not belong to discloses nothing
	// beyond "not this session".
	tenantID := bindings[0].TenantID
	if requestedTenant != "" {
		if !hasBindingForTenant(bindings, requestedTenant) {
			return refuse("no_accessible_tenant")
		}
		tenantID = requestedTenant
	}

	// Fail closed with no session verifier: without it this handler
	// cannot tell a renewal from a genuine login (idleDeadlineFor), so
	// every renewal would be treated as a genuine one and re-open a full
	// idle window — an untouched tab would renew itself forever and the
	// #848 timeout would never fire, while everything looked healthy.
	// The unwired-dependency case is a deployment mistake, and the same
	// direction meHandlers.switchTenant takes for a nil signer: refuse to
	// issue, rather than issue something whose security property is
	// silently absent.
	if h.sessions == nil {
		requestid.Logger(c).ErrorContext(c.Request.Context(),
			"login: no session verifier configured; refusing to mint")
		return refuse("session_unavailable")
	}
	if h.currentIdentity == nil {
		return refuse("identity_unavailable")
	}
	generation, credential, err := h.loginCredential(c.Request.Context(), principal, tenantID)
	var current bool
	if err == nil {
		current, err = credentialIsCurrent(credential, principal.AuthTime, generation)
	}
	if err == nil {
		err = c.Request.Context().Err()
	}
	if err != nil {
		if errors.Is(err, loginclient.ErrBadCredentials) {
			return refuse("credential_not_current")
		}
		requestid.Logger(c).ErrorContext(c.Request.Context(), "login: current credential evidence unavailable", "err", err)
		return refuse("identity_unavailable")
	}
	if !current {
		return refuse("credential_not_current")
	}
	principal.RecoveryGeneration = generation

	// Native I/O must not allow a membership revoked during that read to mint.
	bindings, err = h.roles.ListRoles(c.Request.Context(), principal.Subject)
	if err == nil {
		err = c.Request.Context().Err()
	}
	if err != nil {
		return refuse("authz_unavailable")
	}
	if !hasBindingForTenant(bindings, tenantID) {
		return refuse("no_accessible_tenant")
	}

	// authTime is principal.AuthTime — Zitadel's auth_time, verified and
	// parsed by h.verifier, NEVER time.Now(). See session.Signer.Mint's
	// doc comment and spec D2: resetting it here would launder this
	// login into a fresh authentication no different from a genuine one,
	// which is exactly what would let a re-mint walk through a
	// revocation watermark set between the original Zitadel
	// authentication and this call.
	//
	// idleDeadline is likewise NOT unconditionally time.Now() +
	// IdleTimeout — see idleDeadlineFor, which is the whole of spec D3.
	now := h.now()
	token, err := h.signer.Mint(principal.Subject, tenantID, principal.AuthTime,
		h.idleDeadlineFor(c, principal, now), principal.RecoveryGeneration, principal.NativeSessionID)
	if err != nil {
		requestid.Logger(c).ErrorContext(c.Request.Context(), "login: mint session failed", "err", err)
		return refuse("session_unavailable")
	}

	// httpOnly and sameSite=Lax are unchanged from what
	// apps/shell/app/api/session/route.ts used to set on this same
	// cookie name (authn.SessionCookie) before the API minted sessions;
	// secure now comes from config (h.secureCookie) rather than a
	// NODE_ENV check, but resolves the same way — true outside
	// development. The cookie's value changes from a raw Zitadel ID
	// token to a Helivanta session token, and it is now the API, not the
	// Next.js shell, that sets it: Helivanta is the only thing holding the
	// signing key (spec D1), so minting and cookie-setting belong in the
	// same place.
	c.SetSameSite(http.SameSiteLaxMode)
	authn.ClearAccountDiscovery(c)
	authn.ClearPasswordRecovery(c)
	c.SetCookie(authn.SessionCookie, token, int(h.ttl.Seconds()), "/", "", h.secureCookie, true)
	audit.Log(c.Request.Context(), requestid.Logger(c), slog.LevelInfo, "auth.session.issued", "session issued",
		"subject", principal.Subject, "tenant_id", tenantID)
	return nil
}

// idleDeadlineFor decides the idle_deadline this mint carries. It is the
// load-bearing decision of #848 — spec D3, "the single most important
// rule in this spec, and the one most likely to be got wrong, because
// everything looks like it works when it is broken".
//
// Review Round 1 note (#916 Task 2): this was briefly split into a
// package-level resolveIdleDeadline so POST /v1/auth/renew could reuse
// it. That reuse was reverted — renew.go carries idle_deadline forward
// from the ALREADY-VERIFIED authn.Principal (p.IdleDeadline) instead,
// because this function's job is discriminating a genuine login from a
// renewal by comparing a FRESH Zitadel principal against an OLD cookie,
// a distinction POST /v1/auth/renew never has (it never sees a fresh IdP
// credential at all) — see renewalHandlers.renew's own comment. Back to
// a method with a single caller, LoginHandlers.issueSession.
//
// THE PROBLEM. Silent renewal no longer runs through here (#916 moved
// it to POST /v1/auth/renew, renew.go), but the discriminator below is
// NOT dead code, and deleting it as such would silently reintroduce
// #848's own threat model.
//
// The live reason: a sign-in can complete while an OLD Helivanta
// session cookie is still valid. A clinician who navigates to /login
// again completes the OIDC flow, and should Zitadel answer it from a
// session that is STILL LIVE, it returns the ORIGINAL auth_time (the same
// property the #781 revocation watermark relies on; see
// authn.Principal.AuthTime). Nobody typed a credential. If that sign-in
// minted idle_deadline = now + IdleTimeout, the idle clock would reset
// on a re-login where no human authenticated, and the #848 timeout could
// be pushed out indefinitely by reloading a page — at a shared ward
// terminal, where the previous clinician has walked away, that is
// precisely the harm #848 exists to prevent. The callback's own
// auth_time-versus-start check (#915) refuses most such sign-ins first;
// this stays as the second, independent control.
//
// THE DISCRIMINATOR is the caller's own existing Helivanta session cookie
// (path "/", SameSite=Lax, so the browser attaches it to the callback's
// top-level navigation from Zitadel). That cookie already holds
// the deadline the previous session is running against. So:
//
//   - cookie present, genuine, and this same subject's, with no newer
//     authentication behind this request  ⇒  NOBODY NEW AUTHENTICATED.
//     Carry its idle_deadline forward UNCHANGED.
//   - anything else  ⇒  GENUINE NEW LOGIN. now + IdleTimeout.
//
// Carrying forward can only ever keep or SHORTEN the window, never
// extend it: every deadline this system writes is minted as
// now + IdleTimeout at a genuine login (or at the activity endpoint,
// spec D4), so a carried value is by construction never later than the
// fresh one it replaces. There is therefore nothing here for a caller to
// abuse by presenting a cookie.
//
// THE THREE WAYS OUT of the carry branch, each deliberate:
//
//  1. No cookie, or one that does not verify. Nothing to carry.
//
//  2. The cookie's subject is not the subject Zitadel just verified. A
//     DIFFERENT human is signing in at a terminal where the previous one
//     never signed out — precisely the scenario in the issue. They get
//     their own full window; inheriting a stranger's remaining seconds
//     would sign them out mid-consultation. This can only ever WIDEN the
//     window for someone who has genuinely just authenticated as another
//     person, so it is not a way to extend one's own session.
//
//  3. principal.AuthTime is strictly after the session's auth_time — the
//     human has authenticated against Zitadel AGAIN since this session
//     was minted. That is a person standing at the keyboard, so a fresh
//     window is correct. An exchange completed against a still-live
//     Zitadel SSO session cannot reach this branch: Zitadel returns the
//     ORIGINAL auth_time on a silent re-authorization (the same property
//     the #781 revocation watermark relies on, see
//     authn.Principal.AuthTime), so its auth_time EQUALS the one already
//     in the session. Equality carries — the conservative
//     direction, mirroring the watermark check's own "not-after"
//     reasoning: within one second of clock granularity the two cases are
//     ambiguous, and the safe reading of an ambiguous renewal is that no
//     human was involved.
//
// WHY AN ALREADY-LAPSED DEADLINE IS CARRIED, NOT REFRESHED. This is the
// one place this implementation is deliberately stricter than the task
// brief, which expected a lapsed session to fall through to the
// genuine-login branch. It must not, and the reason is the same failure
// D3 exists to prevent, one layer down: a lapsed session's tab can still
// return through sign-in (a reload, a restored tab, a sign-in completed
// against a live Zitadel SSO cookie), and if a
// lapsed deadline earned a fresh window the session would simply
// resurrect itself with no human present — dead, then alive again, for
// as long as the browser keeps coming back. So a
// lapsed deadline is carried through verbatim and the re-minted session
// stays refused by authn.Middleware. session.Signer.Mint accepts a past
// deadline for exactly this reason (see its doc comment): the middleware
// stays the single place that decides "idle-expired". A human genuinely
// signing back in after a timeout still gets a fresh window — through
// case 3 above, on the strength of their new Zitadel authentication,
// which is the fact that actually means "someone is here".
//
// AN EXPIRED COOKIE STILL DECIDES (#859). A machine that stopped renewing
// for longer than SessionTTL (suspended, asleep) holds a cookie whose exp
// has lapsed. Verify refuses it, so an earlier version read nothing,
// took case 1, and handed a woken machine a fresh window with no human
// present. The cookie is therefore read with session.Verifier.
// RenewalEvidence, which judges everything Verify judges except expiry
// and returns no tenant, so it cannot become an authentication result;
// internal/archtest pins this file as its only caller. A woken machine
// carries its old, lapsed deadline and authn.Middleware refuses the
// re-minted session; whoever then signs in does so with a new Zitadel
// authentication and gets a fresh window through case 3.
func (h *LoginHandlers) idleDeadlineFor(c *gin.Context, principal authn.Principal, now time.Time) time.Time {
	fresh := now.Add(h.idleTimeout)

	raw, err := c.Cookie(authn.SessionCookie)
	if err != nil || raw == "" {
		return fresh
	}
	// RenewalEvidence, not Verify — see this function's doc comment, #859.
	claims, err := h.sessions.RenewalEvidence(raw)
	if err != nil {
		// Not logged at error level and never surfaced to the caller: an
		// unverifiable cookie on a login request is ordinary (a session
		// from a rotated key, a stale cookie after a redeploy), and the
		// request is about to succeed or fail on its own merits anyway.
		return fresh
	}
	if claims.Subject != principal.Subject || claims.RecoveryGeneration != principal.RecoveryGeneration {
		return fresh
	}
	if principal.AuthTime.After(claims.AuthTime) {
		return fresh
	}
	return claims.IdleDeadline
}

// respondNoAccessibleTenant is the one refusal shape both "no bindings
// anywhere" and "named a tenant not in the bindings" collapse to — see
// noAccessibleTenantMessage's doc comment for why the status code, not
// just the body, must not distinguish the two. respond.NotFound is not
// used directly because it appends " not found" to a resource name,
// which would either name the tenant (disclosing it exists) or read
// oddly for the no-bindings-at-all case; this keeps the exact fixed
// message instead.
func respondNoAccessibleTenant(c *gin.Context) {
	respond.Error(c, http.StatusNotFound, "not_found", noAccessibleTenantMessage)
}
