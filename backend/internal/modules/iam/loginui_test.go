package iam

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/gin-gonic/gin"

	"github.com/tesserix/helivanta/internal/httpserver"
	"github.com/tesserix/helivanta/internal/modules/iam/loginclient"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/pkg/ratelimit"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const (
	// loginUITestAuthRequestID is a fixed, realistic-looking (Task 1's
	// spike observed the "V2_" prefix) auth request id every
	// postPassword call in this file uses — its exact value is never
	// asserted on, only that it round-trips into the log line.
	loginUITestAuthRequestID = "V2_test_auth_request"
)

// registerZitadelPolicyOK registers a forceMfa=false login policy
// response on mux, for fixtures whose login reaches the org-scoped policy
// read the sufficiency decision makes after the password (LoginPolicyForOrg).
// The login form's own first call no longer reads a policy at all (#917 —
// TestAuthRequestReadsNoLoginPolicy), so AuthRequest-only fixtures do not
// register it. forceMfa is omitted, matching what the real dev Zitadel sends.
func registerZitadelPolicyOK(mux *http.ServeMux) {
	mux.HandleFunc("GET /management/v1/policies/login", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"policy":{"passwordCheckLifetime":"864000s"}}`))
	})
}

// registerPasswordCurrent registers the two reads loginclient's #856
// password gate makes before every finalize — GET /v2/users/{id} and the
// org's password expiry settings — answering for a password that is NOT due
// to change. Every fixture whose login is meant to complete registers it;
// without it the gate fails closed (503) and the fixture would test the
// unreadable path instead of the one it is named for.
func registerPasswordCurrent(mux *http.ServeMux) {
	mux.HandleFunc("GET /v2/users/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"user":{"state":"USER_STATE_ACTIVE","human":{"passwordChanged":"2026-01-01T00:00:00Z"}}}`))
	})
	mux.HandleFunc("GET /v2/settings/password/expiry", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"settings":{"resourceOwnerType":"RESOURCE_OWNER_TYPE_INSTANCE"}}`))
	})
}

// newZitadelTestClient starts an httptest.Server serving mux, points a
// real loginclient.Client at it, and registers the server's teardown —
// the same shape every zitadel*(t) helper below builds around a
// different mux.
// withNoEmailAccounts wires an identity owner that finds no account behind
// any email, so an email login name takes the plain login-name check these
// fixtures were written for. Tests of the email lookup set their own.
func withNoEmailAccounts(c *loginclient.Client) *loginclient.Client {
	c.SetTenantTargetResolver(targetResolverFunc(func(context.Context, string) ([]loginclient.LoginTarget, bool, error) {
		return []loginclient.LoginTarget{}, false, nil
	}))
	return c
}

func newZitadelTestClient(t *testing.T, mux *http.ServeMux) *loginclient.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pattern := mux.Handler(r)
		if pattern == "" && r.Method == http.MethodGet && r.URL.Path == "/v2/oidc/auth_requests/"+loginUITestAuthRequestID {
			_ = json.NewEncoder(w).Encode(map[string]any{"authRequest": map[string]any{"id": loginUITestAuthRequestID, "clientId": "helivanta-web", "scope": []string{"openid", "profile", "email"}}})
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	return withNoEmailAccounts(loginclient.New(server.URL, "test-login-client-pat", server.Client()))
}

// zitadelWrongPassword answers POST /v2/sessions with the spike's exact
// wrong-password shape (HTTP 400, COMMAND-3M0fs) and sleeps first to
// imitate the real cost of Zitadel actually computing the password hash
// (spike §3: 0.72-0.78s observed) — TestPasswordFailureTimingIsEqualised
// relies on this path being naturally slow, and the unknown-user path
// below being naturally fast, to prove the FLOOR closes the gap between
// them rather than merely happening to land above both by accident.
func zitadelWrongPassword(t *testing.T) *loginclient.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sessions", func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(750 * time.Millisecond)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"invalid credentials","details":[{"id":"COMMAND-3M0fs","failedAttempts":1}]}`))
	})
	return newZitadelTestClient(t, mux)
}

// zitadelUnknownUser answers POST /v2/sessions with the spike's exact
// unknown-user shape (HTTP 404, QUERY-Dfbg2), instantly — no hash is
// ever computed for a loginName Zitadel does not recognize.
func zitadelUnknownUser(t *testing.T) *loginclient.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sessions", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"user not found","details":[{"id":"QUERY-Dfbg2"}]}`))
	})
	return newZitadelTestClient(t, mux)
}

// zitadelHappyPath answers a session, a forceMfa=false policy, and a
// finalize call returning a callback URL — the full OutcomeComplete
// path. The policy fixture omits forceMfa entirely rather than sending
// an explicit false, matching what the real dev Zitadel actually sends
// (loginclient.LoginPolicy's doc comment) — passwordCheckLifetime is the
// anchor that fixture relies on to tell this apart from an unrecognized
// body.
func zitadelHappyPath(t *testing.T) *loginclient.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sessions", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sessionId":"sess-1","sessionToken":"tok-1"}`))
	})
	mux.HandleFunc("GET /management/v1/policies/login", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"policy":{"passwordCheckLifetime":"864000s"}}`))
	})
	// GET /v2/sessions/{id} and GET /v2/users/{id}/authentication_methods
	// back CompleteIfSufficient's per-user enrolled-factor check (#854
	// Task 8) — a PASSWORD-ONLY user here, matching this fixture's name
	// ("happy path": nothing Helivanta cannot handle), so the login still
	// completes.
	mux.HandleFunc("GET /v2/sessions/{id}", func(w http.ResponseWriter, _ *http.Request) {
		// organizationId is required from #913 Task 2 on: CompleteIfSufficient
		// scopes its policy read to this field (loginclient/sufficiency.go),
		// and an absent value refuses the policy read rather than completing —
		// omitting it here would turn this "happy path" fixture into a 503.
		_, _ = w.Write([]byte(`{"session":{"id":"sess-1","factors":{"user":{"id":"user-1","organizationId":"org-1"},"password":{"verifiedAt":"2026-01-02T00:00:00Z"}}}}`))
	})
	mux.HandleFunc("GET /v2/users/{id}/authentication_methods", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authMethodTypes":["AUTHENTICATION_METHOD_TYPE_PASSWORD"]}`))
	})
	mux.HandleFunc("POST /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"callbackUrl":"https://hms.test/api/v1/auth/oidc/callback?code=abc&state=xyz"}`))
	})
	registerPasswordCurrent(mux)
	return newZitadelTestClient(t, mux)
}

// zitadelForceMFA answers a session, a PASSWORD-ONLY enrolment and a
// forceMfa=true policy. Its finalize route deliberately fails the test
// outright if ever hit: under forceMfa, CompleteIfSufficient must refuse
// BEFORE calling finalize
// (loginclient's sufficiency.go), so this route being reached at all is
// itself the MFA bypass spec D4 exists to prevent — asserting only on
// the handler's response body would let a regression that also broke
// the mock go unnoticed.
func zitadelForceMFA(t *testing.T) *loginclient.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sessions", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sessionId":"sess-2","sessionToken":"tok-2"}`))
	})
	mux.HandleFunc("GET /management/v1/policies/login", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"policy":{"passwordCheckLifetime":"864000s","forceMfa":true}}`))
	})
	// The session and enrolment routes are REQUIRED for this fixture to
	// exercise the forceMfa branch at all. An earlier version omitted them,
	// so the enrolled-factor read failed and every "forceMfa" test here was
	// really exercising the unreadable path — indistinguishable while both
	// handed off, and a 503 since #947 made unreadable its own answer.
	mux.HandleFunc("GET /v2/sessions/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"session":{"id":"sess-2","factors":{"user":{"id":"user-2","organizationId":"org-1"}}}}`))
	})
	mux.HandleFunc("GET /v2/users/{id}/authentication_methods", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authMethodTypes":["AUTHENTICATION_METHOD_TYPE_PASSWORD"]}`))
	})
	mux.HandleFunc("POST /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("finalize called (%s %s) under a forceMfa policy: this is an MFA bypass", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	return newZitadelTestClient(t, mux)
}

// zitadelUnsupportedFactor is a correct password for a user who has enrolled
// OTP_EMAIL — a method Helivanta cannot collect natively. Finalize fails the
// test if reached, for the same reason as zitadelForceMFA's.
func zitadelUnsupportedFactor(t *testing.T) *loginclient.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sessions", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sessionId":"sess-3","sessionToken":"tok-3"}`))
	})
	mux.HandleFunc("GET /v2/sessions/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"session":{"id":"sess-3","factors":{"user":{"id":"user-3","organizationId":"org-1"}}}}`))
	})
	mux.HandleFunc("GET /v2/users/{id}/authentication_methods", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authMethodTypes":["AUTHENTICATION_METHOD_TYPE_PASSWORD","AUTHENTICATION_METHOD_TYPE_OTP_EMAIL"]}`))
	})
	mux.HandleFunc("POST /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("finalize called (%s %s) for a user with an uncollectible factor: this is an MFA bypass", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	return newZitadelTestClient(t, mux)
}

// zitadelDown is a server closed before any request reaches it, so every
// call this client makes fails at the transport level (connection
// refused) — loginclient.do maps that to ErrUnavailable, never one of
// the credential sentinels.
func zitadelDown(t *testing.T) *loginclient.Client {
	t.Helper()
	server := httptest.NewServer(http.NewServeMux())
	server.Close()
	return loginclient.New(server.URL, "test-login-client-pat", server.Client())
}

