package authn

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

const cognitoTestIssuer = "https://cognito-idp.ap-south-1.amazonaws.com/ap-south-1_synthetic"
const cognitoTestClient = "syntheticcognitoclient"
const cognitoTestSubject = "019b92c7-3680-7000-8000-000000000001"

type cognitoTestTransport func(*http.Request) (*http.Response, error)

func (f cognitoTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func cognitoVerifierFixture(t *testing.T) (*testOIDCProvider, TokenVerifier) {
	t.Helper()
	p := newTestOIDCProvider(t)
	transport := cognitoTestTransport(func(request *http.Request) (*http.Response, error) {
		require.Equal(t, "cognito-idp.ap-south-1.amazonaws.com", request.URL.Host)
		local, err := url.Parse(p.issuer)
		require.NoError(t, err)
		cloned := request.Clone(request.Context())
		cloned.URL.Scheme, cloned.URL.Host = local.Scheme, local.Host
		cloned.URL.Path = "/.well-known/openid-configuration"
		if strings.HasSuffix(request.URL.Path, "/jwks.json") {
			cloned.URL.Path = "/oauth/v2/keys"
		}
		response, err := http.DefaultTransport.RoundTrip(cloned)
		if err != nil || cloned.URL.Path != "/.well-known/openid-configuration" {
			return response, err
		}
		var metadata map[string]any
		require.NoError(t, json.NewDecoder(response.Body).Decode(&metadata))
		require.NoError(t, response.Body.Close())
		metadata["issuer"] = cognitoTestIssuer
		metadata["jwks_uri"] = cognitoTestIssuer + "/.well-known/jwks.json"
		raw, err := json.Marshal(metadata)
		require.NoError(t, err)
		response.Body = io.NopCloser(strings.NewReader(string(raw)))
		response.ContentLength = int64(len(raw))
		return response, nil
	})
	ctx := oidc.ClientContext(t.Context(), &http.Client{Transport: transport})
	v, err := NewCognitoVerifier(ctx, cognitoTestIssuer, cognitoTestClient)
	require.NoError(t, err)
	return p, v
}

func cognitoClaims() jwt.MapClaims {
	now := time.Now().UTC()
	return jwt.MapClaims{
		"iss": cognitoTestIssuer, "aud": cognitoTestClient, "sub": cognitoTestSubject,
		"exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "auth_time": now.Add(-10 * time.Second).Unix(),
		"nonce": "synthetic-sealed-nonce", "token_use": "id",
		"cognito:groups": []string{"tenant_admin"}, "custom:tenant_id": "untrusted-tenant",
		"sid": "untrusted-session-id", "origin_jti": "untrusted-refresh-family",
	}
}

func signCognitoClaims(t *testing.T, p *testOIDCProvider, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = p.kid
	raw, err := token.SignedString(p.key)
	require.NoError(t, err)
	return raw
}

func TestCognitoVerifierProvesIdentityWithoutTenantSessionOrFactorAuthority(t *testing.T) {
	p, verifier := cognitoVerifierFixture(t)
	claims := cognitoClaims()
	principal, err := verifier.Verify(t.Context(), signCognitoClaims(t, p, claims))
	require.NoError(t, err)
	require.Equal(t, cognitoTestSubject, principal.Subject)
	require.Equal(t, claims["auth_time"], principal.AuthTime.Unix())
	require.Equal(t, "synthetic-sealed-nonce", principal.Nonce)
	require.Empty(t, principal.TenantID)
	require.Empty(t, principal.NativeSessionID, "neither sid nor origin_jti establishes per-session revocation evidence")
	require.Empty(t, principal.ZitadelSessionID)
	require.True(t, principal.IdleDeadline.IsZero(), "identity verification must not mint an application session")
}

func TestCognitoVerifierRejectsWrongIssuerAudiencePurposeSubjectAndAuthenticationTime(t *testing.T) {
	p, verifier := cognitoVerifierFixture(t)
	for name, mutate := range map[string]func(jwt.MapClaims){
		"access_token":       func(c jwt.MapClaims) { c["token_use"] = "access" },
		"missing_purpose":    func(c jwt.MapClaims) { delete(c, "token_use") },
		"wrong_audience":     func(c jwt.MapClaims) { c["aud"] = "other-client" },
		"multiple_audiences": func(c jwt.MapClaims) { c["aud"] = []string{cognitoTestClient, "other-client"} },
		"wrong_issuer":       func(c jwt.MapClaims) { c["iss"] = "https://untrusted.invalid" },
		"expired":            func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() },
		"missing_auth_time":  func(c jwt.MapClaims) { delete(c, "auth_time") },
		"future_auth_time":   func(c jwt.MapClaims) { c["auth_time"] = time.Now().Add(time.Minute).Unix() },
		"future_issue":       func(c jwt.MapClaims) { c["iat"] = time.Now().Add(time.Hour).Unix() },
		"invalid_subject":    func(c jwt.MapClaims) { c["sub"] = "not-a-cognito-subject" },
	} {
		t.Run(name, func(t *testing.T) {
			claims := cognitoClaims()
			mutate(claims)
			_, err := verifier.Verify(t.Context(), signCognitoClaims(t, p, claims))
			require.Error(t, err)
			require.NotContains(t, err.Error(), cognitoTestSubject)
		})
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, cognitoClaims())
	raw, err := token.SignedString([]byte("synthetic-hmac-secret"))
	require.NoError(t, err)
	_, err = verifier.Verify(t.Context(), raw)
	require.Error(t, err, "a symmetric token cannot replace the provider's RS256 proof")
}

func TestCognitoVerifierRefusesUntrustedDiscoveryConfiguration(t *testing.T) {
	for _, issuer := range []string{"", "http://cognito-idp.ap-south-1.amazonaws.com/ap-south-1_synthetic", "https://untrusted.invalid/pool", cognitoTestIssuer + "?redirect=elsewhere", cognitoTestIssuer + "/"} {
		_, err := NewCognitoVerifier(t.Context(), issuer, cognitoTestClient)
		require.Error(t, err)
	}
	_, err := NewCognitoVerifier(t.Context(), cognitoTestIssuer, "")
	require.Error(t, err)
}
