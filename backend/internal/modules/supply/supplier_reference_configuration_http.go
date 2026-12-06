package supply

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical private configuration contract.
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"gorm.io/gorm"
)

func referenceConfigurationRequest(c *gin.Context) (authn.Principal, sellerOrderScope, uuid.UUID, bool) {
	p, ok := purchaseOrderPrincipal(c)
	if !ok {
		return p, sellerOrderScope{}, uuid.Nil, false
	}
	scope, ok := sourcePathScope(c)
	if !ok {
		return p, scope, uuid.Nil, false
	}
	raw := c.Param("connection")
	id, err := uuid.Parse(raw)
	if err != nil || id.Version() != 7 || id.Variant() != uuid.RFC4122 || id.String() != raw {
		respond.NotFound(c, "supplier connection")
		return p, scope, uuid.Nil, false
	}
	return p, scope, id, true
}

func (h *purchaseOrderHandlers) configureReferenceConnection(c *gin.Context) {
	p, scope, id, ok := referenceConfigurationRequest(c)
	if !ok {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	if err != nil {
		referenceSupplierReadError(c, errSupplierExchangeInvalid)
		return
	}
	input, err := decodeReferenceConnectionCommand(raw)
	if err != nil {
		referenceSupplierReadError(c, err)
		return
	}
	tenant, err := uuid.Parse(p.TenantID)
	if err != nil {
		referenceSupplierReadError(c, errSupplierExchangeUnavailable)
		return
	}
	command, err := referenceConnectionInput(tenant, id, input)
	if err != nil {
		referenceSupplierReadError(c, err)
		return
	}
	var result supplycontract.SupplierReferenceConnectionConfiguration
	recovered := false
	err = h.referenceSupplier(c.Request.Context(), p, scope, PermSupplierConnectionConfigure, func(_ context.Context, tx *gorm.DB, actor supplierorder.Actor) error {
		var observed time.Time
		if err := tx.Raw(`SELECT clock_timestamp()`).Scan(&observed).Error; err != nil {
			return errSupplierExchangeUnavailable
		}
		retained, replay, err := writeReferenceSupplierConnection(tx, tenant, scope, id, input.ExpectedVersion, actor, command, observed)
		if err != nil {
			return err
		}
		result, err = referenceConnectionConfigurationOf(retained)
		if err != nil {
			return err
		}
		recovered = replay
		return auditReferenceConfigurationRead(tx, p, id)
	})
	if err != nil {
		referenceSupplierReadError(c, err)
		return
	}
	status := 201
	if recovered {
		status = 200
	}
	c.JSON(status, result)
}

func (h *purchaseOrderHandlers) getReferenceConnectionConfiguration(c *gin.Context) {
	p, scope, id, ok := referenceConfigurationRequest(c)
	if !ok {
		return
	}
	tenant, err := uuid.Parse(p.TenantID)
	if err != nil {
		referenceSupplierReadError(c, errSupplierExchangeUnavailable)
		return
	}
	var version int64
	if raw := c.Param("revision"); raw != "" {
		var err error
		version, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || version < 1 || version > 9007199254740991 || strconv.FormatInt(version, 10) != raw {
			respond.NotFound(c, "supplier connection revision")
			return
		}
	}
	var result supplycontract.SupplierReferenceConnectionConfiguration
	err = h.referenceSupplier(c.Request.Context(), p, scope, PermSupplierConnectionRead, func(_ context.Context, tx *gorm.DB, _ supplierorder.Actor) error {
		retained, err := readReferenceSupplierConnectionRevision(tx, tenant, scope, id, version)
		if err != nil {
			return err
		}
		result, err = referenceConnectionConfigurationOf(retained)
		if err != nil {
			return err
		}
		return auditReferenceConfigurationRead(tx, p, id)
	})
	if err != nil {
		referenceSupplierReadError(c, err)
		return
	}
	c.JSON(200, result)
}

func auditReferenceConfigurationRead(tx *gorm.DB, p authn.Principal, id uuid.UUID) error {
	if err := tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'supplier_reference_connection_read','supply_supplier_reference_connections',?)`, p.TenantID, p.Subject, id).Error; err != nil {
		return errSupplierExchangeUnavailable
	}
	return nil
}
