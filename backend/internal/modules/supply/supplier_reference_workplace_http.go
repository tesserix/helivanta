package supply

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical named source projection.
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"gorm.io/gorm"
)

const referenceWorkplacePath = "/stock-owners/:product/organizations/:organization/locations/:location/supplier-reference-workplace"

func referenceWorkplaceHandler(h *purchaseOrderHandlers, locations authz.CurrentOperatingLocationGuard) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := purchaseOrderPrincipal(c)
		if !ok {
			return
		}
		scope, ok := sourcePathScope(c)
		if !ok {
			return
		}
		kind := "supplier"
		if scope.product == "pharmacy" {
			kind = "pharmacy"
		}
		expected := authz.OperatingLocationScope{TenantID: p.TenantID, EmployerKind: kind, EmployerID: scope.organization, LocationID: scope.location}
		var result supplycontract.SupplierReferenceWorkplace
		err := h.referenceSupplier(c.Request.Context(), p, scope, PermSupplierConnectionSelect, func(current context.Context, tx *gorm.DB, _ supplierorder.Actor) error {
			if locations == nil {
				return errSupplierExchangeUnavailable
			}
			source, err := locations.CurrentOperatingLocation(current, expected)
			if err != nil {
				return err
			}
			var observed time.Time
			if err := tx.Raw(`SELECT clock_timestamp()`).Scan(&observed).Error; err != nil {
				return errSupplierExchangeUnavailable
			}
			result, err = referenceWorkplaceProjection(expected, source, observed)
			if err != nil {
				return err
			}
			if err := tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'supplier_reference_workplace_read','supply_source_reference_workplace',?)`, p.TenantID, p.Subject, scope.location).Error; err != nil {
				return errSupplierExchangeUnavailable
			}
			return nil
		})
		if err != nil {
			referenceSupplierReadError(c, err)
			return
		}
		c.JSON(200, result)
	}
}
