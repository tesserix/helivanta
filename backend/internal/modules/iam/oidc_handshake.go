package iam

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tesserix/helivanta/internal/modules/iam/oidchandshake"
	"github.com/tesserix/helivanta/internal/platform/requestid"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/ratelimit"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

// The purposes GET /v1/auth/oidc/start accepts: exactly the ones the
// shell's customerSignupSigninStateContract allows (apps/shell/lib/
// signup-signin.ts), with the same tenant rule per purpose.
const (
	purposeEmailLogin          = "email-login"
	purposeWorkspaceLogin      = "workspace-login"
	purposeCustomerSignup      = "customer-signup"
	purposeCustomerSignupLogin = "customer-signup-login"
)

const (
	// oidcCallbackPath is where Zitadel returns the browser, registered on
	// every app by scripts/zitadel-bootstrap.mjs (#915 D7.1). The browser
	// reaches the API under /api, as every /v1 route.
	oidcCallbackPath = "/api/v1/auth/oidc/callback"
	// maxLoginHint mirrors the credential card, which takes at most 320
	// characters of a login hint (apps/shell/app/login/login-card.tsx).
	maxLoginHint = 320
	// orgScopePrefix pins an authorize request to one tenant's Zitadel
	// organisation, built exactly as workspaceSigninScope builds it
	// (apps/shell/lib/workspace-signin.ts).
	orgScopePrefix = "urn:zitadel:iam:org:id:helivanta-"

	oidcStartRateBucket    = "oidc_start:"
	oidcCallbackRateBucket = "oidc_callback:"
	// tokenExchangeTimeout bounds the one server-to-Zitadel call the
	// callback makes, so a stalled token endpoint cannot hold the request.
	tokenExchangeTimeout = 10 * time.Second
)

var (
	// lowercaseGUID is zod's z.string().guid() restricted to lowercase,
	// the workspace-login rule; workspaceSigninScope refuses uppercase.
	lowercaseGUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// lowercaseUUID is zod 4's z.string().uuid() (RFC 9562 versions 1-8
	// with the RFC variant, or the max UUID) restricted to lowercase, the
	// customer-signup-login rule.
	lowercaseUUID = regexp.MustCompile(`^([0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}|ffffffff-ffff-ffff-ffff-ffffffffffff)$`)
)

const nilTenant = "00000000-0000-0000-0000-000000000000"

// SignupContinuation continues a workspace signup for a principal the
// callback has verified (customeronboarding.Handlers.ContinueSignedIn). It
// sets its own receipt cookie on success and answers nothing on refusal.
// A function type, so iam names no other package's types.
type SignupContinuation func(*gin.Context, authn.Principal) error

// OIDCProvider selects provider authorization parameters; it grants no tenant authority.
type OIDCProvider string

const (
	OIDCProviderZitadel OIDCProvider = "zitadel"
	OIDCProviderCognito OIDCProvider = "cognito"
)

