package lambdahttp_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambdaurl"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/lambdahttp"
)

const gatewayRoleID = "AROAAAAAAAAAAAAAAAAAA"

func ownerRequest() *events.LambdaFunctionURLRequest {
	event := request()
	event.RequestContext.Authorizer = &events.LambdaFunctionURLRequestContextAuthorizerDescription{
		IAM: &events.LambdaFunctionURLRequestContextAuthorizerIAMDescription{
			AccountID: "737498657979",
			UserID:    gatewayRoleID + ":helivanta-development-global-api",
			UserARN:   "arn:aws:sts::737498657979:assumed-role/helivanta-development-global-api/helivanta-development-global-api",
		},
	}
	event.Headers["authorization"] = "AWS4-HMAC-SHA256 TEST-signature"
	event.Headers["x-amz-security-token"] = "TEST-private-workload-token"
	event.Headers["x-amz-date"] = "20261208T000000Z"
	event.Headers["x-amz-content-sha256"] = "TEST-payload-hash"
	event.Headers["x-helivanta-session-authorization"] = "Bearer TEST-user-session"
	return event
}

func TestOwnerIngressRestoresUserCredentialOnlyFromExpectedGateway(t *testing.T) {
	called := false
	handler, err := lambdahttp.NewOwner(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		assert.Equal(t, "Bearer TEST-user-session", r.Header.Get("Authorization"))
		assert.Equal(t, "hms_session=TEST-session; hms_csrf=TEST-csrf", r.Header.Get("Cookie"))
		for _, name := range []string{"X-Helivanta-Session-Authorization", "X-Amz-Security-Token", "X-Amz-Date", "X-Amz-Content-Sha256"} {
			assert.Empty(t, r.Header.Get(name), name)
		}
		raw, ok := lambdaurl.RequestFromContext(r.Context())
		if assert.True(t, ok) {
			assert.Nil(t, raw.RequestContext.Authorizer, "application context must not retain workload credential metadata")
			assert.NotContains(t, raw.Headers, "x-amz-security-token")
		}
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.Equal(t, "TEST body", string(body))
		assert.Equal(t, "cursor=a%2Bb&tag=one&tag=two", r.URL.RawQuery)
		w.WriteHeader(http.StatusNoContent)
	}), "737498657979", "ap-south-1", gatewayRoleID, 4096)
	require.NoError(t, err)
	event := ownerRequest()
	response, err := handler(t.Context(), event)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, response.Close()) })
	_, err = io.ReadAll(response.Body)
	require.NoError(t, err)
	require.True(t, called)
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	require.Equal(t, "AWS4-HMAC-SHA256 TEST-signature", event.Headers["authorization"], "source event remains unchanged")
	require.NotNil(t, event.RequestContext.Authorizer)
}

func TestOwnerIngressRefusesUnprovenGatewayBeforeApplication(t *testing.T) {
	for name, change := range map[string]func(*events.LambdaFunctionURLRequest){
		"no authorizer":   func(e *events.LambdaFunctionURLRequest) { e.RequestContext.Authorizer = nil },
		"no IAM proof":    func(e *events.LambdaFunctionURLRequest) { e.RequestContext.Authorizer.IAM = nil },
		"foreign account": func(e *events.LambdaFunctionURLRequest) { e.RequestContext.Authorizer.IAM.AccountID = "111111111111" },
		"foreign principal ARN": func(e *events.LambdaFunctionURLRequest) {
			e.RequestContext.Authorizer.IAM.UserARN = strings.Replace(e.RequestContext.Authorizer.IAM.UserARN, "737498657979", "111111111111", 1)
		},
		"recreated role with same name": func(e *events.LambdaFunctionURLRequest) {
			e.RequestContext.Authorizer.IAM.UserID = "AROABBBBBBBBBBBBBBBBB:helivanta-development-global-api"
		},
		"role ID prefix spoof": func(e *events.LambdaFunctionURLRequest) {
			e.RequestContext.Authorizer.IAM.UserID = gatewayRoleID + "SPOOF:helivanta-development-global-api"
		},
		"inconsistent session": func(e *events.LambdaFunctionURLRequest) {
			e.RequestContext.Authorizer.IAM.UserID = gatewayRoleID + ":another-session"
		},
		"IAM user": func(e *events.LambdaFunctionURLRequest) {
			e.RequestContext.Authorizer.IAM.UserARN = "arn:aws:iam::737498657979:user/TEST-user"
		},
	} {
		t.Run(name, func(t *testing.T) {
			called := false
			handler, err := lambdahttp.NewOwner(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }), "737498657979", "ap-south-1", gatewayRoleID, 4096)
			require.NoError(t, err)
			event := ownerRequest()
			change(event)
			response, err := handler(t.Context(), event)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, response.Close()) })
			body, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			require.Equal(t, http.StatusForbidden, response.StatusCode)
			require.False(t, called)
			require.NotContains(t, string(body), "TEST-")
			require.Equal(t, "no-store", response.Headers["Cache-Control"])
		})
	}
}

