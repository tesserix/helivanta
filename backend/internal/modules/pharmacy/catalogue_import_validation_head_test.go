package pharmacy_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

func TestCatalogueImportValidationHeadDiscoversLatestOriginalReceipt(t *testing.T) {
	f := newCatalogueValidationFixture(t)
	s := f.source
	path := f.previewPath + "/validations/latest"
	empty := do(s.r, "GET", path, "editor", "")
	require.Equal(t, 200, empty.Code, empty.Body.String())
	var head struct {
		TenantID     string          `json:"tenant_id"`
		OutletID     string          `json:"outlet_id"`
		BatchID      string          `json:"batch_id"`
		PreviewID    string          `json:"preview_id"`
		ActorSubject string          `json:"actor_subject"`
		Version      int64           `json:"version"`
		Validation   json.RawMessage `json:"validation"`
	}
	require.NoError(t, json.Unmarshal(empty.Body.Bytes(), &head))
	require.Equal(t, int64(0), head.Version)
	require.JSONEq(t, "null", string(head.Validation))
	require.Equal(t, testutil.TenantA.String(), head.TenantID)
	require.Equal(t, pharmaOutlet.String(), head.OutletID)
	require.Equal(t, s.input.BatchID.String(), head.BatchID)
	require.Equal(t, f.previewID, head.PreviewID)
	require.Equal(t, "user-editor", head.ActorSubject)
	var original string
	for version := range 2 {
		command := uuid.Must(uuid.NewV7()).String()
		body := `{"preview_version":1,"expected_version":0}`
		if version == 1 {
			body = `{"preview_version":1,"expected_version":1}`
		}
		accepted := do(s.r, "PUT", f.previewPath+"/validations/"+command, "editor", body)
		require.Equal(t, 201, accepted.Code, accepted.Body.String())
		original = accepted.Body.String()
		current := do(s.r, "GET", path, "editor", "")
		require.Equal(t, 200, current.Code, current.Body.String())
		require.NoError(t, json.Unmarshal(current.Body.Bytes(), &head))
		require.Equal(t, int64(version+1), head.Version)
		require.JSONEq(t, original, string(head.Validation))
	}
	for token, want := range map[string]int{"reader": 404, "foreign": 404, "unknown": 401} {
		denied := do(s.r, "GET", path, token, "")
		require.Equal(t, want, denied.Code, denied.Body.String())
		require.NotContains(t, denied.Body.String(), "preview_sha256")
	}
	query := do(s.r, "GET", path+"?limit=1", "editor", "")
	require.Equal(t, 400, query.Code, query.Body.String())
	wrong := strings.Replace(path, f.previewID, uuid.Must(uuid.NewV7()).String(), 1)
	require.Equal(t, 404, do(s.r, "GET", wrong, "editor", "").Code)
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_products").Count(&count).Error; err != nil {
			return err
		}
		require.Zero(t, count)
		return nil
	}))
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_validation_head_audit_failure", SQL: `CREATE FUNCTION test_validation_head_audit_failure()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.action='catalogue_validation_head_read' THEN RAISE EXCEPTION 'TEST audit unavailable';END IF;RETURN NEW;END $$;CREATE TRIGGER test_validation_head_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_validation_head_audit_failure();`}}))
	refused := do(s.r, "GET", path, "editor", "")
	require.Equal(t, 503, refused.Code, refused.Body.String())
	require.NotContains(t, refused.Body.String(), "preview_sha256")
}
