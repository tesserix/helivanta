package lambdahttp_test

import (
	"io"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambdaurl"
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
		require.Equal(t, "Bearer TEST-user-session", r.Header.Get("Authorization"))
		require.Equal(t, "hms_session=TEST-session; hms_csrf=TEST-csrf", r.Header.Get("Cookie"))
		for _, name := range []string{"X-Helivanta-Session-Authorization", "X-Amz-Security-Token", "X-Amz-Date", "X-Amz-Content-Sha256"} {
			require.Empty(t, r.Header.Get(name), name)
		}
		raw, ok := lambdaurl.RequestFromContext(r.Context())
		require.True(t, ok)
		require.Nil(t, raw.RequestContext.Authorizer, "application context must not retain workload credential metadata")
		require.NotContains(t, raw.Headers, "x-amz-security-token")
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, "TEST body", string(body))
		require.Equal(t, "cursor=a%2Bb&tag=one&tag=two", r.URL.RawQuery)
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
