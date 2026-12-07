package customeronboarding

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func discoveryHandlers(t *testing.T, remote http.HandlerFunc) (*gin.Engine, func() int32) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	calls := new(atomic.Int32)
	owner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); remote(w, r) }))
	t.Cleanup(owner.Close)
	file := t.TempDir() + "/token"
	if os.WriteFile(file, []byte("synthetic-workload"), 0600) != nil {
		t.Fatal("token fixture")
	}
	h := &Handlers{origin: "https://helivanta.app", base: owner.URL, client: owner.Client(), tokenFile: file}
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.POST("/v1/auth/accounts", h.DiscoverAccounts)
	return r, calls.Load
}

func discoveryCall(r http.Handler, body string) *httptest.ResponseRecorder {
	return recoveryCall(r, "POST", "/v1/auth/accounts", body)
}

const adoptTenant = "11111111-1111-4111-8111-111111111111"
const adoptScope = "urn:zitadel:iam:org:id:helivanta-" + adoptTenant

func discoveryProofCookie(t *testing.T) (*http.Cookie, capability) {
	t.Helper()
	proof, err := newCapability()
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: discoveryCookieName, Value: proof.id.String() + "." + proof.token}, proof
}

func adoptBody(requestID, tenant string) string {
	body := `{"auth_request_id":"V2_test","request_id":"` + requestID + `"`
	if tenant != "" {
		body += `,"tenant_id":"` + tenant + `"`
	}
	return body + "}"
}

func cookieNamed(rec interface{ Result() *http.Response }, name string) *http.Cookie {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func TestAdoptForwardsTheExactProofAndTenantAndSpendsTheDiscoveryCookie(t *testing.T) {
	for _, tc := range []struct {
		name, tenant string
		scopes       []string
	}{
		{"scoped request names the tenant", "", []string{"openid", adoptScope}},
		{"unscoped request carries the chosen tenant", adoptTenant, []string{"openid"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var forwarded map[string]string
			r, calls := recoveryBroker(t, "web", tc.scopes, func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path != "/internal/v1/customer-signups/password-recovery/adopt" || req.Header.Get("Authorization") != "Bearer synthetic-workload" || req.Header.Get("Cookie") != "" {
					t.Error("adoption left its private boundary")
				}
				if json.NewDecoder(req.Body).Decode(&forwarded) != nil {
					t.Error("invalid private handoff")
				}
				_, _ = w.Write([]byte(`{"state":"verified"}`))
			})
			proofCookie, proof := discoveryProofCookie(t)
			id := uuid.Must(uuid.NewV7()).String()
			rec := recoveryCall(r, "POST", "/v1/auth/password-recovery/adopt", adoptBody(id, tc.tenant), proofCookie)
			if rec.Code != 200 || calls.Load() != 1 || strings.TrimSpace(rec.Body.String()) != `{"state":"verified"}` {
				t.Fatalf("adoption failed: %d %s", rec.Code, rec.Body.String())
			}
			if forwarded["tenantId"] != adoptTenant || forwarded["discoveryId"] != proof.id.String() || forwarded["discoveryBrowserHash"] != proof.hash() || forwarded["id"] != id || forwarded["browserHash"] == proof.hash() || len(forwarded["sourceHash"]) != 64 {
				t.Fatalf("adoption forwarded the wrong authority: %v", forwarded)
			}
			recovery := cookieNamed(rec, recoveryCookieName)
			spent := cookieNamed(rec, discoveryCookieName)
			if recovery == nil || !recovery.HttpOnly || !recovery.Secure || recovery.SameSite != http.SameSiteStrictMode || !strings.HasPrefix(recovery.Value, id+".") || strings.Contains(recovery.Value, proof.token) {
				t.Fatal("recovery capability missing or reuses the discovery secret")
			}
			if spent == nil || spent.MaxAge >= 0 {
				t.Fatal("spent discovery proof stayed in the browser")
			}
		})
	}
}