// OIDCHandshakeDeps provides validated login, state storage and provider configuration.
type OIDCHandshakeDeps struct {
	// Provider defaults to the legacy Zitadel wiring; AWS must select Cognito.
	Provider OIDCProvider

	// Login supplies the native identity verifier and the sign-in decision
	// (issueSession) the callback runs.
	Login *LoginHandlers
	// SigningSeed is the session signing key's seed; the handshake key is
	// derived from it (oidchandshake.NewSealer).
	SigningSeed []byte
	// ClientID is the registered public OIDC client ID.
	ClientID string
	// Endpoint is the issuer's discovered authorize and token endpoints.
	Endpoint oauth2.Endpoint
	// WebOrigin is config.ValidatedWebOrigin, never the request's Host.
	WebOrigin string
	Signup    SignupContinuation
	DB        *tenantdb.DB
	// Limiter is the process's one shared limiter; each route keys its own
	// bucket under it, per client IP, like the login form's routes. Limit
	// is bootstrap.SignInIPRateLimitRule: a per-IP budget sized for a
	// building, since everyone behind one hospital address shares it.
	Limiter ratelimit.Limiter
	Limit   ratelimit.Rule
	// HTTPClient makes the token exchange; nil uses a client bounded by
	// tokenExchangeTimeout.
	HTTPClient *http.Client
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// OIDCHandshakeHandlers backs GET /v1/auth/oidc/start and its callback
// (#915 spec D1): the browser never holds the state, nonce, PKCE verifier
// or id_token, only a sealed cookie scoped to these two routes.
type OIDCHandshakeHandlers struct {
	provider OIDCProvider

	login      *LoginHandlers
	sealer     *oidchandshake.Sealer
	oauth      oauth2.Config
	signup     SignupContinuation
	ledger     *handshakeLedger
	limiter    ratelimit.Limiter
	limit      ratelimit.Rule
	httpClient *http.Client
	now        func() time.Time
}

// NewOIDCHandshakeHandlers validates and wires the handshake routes.
func NewOIDCHandshakeHandlers(d OIDCHandshakeDeps) (*OIDCHandshakeHandlers, error) {
	provider := d.Provider
	if provider == "" {
		provider = OIDCProviderZitadel
	}
	if provider != OIDCProviderZitadel && provider != OIDCProviderCognito {
		return nil, errors.New("iam: oidc identity provider is unsupported")
	}

	if d.Login == nil || d.Login.verifier == nil || d.Signup == nil || d.DB == nil || d.ClientID == "" ||
		d.Endpoint.AuthURL == "" || d.Endpoint.TokenURL == "" || d.WebOrigin == "" {
		return nil, errors.New("iam: oidc handshake requires login, verifier, signup, database, client id, endpoints and web origin")
	}
	now := d.Now
	if now == nil {
		now = time.Now
	}
	sealer, err := oidchandshake.NewSealer(d.SigningSeed, now)
	if err != nil {
		return nil, err
	}
	client := d.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: tokenExchangeTimeout}
	}
	endpoint := d.Endpoint
	// A public client (spec "Decisions that need agreement"): client_id in
	// the body and no secret. PKCE is what binds the code to this server.
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &OIDCHandshakeHandlers{
		provider: provider,
		login:    d.Login,
		sealer:   sealer,
		oauth: oauth2.Config{
			ClientID:    d.ClientID,
			Endpoint:    endpoint,
			RedirectURL: d.WebOrigin + oidcCallbackPath,
		},
		signup:     d.Signup,
		ledger:     &handshakeLedger{db: d.DB},
		limiter:    d.Limiter,
		limit:      d.Limit,
		httpClient: client,
		now:        now,
	}, nil
}

// Start validates the purpose, seals fresh state, nonce and PKCE verifier
// into helivanta_oidc, and redirects to the issuer's authorize endpoint.
// Invalid input is a 400, never a guess: a tenant that is not a lowercase
// UUID is refused, not normalised (spec D3).
func (h *OIDCHandshakeHandlers) Start(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	if !allowedByLimiterKey(c, h.limiter, oidcStartRateBucket, c.ClientIP(), h.limit) {
		return
	}
	payload, ok := startPayload(c.Query("purpose"), c.Query("tenant"), c.Query("login_hint"))
	if !ok {
		requestid.Logger(c).WarnContext(c.Request.Context(), "oidc start refused", "stage", "invalid_request")
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid_request", "message": "invalid sign-in request"})
		return
	}
	var err error
	if payload.State, err = randomToken(); err == nil {
		payload.Nonce, err = randomToken()
	}
	if err != nil {
		requestid.Logger(c).ErrorContext(c.Request.Context(), "oidc start: random source failed", "err", err)
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "unavailable", "message": "sign-in is temporarily unavailable"})
		return
	}
	payload.Verifier = oauth2.GenerateVerifier()
	sealed, err := h.sealer.Seal(c.Request.Context(), payload)
	if err != nil {
		// Too large or unsealable: refuse loudly rather than set a cookie
		// the browser would silently drop.
		requestid.Logger(c).ErrorContext(c.Request.Context(), "oidc start: seal failed", "err", err)
		c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "unavailable", "message": "sign-in is temporarily unavailable"})
		return
	}

	scope := "openid profile email"
	if payload.Tenant != "" && h.provider == OIDCProviderZitadel {
		scope += " " + orgScopePrefix + payload.Tenant
	}
	opts := []oauth2.AuthCodeOption{
		oauth2.S256ChallengeOption(payload.Verifier),
		oauth2.SetAuthURLParam("scope", scope),
		oauth2.SetAuthURLParam("nonce", payload.Nonce),
		// Always request a new provider sign-in; this does not assert
		// upstream password or MFA evidence.
		oauth2.SetAuthURLParam("prompt", "login"),
	}
	if payload.LoginHint != "" {
		opts = append(opts, oauth2.SetAuthURLParam("login_hint", payload.LoginHint))
	}
	// A fresh start overwrites any earlier cookie; the earlier tab's
	// callback is then refused on its state (spec D2).
	h.setCookie(c, sealed, int(oidchandshake.Lifetime.Seconds()))
	c.Redirect(http.StatusFound, h.oauth.AuthCodeURL(payload.State, opts...))
}

