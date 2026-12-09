package iam

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/onboarding-service/api/customercontract"
	"golang.org/x/oauth2"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/iam/loginclient"
	"github.com/tesserix/helivanta/internal/modules/iam/oidchandshake"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/ratelimit"
	"github.com/tesserix/helivanta/pkg/session"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const (
	handshakeClientID  = "helivanta-web-test"
	handshakeOrigin    = "https://helivanta.test"
	handshakeSubject   = "386320787679739907"
	handshakeSessionID = "386320787679739123"
	handshakeTenantA   = "11111111-1111-4111-8111-111111111111"
	handshakeTenantB   = "22222222-2222-4222-8222-222222222222"
	handshakeIssuerKID = "handshake-kid"
	handshakeSessionKD = "helivanta-session-v1"
	handshakeIssuer    = "https://hms.test"
)

// fakeZitadel is a real OIDC issuer standing in for Zitadel: discovery,
// JWKS and a token endpoint that enforces what Zitadel enforces for a
// public PKCE client (code, client_id, redirect_uri, S256 verifier, no
// secret). Codes are issued by authorize(), which plays the part of the
// browser finishing Helivanta's credential card.
type fakeZitadel struct {
	t      *testing.T
	issuer string
	key    *rsa.PrivateKey

	mu    sync.Mutex
	codes map[string]issuedCode

	// Per-test departures from an honest Zitadel: claims rewrites the
	// id_token's claims, signWith signs it with another key, and
	// noIDToken answers without one.
	claims    func(jwt.MapClaims)
	signWith  *rsa.PrivateKey
	noIDToken bool
}

type issuedCode struct {
	challenge string
	nonce     string
}

func newFakeZitadel(t *testing.T) *fakeZitadel {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	z := &fakeZitadel{t: t, key: key, codes: map[string]issuedCode{}}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	z.issuer = srv.URL
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": z.issuer, "jwks_uri": z.issuer + "/oauth/v2/keys",
			"authorization_endpoint": z.issuer + "/oauth/v2/authorize", "token_endpoint": z.issuer + "/oauth/v2/token",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/oauth/v2/keys", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "kid": handshakeIssuerKID, "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/oauth/v2/token", z.token)
	return z
}

// authorize issues a code for the authorize URL Start redirected to, with
// the nonce Zitadel would echo into the id_token (override to forge one).
func (z *fakeZitadel) authorize(location string, nonceOverride ...string) string {
	z.t.Helper()
	u, err := url.Parse(location)
	require.NoError(z.t, err)
	q := u.Query()
	nonce := q.Get("nonce")
	if len(nonceOverride) > 0 {
		nonce = nonceOverride[0]
	}
	code := strings.ReplaceAll(randomTestToken(z.t), "-", "")
	z.mu.Lock()
	z.codes[code] = issuedCode{challenge: q.Get("code_challenge"), nonce: nonce}
	z.mu.Unlock()
	return code
}

