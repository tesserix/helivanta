package supply_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply" //nolint:depguard // Own module external persistence test.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestSupplierReferenceConnectionRetainsSourceScopedConfiguration(t *testing.T) {
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{supply.New()}})
	source, scope, _ := supply.TestReferenceSourceOrderAt(t, time.Now().UTC().Add(-time.Minute))
	actor := supplierorder.Actor{Subject: "TEST-reference-connection-operator", StaffID: uuid.New()}
	ctx := tenantdb.WithActor(t.Context(), actor.Subject)
	id := uuid.Must(uuid.NewV7())
	input := supply.TestReferenceConnectionInput{Name: "TEST reference supplier", Endpoint: "http://127.0.0.1:12345", CredentialReference: "synthetic-test/" + source.OwnerTenantID.String() + "/" + id.String(), Status: "active", Reason: "TEST configured reference counterparty", ValidFrom: time.Now().UTC().Add(-time.Minute), ExpiresAt: time.Now().UTC().Add(time.Hour)}
	frame := map[string]string{"app.supply_order_mode": "seller_write", "app.supply_order_product": source.Terms.Seller.Product, "app.supply_order_organization": source.Terms.Seller.OrganizationID.String(), "app.supply_order_location": source.Terms.Seller.LocationID.String(), "app.supply_order_actor_staff": actor.StaffID.String(), "app.supplier_exchange_mode": "connection_write"}
	var original supply.TestReferenceConnection
	// Row-scope fixture only: this transaction does not assert current operating/Staff admission.
	require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			var at time.Time
			if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
				return err
			}
			retained, replayed, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 0, actor, input, at)
			require.False(t, replayed)
			if err != nil {
				return err
			}
			require.Equal(t, id, retained.ID)
			require.Equal(t, int64(1), retained.Version)
			require.Equal(t, source.OwnerTenantID, retained.TenantID)
			require.Equal(t, source.Terms.Seller.LocationID, retained.SourceLocationID)
			require.Equal(t, actor.StaffID, retained.ActorStaffID)
			require.Equal(t, input.Endpoint, retained.Endpoint)
			require.Len(t, retained.ConfigurationSha256, 64)
			original = retained
			return nil
		})
	}))
	t.Run("repeat command recovers original configuration", func(t *testing.T) {
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				retained, replayed, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 0, actor, input, time.Now().UTC())
				require.NoError(t, err)
				require.True(t, replayed)
				require.Equal(t, original, retained)
				return nil
			})
		}))
	})
	t.Run("private configuration is excluded from JSON", func(t *testing.T) {
		raw, err := json.Marshal(original)
		require.NoError(t, err)
		for _, private := range []string{input.Endpoint, input.CredentialReference, input.Reason, actor.Subject, actor.StaffID.String(), original.ConfigurationSha256} {
			require.NotContains(t, string(raw), private)
		}
	})
	for _, test := range []struct{ name, setting, value string }{
		{"ordinary order context", "app.supplier_exchange_mode", ""},
		{"wrong organization", "app.supply_order_organization", uuid.NewString()},
		{"wrong location", "app.supply_order_location", uuid.NewString()},
		{"wrong product", "app.supply_order_product", "pharmacy"},
		{"borrowed hospital", "app.supply_order_hospital", uuid.NewString()},
		{"exchange source context", "app.supply_order_mode", "exchange"},
	} {
		t.Run(test.name, func(t *testing.T) {
			denied := make(map[string]string, len(frame))
			for k, v := range frame {
				denied[k] = v
			}
			denied[test.setting] = test.value
			require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, denied, func() error {
					_, err := supply.TestLoadReferenceConnection(tx, source.OwnerTenantID, scope, id)
					require.ErrorIs(t, err, gorm.ErrRecordNotFound)
					return nil
				})
			}))
		})
	}
	t.Run("foreign tenant", func(t *testing.T) {
		require.NoError(t, db.WithTenant(ctx, uuid.NewString(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				_, err := supply.TestLoadReferenceConnection(tx, source.OwnerTenantID, scope, id)
				require.ErrorIs(t, err, gorm.ErrRecordNotFound)
				return nil
			})
		}))
	})
	for _, test := range []struct {
		name   string
		change func(*supply.TestReferenceConnectionInput)
	}{
		{"provider URL", func(i *supply.TestReferenceConnectionInput) { i.Endpoint = "https://supplier.invalid" }},
		{"metadata endpoint", func(i *supply.TestReferenceConnectionInput) { i.Endpoint = "http://169.254.169.254:80" }},
		{"hostname", func(i *supply.TestReferenceConnectionInput) { i.Endpoint = "http://localhost:12345" }},
		{"URL credential", func(i *supply.TestReferenceConnectionInput) { i.Endpoint = "http://user@127.0.0.1:12345" }},
		{"foreign credential reference", func(i *supply.TestReferenceConnectionInput) {
			i.CredentialReference = "synthetic-test/" + uuid.NewString()
		}},
		{"foreign tenant credential namespace", func(i *supply.TestReferenceConnectionInput) {
			i.CredentialReference = "synthetic-test/" + uuid.NewString() + "/" + id.String()
		}},
		{"unlabelled counterparty", func(i *supply.TestReferenceConnectionInput) { i.Name = "Reference supplier" }},
		{"control in rationale", func(i *supply.TestReferenceConnectionInput) { i.Reason = "TEST\u0085hidden" }},
		{"expired active configuration", func(i *supply.TestReferenceConnectionInput) {
			i.ValidFrom = time.Now().Add(-time.Hour)
			i.ExpiresAt = time.Now().Add(-time.Minute)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := input
			test.change(&candidate)
			require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, frame, func() error {
					var at time.Time
					if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
						return err
					}
					_, _, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 1, actor, candidate, at)
					return err
				})
			}))
		})
	}
	t.Run("transport authority cannot configure connections", func(t *testing.T) {
		denied := make(map[string]string, len(frame))
		for k, v := range frame {
			denied[k] = v
		}
		denied["app.supplier_exchange_mode"] = "transmission_write"
		require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, denied, func() error {
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				_, _, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 1, actor, input, at)
				return err
			})
		}))
	})
	t.Run("configuration observer must match current Staff frame", func(t *testing.T) {
		foreignActor := actor
		foreignActor.StaffID = uuid.New()
		require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				_, _, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 1, foreignActor, input, at)
				return err
			})
		}))
	})
	for _, statement := range []string{"UPDATE supply_supplier_reference_connections SET status='disabled'WHERE id=?", "DELETE FROM supply_supplier_reference_connections WHERE id=?"} {
		t.Run("immutable "+statement[:6], func(t *testing.T) {
			require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, frame, func() error { return tx.Exec(statement, id).Error })
			}))
		})
	}
	// Disablement is fixture setup here so a filtered subtest does not depend on a sibling's mutation.
	disabled := input
	disabled.Status = "disabled"
	disabled.Reason = "TEST disable reference connection"
	require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, frame, func() error {
			var at time.Time
			if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
				return err
			}
			retained, replayed, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 1, actor, disabled, at)
			require.NoError(t, err)
			require.False(t, replayed)
			require.Equal(t, int64(2), retained.Version)
			require.Equal(t, "disabled", retained.Status)
			return nil
		})
	}))
	t.Run("latest disablement preserves earlier configuration and audit", func(t *testing.T) {
		read := make(map[string]string, len(frame))
		for k, v := range frame {
			read[k] = v
		}
		read["app.supply_order_mode"] = "seller_read"
		read["app.supplier_exchange_mode"] = "connection_read"
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, read, func() error {
				retained, err := supply.TestLoadReferenceConnection(tx, source.OwnerTenantID, scope, id)
				require.NoError(t, err)
				require.Equal(t, int64(2), retained.Version)
				require.Equal(t, "disabled", retained.Status)
				var count int64
				require.NoError(t, tx.Table("supply_supplier_reference_connections").Where("tenant_id=? AND id=?", source.OwnerTenantID, id).Count(&count).Error)
				require.Equal(t, int64(2), count)
				require.NoError(t, tx.Table("audit_events").Where("resource_id=? AND action=?", id, "supplier_reference_connection_configured").Count(&count).Error)
				require.Equal(t, int64(2), count)
				return nil
			})
		}))
	})

	t.Run("historical command recovers without undoing disablement", func(t *testing.T) {
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				retained, replayed, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 0, actor, input, time.Now().UTC())
				require.NoError(t, err)
				require.True(t, replayed)
				require.Equal(t, original, retained)
				latest, err := supply.TestLoadReferenceConnection(tx, source.OwnerTenantID, scope, id)
				require.NoError(t, err)
				require.Equal(t, int64(2), latest.Version)
				require.Equal(t, "disabled", latest.Status)
				return nil
			})
		}))
	})
	t.Run("stale configuration cannot replace disablement", func(t *testing.T) {
		require.Error(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				_, _, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 1, actor, input, time.Now().UTC())
				return err
			})
		}))
	})
	t.Run("hospital connection binds the exact department", func(t *testing.T) {
		hospital, department := uuid.New(), uuid.Must(uuid.NewV7())
		hs := supply.TestHospitalReferenceConnectionScope(scope, hospital, department)
		hframe := make(map[string]string, len(frame))
		for k, v := range frame {
			hframe[k] = v
		}
		hframe["app.supply_order_product"] = "pharmacy"
		hframe["app.supply_order_hospital"] = hospital.String()
		hframe["app.supply_order_department"] = department.String()
		hid := uuid.Must(uuid.NewV7())
		hinput := input
		hinput.CredentialReference = "synthetic-test/" + source.OwnerTenantID.String() + "/" + hid.String()
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, hframe, func() error {
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				_, _, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, hs, hid, 0, actor, hinput, at)
				return err
			})
		}))
		for _, key := range []string{"app.supply_order_hospital", "app.supply_order_department"} {
			denied := make(map[string]string, len(hframe))
			for k, v := range hframe {
				denied[k] = v
			}
			denied[key] = uuid.NewString()
			require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, denied, func() error {
					_, err := supply.TestLoadReferenceConnection(tx, source.OwnerTenantID, hs, hid)
					require.ErrorIs(t, err, gorm.ErrRecordNotFound)
					return nil
				})
			}))
		}
	})

	t.Run("database independently restricts reference endpoints", func(t *testing.T) {
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			for _, test := range []struct {
				endpoint string
				valid    bool
			}{
				{"http://127.0.0.1:12345", true}, {"http://[::1]:12345", true},
				{"http://localhost:12345", false}, {"http://169.254.169.254:80", false},
				{"http://127.0.0.1:65536", false}, {"http://127.0.0.1:0", false},
				{"http://user@127.0.0.1:12345", false}, {"http://127.0.0.1:12345?target=other", false},
				{"http://127.0.0.1:12345/private", false}, {"http://127.999.0.1:12345", false},
			} {
				var valid bool
				require.NoError(t, tx.Raw("SELECT supply_reference_endpoint_valid(?)", test.endpoint).Scan(&valid).Error)
				require.Equal(t, test.valid, valid, test.endpoint)
			}
			return nil
		}))
	})
	for _, different := range []bool{false, true} {
		name := "simultaneous identical configuration"
		if different {
			name = "simultaneous conflicting configuration"
		}
		t.Run(name, func(t *testing.T) {
			connection := uuid.Must(uuid.NewV7())
			type outcome struct {
				record   supply.TestReferenceConnection
				replayed bool
				err      error
			}
			start := make(chan struct{})
			results := make(chan outcome, 2)
			for i := 0; i < 2; i++ {
				candidate := input
				candidate.CredentialReference = "synthetic-test/" + source.OwnerTenantID.String() + "/" + connection.String()
				if different && i == 1 {
					candidate.Name = "TEST competing reference supplier"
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
							result.record, result.replayed, err = supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, connection, 0, actor, candidate, at)
							return err
						})
					})
					results <- result
				}()
			}
			close(start)
			created, replayed, conflicted := 0, 0, 0
			var retained supply.TestReferenceConnection
			for i := 0; i < 2; i++ {
				result := <-results
				if result.err != nil {
					require.ErrorIs(t, result.err, supply.TestReferenceConnectionConflict)
					conflicted++
					continue
				}
				if result.replayed {
					replayed++
				} else {
					created++
				}
				if retained.ID == uuid.Nil {
					retained = result.record
				} else {
					require.Equal(t, retained, result.record)
				}
			}
			require.Equal(t, 1, created)
			if different {
				require.Equal(t, 1, conflicted)
				require.Zero(t, replayed)
			} else {
				require.Zero(t, conflicted)
				require.Equal(t, 1, replayed)
			}
			require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
				return supply.TestPurchaseOrderFrame(tx, frame, func() error {
					var count int64
					require.NoError(t, tx.Table("supply_supplier_reference_connections").Where("tenant_id=? AND id=?", source.OwnerTenantID, connection).Count(&count).Error)
					require.Equal(t, int64(1), count)
					require.NoError(t, tx.Table("audit_events").Where("resource_id=? AND action=?", connection, "supplier_reference_connection_configured").Count(&count).Error)
					require.Equal(t, int64(1), count)
					return nil
				})
			}))
		})
	}

	t.Run("connection revision and audit roll back together", func(t *testing.T) {
		rollbackID := uuid.Must(uuid.NewV7())
		candidate := input
		candidate.CredentialReference = "synthetic-test/" + source.OwnerTenantID.String() + "/" + rollbackID.String()
		sentinel := errors.New("TEST connection configuration rollback")
		err := db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var at time.Time
				require.NoError(t, tx.Raw("SELECT clock_timestamp()").Scan(&at).Error)
				_, _, err := supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, rollbackID, 0, actor, candidate, at)
				require.NoError(t, err)
				var count int64
				require.NoError(t, tx.Table("audit_events").Where("resource_id=? AND action=?", rollbackID, "supplier_reference_connection_configured").Count(&count).Error)
				require.Equal(t, int64(1), count)
				return sentinel
			})
		})
		require.ErrorIs(t, err, sentinel)
		require.NoError(t, db.WithTenant(ctx, source.OwnerTenantID.String(), func(tx *gorm.DB) error {
			return supply.TestPurchaseOrderFrame(tx, frame, func() error {
				var count int64
				require.NoError(t, tx.Table("supply_supplier_reference_connections").Where("tenant_id=? AND id=?", source.OwnerTenantID, rollbackID).Count(&count).Error)
				require.Zero(t, count)
				require.NoError(t, tx.Table("audit_events").Where("resource_id=? AND action=?", rollbackID, "supplier_reference_connection_configured").Count(&count).Error)
				require.Zero(t, count)
				return nil
			})
		}))
	})

}
