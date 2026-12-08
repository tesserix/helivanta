package supply

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical safe preparation receipt.
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"gorm.io/gorm"
)

const referenceTransmissionsPath = "/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order/transmissions/:transmission"
const referencePreparationAccessPath = "/stock-owners/:product/organizations/:organization/locations/:location/supplier-orders/:order/transmission-preparation-access"

func (h *purchaseOrderHandlers) referencePreparationAccess(c *gin.Context) {
	p, ok := purchaseOrderPrincipal(c)
	if !ok {
		return
	}
	scope, ok := sourcePathScope(c)
	if !ok {
		return
	}
	scope.order, ok = purchaseOrderID(c, "order", false)
	if !ok {
		return
	}
	err := h.referenceSupplier(c.Request.Context(), p, scope, PermSupplierTransmissionPrepare, func(_ context.Context, tx *gorm.DB, _ supplierorder.Actor) error {
		if _, err := loadPurchaseOrder(tx, p.TenantID, scope.order); err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'supplier_reference_preparation_access_read','supply_purchase_orders',?)`, p.TenantID, p.Subject, scope.order).Error; err != nil {
			return errSupplierExchangeUnavailable
		}
		return nil
	})
	if err != nil {
		referencePreparationHTTPError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Status(http.StatusNoContent)
}

func referencePreparationRequest(c *gin.Context) (authn.Principal, sellerOrderScope, uuid.UUID, bool) {
	p, ok := purchaseOrderPrincipal(c)
	if !ok {
		return p, sellerOrderScope{}, uuid.Nil, false
	}
	scope, ok := sourcePathScope(c)
	if !ok {
		return p, scope, uuid.Nil, false
	}
	scope.order, ok = purchaseOrderID(c, "order", false)
	if !ok {
		return p, scope, uuid.Nil, false
	}
	id, ok := purchaseOrderID(c, "transmission", false)
	if !ok {
		return p, scope, uuid.Nil, false
	}
	return p, scope, id, true
}

func (h *purchaseOrderHandlers) prepareReferenceTransmission(c *gin.Context) {
	p, scope, id, ok := referencePreparationRequest(c)
	if !ok {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, supplycontract.ReferenceSupplierMaximumBytes))
	if err != nil {
		referenceSupplierReadError(c, errSupplierExchangeInvalid)
		return
	}
	input, err := decodeReferencePreparationCommand(raw)
	if err != nil {
		referenceSupplierReadError(c, err)
		return
	}
	tenant, err := uuid.Parse(p.TenantID)
	if err != nil {
		referenceSupplierReadError(c, errSupplierExchangeUnavailable)
		return
	}
	var result supplycontract.SupplierReferencePreparationReceipt
	recovered := false
	err = h.referenceSupplier(c.Request.Context(), p, scope, PermSupplierTransmissionPrepare, func(_ context.Context, tx *gorm.DB, actor supplierorder.Actor) error {
		var at time.Time
		if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
			return errSupplierExchangeUnavailable
		}
		retained, replay, err := prepareOrRecoverReferenceTransmission(tx, tenant, scope, id, actor, input, at)
		if err != nil {
			return err
		}
		result, err = referencePreparationReceipt(tenant, scope, retained)
		if err != nil {
			return err
		}
		recovered = replay
		return auditReferencePreparationRead(tx, p, id)
	})
	if err != nil {
		referencePreparationHTTPError(c, err)
		return
	}
	status := http.StatusCreated
	if recovered {
		status = http.StatusOK
	}
	c.JSON(status, result)
}

func (h *purchaseOrderHandlers) getReferenceTransmission(c *gin.Context) {
	p, scope, id, ok := referencePreparationRequest(c)
	if !ok {
		return
	}
	tenant, err := uuid.Parse(p.TenantID)
	if err != nil {
		referenceSupplierReadError(c, errSupplierExchangeUnavailable)
		return
	}
	var result supplycontract.SupplierReferencePreparationReceipt
	err = h.referenceSupplier(c.Request.Context(), p, scope, PermSupplierTransmissionRead, func(_ context.Context, tx *gorm.DB, _ supplierorder.Actor) error {
		retained, err := loadReferenceSupplierTransmission(tx, tenant, scope, id)
		if err != nil {
			return err
		}
		result, err = referencePreparationReceipt(tenant, scope, retained)
		if err != nil {
			return err
		}
		return auditReferencePreparationRead(tx, p, id)
	})
	if err != nil {
		referencePreparationHTTPError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func auditReferencePreparationRead(tx *gorm.DB, p authn.Principal, id uuid.UUID) error {
	if err := tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'supplier_reference_transmission_read','supply_supplier_reference_transmissions',?)`, p.TenantID, p.Subject, id).Error; err != nil {
		return errSupplierExchangeUnavailable
	}
	return nil
}

func referencePreparationHTTPError(c *gin.Context, err error) {
	if errors.Is(err, supplierorder.ErrConflict) || errors.Is(err, errSupplierExchangeConflict) {
		respond.Error(c, http.StatusConflict, "supplier_reference_transmission_changed", "The order, connection or original command changed. Refresh the workspace and recover the original preparation.")
		return
	}
	referenceSupplierReadError(c, err)
}