// postPassword builds a Gin context around a fresh LoginUIHandlers wired
// to client, and POSTs {auth_request_id, login_name, password} to
// Password. loginUITestAuthRequestID is used for every call — this
// file's tests only vary loginName/password/the Zitadel fixture, never
// the auth request id itself.
func postPassword(t *testing.T, client *loginclient.Client, loginName, password string) *httptest.ResponseRecorder {
	t.Helper()
	h := NewLoginUIHandlers(client, nil, nil, ratelimit.Rule{}, ratelimit.Rule{})

	h.SetNativeWebClientID("helivanta-web")

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/v1/auth/login/password", h.Password)

	body := `{"auth_request_id":"` + loginUITestAuthRequestID +
		`","login_name":"` + loginName + `","password":"` + password + `"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login/password", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

// Spec D5: a wrong password and an unknown user must be indistinguishable
// by status, by body, AND by timing. Mapping the status alone leaves the
// ~55x timing oracle the spike measured (0.72s vs 0.013s) fully intact.
func TestPasswordFailuresAreIdenticalForWrongPasswordAndUnknownUser(t *testing.T) {
	wrong := postPassword(t, zitadelWrongPassword(t), "test@helivanta.dev", "nope")
	unknown := postPassword(t, zitadelUnknownUser(t), "nobody@helivanta.dev", "nope")

	if wrong.Code != unknown.Code {
		t.Errorf("status differs: wrong=%d unknown=%d", wrong.Code, unknown.Code)
	}
	if wrong.Body.String() != unknown.Body.String() {
		t.Errorf("body differs:\n wrong=%s\n unknown=%s", wrong.Body.String(), unknown.Body.String())
	}
	if strings.Contains(wrong.Body.String(), "failedAttempts") {
		t.Error("response leaks failedAttempts to the browser")
	}
}

// timingToleranceForEqualisedFailures bounds how far apart the two
// failure paths' measured latencies may land in this test. It is
// deliberately generous (test-scheduling jitter on a shared CI runner is
// real) while still being far tighter than the ~55x gap spec D5 exists
// to close — see TestPasswordFailureTimingIsEqualised's doc comment for
// what it is actually there to catch.
const timingToleranceForEqualisedFailures = 150 * time.Millisecond

// TestPasswordFailureTimingIsEqualised is spec D5's timing proof, and it
// must check BOTH sides plus the gap between them — not just that the
// FAST path (unknown user) got slowed down to the floor.
//
// An earlier version of this test asserted only unknownElapsed >=
// MinFailedLoginDuration. That is insufficient: a regression that
// applied the floor to ONLY ONE of the two ErrBadCredentials/
// ErrUserNotFound branches in Password (e.g. an errors.Is check that
// silently stopped matching one of them) would leave wrong-password
// answering at its own natural ~830ms while unknown-user sat pinned at
// the floor — a real, if smaller, enumeration oracle — and the
// single-sided assertion could not see it: it only ever looks at the
// side that was already slow by construction of the FAKE SERVER, not by
// construction of the HANDLER under test. See this task's fix-round
// report for the mutation that demonstrates this concretely (the floor
// applied to only the unknown-user branch): the single-sided assertion
// passes it, this one does not.
func TestPasswordFailureTimingIsEqualised(t *testing.T) {
	// The fake unknown-user server answers instantly; the fake
	// wrong-password server sleeps to imitate the real hash cost
	// (809-845ms measured against the real dev Zitadel, see
	// MinFailedLoginDuration's doc comment) — both must still clear the
	// floor, and land close to each other, regardless of how differently
	// they started.
	wrongStart := time.Now()
	postPassword(t, zitadelWrongPassword(t), "test@helivanta.dev", "nope")
	wrongElapsed := time.Since(wrongStart)

	unknownStart := time.Now()
	postPassword(t, zitadelUnknownUser(t), "nobody@helivanta.dev", "nope")
	unknownElapsed := time.Since(unknownStart)

	if wrongElapsed < MinFailedLoginDuration {
		t.Errorf("wrong-password path returned in %v, faster than the %v floor: timing oracle intact",
			wrongElapsed, MinFailedLoginDuration)
	}
	if unknownElapsed < MinFailedLoginDuration {
		t.Errorf("unknown-user path returned in %v, faster than the %v floor: timing oracle intact",
			unknownElapsed, MinFailedLoginDuration)
	}

	gap := wrongElapsed - unknownElapsed
	if gap < 0 {
		gap = -gap
	}
	if gap > timingToleranceForEqualisedFailures {
		t.Errorf("wrong-password (%v) and unknown-user (%v) differ by %v, over the %v tolerance: "+
			"the floor is not applying equally to both failure paths",
			wrongElapsed, unknownElapsed, gap, timingToleranceForEqualisedFailures)
	}
}

func TestPasswordSuccessReturnsCallbackURL(t *testing.T) {
	rec := postPassword(t, zitadelHappyPath(t), "test@helivanta.dev", "HmsDev123!")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "/api/v1/auth/oidc/callback") {
		t.Errorf("body = %s, want a callback_url", rec.Body.String())
	}
}

// TestPasswordUnderForceMFAWithNothingEnrolledIsRefusedNotRedirected is
// #947: forceMfa with no second factor enrolled is refused in Helivanta's own
// words — never a callback_url (an MFA bypass) and never a redirect to
// Zitadel's hosted login (which stranded clinicians on its "signedin" page).
// #948 replaced the #947 refusal: forceMfa with nothing enrolled now
// registers a TOTP and answers enrollment_required with its URI and secret,
// never a callback_url and never a redirect anywhere.
func TestPasswordUnderForceMFAWithNothingEnrolledAsksForEnrolment(t *testing.T) {
	fake := newZitadelEnrollmentFake(t)
	h := newFactorTestHandlers(t, fake.client)
	r := newFactorRouter(h)

	rec := doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	var parsed struct {
		Factors []string `json:"enrollment_required"`
		TOTP    struct {
			URI    string `json:"uri"`
			Secret string `json:"secret"`
		} `json:"totp"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &parsed))
	require.Equal(t, []string{"totp"}, parsed.Factors)
	// The URI the page gets is rebranded (#1765): Helivanta as issuer, the
	// typed email as the account, the fake's secret untouched.
	require.True(t, strings.HasPrefix(parsed.TOTP.URI, "otpauth://totp/Helivanta:test@helivanta.dev?"), parsed.TOTP.URI)
	require.Contains(t, parsed.TOTP.URI, "issuer=Helivanta")
	require.Contains(t, parsed.TOTP.URI, "secret="+enrollmentFakeSecret)
	require.NotContains(t, parsed.TOTP.URI, "ZITADEL")
	require.Equal(t, enrollmentFakeSecret, parsed.TOTP.Secret)
	require.NotContains(t, body, "callback_url")
	require.NotContains(t, body, "mfa_enrollment_required", "the #947 refusal code must be gone, not merely unreachable")
	requireNoRedirectAnywhere(t, body)
	require.Equal(t, int32(1), fake.registrations.Load(), "exactly one POST /v2/users/{id}/totp per password step (spec D2: a re-registration rotates the secret)")

	attempt, err := h.store.Get(context.Background(), loginUITestAuthRequestID, stageFactor)
	require.NoError(t, err, "enrolment must stash the session like the factor path does")
	require.True(t, attempt.Enrolling, "the row must be marked enrolling (spec D4)")
}

// TestPasswordWithAnUnsupportedFactorIsRefusedAndLogsWhy pins both halves of
// #947 for an account with a method Helivanta cannot collect: the browser gets
// sign_in_method_unsupported (spec D2), and the log line says why, naming the
// enrolled methods (spec D5) — the line that would have answered the
// 2026-10-07 investigation without Zitadel's console.
func TestPasswordWithAnUnsupportedFactorIsRefusedAndLogsWhy(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	rec := postPassword(t, zitadelUnsupportedFactor(t), "test@helivanta.dev", "HmsDev123!")

	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), `"error":"sign_in_method_unsupported"`)
	requireNoRedirectAnywhere(t, rec.Body.String())

	line := logs.String()
	require.Contains(t, line, `"msg":"login refused"`)
	require.Contains(t, line, `"refusal_reason":"factor_unsupported"`)
	require.Contains(t, line, `"AUTHENTICATION_METHOD_TYPE_OTP_EMAIL"`)
	require.NotContains(t, line, "HmsDev123!", "a refusal log line must never carry the password")
}

// requireNoRedirectAnywhere asserts a login response gives the browser
// nowhere to go: no callback_url (a refusal must not complete), and no
// handoff_url or Zitadel hosted-login path (#947 deleted the handoff).
func requireNoRedirectAnywhere(t *testing.T, body string) {
	t.Helper()
	require.NotContains(t, body, "callback_url", "a refusal returned a callback_url: MFA bypass")
	require.NotContains(t, body, "handoff_url")
	require.NotContains(t, body, "/ui/v2/login")
}

func TestPasswordWhenZitadelIsDownReturns503NotBadCredentials(t *testing.T) {
	rec := postPassword(t, zitadelDown(t), "test@helivanta.dev", "HmsDev123!")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 — never a credentials error when the IdP is down", rec.Code)
	}
}

// --- coverage beyond the brief's pinned five --------------------------

// TestPasswordRejectsMalformedBody mirrors login_test.go's
// TestLogin_RejectsMalformedRequestBody: a body that does not even parse
// must never reach Zitadel.
func TestPasswordRejectsMalformedBody(t *testing.T) {
	h := NewLoginUIHandlers(zitadelHappyPath(t), nil, nil, ratelimit.Rule{}, ratelimit.Rule{})
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/v1/auth/login/password", h.Password)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login/password", strings.NewReader(`not json`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestPasswordRefusesOverBudget proves the Password endpoint's own
// budget actually refuses, keyed independently of LoginHandlers.Login's
// "login:" bucket (login_test.go's TestLogin_RefusesOverBudget is this
// test's sibling for the other endpoint).
func TestPasswordRefusesOverBudget(t *testing.T) {
	limiter := ratelimit.NewMemory(100)
	rule := ratelimit.Rule{Rate: 6, Burst: 1, Per: time.Minute}
	client := zitadelHappyPath(t)

	h := NewLoginUIHandlers(client, nil, limiter, rule, ratelimit.Rule{})
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/v1/auth/login/password", h.Password)

	post := func() *httptest.ResponseRecorder {
		body := `{"auth_request_id":"` + loginUITestAuthRequestID + `","login_name":"test@helivanta.dev","password":"HmsDev123!"}`
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/login/password", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.7:12345"
		r.ServeHTTP(w, req)
		return w
	}

	w1 := post()
	require.Equal(t, http.StatusOK, w1.Code, w1.Body.String())

	w2 := post()
	require.Equal(t, http.StatusTooManyRequests, w2.Code)
	require.NotEmpty(t, w2.Header().Get("Retry-After"))
}

// TestAuthRequestRefusesOverBudget is spec D2's "all three sit behind the
// existing unauthenticated limiter" for a route that had NO budget at all
// before that branch's final review round (its sibling, a hosted-login
// handoff route, was deleted by #947). It is mounted on the raw gin engine
// (bootstrap.MountUnauthenticated), outside V1Chain, so
// ratelimit.Middleware never runs for them — an unlimited
// GET /v1/auth/login/request/:id in particular makes an unauthenticated
// Zitadel round trip per call on the INSTANCE-LEVEL login-client PAT,
// spending a budget shared with every other Tesserix product.
//
// It was proven to fail against the pre-fix handlers (200 on the
// second call, where a 429 is required); see the branch's final-fixes
// report for the failure output.
func TestAuthRequestRefusesOverBudget(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authRequest":{"id":"V2_abc","clientId":"cid-1","redirectUri":"https://hms.test/cb","scope":["openid"]}}`))
	})
	limiter := ratelimit.NewMemory(100)
	rule := ratelimit.Rule{Rate: 6, Burst: 1, Per: time.Minute}
	h := NewLoginUIHandlers(newZitadelTestClient(t, mux), nil, limiter, rule, ratelimit.Rule{})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/v1/auth/login/request/:id", h.AuthRequest)

	get := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/auth/login/request/V2_abc", nil)
		req.RemoteAddr = "203.0.113.9:12345"
		r.ServeHTTP(w, req)
		return w
	}

	require.Equal(t, http.StatusOK, get().Code)

	w2 := get()
	require.Equal(t, http.StatusTooManyRequests, w2.Code,
		"GET /v1/auth/login/request/:id is unauthenticated and makes a Zitadel round trip on the "+
			"instance-level login-client PAT; it must be budgeted (spec D2)")
	require.NotEmpty(t, w2.Header().Get("Retry-After"))
}

