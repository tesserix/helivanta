package authn

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
)

var cognitoDevelopmentIssuer = regexp.MustCompile(`^https://cognito-idp\.ap-south-1\.amazonaws\.com/ap-south-1_[A-Za-z0-9]{1,55}$`)
var cognitoClientID = regexp.MustCompile(`^[a-z0-9]{1,128}$`)

type cognitoVerifier struct {
	verifier *oidc.IDTokenVerifier
	clientID string
}

// NewCognitoVerifier pins development identity to Mumbai Cognito, its exact JWKS URL, RS256 and one client.
// It does not infer tenant membership, a native-session receipt or MFA from provider claims.
func NewCognitoVerifier(ctx context.Context, issuerURL, clientID string) (TokenVerifier, error) {
	if !cognitoDevelopmentIssuer.MatchString(issuerURL) || !cognitoClientID.MatchString(clientID) {
		return nil, errors.New("authn: Cognito development identity configuration invalid")
	}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("authn: Cognito identity endpoint redirect refused")
	}}
	if supplied, ok := ctx.Value(oauth2.HTTPClient).(*http.Client); ok && supplied != nil {
		client.Transport = supplied.Transport
	}
	clientCtx := oidc.ClientContext(ctx, client)
	discoveryCtx, cancel := context.WithTimeout(clientCtx, 5*time.Second)
	defer cancel()
	provider, err := oidc.NewProvider(discoveryCtx, issuerURL)
	if err != nil {
		return nil, errors.New("authn: Cognito discovery unavailable")
	}
	var metadata struct {
		JWKS string `json:"jwks_uri"`
	}
	if provider.Claims(&metadata) != nil || metadata.JWKS != issuerURL+"/.well-known/jwks.json" {
		return nil, errors.New("authn: Cognito key endpoint invalid")
	}
	return &cognitoVerifier{
		verifier: provider.VerifierContext(clientCtx, &oidc.Config{ClientID: clientID, SupportedSigningAlgs: []string{oidc.RS256}}),
		clientID: clientID,
	}, nil
}

func (v *cognitoVerifier) Verify(ctx context.Context, raw string) (Principal, error) {
	untrusted := errors.New("authn: Cognito identity token invalid")
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	token, err := v.verifier.Verify(ctx, raw)
	if err != nil {
		return Principal{}, untrusted
	}
	var claims struct {
		Audience string `json:"aud"`
		Use      string `json:"token_use"`
		AuthTime int64  `json:"auth_time"`
		IssuedAt int64  `json:"iat"`
		Expiry   int64  `json:"exp"`
	}
	if token.Claims(&claims) != nil || claims.Audience != v.clientID || claims.Use != "id" ||
		claims.AuthTime <= 0 || claims.AuthTime > claims.IssuedAt || claims.Expiry <= claims.IssuedAt ||
		claims.IssuedAt > time.Now().Add(30*time.Second).Unix() {
		return Principal{}, untrusted
	}
	subject, err := uuid.Parse(token.Subject)
	if err != nil || subject == uuid.Nil || subject.String() != token.Subject {
		return Principal{}, untrusted
	}
	return Principal{Subject: token.Subject, Nonce: token.Nonce, AuthTime: time.Unix(claims.AuthTime, 0).UTC()}, nil
}
