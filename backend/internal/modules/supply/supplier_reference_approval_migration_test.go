package supply_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply"                         //nolint:depguard // Own module external migration test.
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module's generated data-only wire models.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestSupplierReferenceApprovalMigrationRefusesLegacyDuplicatesWithoutErasingEvidence(t *testing.T) {
	module := supply.New()
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{legacyReferenceApprovalModule{module}}})
	source, scope, _ := supply.TestReferenceSourceOrderAt(t, time.Now().UTC().Add(-time.Minute))
	actor := supplierorder.Actor{Subject: "TEST-legacy-duplicate-migration", StaffID: uuid.New()}
	ctx := tenantdb.WithActor(t.Context(), actor.Subject)
	frame := map[string]string{"app.supply_order_mode": "seller_write", "app.supply_order_product": source.Terms.Seller.Product, "app.supply_order_organization": source.Terms.Seller.OrganizationID.String(), "app.supply_order_location": source.Terms.Seller.LocationID.String(), "app.supply_order_actor_staff": actor.StaffID.String(), "app.supplier_exchange_mode": "transmission_write"}
	var originals []supplycontract.SupplierReferenceTransmission
	require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			relationship, err := suppliertrade.PrepareRelationship(source.Input.RelationshipID, source.Terms, actor.Subject, source.CreatedAt.Add(-time.Second))
			if err != nil {
				return err
			}
			input := suppliertrade.SupplierRelationshipInput{Terms: relationship.Terms, Reason: "TEST legacy approval fixture"}
			if err := supply.TestSaveTradeRelationship(tx, relationship, &input, actor.Subject, nil); err != nil {
				return err
			}
			if err := supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: source}, actor.Subject, &actor.StaffID, nil); err != nil {
				return err
			}
			for range 2 {
				id := uuid.Must(uuid.NewV7())
				configurationFrame := make(map[string]string, len(frame))
				for key, value := range frame {
					configurationFrame[key] = value
				}
				configurationFrame["app.supplier_exchange_mode"] = "connection_write"
				var connection supply.TestReferenceConnection
				if err := supply.TestPurchaseOrderFrame(tx, configurationFrame, func() error {
					var at time.Time
					if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
						return err
					}
					connection, _, err = supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 0, actor, supply.TestReferenceConnectionInput{Name: "TEST legacy connection", Endpoint: "http://127.0.0.1:12345", CredentialReference: "synthetic-test/" + source.OwnerTenantID.String() + "/" + id.String(), Status: "active", Reason: "TEST legacy source", ValidFrom: at.Add(-time.Minute), ExpiresAt: at.Add(time.Hour)}, at)
					return err
				}); err != nil {
					return err
				}
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				candidate, err := supply.TestPrepareReferenceTransmission(source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: connection.ID, ExpectedConnectionVersion: connection.Version, Reason: "TEST reproduce legacy duplicate"}, source, connection, at)
				if err != nil {
					return err
				}
				if err := supply.TestInsertReferenceTransmission(tx, candidate); err != nil {
					return err
				}
				originals = append(originals, candidate)
			}
			return nil
		})
	}))
	var pg *pgconn.PgError
	require.ErrorAs(t, db.Migrate(t.Context(), module.Migrations()), &pg)
	require.Equal(t, "23505", pg.Code)
	require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			for _, original := range originals {
				retained, err := supply.TestLoadReferenceTransmission(tx, source.OwnerTenantID, scope, original.ID)
				require.NoError(t, err)
				require.Equal(t, original, retained)
				var count int64
				require.NoError(t, tx.Table("audit_events").Where("resource_id=? AND action=?", original.ID, "supplier_reference_transmission_prepared").Count(&count).Error)
				require.Equal(t, int64(1), count)
			}
			return nil
		})
	}))
	require.NoError(t, db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		var count int64
		require.NoError(t, tx.Table("schema_migrations").Where("id=?", "0026_supply_reference_approval_identity").Count(&count).Error)
		require.Zero(t, count)
		require.NoError(t, tx.Raw("SELECT count(*) FROM pg_catalog.pg_constraint WHERE conrelid='supply_supplier_reference_transmissions'::regclass AND conname='supply_reference_transmission_approval_unique'").Scan(&count).Error)
		require.Zero(t, count)
		return nil
	}))
}
