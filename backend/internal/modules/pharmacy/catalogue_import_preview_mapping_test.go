package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCatalogueImportPreviewRetainsExactMappingRevisionAfterRetirement(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	profile, revision := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	profileRoot := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/import-mappings/" + profile
	profileBody := `{"expected_version":0,"name":"TEST exact source mapping","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"}],"reason":"TEST original explicit source headers"}`
	createdProfile := do(s.r, "PUT", profileRoot+"/revisions/"+revision, "editor", profileBody)
	require.Equal(t, 201, createdProfile.Code, createdProfile.Body.String())
	provenance := fmt.Sprintf(`{"outlet_id":%q,"profile_id":%q,"revision_id":%q,"version":1}`, pharmaOutlet, profile, revision)
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}],"mapping_profile":%s}`, s.progress(t)["source_version"], provenance)
	preview := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	created := do(s.r, "PUT", preview, "editor", body)
	require.Equal(t, 201, created.Code, created.Body.String())
	var receipt map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &receipt))
	require.JSONEq(t, provenance, string(receipt["mapping_profile"]))
	retiredBody := strings.Replace(strings.Replace(profileBody, `"expected_version":0`, `"expected_version":1`, 1), `"state":"active"`, `"state":"retired"`, 1)
	retired := do(s.r, "PUT", profileRoot+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "editor", retiredBody)
	require.Equal(t, 201, retired.Code, retired.Body.String())
	for _, method := range []string{"GET", "PUT"} {
		request := ""
		if method == "PUT" {
			request = body
		}
		original := do(s.r, method, preview, "editor", request)
		require.Equal(t, 200, original.Code, original.Body.String())
		require.JSONEq(t, created.Body.String(), original.Body.String())
	}
	stale := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	staleBody := strings.Replace(body, `"expected_preview_version":0`, `"expected_preview_version":1`, 1)
	refused := do(s.r, "PUT", stale, "editor", staleBody)
	require.Equal(t, 409, refused.Code, refused.Body.String())
	require.Equal(t, 404, do(s.r, "GET", stale, "reader", "").Code)
	require.Equal(t, 404, do(s.r, "GET", stale+"/rows", "reader", "").Code)
}
