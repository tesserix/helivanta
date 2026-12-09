package lambdahttp_test

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"io"
	"net/http"
	"net/http/httputil"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/lambdahttp"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSignedLambdaTransportPreservesSessionCommandAndPayloadWhileSigningTheAWSHop(t *testing.T) {
	provider := aws.CredentialsProviderFunc(func(_ context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: "TESTKEY", SecretAccessKey: "TEST-signing-key", SessionToken: "TEST-session-token"}, nil
	})
	called := false
	next := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		require.Equal(t, "a=%2B&tag=one&tag=two", r.URL.RawQuery)
		require.Equal(t, "/v1/pharmacy/orders", r.URL.Path)
		require.Contains(t, r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=TESTKEY/")
		require.Contains(t, r.Header.Get("Authorization"), "/ap-south-1/lambda/aws4_request")
		require.Contains(t, r.Header.Get("Authorization"), "x-helivanta-session-authorization", "the relayed user credential must be covered by the AWS signature")
		require.Equal(t, "Bearer TEST-caller-session", r.Header.Get("X-Helivanta-Session-Authorization"))
		require.Equal(t, "hms_session=TEST-cookie", r.Header.Get("Cookie"))
		require.Equal(t, "TEST-command", r.Header.Get("Idempotency-Key"))
		require.Equal(t, "TEST-session-token", r.Header.Get("X-Amz-Security-Token"))
		require.Len(t, r.Header.Get("X-Amz-Content-Sha256"), 64)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, `{"quantity":7}`, string(body))
		require.Nil(t, r.GetBody, "consequential writes must not acquire an automatic replay")
		return &http.Response{StatusCode: 204, Header: make(http.Header), Body: http.NoBody, Request: r}, nil
	})
	transport, err := lambdahttp.NewSignedTransport("ap-south-1", provider, next, 4096)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), "PUT", "https://testowner.lambda-url.ap-south-1.on.aws/v1/pharmacy/orders?a=%2B&tag=one&tag=two", strings.NewReader(`{"quantity":7}`))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer TEST-caller-session")
	req.Header.Set("X-Helivanta-Session-Authorization", "Bearer TEST-spoofed-relay")
	req.Header.Set("Cookie", "hms_session=TEST-cookie")
	req.Header.Set("Idempotency-Key", "TEST-command")
	_, err = transport.RoundTrip(req)
	require.NoError(t, err)
	require.True(t, called)
	require.Equal(t, "Bearer TEST-caller-session", req.Header.Get("Authorization"))
}

func TestSignedLambdaTransportRefusesForeignOriginsBeforeCredentialsOrNetwork(t *testing.T) {
	for _, origin := range []string{"http://testowner.lambda-url.ap-south-1.on.aws", "https://owner.example.invalid", "https://testowner.lambda-url.us-east-1.on.aws", "https://testowner.lambda-url.ap-south-1.on.aws.evil.invalid"} {
		t.Run(origin, func(t *testing.T) {
			credentials, requests := 0, 0
			provider := aws.CredentialsProviderFunc(func(_ context.Context) (aws.Credentials, error) { credentials++; return aws.Credentials{}, nil })
			transport, err := lambdahttp.NewSignedTransport("ap-south-1", provider, roundTripFunc(func(*http.Request) (*http.Response, error) { requests++; return nil, nil }), 4096)
			require.NoError(t, err)
			req, err := http.NewRequestWithContext(t.Context(), "GET", origin+"/readyz", nil)
			require.NoError(t, err)
			_, err = transport.RoundTrip(req)
			require.Error(t, err)
			require.Zero(t, credentials)
			require.Zero(t, requests)
		})
	}
}

func TestSignedLambdaTransportKeepsCredentialFailuresPrivateAndNeverSends(t *testing.T) {
	provider := aws.CredentialsProviderFunc(func(_ context.Context) (aws.Credentials, error) {
		return aws.Credentials{}, errors.New("TEST-private-credential-provider")
	})
	called := false
	transport, err := lambdahttp.NewSignedTransport("ap-south-1", provider, roundTripFunc(func(*http.Request) (*http.Response, error) { called = true; return nil, nil }), 4096)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), "GET", "https://testowner.lambda-url.ap-south-1.on.aws/readyz", nil)
	require.NoError(t, err)
	_, err = transport.RoundTrip(req)
	require.Error(t, err)
	require.NotContains(t, err.Error(), "TEST-private")
	require.False(t, called)
}

func TestSignedLambdaTransportSignatureSurvivesHTTPEncoding(t *testing.T) {
	credential := aws.Credentials{AccessKeyID: "TESTKEY", SecretAccessKey: "TEST-signing-key", SessionToken: "TEST-session-token"}
	provider := aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) { return credential, nil })
	wire := roundTripFunc(func(sent *http.Request) (*http.Response, error) {
		encoded, err := httputil.DumpRequestOut(sent, true)
		require.NoError(t, err)
		received, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(encoded)))
		require.NoError(t, err)
		received.URL.Scheme = "https"
		received.URL.Host = received.Host
		actual := received.Header.Get("Authorization")
		signedAt, err := time.Parse("20060102T150405Z", received.Header.Get("X-Amz-Date"))
		require.NoError(t, err)
		signedNames := strings.Split(strings.Split(strings.Split(actual, "SignedHeaders=")[1], ",")[0], ";")
		selected := make(http.Header)
		for _, name := range signedNames {
			if name != "host" {
				selected[http.CanonicalHeaderKey(name)] = received.Header.Values(name)
			}
		}
		received.Header = selected
		require.Empty(t, sent.Header.Get("X-Forwarded-For"), "proxy addresses must not be signed or relayed as end-user authority")
		require.Empty(t, sent.Header.Get("X-Amzn-Cipher-Suite"), "AWS frontdoor metadata belongs to its own hop")
		require.NoError(t, v4.NewSigner().SignHTTP(t.Context(), credential, received, received.Header.Get("X-Amz-Content-Sha256"), "lambda", "ap-south-1", signedAt))
		require.Equal(t, received.Header.Get("Authorization"), actual, "wire encoding must not change any signed header")
		return &http.Response{StatusCode: 204, Header: make(http.Header), Body: http.NoBody, Request: sent}, nil
	})
	transport, err := lambdahttp.NewSignedTransport("ap-south-1", provider, wire, 4096)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), "GET", "https://testowner.lambda-url.ap-south-1.on.aws/v1/auth/oidc/start", nil)
	require.NoError(t, err)
	req.Header.Set("Host", "testgateway.lambda-url.ap-south-1.on.aws")
	req.Header.Set("X-Forwarded-For", "203.0.113.10")
	req.Header.Set("X-Amzn-Cipher-Suite", "previous-hop-cipher")
	req.Header.Set("Content-Length", "0")
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential=previous-hop")
	_, err = transport.RoundTrip(req)
	require.NoError(t, err)
}
