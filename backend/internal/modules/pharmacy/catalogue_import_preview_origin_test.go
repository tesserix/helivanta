package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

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
	revoked := do(s.r, "DELETE", root+"/access/user-sibling", "editor", "")
	require.Equal(t, 200, revoked.Code, revoked.Body.String())
	for _, method := range []string{"GET", "PUT"} {
		request := ""
		if method == "PUT" {
			request = body
		}
		original := do(s.r, method, path, "sibling", request)
		require.Equal(t, 200, original.Code, original.Body.String())
		require.JSONEq(t, created.Body.String(), original.Body.String())
	}
	next := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	refused := do(s.r, "PUT", next, "sibling", strings.Replace(body, `"expected_preview_version":0`, `"expected_preview_version":1`, 1))
	require.Equal(t, 404, refused.Code, refused.Body.String())
	require.Equal(t, 404, do(s.r, "GET", next+"/rows", "reader", "").Code)
}

func TestCatalogueImportPreviewRechecksOriginGrantAfterPrivateSourceRead(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	origin := uuid.Must(uuid.NewV7()).String()
	root := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + origin
	createdOutlet := do(s.r, "PUT", root, "editor", `{"code":"TEST-ORIGIN","name":"TEST Mapping Origin","country_code":"IN","timezone":"Asia/Kolkata"}`)
	require.Equal(t, 200, createdOutlet.Code, createdOutlet.Body.String())
	for actor, level := range map[string]string{"editor": "editor", "sibling": "reader"} {
		grant := do(s.r, "PUT", root+"/access/user-"+actor, "editor", fmt.Sprintf(`{"level":%q}`, level))
		require.Equal(t, 200, grant.Code, grant.Body.String())
	}
	grantCatalogue(t, s.r, "user-sibling", "editor")
	profile, revision := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	profilePath := root + "/catalogue/import-mappings/" + profile + "/revisions/" + revision
	createdProfile := do(s.r, "PUT", profilePath, "editor", `{"expected_version":0,"name":"TEST shared exact headers","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"}],"reason":"TEST reviewed reusable headers"}`)
	require.Equal(t, 201, createdProfile.Code, createdProfile.Body.String())
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}],"mapping_profile":{"outlet_id":%q,"profile_id":%q,"revision_id":%q,"version":1}}`, s.progress(t)["source_version"], origin, profile, revision)
	path := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	paused, resume := make(chan struct{}), make(chan struct{})
	var release sync.Once
	defer release.Do(func() { close(resume) })
	s.cloud.AfterReleasedRead(func() {
		close(paused)
		select {
		case <-resume:
		case <-t.Context().Done():
		}
	})
	defer s.cloud.AfterReleasedRead(nil)
	pending := make(chan *httptest.ResponseRecorder, 1)
	go func() { pending <- do(s.r, "PUT", path, "sibling", body) }()
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	select {
	case <-paused:
	case <-deadline.C:
		t.Fatal("Source read did not reach the controlled origin grant barrier")
	}
	revoked := do(s.r, "DELETE", root+"/access/user-sibling", "editor", "")
	require.Equal(t, 200, revoked.Code, revoked.Body.String())
	release.Do(func() { close(resume) })
	select {
	case original := <-pending:
		require.Equal(t, 404, original.Code, original.Body.String())
	case <-deadline.C:
		t.Fatal("Original preview did not finish after the origin grant was revoked")
	}
	require.Equal(t, 404, do(s.r, "GET", path, "reader", "").Code)
	require.Equal(t, 404, do(s.r, "GET", path+"/rows", "reader", "").Code)
	s.cloud.AfterReleasedRead(nil)
	manual := body[:strings.Index(body, `,"mapping_profile"`)] + "}"
	accepted := do(s.r, "PUT", s.path+"/previews/"+uuid.Must(uuid.NewV7()).String(), "sibling", manual)
	require.Equal(t, 201, accepted.Code, accepted.Body.String())
}