func TestOwnerIngressRejectsAmbiguousAndMalformedRelaysBeforeApplication(t *testing.T) {
	for name, change := range map[string]func(*events.LambdaFunctionURLRequest){
		"empty": func(e *events.LambdaFunctionURLRequest) { e.Headers["x-helivanta-session-authorization"] = "" },
		"wrong scheme": func(e *events.LambdaFunctionURLRequest) {
			e.Headers["x-helivanta-session-authorization"] = "Basic TEST-user-session"
		},
		"combined credentials": func(e *events.LambdaFunctionURLRequest) {
			e.Headers["x-helivanta-session-authorization"] = "Bearer TEST-one,Bearer TEST-two"
		},
		"padded whitespace": func(e *events.LambdaFunctionURLRequest) {
			e.Headers["x-helivanta-session-authorization"] = "Bearer  TEST-user-session"
		},
		"injection": func(e *events.LambdaFunctionURLRequest) {
			e.Headers["x-helivanta-session-authorization"] = "Bearer TEST-user\r\nInjected: true"
		},
		"oversized": func(e *events.LambdaFunctionURLRequest) {
			e.Headers["x-helivanta-session-authorization"] = "Bearer " + strings.Repeat("x", 16<<10)
		},
		"duplicate casing": func(e *events.LambdaFunctionURLRequest) {
			e.Headers["X-Helivanta-Session-Authorization"] = "Bearer TEST-other"
		},
		"duplicate AWS authorization": func(e *events.LambdaFunctionURLRequest) { e.Headers["Authorization"] = "Bearer TEST-other" },
		"malformed stripped credential": func(e *events.LambdaFunctionURLRequest) {
			e.Headers["x-amz-security-token"] = "TEST-private\r\nInjected: true"
		},
	} {
		t.Run(name, func(t *testing.T) {
			called := false
			handler, err := lambdahttp.NewOwner(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }), "737498657979", "ap-south-1", gatewayRoleID, 4096)
			require.NoError(t, err)
			event := ownerRequest()
			change(event)
			response, err := handler(t.Context(), event)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, response.Close()) })
			require.Equal(t, http.StatusBadRequest, response.StatusCode)
			require.False(t, called)
		})
	}
}

func TestOwnerIngressLeavesCookieAndPublicRouteAuthenticationToApplication(t *testing.T) {
	for _, cookie := range []bool{false, true} {
		handler, err := lambdahttp.NewOwner(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Empty(t, r.Header.Get("Authorization"), "SigV4 is never a user credential")
			assert.Equal(t, cookie, r.Header.Get("Cookie") != "")
			w.WriteHeader(http.StatusUnauthorized)
		}), "737498657979", "ap-south-1", gatewayRoleID, 4096)
		require.NoError(t, err)
		event := ownerRequest()
		delete(event.Headers, "x-helivanta-session-authorization")
		if !cookie {
			event.Cookies = nil
		}
		response, err := handler(t.Context(), event)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, response.Close()) })
		_, err = io.ReadAll(response.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusUnauthorized, response.StatusCode, "gateway proof does not replace user authentication")
	}
}

func TestOwnerIngressRequiresImmutableRoleIdentityAtConstruction(t *testing.T) {
	for _, role := range []string{"", "helivanta-development-global-api", "arn:aws:iam::737498657979:role/helivanta-development-global-api", "AROAshort", gatewayRoleID + "extra"} {
		handler, err := lambdahttp.NewOwner(http.NotFoundHandler(), "737498657979", "ap-south-1", role, 4096)
		require.Error(t, err)
		require.Nil(t, handler)
	}
}
