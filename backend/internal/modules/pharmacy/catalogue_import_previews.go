package pharmacy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/pharmacy/catalogueimport" //nolint:depguard // own source staging rules
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

type catalogueImportPreviewRecord struct {
	ID, TenantID, OutletID, BatchID, FileID             uuid.UUID
	SourceVersion, SourceGeneration, ReleasedGeneration int64
	ExpectedPreviewVersion, PreviewVersion              int64
	ActorSubject, RequestHash                           string
	Snapshot                                            json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                           time.Time       `gorm:"autoCreateTime:false"`
}

func (catalogueImportPreviewRecord) TableName() string { return "pharmacy_catalogue_import_previews" }

type catalogueImportPreviewRowRecord struct {
	ID, TenantID, OutletID, PreviewID uuid.UUID
	ActorSubject                      string
	SourceRow                         int
	Snapshot                          json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                         time.Time       `gorm:"autoCreateTime:false"`
}

func (catalogueImportPreviewRowRecord) TableName() string {
	return "pharmacy_catalogue_import_preview_rows"
}

type catalogueImportPreviewPageRow struct {
	CatalogueImportPreviewRow
	recordedAt time.Time
}

func (r catalogueImportPreviewPageRow) PageKey() (time.Time, uuid.UUID) { return r.recordedAt, r.ID }

func cataloguePreviewIDs(c *gin.Context) (uuid.UUID, uuid.UUID, bool) {
	batch, ok := catalogueImportID(c)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	preview, err := catalogueTemplateID(c.Param("preview"))
	if err != nil {
		respond.NotFound(c, "catalogue preview")
		return uuid.Nil, uuid.Nil, false
	}
	return batch, preview, true
}

