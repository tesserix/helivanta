package iam

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

type accountTransport struct{ target *url.URL }

func (t accountTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.URL.Scheme, clone.URL.Host = t.target.Scheme, t.target.Host
	clone.Host = t.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

type accountFixture struct {
	authTimeOffset                    time.Duration
	infoUnavailable                   bool
	revokeUnavailable                 bool
	mu                                sync.Mutex
	nonce, challenge, userInfoSubject string
	badNonce                          bool
	exchanges, revocations            int
	app                               http.Handler
}

func newAccountFixture(t *testing.T) *accountFixture {
	t.Helper()
	f := &accountFixture{userInfoSubject: handshakeTenantA}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/ap-south-1_LLvIpJE4a/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{"issuer": accountIssuer, "authorization_endpoint": accountHosted + "/oauth2/authorize", "token_endpoint": accountHosted + "/oauth2/token", "jwks_uri": accountIssuer + "/.well-known/jwks.json", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/ap-south-1_LLvIpJE4a/.well-known/jwks.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{"kty": "RSA", "use": "sig", "kid": "account-test", "alg": "RS256", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": "AQAB"}}})
		case "/oauth2/token":
			require.NoError(t, r.ParseForm())
			challenge := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
			if r.PostForm.Get("client_id") != accountClientID || r.PostForm.Get("redirect_uri") != accountOrigin+"/api/v1/auth/oidc/callback" || base64.RawURLEncoding.EncodeToString(challenge[:]) != f.challenge {
				w.WriteHeader(400)
				return
			}
			f.exchanges++
			nonce := f.nonce
			if f.badNonce {
				nonce = "wrong-nonce"
			}
			now := time.Now().Unix()
			token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": accountIssuer, "sub": handshakeTenantA, "aud": accountClientID, "iat": now, "exp": now + 900, "auth_time": now + int64(f.authTimeOffset/time.Second), "nonce": nonce, "token_use": "id", "cognito:groups": []string{"admin"}, "custom:tenant_id": handshakeTenantB})
			token.Header["kid"] = "account-test"
			signed, signErr := token.SignedString(key)
			require.NoError(t, signErr)
			_ = json.NewEncoder(w).Encode(map[string]any{"id_token": signed, "access_token": "synthetic-access", "refresh_token": "synthetic-refresh", "token_type": "Bearer", "expires_in": 900})
		case "/oauth2/userInfo":
			if f.infoUnavailable {
				w.WriteHeader(503)
				return
			}
			require.Equal(t, "Bearer synthetic-access", r.Header.Get("Authorization"))
			_ = json.NewEncoder(w).Encode(map[string]any{"sub": f.userInfoSubject, "email": "account@example.test", "email_verified": "true", "name": "Dev Account"})
		case "/oauth2/revoke":
			if f.revokeUnavailable {
				w.WriteHeader(503)
				return
			}
			require.NoError(t, r.ParseForm())
			require.Equal(t, "synthetic-refresh", r.PostForm.Get("token"))
			require.Equal(t, accountClientID, r.PostForm.Get("client_id"))
			f.revocations++
			w.WriteHeader(200)
		default:
			t.Errorf("unexpected provider path: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	require.NoError(t, err)
	f.app, err = NewDevelopmentAccountHandlers(t.Context(), AccountDeps{DB: handshakeTestDB(t), SigningSeed: []byte(strings.Repeat("a", 32)), HTTPClient: &http.Client{Transport: accountTransport{target}}})
	require.NoError(t, err)
	return f
}

func (f *accountFixture) request(method, path string, cookies []*http.Cookie, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if origin != "" {
		r.Header.Set("Origin", origin)
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	for _, c := range cookies {
		if c.MaxAge >= 0 {
			r.AddCookie(c)
		}
	}
	w := httptest.NewRecorder()
	f.app.ServeHTTP(w, r)
	return w
}
func (f *accountFixture) begin(t *testing.T) ([]*http.Cookie, string) {
	t.Helper()
	w := f.request("GET", "/v1/auth/oidc/start", nil, "")
	require.Equal(t, 302, w.Code)
	u, err := url.Parse(w.Header().Get("Location"))
	require.NoError(t, err)
	q := u.Query()
	require.Equal(t, "openid profile email", q.Get("scope"))
	require.Equal(t, "S256", q.Get("code_challenge_method"))
	require.Equal(t, "Google", q.Get("identity_provider"))
	f.mu.Lock()
	f.nonce = q.Get("nonce")
	f.challenge = q.Get("code_challenge")
	f.mu.Unlock()
	return w.Result().Cookies(), "/v1/auth/oidc/callback?code=synthetic-code&state=" + url.QueryEscape(q.Get("state"))
}

func TestAccountCognitoIdentityCannotCreateAClinicalSession(t *testing.T) {
	f := newAccountFixture(t)
	cookies, callback := f.begin(t)
	w := f.request("GET", callback, cookies, "")
	require.Equal(t, 303, w.Code)
	require.Equal(t, "/account", w.Header().Get("Location"))
	var minted []*http.Cookie
	for _, c := range w.Result().Cookies() {
		require.NotEqual(t, "helivanta_session", c.Name)
		if c.MaxAge > 0 {
			require.True(t, c.HttpOnly)
			require.True(t, c.Secure)
			require.Equal(t, "/", c.Path)
			require.Empty(t, c.Domain)
			require.LessOrEqual(t, c.MaxAge, 900)
			minted = append(minted, c)
		}
	}
	require.Len(t, minted, 3)
	me := f.request("GET", "/v1/auth/account", minted, "")
	require.Equal(t, 200, me.Code)
	require.JSONEq(t, `{"email":"account@example.test","name":"Dev Account"}`, me.Body.String())
	require.Equal(t, "private, no-store", me.Header().Get("Cache-Control"))
	replay := f.request("GET", callback, cookies, "")
	require.Equal(t, 303, replay.Code)
	require.Contains(t, replay.Header().Get("Location"), "/login")
	f.mu.Lock()
	require.Equal(t, 1, f.exchanges)
	f.mu.Unlock()
	require.Equal(t, 404, f.request("GET", "/v1/patients", minted, "").Code)
	require.Equal(t, 404, f.request("POST", "/v1/iam/me/tenant", minted, accountOrigin).Code)
	wrong := f.request("POST", "/v1/auth/account/sign-out", minted, "https://elsewhere.example")
	require.Equal(t, 403, wrong.Code)
	out := f.request("POST", "/v1/auth/account/sign-out", minted, accountOrigin)
	require.Equal(t, 200, out.Code)
	f.mu.Lock()
	require.Equal(t, 1, f.revocations)
	f.mu.Unlock()
	for _, c := range out.Result().Cookies() {
		require.Negative(t, c.MaxAge)
	}
	var response struct {
		Redirect string `json:"redirect"`
	}
	require.NoError(t, json.Unmarshal(out.Body.Bytes(), &response))
	require.True(t, strings.HasPrefix(response.Redirect, accountHosted+"/logout?"))
}
func TestAccountRefusesNonceAndProviderIdentitySubstitution(t *testing.T) {
	for _, mode := range []string{"nonce", "subject"} {
		t.Run(mode, func(t *testing.T) {
			f := newAccountFixture(t)
			cookies, callback := f.begin(t)
			f.mu.Lock()
			if mode == "nonce" {
				f.badNonce = true
			} else {
				f.userInfoSubject = handshakeTenantB
			}
			f.mu.Unlock()
			w := f.request("GET", callback, cookies, "")
			require.Equal(t, 303, w.Code)
			require.Contains(t, w.Header().Get("Location"), "/login")
			for _, c := range w.Result().Cookies() {
				require.LessOrEqual(t, c.MaxAge, 0)
			}
		})
	}
}
func TestAccountStartRequiresNavigationAndIgnoresNoClinicalCredentials(t *testing.T) {
	f := newAccountFixture(t)
	r := httptest.NewRequest("GET", "/v1/auth/oidc/start", nil)
	r.Header.Set("Sec-Fetch-Dest", "empty")
	w := httptest.NewRecorder()
	f.app.ServeHTTP(w, r)
	require.Equal(t, 204, w.Code)
	require.Empty(t, w.Result().Cookies())
	r = httptest.NewRequest("GET", "/v1/auth/account", nil)
	r.Header.Set("Authorization", "Bearer synthetic-access")
	w = httptest.NewRecorder()
	f.app.ServeHTTP(w, r)
	require.Equal(t, 401, w.Code)
	body, err := io.ReadAll(w.Result().Body)
	require.NoError(t, err)
	require.NotContains(t, string(body), "synthetic-access")
}

func TestAccountProviderOutageKeepsRevocationRetryPossible(t *testing.T) {
	f := newAccountFixture(t)
	cookies, callback := f.begin(t)
	signedIn := f.request("GET", callback, cookies, "")
	require.Equal(t, 303, signedIn.Code)
	var credentials []*http.Cookie
	for _, c := range signedIn.Result().Cookies() {
		if c.MaxAge > 0 {
			credentials = append(credentials, c)
		}
	}
	f.mu.Lock()
	f.infoUnavailable = true
	f.revokeUnavailable = true
	f.mu.Unlock()
	unavailable := f.request("GET", "/v1/auth/account", credentials, "")
	require.Equal(t, 503, unavailable.Code)
	require.Empty(t, unavailable.Result().Cookies())
	signout := f.request("POST", "/v1/auth/account/sign-out", credentials, accountOrigin)
	require.Equal(t, 503, signout.Code)
	for _, c := range signout.Result().Cookies() {
		require.NotEqual(t, refreshCookie, c.Name)
		require.Negative(t, c.MaxAge)
	}
	f.mu.Lock()
	f.revokeUnavailable = false
	f.mu.Unlock()
	require.Equal(t, 200, f.request("POST", "/v1/auth/account/sign-out", credentials, accountOrigin).Code)
}

func TestAccountAcceptsProviderSSOWithoutInventingFreshClinicalAssurance(t *testing.T) {
	f := newAccountFixture(t)
	f.mu.Lock()
	f.authTimeOffset = -time.Hour
	f.mu.Unlock()
	cookies, callback := f.begin(t)
	w := f.request("GET", callback, cookies, "")
	require.Equal(t, 303, w.Code)
	require.Equal(t, "/account", w.Header().Get("Location"))
	for _, c := range w.Result().Cookies() {
		require.NotEqual(t, "helivanta_session", c.Name)
	}
}
