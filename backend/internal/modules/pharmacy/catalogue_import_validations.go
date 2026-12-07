package pharmacy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
)

type catalogueValidationRecord struct {
	ID, TenantID, OutletID, PreviewID        uuid.UUID
	ActorSubject                             string
	ExpectedVersion, Version, PreviewVersion int64
	RequestHash                              string
	Snapshot                                 json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                time.Time       `gorm:"autoCreateTime:false"`
}

func (catalogueValidationRecord) TableName() string { return "pharmacy_catalogue_import_validations" }

func catalogueValidationIDs(c *gin.Context) (uuid.UUID, uuid.UUID, uuid.UUID, bool) {
	batch, preview, ok := cataloguePreviewIDs(c)
	if !ok {
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	command, err := catalogueTemplateID(c.Param("validation"))
	if err != nil {
		respond.NotFound(c, "catalogue validation")
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	if c.Request.URL.RawQuery != "" {
		respond.Error(c, 400, "invalid_query", "Validation commands do not accept selectors.")
		return uuid.Nil, uuid.Nil, uuid.Nil, false
	}
	return batch, preview, command, true
}

func catalogueValidationParent(tx *gorm.DB, p authn.Principal, outlet, batch, preview uuid.UUID) (catalogueImportPreviewRecord, CatalogueImportPreview, error) {
	var parent catalogueImportPreviewRecord
	var view CatalogueImportPreview
	if err := tx.Where("tenant_id=? AND outlet_id=? AND batch_id=? AND id=? AND actor_subject=?", p.TenantID, outlet, batch, preview, p.Subject).Take(&parent).Error; err != nil {
		return parent, view, err
	}
	if err := json.Unmarshal(parent.Snapshot, &view); err != nil {
		return parent, view, errCatalogueImportUnavailable
	}
	return parent, view, nil
}

func auditCatalogueValidationRead(tx *gorm.DB, p authn.Principal, id uuid.UUID) error {
	return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'catalogue_import_validation_read','pharmacy_catalogue_import_validations',?)`, p.TenantID, p.Subject, id).Error
}

func catalogueValidationPrior(tx *gorm.DB, p authn.Principal, outlet, preview, command uuid.UUID, hash string) (*CatalogueImportValidation, error) {
	var record catalogueValidationRecord
	err := tx.Where("tenant_id=? AND outlet_id=? AND id=? AND actor_subject=?", p.TenantID, outlet, command, p.Subject).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if record.PreviewID != preview || record.RequestHash != hash {
		return nil, errCatalogueImportConflict
	}
	var receipt CatalogueImportValidation
	if err := json.Unmarshal(record.Snapshot, &receipt); err != nil {
		return nil, errCatalogueImportUnavailable
	}
	if err := auditCatalogueValidationRead(tx, p, command); err != nil {
		return nil, err
	}
	return &receipt, nil
}

func (h *catalogueImportHandlers) putValidation(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, preview, command, ok := catalogueValidationIDs(c)
	if !ok {
		return
	}
	var view CatalogueImportPreview
	if err := h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		_, v, err := catalogueValidationParent(tx, p, outlet, batch, preview)
		view = v
		return err
	}); err != nil {
		catalogueImportError(c, err)
		return
	}
	var input CatalogueImportValidationInput
	if !decodeCatalogueWithin(c, &input, 4096) {
		return
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	key := "catalogue-validation:" + p.TenantID + ":" + outlet.String() + ":" + command.String()
	var receipt *CatalogueImportValidation
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", key).Error; err != nil {
			return err
		}
		var err error
		receipt, err = catalogueValidationPrior(tx, p, outlet, preview, command, hash)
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
	if !authn.Refresh(c) || !authz.Refresh(c, PermCatalogueWrite) || (view.MappingProfile != nil && !authz.Refresh(c, PermCatalogueRead)) {
		return
	}
	created := false
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", key).Error; err != nil {
			return err
		}
		var err error
		receipt, err = catalogueValidationPrior(tx, p, outlet, preview, command, hash)
		if err != nil || receipt != nil {
			return err
		}
		parent, currentView, err := catalogueValidationParent(tx, p, outlet, batch, preview)
		if err != nil {
			return err
		}
		if parent.PreviewVersion != input.PreviewVersion {
			return errCatalogueImportConflict
		}
		check := CatalogueImportPreviewInput{SourceVersion: parent.SourceVersion, ExpectedPreviewVersion: parent.PreviewVersion, SheetName: currentView.SheetName, Columns: currentView.Columns, MappingProfile: currentView.MappingProfile}
		_, source, err := cataloguePreviewSource(tx, p, outlet, currentPharmacy(c.Request.Context()), batch, check, true)
		if err != nil {
			return err
		}
		if source.SourceGeneration == nil || source.ReleasedGeneration == nil || *source.SourceGeneration != parent.SourceGeneration || *source.ReleasedGeneration != parent.ReleasedGeneration {
			return errCatalogueImportConflict
		}
		var latest int64
		if err := tx.Model(&catalogueValidationRecord{}).Select("COALESCE(max(version),0)").Where("tenant_id=? AND outlet_id=? AND preview_id=?", p.TenantID, outlet, preview).Scan(&latest).Error; err != nil {
			return err
		}
		if latest != input.ExpectedVersion {
			return errCatalogueImportConflict
		}
		var fingerprint string
		if err := tx.Model(&catalogueImportPreviewRecord{}).Select("encode(sha256(convert_to(snapshot::text,'UTF8')),'hex')").Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, preview).Scan(&fingerprint).Error; err != nil {
			return err
		}
		var now time.Time
		if err := tx.Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
			return err
		}
		receipt = &CatalogueImportValidation{ID: command, TenantID: uuid.MustParse(p.TenantID), OutletID: outlet, BatchID: batch, PreviewID: preview, ActorSubject: p.Subject, Version: input.ExpectedVersion + 1, PreviewSha256: fingerprint, UploadSha256: currentView.SourceSha256, RowCount: currentView.RowCount, State: "prepared", Input: input, CreatedAt: now.UTC().Format(time.RFC3339Nano)}
		snapshot, err := json.Marshal(receipt)
		if err != nil {
			return err
		}
		record := catalogueValidationRecord{ID: command, TenantID: receipt.TenantID, OutletID: outlet, PreviewID: preview, ActorSubject: p.Subject, ExpectedVersion: input.ExpectedVersion, Version: receipt.Version, PreviewVersion: input.PreviewVersion, RequestHash: hash, Snapshot: snapshot, CreatedAt: now}
		if err := tx.Create(&record).Error; err != nil {
			return err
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

func (h *catalogueImportHandlers) getValidation(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, preview, command, ok := catalogueValidationIDs(c)
	if !ok {
		return
	}
	var receipt CatalogueImportValidation
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		if _, _, err := catalogueValidationParent(tx, p, outlet, batch, preview); err != nil {
			return err
		}
		var record catalogueValidationRecord
		if err := tx.Where("tenant_id=? AND outlet_id=? AND preview_id=? AND id=? AND actor_subject=?", p.TenantID, outlet, preview, command, p.Subject).Take(&record).Error; err != nil {
			return err
		}
		if err := json.Unmarshal(record.Snapshot, &receipt); err != nil {
			return errCatalogueImportUnavailable
		}
		return auditCatalogueValidationRead(tx, p, command)
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	respond.OK(c, receipt)
}