func auditCataloguePreviewRead(tx *gorm.DB, p authn.Principal, id uuid.UUID) error {
	return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'catalogue_import_preview_read','pharmacy_catalogue_import_previews',?)`, p.TenantID, p.Subject, id).Error
}

func cataloguePreviewPrior(tx *gorm.DB, p authn.Principal, outlet, batch, id uuid.UUID, hash string) (*CatalogueImportPreview, error) {
	var record catalogueImportPreviewRecord
	err := tx.Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, id).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if record.BatchID != batch || record.ActorSubject != p.Subject || record.RequestHash != hash {
		return nil, errCatalogueImportConflict
	}
	var receipt CatalogueImportPreview
	if err := json.Unmarshal(record.Snapshot, &receipt); err != nil {
		return nil, err
	}
	if err := auditCataloguePreviewRead(tx, p, id); err != nil {
		return nil, err
	}
	return &receipt, nil
}

func cataloguePreviewLatest(tx *gorm.DB, p authn.Principal, outlet, batch uuid.UUID) (int64, error) {
	var latest int64
	err := tx.Model(&catalogueImportPreviewRecord{}).Select("COALESCE(max(preview_version),0)").Where("tenant_id=? AND outlet_id=? AND batch_id=?", p.TenantID, outlet, batch).Scan(&latest).Error
	return latest, err
}

func cataloguePreviewSource(tx *gorm.DB, p authn.Principal, outlet, batch uuid.UUID, input CatalogueImportPreviewInput, lock bool) (catalogueImportBatch, catalogueImportSourceState, error) {
	var origin catalogueImportBatch
	if err := tx.Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, batch).Take(&origin).Error; err != nil {
		return origin, catalogueImportSourceState{}, err
	}
	state, err := catalogueSourceState(tx, p, outlet, batch, lock)
	if err != nil {
		return origin, state, err
	}
	if state.SourceStatus != "available" || state.SourceVersion != input.SourceVersion || state.SourceGeneration == nil || state.ReleasedGeneration == nil || state.ReleasedSHA256 == nil || *state.ReleasedSHA256 != origin.SHA256 || state.SourceInspectorVersion == nil || *state.SourceInspectorVersion != catalogueSourceInspectorVersion {
		return origin, state, errCatalogueImportConflict
	}
	var names []string
	if err := json.Unmarshal(state.SheetNames, &names); err != nil {
		return origin, state, err
	}
	found := origin.ContentType == "text/csv" && input.SheetName == ""
	for _, name := range names {
		if name == input.SheetName {
			found = true
		}
	}
	if !found {
		return origin, state, errCatalogueImportConflict
	}
	latest, err := cataloguePreviewLatest(tx, p, outlet, batch)
	if err != nil {
		return origin, state, err
	}
	if latest != input.ExpectedPreviewVersion {
		return origin, state, errCatalogueImportConflict
	}
	return origin, state, nil
}

func (h *catalogueImportHandlers) putPreview(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, id, ok := cataloguePreviewIDs(c)
	if !ok {
		return
	}
	if err := h.transaction(c.Request.Context(), p, outlet, true, func(*gorm.DB) error { return nil }); err != nil {
		catalogueImportError(c, err)
		return
	}
	var input CatalogueImportPreviewInput
	if !decodeCatalogueWithin(c, &input, 65536) {
		return
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	commandKey := "catalogue-import-preview:" + p.TenantID + ":" + outlet.String() + ":" + id.String()
	var origin catalogueImportBatch
	var saved catalogueImportSourceState
	var receipt *CatalogueImportPreview
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, commandKey).Error; err != nil {
			return err
		}
		var err error
		receipt, err = cataloguePreviewPrior(tx, p, outlet, batch, id, hash)
		if err != nil || receipt != nil {
			return err
		}
		origin, saved, err = cataloguePreviewSource(tx, p, outlet, batch, input, false)
		return err
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	if receipt != nil {
		respond.OK(c, *receipt)
		return
	}
	if h.files == nil {
		catalogueImportError(c, errCatalogueImportUnavailable)
		return
	}
	scope, err := catalogueSourceScope(origin, saved)
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	content, err := h.files.ReadReleased(c.Request.Context(), scope, *saved.ReleasedGeneration)
	if err != nil || content.Generation != *saved.ReleasedGeneration || content.SHA256 != origin.SHA256 || content.Size != origin.Size {
		catalogueImportError(c, errCatalogueImportUnavailable)
		return
	}
	var source catalogueimport.Source
	if origin.ContentType == "text/csv" {
		source, err = catalogueimport.ParseCSV(content.Bytes)
	} else {
		source, err = catalogueimport.ParseXLSX(content.Bytes, input.SheetName)
	}
	if err != nil {
		catalogueImportError(c, errCatalogueImportUnavailable)
		return
	}
	bindings := make([]catalogueimport.ColumnBinding, len(input.Columns))
	for i, binding := range input.Columns {
		bindings[i] = catalogueimport.ColumnBinding{Header: binding.Header, Field: binding.Field}
	}
	staged, err := catalogueimport.StageSource(source, bindings)
	if err != nil {
		respond.Error(c, 400, "invalid_catalogue_mapping", "Choose source columns for a valid local-code mapping.")
		return
	}
	if staged.SourceSHA256 != origin.SHA256 || staged.SheetName != input.SheetName {
		catalogueImportError(c, errCatalogueImportUnavailable)
		return
	}
	if !authn.Refresh(c) || !authz.Refresh(c, PermCatalogueWrite) {
		return
	}
	created := false
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, commandKey).Error; err != nil {
			return err
		}
		receipt, err = cataloguePreviewPrior(tx, p, outlet, batch, id, hash)
		if err != nil || receipt != nil {
			return err
		}
		currentOrigin, current, err := cataloguePreviewSource(tx, p, outlet, batch, input, true)
		if err != nil {
			return err
		}
		if currentOrigin.SHA256 != origin.SHA256 || current.SourceGeneration == nil || *current.SourceGeneration != *saved.SourceGeneration || *current.ReleasedGeneration != *saved.ReleasedGeneration {
			return errCatalogueImportConflict
		}
		var now time.Time
		if err := tx.Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
			return err
		}
		rows, blocking, err := cataloguePreviewRows(p, outlet, id, now, staged)
		if err != nil {
			return err
		}
		receipt = &CatalogueImportPreview{ID: id, BatchID: batch, OutletID: outlet, FileID: origin.FileID, ActorSubject: p.Subject, SourceVersion: input.SourceVersion, SourceSha256: origin.SHA256, ParserVersion: catalogueSourceInspectorVersion, StagingVersion: "catalogue-staging-v1", MappingSha256: staged.MappingSHA256, PreviewVersion: input.ExpectedPreviewVersion + 1, SheetName: input.SheetName, Columns: input.Columns, RowCount: len(rows), IgnoredBlankRows: staged.IgnoredBlankRows, BlockingRowCount: blocking, Status: "staged", CreatedAt: now.UTC().Format(time.RFC3339Nano)}
		snapshot, err := json.Marshal(receipt)
		if err != nil {
			return err
		}
		record := catalogueImportPreviewRecord{ID: id, TenantID: origin.TenantID, OutletID: outlet, BatchID: batch, FileID: origin.FileID, SourceVersion: input.SourceVersion, SourceGeneration: *current.SourceGeneration, ReleasedGeneration: *current.ReleasedGeneration, ExpectedPreviewVersion: input.ExpectedPreviewVersion, PreviewVersion: receipt.PreviewVersion, ActorSubject: p.Subject, RequestHash: hash, Snapshot: snapshot, CreatedAt: now}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		if len(rows) > 0 {
			if err := tx.CreateInBatches(rows, 100).Error; err != nil {
				return err
			}
		}
		created = true
		return nil
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	if created {
		c.JSON(201, *receipt)
	} else {
		respond.OK(c, *receipt)
	}
}

func cataloguePreviewRows(p authn.Principal, outlet, id uuid.UUID, at time.Time, staged catalogueimport.StagedSource) ([]catalogueImportPreviewRowRecord, int, error) {
	rows := make([]catalogueImportPreviewRowRecord, 0, len(staged.Rows))
	blocking := 0
	for _, row := range staged.Rows {
		rowID, err := uuid.NewV7()
		if err != nil {
			return nil, 0, err
		}
		view := CatalogueImportPreviewRow{ID: rowID, PreviewID: id, SourceRow: row.SourceRow, LocalCode: row.LocalCode, Fields: make([]CatalogueImportMappedCell, 0, len(row.Fields)), SourceIssues: make([]CatalogueImportSourceIssue, 0, len(row.Issues)), Concerns: make([]CatalogueImportRowConcern, 0, len(row.Concerns)), CreatedAt: at.UTC().Format(time.RFC3339Nano)}
		fields := make([]string, 0, len(row.Fields))
		for field := range row.Fields {
			fields = append(fields, field)
		}
		sort.Strings(fields)
		for _, field := range fields {
			cell := row.Fields[field]
			view.Fields = append(view.Fields, CatalogueImportMappedCell{Field: field, Kind: cell.Kind, Text: cell.Text})
		}
		for _, issue := range row.Issues {
			view.SourceIssues = append(view.SourceIssues, CatalogueImportSourceIssue{Code: issue.Code, Column: issue.Column})
		}
		for _, concern := range row.Concerns {
			view.Concerns = append(view.Concerns, CatalogueImportRowConcern{Code: concern.Code, Field: concern.Field})
		}
		if len(view.SourceIssues) > 0 || len(view.Concerns) > 0 {
			blocking++
		}
		snapshot, err := json.Marshal(view)
		if err != nil {
			return nil, 0, err
		}
		rows = append(rows, catalogueImportPreviewRowRecord{ID: rowID, TenantID: uuid.MustParse(p.TenantID), OutletID: outlet, PreviewID: id, ActorSubject: p.Subject, SourceRow: row.SourceRow, Snapshot: snapshot, CreatedAt: at})
	}
	return rows, blocking, nil
}

func (h *catalogueImportHandlers) getPreview(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, id, ok := cataloguePreviewIDs(c)
	if !ok {
		return
	}
	var receipt CatalogueImportPreview
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var record catalogueImportPreviewRecord
		if err := tx.Where("tenant_id=? AND outlet_id=? AND batch_id=? AND id=?", p.TenantID, outlet, batch, id).Take(&record).Error; err != nil {
			return err
		}
		if err := json.Unmarshal(record.Snapshot, &receipt); err != nil {
			return err
		}
		return auditCataloguePreviewRead(tx, p, id)
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	respond.OK(c, receipt)
}

func (h *catalogueImportHandlers) listPreviewRows(c *gin.Context, params pagination.Params) ([]catalogueImportPreviewPageRow, error) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return nil, nil
	}
	batch, id, ok := cataloguePreviewIDs(c)
	if !ok {
		return nil, nil
	}
	var out []catalogueImportPreviewPageRow
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var parent catalogueImportPreviewRecord
		if err := tx.Where("tenant_id=? AND outlet_id=? AND batch_id=? AND id=?", p.TenantID, outlet, batch, id).Take(&parent).Error; err != nil {
			return err
		}
		var rows []catalogueImportPreviewRowRecord
		if err := tenantdb.ApplyKeyset(tx.Where("tenant_id=? AND outlet_id=? AND preview_id=?", p.TenantID, outlet, id), params).Find(&rows).Error; err != nil {
			return err
		}
		out = make([]catalogueImportPreviewPageRow, len(rows))
		for i, row := range rows {
			if err := json.Unmarshal(row.Snapshot, &out[i].CatalogueImportPreviewRow); err != nil {
				return err
			}
			out[i].recordedAt = row.CreatedAt
		}
		return auditCataloguePreviewRead(tx, p, id)
	})
	if err != nil {
		catalogueImportError(c, err)
		return nil, nil
	}
	return out, nil
}
