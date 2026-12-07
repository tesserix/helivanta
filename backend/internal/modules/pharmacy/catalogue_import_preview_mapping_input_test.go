package pharmacy_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	pharmacy "github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // owning module wire compatibility
)

func TestCatalogueImportPreviewMappingReferencePreservesManualCommandBytes(t *testing.T) {
	manual := `{"source_version":4,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}]}`
	for _, body := range []string{manual, strings.TrimSuffix(manual, "}") + `,"mapping_profile":null}`} {
		var input pharmacy.CatalogueImportPreviewInput
		require.NoError(t, json.Unmarshal([]byte(body), &input))
		require.Nil(t, input.MappingProfile)
		encoded, err := json.Marshal(input)
		require.NoError(t, err)
		require.Equal(t, manual, string(encoded), "legacy request hashes depend on these original ordered bytes")
	}
	encoded, err := json.Marshal(pharmacy.CatalogueImportPreview{})
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "mapping_profile")
	id := "0199e000-0000-7000-8000-000000000004"
	reference := `{"outlet_id":"` + id + `","profile_id":"` + id + `","revision_id":"` + id + `","version":1}`
	body := strings.TrimSuffix(manual, "}") + `,"mapping_profile":` + reference + `}`
	var input pharmacy.CatalogueImportPreviewInput
	require.NoError(t, json.Unmarshal([]byte(body), &input))
	require.NotNil(t, input.MappingProfile)
	require.Equal(t, int64(1), input.MappingProfile.Version)
	encoded, err = json.Marshal(input)
	require.NoError(t, err)
	require.Equal(t, body, string(encoded))
	for _, invalid := range []string{
		strings.Replace(body, `"version":1`, `"version":0`, 1),
		strings.Replace(body, `"version":1`, `"version":9007199254740992`, 1),
		strings.Replace(body, `"version":1`, `"version":null`, 1),
		strings.Replace(body, `"version":1`, `"version":1,"trusted":true`, 1),
		strings.Replace(body, `"version":1`, `"version":1,"version":1`, 1),
		strings.Replace(body, `"revision_id":"`+id+`"`, `"revision_id":null`, 1),
		strings.Replace(body, `"revision_id":"`+id+`",`, "", 1),
		strings.Replace(body, id, "0199e000-0000-4000-8000-000000000004", 1),
		strings.TrimSuffix(body, "}") + `,"mapping_profile":` + reference + `}`,
	} {
		var value pharmacy.CatalogueImportPreviewInput
		require.Error(t, json.Unmarshal([]byte(invalid), &value))
	}
}
