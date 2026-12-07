package release

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCatalogueValidationPreparationStaysCompiledUnreleased(t *testing.T) {
	path := "/v1/pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/validations/:validation"
	for _, method := range []string{"PUT", "GET"} {
		key, ok := RouteCapability(method, path)
		require.True(t, ok)
		require.Equal(t, "pharmacy_catalogue_identity", key, "Preparing a manifest does not release incomplete all-row processing")
	}
}

func TestCatalogueValidationDiscoveryStaysCompiledUnreleased(t *testing.T) {
	key, ok := RouteCapability("GET", "/v1/pharmacy/pharmacies/:pharmacy/outlets/:outlet/catalogue/imports/:batch/previews/:preview/validations/latest")
	require.True(t, ok)
	require.Equal(t, "pharmacy_catalogue_identity", key)
}