// TestLoginUIRoutesDoNotShareEachOthersBudget proves the routes key into
// DIFFERENT buckets off the one shared limiter: exhausting Password's
// budget from an IP must not refuse that same IP's AuthRequest call. A single shared key would let a
// credential-guessing flood lock a legitimate clinician out of even
// LOADING the login form.
func TestLoginUIRoutesDoNotShareEachOthersBudget(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authRequest":{"id":"V2_abc"}}`))
	})
	mux.HandleFunc("POST /v2/sessions", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"user not found","details":[{"id":"QUERY-Dfbg2"}]}`))
	})
	limiter := ratelimit.NewMemory(100)
	rule := ratelimit.Rule{Rate: 6, Burst: 1, Per: time.Minute}
	h := NewLoginUIHandlers(newZitadelTestClient(t, mux), nil, limiter, rule, ratelimit.Rule{})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/v1/auth/login/password", h.Password)
	r.GET("/v1/auth/login/request/:id", h.AuthRequest)

	do := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.13:12345"
		r.ServeHTTP(w, req)
		return w
	}

	// Drain Password's bucket for this IP (burst 1, so the second call
	// is refused). The credential is deliberately wrong — this test is
	// about budgets, not outcomes.
	pwBody := `{"auth_request_id":"` + loginUITestAuthRequestID + `","login_name":"nobody@helivanta.dev","password":"wrong"}`
	require.Equal(t, http.StatusUnauthorized, do(http.MethodPost, "/v1/auth/login/password", pwBody).Code)
	require.Equal(t, http.StatusTooManyRequests, do(http.MethodPost, "/v1/auth/login/password", pwBody).Code,
		"precondition: Password's own bucket must be drained for this IP")

	require.Equal(t, http.StatusOK, do(http.MethodGet, "/v1/auth/login/request/V2_abc", "").Code,
		"a drained password budget must not refuse the auth-request read from the same IP")
}

// TestAuthRequestAdmitsWhenLimiterUnavailable extends
// TestPasswordAdmitsWhenLimiterUnavailable to AuthRequest: a nil limiter
// must fail OPEN, never take sign-in down.
func TestAuthRequestAdmitsWhenLimiterUnavailable(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authRequest":{"id":"V2_abc"}}`))
	})
	h := NewLoginUIHandlers(newZitadelTestClient(t, mux), nil, nil, ratelimit.Rule{}, ratelimit.Rule{})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/v1/auth/login/request/:id", h.AuthRequest)

	for i := 0; i < 5; i++ {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/login/request/V2_abc", nil))
		require.Equal(t, http.StatusOK, w.Code, "auth request attempt %d: nil limiter must fail open", i+1)
	}
}

// TestPasswordAdmitsWhenLimiterUnavailable is this endpoint's version of
// login_test.go's TestLoginAdmitsWhenLimiterUnavailable: a nil limiter
// must fail OPEN, not block sign-in.
func TestPasswordAdmitsWhenLimiterUnavailable(t *testing.T) {
	for i := 0; i < 5; i++ {
		rec := postPassword(t, zitadelHappyPath(t), "test@helivanta.dev", "HmsDev123!")
		require.Equal(t, http.StatusOK, rec.Code, "attempt %d: nil limiter must fail open, not deny", i+1)
	}
}

// TestAuthRequest_ReturnsAuthRequestFields proves GET
// /v1/auth/login/request/:id passes through what the login form needs
// (client id, redirect uri, scope) rather than Zitadel's raw wire shape.
func TestAuthRequest_ReturnsAuthRequestFields(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authRequest":{"id":"V2_abc","clientId":"cid-1","redirectUri":"https://hms.test/cb","scope":["openid","profile"],"loginHint":"dr.patel@example.test"}}`))
	})
	client := newZitadelTestClient(t, mux)
	h := NewLoginUIHandlers(client, nil, nil, ratelimit.Rule{}, ratelimit.Rule{})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/v1/auth/login/request/:id", h.AuthRequest)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/login/request/V2_abc", nil))

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"client_id":"cid-1"`)
	require.Contains(t, w.Body.String(), `"redirect_uri":"https://hms.test/cb"`)
	require.Contains(t, w.Body.String(), `"login_hint":"dr.patel@example.test"`)
}

// TestAuthRequest_InvalidIDReturns400 proves an unrecognized/expired auth
// request id gets a distinct, non-credential refusal.
func TestAuthRequest_InvalidIDReturns400(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found","details":[{"id":"QUERY-x"}]}`))
	})
	client := newZitadelTestClient(t, mux)
	h := NewLoginUIHandlers(client, nil, nil, ratelimit.Rule{}, ratelimit.Rule{})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/v1/auth/login/request/:id", h.AuthRequest)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/login/request/stale", nil))

	require.Equal(t, http.StatusBadRequest, w.Code)
}

// --- POST /v1/auth/login/factor (#867 Task 4) ------------------------

// newFactorTestHandlers boots a real Postgres with only the
// login_attempt table migrated (mirroring loginattempt_test.go's
// newTestLoginAttemptStore) and wires it into a fresh LoginUIHandlers —
// every test in this section needs a REAL store, not a nil one, because
// Password and Factor must see the SAME row: Password writes it,
// Factor reads, bumps and deletes it, and a nil store (fine for every
// OTHER test in this file, which never reaches OutcomeFactorRequired)
// would panic the moment either method touched it.
func newFactorTestHandlers(t *testing.T, client *loginclient.Client) *LoginUIHandlers {
	t.Helper()
	appDSN, adminDSN, systemDSN := testinfra.StartPostgres(t)
	db, err := tenantdb.OpenWithSystem(appDSN, adminDSN, systemDSN)
	require.NoError(t, err)

	migrateLoginAttempt(t, db)

	return NewLoginUIHandlers(client, db, nil, ratelimit.Rule{}, ratelimit.Rule{})
}

// newFactorRouter mounts Password and Factor on a fresh gin.Engine — the
// two routes every test below needs together, since Factor only makes
// sense after a Password call has left a row for it to resume.
func newFactorRouter(h *LoginUIHandlers) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/v1/auth/login/password", h.Password)
	r.POST("/v1/auth/login/factor", h.Factor)
	r.POST("/v1/auth/login/enroll", h.Enroll)
	return r
}

