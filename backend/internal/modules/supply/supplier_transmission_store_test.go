package supply_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply"                         //nolint:depguard // Own module external storage test.
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own module's generated data-only wire models.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

// Storage/row-scope evidence; current actor and trading admission remain separate API gates.
func TestSupplierReferenceTransmissionStorageRetainsTheOriginalSourceAndActor(t *testing.T) {
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{supply.New()}})
	source, scope, _ := supply.TestReferenceSourceOrderAt(t, time.Now().UTC().Add(-time.Minute))
	actor := supplierorder.Actor{Subject: "TEST-reference-source-operator", StaffID: uuid.New()}
	ctx := tenantdb.WithActor(t.Context(), actor.Subject)
	frame := map[string]string{"app.supply_order_mode": "seller_write", "app.supply_order_product": source.Terms.Seller.Product, "app.supply_order_organization": source.Terms.Seller.OrganizationID.String(), "app.supply_order_location": source.Terms.Seller.LocationID.String(), "app.supply_order_actor_staff": actor.StaffID.String()}
	var retained supplycontract.SupplierReferenceTransmission
	require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			// The relationship is only an owner-local FK fixture, not a current consent proof.
			relationship, err := suppliertrade.PrepareRelationship(source.Input.RelationshipID, source.Terms, actor.Subject, source.CreatedAt.Add(-time.Second))
			if err != nil {
				return err
			}
			original := suppliertrade.SupplierRelationshipInput{Terms: relationship.Terms, Reason: "TEST storage reference"}
			if err := supply.TestSaveTradeRelationship(tx, relationship, &original, actor.Subject, nil); err != nil {
				return err
			}
			if err := supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: source}, actor.Subject, &actor.StaffID, nil); err != nil {
				return err
			}
			var at time.Time
			if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
				return err
			}
			var replayed bool
			retained, replayed, err = supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: uuid.New(), Reason: "TEST protocol storage"}, at)
			require.False(t, replayed)
			return err
		})
	}))
	require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			var count int64
			if err := tx.Table("supply_supplier_reference_transmissions").Where("tenant_id=? AND id=? AND order_id=? AND actor_staff_id=?", source.OwnerTenantID, retained.ID, source.ID, actor.StaffID).Count(&count).Error; err != nil {
				return err
			}
			require.Equal(t, int64(1), count)
			recovered, err := supply.TestLoadReferenceTransmission(tx, source.OwnerTenantID, scope, retained.ID)
			require.NoError(t, err)
			require.Equal(t, retained, recovered)
			current, err := supply.TestLoadPurchaseOrder(tx, source.OwnerTenantID.String(), source.ID)
			if err != nil {
				return err
			}
			require.Equal(t, "incoming", current.Order.Status)
			return nil
		})
	}))
	for _, test := range []struct {
		name           string
		setting, value string
	}{
		{"no source frame", "app.supply_order_mode", ""},
		{"buyer frame", "app.supply_order_mode", "buyer_read"},
		{"exchange frame", "app.supply_order_mode", "exchange"},
		{"wrong organization", "app.supply_order_organization", uuid.New().String()},
		{"wrong location", "app.supply_order_location", uuid.New().String()},
		{"wrong product", "app.supply_order_product", "pharmacy"},
	} {
		t.Run(test.name, func(t *testing.T) {
			denied := make(map[string]string, len(frame))
			for key, value := range frame {
				denied[key] = value
			}
			denied[test.setting] = test.value
			require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, denied, func() error {
					var count int64
					err := tx.Table("supply_supplier_reference_transmissions").Where("tenant_id=? AND id=?", source.OwnerTenantID, retained.ID).Count(&count).Error
					require.Zero(t, count)
					_, loadErr := supply.TestLoadReferenceTransmission(tx, source.OwnerTenantID, scope, retained.ID)
					require.ErrorIs(t, loadErr, gorm.ErrRecordNotFound)
					return err
				})
			}))
		})
	}
	t.Run("foreign tenant", func(t *testing.T) {
		require.NoError(t, db.WithTenant(ctx, uuid.NewString(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var count int64
				err := tx.Table("supply_supplier_reference_transmissions").Where("id=?", retained.ID).Count(&count).Error
				require.Zero(t, count)
				return err
			})
		}))
	})
	for _, statement := range []string{
		"UPDATE supply_supplier_reference_transmissions SET intent_sha256=intent_sha256 WHERE id=?",
		"DELETE FROM supply_supplier_reference_transmissions WHERE id=?",
	} {
		t.Run(statement[:6], func(t *testing.T) {
			require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, frame, func() error { return tx.Exec(statement, retained.ID).Error })
			}))
		})
	}
	for _, test := range []struct {
		name   string
		change func(*supplycontract.SupplierReferenceTransmission)
	}{
		{"actor subject mismatch", func(r *supplycontract.SupplierReferenceTransmission) { r.ActorSubject = "TEST-foreign-actor" }},
		{"actor Staff mismatch", func(r *supplycontract.SupplierReferenceTransmission) { r.ActorStaffID = uuid.New() }},
		{"stale source version", func(r *supplycontract.SupplierReferenceTransmission) {
			r.SourceOrderVersion++
			r.Input.ExpectedOrderVersion++
		}},
		{"foreign source digest", func(r *supplycontract.SupplierReferenceTransmission) { r.SourceInputSha256 = strings.Repeat("0", 64) }},
		{"altered original units", func(r *supplycontract.SupplierReferenceTransmission) { r.Document.Lines[0].Units = "999" }},
		{"foreign original line", func(r *supplycontract.SupplierReferenceTransmission) { r.Document.Lines[0].ID = uuid.New() }},
		{"altered synthetic mapping", func(r *supplycontract.SupplierReferenceTransmission) {
			r.Document.Lines[0].SupplierSku = "TEST-FOREIGN"
		}},
		{"duplicate business order", func(r *supplycontract.SupplierReferenceTransmission) {
			r.Input.ConnectionID = retained.Input.ConnectionID
			r.Document.ConnectionID = retained.Input.ConnectionID
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, frame, func() error {
					var at time.Time
					if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
						return err
					}
					candidate, err := supply.TestPrepareReferenceTransmission(source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: uuid.New(), Reason: "TEST denied persistence"}, source, at)
					require.NoError(t, err)
					test.change(&candidate)
					return supply.TestInsertReferenceTransmission(tx, candidate)
				})
			}))
		})
	}
	require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			var count int64
			if err := tx.Table("supply_supplier_reference_transmissions").Count(&count).Error; err != nil {
				return err
			}
			require.Equal(t, int64(1), count)
			return nil
		})
	}))

	t.Run("generated profile rejects JSON nulls", func(t *testing.T) {
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			raw, err := json.Marshal(retained.Document)
			require.NoError(t, err)
			for _, path := range []string{"{profile}", "{connection_id}", "{order_id}", "{revision}", "{lines}", "{lines,0,id}", "{lines,0,supplier_sku}", "{lines,0,units}", "{lines,0,unit_code}"} {
				var valid bool
				require.NoError(t, tx.Raw("SELECT COALESCE(supply_reference_document_valid(jsonb_set(?::jsonb,?::text[],'null'::jsonb)),false)", string(raw), path).Scan(&valid).Error)
				require.False(t, valid, path)
			}
			return nil
		}))
	})
	t.Run("audit and preparation roll back together", func(t *testing.T) {
		rolledBack := uuid.Must(uuid.NewV7())
		sentinel := errors.New("TEST rollback after preparation")
		err := db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				require.NoError(t, tx.Raw("SELECT clock_timestamp()").Scan(&at).Error)
				candidate, err := supply.TestPrepareReferenceTransmission(source.OwnerTenantID, scope, rolledBack, actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: uuid.New(), Reason: "TEST rollback"}, source, at)
				require.NoError(t, err)
				require.NoError(t, supply.TestInsertReferenceTransmission(tx, candidate))
				var count int64
				require.NoError(t, tx.Table("audit_events").Where("resource_id=? AND action=?", rolledBack, "supplier_reference_transmission_prepared").Count(&count).Error)
				require.Equal(t, int64(1), count)
				return sentinel
			})
		})
		require.ErrorIs(t, err, sentinel)
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				for _, table := range []string{"supply_supplier_reference_transmissions", "audit_events"} {
					key := "id"
					if table == "audit_events" {
						key = "resource_id"
					}
					var count int64
					require.NoError(t, tx.Table(table).Where(key+"=?", rolledBack).Count(&count).Error)
					require.Zero(t, count)
				}
				return nil
			})
		}))
	})

	t.Run("recover original evidence after seller acceptance", func(t *testing.T) {
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				require.NoError(t, tx.Raw("SELECT clock_timestamp()").Scan(&at).Error)
				accepted, _, err := supplierorder.Decide(source, supplierorder.SupplierOrderDecisionInput{ExpectedVersion: source.Version, Decision: "approve", Reason: "TEST independent seller acceptance"}, actor, at)
				require.NoError(t, err)
				if err := supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: accepted}, actor.Subject, &actor.StaffID, nil); err != nil {
					return err
				}
				return nil
			})
		}))
		readFrame := make(map[string]string, len(frame))
		for k, v := range frame {
			readFrame[k] = v
		}
		readFrame["app.supply_order_mode"] = "seller_read"
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, readFrame, func() error {
				recovered, err := supply.TestLoadReferenceTransmission(tx, source.OwnerTenantID, scope, retained.ID)
				require.NoError(t, err)
				require.Equal(t, retained, recovered)
				current, err := supply.TestLoadPurchaseOrder(tx, source.OwnerTenantID.String(), source.ID)
				require.NoError(t, err)
				require.Equal(t, "accepted", current.Order.Status)
				require.Greater(t, current.Order.Version, recovered.SourceOrderVersion)
				_, err = supply.TestLoadReferenceTransmission(tx, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()))
				require.ErrorIs(t, err, gorm.ErrRecordNotFound)
				return nil
			})
		}))
	})

	t.Run("command recovery precedes current version checks", func(t *testing.T) {
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				recovered, replayed, err := supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, retained.ID, actor, retained.Input, time.Now().UTC())
				require.NoError(t, err)
				require.True(t, replayed)
				require.Equal(t, retained, recovered)
				changed := retained.Input
				changed.Reason = "TEST changed replay"
				_, _, err = supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, retained.ID, actor, changed, time.Now().UTC())
				require.ErrorIs(t, err, supplierorder.ErrConflict)
				foreignActor := actor
				foreignActor.StaffID = uuid.New()
				_, _, err = supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, retained.ID, foreignActor, retained.Input, time.Now().UTC())
				require.ErrorIs(t, err, supplierorder.ErrConflict)
				_, _, err = supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, retained.Input, time.Now().UTC())
				require.ErrorIs(t, err, supplierorder.ErrConflict)
				return nil
			})
		}))
	})

	for _, sameCommand := range []bool{true, false} {
		name := "concurrent duplicate business order"
		if sameCommand {
			name = "concurrent original command"
		}
		t.Run(name, func(t *testing.T) {
			connection := uuid.New()
			command := uuid.Must(uuid.NewV7())
			type outcome struct {
				receipt  supplycontract.SupplierReferenceTransmission
				replayed bool
				err      error
			}
			results := make(chan outcome, 2)
			start := make(chan struct{})
			for i := 0; i < 2; i++ {
				candidate := command
				if !sameCommand && i == 1 {
					candidate = uuid.Must(uuid.NewV7())
				}
				go func() {
					<-start
					var result outcome
					result.err = db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
						return supply.TestPurchaseOrderFrame(tx, frame, func() error {
							var at time.Time
							if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
								return err
							}
							var err error
							result.receipt, result.replayed, err = supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, candidate, actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version + 1, ConnectionID: connection, Reason: "TEST concurrent command"}, at)
							return err
						})
					})
					results <- result
				}()
			}
			close(start)
			created, replayed, conflicts := 0, 0, 0
			var original uuid.UUID
			for i := 0; i < 2; i++ {
				result := <-results
				if result.err != nil {
					require.ErrorIs(t, result.err, supplierorder.ErrConflict)
					conflicts++
					continue
				}
				if result.replayed {
					replayed++
				} else {
					created++
				}
				if original == uuid.Nil {
					original = result.receipt.ID
				} else {
					require.Equal(t, original, result.receipt.ID)
				}
			}
			require.Equal(t, 1, created)
			if sameCommand {
				require.Equal(t, 1, replayed)
				require.Zero(t, conflicts)
			} else {
				require.Zero(t, replayed)
				require.Equal(t, 1, conflicts)
			}
		})
	}

}
