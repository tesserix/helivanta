package pharmacy

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCatalogueImportValidationInputAcceptsOnlyExactSafeVersions(t *testing.T) {
	for _, raw := range []string{`{"preview_version":1,"expected_version":0}`, `{"preview_version":9007199254740991,"expected_version":9007199254740990}`} {
		var input CatalogueImportValidationInput
		require.NoError(t, json.Unmarshal([]byte(raw), &input))
		require.Positive(t, input.PreviewVersion)
	}
	for name, raw := range map[string]string{
		"missing expected version":   `{"preview_version":1}`,
		"missing preview version":    `{"expected_version":0}`,
		"duplicate expected version": `{"preview_version":1,"expected_version":1,"expected_version":0}`,
		"duplicate preview version":  `{"preview_version":2,"preview_version":1,"expected_version":0}`,
		"null expected":              `{"preview_version":1,"expected_version":null}`,
		"null preview":               `{"preview_version":null,"expected_version":0}`,
		"zero preview":               `{"preview_version":0,"expected_version":0}`,
		"negative expected":          `{"preview_version":1,"expected_version":-1}`,
		"unsafe preview":             `{"preview_version":9007199254740992,"expected_version":0}`,
		"unsafe expected":            `{"preview_version":1,"expected_version":9007199254740991}`,
		"fraction":                   `{"preview_version":1.5,"expected_version":0}`,
		"numeric string":             `{"preview_version":"1","expected_version":0}`,
		"untrusted actor":            `{"preview_version":1,"expected_version":0,"actor_subject":"user-editor"}`,
		"untrusted approval":         `{"preview_version":1,"expected_version":0,"state":"complete"}`,
		"extra JSON":                 `{"preview_version":1,"expected_version":0} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			var input CatalogueImportValidationInput
			require.Error(t, json.Unmarshal([]byte(raw), &input))
		})
	}
}
