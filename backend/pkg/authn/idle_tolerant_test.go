package authn_test

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/session"
)

type revokedAt time.Time

func (r revokedAt) RevokedAfter(context.Context, string) (time.Time, error) {
	return time.Time(r), nil
}

// #915 I1: idle teardown must still be able to sign out, so the one sign-out
// route tolerates a passed idle deadline. Everything else stays enforced:
// signature and exp (the verifier), the watermark, and idle on every other
// route the same middleware guards.
func TestIdleTolerantRouteAdmitsOnlyThatRouteAndOnlyPastIdle(t *testing.T) {
	signer, verifier := newSessionSignerVerifier(t)
	gin.SetMode(gin.TestMode)
	build := func(rev authn.RevocationChecker) *gin.Engine {
		r := gin.New()
		g := r.Group("/v1", authn.Middleware(authn.NewSessionVerifier(verifier), rev,
			authn.IdleTolerantRoute(http.MethodPost, "/v1/iam/me/sign-out")))
		ok := func(c *gin.Context) { c.Status(http.StatusOK) }
		g.POST("/iam/me/sign-out", ok)
		g.POST("/iam/me/other", ok)
		g.GET("/iam/me/sign-out", ok)
		return r
	}
	do := func(r *gin.Engine, method, path, token string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, nil)
		req.AddCookie(&http.Cookie{Name: authn.SessionCookie, Value: token})
		r.ServeHTTP(w, req)
		return w.Code
	}
	idle, err := signer.Mint("user-1", "tenant-1", time.Now(), time.Now().Add(-time.Minute), "", "")
	require.NoError(t, err)
	r := build(neverRevoked{})

	require.Equal(t, http.StatusOK, do(r, http.MethodPost, "/v1/iam/me/sign-out", idle), "an idle session can still sign out")
	require.Equal(t, http.StatusUnauthorized, do(r, http.MethodPost, "/v1/iam/me/other", idle), "other routes still refuse it")
	require.Equal(t, http.StatusUnauthorized, do(r, http.MethodGet, "/v1/iam/me/sign-out", idle), "only the named method")
	require.Equal(t, http.StatusUnauthorized, do(r, http.MethodPost, "/v1/iam/me/sign-out", idle+"x"), "the signature is still checked")
	require.Equal(t, http.StatusUnauthorized,
		do(build(revokedAt(time.Now().Add(time.Hour))), http.MethodPost, "/v1/iam/me/sign-out", idle),
		"a revoked session is still refused")
}

// exp is the verifier's, which the option never reaches past: a real
// session past exp is refused on the sign-out route too.
func TestIdleTolerantRouteStillRefusesAnExpiredToken(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	signer, err := session.NewSigner(priv, sessionTestKID, sessionTestIssuer, time.Second)
	require.NoError(t, err)
	verifier, err := session.NewVerifier(pub, sessionTestKID, sessionTestIssuer)
	require.NoError(t, err)
	token, err := signer.Mint("user-1", "tenant-1", time.Now(), time.Now().Add(-time.Minute), "", "")
	require.NoError(t, err)
	time.Sleep(2100 * time.Millisecond)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/v1/iam/me/sign-out", authn.Middleware(authn.NewSessionVerifier(verifier), neverRevoked{},
		authn.IdleTolerantRoute(http.MethodPost, "/v1/iam/me/sign-out")), func(c *gin.Context) { c.Status(http.StatusOK) })
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/iam/me/sign-out", nil)
	req.AddCookie(&http.Cookie{Name: authn.SessionCookie, Value: token})
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)
	// Told apart from a bad credential, so /logout can know it is dead.
	require.JSONEq(t, `{"error":"session_expired","message":"your session has expired"}`, w.Body.String())

	// A token signed by another key is never reported as merely expired.
	_, otherPriv, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	other, err := session.NewSigner(otherPriv, sessionTestKID, sessionTestIssuer, time.Second)
	require.NoError(t, err)
	forged, err := other.Mint("user-1", "tenant-1", time.Now(), time.Now().Add(time.Hour), "", "")
	require.NoError(t, err)
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/iam/me/sign-out", nil)
	req.AddCookie(&http.Cookie{Name: authn.SessionCookie, Value: forged})
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)
	require.JSONEq(t, `{"error":"unauthenticated","message":"invalid credentials"}`, w.Body.String())
}

// #915: the shell's helivanta_signout_pending cookie holds a token only so
// "Sign out again" can revoke it; it is never read as a session, here or on
// the sign-out route.
func TestThePendingSignOutCookieNeverAuthenticates(t *testing.T) {
	signer, verifier := newSessionSignerVerifier(t)
	token, err := signer.Mint("user-1", "tenant-1", time.Now(), time.Now().Add(time.Hour), "", "")
	require.NoError(t, err)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/v1/iam/me/sign-out", authn.Middleware(authn.NewSessionVerifier(verifier), neverRevoked{},
		authn.IdleTolerantRoute(http.MethodPost, "/v1/iam/me/sign-out")), func(c *gin.Context) { c.Status(http.StatusOK) })
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/iam/me/sign-out", nil)
	req.AddCookie(&http.Cookie{Name: "helivanta_signout_pending", Value: token})
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)
}
