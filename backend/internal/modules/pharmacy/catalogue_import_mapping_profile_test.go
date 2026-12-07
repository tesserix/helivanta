package pharmacy_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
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
