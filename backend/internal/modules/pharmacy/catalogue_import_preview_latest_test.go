package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCatalogueImportPreviewLatestRecoversCurrentRevision(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	path := s.path + "/previews/latest"
	before := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 200, before.Code, before.Body.String())
	require.JSONEq(t, fmt.Sprintf(`{"batch_id":%q,"outlet_id":%q,"preview":null}`, s.input.BatchID, s.input.OutletID), before.Body.String())
	require.Equal(t, "no-store", before.Header().Get("Cache-Control"))
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	var first string
	for version := 1; version <= 2; version++ {
		id := uuid.Must(uuid.NewV7()).String()
		body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":%d,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, s.progress(t)["source_version"], version-1)
		created := do(s.r, "PUT", s.path+"/previews/"+id, "editor", body)
		require.Equal(t, 201, created.Code, created.Body.String())
		s.cloud.DenyReads(true)
		current := do(s.r, "GET", path, "reader", "")
		s.cloud.DenyReads(false)
		require.Equal(t, 200, current.Code, current.Body.String())
		var latest map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(current.Body.Bytes(), &latest))
		require.JSONEq(t, created.Body.String(), string(latest["preview"]))
		require.JSONEq(t, fmt.Sprintf(`%q`, s.input.BatchID), string(latest["batch_id"]))
		require.NotContains(t, current.Body.String(), "TEST private item")
		require.NotContains(t, current.Body.String(), "storage.googleapis.com")
		if version == 1 {
			first = id
		}
	}
	old := do(s.r, "GET", s.path+"/previews/"+first, "reader", "")
	require.Equal(t, 200, old.Code)
	var original map[string]any
	require.NoError(t, json.Unmarshal(old.Body.Bytes(), &original))
	require.Equal(t, float64(1), original["preview_version"])
	for _, actor := range []string{"sibling", "foreign"} {
		denied := do(s.r, "GET", path, actor, "")
		require.Equal(t, 404, denied.Code, denied.Body.String())
	}
	missing := do(s.r, "GET", catalogueImportCollection()+"/"+uuid.Must(uuid.NewV7()).String()+"/previews/latest", "reader", "")
	require.Equal(t, 404, missing.Code, missing.Body.String())
	invalid := do(s.r, "GET", path+"?actor_subject=editor", "reader", "")
	require.Equal(t, 400, invalid.Code, invalid.Body.String())
}

func TestCatalogueImportPreviewLatestRequiresAuditForEmptyAndPopulatedHeads(t *testing.T) {
	for _, action := range []string{"catalogue_import_source_read", "catalogue_import_preview_read"} {
		t.Run(action, func(t *testing.T) {
			s := newCatalogueSourceScenario(t)
			path := s.path + "/previews/latest"
			if action == "catalogue_import_preview_read" {
				status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
				require.NoError(t, err)
				require.Equal(t, "available", status)
				body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}]}`, s.progress(t)["source_version"])
				created := do(s.r, "PUT", s.path+"/previews/"+uuid.Must(uuid.NewV7()).String(), "editor", body)
				require.Equal(t, 201, created.Code, created.Body.String())
			}
			auditCount := func() int64 {
				var count int64
				require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
					return tx.Table("audit_events").Where("actor_subject=? AND action IN ?", "user-reader", []string{"catalogue_import_source_read", "catalogue_import_preview_read"}).Count(&count).Error
				}))
				return count
			}
			before := auditCount()
			fault := fmt.Sprintf(`CREATE FUNCTION test_latest_preview_audit()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.action='%s' THEN RAISE EXCEPTION 'TEST private audit failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_latest_preview_audit BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_latest_preview_audit();`, action)
			require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_latest_preview_audit_fault", SQL: fault}}))
			failed := do(s.r, "GET", path, "reader", "")
			require.Equal(t, 503, failed.Code, failed.Body.String())
			require.NotContains(t, failed.Body.String(), `"preview":`)
			require.NotContains(t, failed.Body.String(), "TEST private")
			require.Equal(t, before, auditCount(), "a failed final audit must roll back the whole read transaction")
			require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_latest_preview_audit_restore", SQL: `DROP TRIGGER test_latest_preview_audit ON audit_events;`}}))
			recovered := do(s.r, "GET", path, "reader", "")
			require.Equal(t, 200, recovered.Code, recovered.Body.String())
			want := int64(1)
			if action == "catalogue_import_preview_read" {
				want = 2
			}
			require.Equal(t, before+want, auditCount())
		})
	}
}