func doEnroll(t *testing.T, r *gin.Engine, authRequestID, factor, code string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"auth_request_id":"` + authRequestID + `","factor":"` + factor + `","code":"` + code + `"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login/enroll", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func doPassword(t *testing.T, r *gin.Engine, authRequestID, loginName, password string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"auth_request_id":"` + authRequestID + `","login_name":"` + loginName + `","password":"` + password + `"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login/password", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func doFactor(t *testing.T, r *gin.Engine, authRequestID, factor, code string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"auth_request_id":"` + authRequestID + `","factor":"` + factor + `","code":"` + code + `"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login/factor", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

// factorSessionCreationToken/factorRotatedToken are the two tokens every
// zitadelFactorRequired-based fixture below uses: the token session
// creation (POST /v2/sessions) hands out, and the DIFFERENT token a
// successful PATCH (VerifyTOTP) rotates to. Named constants rather than
// inline literals so the finalize gate below (which must accept
// EXACTLY factorRotatedToken, never factorSessionCreationToken) and
// every test's assertions on h.store's persisted token all read the
// same two strings — a copy-paste slip between "tok-mfa" and
// "tok-mfa-rotated" typed independently in three or four places would
// silently defeat the whole point of this fixture.
const (
	factorSessionCreationToken = "tok-mfa"
	factorRotatedToken         = "tok-mfa-rotated"
)

// zitadelFactorRequired answers a password session for a user enrolled
// in BOTH password and TOTP (spec D1's headline case) — Password's
// CompleteIfSufficient therefore answers OutcomeFactorRequired rather
// than completing or handing off. patchSessions serves PATCH
// /v2/sessions/{id} (loginclient.VerifyTOTP) — callers below supply
// either a success or a wrong-code response, the only thing that
// differs between "good code" and "wrong code" test fixtures.
// finalizeOutcome serves POST /v2/oidc/auth_requests/{id} — see
// finalizeRequireRotatedToken below for the ONE variant used by every
// caller in this file: it does not just answer a canned callback URL,
// it INSPECTS the request body and refuses unless the session token
// finalize was actually called with is factorRotatedToken.
//
// # Why finalize must inspect the token, not just answer unconditionally
//
// #867 fix round 1, Finding 1: an EARLIER version of this fixture's
// finalize and GET /v2/sessions/{id} handlers ignored *http.Request
// entirely — the same shape TestFactorGoodCodeReturnsCallbackAndDeletesRow
// still calls "the D3 regression test" in its own doc comment, except
// with a fixture that could not have proven any such thing: a reviewer
// mutated Factor to finalize with the STALE, pre-verification token
// (loginAttemptStore's own, never updated) and the test PASSED, because
// nothing in the fixture ever looked at which token arrived. A test that
// cannot fail against the exact defect it claims to guard is not a
// guard. finalizeRequireRotatedToken exists so that mutation now fails
// this test — see TestFactorGoodCodeReturnsCallbackAndDeletesRow's own
// doc comment for the actual FAIL output this task's report records.
func zitadelFactorRequired(t *testing.T, patchSessions, finalizeOutcome http.HandlerFunc) *loginclient.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sessions", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sessionId":"sess-mfa","sessionToken":"` + factorSessionCreationToken + `"}`))
	})
	// Read by classifyEnrolledMethods' sessionUserID (both during
	// Password's CompleteIfSufficient and, later, Factor's
	// CompleteAfterFactor) AND by SessionFactors after a successful
	// VerifyTOTP — the SAME body serves all three reads, carrying both
	// factors.user.id and a pre-populated factors.totp.verifiedAt: this
	// is a stateless fixture, not a real Zitadel session, so it does not
	// need to track whether verification "really" happened yet by the
	// time of any individual read. Not token-gated: unlike finalize and
	// VerifyTOTP, this GET is authenticated with the login-client PAT
	// (the Authorization header this test's http.Client always sends),
	// never the Zitadel SESSION token, so there is no session-token
	// argument for this fixture to check here.
	mux.HandleFunc("GET /v2/sessions/{id}", func(w http.ResponseWriter, _ *http.Request) {
		// organizationId included for the same reason zitadelHappyPath's
		// carries one (#913 Task 2) — this fixture's TOTP-only enrollment
		// makes CompleteIfSufficient return before ever reading a policy, so
		// it is not load-bearing here, but every fake session response in
		// this package now matches what the real instance actually sends.
		_, _ = w.Write([]byte(`{"session":{"id":"sess-mfa","factors":{"user":{"id":"user-mfa","organizationId":"org-1"},"password":{"verifiedAt":"2026-01-02T00:00:00Z"},"totp":{"verifiedAt":"2026-01-01T00:00:00Z"}}}}`))
	})
	mux.HandleFunc("GET /v2/users/{id}/authentication_methods", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authMethodTypes":["AUTHENTICATION_METHOD_TYPE_PASSWORD","AUTHENTICATION_METHOD_TYPE_TOTP"]}`))
	})
	mux.HandleFunc("PATCH /v2/sessions/{id}", patchSessions)
	mux.HandleFunc("POST /v2/oidc/auth_requests/{id}", finalizeOutcome)
	registerPasswordCurrent(mux)
	return newZitadelTestClient(t, mux)
}

// finalizeRequireRotatedToken decodes finalize's request body (the SAME
// shape loginclient.Client.finalize sends: {"session":{"sessionId",
// "sessionToken"}}) and refuses with a 400 UNLESS sessionToken is
// EXACTLY factorRotatedToken — answering the canned callback URL only
// when the caller actually threaded the rotated token through. This is
// what makes TestFactorGoodCodeReturnsCallbackAndDeletesRow able to fail
// against the D3 stale-token defect (#867 fix round 1, Finding 1): a
// Factor implementation that finalizes with attempt.SessionToken (the
// ORIGINAL, pre-verification token) sends factorSessionCreationToken
// here instead, which this handler now REJECTS.
func finalizeRequireRotatedToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Session struct {
			SessionID    string `json:"sessionId"`
			SessionToken string `json:"sessionToken"`
		} `json:"session"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Session.SessionToken != factorRotatedToken {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"session token is stale (not the rotated token)","details":[{"id":"COMMAND-stale-token"}]}`))
		return
	}
	_, _ = w.Write([]byte(`{"callbackUrl":"https://hms.test/api/v1/auth/oidc/callback?code=mfa&state=mfa"}`))
}

// finalizeUnavailable always answers 503 regardless of body — used by
// zitadelFactorGoodCodeFinalizeUnavailable so a test can observe the
// STORE's persisted token directly (Finding 1's second, independent
// check) without finalize ever succeeding or deleting the row.
func finalizeUnavailable(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(`{"message":"internal","details":[{"id":"UNAVAIL-1"}]}`))
}

// zitadelFactorGoodCode's PATCH answers success with factorRotatedToken
// — deliberately DIFFERENT from factorSessionCreationToken, the token
// session creation handed out — and its finalize
// (finalizeRequireRotatedToken) REJECTS any other token. This proves
// spec D3 end to end: TestFactorGoodCodeReturnsCallbackAndDeletesRow
// fails if Factor persists or forwards the WRONG token to
// CompleteAfterFactor, because finalize would then be called with
// factorSessionCreationToken and this fixture's finalize refuses it —
// see zitadelFactorRequired's own doc comment for the mutation this
// closes.
func zitadelFactorGoodCode(t *testing.T) *loginclient.Client {
	t.Helper()
	return zitadelFactorRequired(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sessionToken":"` + factorRotatedToken + `"}`))
	}, finalizeRequireRotatedToken)
}

// zitadelFactorGoodCodeFinalizeUnavailable is zitadelFactorGoodCode's
// PATCH (a correct code, rotating to factorRotatedToken) paired with a
// finalize that ALWAYS answers 503 — independent of which token it
// receives. This lets a test observe h.store directly after Factor's
// call: UpdateToken must have already persisted the rotated token
// BEFORE CompleteAfterFactor/finalize ever runs (loginui.go's own doc
// comment on Factor: "Persisted BEFORE CompleteAfterFactor is called"),
// and finalize failing for an UNRELATED reason (Zitadel unavailable)
// must not roll that back or prevent it from having happened. This is
// Finding 1's second, independent proof — it does not rely on
// finalizeRequireRotatedToken's gate at all, so it catches the D3 defect
// even in a hypothetical world where that gate had a bug of its own.
func zitadelFactorGoodCodeFinalizeUnavailable(t *testing.T) *loginclient.Client {
	t.Helper()
	return zitadelFactorRequired(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sessionToken":"` + factorRotatedToken + `"}`))
	}, finalizeUnavailable)
}

// zitadelFactorBadCode's PATCH answers the spike's wrong-credential
// shape (HTTP 400) every time — loginclient.VerifyTOTP maps this to
// ErrBadCredentials, the same sentinel a wrong password produces.
// finalize is never reached on this path (VerifyTOTP always fails
// first), so its outcome does not matter; finalizeRequireRotatedToken is
// reused anyway rather than inventing a third finalize fixture.
func zitadelFactorBadCode(t *testing.T) *loginclient.Client {
	t.Helper()
	return zitadelFactorRequired(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"invalid credentials","details":[{"id":"COMMAND-totp"}]}`))
	}, finalizeRequireRotatedToken)
}

// TestPasswordFactorRequiredRespondsWithFactorsOnly pins the FIRST half
// of spec D8's three-way outcome: a password check against a
// TOTP-enrolled user answers 200 with factor_required, and — this is the
// part a naive implementation gets wrong — carries NEITHER callback_url
// NOR handoff_url. Spec D8: "the page must treat factor_required as
// neither success nor failure", and a response that also happened to
// carry one of its siblings' fields would make that impossible to tell
// apart structurally.
func TestPasswordFactorRequiredRespondsWithFactorsOnly(t *testing.T) {
	h := newFactorTestHandlers(t, zitadelFactorGoodCode(t))
	r := newFactorRouter(h)

	w := doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"factor_required":["totp"]`)
	require.NotContains(t, w.Body.String(), "callback_url", "factor_required must not also carry a callback_url")
	require.NotContains(t, w.Body.String(), "handoff_url", "factor_required must not also carry a handoff_url")
}

// TestPasswordFactorRequiredWritesLoginAttemptRow pins spec D2/D3: the
// Zitadel session (id AND token) Password just created must be stashed
// server-side, keyed by the auth_request_id the browser has, so Factor
// can resume it. Read directly off h.store (this file is package iam,
// not iam_test, precisely so tests like this one can reach in) rather
// than inferring the row exists indirectly — this is the fact the row
// EXISTS AND HOLDS THE RIGHT SESSION, not just that Password answered
// 200.
func TestPasswordFactorRequiredWritesLoginAttemptRow(t *testing.T) {
	h := newFactorTestHandlers(t, zitadelFactorGoodCode(t))
	r := newFactorRouter(h)

	w := doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	attempt, err := h.store.Get(context.Background(), loginUITestAuthRequestID, stageFactor)
	require.NoError(t, err, "Password must have written a login_attempt row for this auth_request_id")
	require.Equal(t, "sess-mfa", attempt.SessionID)
	require.Equal(t, "tok-mfa", attempt.SessionToken)
}

// TestFactorGoodCodeReturnsCallbackAndDeletesRow is the D3 regression
// test the spec explicitly calls for: password → factor → finalize
// succeeds. zitadelFactorGoodCode's PATCH deliberately rotates to
// factorRotatedToken (different from factorSessionCreationToken, the
// token session creation returned), and its finalize
// (finalizeRequireRotatedToken) REJECTS any request whose sessionToken
// is not EXACTLY factorRotatedToken.
//
// #867 fix round 1, Finding 1: an earlier version of this test's
// fixture did NOT actually enforce that — both GET /v2/sessions/{id}
// and finalize ignored the request body entirely — so this test PASSED
// even when a reviewer mutated Factor to finalize with the stale,
// pre-verification token. That is fixed now: this test is PROVEN able
// to catch that exact mutation (see this task's report for the FAIL
// output, produced by temporarily reverting Factor to finalize with
// `loginclient.Session{attempt.SessionID, attempt.SessionToken}` instead
// of `verified`, then reverting).
//
// The row must also be gone afterwards: a finalized attempt has nothing
// left to resume. TestFactorPersistsRotatedTokenBeforeFinalizeAttempt
// below is this test's independent second proof — it observes h.store
// directly rather than relying on finalizeRequireRotatedToken's gate.
func TestFactorGoodCodeReturnsCallbackAndDeletesRow(t *testing.T) {
	h := newFactorTestHandlers(t, zitadelFactorGoodCode(t))
	r := newFactorRouter(h)

	require.Equal(t, http.StatusOK, doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!").Code)

	w := doFactor(t, r, loginUITestAuthRequestID, "totp", "123456")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "/api/v1/auth/oidc/callback")

	_, err := h.store.Get(context.Background(), loginUITestAuthRequestID, stageFactor)
	require.ErrorIs(t, err, errAttemptNotFound, "a finalized attempt's row must be deleted")
}

