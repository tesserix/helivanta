package pharmacy_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/drugmaster" //nolint:depguard // real canonical source publication under test
	"github.com/tesserix/helivanta/internal/modules/pharmacy"   //nolint:depguard // own owner migration under test
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

type pharmacyBeforeCatalogueSelections struct{ *pharmacy.Module }

func (m pharmacyBeforeCatalogueSelections) Migrations() []tenantdb.Migration {
	all := m.Module.Migrations()
	for i, migration := range all {
		if migration.ID == "0087_pharmacy_catalogue_import_selections" {
			return all[:i]
		}
	}
	panic("catalogue selection migration missing")
}

func TestCatalogueImportSelectionUpgradePreservesPopulatedSourceAndPreview(t *testing.T) {
	module := pharmacy.New()
	prior := pharmacyBeforeCatalogueSelections{module}
	sc := newCatalogueSelectionScenarioWithModules(t, drugmaster.New(), prior)
	s := sc.sourceScenario
	previewPath := strings.Split(sc.root, "/rows/")[0]
	before := do(s.r, "GET", previewPath, "editor", "")
	require.Equal(t, 200, before.Code, before.Body.String())
	rows := do(s.r, "GET", previewPath+"/rows", "editor", "")
	require.Equal(t, 200, rows.Code, rows.Body.String())
	require.NoError(t, s.db.Migrate(t.Context(), module.Migrations()[len(prior.Migrations()):]))
	after := do(s.r, "GET", previewPath, "editor", "")
	require.Equal(t, 200, after.Code, after.Body.String())
	require.JSONEq(t, before.Body.String(), after.Body.String())
	afterRows := do(s.r, "GET", previewPath+"/rows", "editor", "")
	require.Equal(t, 200, afterRows.Code, afterRows.Body.String())
	require.JSONEq(t, rows.Body.String(), afterRows.Body.String())
	require.NoError(t, s.db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		var secured bool
		if err := tx.Raw(`SELECT bool_and(relrowsecurity AND relforcerowsecurity) FROM pg_class WHERE oid IN('pharmacy_catalogue_import_previews'::regclass,'pharmacy_catalogue_import_preview_rows'::regclass,'pharmacy_catalogue_import_selections'::regclass)`).Scan(&secured).Error; err != nil {
			return err
		}
		require.True(t, secured)
		return nil
	}))
	created := do(s.r, "PUT", sc.root+"/"+uuid.Must(uuid.NewV7()).String(), "editor", sc.input)
	require.Equal(t, 201, created.Code, created.Body.String())
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var healthy bool
		if err := tx.Raw("SELECT pharmacy_operating_choice_integrity() AND pharmacy_stocktake_hospital_integrity() AND pharmacy_stocktake_hospital_choice_integrity() AND pharmacy_stocktake_source_recovery_integrity()").Scan(&healthy).Error; err != nil {
			return err
		}
		require.True(t, healthy)
		return nil
	}))
}
