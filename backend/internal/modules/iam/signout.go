package iam

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	iamcontract "github.com/tesserix/helivanta/internal/modules/iam/contract"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/platform/requestid"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/audit"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

type revocationHandlers struct {
	db      *tenantdb.DB
	bus     *events.Bus
	checker *RevocationChecker
	roles   platform.RoleLister
	// sessions ends the Zitadel session sign-out leaves behind (#915 D4).
	sessions ZitadelSessionEnder
}

// SignOutIdleTolerance is the one authn.IdleTolerantRoute the /v1 chain
// mounts (bootstrap.V1Chain): idle teardown must still be able to sign out,
// or its Zitadel session survives (#915). See authn.IdleTolerantRoute for
// why that can only end access, never grant it.
var SignOutIdleTolerance = authn.IdleTolerantRoute(http.MethodPost, "/v1/iam/me/sign-out")

const (
	// sessionEndedCookie tells /login a session just ended here, so it shows
	// the landing and its wording instead of starting a sign-in (#915 spec
	// D5, #847). Read and cleared by the shell's /login.
	sessionEndedCookie = "helivanta_ended"
	sessionEndedMaxAge = 5 * 60
)

// signOut ends every session for the calling subject, on every device, or
// with ?scope=session only the calling session (idle teardown, #848 D6).
//
// Helivanta session tokens carry no session identifier, so revocation is
// necessarily by subject — see the design spec's D5 (the #838 Zitadel
// design; the original decision predates it under GIP but the reasoning
// is unchanged: neither identity provider's token format is asked to
// carry one). That is the correct answer for the shared-workstation case
// that motivates this work: a ward terminal's previous user must not be
// recoverable.
func (h *revocationHandlers) signOut(c *gin.Context) {
	p, ok := authn.PrincipalFrom(c)
	if !ok {
		respond.Unauthenticated(c, "missing principal")
		return
	}
	ended := "signed_out"
	switch c.Query("scope") {
	case "":
		if err := h.revoke(c.Request.Context(), p.Subject, time.Now().UTC(), "sign_out", p.Subject); err != nil {
			respond.InternalErr(c, err, "could not sign out")
			return
		}
		audit.Log(c.Request.Context(), requestid.Logger(c), slog.LevelInfo, "auth.session.signed_out", "signed out",
			"subject", p.Subject, "tenant_id", p.TenantID)
	case "session":
		// Idle teardown (#848 D6): only this session ends, so no watermark;
		// the person's other sessions stay valid. The idle token itself is
		// already refused everywhere but here by its own deadline, and this
		// mode only does less than a sign-out, so a caller choosing it can
		// never gain access by it.
		ended = "idle"
		audit.Log(c.Request.Context(), requestid.Logger(c), slog.LevelInfo, "auth.session.ended", "session ended",
			"subject", p.Subject, "tenant_id", p.TenantID, "scope", "session")
	default:
		respond.Error(c, http.StatusBadRequest, "invalid_request", "unknown sign-out scope")
		return
	}
	h.endZitadelSession(c, p)
	authn.ClearAccountDiscovery(c)
	authn.ClearPasswordRecovery(c)
	// For a direct caller. The shell's POST /logout calls this route server
	// to server and drops this Set-Cookie; it sets the browser's own.
	http.SetCookie(c.Writer, &http.Cookie{
		Name: sessionEndedCookie, Value: ended, Path: "/login", MaxAge: sessionEndedMaxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
	respond.OK(c, gin.H{"signed_out": true})
}

// endZitadelSession deletes the Zitadel session this Helivanta session
// recorded (#915 spec D4). It runs after the watermark commits and never
// fails the sign-out: the watermark is what refuses the next request (#781),
// and every interactive start sends prompt=login and refuses an auth_time
// from before it, so a surviving Zitadel session cannot sign the next person
// in. A delete that fails is logged at error level, so one that never works
// is visible rather than silently leaving sessions alive.
func (h *revocationHandlers) endZitadelSession(c *gin.Context, p authn.Principal) {
	log := requestid.Logger(c)
	ctx := c.Request.Context()
	if p.ZitadelSessionID == "" {
		// Minted before the server-side handshake, or by POST /v1/auth/login
		// from an id_token without `sid`: there is no session id to end.
		log.WarnContext(ctx, "sign-out: no zitadel session recorded, delete skipped", "subject", p.Subject)
		return
	}
	if h.sessions == nil {
		log.ErrorContext(ctx, "sign-out: zitadel session not ended, no session ender wired", "subject", p.Subject)
		return
	}
	if err := h.sessions.EndZitadelSession(ctx, p.ZitadelSessionID); err != nil {
		// Subject and stage only: the error names the request path, which
		// carries the Zitadel session id.
		log.ErrorContext(ctx, "sign-out: zitadel session not ended", "subject", p.Subject, "stage", "zitadel_session_delete")
	}
}

// adminRevoke lets a tenant admin cut off a compromised account
// immediately.
//
// The target must be a member of the acting admin's tenant. Without
// that gate any tenant admin could revoke any subject on the platform.
// A non-member is answered 404, this codebase's cross-tenant answer —
// 403 would confirm the subject exists somewhere.
//
// The effect is nonetheless cross-tenant by construction: a credential
// is global, so revoking it ends that subject's sessions everywhere.
// That is deliberate — forcing a hospital to leave a known-compromised
// credential alive elsewhere would be worse — and it is why every
// revoke is logged with actor, target and tenant.
func (h *revocationHandlers) adminRevoke(c *gin.Context) {
	p, _, ok := authn.ExpectedTenantPrincipal(c)
	if !ok {
		return
	}
	target := c.Param("subject")

	bindings, err := h.roles.ListRoles(c.Request.Context(), target)
	if err != nil {
		respondRolesUnavailable(c, err)
		return
	}
	if !hasBindingForTenant(bindings, p.TenantID) {
		respond.NotFound(c, "subject")
		return
	}
	if err := h.revokeCurrentMember(c.Request.Context(), p, target); err != nil {
		if errors.Is(err, authz.ErrScopedCredentialRevoked) {
			respond.Error(c, http.StatusUnauthorized, "credential_revoked", "sign in again to continue")
			return
		}
		if errors.Is(err, errRevocationActorNotAdmin) {
			respond.Forbidden(c, "current administrator membership required")
			return
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			respond.NotFound(c, "subject")
			return
		}
		if errors.Is(err, errRevocationScopeUnavailable) {
			respondRolesUnavailable(c, err)
			return
		}
		respond.InternalErr(c, err, "could not revoke credentials")
		return
	}
	audit.Log(c.Request.Context(), requestid.Logger(c), slog.LevelWarn, "auth.credentials.revoked", "credentials revoked by administrator",
		"target_subject", target, "actor_subject", p.Subject, "tenant_id", p.TenantID,
		"cross_tenant_effect", "the target's sessions end in every tenant, not only this one")
	respond.OK(c, gin.H{"revoked": true, "subject": target})
}

// revoke writes the watermark and publishes the invalidation in ONE
// transaction. Splitting them would allow a watermark that propagates
// only at TTL, or an invalidation for a revocation that never happened.
//
// This is the WHOLE of revocation, post-#838: the Helivanta watermark is
// authoritative and there is no separate upstream call to make. Helivanta
// stores no USER credential to revoke — no ID token, no access token and,
// deliberately, no refresh token (spec D4a, as amended by #916). Renewal
// is now a server-side operation (POST /v1/auth/renew, renew.go) that
// re-mints from the caller's own Helivanta cookie and asks Zitadel only a
// read-only question about the subject's state, on the instance-level
// login-client PAT — never a stored per-user token. So unlike the old
// GIP-backed design there is still nothing left to "tell" after the
// commit. A subject whose watermark
// moves is refused by authn.Middleware on their very next request,
// regardless of what Zitadel still believes.
func (h *revocationHandlers) revoke(ctx context.Context, subject string, at time.Time, reason, actor string) error {
	err := h.db.WithSystem(ctx, func(tx *gorm.DB) error {
		return h.writeRevocation(tx, subject, at, reason, actor)
	})
	if err != nil {
		return err
	}
	// Drop our own entry immediately rather than waiting for our own
	// broadcast: the replica that served this request should never serve
	// the revoked credential again, not even for one more request.
	h.checker.Invalidate(subject)
	return nil
}

func (h *revocationHandlers) writeRevocation(tx *gorm.DB, subject string, at time.Time, reason, actor string) error {
	if err := h.checker.RevokeTx(tx, subject, at, reason, actor); err != nil {
		return err
	}
	data, err := json.Marshal(iamcontract.CredentialRevokedData{Subject: subject})
	if err != nil {
		return err
	}
	// TenantID is deliberately left empty: a revocation is
	// subject-scoped, not tenant-scoped (spec D3) — it ends every
	// session for this subject in every tenant. events.Event.TenantID
	// is not required to be set; the bus only uses it, when present
	// and a valid UUID, to scope the consuming transaction's RLS GUC
	// (pkg/events/bus.go), which this event has no need of because
	// iam_credential_revocations carries no tenant_id at all.
	return h.bus.Publish(tx, iamcontract.SubjectCredentialRevoked, events.Event{
		Type: "CredentialRevoked", Version: 1, Data: data,
	})
}
