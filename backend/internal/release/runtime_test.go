package release

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRuntimeDatabaseSelectionRejectsCompetingProviderAndFixtureAuthority(t *testing.T) {
	db := databasePolicyFixture(t)
	settings := map[string]string{"HELIVANTA_RELEASE_PROVIDER": "database", "HELIVANTA_RELEASE_ENVIRONMENT": "development"}
	getenv := func(key string) string { return settings[key] }
	service, err := ForRuntime(db, "aws-development", "https://cognito-idp.ap-south-1.amazonaws.com/development", getenv)
	require.NoError(t, err)
	require.NotNil(t, service.database)
	require.Empty(t, service.endpoint)
	require.NoError(t, service.Refresh(t.Context()))
	for _, key := range []string{"HELIVANTA_IDENTITY_FIXTURE", "GROWTHBOOK_API_URL", "GROWTHBOOK_SDK_KEY_FILE", "RELEASE_PILOT_POLICY_FILE"} {
		settings[key] = "configured"
		_, err = ForRuntime(db, "aws-development", "unused", getenv)
		require.Error(t, err)
		delete(settings, key)
	}
	settings["HELIVANTA_RELEASE_ENVIRONMENT"] = "wrong"
	_, err = ForRuntime(db, "aws-development", "unused", getenv)
	require.Error(t, err)
	settings["HELIVANTA_RELEASE_PROVIDER"] = "unknown"
	_, err = ForRuntime(db, "aws-development", "unused", getenv)
	require.Error(t, err)
}
