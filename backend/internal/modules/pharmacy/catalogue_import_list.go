package pharmacy

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

type catalogueImportSourcePageRow struct {
	CatalogueImportBatchSource
	recordedAt time.Time
	recordID   uuid.UUID
}

func (r catalogueImportSourcePageRow) PageKey() (time.Time, uuid.UUID) {
	return r.recordedAt, r.recordID
}

type catalogueSourceReadAudit struct {
	TenantID     uuid.UUID
	ActorSubject string
	Action       string
	ResourceType string
	ResourceID   uuid.UUID
}

func (h *catalogueImportHandlers) listSources(c *gin.Context, params pagination.Params) ([]catalogueImportSourcePageRow, error) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return nil, nil
	}
	for key := range c.Request.URL.Query() {
		if key != "limit" && key != "cursor" {
			respond.Error(c, 400, "invalid_query", "Catalogue source history supports only limit and cursor.")
			return nil, nil
		}
	}
	result := make([]catalogueImportSourcePageRow, 0)
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		query := tx.Model(&catalogueImportBatch{}).Where("tenant_id=? AND outlet_id=?", p.TenantID, outlet)
		query = tenantdb.ApplyKeyset(query, params, "created_at", "id")
		var origins []catalogueImportBatch
		if err := query.Find(&origins).Error; err != nil {
			return err
		}
		if len(origins) == 0 {
			return nil
		}
		ids := make([]uuid.UUID, len(origins))
		for i, origin := range origins {
			ids[i] = origin.ID
		}
		var states []catalogueImportSourceState
		if err := tx.Where("tenant_id=? AND outlet_id=? AND batch_id IN ?", p.TenantID, outlet, ids).Find(&states).Error; err != nil {
			return err
		}
		current := make(map[uuid.UUID]catalogueImportSourceState, len(states))
		for _, state := range states {
			current[state.BatchID] = state
		}
		audits := make([]catalogueSourceReadAudit, 0, len(origins))
		for _, origin := range origins {
			state, exists := current[origin.ID]
			if !exists || state.FileID != origin.FileID || state.SourceVersion < 1 {
				return errCatalogueImportUnavailable
			}
			receipt, err := catalogueSourceProgress(origin, state)
			if err != nil {
				return err
			}
			result = append(result, catalogueImportSourcePageRow{CatalogueImportBatchSource: receipt, recordedAt: origin.CreatedAt, recordID: origin.ID})
			audits = append(audits, catalogueSourceReadAudit{TenantID: origin.TenantID, ActorSubject: p.Subject, Action: "catalogue_import_source_read", ResourceType: "pharmacy_catalogue_import_batches", ResourceID: origin.ID})
		}
		return tx.Table("audit_events").Create(&audits).Error
	})
	if err != nil {
		catalogueImportError(c, err)
		return nil, nil
	}
	return result, nil
}
