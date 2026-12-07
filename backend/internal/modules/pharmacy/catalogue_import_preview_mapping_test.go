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
	"github.com/tesserix/helivanta/pkg/tenantdb"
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

func TestCatalogueImportPreviewRefusesUnboundProfileReferencesWithoutRows(t *testing.T) {
	for _, name := range []string{"other outlet", "missing profile", "missing revision", "stale version", "changed targets", "changed format", "reordered bindings"} {
		t.Run(name, func(t *testing.T) {
			s := newCatalogueSourceScenario(t)
			status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
			require.NoError(t, err)
			require.Equal(t, "available", status)
			profile, revision := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
			columns := `[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]`
			format := "text/csv"
			if name == "changed format" {
				format = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
			}
			profileBody := fmt.Sprintf(`{"expected_version":0,"name":"TEST private source mapping","state":"active","content_type":%q,"columns":%s,"reason":"TEST reviewed explicit source headers"}`, format, columns)
			profileRoot := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/import-mappings/" + profile
			created := do(s.r, "PUT", profileRoot+"/revisions/"+revision, "editor", profileBody)
			require.Equal(t, 201, created.Code, created.Body.String())
			outlet, version, want := pharmaOutlet, 1, 409
			switch name {
			case "other outlet":
				outlet, want = uuid.Must(uuid.NewV7()).String(), 404
			case "missing profile":
				profile, want = uuid.Must(uuid.NewV7()).String(), 404
			case "missing revision":
				revision, want = uuid.Must(uuid.NewV7()).String(), 404
			case "stale version":
				version = 2
			case "changed targets":
				columns = strings.Replace(columns, "brand_name", "generic_name", 1)
			case "reordered bindings":
				columns = `[{"header":"Label","field":"brand_name"},{"header":"Code","field":"local_code"}]`
			}
			body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":%s,"mapping_profile":{"outlet_id":%q,"profile_id":%q,"revision_id":%q,"version":%d}}`, s.progress(t)["source_version"], columns, outlet, profile, revision, version)
			path := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
			refused := do(s.r, "PUT", path, "editor", body)
			require.Equal(t, want, refused.Code, refused.Body.String())
			require.NotContains(t, refused.Body.String(), "TEST private")
			require.Equal(t, 404, do(s.r, "GET", path, "reader", "").Code)
			require.Equal(t, 404, do(s.r, "GET", path+"/rows", "reader", "").Code)
		})
	}
}

func TestCatalogueImportPreviewRechecksProfileAfterPrivateSourceRead(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	profile, revision := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	root := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/import-mappings/" + profile + "/revisions/"
	profileBody := `{"expected_version":0,"name":"TEST original source mapping","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"}],"reason":"TEST exact original headers"}`
	require.Equal(t, 201, do(s.r, "PUT", root+revision, "editor", profileBody).Code)
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}],"mapping_profile":{"outlet_id":%q,"profile_id":%q,"revision_id":%q,"version":1}}`, s.progress(t)["source_version"], pharmaOutlet, profile, revision)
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
	go func() { pending <- do(s.r, "PUT", path, "editor", body) }()
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	select {
	case <-paused:
	case <-deadline.C:
		t.Fatal("Source read did not reach the controlled profile barrier")
	}
	retired := strings.Replace(strings.Replace(profileBody, `"expected_version":0`, `"expected_version":1`, 1), `"state":"active"`, `"state":"retired"`, 1)
	require.Equal(t, 201, do(s.r, "PUT", root+uuid.Must(uuid.NewV7()).String(), "editor", retired).Code)
	require.Equal(t, 409, do(s.r, "PUT", path, "editor", body).Code)
	release.Do(func() { close(resume) })
	select {
	case original := <-pending:
		require.Equal(t, 409, original.Code, original.Body.String())
	case <-deadline.C:
		t.Fatal("Original preview did not finish after the profile changed")
	}
	require.Equal(t, 404, do(s.r, "GET", path, "reader", "").Code)
	require.Equal(t, 404, do(s.r, "GET", path+"/rows", "reader", "").Code)
}

func TestCatalogueImportPreviewProfileFinalAuditFailurePreservesOriginalRetry(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	profile, revision := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	root := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/import-mappings/" + profile + "/revisions/"
	profileBody := `{"expected_version":0,"name":"TEST audit-bound mapping","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"}],"reason":"TEST exact source headers"}`
	require.Equal(t, 201, do(s.r, "PUT", root+revision, "editor", profileBody).Code)
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}],"mapping_profile":{"outlet_id":%q,"profile_id":%q,"revision_id":%q,"version":1}}`, s.progress(t)["source_version"], pharmaOutlet, profile, revision)
	path := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	faults := make(chan error, 1)
	s.cloud.AfterReleasedRead(func() {
		faults <- s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_preview_mapping_final_audit", SQL: `CREATE FUNCTION test_preview_mapping_audit()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.action='catalogue_import_mapping_read' THEN RAISE EXCEPTION 'TEST private mapping audit fault';END IF;RETURN NEW;END $$;CREATE TRIGGER test_preview_mapping_audit BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_preview_mapping_audit();`}})
	})
	failed := do(s.r, "PUT", path, "editor", body)
	select {
	case fault := <-faults:
		require.NoError(t, fault)
	default:
		t.Fatal("Profile audit fault was not installed after the private source read")
	}
	require.Equal(t, 503, failed.Code, failed.Body.String())
	require.NotContains(t, failed.Body.String(), "TEST private")
	require.Equal(t, 404, do(s.r, "GET", path, "reader", "").Code)
	require.Equal(t, 404, do(s.r, "GET", path+"/rows", "reader", "").Code)
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_preview_mapping_final_audit_restore", SQL: `DROP TRIGGER test_preview_mapping_audit ON audit_events;`}}))
	retried := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 201, retried.Code, retried.Body.String())
}