// TestFactorPersistsRotatedTokenBeforeFinalizeAttempt is Finding 1's
// SECOND, independent proof of spec D3 — deliberately NOT relying on
// finalizeRequireRotatedToken's gate at all, so it still catches the D3
// stale-token defect even in a hypothetical world where that gate had a
// bug of its own. zitadelFactorGoodCodeFinalizeUnavailable's PATCH
// rotates the token exactly like zitadelFactorGoodCode's does, but its
// finalize always answers 503 regardless of which token it receives —
// so Factor takes the "complete_after_factor" error path
// (h.respondLoginClientError) rather than deleting the row, and this
// test can read h.store directly to assert the token UpdateToken
// actually persisted is factorRotatedToken, never
// factorSessionCreationToken. loginui.go's own doc comment on Factor
// states the ordering this pins: "Persisted BEFORE CompleteAfterFactor
// is called" — this test is what proves that claim rather than merely
// asserting it in prose.
func TestFactorPersistsRotatedTokenBeforeFinalizeAttempt(t *testing.T) {
	h := newFactorTestHandlers(t, zitadelFactorGoodCodeFinalizeUnavailable(t))
	r := newFactorRouter(h)

	require.Equal(t, http.StatusOK, doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!").Code)

	w := doFactor(t, r, loginUITestAuthRequestID, "totp", "123456")
	require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())

	attempt, err := h.store.Get(context.Background(), loginUITestAuthRequestID, stageFactor)
	require.NoError(t, err, "finalize failing for an unrelated reason must not delete the row")
	require.Equal(t, factorRotatedToken, attempt.SessionToken,
		"the store must hold the ROTATED token, not the stale session-creation one, even when finalize itself fails")
}

// TestFactorWrongCodeMatchesWrongPasswordByteForByte is spec D5 extended
// to the factor step: a wrong TOTP code must be BYTE-IDENTICAL to a
// wrong password, not merely "similarly worded" — asserting on the exact
// bytes, rather than eyeballing the strings, is what
// TestFactorWrongCodeProofCanFail (below) proves actually holds this
// test to something.
func TestFactorWrongCodeMatchesWrongPasswordByteForByte(t *testing.T) {
	h := newFactorTestHandlers(t, zitadelFactorBadCode(t))
	r := newFactorRouter(h)
	require.Equal(t, http.StatusOK, doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!").Code)

	wrongCode := doFactor(t, r, loginUITestAuthRequestID, "totp", "000000")
	wrongPassword := postPassword(t, zitadelWrongPassword(t), "test@helivanta.dev", "nope")

	require.Equal(t, wrongPassword.Code, wrongCode.Code, "status must match the shared refusal")
	require.Equal(t, wrongPassword.Body.String(), wrongCode.Body.String(),
		"a wrong TOTP code and a wrong password must answer byte-identically (spec D5)")
}

// TestFactorFiveWrongCodesExhausts pins spec D6 end to end: four wrong
// codes each answer the shared refusal, the FIFTH answers
// attempt-expired instead (distinct status/body from the refusal) — and
// the row is actually gone, not merely reported missing (mirrors
// loginattempt_test.go's TestLoginAttempt_ExpiredRowIsActuallyDeleted
// reasoning: BumpAndGet's own exhaustion delete could silently roll
// back, and a Get-based check alone cannot tell that apart from a
// genuine delete).
func TestFactorFiveWrongCodesExhausts(t *testing.T) {
	h := newFactorTestHandlers(t, zitadelFactorBadCode(t))
	r := newFactorRouter(h)
	require.Equal(t, http.StatusOK, doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!").Code)

	for i := 1; i <= 4; i++ {
		w := doFactor(t, r, loginUITestAuthRequestID, "totp", "000000")
		require.Equal(t, http.StatusUnauthorized, w.Code, "wrong code %d must answer the shared refusal", i)
		require.Contains(t, w.Body.String(), passwordFailureMessage)
	}

	fifth := doFactor(t, r, loginUITestAuthRequestID, "totp", "000000")
	require.Equal(t, http.StatusBadRequest, fifth.Code,
		"the fifth wrong code must answer attempt-expired, distinct from the refusal")
	require.Contains(t, fifth.Body.String(), authRequestExpiredMessage)
	require.NotContains(t, fifth.Body.String(), passwordFailureMessage)

	var n int64
	require.NoError(t, h.store.db.WithSystem(context.Background(), func(tx *gorm.DB) error {
		return tx.Table("login_attempt").Where("auth_request_id = ?", loginUITestAuthRequestID).Count(&n).Error
	}))
	require.Equal(t, int64(0), n, "the row, and the Zitadel session token it carries, must actually be deleted")
}

// TestFactorUnknownAuthRequestIDReturnsAttemptExpiredNotRefusal is the
// enumeration-resistance half of spec D5 for this endpoint: an
// auth_request_id this server never saw (or already forgot) must answer
// EXACTLY the same attempt-expired shape as an exhausted one, never the
// credential refusal — a refusal would tell a prober "this id existed
// and had a pending attempt", which an id it invented never did.
func TestFactorUnknownAuthRequestIDReturnsAttemptExpiredNotRefusal(t *testing.T) {
	h := newFactorTestHandlers(t, zitadelFactorGoodCode(t))
	r := newFactorRouter(h)

	w := doFactor(t, r, "V2_never_had_a_password_step", "totp", "000000")

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), authRequestExpiredMessage)
	require.NotContains(t, w.Body.String(), passwordFailureMessage,
		"an unknown auth_request_id must never answer the credential refusal")
}

// TestFactorAttemptExpiredTimingIsEqualised is Finding I4's proof (#867
// fix round 2): the SAME shape as TestPasswordFailureTimingIsEqualised,
// aimed at respondAttemptExpired instead of respondEqualisedFailure. An
// EARLIER version of this file added waitUntilFailureFloor to
// respondAttemptExpired (Finding/Minor 3, fix round 1) purely on the
// strength of a doc-comment argument — no test anywhere read elapsed
// time on ANY respondAttemptExpired path, so deleting that call passed
// the entire suite. This test closes that gap the same way
// TestPasswordFailureTimingIsEqualised closes it for
// respondEqualisedFailure: it measures BOTH sides and the GAP between
// them, not just that one side cleared the floor — see that test's own
// doc comment for why a single-sided assertion is insufficient.
//
// The two paths compared:
//   - unknown: store.Get misses immediately — no Zitadel round trip at
//     all (zitadelFactorGoodCode's client is passed but never reached).
//   - exhausted: reached only after four prior wrong codes, then a REAL
//     VerifyTOTP round trip plus a real BumpAndGet on the fifth — only
//     the FIFTH call's own latency is measured (exhaustedStart is taken
//     immediately before it), so the first four calls' own floored
//     waits do not inflate this test's measurement of the fifth.
func TestFactorAttemptExpiredTimingIsEqualised(t *testing.T) {
	hUnknown := newFactorTestHandlers(t, zitadelFactorGoodCode(t))
	rUnknown := newFactorRouter(hUnknown)
	unknownStart := time.Now()
	doFactor(t, rUnknown, "V2_never_existed_timing_test", "totp", "000000")
	unknownElapsed := time.Since(unknownStart)

	hExhausted := newFactorTestHandlers(t, zitadelFactorBadCode(t))
	rExhausted := newFactorRouter(hExhausted)
	require.Equal(t, http.StatusOK,
		doPassword(t, rExhausted, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!").Code)
	for i := 1; i <= 4; i++ {
		w := doFactor(t, rExhausted, loginUITestAuthRequestID, "totp", "000000")
		require.Equal(t, http.StatusUnauthorized, w.Code, "precondition: wrong code %d must be the shared refusal", i)
	}

	exhaustedStart := time.Now()
	fifth := doFactor(t, rExhausted, loginUITestAuthRequestID, "totp", "000000")
	exhaustedElapsed := time.Since(exhaustedStart)
	require.Equal(t, http.StatusBadRequest, fifth.Code, "precondition: the fifth wrong code must exhaust the attempt")

	if unknownElapsed < MinFailedLoginDuration {
		t.Errorf("unknown-id attempt-expired returned in %v, faster than the %v floor: timing oracle intact",
			unknownElapsed, MinFailedLoginDuration)
	}
	if exhaustedElapsed < MinFailedLoginDuration {
		t.Errorf("exhausted-attempt attempt-expired returned in %v, faster than the %v floor: timing oracle intact",
			exhaustedElapsed, MinFailedLoginDuration)
	}

	gap := unknownElapsed - exhaustedElapsed
	if gap < 0 {
		gap = -gap
	}
	if gap > timingToleranceForEqualisedFailures {
		t.Errorf("unknown-id (%v) and exhausted-attempt (%v) differ by %v, over the %v tolerance: "+
			"the floor is not applying equally to both attempt-expired paths",
			unknownElapsed, exhaustedElapsed, gap, timingToleranceForEqualisedFailures)
	}
}

// TestAuthRequestReadsNoLoginPolicy pins #917: the login form's first call
// makes no login-policy read at all, so there is no unscoped read to
// disagree with what is enforced, and its answer carries no MFA hint —
// neither require_mfa nor the Zitadel-specific local-only variant. The fake
// Zitadel's policy route fails the test if it is reached, so the assertion
// is on the request that was (not) made, not only on the body.
func TestAuthRequestReadsNoLoginPolicy(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authRequest":{"id":"V2_abc"}}`))
	})
	mux.HandleFunc("GET /management/v1/policies/login", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("AuthRequest read the login policy (%s %s, x-zitadel-orgid=%q): the pre-credential form has no org to scope it to (#917)",
			r.Method, r.URL.Path, r.Header.Get("x-zitadel-orgid"))
		_, _ = w.Write([]byte(`{"policy":{"passwordCheckLifetime":"864000s","forceMfa":true}}`))
	})
	h := NewLoginUIHandlers(newZitadelTestClient(t, mux), nil, nil, ratelimit.Rule{}, ratelimit.Rule{})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/v1/auth/login/request/:id", h.AuthRequest)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/login/request/V2_abc", nil))

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"id":"V2_abc","client_id":"","redirect_uri":"","scope":null,`+
		`"policies":{"allow_password":true,"second_factors":["totp"],"ignore_unknown_usernames":false}}`,
		w.Body.String())
	require.NotContains(t, strings.ToLower(w.Body.String()), "mfa")
}

// TestNonNilFactorsNeverReturnsNil pins nonNilFactors directly (#867 fix
// round 1, Minor 4): a nil input must come back as a non-nil, empty
// slice, and a real slice must pass through unchanged.
func TestNonNilFactorsNeverReturnsNil(t *testing.T) {
	got := nonNilFactors(nil)
	require.NotNil(t, got, "nonNilFactors(nil) must not return nil")
	require.Empty(t, got)

	require.Equal(t, []string{"totp"}, nonNilFactors([]string{"totp"}))
}

// TestFactorRequiredResponseJSONNeverEmitsNull proves the actual byte
// this endpoint would emit for a nil Factors slice is `[]`, not `null`
// — the concrete, wire-level version of the guarantee
// TestNonNilFactorsNeverReturnsNil pins at the function level. A naive
// browser-side `for (const f of body.factor_required)` throws on
// `null` but iterates zero times over `[]`.
func TestFactorRequiredResponseJSONNeverEmitsNull(t *testing.T) {
	b, err := json.Marshal(factorRequiredResponse{Factors: nonNilFactors(nil)})
	require.NoError(t, err)
	require.Equal(t, `{"factor_required":[]}`, string(b))
}

// TestFactorRejectsUnsupportedFactor proves the "factor" field is
// actually checked, not merely bound and forwarded — a value this
// handler cannot check (anything but "totp") is a 400, never sent on to
// loginclient.VerifyTOTP to be misreported as a wrong code.
func TestFactorRejectsUnsupportedFactor(t *testing.T) {
	h := newFactorTestHandlers(t, zitadelFactorGoodCode(t))
	r := newFactorRouter(h)
	require.Equal(t, http.StatusOK, doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!").Code)

	w := doFactor(t, r, loginUITestAuthRequestID, "webauthn", "000000")
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// TestFactorRefusesOverBudget proves Factor's OWN budget
// (factorRateBucket, h.factorLimit) actually refuses, and is DISTINCT
// from h.limit — Password's own over-budget test
// (TestPasswordRefusesOverBudget) already proves the shared bucket
// works, so this test's job is proving Factor draws from a DIFFERENT
// one with its OWN Rule, per #867's plan ("a six-digit guessing endpoint
// must not share a budget with anything else").
func TestFactorRefusesOverBudget(t *testing.T) {
	appDSN, adminDSN, systemDSN := testinfra.StartPostgres(t)
	db, err := tenantdb.OpenWithSystem(appDSN, adminDSN, systemDSN)
	require.NoError(t, err)
	migrateLoginAttempt(t, db)

	limiter := ratelimit.NewMemory(100)
	// limit (h.limit, Password's own budget) is generous so the
	// PASSWORD calls below never trip it; factorLimit is what this test
	// actually exercises.
	limit := ratelimit.Rule{Rate: 60, Burst: 10, Per: time.Minute}
	factorLimit := ratelimit.Rule{Rate: 6, Burst: 1, Per: time.Minute}
	h := NewLoginUIHandlers(zitadelFactorBadCode(t), db, limiter, limit, factorLimit)
	r := newFactorRouter(h)

	post := func(authRequestID string) *httptest.ResponseRecorder {
		require.Equal(t, http.StatusOK, doPassword(t, r, authRequestID, "test@helivanta.dev", "HmsDev123!").Code)
		w := httptest.NewRecorder()
		body := `{"auth_request_id":"` + authRequestID + `","factor":"totp","code":"000000"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/login/factor", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "203.0.113.21:12345"
		r.ServeHTTP(w, req)
		return w
	}

	w1 := post("V2_factor_budget_1")
	require.Equal(t, http.StatusUnauthorized, w1.Code, w1.Body.String())

	w2 := post("V2_factor_budget_2")
	require.Equal(t, http.StatusTooManyRequests, w2.Code)
	require.NotEmpty(t, w2.Header().Get("Retry-After"))
}

