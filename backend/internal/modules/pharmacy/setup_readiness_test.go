package pharmacy_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

func TestOutletSetupReadinessSeparatesFactsFromProfessionalAuthority(t *testing.T) {
	w := newSaleWorld(t, true)
	response := do(w.r, "GET", licencePath("/operating-readiness"), "pharmacist", "")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var result struct {
		OutletID string                                  `json:"outlet_id"`
		Checks   []struct{ Code, Status, Reason string } `json:"checks"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	require.Equal(t, pharmaOutlet, result.OutletID)
	require.Len(t, result.Checks, 3)
	require.Equal(t, "business_setup", result.Checks[0].Code)
	require.Equal(t, "blocked", result.Checks[0].Status)
	require.Equal(t, "retail_licence", result.Checks[1].Code)
	require.Equal(t, "ready", result.Checks[1].Status)
	require.Equal(t, "professional_authority", result.Checks[2].Code)
	require.Equal(t, "unknown", result.Checks[2].Status)
	require.Equal(t, "professional_source_unverified", result.Checks[2].Reason)

	invalid := do(w.r, "GET", licencePath("/operating-readiness?tenant_id=other"), "pharmacist", "")
	require.Equal(t, http.StatusBadRequest, invalid.Code, invalid.Body.String())

	profile := testProfile("TEST private business address")
	saved := do(w.r, "PUT", "/v1/pharmacy/pharmacies/"+pharmaOrganization+"/business-profile", "editor", profileUpdate(t, profile, 0))
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	current := do(w.r, "GET", licencePath("/operating-readiness"), "pharmacist", "")
	require.Equal(t, http.StatusOK, current.Code, current.Body.String())
	require.NoError(t, json.Unmarshal(current.Body.Bytes(), &result))
	require.Equal(t, "ready", result.Checks[0].Status)
	require.Contains(t, current.Body.String(), `"business_profile_version":1`)
	require.NotContains(t, current.Body.String(), profile.Contact.Email)
	require.NotContains(t, current.Body.String(), "TEST private business address")

	require.NoError(t, w.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_setup_readiness_audit_failure", SQL: `CREATE FUNCTION test_setup_readiness_audit_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='pharmacy.setup_readiness.read' THEN RAISE EXCEPTION 'TEST audit unavailable';END IF;RETURN NEW;END $$;CREATE TRIGGER test_setup_readiness_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_setup_readiness_audit_failure();`}}))
	unavailable := do(w.r, "GET", licencePath("/operating-readiness"), "pharmacist", "")
	require.Equal(t, http.StatusServiceUnavailable, unavailable.Code, unavailable.Body.String())
	require.NotContains(t, unavailable.Body.String(), "business_profile_version")
}

func TestOutletSetupReadinessDoesNotDiscloseForeignOutlet(t *testing.T) {
	r, _ := catalogueHarness(t)
	response := do(r, "GET", licencePath("/operating-readiness"), "foreign", "")
	require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
	require.NotContains(t, response.Body.String(), "business_profile_version")
}

func TestOutletSetupReadinessRejectsChangedAccountBeforeFilters(t *testing.T) {
	w := newSaleWorld(t, true)
	for _, values := range [][]string{{"user-other"}, {""}, {"user-pharmacist", "user-other"}} {
		for _, suffix := range []string{"", "?unexpected=true"} {
			request := httptest.NewRequest(http.MethodGet, licencePath("/operating-readiness")+suffix, nil)
			request.Header.Set("Authorization", "Bearer pharmacist")
			for _, value := range values {
				request.Header.Add("X-Helivanta-Expected-Subject", value)
			}
			response := httptest.NewRecorder()
			w.r.ServeHTTP(response, request)
			require.Equal(t, http.StatusConflict, response.Code, response.Body.String())
			require.Contains(t, response.Body.String(), `"error":"session_changed"`)
			require.NotContains(t, response.Body.String(), "business_profile_version")
		}
	}
	for _, subject := range []string{"", "user-pharmacist"} {
		request := httptest.NewRequest(http.MethodGet, licencePath("/operating-readiness"), nil)
		request.Header.Set("Authorization", "Bearer pharmacist")
		if subject != "" {
			request.Header.Set("X-Helivanta-Expected-Subject", subject)
		}
		response := httptest.NewRecorder()
		w.r.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	}
}
