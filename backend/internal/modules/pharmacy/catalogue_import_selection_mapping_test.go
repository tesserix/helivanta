package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // own owner contract under test
)

func TestCatalogueImportSelectionMappingRetirementBlocksNewIntentButPreservesOriginal(t *testing.T) {
	sc := newCatalogueSelectionScenario(t)
	s := sc.sourceScenario
	profile, revision := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	profileRoot := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/import-mappings/" + profile
	profileBody := `{"expected_version":0,"name":"TEST exact source mapping","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"}],"reason":"TEST original explicit source headers"}`
	createdProfile := do(s.r, "PUT", profileRoot+"/revisions/"+revision, "editor", profileBody)
	require.Equal(t, 201, createdProfile.Code, createdProfile.Body.String())
	provenance := fmt.Sprintf(`{"outlet_id":%q,"profile_id":%q,"revision_id":%q,"version":1}`, pharmaOutlet, profile, revision)
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":1,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}],"mapping_profile":%s}`, s.progress(t)["source_version"], provenance)
	previewPath := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	created := do(s.r, "PUT", previewPath, "editor", body)
	require.Equal(t, 201, created.Code, created.Body.String())
	rows := do(s.r, "GET", previewPath+"/rows", "editor", "")
	require.Equal(t, 200, rows.Code, rows.Body.String())
	var page struct {
		Data []pharmacy.CatalogueImportPreviewRow `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rows.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	root := previewPath + "/rows/" + page.Data[0].ID.String() + "/selections"
	input := strings.Replace(sc.input, `"preview_version":1`, `"preview_version":2`, 1)
	path := root + "/" + uuid.Must(uuid.NewV7()).String()
	original := do(s.r, "PUT", path, "editor", input)
	require.Equal(t, 201, original.Code, original.Body.String())
	retiredBody := strings.Replace(strings.Replace(profileBody, `"expected_version":0`, `"expected_version":1`, 1), `"state":"active"`, `"state":"retired"`, 1)
	retired := do(s.r, "PUT", profileRoot+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "editor", retiredBody)
	require.Equal(t, 201, retired.Code, retired.Body.String())
	for _, method := range []string{"GET", "PUT"} {
		value := ""
		if method == "PUT" {
			value = input
		}
		got := do(s.r, method, path, "editor", value)
		require.Equal(t, 200, got.Code, got.Body.String())
		require.JSONEq(t, original.Body.String(), got.Body.String())
	}
	next := strings.Replace(input, `"expected_version":0`, `"expected_version":1`, 1)
	refused := do(s.r, "PUT", root+"/"+uuid.Must(uuid.NewV7()).String(), "editor", next)
	require.Equal(t, 409, refused.Code, refused.Body.String())
}
