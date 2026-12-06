package supply

import (
	"context"

	"github.com/google/uuid"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func (h *purchaseOrderHandlers) referenceSupplier(ctx context.Context, p authn.Principal, s sellerOrderScope, permission authz.Permission, action func(context.Context, *gorm.DB, supplierorder.Actor) error) error {
	mode := ""
	switch permission {
	case PermSupplierConnectionSelect, PermSupplierConnectionRead:
		mode = "connection_read"
	case PermSupplierConnectionConfigure:
		mode = "connection_write"
	case PermSupplierTransmissionRead:
		mode = "transmission_read"
	case PermSupplierTransmissionPrepare:
		mode = "transmission_write"
	default:
		return errSupplierExchangeInvalid
	}
	if s.hospital != uuid.Nil || s.department != uuid.Nil {
		return supplierorder.ErrIneligible
	}
	tenant, err := uuid.Parse(p.TenantID)
	if err != nil || tenant.String() != p.TenantID || !referenceConnectionSourceValid(tenant, s) {
		return supplierorder.ErrIneligible
	}
	if permission == PermSupplierTransmissionPrepare && (s.order.Version() != 7 || s.order.Variant() != uuid.RFC4122) {
		return errSupplierExchangeInvalid
	}
	if h.db == nil || h.operating == nil || action == nil {
		return errSupplierExchangeUnavailable
	}
	kind := "supplier"
	if s.product == "pharmacy" {
		kind = "pharmacy"
	}
	expected := authz.OperatingLocationScope{TenantID: p.TenantID, EmployerKind: kind, EmployerID: s.organization, LocationID: s.location}
	return h.operating.WithOperatingScope(tenantdb.WithActor(ctx, p.Subject), authz.OperatingScopeRequest{Principal: p, EmployerKind: kind, EmployerID: s.organization, LocationID: s.location, Permission: permission}, func(current context.Context, grant authz.OperatingScopeGrant) error {
		if grant.Scope != expected || grant.Permission != permission || grant.DutyID.Version() != 7 || grant.DutyID.Variant() != uuid.RFC4122 || grant.SnapshotVersion < 1 || grant.AuthorityEpoch < 1 || grant.Identity.StaffID == uuid.Nil || grant.Identity.StaffID.Variant() != uuid.RFC4122 || grant.Identity.LinkID == uuid.Nil || grant.Identity.StaffVersion < 1 || grant.Identity.LinkVersion < 2 || !h.db.GuardedCommandActive(current) || current.Err() != nil {
			return errSupplierExchangeUnavailable
		}
		actor := supplierorder.Actor{Subject: p.Subject, StaffID: grant.Identity.StaffID}
		return h.db.WithTenantCommand(current, p.TenantID, func(tx *gorm.DB) error {
			frame := make(map[string]string, len(orderFrameKeys))
			for _, key := range orderFrameKeys {
				frame[key] = ""
			}
			frame["app.actor_subject"] = p.Subject
			frame["app.supply_order_mode"] = "seller_read"
			if mode == "connection_read" || mode == "connection_write" {
				frame["app.supply_order_mode"] = "reference_connection"
			}
			frame["app.supply_order_product"] = s.product
			frame["app.supply_order_organization"] = s.organization.String()
			frame["app.supply_order_location"] = s.location.String()
			frame["app.supply_order_actor_staff"] = actor.StaffID.String()
			frame["app.supplier_exchange_mode"] = mode
			return purchaseOrderFrame(tx, frame, func() error { return action(current, tx, actor) })
		})
	})
}
