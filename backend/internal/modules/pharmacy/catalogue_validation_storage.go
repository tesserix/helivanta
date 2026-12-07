package pharmacy

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
)

type catalogueValidationChunkRecord struct {
	ID, TenantID, OutletID, ValidationID, PreviewID                          uuid.UUID
	ActorSubject                                                             string
	StartOffset, RowCount, MatchedRowCount, ReviewRowCount, RejectedRowCount int
	RequestHash, ProposalSha256                                              string
	Snapshot                                                                 json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                                                time.Time       `gorm:"autoCreateTime:false"`
}

func (catalogueValidationChunkRecord) TableName() string {
	return "pharmacy_catalogue_import_validation_chunks"
}

type catalogueValidationRowRecord struct {
	ID, TenantID, OutletID, ValidationID, ChunkID, PreviewID uuid.UUID
	ActorSubject                                             string
	Ordinal                                                  int
	Snapshot                                                 json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                                time.Time       `gorm:"autoCreateTime:false"`
	CursorAt                                                 time.Time       `gorm:"->;-:migration"`
}

func (catalogueValidationRowRecord) TableName() string {
	return "pharmacy_catalogue_import_validation_rows"
}

type catalogueValidationRaw struct {
	ID       uuid.UUID
	Snapshot json.RawMessage
	RowHash  string
}

func (i *CatalogueValidationChunkInput) UnmarshalJSON(data []byte) error {
	if err := cataloguePreviewObject(data, "expected_offset"); err != nil {
		return err
	}
	type plain CatalogueValidationChunkInput
	var v plain
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	if v.ExpectedOffset < 0 || v.ExpectedOffset > 9999 {
		return errors.New("invalid validation offset")
	}
	*i = CatalogueValidationChunkInput(v)
	return nil
}

func catalogueValidationResource(c *gin.Context) (uuid.UUID, uuid.UUID, uuid.UUID, bool) {
	batch, preview, ok := cataloguePreviewIDs(c)
	if !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	id, err := catalogueTemplateID(c.Param("validation"))
	if err != nil {
		respond.NotFound(c, "catalogue validation")
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	return batch, preview, id, true
}

func catalogueChunkID(c *gin.Context) (uuid.UUID, bool) {
	id, err := catalogueTemplateID(c.Param("command"))
	if err != nil {
		respond.NotFound(c, "catalogue validation chunk")
		return uuid.Nil, false
	}
	return id, true
}

func loadCatalogueValidation(tx *gorm.DB, p authn.Principal, outlet, batch, preview, id uuid.UUID, lock bool) (catalogueValidationRecord, CatalogueImportValidation, CatalogueImportPreview, error) {
	var receipt CatalogueImportValidation
	var row catalogueValidationRecord
	_, parent, err := catalogueValidationParent(tx, p, outlet, batch, preview)
	if err != nil {
		return row, receipt, parent, err
	}
	query := tx.Where("tenant_id=? AND outlet_id=? AND preview_id=? AND id=? AND actor_subject=?", p.TenantID, outlet, preview, id, p.Subject)
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := query.Take(&row).Error; err != nil {
		return row, receipt, parent, err
	}
	if err := json.Unmarshal(row.Snapshot, &receipt); err != nil {
		return row, receipt, parent, errCatalogueImportUnavailable
	}
	return row, receipt, parent, nil
}

func catalogueProposalFingerprint(tx *gorm.DB, p authn.Principal, outlet, preview uuid.UUID) (string, error) {
	var hash string
	err := tx.Raw("SELECT pharmacy_catalogue_validation_proposals(?,?,?)", p.TenantID, outlet, preview).Scan(&hash).Error
	return hash, err
}

func catalogueChunkAudit(tx *gorm.DB, p authn.Principal, id uuid.UUID, action string) error {
	return tx.Exec("INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,?,'pharmacy_catalogue_import_validation_chunks',?)", p.TenantID, p.Subject, action, id).Error
}

func catalogueChunkPrior(tx *gorm.DB, p authn.Principal, outlet, validation, id uuid.UUID, hash string) (*CatalogueValidationChunk, error) {
	var row catalogueValidationChunkRecord
	err := tx.Where("tenant_id=? AND outlet_id=? AND id=? AND actor_subject=?", p.TenantID, outlet, id, p.Subject).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if row.ValidationID != validation || row.RequestHash != hash {
		return nil, errCatalogueImportConflict
	}
	var receipt CatalogueValidationChunk
	if err := json.Unmarshal(row.Snapshot, &receipt); err != nil {
		return nil, errCatalogueImportUnavailable
	}
	if err := catalogueChunkAudit(tx, p, id, "catalogue_validation_chunk_read"); err != nil {
		return nil, err
	}
	return &receipt, nil
}

func catalogueChunkState(tx *gorm.DB, p authn.Principal, outlet, validation uuid.UUID) (CatalogueValidationProgress, *CatalogueValidationChunk, error) {
	var state CatalogueValidationProgress
	state.ValidatorVersion = catalogueIdentityVersion
	var counts struct{ ProcessedRowCount, MatchedRowCount, ReviewRowCount, RejectedRowCount int }
	err := tx.Model(&catalogueValidationChunkRecord{}).Select("COALESCE(sum(row_count),0) AS processed_row_count,COALESCE(sum(matched_row_count),0) AS matched_row_count,COALESCE(sum(review_row_count),0) AS review_row_count,COALESCE(sum(rejected_row_count),0) AS rejected_row_count").Where("tenant_id=? AND outlet_id=? AND validation_id=?", p.TenantID, outlet, validation).Scan(&counts).Error
	if err != nil {
		return state, nil, err
	}
	state.ProcessedRowCount = counts.ProcessedRowCount
	state.MatchedRowCount = counts.MatchedRowCount
	state.ReviewRowCount = counts.ReviewRowCount
	state.RejectedRowCount = counts.RejectedRowCount
	var first catalogueValidationChunkRecord
	err = tx.Where("tenant_id=? AND outlet_id=? AND validation_id=?", p.TenantID, outlet, validation).Order("start_offset").Take(&first).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return state, nil, nil
	}
	if err != nil {
		return state, nil, err
	}
	var receipt CatalogueValidationChunk
	if err := json.Unmarshal(first.Snapshot, &receipt); err != nil {
		return state, nil, errCatalogueImportUnavailable
	}
	state.ValidatorVersion = receipt.ValidatorVersion
	return state, &receipt, nil
}

func catalogueValidationFresh(tx *gorm.DB, p authn.Principal, outlet, pharmacy, batch, preview uuid.UUID, record catalogueValidationRecord, parent CatalogueImportPreview) error {
	input := CatalogueImportPreviewInput{SourceVersion: parent.SourceVersion, ExpectedPreviewVersion: parent.PreviewVersion, SheetName: parent.SheetName, Columns: parent.Columns, MappingProfile: parent.MappingProfile}
	if _, _, err := cataloguePreviewSource(tx, p, outlet, pharmacy, batch, input, true); err != nil {
		return err
	}
	var latest int64
	if err := tx.Model(&catalogueValidationRecord{}).Select("max(version)").Where("tenant_id=? AND outlet_id=? AND preview_id=?", p.TenantID, outlet, preview).Scan(&latest).Error; err != nil {
		return err
	}
	if latest != record.Version || record.PreviewVersion != parent.PreviewVersion {
		return errCatalogueImportConflict
	}
	return nil
}
