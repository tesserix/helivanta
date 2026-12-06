package supply

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	supplycontract "github.com/tesserix/helivanta/internal/modules/supply/contract" //nolint:depguard // Own canonical private configuration projection.
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"gorm.io/gorm"
)

const referenceConnectionConfigurationsPath = "/stock-owners/:product/organizations/:organization/locations/:location/supplier-reference-configurations"

type referenceConfigurationRow struct {
	supplycontract.SupplierReferenceConnectionConfiguration
}

func (c referenceConfigurationRow) PageKey() (time.Time, uuid.UUID) { return c.RecordedAt, c.ID }

func (h *purchaseOrderHandlers) listReferenceConfigurations(c *gin.Context, page pagination.Params) ([]referenceConfigurationRow, error) {
	p, ok := purchaseOrderPrincipal(c, true)
	if !ok || !orderListQuery(c) {
		return nil, nil
	}
	scope, ok := sourcePathScope(c)
	if !ok {
		return nil, nil
	}
	tenant, err := uuid.Parse(p.TenantID)
	if err != nil {
		referenceSupplierReadError(c, errSupplierExchangeUnavailable)
		return nil, nil
	}
	var result []referenceConfigurationRow
	err = h.referenceSupplier(c.Request.Context(), p, scope, PermSupplierConnectionRead, func(_ context.Context, tx *gorm.DB, _ supplierorder.Actor) error {
		var err error
		result, err = readReferenceConfigurations(tx, tenant, scope, page)
		if err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'supplier_reference_configurations_read','supply_source_reference_configurations',?)`, p.TenantID, p.Subject, scope.location).Error; err != nil {
			return errSupplierExchangeUnavailable
		}
		return nil
	})
	if err != nil {
		referenceSupplierReadError(c, err)
		return nil, nil
	}
	return result, nil
}

func readReferenceConfigurations(tx *gorm.DB, tenant uuid.UUID, scope sellerOrderScope, page pagination.Params) ([]referenceConfigurationRow, error) {
	if page.Limit < 1 || page.Limit > 50 || !referenceConnectionSourceValid(tenant, scope) || scope.hospital != uuid.Nil || scope.department != uuid.Nil {
		return nil, errSupplierExchangeInvalid
	}
	query := tx.Table("supply_supplier_reference_connections AS c").Select(referenceConnectionColumns).
		Where("c.tenant_id=? AND c.source_product=? AND c.source_organization_id=? AND c.source_location_id=? AND c.source_hospital_id IS NULL AND c.source_department_id IS NULL", tenant, scope.product, scope.organization, scope.location).
		Where("NOT EXISTS(SELECT 1 FROM supply_supplier_reference_connections n WHERE n.tenant_id=c.tenant_id AND n.id=c.id AND n.version>c.version)")
	if page.After != nil {
		query = query.Where("(c.recorded_at,c.id)<(?,?)", page.After.CreatedAt, page.After.ID)
	}
	var rows []referenceSupplierConnection
	if err := query.Order("c.recorded_at DESC,c.id DESC").Limit(page.Limit + 1).Scan(&rows).Error; err != nil {
		return nil, errSupplierExchangeUnavailable
	}
	result := make([]referenceConfigurationRow, 0, len(rows))
	for _, row := range rows {
		if !referenceConnectionMatchesSource(row, tenant, scope) {
			return nil, errSupplierExchangeUnavailable
		}
		row.ValidFrom, row.ExpiresAt, row.RecordedAt = row.ValidFrom.UTC(), row.ExpiresAt.UTC(), row.RecordedAt.UTC()
		configuration, err := referenceConnectionConfigurationOf(row)
		if err != nil {
			return nil, err
		}
		result = append(result, referenceConfigurationRow{SupplierReferenceConnectionConfiguration: configuration})
	}
	return result, nil
}
