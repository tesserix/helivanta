package pharmacy_test

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestCatalogueImportMappingProfileRetainsOriginalRevisionAndReadAudit(t *testing.T) {
	r, db := catalogueImportHarness(t)
	profile, command := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	root := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/import-mappings/" + profile
	path := root + "/revisions/" + command
	body := `{"expected_version":0,"name":"TEST legacy CSV mapping","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}],"reason":"TEST reviewed exact source headers"}`
	created := do(r, "PUT", path, "editor", body)
	require.Equal(t, 201, created.Code, created.Body.String())
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &receipt))
	require.Equal(t, command, receipt["id"])
	require.Equal(t, profile, receipt["profile_id"])
	require.Equal(t, pharmaOutlet, receipt["outlet_id"])
	require.Equal(t, float64(1), receipt["version"])
	require.Equal(t, "TEST legacy CSV mapping", receipt["name"])
	require.Equal(t, "text/csv", receipt["content_type"])
	require.Equal(t, "user-editor", receipt["actor_subject"])
	require.Equal(t, "active", receipt["state"])
	require.Len(t, receipt["columns"], 2)
	recovered := do(r, "GET", path, "reader", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, created.Body.String(), recovered.Body.String())
	replayed := do(r, "PUT", path, "editor", body)
	require.Equal(t, 200, replayed.Code, replayed.Body.String())
	require.JSONEq(t, created.Body.String(), replayed.Body.String())
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_mapping_revisions").Where("id=?", command).Count(&count).Error; err != nil {
			return err
		}
		require.Equal(t, int64(1), count)
		if err := tx.Table("audit_events").Where("action=? AND actor_subject=? AND resource_id=?", "catalogue_import_mapping_read", "user-reader", command).Count(&count).Error; err != nil {
			return err
		}
		require.Equal(t, int64(1), count)
		return nil
	}))
}

func TestCatalogueImportMappingConcurrentCommandsRetainOnlyOneVersion(t *testing.T) {
	for _, sameCommand := range []bool{false, true} {
		t.Run(map[bool]string{false: "competing commands", true: "exact replay"}[sameCommand], func(t *testing.T) {
			r, db := catalogueImportHarness(t)
			profile := uuid.Must(uuid.NewV7()).String()
			root := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/import-mappings/" + profile + "/revisions/"
			commands := []string{uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()}
			if sameCommand {
				commands[1] = commands[0]
			}
			body := `{"expected_version":0,"name":"TEST concurrent mapping","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"}],"reason":"TEST concurrent original intent"}`
			start := make(chan struct{})
			results := make(chan *httptest.ResponseRecorder, 2)
			for _, command := range commands {
				go func() {
					<-start
					results <- do(r, "PUT", root+command, "editor", body)
				}()
			}
			close(start)
			first, second := <-results, <-results
			want := []int{201, 409}
			if sameCommand {
				want = []int{201, 200}
				require.JSONEq(t, first.Body.String(), second.Body.String())
			}
			require.ElementsMatch(t, want, []int{first.Code, second.Code}, first.Body.String(), second.Body.String())
			require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
				var count int64
				if err := tx.Table("pharmacy_catalogue_import_mapping_revisions").Where("profile_id=?", profile).Count(&count).Error; err != nil {
					return err
				}
				require.Equal(t, int64(1), count)
				return nil
			}))
		})
	}
}

func TestCatalogueImportMappingAuditFailureRefusesEveryReadAndRollsBackNewRevision(t *testing.T) {
	r, db := catalogueImportHarness(t)
	collection := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/import-mappings"
	profile, command := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	root := collection + "/" + profile
	body := `{"expected_version":0,"name":"TEST private mapping","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"}],"reason":"TEST private mapping review"}`
	path := root + "/revisions/" + command
	require.Equal(t, 201, do(r, "PUT", path, "editor", body).Code)
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_mapping_audit_failure", SQL: `CREATE FUNCTION test_mapping_audit_failure()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.resource_type IN('pharmacy_catalogue_import_mapping_revisions','pharmacy_catalogue_import_mapping_heads') THEN RAISE EXCEPTION 'TEST private mapping audit failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_mapping_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_mapping_audit_failure();`}}))
	for _, read := range []string{path, root + "/latest", root + "/revisions", collection} {
		failed := do(r, "GET", read, "reader", "")
		require.Equal(t, 503, failed.Code, failed.Body.String())
		require.NotContains(t, failed.Body.String(), "TEST private")
	}
	replay := do(r, "PUT", path, "editor", body)
	require.Equal(t, 503, replay.Code, replay.Body.String())
	next := uuid.Must(uuid.NewV7()).String()
	changed := strings.Replace(body, `"expected_version":0`, `"expected_version":1`, 1)
	failed := do(r, "PUT", root+"/revisions/"+next, "editor", changed)
	require.Equal(t, 503, failed.Code, failed.Body.String())
	require.NotContains(t, failed.Body.String(), "TEST private")
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_mapping_revisions").Where("id=?", next).Count(&count).Error; err != nil {
			return err
		}
		require.Zero(t, count)
		var head struct{ Version int64 }
		if err := tx.Table("pharmacy_catalogue_import_mapping_heads").Select("version").Where("id=?", profile).Take(&head).Error; err != nil {
			return err
		}
		require.Equal(t, int64(1), head.Version)
		return nil
	}))
}