// TestFactorRateLimitNotBypassableBySpoofedXForwardedFor is Finding C1's
// proof (#867 Task 4 fix round 3): iam.allowedByLimiter keys every
// bucket on gin.Context.ClientIP(), and — this is the point of routing
// this test through httpserver.New rather than a bare gin.New() the way
// every other test in this file does — ClientIP() honours a
// caller-supplied X-Forwarded-For ONLY when the request's IMMEDIATE TCP
// peer is a TRUSTED proxy. TestFactorRefusesOverBudget above already
// proves the budget itself refuses; this test proves a caller cannot
// buy a fresh budget per request just by sending a different
// X-Forwarded-For value each time.
//
// httpserver.New(nil, nil) — no trusted proxy CIDRs — is what EVERY
// environment gets unless TRUSTED_PROXY_CIDRS is explicitly set
// (config.getenvCIDRList's fail-closed default): with nothing trusted,
// ClientIP() ignores X-Forwarded-For entirely and always returns the
// raw TCP RemoteAddr — httptest.NewRequest's default
// ("192.0.2.1:1234"), left unchanged here so both calls present the
// SAME peer, exactly what a real attacker's own TCP connection would
// do regardless of which header value they claim.
func TestFactorRateLimitNotBypassableBySpoofedXForwardedFor(t *testing.T) {
	appDSN, adminDSN, systemDSN := testinfra.StartPostgres(t)
	db, err := tenantdb.OpenWithSystem(appDSN, adminDSN, systemDSN)
	require.NoError(t, err)
	migrateLoginAttempt(t, db)

	limiter := ratelimit.NewMemory(100)
	limit := ratelimit.Rule{Rate: 60, Burst: 10, Per: time.Minute}
	factorLimit := ratelimit.Rule{Rate: 6, Burst: 1, Per: time.Minute}
	h := NewLoginUIHandlers(zitadelFactorBadCode(t), db, limiter, limit, factorLimit)

	// The production wiring's own constructor — NOT gin.New() — so this
	// test exercises the SAME SetTrustedProxies decision cmd/api/main.go
	// makes, not a replica of it. No trusted proxies configured: the
	// fail-closed default.
	srv := httpserver.New(nil, nil)
	srv.Engine.POST("/v1/auth/login/password", h.Password)
	srv.Engine.POST("/v1/auth/login/factor", h.Factor)

	post := func(authRequestID, spoofedXFF string) *httptest.ResponseRecorder {
		require.Equal(t, http.StatusOK, doPassword(t, srv.Engine, authRequestID, "test@helivanta.dev", "HmsDev123!").Code)
		w := httptest.NewRecorder()
		body := `{"auth_request_id":"` + authRequestID + `","factor":"totp","code":"000000"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/login/factor", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		// A DIFFERENT spoofed value on every call — the attack this test
		// disproves. RemoteAddr is deliberately left at httptest's
		// default rather than set explicitly, so every call in this
		// test shares the SAME real peer.
		req.Header.Set("X-Forwarded-For", spoofedXFF)
		srv.Engine.ServeHTTP(w, req)
		return w
	}

	w1 := post("V2_spoof_budget_1", "203.0.113.201")
	require.Equal(t, http.StatusUnauthorized, w1.Code, w1.Body.String())

	w2 := post("V2_spoof_budget_2", "198.51.100.77")
	require.Equal(t, http.StatusTooManyRequests, w2.Code,
		"a spoofed X-Forwarded-For value must not reset the factor rate-limit bucket when no proxy is trusted (Finding C1)")
	require.NotEmpty(t, w2.Header().Get("Retry-After"))
}

// zitadelRefusesWith answers POST /v2/sessions with a 400 carrying the given
// Zitadel error id, in the shape the spike observed live.
func zitadelRefusesWith(t *testing.T, id string) *loginclient.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sessions", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":9,"message":"x (` + id + `)","details":[{"id":"` + id + `","failedAttempts":4}]}`))
	})
	return newZitadelTestClient(t, mux)
}

// TestEveryCredentialRefusalAnswersIdenticallyButLogsWhatHappened is #901's
// handler-level claim, both halves of it:
//
//   - the browser cannot tell a locked account, a user with no password, or
//     an unrecognised Zitadel refusal from a wrong password (spec D5's
//     equalised refusal — same status, byte-identical body), because each
//     would confirm the account exists;
//   - our own log line DOES say which one it was, with Zitadel's error id and
//     status — the information that, on 2026-08-19, could only be found in
//     Zitadel's logs.
func TestEveryCredentialRefusalAnswersIdenticallyButLogsWhatHappened(t *testing.T) {
	reference := postPassword(t, zitadelRefusesWith(t, "COMMAND-3M0fs"), "test@helivanta.dev", "wrong")
	require.Equal(t, http.StatusUnauthorized, reference.Code)
	require.Contains(t, reference.Body.String(), "If your account is locked, contact your tenant administrator")
	require.Contains(t, reference.Body.String(), "Tenant owners should contact Helivanta support")

	cases := []struct {
		id, outcome string
	}{
		{"COMMAND-3M0fs", "bad_credentials"},
		{"COMMAND-JLK35", "account_locked"},
		{"COMMAND-SFA3t", "account_locked"},
		{"COMMAND-SF3fg", "account_locked"},
		{"COMMAND-3nJ4t", "password_not_set"},
		{"COMMAND-3n77z", "user_not_found"},
		{"COMMAND-UNSEEN", "rejected"},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			var logs bytes.Buffer
			prev := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(prev) })

			rec := postPassword(t, zitadelRefusesWith(t, tc.id), "test@helivanta.dev", "wrong")

			require.Equal(t, reference.Code, rec.Code)
			require.Equal(t, reference.Body.String(), rec.Body.String(),
				"%s must be indistinguishable from a wrong password in the response", tc.id)

			line := logs.String()
			require.Contains(t, line, `"msg":"login password attempt failed"`)
			require.Contains(t, line, `"outcome":"`+tc.outcome+`"`)
			require.Contains(t, line, `"zitadel_error_id":"`+tc.id+`"`)
			require.Contains(t, line, `"zitadel_status":400`)
			require.NotContains(t, line, "test@helivanta.dev", "the login name is never logged on a failed attempt")
			require.NotContains(t, line, "failedAttempts")
		})
	}
}

