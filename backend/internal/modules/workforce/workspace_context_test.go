package workforce_test

import (
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/workforce" //nolint:depguard // module under test
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestWorkspaceContextUsesOnlyTheTenantOnboardingRegistration(t *testing.T) {
	r, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{
		Modules: []platform.Module{workforce.New()},
		Tokens:  map[string]string{"owner": testutil.TenantA, "member": testutil.TenantA, "foreign": testutil.TenantB},
		Perms:   map[string][]authz.Permission{"owner": {workforce.PermHospitalManage}},
	})
	read := func(token string) *httptest.ResponseRecorder {
		return testutil.Do(r, "GET", "/v1/workforce/workspace-context", token, "")
	}
	require.Equal(t, 503, read("member").Code, "unknown registration must not default to hospital")
	id := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, testutil.Do(r, "PUT", "/v1/workforce/hospitals/"+id, "owner", `{"name":"SYN Initial Hospital"}`).Code)
	require.Equal(t, 503, read("member").Code, "an arbitrary hospital is not the onboarding type")
	register := func(resource string) {
		require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "synthetic-registration-fixture"), testutil.TenantA, func(tx *gorm.DB) error {
			return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) VALUES(?,'system:serviceaccount:onboarding:onboarding-api','workspace_initialized','workforce_workspace_onboarding',?)`, testutil.TenantA, resource).Error
		}))
	}
	register(id)
	got := read("member")
	require.Equal(t, 200, got.Code, got.Body.String())
	require.JSONEq(t, `{"tenant_id":"`+testutil.TenantA+`","subject":"user-member","kind":"hospital"}`, got.Body.String())
	require.Equal(t, "no-store", got.Header().Get("Cache-Control"))
	require.Equal(t, 503, read("foreign").Code)
	require.Equal(t, 401, read("unknown").Code)
	require.Equal(t, 400, testutil.Do(r, "GET", "/v1/workforce/workspace-context?tenant_id="+testutil.TenantB, "member", "").Code)
	second := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 200, testutil.Do(r, "PUT", "/v1/workforce/hospitals/"+second, "owner", `{"name":"SYN Later Hospital"}`).Code)
	require.JSONEq(t, got.Body.String(), read("member").Body.String(), "later modules do not redefine onboarding")
	register(second)
	require.Equal(t, 503, read("member").Code, "ambiguous initial registrations must not be guessed")
}

func TestWorkspaceContextRejectsChangedAccountIntentBeforeReadingRegistration(t *testing.T) {
	r, _, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{
		Modules: []platform.Module{workforce.New()}, Tokens: map[string]string{"member": testutil.TenantA},
	})
	for _, headers := range []map[string]string{
		{"X-Helivanta-Expected-Tenant": testutil.TenantB},
		{"X-Helivanta-Expected-Subject": "other-member"},
	} {
		request := httptest.NewRequest("GET", "/v1/workforce/workspace-context", nil)
		request.Header.Set("Authorization", "Bearer member")
		for name, value := range headers {
			request.Header.Set(name, value)
		}
		response := httptest.NewRecorder()
		r.ServeHTTP(response, request)
		require.Equal(t, 409, response.Code, response.Body.String())
	}
}
