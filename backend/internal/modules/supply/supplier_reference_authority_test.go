package supply

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestSupplierReferenceAdmissionRejectsOrdinaryOrderPermissions(t *testing.T) {
	h := &purchaseOrderHandlers{}
	p := authn.Principal{TenantID: uuid.NewString(), Subject: "TEST-source-staff", IdleDeadline: time.Now().Add(time.Minute)}
	scope := sellerOrderScope{product: "supply", organization: uuid.Must(uuid.NewV7()), location: uuid.Must(uuid.NewV7())}
	for _, permission := range []authz.Permission{PermSupplierOrderRead, PermSupplierOrderAccept, PermStockFulfil, "", "supply.supplier_transmission.unknown"} {
		t.Run(string(permission), func(t *testing.T) {
			called := false
			err := h.referenceSupplier(t.Context(), p, scope, permission, func(context.Context, *gorm.DB, supplierorder.Actor) error { called = true; return nil })
			require.ErrorIs(t, err, errSupplierExchangeInvalid)
			require.False(t, called, "ordinary order/stock permissions must not admit reference operations")
		})
	}
}

func TestSupplierReferenceAdmissionDoesNotTreatHospitalAsAnIndependentSource(t *testing.T) {
	h := &purchaseOrderHandlers{}
	p := authn.Principal{TenantID: uuid.NewString(), Subject: "TEST-source-staff", IdleDeadline: time.Now().Add(time.Minute)}
	for _, scope := range []sellerOrderScope{
		{product: "pharmacy", organization: uuid.Must(uuid.NewV7()), location: uuid.Must(uuid.NewV7()), hospital: uuid.New(), department: uuid.Must(uuid.NewV7())},
		{product: "pharmacy", organization: uuid.Must(uuid.NewV7()), location: uuid.Must(uuid.NewV7()), department: uuid.Must(uuid.NewV7())},
	} {
		called := false
		err := h.referenceSupplier(t.Context(), p, scope, PermSupplierConnectionSelect, func(context.Context, *gorm.DB, supplierorder.Actor) error { called = true; return nil })
		require.ErrorIs(t, err, supplierorder.ErrIneligible)
		require.False(t, called)
	}
}

type referenceOperatingAuthority func(context.Context, authz.OperatingScopeRequest, func(context.Context, authz.OperatingScopeGrant) error) error

func (f referenceOperatingAuthority) WithOperatingScope(ctx context.Context, request authz.OperatingScopeRequest, action func(context.Context, authz.OperatingScopeGrant) error) error {
	return f(ctx, request, action)
}

func TestSupplierReferenceAdmissionRefusesDetachedAuthorityBeforeOpeningStorage(t *testing.T) {
	p := authn.Principal{TenantID: uuid.NewString(), Subject: "TEST-source-staff", IdleDeadline: time.Now().Add(time.Minute)}
	scope := sellerOrderScope{product: "supply", organization: uuid.Must(uuid.NewV7()), location: uuid.Must(uuid.NewV7())}
	grant := authz.OperatingScopeGrant{Scope: authz.OperatingLocationScope{TenantID: p.TenantID, EmployerKind: "supplier", EmployerID: scope.organization, LocationID: scope.location}, Permission: PermSupplierConnectionSelect, DutyID: uuid.Must(uuid.NewV7()), SnapshotVersion: 1, AuthorityEpoch: 1, Identity: authz.IndependentStaffReference{StaffID: uuid.New(), LinkID: uuid.Must(uuid.NewV7()), StaffVersion: 1, LinkVersion: 2}}
	h := &purchaseOrderHandlers{db: &tenantdb.DB{}, operating: referenceOperatingAuthority(func(ctx context.Context, _ authz.OperatingScopeRequest, action func(context.Context, authz.OperatingScopeGrant) error) error {
		return action(ctx, grant)
	})}
	called := false
	var err error
	require.NotPanics(t, func() {
		err = h.referenceSupplier(t.Context(), p, scope, PermSupplierConnectionSelect, func(context.Context, *gorm.DB, supplierorder.Actor) error { called = true; return nil })
	}, "a detached callback must be refused before opening an unguarded transaction")
	require.ErrorIs(t, err, errSupplierExchangeUnavailable)
	require.False(t, called)
}

func TestSupplierReferenceAdmissionRequiresExactCurrentDutyBeforeStorage(t *testing.T) {
	for _, kind := range []struct{ product, employer string }{{"supply", "supplier"}, {"pharmacy", "pharmacy"}} {
		for _, failure := range []error{authz.ErrScopedCommandDenied, authz.ErrScopedAuthorizationUnavailable} {
			t.Run(kind.product+failure.Error(), func(t *testing.T) {
				p := authn.Principal{TenantID: uuid.NewString(), Subject: "TEST-source-staff", IdleDeadline: time.Now().Add(time.Minute)}
				scope := sellerOrderScope{product: kind.product, organization: uuid.Must(uuid.NewV7()), location: uuid.Must(uuid.NewV7()), order: uuid.Must(uuid.NewV7())}
				for _, permission := range []authz.Permission{PermSupplierConnectionSelect, PermSupplierConnectionRead, PermSupplierConnectionConfigure, PermSupplierTransmissionRead, PermSupplierTransmissionPrepare} {
					attempts := 0
					h := &purchaseOrderHandlers{db: &tenantdb.DB{}, operating: referenceOperatingAuthority(func(ctx context.Context, request authz.OperatingScopeRequest, _ func(context.Context, authz.OperatingScopeGrant) error) error {
						attempts++
						require.Equal(t, p, request.Principal)
						require.Equal(t, kind.employer, request.EmployerKind)
						require.Equal(t, scope.organization, request.EmployerID)
						require.Equal(t, scope.location, request.LocationID)
						require.Equal(t, permission, request.Permission)
						require.Equal(t, p.Subject, tenantdb.ActorFrom(ctx))
						return failure
					})}
					called := false
					err := h.referenceSupplier(t.Context(), p, scope, permission, func(context.Context, *gorm.DB, supplierorder.Actor) error { called = true; return nil })
					require.ErrorIs(t, err, failure)
					require.Equal(t, 1, attempts)
					require.False(t, called)
				}
			})
		}
	}
}
