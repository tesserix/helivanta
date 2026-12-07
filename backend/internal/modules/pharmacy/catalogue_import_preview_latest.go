package pharmacy

import (
	"encoding/json"
	"errors"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/platform/respond"
)

func (h *catalogueImportHandlers) getLatestPreview(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, ok := catalogueImportID(c)
	if !ok {
		return
	}
	if c.Request.URL.RawQuery != "" {
		respond.Error(c, 400, "invalid_query", "Latest preview does not accept query selectors.")
		return
	}
	result := CatalogueImportLatestPreview{BatchID: batch, OutletID: outlet}
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var origin catalogueImportBatch
		if err := tx.Select("id").Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, batch).Take(&origin).Error; err != nil {
			return err
		}
		var record catalogueImportPreviewRecord
		err := tx.Where("tenant_id=? AND outlet_id=? AND batch_id=?", p.TenantID, outlet, batch).Order("preview_version DESC").Take(&record).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			var receipt CatalogueImportPreview
			if err := json.Unmarshal(record.Snapshot, &receipt); err != nil {
				return err
			}
			result.Preview = &receipt
		}
		if err := auditCatalogueImportRead(tx, p, batch); err != nil {
			return err
		}
		if result.Preview != nil {
			return auditCataloguePreviewRead(tx, p, record.ID)
		}
		return nil
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	respond.OK(c, result)
}