// startPayload checks start's query against the shell's purpose contract.
func startPayload(purpose, tenant, loginHint string) (oidchandshake.Payload, bool) {
	if len(loginHint) > maxLoginHint {
		return oidchandshake.Payload{}, false
	}
	p := oidchandshake.Payload{Purpose: purpose, Tenant: tenant, LoginHint: loginHint}
	switch purpose {
	case purposeEmailLogin, purposeCustomerSignup:
		return p, tenant == ""
	case purposeWorkspaceLogin:
		return p, lowercaseGUID.MatchString(tenant) && tenant != nilTenant
	case purposeCustomerSignupLogin:
		return p, lowercaseUUID.MatchString(tenant)
	default:
		return oidchandshake.Payload{}, false
	}
}

// Callback completes a handshake Start began. Every refusal expires the
// cookie, mints nothing and sends the browser to the start-again landing;
// only the stage is logged, never a code, token or identity.
func (h *OIDCHandshakeHandlers) Callback(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	// Expired first, on every path including over budget: the cookie is
	// single-use whatever happens next (spec D1).
	h.setCookie(c, "", -1)
	// Over budget is the same start-again landing as every refusal: this is
	// a browser navigation, and a JSON 429 would strand the person on it.
	if h.limiter != nil {
		if d := h.limiter.Allow(oidcCallbackRateBucket+c.ClientIP(), h.limit, time.Now()); !d.Allowed {
			h.refuse(c, "rate_limited", "")
			return
		}
	} else {
		requestid.Logger(c).WarnContext(c.Request.Context(), "login: rate limiter unavailable, admitting (fail open)", "bucket", oidcCallbackRateBucket)
	}

	// Fail closed on more than one handshake cookie (one planted from a
	// parent domain, say): which one the browser meant cannot be known, the
	// same rule readCapabilityNamed applies to the signup receipt.
	if handshakeCookieCount(c.Request) > 1 {
		h.refuse(c, "cookie_ambiguous", "")
		return
	}
	raw, err := c.Cookie(oidchandshake.CookieName)
	if err != nil || raw == "" {
		h.refuse(c, "cookie_missing", "")
		return
	}
	payload, err := h.sealer.Open(raw)
	if errors.Is(err, oidchandshake.ErrExpired) {
		h.refuse(c, "cookie_expired", "")
		return
	}
	if err != nil {
		h.refuse(c, "cookie_invalid", "")
		return
	}
	againTenant := ""
	if payload.Purpose == purposeWorkspaceLogin || payload.Purpose == purposeCustomerSignupLogin {
		againTenant = payload.Tenant
	}
	// Constant time, so the comparison leaks nothing about the sealed state.
	if subtle.ConstantTimeCompare([]byte(c.Query("state")), []byte(payload.State)) != 1 {
		h.refuse(c, "state_mismatch", againTenant)
		return
	}
	code := c.Query("code")
	if code == "" || c.Query("error") != "" {
		h.refuse(c, "no_code", againTenant)
		return
	}
	// Consumed before the exchange, so a replayed cookie never reaches the
	// token endpoint. A ledger that cannot answer refuses (fail closed): an
	// unrecorded use is a use that could be replayed.
	// The row outlives the seal on every replica: a lagging clock still
	// opens a seal up to ClockSkew past its Lifetime, and a row swept
	// before then would let that replica accept a replay.
	first, err := h.ledger.consume(c.Request.Context(), payload.State, time.Unix(payload.IssuedAt, 0).Add(oidchandshake.Lifetime+oidchandshake.ClockSkew))
	if err != nil {
		requestid.Logger(c).ErrorContext(c.Request.Context(), "oidc callback: handshake ledger unavailable", "err", err)
		h.refuse(c, "ledger_unavailable", againTenant)
		return
	}
	if !first {
		h.refuse(c, "cookie_reused", againTenant)
		return
	}

	ctx, cancel := context.WithTimeout(context.WithValue(c.Request.Context(), oauth2.HTTPClient, h.httpClient), tokenExchangeTimeout)
	defer cancel()
	token, err := h.oauth.Exchange(ctx, code, oauth2.VerifierOption(payload.Verifier))
	if err != nil {
		requestid.Logger(c).WarnContext(c.Request.Context(), "oidc callback: code exchange failed", "err", exchangeFailure(err))
		h.refuse(c, "exchange_failed", againTenant)
		return
	}
	idToken, _ := token.Extra("id_token").(string)
	if idToken == "" {
		h.refuse(c, "no_id_token", againTenant)
		return
	}
	principal, err := h.login.verifier.Verify(c.Request.Context(), idToken)
	if err != nil {
		h.refuse(c, "id_token_invalid", againTenant)
		return
	}
	// The nonce binds this id_token to this start; state alone does not
	// stop a token minted for another request being presented here.
	if subtle.ConstantTimeCompare([]byte(principal.Nonce), []byte(payload.Nonce)) != 1 {
		h.refuse(c, "nonce_mismatch", againTenant)
		return
	}
	// prompt=login is a request, not proof (OIDC Core 3.1.2.1). A reused
	// live Zitadel session keeps its ORIGINAL auth_time (see login.go
	// idleDeadlineFor), so an authentication from before this start means
	// nobody typed a password for it. Refusing it here makes the
	// shared-terminal guarantee structural instead of trusting the login UI.
	if principal.AuthTime.Before(time.Unix(payload.IssuedAt, 0).Add(-oidchandshake.ClockSkew)) {
		h.refuse(c, "auth_time_stale", againTenant)
		return
	}

	if payload.Purpose == purposeCustomerSignup {
		if err := h.signup(c, principal); err != nil {
			requestid.Logger(c).WarnContext(c.Request.Context(), "oidc callback: signup continuation refused", "err", err)
			h.refuse(c, "signup_refused", "")
			return
		}
		c.Redirect(http.StatusFound, "/signup")
		return
	}
	// email-login pins no tenant: the subject's first binding answers.
	if refusal := h.login.issueSession(c, principal, againTenant); refusal != nil {
		h.refuse(c, refusal.stage, againTenant)
		return
	}
	c.Redirect(http.StatusFound, "/dashboard")
}

