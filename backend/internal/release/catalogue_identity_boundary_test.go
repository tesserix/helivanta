package release

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCatalogueValidationIdentityDefinitionRemainsCompiledOnly(t *testing.T) {
	const key = "pharmacy_catalogue_identity"
	const root = "/v1/pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/validations"
	for _, route := range []struct{ method, path string }{{"GET", root + "/latest"}, {"PUT", root + "/:validation"}, {"GET", root + "/:validation"}, {"PUT", root + "/:validation/chunks/:command"}, {"GET", root + "/:validation/chunks/:command"}, {"GET", root + "/:validation/progress"}, {"GET", root + "/:validation/rows"}} {
		actual, known := RouteCapability(route.method, route.path)
		require.True(t, known)
		require.Equal(t, key, actual)
	}
	features := map[string]any{}
	for _, definition := range definitions {
		features[flagPrefix+definition.Key] = map[string]bool{"defaultValue": true}
	}
	encoded, err := json.Marshal(map[string]any{"features": features})
	require.NoError(t, err)
	body := string(encoded)
	now := time.Now().UTC()
	service := testService(t, &body, &now)
	require.NoError(t, service.Refresh(t.Context()))
	tenant := uuid.MustParse("0199e000-0000-7000-8000-000000000001")
	snapshot, err := service.Snapshot(t.Context(), tenant, "TEST-owner")
	require.NoError(t, err)
	require.True(t, available(t, snapshot, "pharmacy_catalogue_proposals"))
	require.False(t, available(t, snapshot, key), "Provider values must not release incomplete identity/import work")
	delete(features, flagPrefix+key)
	encoded, err = json.Marshal(map[string]any{"features": features})
	require.NoError(t, err)
	body = string(encoded)
	require.NoError(t, service.Refresh(t.Context()))
	snapshot, err = service.Snapshot(t.Context(), tenant, "TEST-owner")
	require.NoError(t, err)
	require.True(t, available(t, snapshot, "pharmacy_catalogue_proposals"), "An absent new disabled flag must not interrupt the existing MVP")
	require.False(t, available(t, snapshot, key))

	for _, definition := range definitions {
		if definition.Key == key {
			require.False(t, definition.Eligible)
			require.False(t, definition.PilotEligible)
			require.Equal(t, []string{"pharmacy_catalogue_proposals"}, definition.Dependencies)
		}
	}
	_, err = DevelopmentFixture("prod", "https://auth.tesserix.app", "true", key)
	require.Error(t, err)
	fixture, err := DevelopmentFixture("dev", "http://auth.tesserix.localhost:20080", "true", "team_accounts", "pharmacy_setup", "pharmacy_catalogue_proposals", key)
	require.NoError(t, err)
	require.NoError(t, fixture.Refresh(t.Context()))
	fixtureSnapshot, err := fixture.Snapshot(t.Context(), tenant, "TEST-owner")
	require.NoError(t, err)
	require.True(t, available(t, fixtureSnapshot, key), "Only the explicit synthetic fixture exercises the compiled workflow")
	require.False(t, available(t, fixtureSnapshot, "pharmacy_catalogue"))
	require.False(t, available(t, fixtureSnapshot, "pharmacy_stock"))
}
