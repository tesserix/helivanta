package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCatalogueImportPreviewUsesOriginReadAndTargetWriteIndependently(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	origin := uuid.Must(uuid.NewV7()).String()
	root := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + origin
	createdOutlet := do(s.r, "PUT", root, "editor", `{"code":"TEST-ORIGIN","name":"TEST Mapping Origin","country_code":"IN","timezone":"Asia/Kolkata"}`)
	require.Equal(t, 200, createdOutlet.Code, createdOutlet.Body.String())
	for actor, level := range map[string]string{"editor": "editor", "sibling": "reader", "reader": "reader"} {
		grant := do(s.r, "PUT", root+"/access/user-"+actor, "editor", fmt.Sprintf(`{"level":%q}`, level))
		require.Equal(t, 200, grant.Code, grant.Body.String())
	}
	grantCatalogue(t, s.r, "user-sibling", "editor")
	profile, revision := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	profilePath := root + "/catalogue/import-mappings/" + profile + "/revisions/" + revision
	profileBody := `{"expected_version":0,"name":"TEST shared exact headers","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"}],"reason":"TEST reviewed reusable headers"}`
	createdProfile := do(s.r, "PUT", profilePath, "editor", profileBody)
	require.Equal(t, 201, createdProfile.Code, createdProfile.Body.String())
	require.Equal(t, 200, do(s.r, "GET", profilePath, "sibling", "").Code)
	provenance := fmt.Sprintf(`{"outlet_id":%q,"profile_id":%q,"revision_id":%q,"version":1}`, origin, profile, revision)
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}],"mapping_profile":%s}`, s.progress(t)["source_version"], provenance)
	path := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	created := do(s.r, "PUT", path, "sibling", body)
	require.Equal(t, 201, created.Code, created.Body.String())
	var receipt map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &receipt))
	require.JSONEq(t, provenance, string(receipt["mapping_profile"]))
	require.JSONEq(t, fmt.Sprintf(`%q`, pharmaOutlet), string(receipt["outlet_id"]))
	require.JSONEq(t, created.Body.String(), do(s.r, "GET", path, "reader", "").Body.String())
	refusedProfileWrite := do(s.r, "PUT", root+"/catalogue/import-mappings/"+profile+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "sibling", profileBody)
	require.Equal(t, 404, refusedProfileWrite.Code, refusedProfileWrite.Body.String())
	refusedTargetWrite := do(s.r, "PUT", s.path+"/previews/"+uuid.Must(uuid.NewV7()).String(), "reader", body)
	require.Equal(t, 404, refusedTargetWrite.Code, refusedTargetWrite.Body.String())
}