func (z *fakeZitadel) token(w http.ResponseWriter, r *http.Request) {
	refuse := func() {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
	}
	if r.ParseForm() != nil || r.PostForm.Get("grant_type") != "authorization_code" ||
		r.PostForm.Get("client_id") != handshakeClientID || r.PostForm.Has("client_secret") ||
		r.PostForm.Get("redirect_uri") != handshakeOrigin+"/api/v1/auth/oidc/callback" {
		refuse()
		return
	}
	z.mu.Lock()
	issued, ok := z.codes[r.PostForm.Get("code")]
	delete(z.codes, r.PostForm.Get("code"))
	z.mu.Unlock()
	if !ok || oauth2.S256ChallengeFromVerifier(r.PostForm.Get("code_verifier")) != issued.challenge {
		refuse()
		return
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": z.issuer, "sub": handshakeSubject, "aud": handshakeClientID,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "auth_time": now.Add(-time.Second).Unix(),
		"sid": handshakeSessionID, "nonce": issued.nonce,
	}
	if z.claims != nil {
		z.claims(claims)
	}
	key := z.key
	if z.signWith != nil {
		key = z.signWith
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = handshakeIssuerKID
	signed, err := tok.SignedString(key)
	require.NoError(z.t, err)
	body := map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600, "id_token": signed}
	if z.noIDToken {
		delete(body, "id_token")
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func randomTestToken(t *testing.T) string {
	t.Helper()
	v, err := randomToken()
	require.NoError(t, err)
	return v
}

type handshakeRoles struct{ bindings []authz.RoleBinding }

func (r handshakeRoles) ListRoles(context.Context, string) ([]authz.RoleBinding, error) {
	return r.bindings, nil
}

type handshakeIdentity struct{}

func (handshakeIdentity) UserState(context.Context, string, string) (loginclient.UserState, error) {
	return loginclient.UserStateActive, nil
}

func (handshakeIdentity) UserCredentialState(context.Context, string, string) (loginclient.CredentialStatus, error) {
	return loginclient.CredentialStatus{State: loginclient.UserStateActive, MFARecovery: &customercontract.StaffMFARecoveryRequirement{State: "none"}}, nil
}

type handshakeEnv struct {
	zitadel  *fakeZitadel
	router   *gin.Engine
	sessions *session.Verifier
	sealer   *oidchandshake.Sealer
	clock    *time.Time
	signups  []authn.Principal
	signupOK bool
	roles    *handshakeRoles
	db       *tenantdb.DB
	logs     *bytes.Buffer
}

// handshakeOptions vary the wiring for the few tests that need it.
type handshakeOptions struct {
	provider OIDCProvider
	limiter  ratelimit.Limiter
	limit    ratelimit.Rule
}

func newHandshakeEnv(t *testing.T, options ...handshakeOptions) *handshakeEnv {
	t.Helper()
	var opts handshakeOptions
	if len(options) > 0 {
		opts = options[0]
	}
	zitadel := newFakeZitadel(t)
	verifier, err := authn.NewZitadelVerifier(t.Context(), zitadel.issuer, handshakeClientID)
	require.NoError(t, err)
	endpoint, err := authn.DiscoverEndpoint(t.Context(), zitadel.issuer)
	require.NoError(t, err)

	pub, priv, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	signer, err := session.NewSigner(priv, handshakeSessionKD, handshakeIssuer, 15*time.Minute)
	require.NoError(t, err)
	sessions, err := session.NewVerifier(pub, handshakeSessionKD, handshakeIssuer)
	require.NoError(t, err)

	env := &handshakeEnv{zitadel: zitadel, sessions: sessions, signupOK: true,
		roles: &handshakeRoles{bindings: []authz.RoleBinding{{TenantID: handshakeTenantA}, {TenantID: handshakeTenantB}}}}
	now := time.Now()
	env.clock = &now
	clock := func() time.Time { return *env.clock }
	// Refusals are asserted by their logged stage, so a test cannot pass
	// on a later, accidental refusal.
	env.logs = &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(env.logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	env.db = handshakeTestDB(t)

	login := NewLoginHandlers(LoginDeps{
		Zitadel: verifier, Roles: env.roles, Signer: signer, Sessions: sessions,
		CurrentIdentity: handshakeIdentity{}, TTL: 15 * time.Minute, IdleTimeout: time.Hour, SecureCookie: true,
	})
	seed := bytes.Repeat([]byte{7}, 32)
	h, err := NewOIDCHandshakeHandlers(OIDCHandshakeDeps{
		Login: login, SigningSeed: seed, ClientID: handshakeClientID, Endpoint: endpoint, Provider: opts.provider,
		WebOrigin: handshakeOrigin, DB: env.db, Now: clock,
		Limiter: opts.limiter, Limit: opts.limit,
		Signup: func(_ *gin.Context, p authn.Principal) error {
			env.signups = append(env.signups, p)
			if !env.signupOK {
				return errors.New("refused")
			}
			return nil
		},
	})
	require.NoError(t, err)
	env.sealer, err = oidchandshake.NewSealer(seed, clock)
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	env.router = gin.New()
	env.router.GET("/v1/auth/oidc/start", h.Start)
	env.router.GET("/v1/auth/oidc/callback", h.Callback)
	return env
}

// handshakeTestDB is a real Postgres with the ledger's migration: the
// reuse refusal is the database's primary key, so it is tested on one.
func handshakeTestDB(t *testing.T) *tenantdb.DB {
	t.Helper()
	appDSN, adminDSN, systemDSN := testinfra.StartPostgres(t)
	db, err := tenantdb.OpenWithSystem(appDSN, adminDSN, systemDSN)
	require.NoError(t, err)
	migrateLoginAttempt(t, db)
	return db
}

func (e *handshakeEnv) start(t *testing.T, query string) (*httptest.ResponseRecorder, *http.Cookie) {
	t.Helper()
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/oidc/start?"+query, nil))
	return w, findCookie(w, oidchandshake.CookieName)
}

func (e *handshakeEnv) callback(t *testing.T, cookie *http.Cookie, query string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/v1/auth/oidc/callback?"+query, nil)
	if cookie != nil {
		r.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	}
	e.router.ServeHTTP(w, r)
	return w
}

// begin starts a sign-in and returns its cookie plus the callback query
// Zitadel would send after the credential card succeeded.
func (e *handshakeEnv) begin(t *testing.T, query string, nonceOverride ...string) (*http.Cookie, url.Values) {
	t.Helper()
	w, cookie := e.start(t, query)
	require.Equal(t, http.StatusFound, w.Code, w.Body.String())
	require.NotNil(t, cookie)
	location := w.Header().Get("Location")
	u, err := url.Parse(location)
	require.NoError(t, err)
	return cookie, url.Values{"code": {e.zitadel.authorize(location, nonceOverride...)}, "state": {u.Query().Get("state")}}
}

// requireStage asserts the callback's last logged refusal stage.
func requireStage(t *testing.T, env *handshakeEnv, stage string) {
	t.Helper()
	require.Contains(t, env.logs.String(), `msg="oidc callback refused" stage=`+stage+"\n", env.logs.String())
}

func findCookie(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// requireRefused is the spec's one refusal shape: the start-again landing,
// no session, and the handshake cookie expired.
func requireRefused(t *testing.T, w *httptest.ResponseRecorder, landing string) {
	t.Helper()
	require.Equal(t, http.StatusFound, w.Code)
	require.Equal(t, landing, w.Header().Get("Location"))
	require.Nil(t, findCookie(w, authn.SessionCookie), "a refused callback minted a session")
	expired := findCookie(w, oidchandshake.CookieName)
	require.NotNil(t, expired, "the handshake cookie was not expired")
	require.Negative(t, expired.MaxAge)
	require.Equal(t, oidchandshake.CookiePath, expired.Path)
}

func TestOIDCStartRedirectsWithPKCEAndASealedCookie(t *testing.T) {
	env := newHandshakeEnv(t)
	for _, tc := range []struct {
		name, query, scope, hint string
	}{
		{"email-login", "purpose=email-login", "openid profile email", ""},
		{"customer-signup", "purpose=customer-signup", "openid profile email", ""},
		{"workspace-login", "purpose=workspace-login&tenant=" + handshakeTenantA + "&login_hint=dr.patel%40example.test",
			"openid profile email urn:zitadel:iam:org:id:helivanta-" + handshakeTenantA, "dr.patel@example.test"},
		{"customer-signup-login", "purpose=customer-signup-login&tenant=" + handshakeTenantB,
			"openid profile email urn:zitadel:iam:org:id:helivanta-" + handshakeTenantB, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, cookie := env.start(t, tc.query)
			require.Equal(t, http.StatusFound, w.Code, w.Body.String())
			u, err := url.Parse(w.Header().Get("Location"))
			require.NoError(t, err)
			require.Equal(t, env.zitadel.issuer+"/oauth/v2/authorize", u.Scheme+"://"+u.Host+u.Path)
			q := u.Query()
			require.Equal(t, handshakeClientID, q.Get("client_id"))
			require.Equal(t, handshakeOrigin+"/api/v1/auth/oidc/callback", q.Get("redirect_uri"))
			require.Equal(t, "code", q.Get("response_type"))
			require.Equal(t, tc.scope, q.Get("scope"), "the org scope belongs only to tenant purposes")
			require.Equal(t, "login", q.Get("prompt"))
			require.Equal(t, "S256", q.Get("code_challenge_method"))
			require.Equal(t, tc.hint, q.Get("login_hint"))
			require.False(t, q.Has("client_secret"))

			require.NotNil(t, cookie)
			require.True(t, cookie.HttpOnly)
			require.True(t, cookie.Secure)
			require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
			require.Equal(t, "/api/v1/auth/oidc", cookie.Path)
			require.Equal(t, 3600, cookie.MaxAge)

			sealed, err := env.sealer.Open(cookie.Value)
			require.NoError(t, err, "the cookie must be the sealed handshake")
			require.Equal(t, q.Get("state"), sealed.State)
			require.Equal(t, q.Get("nonce"), sealed.Nonce)
			require.Equal(t, oauth2.S256ChallengeFromVerifier(sealed.Verifier), q.Get("code_challenge"))
			require.NotContains(t, w.Header().Get("Location"), sealed.Verifier, "the verifier never leaves the server")
			require.Equal(t, tc.name, sealed.Purpose)
		})
	}
}

func TestOIDCStartRefusesOffContractInput(t *testing.T) {
	env := newHandshakeEnv(t)
	for name, query := range map[string]string{
		"no purpose":                       "",
		"unknown purpose":                  "purpose=admin-login",
		"workspace without tenant":         "purpose=workspace-login",
		"workspace uppercase tenant":       "purpose=workspace-login&tenant=AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA",
		"workspace nil tenant":             "purpose=workspace-login&tenant=" + nilTenant,
		"workspace braces":                 "purpose=workspace-login&tenant={" + handshakeTenantA + "}",
		"email with tenant":                "purpose=email-login&tenant=" + handshakeTenantA,
		"signup with tenant":               "purpose=customer-signup&tenant=" + handshakeTenantA,
		"signup-login without tenant":      "purpose=customer-signup-login",
		"signup-login non-RFC variant":     "purpose=customer-signup-login&tenant=11111111-1111-1111-c111-111111111111",
		"signup-login nil tenant":          "purpose=customer-signup-login&tenant=" + nilTenant,
		"login hint over the card's bound": "purpose=email-login&login_hint=" + strings.Repeat("a", maxLoginHint+1),
	} {
		t.Run(name, func(t *testing.T) {
			w, cookie := env.start(t, query)
			require.Equal(t, http.StatusBadRequest, w.Code)
			require.Nil(t, cookie, "a refused start must not set the handshake cookie")
			require.Empty(t, w.Header().Get("Location"))
		})
	}
	w, _ := env.start(t, "purpose=email-login&login_hint="+strings.Repeat("a", maxLoginHint))
	require.Equal(t, http.StatusFound, w.Code, "the bound itself is accepted")
}

func TestOIDCCallbackSignsInAndExpiresTheHandshake(t *testing.T) {
	env := newHandshakeEnv(t)
	cookie, query := env.begin(t, "purpose=email-login")
	w := env.callback(t, cookie, query.Encode())

	require.Equal(t, http.StatusFound, w.Code, w.Body.String())
	require.Equal(t, "/dashboard", w.Header().Get("Location"))
	issued := findCookie(w, authn.SessionCookie)
	require.NotNil(t, issued)
	require.True(t, issued.HttpOnly)
	require.Equal(t, "/", issued.Path)
	claims, err := env.sessions.Verify(issued.Value)
	require.NoError(t, err)
	require.Equal(t, handshakeSubject, claims.Subject)
	require.Equal(t, handshakeTenantA, claims.TenantID, "email-login takes the first binding, like POST /v1/auth/login")
	require.Equal(t, handshakeSessionID, claims.ZitadelSessionID, "the id_token's sid is recorded for sign-out")
	expired := findCookie(w, oidchandshake.CookieName)
	require.NotNil(t, expired)
	require.Negative(t, expired.MaxAge)
	require.Empty(t, env.signups)
}

func TestOIDCCallbackHonoursTheTenantThePurposePinned(t *testing.T) {
	env := newHandshakeEnv(t)
	for _, purpose := range []string{"workspace-login", "customer-signup-login"} {
		cookie, query := env.begin(t, "purpose="+purpose+"&tenant="+handshakeTenantB)
		w := env.callback(t, cookie, query.Encode())
		require.Equal(t, "/dashboard", w.Header().Get("Location"), purpose)
		claims, err := env.sessions.Verify(findCookie(w, authn.SessionCookie).Value)
		require.NoError(t, err)
		require.Equal(t, handshakeTenantB, claims.TenantID, purpose)
	}

	// A pinned tenant the subject does not belong to is the Login refusal,
	// answered with that workspace's start-again landing.
	env.roles.bindings = []authz.RoleBinding{{TenantID: handshakeTenantA}}
	cookie, query := env.begin(t, "purpose=workspace-login&tenant="+handshakeTenantB)
	requireRefused(t, env.callback(t, cookie, query.Encode()), "/login?workspace="+handshakeTenantB+"&start=1")
}

func TestOIDCCallbackContinuesASignupWithoutASession(t *testing.T) {
	env := newHandshakeEnv(t)
	cookie, query := env.begin(t, "purpose=customer-signup")
	w := env.callback(t, cookie, query.Encode())
	require.Equal(t, http.StatusFound, w.Code)
	require.Equal(t, "/signup", w.Header().Get("Location"))
	require.Nil(t, findCookie(w, authn.SessionCookie), "a signup continuation mints no tenant session")
	require.Len(t, env.signups, 1)
	require.Equal(t, handshakeSubject, env.signups[0].Subject)

	env.signupOK = false
	cookie, query = env.begin(t, "purpose=customer-signup")
	requireRefused(t, env.callback(t, cookie, query.Encode()), "/login?again=1")
}

func TestOIDCCallbackRefusals(t *testing.T) {
	env := newHandshakeEnv(t)
	again := "/login?again=1"

	t.Run("missing cookie", func(t *testing.T) {
		_, query := env.begin(t, "purpose=email-login")
		requireRefused(t, env.callback(t, nil, query.Encode()), again)
	})

	t.Run("mismatched state", func(t *testing.T) {
		cookie, query := env.begin(t, "purpose=workspace-login&tenant="+handshakeTenantA)
		query.Set("state", randomTestToken(t))
		requireRefused(t, env.callback(t, cookie, query.Encode()), "/login?workspace="+handshakeTenantA+"&start=1")
	})

	t.Run("an earlier tab's state against a later start", func(t *testing.T) {
		_, earlier := env.begin(t, "purpose=email-login")
		later, _ := env.begin(t, "purpose=email-login")
		requireRefused(t, env.callback(t, later, earlier.Encode()), again)
	})

	t.Run("reused cookie", func(t *testing.T) {
		cookie, query := env.begin(t, "purpose=email-login")
		require.Equal(t, "/dashboard", env.callback(t, cookie, query.Encode()).Header().Get("Location"), "precondition: first use")
		// A replay with a fresh, valid code for the same PKCE challenge:
		// only the ledger, not Zitadel's single-use code, can refuse it.
		u := "https://x/?" + url.Values{"code_challenge": {oauth2.S256ChallengeFromVerifier(mustOpen(t, env, cookie).Verifier)}, "nonce": {mustOpen(t, env, cookie).Nonce}}.Encode()
		query.Set("code", env.zitadel.authorize(u))
		requireRefused(t, env.callback(t, cookie, query.Encode()), again)
	})

	t.Run("expired cookie", func(t *testing.T) {
		cookie, query := env.begin(t, "purpose=email-login")
		before := *env.clock
		*env.clock = before.Add(oidchandshake.Lifetime + time.Second)
		t.Cleanup(func() { *env.clock = before })
		requireRefused(t, env.callback(t, cookie, query.Encode()), again)
	})

	t.Run("wrong nonce", func(t *testing.T) {
		cookie, query := env.begin(t, "purpose=email-login", randomTestToken(t))
		requireRefused(t, env.callback(t, cookie, query.Encode()), again)
	})

	t.Run("tampered seal", func(t *testing.T) {
		cookie, query := env.begin(t, "purpose=email-login")
		raw, err := base64.RawURLEncoding.DecodeString(cookie.Value)
		require.NoError(t, err)
		raw[len(raw)/2] ^= 0x01
		cookie.Value = base64.RawURLEncoding.EncodeToString(raw)
		requireRefused(t, env.callback(t, cookie, query.Encode()), again)
	})

	t.Run("provider error instead of a code", func(t *testing.T) {
		cookie, query := env.begin(t, "purpose=email-login")
		query.Del("code")
		query.Set("error", "access_denied")
		requireRefused(t, env.callback(t, cookie, query.Encode()), again)
	})

	t.Run("code the token endpoint refuses", func(t *testing.T) {
		cookie, query := env.begin(t, "purpose=email-login")
		query.Set("code", "never-issued")
		requireRefused(t, env.callback(t, cookie, query.Encode()), again)
	})
}

func mustOpen(t *testing.T, env *handshakeEnv, cookie *http.Cookie) oidchandshake.Payload {
	t.Helper()
	p, err := env.sealer.Open(cookie.Value)
	require.NoError(t, err)
	return p
}

// #915 review: prompt=login is a request, not proof. An id_token from a
// Zitadel session older than this start must not sign anyone in.
func TestOIDCCallbackRefusesAnAuthenticationOlderThanTheStart(t *testing.T) {
	env := newHandshakeEnv(t)
	env.zitadel.claims = func(c jwt.MapClaims) {
		c["auth_time"] = env.clock.Add(-oidchandshake.ClockSkew - time.Minute).Unix()
	}
	cookie, query := env.begin(t, "purpose=email-login")
	requireRefused(t, env.callback(t, cookie, query.Encode()), "/login?again=1")
	requireStage(t, env, "auth_time_stale")

	// Within the skew allowance is still a fresh authentication.
	env.zitadel.claims = func(c jwt.MapClaims) {
		c["auth_time"] = env.clock.Add(-oidchandshake.ClockSkew + 5*time.Second).Unix()
	}
	cookie, query = env.begin(t, "purpose=email-login")
	require.Equal(t, "/dashboard", env.callback(t, cookie, query.Encode()).Header().Get("Location"))
}

func TestOIDCCallbackRefusesAnIDTokenTheVerifierRejects(t *testing.T) {
	env := newHandshakeEnv(t)
	t.Run("another client's audience", func(t *testing.T) {
		env.zitadel.claims = func(c jwt.MapClaims) { c["aud"] = "another-client" }
		t.Cleanup(func() { env.zitadel.claims = nil })
		cookie, query := env.begin(t, "purpose=email-login")
		requireRefused(t, env.callback(t, cookie, query.Encode()), "/login?again=1")
		requireStage(t, env, "id_token_invalid")
	})
	t.Run("a foreign signing key", func(t *testing.T) {
		foreign, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		env.zitadel.signWith = foreign
		t.Cleanup(func() { env.zitadel.signWith = nil })
		cookie, query := env.begin(t, "purpose=email-login")
		requireRefused(t, env.callback(t, cookie, query.Encode()), "/login?again=1")
		requireStage(t, env, "id_token_invalid")
	})
	t.Run("no id_token in the token response", func(t *testing.T) {
		env.zitadel.noIDToken = true
		t.Cleanup(func() { env.zitadel.noIDToken = false })
		cookie, query := env.begin(t, "purpose=email-login")
		requireRefused(t, env.callback(t, cookie, query.Encode()), "/login?again=1")
		requireStage(t, env, "no_id_token")
	})
}

// A ledger that cannot record the use refuses: an unrecorded use could be
// replayed.
func TestOIDCCallbackRefusesWhenTheLedgerIsUnavailable(t *testing.T) {
	env := newHandshakeEnv(t)
	cookie, query := env.begin(t, "purpose=email-login")
	require.NoError(t, env.db.Close())
	requireRefused(t, env.callback(t, cookie, query.Encode()), "/login?again=1")
	requireStage(t, env, "ledger_unavailable")
}

func TestOIDCCallbackOverBudgetIsTheStartAgainRefusal(t *testing.T) {
	env := newHandshakeEnv(t, handshakeOptions{limiter: ratelimit.NewMemory(100), limit: ratelimit.Rule{Rate: 1, Burst: 1, Per: time.Hour}})
	cookie, query := env.begin(t, "purpose=email-login")
	require.Equal(t, "/dashboard", env.callback(t, cookie, query.Encode()).Header().Get("Location"), "precondition: within budget")
	requireRefused(t, env.callback(t, cookie, query.Encode()), "/login?again=1")
	requireStage(t, env, "rate_limited")
}

// The ledger row must outlive every replica's view of the seal: issued +
// Lifetime + the skew a lagging clock may still accept.
func TestOIDCCallbackLedgerOutlivesTheSeal(t *testing.T) {
	env := newHandshakeEnv(t)
	cookie, query := env.begin(t, "purpose=email-login")
	issued := mustOpen(t, env, cookie).IssuedAt
	require.Equal(t, "/dashboard", env.callback(t, cookie, query.Encode()).Header().Get("Location"))
	var expires time.Time
	require.NoError(t, env.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Raw(`SELECT expires_at FROM iam_oidc_handshakes`).Scan(&expires).Error
	}))
	require.Equal(t, time.Unix(issued, 0).Add(oidchandshake.Lifetime+oidchandshake.ClockSkew).Unix(), expires.Unix())
}

// Two handshake cookies (one planted on a parent domain, say) are never
// resolved by guessing which one the browser meant.
func TestOIDCCallbackRefusesAnAmbiguousCookie(t *testing.T) {
	env := newHandshakeEnv(t)
	cookie, query := env.begin(t, "purpose=email-login")
	other, _ := env.begin(t, "purpose=email-login")
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/v1/auth/oidc/callback?"+query.Encode(), nil)
	r.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
	r.AddCookie(&http.Cookie{Name: other.Name, Value: other.Value})
	env.router.ServeHTTP(w, r)
	requireRefused(t, w, "/login?again=1")
	requireStage(t, env, "cookie_ambiguous")
}

// This local issuer exercises the handshake contract; pkg/authn separately verifies real Cognito token semantics.
func TestOIDCCognitoStartKeepsTenantBindingWithoutLegacyOrganizationScope(t *testing.T) {
	env := newHandshakeEnv(t, handshakeOptions{provider: OIDCProviderCognito})
	rr, cookie := env.start(t, "purpose=workspace-login&tenant="+handshakeTenantA+"&provider=zitadel")
	require.Equal(t, http.StatusFound, rr.Code)
	location, err := url.Parse(rr.Header().Get("Location"))
	require.NoError(t, err)
	q := location.Query()
	require.Equal(t, "openid profile email", q.Get("scope"))
	require.Equal(t, "S256", q.Get("code_challenge_method"))
	require.NotEmpty(t, q.Get("nonce"))
	require.NotEmpty(t, q.Get("state"))
	require.Equal(t, "login", q.Get("prompt"))
	callback := env.callback(t, cookie, url.Values{"state": {q.Get("state")}, "code": {env.zitadel.authorize(rr.Header().Get("Location"))}}.Encode())
	require.Equal(t, http.StatusFound, callback.Code)
	issued := findCookie(callback, authn.SessionCookie)
	require.NotNil(t, issued)
	principal, err := env.sessions.Verify(issued.Value)
	require.NoError(t, err)
	require.Equal(t, handshakeTenantA, principal.TenantID, "tenant authority remains server-bound even without a provider organization scope")
}

func TestOIDCHandshakeRejectsUnknownProviderBeforeInitialization(t *testing.T) {
	_, err := NewOIDCHandshakeHandlers(OIDCHandshakeDeps{Provider: "cognito-ish"})
	require.ErrorContains(t, err, "identity provider")
}
