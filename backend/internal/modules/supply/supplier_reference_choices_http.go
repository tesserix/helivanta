package supply

import (
	"context"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/supplierorder"
	"gorm.io/gorm"
)

const referenceConnectionChoicesPath = "/stock-owners/:product/organizations/:organization/locations/:location/supplier-reference-connections"

func referenceSupplierRoutes(r *platform.Router, deps platform.Deps) {
	h := &purchaseOrderHandlers{db: deps.DB, operating: deps.OperatingAuthorizer}
	r.GET(referenceWorkplacePath, authz.Public, referenceWorkplaceHandler(h, deps.OperatingLocations))
	platform.ResourceListRoute(r, referenceConnectionChoicesPath, authz.Public, 50, h.listReferenceConnectionChoices)
	platform.ResourceListRoute(r, referenceConnectionConfigurationsPath, authz.Public, 50, h.listReferenceConfigurations)
	r.PUT(referenceConnectionChoicesPath+"/:connection", authz.Public, h.configureReferenceConnection)
	r.GET(referenceConnectionChoicesPath+"/:connection", authz.Public, h.getReferenceConnectionConfiguration)
	r.GET(referenceConnectionChoicesPath+"/:connection/revisions/:revision", authz.Public, h.getReferenceConnectionConfiguration)
	r.PUT(referenceTransmissionsPath, authz.Public, h.prepareReferenceTransmission)
	r.GET(referenceTransmissionsPath, authz.Public, h.getReferenceTransmission)
	r.GET(referencePreparationAccessPath, authz.Public, h.referencePreparationAccess)
}

func (h *purchaseOrderHandlers) listReferenceConnectionChoices(c *gin.Context, page pagination.Params) ([]referenceConnectionChoice, error) {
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
	var result []referenceConnectionChoice
	err = h.referenceSupplier(c.Request.Context(), p, scope, PermSupplierConnectionSelect, func(_ context.Context, tx *gorm.DB, _ supplierorder.Actor) error {
		var err error
		result, err = readReferenceConnectionChoices(tx, tenant, scope, page, purchaseOrderNow())
		if err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'supplier_reference_connection_choices_read','supply_source_reference_connections',?)`, p.TenantID, p.Subject, scope.location).Error; err != nil {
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

func readReferenceConnectionChoices(tx *gorm.DB, tenant uuid.UUID, scope sellerOrderScope, page pagination.Params, at time.Time) ([]referenceConnectionChoice, error) {
	if page.Limit < 1 || page.Limit > 50 || !referenceConnectionSourceValid(tenant, scope) || scope.hospital != uuid.Nil || scope.department != uuid.Nil {
		return nil, errSupplierExchangeInvalid
	}
	query := tx.Table("supply_supplier_reference_connections AS c").Select(referenceConnectionColumns).
		Where("c.tenant_id=? AND c.source_product=? AND c.source_organization_id=? AND c.source_location_id=? AND c.source_hospital_id IS NULL AND c.source_department_id IS NULL", tenant, scope.product, scope.organization, scope.location).
		Where("c.status='active' AND c.recorded_at<=? AND c.valid_from<=? AND c.expires_at>?", at, at, at).
		Where("NOT EXISTS(SELECT 1 FROM supply_supplier_reference_connections n WHERE n.tenant_id=c.tenant_id AND n.id=c.id AND n.version>c.version)")
	if page.After != nil {
		query = query.Where("(c.recorded_at,c.id)<(?,?)", page.After.CreatedAt, page.After.ID)
	}
	var rows []referenceSupplierConnection
	if err := query.Order("c.recorded_at DESC,c.id DESC").Limit(page.Limit + 1).Scan(&rows).Error; err != nil {
		return nil, errSupplierExchangeUnavailable
	}
	result := make([]referenceConnectionChoice, 0, len(rows))
	for _, row := range rows {
		if !referenceConnectionMatchesSource(row, tenant, scope) {
			return nil, errSupplierExchangeUnavailable
		}
		row.ValidFrom, row.ExpiresAt, row.RecordedAt = row.ValidFrom.UTC(), row.ExpiresAt.UTC(), row.RecordedAt.UTC()
		choice, err := referenceConnectionChoiceAt(row, at)
		if err != nil {
			return nil, errSupplierExchangeUnavailable
		}
		result = append(result, choice)
	}
	return result, nil
}

func referenceSupplierReadError(c *gin.Context, err error) {
	if c.IsAborted() {
		return
	}
	switch {
	case errors.Is(err, authz.ErrScopedCredentialRevoked):
		respond.Error(c, 401, "credential_revoked", "Sign in again before accessing supplier connections.")
	case errors.Is(err, gorm.ErrRecordNotFound), errors.Is(err, supplierorder.ErrIneligible):
		respond.NotFound(c, "supplier source")
	case errors.Is(err, errSupplierExchangeConflict):
		respond.Error(c, 409, "supplier_reference_changed", "The connection, operator or configuration revision changed. Refresh the workspace and recover the original input.")
	case errors.Is(err, errSupplierExchangeInvalid):
		respond.BadRequest(c, errSupplierExchangeInvalid)
	case errors.Is(err, authz.ErrScopedCommandDenied):
		respond.NotFound(c, "supplier source")
	default:
		respond.Error(c, 503, "supplier_reference_unavailable", "The supplier connection source or current authority could not be verified. Try again.")
	}
}
