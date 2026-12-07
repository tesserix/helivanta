package pharmacy

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

const catalogueSelectionColumns = "id,tenant_id,outlet_id,row_id,actor_subject,expected_version,version,preview_version,request_hash,snapshot,created_at"

type catalogueSelectionRecord struct {
	ID, TenantID, OutletID, RowID uuid.UUID
	ActorSubject                  string
	ExpectedVersion, Version      int64
	PreviewVersion                int64
	RequestHash                   string
	Snapshot                      json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                     time.Time       `gorm:"autoCreateTime:false"`
}

func (catalogueSelectionRecord) TableName() string { return "pharmacy_catalogue_import_selections" }

func catalogueSelectionIDs(c *gin.Context) (uuid.UUID, uuid.UUID, uuid.UUID, bool) {
	batch, preview, ok := cataloguePreviewIDs(c)
	if !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	row, err := catalogueTemplateID(c.Param("row"))
	if err != nil {
		respond.NotFound(c, "catalogue preview row")
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	return batch, preview, row, true
}

func catalogueSelectionParent(tx *gorm.DB, p authn.Principal, outlet, batch, preview, row uuid.UUID) error {
	var count int64
	err := tx.Table("pharmacy_catalogue_import_preview_rows r").
		Joins("JOIN pharmacy_catalogue_import_previews p ON (p.tenant_id,p.outlet_id,p.id)=(r.tenant_id,r.outlet_id,r.preview_id)").
		Where("r.tenant_id=? AND r.outlet_id=? AND r.id=? AND r.preview_id=? AND p.batch_id=? AND r.actor_subject=? AND p.actor_subject=?", p.TenantID, outlet, row, preview, batch, p.Subject, p.Subject).
		Count(&count).Error
	if err != nil {
		return err
	}
	if count != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func auditCatalogueSelectionRead(tx *gorm.DB, p authn.Principal, row uuid.UUID) error {
	return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'catalogue_import_selection_read','pharmacy_catalogue_import_preview_rows',?)`, p.TenantID, p.Subject, row).Error
}

func (h *catalogueImportHandlers) searchSelectionCandidates(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, preview, row, ok := catalogueSelectionIDs(c)
	if !ok {
		return
	}
	if err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		if err := catalogueSelectionParent(tx, p, outlet, batch, preview, row); err != nil {
			return err
		}
		return auditCatalogueSelectionRead(tx, p, row)
	}); err != nil {
		catalogueImportError(c, err)
		return
	}
	h.catalogueHandlers.searchDrugCatalogue(c)
}

func catalogueSelectionReceipt(row catalogueSelectionRecord) (*CatalogueImportSelection, error) {
	var receipt CatalogueImportSelection
	if err := json.Unmarshal(row.Snapshot, &receipt); err != nil {
		return nil, errCatalogueImportUnavailable
	}
	if receipt.ID != row.ID || receipt.TenantID != row.TenantID || receipt.OutletID != row.OutletID ||
		receipt.RowID != row.RowID || receipt.ActorSubject != row.ActorSubject || receipt.Version != row.Version ||
		receipt.Input.ExpectedVersion != row.ExpectedVersion || receipt.Input.PreviewVersion != row.PreviewVersion ||
		receipt.State != "proposed" || !receipt.CreatedAt.Equal(row.CreatedAt) ||
		receipt.Source.VersionID != receipt.Input.VersionID || receipt.Source.FormulationVersionID != receipt.Input.FormulationVersionID {
		return nil, errCatalogueImportUnavailable
	}
	return &receipt, nil
}

func (h *catalogueImportHandlers) getSelectionHead(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, preview, row, ok := catalogueSelectionIDs(c)
	if !ok {
		return
	}
	if c.Request.URL.RawQuery != "" {
		respond.Error(c, 400, "invalid_query", "Selection head reads do not accept selectors.")
		return
	}
	head := CatalogueImportSelectionHead{TenantID: uuid.MustParse(p.TenantID), OutletID: outlet, BatchID: batch, PreviewID: preview, RowID: row}
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		if err := catalogueSelectionParent(tx, p, outlet, batch, preview, row); err != nil {
			return err
		}
		var record catalogueSelectionRecord
		err := tx.Select(catalogueSelectionColumns).Where("tenant_id=? AND outlet_id=? AND row_id=? AND actor_subject=?", p.TenantID, outlet, row, p.Subject).
			Order("version DESC").Take(&record).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			head.Selection, err = catalogueSelectionReceipt(record)
			if err != nil {
				return err
			}
			if head.Selection.BatchID != batch || head.Selection.PreviewID != preview {
				return errCatalogueImportUnavailable
			}
		}
		return auditCatalogueSelectionRead(tx, p, row)
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	respond.OK(c, head)
}

func (h *catalogueImportHandlers) getSelection(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, preview, row, ok := catalogueSelectionIDs(c)
	if !ok {
		return
	}
	command, err := catalogueTemplateID(c.Param("command"))
	if err != nil {
		respond.NotFound(c, "catalogue selection")
		return
	}
	if c.Request.URL.RawQuery != "" {
		respond.Error(c, 400, "invalid_query", "Selection receipt reads do not accept selectors.")
		return
	}
	var receipt *CatalogueImportSelection
	err = h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		if err := catalogueSelectionParent(tx, p, outlet, batch, preview, row); err != nil {
			return err
		}
		var record catalogueSelectionRecord
		if err := tx.Select(catalogueSelectionColumns).Where("tenant_id=? AND outlet_id=? AND row_id=? AND id=? AND actor_subject=?", p.TenantID, outlet, row, command, p.Subject).Take(&record).Error; err != nil {
			return err
		}
		var err error
		receipt, err = catalogueSelectionReceipt(record)
		if err != nil {
			return err
		}
		if receipt.BatchID != batch || receipt.PreviewID != preview {
			return errCatalogueImportUnavailable
		}
		return auditCatalogueSelectionRead(tx, p, row)
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	respond.OK(c, receipt)
}

type catalogueSelectionPageRow struct {
	CatalogueImportSelection
	recordedAt time.Time
}

func (r catalogueSelectionPageRow) PageKey() (time.Time, uuid.UUID) {
	return r.recordedAt, r.ID
}

func (h *catalogueImportHandlers) listSelections(c *gin.Context, params pagination.Params) ([]catalogueSelectionPageRow, error) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return nil, nil
	}
	batch, preview, row, ok := catalogueSelectionIDs(c)
	if !ok {
		return nil, nil
	}
	for key := range c.Request.URL.Query() {
		if key != "limit" && key != "cursor" {
			respond.Error(c, 400, "invalid_query", "Selection history supports only limit and cursor.")
			return nil, nil
		}
	}
	result := make([]catalogueSelectionPageRow, 0)
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		if err := catalogueSelectionParent(tx, p, outlet, batch, preview, row); err != nil {
			return err
		}
		var records []catalogueSelectionRecord
		query := tx.Model(&catalogueSelectionRecord{}).Where("tenant_id=? AND outlet_id=? AND row_id=? AND actor_subject=?", p.TenantID, outlet, row, p.Subject)
		if err := tenantdb.ApplyKeyset(query, params).Select(catalogueSelectionColumns).Find(&records).Error; err != nil {
			return err
		}
		for _, record := range records {
			receipt, err := catalogueSelectionReceipt(record)
			if err != nil {
				return err
			}
			if receipt.BatchID != batch || receipt.PreviewID != preview {
				return errCatalogueImportUnavailable
			}
			result = append(result, catalogueSelectionPageRow{CatalogueImportSelection: *receipt, recordedAt: record.CreatedAt})
		}
		return auditCatalogueSelectionRead(tx, p, row)
	})
	if err != nil {
		catalogueImportError(c, err)
		return nil, nil
	}
	return result, nil
}
