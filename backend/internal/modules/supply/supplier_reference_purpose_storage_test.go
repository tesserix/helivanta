package supply_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply" //nolint:depguard // Own module's purpose-isolation regression.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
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

type legacyReferencePurposeModule struct{ *supply.Module }

func (m legacyReferencePurposeModule) Migrations() []tenantdb.Migration {
	migrations := m.Module.Migrations()
	for i, migration := range migrations {
		if migration.ID == "0027_supply_reference_purpose_protection" {
			return migrations[:i]
		}
	}
	panic("missing supplier reference purpose migration in test fixture")
}

func TestSupplierReferenceAdmissionPurposeMigrationRefusesPriorDrift(t *testing.T) {
	for _, table := range []string{"supply_parties", "supply_purchase_orders"} {
		t.Run(table, func(t *testing.T) {
			module := supply.New()
			_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{legacyReferencePurposeModule{module}}})
			require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_change_prior_purpose_policy", SQL: "ALTER POLICY tenant_isolation ON " + table + " USING(true)"}}))
			var pg *pgconn.PgError
			require.ErrorAs(t, db.Migrate(t.Context(), module.Migrations()), &pg)
			require.Equal(t, "23514", pg.Code)
			require.Contains(t, pg.Message, "supply purpose policies changed")
			require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
				var count int64
				require.NoError(t, tx.Raw(`SELECT count(*) FROM pg_policy WHERE polrelid='supply_supplier_reference_connections'::regclass AND polname IN ('operating_choice_purpose','partner_shipment_purpose')`).Scan(&count).Error)
				require.Zero(t, count, "refused migration must not partially install or re-seal policies")
				return nil
			}))
		})
	}
}

func TestSupplierReferenceAdmissionPurposeSupportRefusesNewPolicyDrift(t *testing.T) {
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{supply.New()}})
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_change_reference_purpose_policy", SQL: "ALTER POLICY partner_shipment_purpose ON supply_supplier_reference_connections USING(true)"}}))
	require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		var supported bool
		require.NoError(t, tx.Raw("SELECT supply_partner_shipment_support()").Scan(&supported).Error)
		require.False(t, supported, "reference-table policies must remain in the shipment integrity check")
		return nil
	}))
}
