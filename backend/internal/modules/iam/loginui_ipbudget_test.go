package iam

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/pkg/ratelimit"
)

// authRequestRouter serves GET /v1/auth/login/request/:id against a fake
// Zitadel under the given rule, and reads it as if from remote.
func authRequestRouter(t *testing.T, rule ratelimit.Rule) func(remote string) int {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authRequest":{"id":"V2_abc","clientId":"cid-1","redirectUri":"https://hms.test/cb","scope":["openid"]}}`))
	})
	h := NewLoginUIHandlers(newZitadelTestClient(t, mux), nil, ratelimit.NewMemory(1000), rule, ratelimit.Rule{})
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/v1/auth/login/request/:id", h.AuthRequest)
	return func(remote string) int {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/auth/login/request/V2_abc", nil)
		req.RemoteAddr = remote + ":40000"
		r.ServeHTTP(w, req)
		return w.Code
	}
}

// TestSignInIPRuleAdmitsAShiftChangeFromOneAddress is #1278's claim: a ward's
// worth of people behind one hospital address open the sign-in page in the
// same second and none is refused, where the per-subject login rule the page
// used before refused all but ten.
func TestSignInIPRuleAdmitsAShiftChangeFromOneAddress(t *testing.T) {
	// bootstrap.SignInIPRateLimitRule and LoginRateLimitRule at their
	// defaults; bootstrap's own test pins these values (iam cannot import it).
	signInIP := ratelimit.Rule{Rate: 300, Burst: 60, Per: time.Minute}
	perSubject := ratelimit.Rule{Rate: 20, Burst: 10, Per: time.Minute}
	const ward = 60

	read := authRequestRouter(t, signInIP)
	for i := range ward {
		require.Equal(t, http.StatusOK, read("198.51.100.20"), "sign-in %d of %d from one address", i+1, ward)
	}
	require.Equal(t, http.StatusTooManyRequests, read("198.51.100.20"), "a flood beyond the burst is still refused")
	require.Equal(t, http.StatusOK, read("198.51.100.21"), "another address keeps its own budget")

	// The old rule refuses the same shift change: what makes this test able to fail.
	old := authRequestRouter(t, perSubject)
	refused := 0
	for range ward {
		if old("198.51.100.20") == http.StatusTooManyRequests {
			refused++
		}
	}
	require.Equal(t, ward-10, refused)
}

func TestIPClass(t *testing.T) {
	for raw, want := range map[string]string{
		"127.0.0.6":     "loopback",
		"::1":           "loopback",
		"10.20.3.4":     "private",
		"192.168.1.9":   "private",
		"fe80::1":       "private",
		"203.0.113.7":   "public",
		"2001:db8::1":   "public",
		"":              "invalid",
		"not-an-ip":     "invalid",
		"10.0.0.1:8080": "invalid",
	} {
		require.Equal(t, want, ipClass(raw), raw)
	}
}

// TestAuthRequestLogNamesAddressClassesNotAddresses pins spec D2: the log
// line that answers "is the per-IP key the real client" carries classes and
// never the address itself.
func TestAuthRequestLogNamesAddressClassesNotAddresses(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	read := authRequestRouter(t, ratelimit.Rule{Rate: 100, Burst: 100, Per: time.Minute})
	require.Equal(t, http.StatusOK, read("203.0.113.44"))

	var line map[string]any
	for _, raw := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil && m["msg"] == "login: auth request read" {
			line = m
		}
	}
	require.NotNil(t, line, "the auth request read line was not logged: %s", buf.String())
	require.Equal(t, "public", line["client_ip_class"])
	require.Equal(t, "public", line["peer_class"])
	require.NotContains(t, buf.String(), "203.0.113.44")
}
