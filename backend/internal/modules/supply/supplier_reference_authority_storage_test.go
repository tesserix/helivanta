package supply_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/supply"                         //nolint:depguard // Own module's owner admission boundary.
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own generated wire models.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/suppliertrade"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

type referenceRowAuthority func(context.Context, authz.OperatingScopeRequest, func(context.Context, authz.OperatingScopeGrant) error) error

func (f referenceRowAuthority) WithOperatingScope(ctx context.Context, r authz.OperatingScopeRequest, a func(context.Context, authz.OperatingScopeGrant) error) error {
	return f(ctx, r, a)
}

// Controlled authority adapter; this proves owner transaction/RLS consumption, not native Staff admission.
func TestSupplierReferenceAdmissionStorageUsesOnlyTheAdmittedPurpose(t *testing.T) {
	_, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{Modules: []platform.Module{supply.New()}})
	source, scope, _ := supply.TestReferenceSourceOrderAt(t, time.Now().UTC().Add(-time.Minute))
	actor := supplierorder.Actor{Subject: "TEST-reference-admitted-staff", StaffID: uuid.New()}
	p := authn.Principal{TenantID: source.OwnerTenantID.String(), Subject: actor.Subject, IdleDeadline: time.Now().Add(time.Minute)}
	sourceFrame := map[string]string{"app.supply_order_mode": "seller_write", "app.supply_order_product": source.Terms.Seller.Product, "app.supply_order_organization": source.Terms.Seller.OrganizationID.String(), "app.supply_order_location": source.Terms.Seller.LocationID.String(), "app.supply_order_actor_staff": actor.StaffID.String()}
	ctx := tenantdb.WithActor(t.Context(), actor.Subject)
	require.NoError(t, db.WithTenant(ctx, p.TenantID, func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, sourceFrame, func() error {
			relationship, err := suppliertrade.PrepareRelationship(source.Input.RelationshipID, source.Terms, actor.Subject, source.CreatedAt.Add(-time.Second))
			if err != nil {
				return err
			}
			input := suppliertrade.SupplierRelationshipInput{Terms: relationship.Terms, Reason: "TEST owner admission storage fixture"}
			if err := supply.TestSaveTradeRelationship(tx, relationship, &input, actor.Subject, nil); err != nil {
				return err
			}
			return supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: source}, actor.Subject, &actor.StaffID, nil)
		})
	}))
	grant := authz.OperatingScopeGrant{Scope: authz.OperatingLocationScope{TenantID: p.TenantID, EmployerKind: "supplier", EmployerID: source.Terms.Seller.OrganizationID, LocationID: source.Terms.Seller.LocationID}, DutyID: uuid.Must(uuid.NewV7()), SnapshotVersion: 2, AuthorityEpoch: 1, Identity: authz.IndependentStaffReference{StaffID: actor.StaffID, LinkID: uuid.Must(uuid.NewV7()), StaffVersion: 1, LinkVersion: 2}}
	inheritedHospital := uuid.NewString()
	var guardedPID int
	authority := referenceRowAuthority(func(parent context.Context, request authz.OperatingScopeRequest, action func(context.Context, authz.OperatingScopeGrant) error) error {
		admitted := grant
		admitted.Permission = request.Permission
		return db.WithGuardedTenantCommand(parent, p.TenantID, time.Now().Add(5*time.Second), func(tx *gorm.DB) error {
			if err := tx.Raw(`SELECT pg_backend_pid()`).Scan(&guardedPID).Error; err != nil {
				return err
			}
			return tx.Exec(`SELECT set_config('app.supply_order_mode','seller_write',true),set_config('app.supply_order_hospital',?,true),set_config('app.supplier_exchange_mode','transmission_write',true),set_config('app.supply_partner_shipments','inherited',true)`, inheritedHospital).Error
		}, func(current context.Context) error {
			err := action(current, admitted)
			require.NoError(t, db.WithTenantCommand(current, p.TenantID, func(tx *gorm.DB) error {
				var after struct{ Mode, Hospital, Purpose, Partner string }
				if e := tx.Raw(`SELECT current_setting('app.supply_order_mode') mode,current_setting('app.supply_order_hospital') hospital,current_setting('app.supplier_exchange_mode') purpose,current_setting('app.supply_partner_shipments') partner`).Scan(&after).Error; e != nil {
					return e
				}
				require.Equal(t, "seller_write", after.Mode)
				require.Equal(t, inheritedHospital, after.Hospital)
				require.Equal(t, "transmission_write", after.Purpose)
				require.Equal(t, "inherited", after.Partner)
				return nil
			}))
			return err
		})
	})
	configureFixture := func(id uuid.UUID) supply.TestReferenceConnection {
		t.Helper()
		var connection supply.TestReferenceConnection
		require.NoError(t, supply.TestReferenceSupplierAdmission(t.Context(), db, authority, p, scope, supply.PermSupplierConnectionConfigure, func(_ context.Context, tx *gorm.DB, admitted supplierorder.Actor) error {
			var at time.Time
			if err := tx.Raw(`SELECT clock_timestamp()`).Scan(&at).Error; err != nil {
				return err
			}
			var err error
			connection, _, err = supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 0, admitted, supply.TestReferenceConnectionInput{Name: "TEST admitted supplier", Endpoint: "http://127.0.0.1:12345", CredentialReference: "synthetic-test/" + p.TenantID + "/" + id.String(), Status: "active", Reason: "TEST separately admitted configuration", ValidFrom: at.Add(-time.Minute), ExpiresAt: at.Add(time.Hour)}, at)
			return err
		}))
		return connection
	}
	connectionID := uuid.Must(uuid.NewV7())
	connection := configureFixture(connectionID)
	prepareConnection := configureFixture(uuid.Must(uuid.NewV7()))
	prepareSource, prepareScope, _ := supply.TestReferenceSiblingOrderAt(t, source, time.Now().UTC().Add(-time.Minute))
	require.NoError(t, db.WithTenant(ctx, p.TenantID, func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, sourceFrame, func() error {
			return supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: prepareSource}, actor.Subject, &actor.StaffID, nil)
		})
	}))
	var transmission supplycontract.SupplierReferenceTransmission
	require.NoError(t, supply.TestReferenceSupplierAdmission(t.Context(), db, authority, p, scope, supply.PermSupplierTransmissionPrepare, func(_ context.Context, tx *gorm.DB, admitted supplierorder.Actor) error {
		var at time.Time
		if err := tx.Raw(`SELECT clock_timestamp()`).Scan(&at).Error; err != nil {
			return err
		}
		var err error
		transmission, _, err = supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, scope, uuid.Must(uuid.NewV7()), admitted, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: source.Version, ConnectionID: connectionID, ExpectedConnectionVersion: connection.Version, Reason: "TEST retained read fixture"}, at)
		return err
	}))
	for _, tc := range []struct {
		permission    authz.Permission
		mode, purpose string
		visible       int64
	}{
		{supply.PermSupplierConnectionConfigure, "reference_connection", "connection_write", 0},
		{supply.PermSupplierConnectionSelect, "reference_connection", "connection_read", 0},
		{supply.PermSupplierConnectionRead, "reference_connection", "connection_read", 0},
		{supply.PermSupplierTransmissionPrepare, "seller_read", "transmission_write", 1},
		{supply.PermSupplierTransmissionRead, "seller_read", "transmission_read", 1},
	} {
		t.Run(string(tc.permission), func(t *testing.T) {
			require.NoError(t, supply.TestReferenceSupplierAdmission(t.Context(), db, authority, p, scope, tc.permission, func(current context.Context, tx *gorm.DB, admitted supplierorder.Actor) error {
				require.True(t, db.GuardedCommandActive(current))
				require.Equal(t, actor, admitted)
				var frame struct {
					Mode, Purpose, Hospital, Department, Partner string
					PID                                          int `gorm:"column:pid"`
				}
				if err := tx.Raw(`SELECT current_setting('app.supply_order_mode') mode,current_setting('app.supplier_exchange_mode') purpose,current_setting('app.supply_order_hospital') hospital,current_setting('app.supply_order_department') department,current_setting('app.supply_partner_shipments') partner,pg_backend_pid() pid`).Scan(&frame).Error; err != nil {
					return err
				}
				require.Equal(t, guardedPID, frame.PID)
				require.Equal(t, tc.mode, frame.Mode)
				require.Equal(t, tc.purpose, frame.Purpose)
				require.Empty(t, frame.Hospital)
				require.Empty(t, frame.Department)
				require.Empty(t, frame.Partner)
				var count int64
				if err := tx.Table("supply_purchase_orders").Where("tenant_id=? AND id=?", p.TenantID, source.ID).Count(&count).Error; err != nil {
					return err
				}
				require.Equal(t, tc.visible, count)
				accepted, _, err := supplierorder.Decide(source, supplierorder.SupplierOrderDecisionInput{ExpectedVersion: source.Version, Decision: "approve", Reason: "TEST forbidden acceptance from reference operation"}, admitted, time.Now().UTC())
				require.NoError(t, err)
				require.Equal(t, "accepted", accepted.Status)
				require.NoError(t, tx.Exec("SAVEPOINT reference_forbidden_acceptance").Error)
				refusal := supply.TestSavePurchaseOrder(tx, supply.TestLocalPurchaseOrder{Order: accepted}, actor.Subject, &actor.StaffID, nil)
				require.Error(t, refusal, "reference operations must not accept source orders")
				require.NoError(t, tx.Exec("ROLLBACK TO SAVEPOINT reference_forbidden_acceptance").Error)
				var at time.Time
				if err := tx.Raw(`SELECT clock_timestamp()`).Scan(&at).Error; err != nil {
					return err
				}
				switch tc.permission {
				case supply.PermSupplierConnectionConfigure:
					id := uuid.Must(uuid.NewV7())
					_, _, err = supply.TestWriteReferenceConnection(tx, source.OwnerTenantID, scope, id, 0, admitted, supply.TestReferenceConnectionInput{Name: "TEST admitted supplier", Endpoint: "http://127.0.0.1:12345", CredentialReference: "synthetic-test/" + p.TenantID + "/" + id.String(), Status: "active", Reason: "TEST separately admitted configuration", ValidFrom: at.Add(-time.Minute), ExpiresAt: at.Add(time.Hour)}, at)
					require.NoError(t, err)
				case supply.PermSupplierTransmissionPrepare:
					candidate, _, err := supply.TestPrepareOrRecoverReferenceTransmission(tx, source.OwnerTenantID, prepareScope, uuid.Must(uuid.NewV7()), admitted, supplycontract.SupplierReferenceTransmissionInput{ExpectedOrderVersion: prepareSource.Version, ConnectionID: prepareConnection.ID, ExpectedConnectionVersion: prepareConnection.Version, Reason: "TEST separately admitted transmission"}, at)
					require.NoError(t, err)
					ack := supplycontract.ReferenceSupplierAcknowledgement{Synthetic: true, Profile: candidate.Document.Profile, ConnectionID: candidate.Document.ConnectionID, OrderID: candidate.Document.OrderID, Revision: candidate.Document.Revision}
					for _, line := range candidate.Document.Lines {
						ack.Lines = append(ack.Lines, supplycontract.ReferenceSupplierAcknowledgementLine{LineID: line.ID, AcceptedUnits: line.Units, BackorderedUnits: "0", RejectedUnits: "0"})
					}
					evidence, replayed, err := supply.TestRecordReferenceAcknowledgement(tx, source.OwnerTenantID, prepareScope, candidate.ID, uuid.Must(uuid.NewV7()), admitted, ack, at)
					require.NoError(t, err)
					require.False(t, replayed)
					require.Equal(t, ack, evidence.Acknowledgement)
				case supply.PermSupplierTransmissionRead:
					restored, err := supply.TestLoadReferenceTransmission(tx, source.OwnerTenantID, scope, transmission.ID)
					require.NoError(t, err)
					require.Equal(t, transmission, restored)
				default:
					restored, err := supply.TestLoadReferenceConnection(tx, source.OwnerTenantID, scope, connectionID)
					require.NoError(t, err)
					require.Equal(t, connection, restored)
				}
				return nil
			}))
		})
	}
	t.Run("cancelled authority callback", func(t *testing.T) {
		expired := referenceRowAuthority(func(parent context.Context, request authz.OperatingScopeRequest, action func(context.Context, authz.OperatingScopeGrant) error) error {
			return authority.WithOperatingScope(parent, request, func(current context.Context, g authz.OperatingScopeGrant) error {
				cancelled, cancel := context.WithCancel(current)
				cancel()
				return action(cancelled, g)
			})
		})
		called := false
		err := supply.TestReferenceSupplierAdmission(t.Context(), db, expired, p, scope, supply.PermSupplierTransmissionRead, func(context.Context, *gorm.DB, supplierorder.Actor) error { called = true; return nil })
		require.ErrorIs(t, err, supply.TestReferenceExchangeUnavailable)
		require.False(t, called)
	})
	t.Run("authority transaction belongs to another database", func(t *testing.T) {
		called := false
		err := supply.TestReferenceSupplierAdmission(t.Context(), &tenantdb.DB{}, authority, p, scope, supply.PermSupplierTransmissionRead, func(context.Context, *gorm.DB, supplierorder.Actor) error { called = true; return nil })
		require.ErrorIs(t, err, supply.TestReferenceExchangeUnavailable)
		require.False(t, called)
	})
	originalGrant := grant
	for _, tc := range []struct {
		name   string
		change func(*authz.OperatingScopeGrant)
	}{
		{"foreign tenant", func(g *authz.OperatingScopeGrant) { g.Scope.TenantID = uuid.NewString() }},
		{"wrong employer kind", func(g *authz.OperatingScopeGrant) { g.Scope.EmployerKind = "pharmacy" }},
		{"foreign employer", func(g *authz.OperatingScopeGrant) { g.Scope.EmployerID = uuid.Must(uuid.NewV7()) }},
		{"foreign location", func(g *authz.OperatingScopeGrant) { g.Scope.LocationID = uuid.Must(uuid.NewV7()) }},
		{"missing duty", func(g *authz.OperatingScopeGrant) { g.DutyID = uuid.Nil }},
		{"missing snapshot", func(g *authz.OperatingScopeGrant) { g.SnapshotVersion = 0 }},
		{"missing authority epoch", func(g *authz.OperatingScopeGrant) { g.AuthorityEpoch = 0 }},
		{"missing Staff", func(g *authz.OperatingScopeGrant) { g.Identity.StaffID = uuid.Nil }},
		{"missing Staff link", func(g *authz.OperatingScopeGrant) { g.Identity.LinkID = uuid.Nil }},
		{"missing Staff revision", func(g *authz.OperatingScopeGrant) { g.Identity.StaffVersion = 0 }},
		{"unreviewed link revision", func(g *authz.OperatingScopeGrant) { g.Identity.LinkVersion = 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			grant = originalGrant
			tc.change(&grant)
			called := false
			err := supply.TestReferenceSupplierAdmission(t.Context(), db, authority, p, scope, supply.PermSupplierTransmissionRead, func(context.Context, *gorm.DB, supplierorder.Actor) error { called = true; return nil })
			require.ErrorIs(t, err, supply.TestReferenceExchangeUnavailable)
			require.False(t, called)
		})
	}
	grant = originalGrant
	require.NoError(t, db.WithTenant(ctx, p.TenantID, func(tx *gorm.DB) error {
		return supply.TestPurchaseOrderFrame(tx, sourceFrame, func() error {
			current, err := supply.TestLoadPurchaseOrder(tx, p.TenantID, source.ID)
			require.NoError(t, err)
			require.Equal(t, source, current.Order)
			return nil
		})
	}))
}
