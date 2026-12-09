package lambdahttp_test

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/lambdahttp"
)

func request() *events.LambdaFunctionURLRequest {
	return &events.LambdaFunctionURLRequest{
		Version: "2.0", RawPath: "/v1/patients", RawQueryString: "cursor=a%2Bb&tag=one&tag=two",
		Cookies:        []string{"hms_session=TEST-session", "hms_csrf=TEST-csrf"},
		Headers:        map[string]string{"host": "spoofed.invalid", "x-forwarded-for": "203.0.113.8", "x-real-ip": "203.0.113.9", "forwarded": "for=203.0.113.10", "x-forwarded-proto": "http", "origin": "https://dev.helivanta.app"},
		RequestContext: events.LambdaFunctionURLRequestContext{AccountID: "737498657979", DomainName: "testurl.lambda-url.ap-south-1.on.aws", HTTP: events.LambdaFunctionURLRequestContextHTTPDescription{Method: "POST", SourceIP: "192.0.2.10"}},
		Body:           "TEST body",
	}
}

func TestLambdaIngressPreservesCookiesQueryBodyAndAuthoritativePeer(t *testing.T) {
	type contextKey struct{}
	key := contextKey{}
	ctx := context.WithValue(t.Context(), key, "TEST context")
	called := false
	handler, err := lambdahttp.New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		require.Equal(t, "TEST context", r.Context().Value(key))
		require.Equal(t, "/v1/patients", r.URL.Path)
		require.Equal(t, "cursor=a%2Bb&tag=one&tag=two", r.URL.RawQuery)
		require.Equal(t, "testurl.lambda-url.ap-south-1.on.aws", r.Host)
		require.Equal(t, "192.0.2.10", r.RemoteAddr)
		require.NotNil(t, r.TLS)
		require.Equal(t, "hms_session=TEST-session; hms_csrf=TEST-csrf", r.Header.Get("Cookie"))
		for _, name := range []string{"Forwarded", "X-Forwarded-For", "X-Real-IP", "X-Forwarded-Proto", "X-Forwarded-Host"} {
			require.Empty(t, r.Header.Get(name), name)
		}
		require.Equal(t, "https://dev.helivanta.app", r.Header.Get("Origin"))
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, "TEST body", string(body))
		w.Header().Add("Set-Cookie", "hms_session=TEST-next; Secure; HttpOnly; SameSite=Lax")
		w.Header().Add("Set-Cookie", "hms_csrf=TEST-next-csrf; Secure; SameSite=Lax")
		w.Header().Set("Cache-Control", "private, no-store")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte{0, 0xff, 1, 0x80})
	}), "737498657979", "ap-south-1", 4096)
	require.NoError(t, err)
	event := request()
	result, err := handler(ctx, event)
	require.NoError(t, err)
	defer result.Close()
	raw, err := io.ReadAll(result.Body)
	require.NoError(t, err)
	require.True(t, called)
	require.Equal(t, http.StatusCreated, result.StatusCode)
	require.Equal(t, []byte{0, 0xff, 1, 0x80}, raw)
	require.Len(t, result.Cookies, 2)
	require.Equal(t, "private, no-store", result.Headers["Cache-Control"])
	require.Equal(t, "203.0.113.8", event.Headers["x-forwarded-for"], "adapter must not mutate the event")
}

func TestLambdaIngressRefusesMalformedOrForeignEventsBeforeCallingTheApp(t *testing.T) {
	for name, change := range map[string]func(*events.LambdaFunctionURLRequest){
		"wrong account": func(r *events.LambdaFunctionURLRequest) { r.RequestContext.AccountID = "111111111111" },
		"wrong region": func(r *events.LambdaFunctionURLRequest) {
			r.RequestContext.DomainName = "testurl.lambda-url.us-east-1.on.aws"
		},
		"untrusted domain": func(r *events.LambdaFunctionURLRequest) {
			r.RequestContext.DomainName = "testurl.lambda-url.ap-south-1.on.aws.evil.invalid"
		},
		"missing peer":        func(r *events.LambdaFunctionURLRequest) { r.RequestContext.HTTP.SourceIP = "" },
		"invalid peer":        func(r *events.LambdaFunctionURLRequest) { r.RequestContext.HTTP.SourceIP = "TEST private invalid peer" },
		"wrong event version": func(r *events.LambdaFunctionURLRequest) { r.Version = "1.0" },
		"malformed body": func(r *events.LambdaFunctionURLRequest) {
			r.IsBase64Encoded = true
			r.Body = "TEST-private-not-base64!"
		},
		"header injection": func(r *events.LambdaFunctionURLRequest) { r.Headers["origin"] = "TEST-private\r\nInjected: yes" },
		"ambiguous path":   func(r *events.LambdaFunctionURLRequest) { r.RawPath = "/v1/patients?private=hidden" },
	} {
		t.Run(name, func(t *testing.T) {
			called := false
			handler, err := lambdahttp.New(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }), "737498657979", "ap-south-1", 4096)
			require.NoError(t, err)
			event := request()
			change(event)
			result, err := handler(t.Context(), event)
			require.NoError(t, err)
			defer result.Close()
			body, err := io.ReadAll(result.Body)
			require.NoError(t, err)
			require.Equal(t, http.StatusBadRequest, result.StatusCode)
			require.False(t, called)
			require.NotContains(t, string(body), "TEST-private")
		})
	}
}

func TestLambdaIngressBoundsDecodedPayloadsWithoutPartialApplication(t *testing.T) {
	for _, encoded := range []bool{false, true} {
		called := false
		handler, err := lambdahttp.New(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }), "737498657979", "ap-south-1", 8)
		require.NoError(t, err)
		event := request()
		event.Body = strings.Repeat("x", 9)
		event.IsBase64Encoded = encoded
		if encoded {
			event.Body = base64.StdEncoding.EncodeToString([]byte(event.Body))
		}
		result, err := handler(t.Context(), event)
		require.NoError(t, err)
		defer result.Close()
		require.Equal(t, http.StatusRequestEntityTooLarge, result.StatusCode)
		require.False(t, called)
	}
}

func TestCloudFrontIngressUsesAuthenticatedCallerMetadataAndResourcePolicy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		caller string
		iam    *events.LambdaFunctionURLRequestContextAuthorizerIAMDescription
		status int
	}{
		{"service signer", "123456789012", &events.LambdaFunctionURLRequestContextAuthorizerIAMDescription{AccountID: "123456789012", UserARN: "arn:aws:sts::123456789012:assumed-role/TestServiceRole/test", UserID: "TEST-service:session"}, 200},
		{"missing IAM", "123456789012", nil, 400},
		{"mismatched IAM", "123456789012", &events.LambdaFunctionURLRequestContextAuthorizerIAMDescription{AccountID: "111111111111", UserARN: "TEST", UserID: "TEST"}, 400},
		{"anonymous", "anonymous", nil, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			handler, err := lambdahttp.NewCloudFront(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(200) }), "737498657979", "ap-south-1", 4096)
			require.NoError(t, err)
			e := request()
			e.RequestContext.AccountID = tc.caller
			e.RequestContext.Authorizer = &events.LambdaFunctionURLRequestContextAuthorizerDescription{IAM: tc.iam}
			response, err := handler(t.Context(), e)
			require.NoError(t, err)
			defer response.Close()
			require.Equal(t, tc.status, response.StatusCode)
			require.Equal(t, tc.status == 200, called)
		})
	}
}
