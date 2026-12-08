package supply_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply" //nolint:depguard // Own module's purpose-isolation regression.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"gorm.io/gorm"
)

func TestSupplierReferenceAdmissionPreservesExistingPurposeSupport(t *testing.T) {
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{supply.New()}})
	require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		var support struct {
			Choices   bool
			Shipments bool
		}
		require.NoError(t, tx.Raw(`SELECT supply_operating_choice_support() AS choices, supply_partner_shipment_support() AS shipments`).Scan(&support).Error)
		require.True(t, support.Choices, "reference tables must preserve current operating-location discovery")
		require.True(t, support.Shipments, "reference tables must preserve current shared-shipment disclosure")
		for _, table := range []string{"supply_supplier_reference_connections", "supply_supplier_reference_transmissions", "supply_supplier_reference_acknowledgements"} {
			var count int64
			require.NoError(t, tx.Raw(`SELECT count(*) FROM pg_policy WHERE polrelid=to_regclass(?) AND NOT polpermissive
			 AND ((polname IN ('operating_choice_purpose','partner_shipment_purpose') AND polcmd='*' AND polqual IS NOT NULL AND polwithcheck IS NOT NULL)
			 OR (polname IN ('operating_choice_delete','partner_shipment_delete') AND polcmd='d' AND polqual IS NOT NULL))`, "public."+table).Scan(&count).Error)
			require.Equal(t, int64(4), count, table)
		}
		return nil
	}))
}
