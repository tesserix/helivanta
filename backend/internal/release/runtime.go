package release

import (
	"errors"

	"github.com/tesserix/helivanta/pkg/tenantdb"
)

// ForRuntime selects one release authority; AWS uses the product database.
func ForRuntime(db *tenantdb.DB, environment, issuer string, getenv func(string) string) (*Service, error) {
	if getenv == nil {
		return nil, errors.New("release runtime configuration unavailable")
	}
	switch getenv("HELIVANTA_RELEASE_PROVIDER") {
	case "database":
		for _, key := range []string{"HELIVANTA_IDENTITY_FIXTURE", "GROWTHBOOK_API_URL", "GROWTHBOOK_SDK_KEY_FILE", "RELEASE_PILOT_POLICY_FILE"} {
			if getenv(key) != "" {
				return nil, errors.New("database release policy has competing configuration")
			}
		}
		return FromDatabase(db, getenv("HELIVANTA_RELEASE_ENVIRONMENT"))
	case "", "growthbook":
		if getenv("HELIVANTA_RELEASE_ENVIRONMENT") != "" {
			return nil, errors.New("release database environment requires the database provider")
		}
		if fixture := getenv("HELIVANTA_IDENTITY_FIXTURE"); fixture != "" {
			return DevelopmentFixture(environment, issuer, fixture)
		}
		return FromFile(getenv("GROWTHBOOK_API_URL"), getenv("GROWTHBOOK_SDK_KEY_FILE"), getenv("RELEASE_PILOT_POLICY_FILE"))
	default:
		return nil, errors.New("unknown release runtime provider")
	}
}
