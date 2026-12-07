package supply

import (
	"context"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

var TestReferenceSupplierAdmission = func(ctx context.Context, db *tenantdb.DB, operating authz.OperatingScopeAuthorizer, p authn.Principal, scope sellerOrderScope, permission authz.Permission, action func(context.Context, *gorm.DB, supplierorder.Actor) error) error {
	h := &purchaseOrderHandlers{db: db, operating: operating}
	return h.referenceSupplier(ctx, p, scope, permission, action)
}
var TestReferenceExchangeUnavailable = errSupplierExchangeUnavailable