func TestAdoptRefusesAmbiguousOrUnprovenRequestsBeforePrivateIO(t *testing.T) {
	proofCookie, _ := discoveryProofCookie(t)
	id := func() string { return uuid.Must(uuid.NewV7()).String() }
	cap, _ := newCapability()
	foreignMarker, _ := newCapability()
	for _, tc := range []struct {
		name    string
		scopes  []string
		body    string
		cookies []*http.Cookie
		status  int
	}{
		{"scoped with a second tenant", []string{adoptScope}, adoptBody(id(), adoptTenant), []*http.Cookie{proofCookie}, 400},
		{"unscoped without a tenant", []string{"openid"}, adoptBody(id(), ""), []*http.Cookie{proofCookie}, 400},
		{"no mailbox proof", []string{adoptScope}, adoptBody(id(), ""), nil, 404},
		{"malformed mailbox proof", []string{adoptScope}, adoptBody(id(), ""), []*http.Cookie{{Name: discoveryCookieName, Value: "short"}}, 404},
		{"duplicate mailbox proof", []string{adoptScope}, adoptBody(id(), ""), []*http.Cookie{proofCookie, proofCookie}, 404},
		{"unknown field", []string{adoptScope}, strings.TrimSuffix(adoptBody(id(), ""), "}") + `,"email":"person@example.test"}`, []*http.Cookie{proofCookie}, 400},
		{"duplicate field", []string{adoptScope}, strings.TrimSuffix(adoptBody(id(), ""), "}") + `,"request_id":"` + id() + `"}`, []*http.Cookie{proofCookie}, 400},
		{"non-v7 request id", []string{adoptScope}, adoptBody(uuid.NewString(), ""), []*http.Cookie{proofCookie}, 400},
		{"foreign client request", nil, adoptBody(id(), ""), []*http.Cookie{proofCookie}, 400},
		{"active prepared command", []string{adoptScope}, adoptBody(id(), ""), []*http.Cookie{proofCookie, {Name: recoveryCookieName, Value: cap.id.String() + "." + cap.token}, {Name: recoveryCommandCookieName, Value: foreignMarker.id.String() + "." + cap.token}}, 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := "web"
			if tc.scopes == nil {
				client, tc.scopes = "foreign", []string{adoptScope}
			}
			r, calls := recoveryBroker(t, client, tc.scopes, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"state":"verified"}`)) })
			rec := recoveryCall(r, "POST", "/v1/auth/password-recovery/adopt", tc.body, tc.cookies...)
			if rec.Code != tc.status || calls.Load() != 0 {
				t.Fatalf("status=%d calls=%d body=%s", rec.Code, calls.Load(), rec.Body.String())
			}
			if cookieNamed(rec, discoveryCookieName) != nil {
				t.Fatal("refused adoption spent the discovery proof")
			}
		})
	}
}

func TestAdoptMapsOwnerOutcomesWithoutDisclosure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   int
		code   string
	}{
		{"no proof, wrong purpose or no account", 404, `{}`, 404, "password_recovery_expired"},
		{"invalid", 400, `{}`, 404, "password_recovery_expired"},
		{"rebound command", 409, `{}`, 409, "password_recovery_conflict"},
		{"owner unavailable", 503, `{}`, 503, "password_recovery_unavailable"},
		{"redirect", 302, ``, 503, "password_recovery_unavailable"},
		{"unexpected body", 200, `{"state":"verified","tenantId":"` + adoptTenant + `"}`, 503, "password_recovery_unavailable"},
		{"oversized body", 200, `{"state":"verified","x":"` + strings.Repeat("a", 9000) + `"}`, 503, "password_recovery_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := recoveryBroker(t, "web", []string{adoptScope}, func(w http.ResponseWriter, _ *http.Request) {
				if tc.status == 302 {
					w.Header().Set("Location", "https://elsewhere.example")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			proofCookie, _ := discoveryProofCookie(t)
			id := uuid.Must(uuid.NewV7()).String()
			rec := recoveryCall(r, "POST", "/v1/auth/password-recovery/adopt", adoptBody(id, ""), proofCookie)
			if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.code) || strings.Contains(rec.Body.String(), adoptTenant) {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if cookieNamed(rec, discoveryCookieName) != nil {
				t.Fatal("failed adoption spent the discovery proof")
			}
			// The recovery capability is installed before private I/O, so a retry reuses the ID.
			if recovery := cookieNamed(rec, recoveryCookieName); recovery == nil || !strings.HasPrefix(recovery.Value, id+".") {
				t.Fatal("request ID not frozen before the owner call")
			}
		})
	}
}

func TestDiscoveryStartForwardsOnlyAKnownPurpose(t *testing.T) {
	var forwarded map[string]string
	h, calls := discoveryHandlers(t, func(w http.ResponseWriter, req *http.Request) {
		forwarded = nil
		_ = json.NewDecoder(req.Body).Decode(&forwarded)
		w.WriteHeader(202)
		_, _ = w.Write([]byte(`{"state":"check_email"}`))
	})
	if rec := discoveryCall(h, `{"email":"person@example.test","purpose":"password_recovery"}`); rec.Code != 202 || forwarded["purpose"] != "password_recovery" {
		t.Fatalf("recovery purpose not forwarded: %d %v", rec.Code, forwarded)
	}
	if rec := discoveryCall(h, `{"email":"person@example.test"}`); rec.Code != 202 || forwarded["purpose"] != "" {
		t.Fatalf("finder purpose changed: %d %v", rec.Code, forwarded)
	}
	before := calls()
	if rec := discoveryCall(h, `{"email":"person@example.test","purpose":"admin"}`); rec.Code != 400 || calls() != before {
		t.Fatalf("unknown purpose reached the owner: %d", rec.Code)
	}
}
