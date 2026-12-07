package pharmacy_test

import (
	"encoding/json"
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