// refuse sends the browser to start again: the pinned workspace for a
// tenant purpose, otherwise a fresh unscoped sign-in.
func (h *OIDCHandshakeHandlers) refuse(c *gin.Context, stage, tenant string) {
	requestid.Logger(c).WarnContext(c.Request.Context(), "oidc callback refused", "stage", stage)
	target := "/login?again=1"
	if tenant != "" {
		target = "/login?workspace=" + url.QueryEscape(tenant) + "&start=1"
	}
	c.Redirect(http.StatusFound, target)
}

func (h *OIDCHandshakeHandlers) setCookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: oidchandshake.CookieName, Value: value, Path: oidchandshake.CookiePath,
		// Always Secure, like every other pre-session cookie here: browsers
		// treat http://*.localhost as a secure context, so dev and e2e need
		// no exception, and nothing can turn the flag off in production.
		MaxAge: maxAge, HttpOnly: true, Secure: true,
		// Lax, not Strict: the callback is a cross-site top-level
		// navigation from Zitadel, which Strict would strip (spec D2).
		SameSite: http.SameSiteLaxMode,
	})
}

// exchangeFailure keeps only the provider's error code from a failed
// exchange; the response body can echo request values.
func exchangeFailure(err error) string {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) {
		if re.ErrorCode != "" {
			return re.ErrorCode
		}
		if re.Response != nil {
			return http.StatusText(re.Response.StatusCode)
		}
	}
	return "transport"
}

// handshakeCookieCount counts helivanta_oidc values in the raw Cookie
// headers, which net/http would otherwise resolve by taking the first.
func handshakeCookieCount(r *http.Request) int {
	n := 0
	for _, header := range r.Header.Values("Cookie") {
		for _, part := range strings.Split(header, ";") {
			if name, _, _ := strings.Cut(strings.TrimSpace(part), "="); name == oidchandshake.CookieName {
				n++
			}
		}
	}
	return n
}

func randomToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// handshakeLedger makes each sealed cookie single-use (0060_iam_oidc_handshakes).
type handshakeLedger struct{ db *tenantdb.DB }

type handshakeRow struct {
	StateHash string    `gorm:"column:state_hash;primaryKey"`
	ExpiresAt time.Time `gorm:"column:expires_at"`
}

func (handshakeRow) TableName() string { return "iam_oidc_handshakes" }

// consume records state's hash and reports whether this was its first use.
// The hash, not the state: the table never holds a value that could
// complete a handshake.
func (l *handshakeLedger) consume(ctx context.Context, state string, expiresAt time.Time) (bool, error) {
	sum := sha256.Sum256([]byte(state))
	row := handshakeRow{StateHash: hex.EncodeToString(sum[:]), ExpiresAt: expiresAt}
	var inserted int64
	err := l.db.WithSystem(ctx, func(tx *gorm.DB) error {
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		inserted = res.RowsAffected
		return res.Error
	})
	return inserted == 1, err
}