func TestCatalogueImportMappingHeadPaginationKeepsOriginalAnchorAcrossRevisions(t *testing.T) {
	r, _ := catalogueImportHarness(t)
	collection := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/import-mappings"
	body := `{"expected_version":0,"name":"TEST paginated mapping","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"}],"reason":"TEST paginated mapping review"}`
	var ids []string
	for range 3 {
		profile := uuid.Must(uuid.NewV7()).String()
		ids = append(ids, profile)
		require.Equal(t, 201, do(r, "PUT", collection+"/"+profile+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "editor", body).Code)
	}
	var first catalogueHistoryPage
	response := do(r, "GET", collection+"?limit=1", "reader", "")
	require.Equal(t, 200, response.Code, response.Body.String())
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &first))
	require.Len(t, first.Data, 1)
	require.True(t, first.Page.HasMore)
	require.NotNil(t, first.Page.NextCursor)
	firstID := first.Data[0]["profile_id"].(string)
	// Updating an older head must not move it ahead of the issued cursor.
	changed := strings.Replace(body, `"expected_version":0`, `"expected_version":1`, 1)
	require.Equal(t, 201, do(r, "PUT", collection+"/"+ids[0]+"/revisions/"+uuid.Must(uuid.NewV7()).String(), "editor", changed).Code)
	cursor := url.QueryEscape(*first.Page.NextCursor)
	var rest catalogueHistoryPage
	response = do(r, "GET", collection+"?limit=2&cursor="+cursor, "reader", "")
	require.Equal(t, 200, response.Code, response.Body.String())
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &rest))
	require.Len(t, rest.Data, 2)
	require.False(t, rest.Page.HasMore)
	seen := []string{firstID}
	for _, row := range rest.Data {
		id := row["profile_id"].(string)
		require.NotContains(t, seen, id)
		seen = append(seen, id)
		if id == ids[0] {
			require.Equal(t, float64(2), row["version"])
		}
	}
	require.ElementsMatch(t, ids, seen)
	require.Equal(t, 400, do(r, "GET", collection+"?limit=2&cursor="+cursor, "editor", "").Code)
	require.Equal(t, 400, do(r, "GET", collection+"/"+ids[0]+"/revisions?cursor="+cursor, "reader", "").Code)
}

func TestCatalogueImportMappingRevisionRetainsHistoryAfterRetirementAndRefusesChangedIntent(t *testing.T) {
	r, _ := catalogueImportHarness(t)
	profile, original := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	root := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/import-mappings/" + profile + "/revisions/"
	body := `{"expected_version":0,"name":"TEST original mapping","state":"active","content_type":"text/csv","columns":[{"header":"Code","field":"local_code"}],"reason":"TEST original reviewed mapping"}`
	created := do(r, "PUT", root+original, "editor", body)
	require.Equal(t, 201, created.Code, created.Body.String())
	retiredBody := strings.Replace(strings.Replace(body, `"expected_version":0`, `"expected_version":1`, 1), `"state":"active"`, `"state":"retired"`, 1)
	retired := do(r, "PUT", root+uuid.Must(uuid.NewV7()).String(), "editor", retiredBody)
	require.Equal(t, 201, retired.Code, retired.Body.String())
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(retired.Body.Bytes(), &receipt))
	require.Equal(t, float64(2), receipt["version"])
	require.Equal(t, "retired", receipt["state"])
	latest := do(r, "GET", strings.TrimSuffix(root, "/revisions/")+"/latest", "reader", "")
	require.Equal(t, 200, latest.Code, latest.Body.String())
	require.JSONEq(t, retired.Body.String(), latest.Body.String())
	history := do(r, "GET", strings.TrimSuffix(root, "/"), "reader", "")
	require.Equal(t, 200, history.Code, history.Body.String())
	var page struct {
		Data []json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(history.Body.Bytes(), &page))
	require.Len(t, page.Data, 2)

	for _, method := range []string{"GET", "PUT"} {
		request := ""
		if method == "PUT" {
			request = body
		}
		recovered := do(r, method, root+original, "editor", request)
		require.Equal(t, 200, recovered.Code, recovered.Body.String())
		require.JSONEq(t, created.Body.String(), recovered.Body.String())
	}
	require.Equal(t, 409, do(r, "PUT", root+original, "editor", retiredBody).Code)
	require.Equal(t, 409, do(r, "PUT", root+uuid.Must(uuid.NewV7()).String(), "editor", body).Code)
	for actor, status := range map[string]int{"reader": 404, "sibling": 404, "foreign": 404, "denied": 403} {
		require.Equal(t, status, do(r, "PUT", root+uuid.Must(uuid.NewV7()).String(), actor, retiredBody).Code)
	}
	require.Equal(t, 404, do(r, "GET", root+original, "foreign", "").Code)
	require.Equal(t, 404, do(r, "GET", root+original, "sibling", "").Code)
}
