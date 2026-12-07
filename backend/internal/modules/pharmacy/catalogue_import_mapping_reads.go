package pharmacy

import (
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

type catalogueMappingPageRow struct {
	CatalogueImportMappingRevision
	recordedAt time.Time
	recordID   uuid.UUID
}

func (r catalogueMappingPageRow) PageKey() (time.Time, uuid.UUID) { return r.recordedAt, r.recordID }

func mappingListQuery(c *gin.Context) bool {
	for key := range c.Request.URL.Query() {
		if key != "limit" && key != "cursor" {
			respond.Error(c, 400, "invalid_query", "Mapping lists support only limit and cursor.")
			return false
		}
	}
	return true
}
func catalogueMappingPage(tx *gorm.DB, p authn.Principal, records []catalogueMappingRecord) ([]catalogueMappingPageRow, error) {
	result := make([]catalogueMappingPageRow, 0, len(records))
	audits := make([]catalogueImportReadAudit, 0, len(records))
	for _, row := range records {
		receipt, err := catalogueMappingReceipt(row)
		if err != nil {
			return nil, err
		}
		result = append(result, catalogueMappingPageRow{CatalogueImportMappingRevision: receipt, recordedAt: row.CreatedAt, recordID: row.ID})
		audits = append(audits, catalogueImportReadAudit{TenantID: row.TenantID, ActorSubject: p.Subject, Action: "catalogue_import_mapping_read", ResourceType: "pharmacy_catalogue_import_mapping_revisions", ResourceID: row.ID})
	}
	if len(audits) > 0 {
		if err := tx.Table("audit_events").Create(&audits).Error; err != nil {
			return nil, err
		}
	}
	return result, nil
}
func (h *catalogueImportHandlers) listMappingHistory(c *gin.Context, params pagination.Params) ([]catalogueMappingPageRow, error) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return nil, nil
	}
	profile, _, ok := catalogueMappingIDs(c, false)
	if !ok || !mappingListQuery(c) {
		return nil, nil
	}
	result := make([]catalogueMappingPageRow, 0)
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var head struct{ ID uuid.UUID }
		if err := tx.Table("pharmacy_catalogue_import_mapping_heads").Select("id").Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, profile).Take(&head).Error; err != nil {
			return err
		}
		query := tx.Model(&catalogueMappingRecord{}).Where("tenant_id=? AND outlet_id=? AND profile_id=?", p.TenantID, outlet, profile)
		var rows []catalogueMappingRecord
		if err := tenantdb.ApplyKeyset(query, params).Select(catalogueMappingColumns).Find(&rows).Error; err != nil {
			return err
		}
		var err error
		result, err = catalogueMappingPage(tx, p, rows)
		return err
	})
	if err != nil {
		catalogueMappingError(c, err)
		return nil, nil
	}
	return result, nil
}
func (h *catalogueImportHandlers) getMappingHead(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	profile, _, ok := catalogueMappingIDs(c, false)
	if !ok {
		return
	}
	if c.Request.URL.RawQuery != "" {
		respond.Error(c, 400, "invalid_query", "Mapping head reads do not accept selectors.")
		return
	}
	var receipt CatalogueImportMappingRevision
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var head struct{ Version int64 }
		if err := tx.Table("pharmacy_catalogue_import_mapping_heads").Select("version").Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, profile).Take(&head).Error; err != nil {
			return err
		}
		var row catalogueMappingRecord
		if err := tx.Select(catalogueMappingColumns).Where("tenant_id=? AND outlet_id=? AND profile_id=? AND version=?", p.TenantID, outlet, profile, head.Version).Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errCatalogueMappingUnavailable
			}
			return err
		}
		var err error
		receipt, err = catalogueMappingReceipt(row)
		if err != nil {
			return err
		}
		return auditCatalogueMappingRead(tx, p, row.ID)
	})
	if err != nil {
		catalogueMappingError(c, err)
		return
	}
	respond.OK(c, receipt)
}
func (h *catalogueImportHandlers) listMappingHeads(c *gin.Context, params pagination.Params) ([]catalogueMappingPageRow, error) {
	p, outlet, ok := catalogueScope(c)
	if !ok || !mappingListQuery(c) {
		return nil, nil
	}
	result := make([]catalogueMappingPageRow, 0)
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var heads []struct {
			ID        uuid.UUID
			Version   int64
			CreatedAt time.Time
		}
		query := tx.Table("pharmacy_catalogue_import_mapping_heads").Where("tenant_id=? AND outlet_id=?", p.TenantID, outlet)
		if err := tenantdb.ApplyKeyset(query, params).Select("id,version,created_at").Find(&heads).Error; err != nil {
			return err
		}
		if len(heads) == 0 {
			return nil
		}
		pairs := make([][]any, len(heads))
		for i, head := range heads {
			pairs[i] = []any{head.ID, head.Version}
		}
		var rows []catalogueMappingRecord
		if err := tx.Select(catalogueMappingColumns).Where("tenant_id=? AND outlet_id=?", p.TenantID, outlet).Where("(profile_id,version) IN ?", pairs).Limit(len(heads)).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != len(heads) {
			return errCatalogueMappingUnavailable
		}
		byProfile := make(map[uuid.UUID]catalogueMappingRecord, len(rows))
		for _, row := range rows {
			byProfile[row.ProfileID] = row
		}
		ordered := make([]catalogueMappingRecord, len(heads))
		for i, head := range heads {
			row, exists := byProfile[head.ID]
			if !exists || row.Version != head.Version {
				return errCatalogueMappingUnavailable
			}
			ordered[i] = row
		}
		var err error
		result, err = catalogueMappingPage(tx, p, ordered)
		if err != nil {
			return err
		}
		for i, head := range heads {
			result[i].recordedAt = head.CreatedAt
			result[i].recordID = head.ID
		}
		return nil
	})
	if err != nil {
		catalogueMappingError(c, err)
		return nil, nil
	}
	return result, nil
}
