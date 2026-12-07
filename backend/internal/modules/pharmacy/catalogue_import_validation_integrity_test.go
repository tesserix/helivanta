package pharmacy_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/testutil"
)

func TestCatalogueImportValidationRowsAreForcedScopedAndImmutable(t *testing.T) {
	f := newCatalogueValidationFixture(t)
	s := f.source
	path := f.previewPath + "/validations/" + uuid.Must(uuid.NewV7()).String()
	created := do(s.r, "PUT", path, "editor", `{"preview_version":1,"expected_version":0}`)
	require.Equal(t, 201, created.Code, created.Body.String())
	for _, tenant := range []string{testutil.TenantA, testutil.TenantB} {
		require.NoError(t, s.db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
			var count int64
			if err := tx.Table("pharmacy_catalogue_import_validations").Count(&count).Error; err != nil {
				return err
			}
			require.Zero(t, count, "Tenant identity alone cannot disclose validation receipts")
			return nil
		}))
	}
	for _, sql := range []string{"UPDATE pharmacy_catalogue_import_validations SET snapshot=snapshot", "DELETE FROM pharmacy_catalogue_import_validations", "TRUNCATE pharmacy_catalogue_import_validations"} {
		require.Error(t, catalogueTx(t, s.db, func(tx *gorm.DB) error { return tx.Exec(sql).Error }))
	}
	got := do(s.r, "GET", path, "editor", "")
	require.Equal(t, 200, got.Code, got.Body.String())
	require.JSONEq(t, created.Body.String(), got.Body.String())
}

func TestCatalogueImportValidationDatabaseBindsCompleteParentAndCanonicalIntent(t *testing.T) {
	f := newCatalogueValidationFixture(t)
	s := f.source
	firstID := uuid.Must(uuid.NewV7()).String()
	first := do(s.r, "PUT", f.previewPath+"/validations/"+firstID, "editor", `{"preview_version":1,"expected_version":0}`)
	require.Equal(t, 201, first.Code, first.Body.String())
	insert := func(tx *gorm.DB, patch, hashInput string) error {
		id := uuid.Must(uuid.NewV7()).String()
		return tx.Exec(`INSERT INTO pharmacy_catalogue_import_validations
   (id,tenant_id,outlet_id,preview_id,actor_subject,expected_version,version,preview_version,request_hash,snapshot,created_at)
   SELECT ?::uuid,tenant_id,outlet_id,preview_id,actor_subject,1,2,preview_version,
   encode(sha256(convert_to(?,'UTF8')),'hex'),
   snapshot||jsonb_build_object('id',?::text,'version',2,'input',jsonb_build_object('preview_version',1,'expected_version',1))||?::jsonb,created_at
   FROM pharmacy_catalogue_import_validations WHERE id=?`, id, hashInput, id, patch, firstID).Error
	}
	input := `{"preview_version":1,"expected_version":1}`
	rollback := errors.New("TEST roll back valid manifest control")
	err := catalogueTx(t, s.db, func(tx *gorm.DB) error {
		if err := insert(tx, `{}`, input); err != nil {
			return err
		}
		return rollback
	})
	require.ErrorIs(t, err, rollback, "The valid control must reach insertion under actual admission/RLS before forged variants are tested")
	for name, patch := range map[string]string{
		"fabricated progress":      `{"processed_row_count":1}`,
		"lost parent row":          `{"row_count":0}`,
		"changed preview evidence": `{"preview_sha256":"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}`,
		"changed upload":           `{"upload_sha256":"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}`,
		"invented completion":      `{"state":"complete"}`,
	} {
		t.Run(name, func(t *testing.T) {
			require.Error(t, catalogueTx(t, s.db, func(tx *gorm.DB) error { return insert(tx, patch, input) }))
		})
	}
	require.Error(t, catalogueTx(t, s.db, func(tx *gorm.DB) error { return insert(tx, `{}`, `{"preview_version":1,"expected_version":0}`) }), "A validly-shaped but different request fingerprint must not poison immutable replay")
}