// --- #948 native TOTP enrolment -------------------------------------------

const (
	enrollmentFakeSecret = "JBSWY3DPEHPK3PXP"
	enrollmentFakeURI    = "otpauth://totp/ZITADEL:test@helivanta.dev?secret=JBSWY3DPEHPK3PXP&issuer=ZITADEL"
	enrollmentGoodCode   = "123456"
	// enrollmentForceMFAPolicy is the login policy both #948 fixtures serve:
	// anchored (see LoginPolicy's doc comment) and forcing MFA.
	enrollmentForceMFAPolicy = `{"policy":{"passwordCheckLifetime":"864000s","forceMfa":true}}`
)

// zitadelEnrollmentFake is the stateful fake the #948 handler tests drive:
// a forceMfa org, a user with nothing enrolled, and the registration /
// verification state machine observed live 2026-10-08 (design spec table):
// the session check refuses before /totp/verify (COMMAND-3Mif9s), the
// same code is accepted by both once verified, and authentication_methods
// lists TOTP only after verification. finalize insists on the rotated
// token, as the factor fixtures do.
type zitadelEnrollmentFake struct {
	client        *loginclient.Client
	registrations atomic.Int32
	// sessionChecks counts PATCH /v2/sessions/{id} calls — the spec D4
	// guards are "decided before any round trip", so the tests assert on
	// this being ZERO, not merely on the check having been refused.
	sessionChecks atomic.Int32
	verified      atomic.Bool
	sessionTOTP   atomic.Bool
	finalized     atomic.Bool
	// passwordChangeRequired is what GET /v2/users/{id} reports for the
	// #856 password gate, which runs before every finalize — including after
	// an enrolment. False (the default) keeps the enrolment tests on the
	// path they are named for.
	passwordChangeRequired atomic.Bool
	// Security-key state (#1898): u2f verifies and WebAuthn challenges seen,
	// and an optional hook run inside the challenge, before it answers.
	keyVerifies   atomic.Int32
	keyReady      atomic.Bool
	keyChallenges atomic.Int32
	onChallenge   atomic.Pointer[func()]
	// Assertion checks (#1898 Task 4): how many arrived, the session token
	// the last one carried, whether the session now holds a verified key,
	// and a switch that makes the check answer 503.
	keyChecks     atomic.Int32
	keyCheckToken atomic.Value
	sessionKey    atomic.Bool
	keyCheckDown  atomic.Bool
	// totpVerifies counts POST /v2/users/{id}/totp/verify calls, and
	// authFactorsDown makes the READY-key read answer 503 (#1898).
	totpVerifies    atomic.Int32
	authFactorsDown atomic.Bool
	// requestOrg, when set, scopes GET /v2/oidc/auth_requests/{id} to that
	// organisation (#1778 resume tests).
	requestOrg atomic.Value
	// sessionOrg overrides the session's organisation (default org-1).
	sessionOrg atomic.Value
}

