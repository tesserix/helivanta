package pharmacy

import (
	"encoding/json"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/platform/respond"
)

func (h *catalogueImportHandlers) getValidationHead(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, preview, ok := cataloguePreviewIDs(c)
	if !ok {
		return
	}
	if c.Request.URL.RawQuery != "" {
		respond.Error(c, 400, "invalid_query", "Validation discovery does not accept selectors.")
		return
	}
	tenant, err := uuid.Parse(p.TenantID)
	if err != nil {
		catalogueImportError(c, errCatalogueImportUnavailable)
		return
	}
	head := CatalogueImportValidationHead{TenantID: tenant, OutletID: outlet, BatchID: batch, PreviewID: preview, ActorSubject: p.Subject}
	err = h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		if _, _, err := catalogueValidationParent(tx, p, outlet, batch, preview); err != nil {
			return err
		}
		var record catalogueValidationRecord
		err := tx.Where("tenant_id=? AND outlet_id=? AND preview_id=? AND actor_subject=?", p.TenantID, outlet, preview, p.Subject).Order("version DESC").Take(&record).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			var receipt CatalogueImportValidation
			if err := json.Unmarshal(record.Snapshot, &receipt); err != nil {
				return errCatalogueImportUnavailable
			}
			head.Version = record.Version
			head.Validation = &receipt
		}
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'catalogue_validation_head_read','pharmacy_catalogue_import_previews',?)`, p.TenantID, p.Subject, preview).Error
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	respond.OK(c, head)
}
