package customeronboarding

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tesserix/helivanta/internal/platform/requestid"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/ratelimit"
	"github.com/tesserix/onboarding-service/api/customercontract"
)

// SigninDeps supplies native identity proof and its current revocation boundary.
type SigninDeps struct {
	Tokens      authn.TokenVerifier
	Revocations authn.RevocationChecker
	Limiter     ratelimit.Limiter
	Limit       ratelimit.Rule
}

// Signin continues an existing-account signup before any tenant session exists.
func (h *Handlers) Signin(deps SigninDeps) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.browser(c) {
			return
		}
		cap, exists, _ := readCapability(c.Request)
		if !exists {
			respond.Error(c, 400, "invalid_request", "start workspace signup before signing in")
			return
		}
		var in customercontract.SigninInput
		if !decode(c, &in) {
			return
		}
		if in.Validate() != nil {
			respond.Error(c, 400, "invalid_request", "invalid sign-in proof")
			return
		}
		if deps.Tokens == nil || deps.Revocations == nil {
			unavailable(c)
			return
		}
		principal, err := deps.Tokens.Verify(c.Request.Context(), in.IDToken)
		if err != nil {
			respond.Unauthenticated(c, "a fresh sign-in is required")
			return
		}
		next, receipt, refusal := h.existingOwner(c, deps, cap, principal)
		if refusal != nil {
			refusal.answer(c)
			return
		}
		setCapability(c, next)
		respond.OK(c, receipt)
	}
}

// ContinueSignedIn is the Signin continuation for a principal the
// server-side OIDC callback has already verified, nonce included (#915
// spec D1). It answers nothing itself: on success the rotated receipt
// cookie is set, and on refusal the error names the stage only, so the
// callback can send the browser to its start-again landing.
func (h *Handlers) ContinueSignedIn(deps SigninDeps) func(*gin.Context, authn.Principal) error {
	return func(c *gin.Context, principal authn.Principal) error {
		c.Header("Cache-Control", "no-store")
		cap, exists, err := readCapability(c.Request)
		// Fail closed: without exactly one well-formed receipt there is no
		// signup this sign-in may continue.
		if err != nil || !exists {
			return errors.New("signup continuation: no signup receipt")
		}
		if deps.Revocations == nil {
			return errors.New("signup continuation: revocation check unavailable")
		}
		next, _, refusal := h.existingOwner(c, deps, cap, principal)
		if refusal != nil {
			return errors.New("signup continuation: " + refusal.stage)
		}
		setCapability(c, next)
		return nil
	}
}

type signinRefusal struct {
	stage  string
	answer func(*gin.Context)
}

// existingOwner is the part of Signin after the ID token verified: the
// proof's freshness, the per-subject budget, the revocation watermark, and
// the owner call with a rotated receipt. Both callers share it so the
// continuation cannot drift between the browser and the server flow.
func (h *Handlers) existingOwner(c *gin.Context, deps SigninDeps, cap capability, principal authn.Principal) (capability, customercontract.Receipt, *signinRefusal) {
	ctx := c.Request.Context()
	fresh := func(c *gin.Context) { respond.Unauthenticated(c, "a fresh sign-in is required") }
	proof := customercontract.ExistingOwnerInput{Subject: principal.Subject, AuthTime: principal.AuthTime.Unix(), NextReceiptHash: cap.hash()}
	if proof.Validate(time.Now().UTC()) != nil {
		return capability{}, customercontract.Receipt{}, &signinRefusal{"stale_proof", fresh}
	}
	if deps.Limiter != nil {
		decision := deps.Limiter.Allow("signup-existing:"+principal.Subject, deps.Limit, time.Now())
		if !decision.Allowed {
			return capability{}, customercontract.Receipt{}, &signinRefusal{"rate_limited", func(c *gin.Context) {
				respond.TooManyRequests(c, "too many sign-in attempts; try again later", decision.RetryAfter, decision.Limit, decision.Remaining)
			}}
		}
	} else {
		requestid.Logger(c).WarnContext(ctx, "signup sign-in rate limiter unavailable")
	}
	revoked, err := deps.Revocations.RevokedAfter(ctx, principal.Subject)
	if err != nil {
		return capability{}, customercontract.Receipt{}, &signinRefusal{"revocation_unavailable", unavailable}
	}
	if !revoked.IsZero() && !principal.AuthTime.After(revoked) {
		return capability{}, customercontract.Receipt{}, &signinRefusal{"revoked", fresh}
	}
	next, err := newCapability()
	if err != nil {
		return capability{}, customercontract.Receipt{}, &signinRefusal{"receipt_unavailable", unavailable}
	}
	next.id = cap.id
	proof.NextReceiptHash = next.hash()
	receipt, _, refusal := h.call(ctx, http.MethodPost, "/"+cap.id.String()+"/existing-owner", cap, proof)
	if refusal != nil {
		return capability{}, customercontract.Receipt{}, &signinRefusal{"owner_refused", refusal}
	}
	return next, receipt, nil
}