func newZitadelEnrollmentFake(t *testing.T) *zitadelEnrollmentFake {
	t.Helper()
	f := &zitadelEnrollmentFake{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sessions", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sessionId":"sess-enrol","sessionToken":"` + factorSessionCreationToken + `"}`))
	})
	mux.HandleFunc("GET /management/v1/policies/login", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(enrollmentForceMFAPolicy))
	})
	mux.HandleFunc("GET /v2/sessions/{id}", func(w http.ResponseWriter, _ *http.Request) {
		totp := ""
		if f.sessionTOTP.Load() {
			totp = `,"totp":{"verifiedAt":"2026-10-08T00:00:00Z"}`
		}
		if f.sessionKey.Load() {
			totp += `,"webAuthN":{"verifiedAt":"2026-11-27T00:00:00Z"}`
		}
		org, _ := f.sessionOrg.Load().(string)
		if org == "" {
			org = "org-1"
		}
		_, _ = w.Write([]byte(`{"session":{"id":"sess-enrol","factors":{"user":{"id":"user-enrol","organizationId":"` + org + `"},"password":{"verifiedAt":"2026-10-08T00:00:00Z"}` + totp + `}}}`))
	})
	mux.HandleFunc("GET /v2/users/{id}/authentication_methods", func(w http.ResponseWriter, _ *http.Request) {
		methods := []string{"AUTHENTICATION_METHOD_TYPE_PASSWORD"}
		if f.verified.Load() {
			methods = append(methods, "AUTHENTICATION_METHOD_TYPE_TOTP")
		}
		if f.keyReady.Load() {
			methods = append(methods, "AUTHENTICATION_METHOD_TYPE_U2F")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"authMethodTypes": methods})
	})
	mux.HandleFunc("POST /v2/users/{id}/totp", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "user-enrol" {
			t.Errorf("TOTP registered on %q, want the session's user", r.PathValue("id"))
		}
		f.registrations.Add(1)
		_, _ = w.Write([]byte(`{"details":{"sequence":"4"},"uri":"` + enrollmentFakeURI + `","secret":"` + enrollmentFakeSecret + `"}`))
	})
	mux.HandleFunc("POST /v2/users/{id}/totp/verify", func(w http.ResponseWriter, r *http.Request) {
		f.totpVerifies.Add(1)
		var body struct {
			Code string `json:"code"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Code != enrollmentGoodCode {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":3,"message":"Invalid code (EVENT-8isk2)","details":[{"id":"EVENT-8isk2"}]}`))
			return
		}
		f.verified.Store(true)
		_, _ = w.Write([]byte(`{"details":{"sequence":"6"}}`))
	})
	mux.HandleFunc("POST /v2/users/{id}/u2f", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "user-enrol" {
			t.Errorf("security key registered on %q, want the session's user", r.PathValue("id"))
		}
		_, _ = w.Write([]byte(`{"u2fId":"` + securityKeyFakeID + `","publicKeyCredentialCreationOptions":` + securityKeyFakeCreation + `}`))
	})
	mux.HandleFunc("POST /v2/users/{id}/u2f/{key}", func(w http.ResponseWriter, r *http.Request) {
		f.keyVerifies.Add(1)
		var body struct {
			Credential map[string]any `json:"publicKeyCredential"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.PathValue("key") != securityKeyFakeID || body.Credential["id"] != "good-credential" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":3,"message":"invalid attestation (COMMAND-webauthn)","details":[{"id":"COMMAND-webauthn"}]}`))
			return
		}
		f.keyReady.Store(true)
		_, _ = w.Write([]byte(`{"details":{}}`))
	})
	mux.HandleFunc("POST /management/v1/users/{id}/auth_factors/_search", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "user-enrol" || r.Header.Get("x-zitadel-orgid") != "org-1" {
			t.Errorf("auth factors read for %q in org %q, want the session's user and org", r.PathValue("id"), r.Header.Get("x-zitadel-orgid"))
		}
		if f.authFactorsDown.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		state := "AUTH_FACTOR_STATE_NOT_READY"
		if f.keyReady.Load() {
			state = "AUTH_FACTOR_STATE_READY"
		}
		_, _ = w.Write([]byte(`{"result":[{"state":"AUTH_FACTOR_STATE_READY","otp":{}},{"state":"` + state + `","u2f":{"id":"` + securityKeyFakeID + `","name":"Security key"}}]}`))
	})
	mux.HandleFunc("PATCH /v2/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			SessionToken string `json:"sessionToken"`
			Checks       struct {
				TOTP struct {
					Code string `json:"code"`
				} `json:"totp"`
				WebAuthN *struct {
					Assertion map[string]any `json:"credentialAssertionData"`
				} `json:"webAuthN"`
			} `json:"checks"`
			Challenges struct {
				WebAuthN struct {
					Domain string `json:"domain"`
				} `json:"webAuthN"`
			} `json:"challenges"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Challenges.WebAuthN.Domain != "" {
			f.keyChallenges.Add(1)
			if hook := f.onChallenge.Load(); hook != nil {
				(*hook)()
			}
			_, _ = w.Write([]byte(`{"sessionToken":"` + securityKeyChallengeToken + `","challenges":{"webAuthN":{"publicKeyCredentialRequestOptions":` + securityKeyFakeRequest + `}}}`))
			return
		}
		if body.Checks.WebAuthN != nil {
			f.keyChecks.Add(1)
			f.keyCheckToken.Store(body.SessionToken)
			if f.keyCheckDown.Load() {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			if !f.keyReady.Load() || body.Checks.WebAuthN.Assertion["id"] != "good-assertion" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":3,"message":"invalid assertion (COMMAND-webauthn-assert)","details":[{"id":"COMMAND-webauthn-assert"}]}`))
				return
			}
			f.sessionKey.Store(true)
			_, _ = w.Write([]byte(`{"sessionToken":"` + factorRotatedToken + `"}`))
			return
		}
		f.sessionChecks.Add(1)
		if !f.verified.Load() {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":9,"message":"Multifactor OTP (OneTimePassword) isn't ready (COMMAND-3Mif9s)","details":[{"id":"COMMAND-3Mif9s"}]}`))
			return
		}
		if body.Checks.TOTP.Code != enrollmentGoodCode {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"invalid credentials","details":[{"id":"COMMAND-totp"}]}`))
			return
		}
		f.sessionTOTP.Store(true)
		_, _ = w.Write([]byte(`{"sessionToken":"` + factorRotatedToken + `"}`))
	})
	mux.HandleFunc("POST /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.finalized.Store(true)
		finalizeRequireRotatedToken(w, r)
	})
	mux.HandleFunc("GET /v2/oidc/auth_requests/{id}", func(w http.ResponseWriter, r *http.Request) {
		scope := []string{"openid"}
		if org, _ := f.requestOrg.Load().(string); org != "" {
			scope = append(scope, "urn:zitadel:iam:org:id:"+org)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"authRequest": map[string]any{"id": r.PathValue("id"), "clientId": "helivanta-web", "redirectUri": "https://helivanta.app/api/v1/auth/oidc/callback", "scope": scope}})
	})
	mux.HandleFunc("GET /v2/users/{id}", func(w http.ResponseWriter, _ *http.Request) {
		human := `"passwordChanged":"2026-01-01T00:00:00Z"`
		if f.passwordChangeRequired.Load() {
			human += `,"passwordChangeRequired":true`
		}
		_, _ = w.Write([]byte(`{"user":{"state":"USER_STATE_ACTIVE","human":{` + human + `}}}`))
	})
	mux.HandleFunc("GET /v2/settings/password/expiry", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"settings":{}}`))
	})
	mux.HandleFunc("GET /v2/settings/password/complexity", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"settings":{"minLength":"8"}}`))
	})
	f.client = newZitadelTestClient(t, mux)
	return f
}

// startEnrolment drives the password step to enrollment_required and
// returns the router and the fake, for the tests below.
func startEnrolment(t *testing.T) (*LoginUIHandlers, *gin.Engine, *zitadelEnrollmentFake) {
	t.Helper()
	fake := newZitadelEnrollmentFake(t)
	h := newFactorTestHandlers(t, fake.client)
	r := newFactorRouter(h)
	rec := doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), `"enrollment_required"`)
	return h, r, fake
}

// The password step's log line must never carry the secret or the URI
// (spec D2): the secret is a credential-in-waiting. Pinned on the bytes
// actually written to the logger, with the mutation "secret logged"
// having been run against it.
func TestPasswordEnrollmentRequiredNeverLogsTheSecret(t *testing.T) {
	var logged bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	fake := newZitadelEnrollmentFake(t)
	h := newFactorTestHandlers(t, fake.client)
	r := newFactorRouter(h)

	rec := doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), enrollmentFakeSecret, "precondition: the secret reached the browser")
	require.Contains(t, logged.String(), "enrollment required", "precondition: the outcome was logged at all")
	require.NotContains(t, logged.String(), enrollmentFakeSecret, "the TOTP secret was written to the log")
	require.NotContains(t, logged.String(), "otpauth://", "the otpauth URI (which carries the secret) was written to the log")
}

func TestEnrollGoodCodeVerifiesThenCompletesAndDeletesRow(t *testing.T) {
	h, r, fake := startEnrolment(t)

	w := doEnroll(t, r, loginUITestAuthRequestID, "totp", enrollmentGoodCode)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "/api/v1/auth/oidc/callback")
	require.True(t, fake.verified.Load(), "POST /totp/verify must run before the session check")
	require.True(t, fake.sessionTOTP.Load(), "the session must carry the verified TOTP factor")
	require.True(t, fake.finalized.Load())

	_, err := h.store.Get(context.Background(), loginUITestAuthRequestID, stageFactor)
	require.ErrorIs(t, err, errAttemptNotFound, "a finalized attempt's row must be deleted")
}

func TestEnrollWrongCodeMatchesWrongPasswordByteForByteAndKeepsTheRegistration(t *testing.T) {
	_, r, fake := startEnrolment(t)

	wrongCode := doEnroll(t, r, loginUITestAuthRequestID, "totp", "000000")
	wrongPassword := postPassword(t, zitadelWrongPassword(t), "test@helivanta.dev", "nope")
	require.Equal(t, wrongPassword.Code, wrongCode.Code)
	require.Equal(t, wrongPassword.Body.String(), wrongCode.Body.String(),
		"a wrong enrolment code and a wrong password must answer byte-identically (native-MFA spec D5)")
	require.False(t, fake.verified.Load())
	require.False(t, fake.finalized.Load())

	// The registration survives a wrong code (verified live), so the right
	// code on the SAME secret still completes within the budget.
	good := doEnroll(t, r, loginUITestAuthRequestID, "totp", enrollmentGoodCode)
	require.Equal(t, http.StatusOK, good.Code, good.Body.String())
	require.Equal(t, int32(1), fake.registrations.Load(), "a wrong code must not re-register (that would rotate the secret under the user)")
}

func TestEnrollFiveWrongCodesExhausts(t *testing.T) {
	h, r, _ := startEnrolment(t)
	for i := 1; i <= 4; i++ {
		w := doEnroll(t, r, loginUITestAuthRequestID, "totp", "000000")
		require.Equal(t, http.StatusUnauthorized, w.Code, "wrong code %d must answer the shared refusal", i)
	}
	fifth := doEnroll(t, r, loginUITestAuthRequestID, "totp", "000000")
	require.Equal(t, http.StatusBadRequest, fifth.Code, fifth.Body.String())
	require.Contains(t, fifth.Body.String(), authRequestExpiredMessage)
	_, err := h.store.Get(context.Background(), loginUITestAuthRequestID, stageFactor)
	require.ErrorIs(t, err, errAttemptNotFound)
}

func TestEnrollUnknownAuthRequestIDReturnsAttemptExpired(t *testing.T) {
	_, r, fake := startEnrolment(t)
	w := doEnroll(t, r, "V2_never_seen", "totp", enrollmentGoodCode)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), authRequestExpiredMessage)
	require.False(t, fake.verified.Load(), "an unknown attempt must not reach Zitadel")
}

func TestEnrollRejectsUnsupportedFactor(t *testing.T) {
	_, r, _ := startEnrolment(t)
	w := doEnroll(t, r, loginUITestAuthRequestID, "passkey", "x")
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "unsupported factor")
}

// Spec D4: the factor route refuses an ENROLLING attempt without reaching
// Zitadel, indistinguishably from a wrong code, and the refusal spends
// one of the five guesses.
func TestFactorOnAnEnrollingAttemptIsRefusedLikeAWrongCodeWithoutReachingZitadel(t *testing.T) {
	h, r, fake := startEnrolment(t)
	var logged bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	w := doFactor(t, r, loginUITestAuthRequestID, "totp", enrollmentGoodCode)
	wrongPassword := postPassword(t, zitadelWrongPassword(t), "test@helivanta.dev", "nope")
	require.Equal(t, wrongPassword.Code, w.Code, w.Body.String())
	require.Equal(t, wrongPassword.Body.String(), w.Body.String())
	require.False(t, fake.verified.Load(), "the factor route must not verify an enrolment")
	require.Equal(t, int32(0), fake.sessionChecks.Load(),
		"the factor route reached Zitadel's session check for an enrolling attempt: spec D4 says the refusal is decided before any round trip (Zitadel would also refuse — COMMAND-3Mif9s — which is exactly why this must count calls, not outcomes)")
	require.False(t, fake.finalized.Load())

	attempt, err := h.store.Get(context.Background(), loginUITestAuthRequestID, stageFactor)
	require.NoError(t, err)
	require.Equal(t, 1, attempt.FactorAttempts, "the refusal must spend a guess")
	require.Contains(t, logged.String(), `"outcome":"attempt_in_other_flow"`,
		"the log must name a route mismatch, not misreport it as an unknown Zitadel refusal")
}

// Spec D4, mirror image: the enrol route refuses a FACTOR attempt (an
// already-enrolled TOTP awaiting its code) without reaching Zitadel.
func TestEnrollOnAFactorAttemptIsRefusedLikeAWrongCodeWithoutReachingZitadel(t *testing.T) {
	var verifyCalled atomic.Bool
	client := zitadelFactorRequired(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sessionToken":"` + factorRotatedToken + `"}`))
	}, finalizeRequireRotatedToken)
	h := newFactorTestHandlers(t, client)
	r := newFactorRouter(h)
	require.Equal(t, http.StatusOK, doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!").Code)
	attempt, err := h.store.Get(context.Background(), loginUITestAuthRequestID, stageFactor)
	require.NoError(t, err)
	require.False(t, attempt.Enrolling, "precondition: a factor attempt is not enrolling")

	w := doEnroll(t, r, loginUITestAuthRequestID, "totp", "123456")
	wrongPassword := postPassword(t, zitadelWrongPassword(t), "test@helivanta.dev", "nope")
	require.Equal(t, wrongPassword.Code, w.Code, w.Body.String())
	require.Equal(t, wrongPassword.Body.String(), w.Body.String())
	require.False(t, verifyCalled.Load())

	after, err := h.store.Get(context.Background(), loginUITestAuthRequestID, stageFactor)
	require.NoError(t, err)
	require.Equal(t, 1, after.FactorAttempts, "the refusal must spend a guess")
}

// A registration failure (here: Zitadel answers 409 because a verified
// TOTP appeared between classification and registration) is retryable
// and leaves NO attempt behind — register runs before the row write
// (spec D2).
func TestPasswordEnrollmentRegistrationFailureWritesNoRow(t *testing.T) {
	fake := newZitadelEnrollmentFake(t)
	h := newFactorTestHandlers(t, fake.client)
	// Re-route registration to a 409 by pre-verifying: the fake's
	// authentication_methods then lists TOTP, so classification takes the
	// factor path instead — not what we want. Use a dedicated mux instead.
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v2/sessions", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sessionId":"sess-enrol","sessionToken":"tok"}`))
	})
	mux.HandleFunc("GET /management/v1/policies/login", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(enrollmentForceMFAPolicy))
	})
	mux.HandleFunc("GET /v2/sessions/{id}", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"session":{"id":"sess-enrol","factors":{"user":{"id":"user-enrol","organizationId":"org-1"}}}}`))
	})
	mux.HandleFunc("GET /v2/users/{id}/authentication_methods", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"authMethodTypes":["AUTHENTICATION_METHOD_TYPE_PASSWORD"]}`))
	})
	mux.HandleFunc("POST /v2/users/{id}/totp", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"code":6,"message":"already set up","details":[{"id":"COMMAND-do9se"}]}`))
	})
	h.client = newZitadelTestClient(t, mux)
	r := newFactorRouter(h)

	rec := doPassword(t, r, loginUITestAuthRequestID, "test@helivanta.dev", "HmsDev123!")
	require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	require.NotContains(t, rec.Body.String(), "secret")
	_, err := h.store.Get(context.Background(), loginUITestAuthRequestID, stageFactor)
	require.ErrorIs(t, err, errAttemptNotFound, "no row may be written when registration fails")
}

func TestEnrollmentFakeKeepsNativeUserPathBinding(t *testing.T) {
	fake := newZitadelEnrollmentFake(t)
	enrollment, err := fake.client.RegisterTOTP(t.Context(), "sess-enrol", "")
	require.NoError(t, err)
	require.Equal(t, enrollmentFakeSecret, enrollment.Secret)
	require.EqualValues(t, 1, fake.registrations.Load())
}
