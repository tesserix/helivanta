package supply_test

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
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

type legacyReferenceApprovalModule struct{ *supply.Module }

func (m legacyReferenceApprovalModule) Migrations() []tenantdb.Migration {
	migrations := m.Module.Migrations()
	for i, migration := range migrations {
		if migration.ID == "0026_supply_reference_approval_identity" {
			return migrations[:i]
		}
	}
	panic("missing supplier reference approval migration in test fixture")
}

// Storage/row-scope evidence; current actor and trading admission remain separate API gates.
func TestSupplierReferenceTransmissionStorageRetainsTheOriginalSourceAndActor(t *testing.T) {
	module := supply.New()
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{legacyReferenceApprovalModule{module}}})
	source, scope, _ := supply.TestReferenceSourceOrderAt(t, time.Now().UTC().Add(-time.Minute))
	actor := supplierorder.Actor{Subject: "TEST-reference-source-operator", StaffID: uuid.New()}
	ctx := tenantdb.WithActor(t.Context(), actor.Subject)
	frame := map[string]string{"app.supply_order_mode": "seller_write", "app.supply_order_product": source.Terms.Seller.Product, "app.supply_order_organization": source.Terms.Seller.OrganizationID.String(), "app.supply_order_location": source.Terms.Seller.LocationID.String(), "app.supply_order_actor_staff": actor.StaffID.String(), "app.supplier_exchange_mode": "transmission_write"}
	saveSibling := func(t *testing.T, incoming supplierorder.SupplierOrder, accepted bool) {
		t.Helper()
		require.NoError(t, db.WithTenant(ctx, incoming.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				if err := supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: incoming}, actor.Subject, &actor.StaffID, nil); err != nil {
					return err
				}
				if !accepted {
					return nil
				}
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				order, _, err := supplierorder.Decide(incoming, supplierorder.SupplierOrderDecisionInput{ExpectedVersion: incoming.Version, Decision: "approve", Reason: "TEST independent sibling acceptance"}, actor, at)
				if err != nil {
					return err
				}
				return supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: order}, actor.Subject, &actor.StaffID, nil)
			})
		}))
	}
	configureConnection := func(t *testing.T, id uuid.UUID, endpoint string) supply.TestReferenceConnection {
		t.Helper()
		configurationFrame := make(map[string]string, len(frame))
		for k, v := range frame {
			configurationFrame[k] = v
		}
		configurationFrame["app.supplier_exchange_mode"] = "connection_write"
		var connection supply.TestReferenceConnection
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, configurationFrame, func() error {
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				var err error
				connection, _, err = supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 0, actor, supply.TestReferenceConnectionInput{Name: "TEST transmission counterparty", Endpoint: endpoint, CredentialReference: "synthetic-test/" + source.OwnerTenantID.String() + "/" + id.String(), Status: "active", Reason: "TEST explicit source connection", ValidFrom: at.Add(-time.Minute), ExpiresAt: at.Add(time.Hour)}, at)
				return err
			})
		}))
		return connection
	}
	newConnection := func(t *testing.T) supply.TestReferenceConnection {
		return configureConnection(t, uuid.Must(uuid.NewV7()), "http://127.0.0.1:12345")
	}
	initialConnection := newConnection(t)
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
			retained, replayed, err = supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: initialConnection.ID, ExpectedConnectionVersion: initialConnection.Version, Reason: "TEST protocol storage"}, at)
			require.False(t, replayed)
			return err
		})
	}))
	require.NoError(t, db.Migrate(t.Context(), module.Migrations()))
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
		{"wrong connection digest", func(r *supplycontract.SupplierReferenceTransmission) { r.ConnectionSha256 = strings.Repeat("0", 64) }},
		{"wrong connection revision", func(r *supplycontract.SupplierReferenceTransmission) {
			r.ConnectionVersion++
			r.Input.ExpectedConnectionVersion++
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
			r.ConnectionVersion = retained.ConnectionVersion
			r.Input.ExpectedConnectionVersion = retained.ConnectionVersion
			r.ConnectionSha256 = retained.ConnectionSha256
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			source, scope := source, scope
			if test.name != "duplicate business order" {
				source, scope, _ = supply.TestReferenceSiblingOrderAt(t, source, time.Now().UTC().Add(-time.Minute))
				saveSibling(t, source, false)
			}
			connection := newConnection(t)
			require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, frame, func() error {
					var at time.Time
					if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
						return err
					}
					candidate, err := supply.TestPrepareReferenceTransmission(source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: connection.ID, ExpectedConnectionVersion: connection.Version, Reason: "TEST denied persistence"}, source, connection, at)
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
		source, scope, _ := supply.TestReferenceSiblingOrderAt(t, source, time.Now().UTC().Add(-time.Minute))
		saveSibling(t, source, false)
		connection := newConnection(t)
		rolledBack := uuid.Must(uuid.NewV7())
		sentinel := errors.New("TEST rollback after preparation")
		err := db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				require.NoError(t, tx.Raw("SELECT clock_timestamp()").Scan(&at).Error)
				candidate, err := supply.TestPrepareReferenceTransmission(source.OwnerTenantID, scope, rolledBack, actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: connection.ID, ExpectedConnectionVersion: connection.Version, Reason: "TEST rollback"}, source, connection, at)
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
	t.Run("recover original evidence after seller acceptance", func(t *testing.T) {
		readFrame := make(map[string]string, len(frame))
		for k, v := range frame {
			readFrame[k] = v
		}
		readFrame["app.supply_order_mode"] = "seller_read"
		readFrame["app.supplier_exchange_mode"] = "transmission_read"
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

	t.Run("changing connections cannot duplicate the same buyer approval", func(t *testing.T) {
		connection := newConnection(t)
		err := db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				_, _, err := supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version + 1, ConnectionID: connection.ID, ExpectedConnectionVersion: connection.Version, Reason: "TEST replacement connection is not a new approval"}, at)
				return err
			})
		})
		require.ErrorIs(t, err, supplierorder.ErrConflict)
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var count int64
				require.NoError(t, tx.Table("supply_supplier_reference_transmissions").Where("tenant_id=? AND order_id=? AND source_buyer_epoch=?", source.OwnerTenantID, source.ID, retained.SourceBuyerEpoch).Count(&count).Error)
				require.Equal(t, int64(1), count)
				original, err := supply.TestLoadReferenceTransmission(tx, source.OwnerTenantID, scope, retained.ID)
				require.Equal(t, retained, original)
				return err
			})
		}))
	})

	t.Run("database rejects the same buyer approval through another connection", func(t *testing.T) {
		connection := newConnection(t)
		err := db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				current, err := supply.TestLoadPurchaseOrder(tx, source.OwnerTenantID.String(), source.ID)
				if err != nil {
					return err
				}
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				candidate, err := supply.TestPrepareReferenceTransmission(source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: current.Order.Version, ConnectionID: connection.ID, ExpectedConnectionVersion: connection.Version, Reason: "TEST bypass owner duplicate check"}, current.Order, connection, at)
				if err != nil {
					return err
				}
				return supply.TestInsertReferenceTransmission(tx, candidate)
			})
		})
		require.ErrorIs(t, err, supply.TestReferenceConnectionConflict)
	})

	for _, test := range []struct {
		name                              string
		sameCommand, differentConnections bool
	}{
		{name: "concurrent original command", sameCommand: true},
		{name: "concurrent duplicate business order"},
		{name: "concurrent commands across connections", differentConnections: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source, scope, _ := supply.TestReferenceSiblingOrderAt(t, source, time.Now().UTC().Add(-time.Minute))
			saveSibling(t, source, true)
			connection := newConnection(t).ID
			connections := [2]uuid.UUID{connection, connection}
			if test.differentConnections {
				connections[1] = newConnection(t).ID
			}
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
				if !test.sameCommand && i == 1 {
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
							result.receipt, result.replayed, err = supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, candidate, actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version + 1, ConnectionID: connections[i], ExpectedConnectionVersion: 1, Reason: "TEST concurrent command"}, at)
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
			if test.sameCommand {
				require.Equal(t, 1, replayed)
				require.Zero(t, conflicts)
			} else {
				require.Zero(t, replayed)
				require.Equal(t, 1, conflicts)
			}
		})
	}

	t.Run("retain acknowledgement separately from source acceptance", func(t *testing.T) {
		ack := supplycontract.ReferenceSupplierAcknowledgement{Synthetic: true, Profile: retained.Document.Profile, ConnectionID: retained.Document.ConnectionID, OrderID: retained.Document.OrderID, Revision: retained.Document.Revision}
		for _, line := range retained.Document.Lines {
			ack.Lines = append(ack.Lines, supplycontract.ReferenceSupplierAcknowledgementLine{LineID: line.ID, AcceptedUnits: line.Units, BackorderedUnits: "0", RejectedUnits: "0"})
		}
		var evidence supplycontract.SupplierReferenceAcknowledgementEvidence
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				require.NoError(t, tx.Raw("SELECT clock_timestamp()").Scan(&at).Error)
				var replayed bool
				var err error
				evidence, replayed, err = supply.TestRecordReferenceAcknowledgement(tx, source.OwnerTenantID, scope, retained.ID, uuid.Must(uuid.NewV7()), actor, ack, at)
				require.False(t, replayed)
				return err
			})
		}))
		require.Equal(t, ack, evidence.Acknowledgement)
		require.Equal(t, retained.IntentSha256, evidence.TransmissionIntentSha256)
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				recovered, replayed, err := supply.TestRecordReferenceAcknowledgement(tx, source.OwnerTenantID, scope, retained.ID, uuid.Must(uuid.NewV7()), actor, ack, time.Now().UTC())
				require.NoError(t, err)
				require.True(t, replayed)
				require.Equal(t, evidence, recovered)
				current, err := supply.TestLoadPurchaseOrder(tx, source.OwnerTenantID.String(), source.ID)
				require.NoError(t, err)
				require.Equal(t, "accepted", current.Order.Status)
				require.Equal(t, source.Version+1, current.Order.Version)
				return nil
			})
		}))
		t.Run("conflicting conserved receipt does not replace history", func(t *testing.T) {
			changed := ack
			changed.Lines = append([]supplycontract.ReferenceSupplierAcknowledgementLine(nil), ack.Lines...)
			changed.Lines[0].AcceptedUnits = "0"
			changed.Lines[0].BackorderedUnits = retained.Document.Lines[0].Units
			require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, frame, func() error {
					_, _, err := supply.TestRecordReferenceAcknowledgement(tx, source.OwnerTenantID, scope, retained.ID, uuid.Must(uuid.NewV7()), actor, changed, time.Now().UTC())
					require.Error(t, err)
					original, replayed, err := supply.TestRecordReferenceAcknowledgement(tx, source.OwnerTenantID, scope, retained.ID, uuid.Must(uuid.NewV7()), actor, ack, time.Now().UTC())
					require.NoError(t, err)
					require.True(t, replayed)
					require.Equal(t, evidence, original)
					return nil
				})
			}))
		})
		for _, test := range []struct{ name, setting, value string }{
			{"wrong source", "app.supply_order_location", uuid.NewString()},
			{"wrong mode", "app.supply_order_mode", "exchange"},
		} {
			t.Run(test.name, func(t *testing.T) {
				denied := make(map[string]string, len(frame))
				for k, v := range frame {
					denied[k] = v
				}
				denied[test.setting] = test.value
				require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
					return supply.TestPurchaseOrderFrame(tx, denied, func() error {
						var count int64
						if err := tx.Table("supply_supplier_reference_acknowledgements").Where("transmission_id=?", retained.ID).Count(&count).Error; err != nil {
							return err
						}
						require.Zero(t, count)
						return nil
					})
				}))
			})
		}
		t.Run("foreign tenant cannot read acknowledgement", func(t *testing.T) {
			require.NoError(t, db.WithTenant(ctx, uuid.NewString(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, frame, func() error {
					var count int64
					if err := tx.Table("supply_supplier_reference_acknowledgements").Where("id=?", evidence.ID).Count(&count).Error; err != nil {
						return err
					}
					require.Zero(t, count)
					return nil
				})
			}))
		})
		for _, statement := range []string{
			"UPDATE supply_supplier_reference_acknowledgements SET evidence_sha256=evidence_sha256 WHERE id=?",
			"DELETE FROM supply_supplier_reference_acknowledgements WHERE id=?",
		} {
			t.Run("immutable "+statement[:6], func(t *testing.T) {
				require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
					return supply.TestPurchaseOrderFrame(tx, frame, func() error { return tx.Exec(statement, evidence.ID).Error })
				}))
			})
		}

		t.Run("database rejects observer Staff mismatch", func(t *testing.T) {
			denied := make(map[string]string, len(frame))
			for k, v := range frame {
				denied[k] = v
			}
			denied["app.supply_order_actor_staff"] = uuid.NewString()
			err := db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, denied, func() error {
					candidate := evidence
					candidate.ID = uuid.Must(uuid.NewV7())
					if err := tx.Raw("SELECT clock_timestamp()").Scan(&candidate.RecordedAt).Error; err != nil {
						return err
					}
					body, err := json.Marshal(candidate)
					if err != nil {
						return err
					}
					return tx.Exec(`INSERT INTO supply_supplier_reference_acknowledgements(tenant_id,id,transmission_id,transmission_intent_sha256,evidence_sha256,actor_subject,actor_staff_id,body,recorded_at)VALUES(?,?,?,?,?,?,?,?::jsonb,?)`, candidate.OwnerTenantID, candidate.ID, candidate.TransmissionID, candidate.TransmissionIntentSha256, candidate.EvidenceSha256, candidate.ActorSubject, candidate.ActorStaffID, string(body), candidate.RecordedAt).Error
				})
			})
			var pg *pgconn.PgError
			require.ErrorAs(t, err, &pg)
			require.Equal(t, "42501", pg.Code)
		})
		for _, test := range []struct{ path, value string }{
			{"{acknowledgement,synthetic}", "false"},
			{"{acknowledgement,revision}", "99"},
			{"{acknowledgement,revision}", strconv.FormatInt(retained.Document.Revision, 10) + ".0"},
			{"{acknowledgement,lines,0,accepted_units}", `"11"`},
			{"{acknowledgement,lines,0,line_id}", `"` + uuid.NewString() + `"`},
			{"{acknowledgement,lines,0,backordered_units}", "null"},
			{"{acknowledgement,lines}", "[]"},
		} {
			t.Run("database rejects "+test.path, func(t *testing.T) {
				err := db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
					return supply.TestPurchaseOrderFrame(tx, frame, func() error {
						return tx.Exec(`INSERT INTO supply_supplier_reference_acknowledgements(tenant_id,id,transmission_id,transmission_intent_sha256,evidence_sha256,actor_subject,actor_staff_id,body,recorded_at)
            SELECT tenant_id,?,transmission_id,transmission_intent_sha256,evidence_sha256,actor_subject,actor_staff_id,
            jsonb_set(body,?::text[],?::jsonb),clock_timestamp() FROM supply_supplier_reference_acknowledgements WHERE tenant_id=? AND id=?`, uuid.Must(uuid.NewV7()), test.path, test.value, source.OwnerTenantID, evidence.ID).Error
					})
				})
				var pg *pgconn.PgError
				require.ErrorAs(t, err, &pg)
				require.Equal(t, "23514", pg.Code)
				require.Equal(t, "invalid supplier reference acknowledgement evidence", pg.Message)
			})
		}
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var count int64
				if err := tx.Table("audit_events").Where("resource_id=? AND action=?", evidence.ID, "supplier_reference_acknowledgement_recorded").Count(&count).Error; err != nil {
					return err
				}
				require.Equal(t, int64(1), count)
				if err := tx.Table("supply_supplier_reference_acknowledgements").Where("transmission_id=?", retained.ID).Count(&count).Error; err != nil {
					return err
				}
				require.Equal(t, int64(1), count)
				return nil
			})
		}))

	})

	t.Run("actual supplier response loss recovers persisted original evidence", func(t *testing.T) {
		source, scope, _ := supply.TestReferenceSiblingOrderAt(t, source, time.Now().UTC().Add(-time.Minute))
		saveSibling(t, source, true)
		var transmission supplycontract.SupplierReferenceTransmission
		connectionID := uuid.Must(uuid.NewV7())
		peer := supply.TestStartReferenceSupplier(t, supplycontract.ReferenceSupplierDocument{ConnectionID: connectionID}, true)
		connection := configureConnection(t, connectionID, supply.TestReferenceSupplierEndpoint(peer))
		input := supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version + 1, ConnectionID: connection.ID, ExpectedConnectionVersion: connection.Version, Reason: "TEST actual supplier bridge"}
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				var err error
				transmission, _, err = supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, input, at)
				return err
			})
		}))
		// Transport is outside every database transaction and authorization row lock.
		_, err := supply.TestTransmitReferenceSupplier(peer, t.Context(), transmission.Document, "csv")
		require.Error(t, err)
		command := transmission.ID
		transmission = supplycontract.SupplierReferenceTransmission{}
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var err error
				transmission, err = supply.TestLoadReferenceTransmission(tx, source.OwnerTenantID, scope, command)
				return err
			})
		}))
		receipt, err := supply.TestRecoverReferenceSupplier(peer, t.Context(), transmission.Document)
		require.NoError(t, err)
		require.True(t, receipt.Synthetic)
		var evidence supplycontract.SupplierReferenceAcknowledgementEvidence
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				var err error
				evidence, _, err = supply.TestRecordReferenceAcknowledgement(tx, source.OwnerTenantID, scope, command, uuid.Must(uuid.NewV7()), actor, receipt, at)
				return err
			})
		}))
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				recovered, replayed, err := supply.TestRecordReferenceAcknowledgement(tx, source.OwnerTenantID, scope, command, uuid.Must(uuid.NewV7()), actor, receipt, time.Now().UTC())
				require.NoError(t, err)
				require.True(t, replayed)
				require.Equal(t, evidence, recovered)
				current, err := supply.TestLoadPurchaseOrder(tx, source.OwnerTenantID.String(), source.ID)
				require.NoError(t, err)
				require.Equal(t, "accepted", current.Order.Status)
				require.Equal(t, source.Version+1, current.Order.Version)
				return nil
			})
		}))
	})

	t.Run("acknowledgement and audit roll back together", func(t *testing.T) {
		source, scope, _ := supply.TestReferenceSiblingOrderAt(t, source, time.Now().UTC().Add(-time.Minute))
		saveSibling(t, source, true)
		connection := newConnection(t)
		command, evidenceID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
		sentinel := errors.New("TEST acknowledgement transaction rollback")
		err := db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				require.NoError(t, tx.Raw("SELECT clock_timestamp()").Scan(&at).Error)
				parent, _, err := supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, command, actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version + 1, ConnectionID: connection.ID, ExpectedConnectionVersion: connection.Version, Reason: "TEST acknowledgement rollback"}, at)
				require.NoError(t, err)
				ack := supplycontract.ReferenceSupplierAcknowledgement{Synthetic: true, Profile: parent.Document.Profile, ConnectionID: parent.Document.ConnectionID, OrderID: parent.Document.OrderID, Revision: parent.Document.Revision}
				for _, line := range parent.Document.Lines {
					ack.Lines = append(ack.Lines, supplycontract.ReferenceSupplierAcknowledgementLine{LineID: line.ID, AcceptedUnits: line.Units, BackorderedUnits: "0", RejectedUnits: "0"})
				}
				require.NoError(t, tx.Raw("SELECT clock_timestamp()").Scan(&at).Error)
				_, replayed, err := supply.TestRecordReferenceAcknowledgement(tx, source.OwnerTenantID, scope, parent.ID, evidenceID, actor, ack, at)
				require.NoError(t, err)
				require.False(t, replayed)
				var count int64
				require.NoError(t, tx.Table("audit_events").Where("resource_id=? AND action=?", evidenceID, "supplier_reference_acknowledgement_recorded").Count(&count).Error)
				require.Equal(t, int64(1), count)
				return sentinel
			})
		})
		require.ErrorIs(t, err, sentinel)
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				for _, test := range []struct {
					table, key string
					id         uuid.UUID
				}{
					{"supply_supplier_reference_transmissions", "id", command},
					{"supply_supplier_reference_acknowledgements", "id", evidenceID},
					{"audit_events", "resource_id", evidenceID},
				} {
					var count int64
					require.NoError(t, tx.Table(test.table).Where(test.key+"=?", test.id).Count(&count).Error)
					require.Zero(t, count)
				}
				return nil
			})
		}))
	})

	t.Run("concurrent identical acknowledgements retain one evidence record", func(t *testing.T) {
		source, scope, _ := supply.TestReferenceSiblingOrderAt(t, source, time.Now().UTC().Add(-time.Minute))
		saveSibling(t, source, true)
		connection := newConnection(t)
		var parent supplycontract.SupplierReferenceTransmission
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				var err error
				parent, _, err = supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version + 1, ConnectionID: connection.ID, ExpectedConnectionVersion: connection.Version, Reason: "TEST concurrent acknowledgement"}, at)
				return err
			})
		}))
		ack := supplycontract.ReferenceSupplierAcknowledgement{Synthetic: true, Profile: parent.Document.Profile, ConnectionID: parent.Document.ConnectionID, OrderID: parent.Document.OrderID, Revision: parent.Document.Revision}
		for _, line := range parent.Document.Lines {
			ack.Lines = append(ack.Lines, supplycontract.ReferenceSupplierAcknowledgementLine{LineID: line.ID, AcceptedUnits: line.Units, BackorderedUnits: "0", RejectedUnits: "0"})
		}
		type outcome struct {
			receipt  supplycontract.SupplierReferenceAcknowledgementEvidence
			replayed bool
			err      error
		}
		results := make(chan outcome, 2)
		start := make(chan struct{})
		for i := 0; i < 2; i++ {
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
						result.receipt, result.replayed, err = supply.TestRecordReferenceAcknowledgement(tx, source.OwnerTenantID, scope, parent.ID, uuid.Must(uuid.NewV7()), actor, ack, at)
						return err
					})
				})
				results <- result
			}()
		}
		close(start)
		one, two := <-results, <-results
		require.NoError(t, one.err)
		require.NoError(t, two.err)
		require.NotEqual(t, one.replayed, two.replayed)
		require.Equal(t, one.receipt, two.receipt)
	})

	t.Run("new preparation refuses disabled connection but recovers original command", func(t *testing.T) {
		configurationFrame := make(map[string]string, len(frame))
		for k, v := range frame {
			configurationFrame[k] = v
		}
		configurationFrame["app.supplier_exchange_mode"] = "connection_write"
		disabled := supply.TestReferenceConnectionInput{Name: initialConnection.Name, Endpoint: initialConnection.Endpoint, CredentialReference: initialConnection.CredentialReference, Status: "disabled", Reason: "TEST suspend original connection", ValidFrom: initialConnection.ValidFrom, ExpiresAt: initialConnection.ExpiresAt}
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, configurationFrame, func() error {
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				_, _, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, initialConnection.ID, 1, actor, disabled, at)
				return err
			})
		}))
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				original, replayed, err := supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, retained.ID, actor, retained.Input, time.Now().UTC())
				require.NoError(t, err)
				require.True(t, replayed)
				require.Equal(t, retained, original)
				return nil
			})
		}))
		candidateInput := retained.Input
		candidateInput.ExpectedOrderVersion = source.Version + 1
		candidateInput.ExpectedConnectionVersion = 2
		// The original business identity remains deduplicated before live state checks.
		require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				_, _, err := supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, candidateInput, time.Now().UTC())
				return err
			})
		}))
	})
	t.Run("database refuses stale selected connection after configuration changes", func(t *testing.T) {
		source, scope, _ := supply.TestReferenceSiblingOrderAt(t, source, time.Now().UTC().Add(-time.Minute))
		saveSibling(t, source, true)
		connection := newConnection(t)
		var candidate supplycontract.SupplierReferenceTransmission
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				current, err := supply.TestLoadPurchaseOrder(tx, source.OwnerTenantID.String(), source.ID)
				if err != nil {
					return err
				}
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				candidate, err = supply.TestPrepareReferenceTransmission(source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: current.Order.Version, ConnectionID: connection.ID, ExpectedConnectionVersion: connection.Version, Reason: "TEST binding race"}, current.Order, connection, at)
				return err
			})
		}))
		configurationFrame := make(map[string]string, len(frame))
		for k, v := range frame {
			configurationFrame[k] = v
		}
		configurationFrame["app.supplier_exchange_mode"] = "connection_write"
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, configurationFrame, func() error {
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				_, _, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, connection.ID, 1, actor, supply.TestReferenceConnectionInput{Name: connection.Name, Endpoint: connection.Endpoint, CredentialReference: connection.CredentialReference, Status: "disabled", Reason: "TEST disable before persistence", ValidFrom: connection.ValidFrom, ExpiresAt: connection.ExpiresAt}, at)
				return err
			})
		}))
		require.ErrorIs(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&candidate.RecordedAt).Error; err != nil {
					return err
				}
				return supply.TestInsertReferenceTransmission(tx, candidate)
			})
		}), supply.TestReferenceConnectionConflict)
		for _, expected := range []int64{1, 2} {
			require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, frame, func() error {
					var at time.Time
					if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
						return err
					}
					_, _, err := supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), actor, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version + 1, ConnectionID: connection.ID, ExpectedConnectionVersion: expected, Reason: "TEST disabled connection refused"}, at)
					return err
				})
			}))
		}
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var count int64
				require.NoError(t, tx.Table("supply_supplier_reference_transmissions").Where("tenant_id=? AND connection_id=?", source.OwnerTenantID, connection.ID).Count(&count).Error)
				require.Zero(t, count)
				return nil
			})
		}))
	})

}
