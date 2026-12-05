package customeronboarding

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalIdentityResolverRequiresExplicitDevelopmentIssuer(t *testing.T) {
	for _, tc := range []struct {
		env, issuer, enabled string
		ok                   bool
	}{
		{"dev", "http://auth.tesserix.localhost:20080", "true", true},
		{"production", "http://auth.tesserix.localhost:20080", "true", false},
		{"dev", "https://auth.tesserix.app", "true", false},
		{"dev", "http://auth.tesserix.localhost:20080", "", false},
		{"test", "http://auth.tesserix.localhost:20080", "true", false},
	} {
		resolver, err := NewLocalIdentityResolver(tc.env, tc.issuer, tc.enabled)
		if (err == nil) != tc.ok || (resolver != nil) != tc.ok {
			t.Fatal("unsafe local identity resolver accepted")
		}
	}
}

func TestLocalRecoveryOwnerRequiresBothExplicitFixturesAndTheDevelopmentIssuer(t *testing.T) {
	for _, tc := range []struct {
		env, issuer, enabled, identity string
		allowed                        bool
	}{
		{"dev", "http://auth.tesserix.localhost:20080", "true", "true", true},
		{"production", "http://auth.tesserix.localhost:20080", "true", "true", false},
		{"dev", "https://auth.tesserix.app", "true", "true", false},
		{"dev", "http://auth.tesserix.localhost:20080", "", "true", false},
		{"dev", "http://auth.tesserix.localhost:20080", "true", "", false},
	} {
		owner, err := NewLocalPasswordRecoveryOwner(tc.env, tc.issuer, tc.enabled, tc.identity)
		if (err == nil) != tc.allowed || (owner != nil) != tc.allowed {
			t.Fatal("unsafe recovery fixture owner accepted")
		}
		if tc.allowed && (owner.origin != "http://helivanta.localhost:4301" || owner.base != "http://127.0.0.1:18787" || !owner.localIdentityFixture) {
			t.Fatal("recovery fixture escaped fixed local destinations")
		}
	}
}

func TestLocalCustomerOwnerRequiresAnExplicitLocalWorkload(t *testing.T) {
	for _, tc := range []struct {
		env, issuer, enabled, identity string
		allowed                        bool
	}{
		{"dev", "http://auth.tesserix.localhost:20080", "true", "true", true},
		{"production", "http://auth.tesserix.localhost:20080", "true", "true", false},
		{"dev", "https://auth.tesserix.app", "true", "true", false},
		{"dev", "http://auth.tesserix.localhost:20080", "", "true", false},
		{"dev", "http://auth.tesserix.localhost:20080", "true", "", false},
	} {
		owner, err := NewLocalCustomerOwner(tc.env, tc.issuer, tc.enabled, tc.identity)
		if (err == nil) != tc.allowed || (owner != nil) != tc.allowed {
			t.Fatal("unsafe local signup owner accepted")
		}
		if !tc.allowed {
			continue
		}
		for _, origin := range []string{"http://helivanta.localhost:4301", "https://helivanta.app", "http://localhost:4301"} {
			recorder := httptest.NewRecorder()
			context, _ := gin.CreateTestContext(recorder)
			context.Request = httptest.NewRequest(http.MethodPost, "/auth/signup", strings.NewReader(`{}`))
			context.Request.Header.Set("Origin", origin)
			context.Request.Header.Set("Content-Type", "application/json")
			owner.Start(context)
			expected := http.StatusForbidden
			if origin == "http://helivanta.localhost:4301" {
				expected = http.StatusBadRequest
			}
			if recorder.Code != expected {
				t.Fatalf("origin boundary: got %d want %d", recorder.Code, expected)
			}
		}
		if owner.localIdentityFixture || owner.tokenFile != "/var/run/customer-onboarding/token" || owner.base != "http://127.0.0.1:18787" {
			t.Fatal("signup did not retain its real local workload boundary")
		}
	}
}
