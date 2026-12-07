package pharmacy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/stockproduct"
)

func catalogueSelectionPrior(tx *gorm.DB, p authn.Principal, outlet, row, command uuid.UUID, hash string) (*CatalogueImportSelection, error) {
	var record catalogueSelectionRecord
	err := tx.Select(catalogueSelectionColumns).Where("tenant_id=? AND outlet_id=? AND id=? AND actor_subject=?", p.TenantID, outlet, command, p.Subject).Take(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if record.RowID != row || record.RequestHash != hash {
		return nil, errCatalogueImportConflict
	}
	receipt, err := catalogueSelectionReceipt(record)
	if err != nil {
		return nil, err
	}
	if err := auditCatalogueSelectionRead(tx, p, row); err != nil {
		return nil, err
	}
	return receipt, nil
}

func catalogueSelectionAdmission(tx *gorm.DB, p authn.Principal, outlet, pharmacy, batch, preview, row uuid.UUID, input CatalogueImportSelectionInput) (string, string, error) {
	var parent catalogueImportPreviewRecord
	if err := tx.Where("tenant_id=? AND outlet_id=? AND batch_id=? AND id=? AND actor_subject=?", p.TenantID, outlet, batch, preview, p.Subject).Take(&parent).Error; err != nil {
		return "", "", err
	}
	var view CatalogueImportPreview
	if err := json.Unmarshal(parent.Snapshot, &view); err != nil {
		return "", "", errCatalogueImportUnavailable
	}
	if input.PreviewVersion != parent.PreviewVersion {
		return "", "", errCatalogueImportConflict
	}
	check := CatalogueImportPreviewInput{SourceVersion: parent.SourceVersion, ExpectedPreviewVersion: parent.PreviewVersion, SheetName: view.SheetName, Columns: view.Columns, MappingProfile: view.MappingProfile}
	origin, state, err := cataloguePreviewSource(tx, p, outlet, pharmacy, batch, check, true)
	if err != nil {
		return "", "", err
	}
	if state.SourceGeneration == nil || state.ReleasedGeneration == nil || *state.SourceGeneration != parent.SourceGeneration || *state.ReleasedGeneration != parent.ReleasedGeneration {
		return "", "", errCatalogueImportConflict
	}
	var original catalogueImportPreviewRowRecord
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("tenant_id=? AND outlet_id=? AND id=? AND preview_id=? AND actor_subject=?", p.TenantID, outlet, row, preview, p.Subject).Take(&original).Error; err != nil {
		return "", "", err
	}
	var latest int64
	if err := tx.Model(&catalogueSelectionRecord{}).Select("COALESCE(max(version),0)").Where("tenant_id=? AND outlet_id=? AND row_id=?", p.TenantID, outlet, row).Scan(&latest).Error; err != nil {
		return "", "", err
	}
	if latest != input.ExpectedVersion {
		return "", "", errCatalogueImportConflict
	}
	var fingerprint string
	err = tx.Table("pharmacy_catalogue_import_preview_rows").Select("encode(sha256(convert_to(snapshot::text,'UTF8')),'hex')").Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, row).Scan(&fingerprint).Error
	return fingerprint, origin.SHA256, err
}

func (h *catalogueImportHandlers) putSelection(c *gin.Context) {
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
		respond.Error(c, 400, "invalid_query", "Selection commands do not accept selectors.")
		return
	}
	if err := h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		return catalogueSelectionParent(tx, p, outlet, batch, preview, row)
	}); err != nil {
		catalogueImportError(c, err)
		return
	}
	var input CatalogueImportSelectionInput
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
	key := "catalogue-selection:" + p.TenantID + ":" + outlet.String() + ":" + command.String()
	var receipt *CatalogueImportSelection
	needsMappingRead := false
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", key).Error; err != nil {
			return err
		}
		if err := catalogueSelectionParent(tx, p, outlet, batch, preview, row); err != nil {
			return err
		}
		var err error
		receipt, err = catalogueSelectionPrior(tx, p, outlet, row, command, hash)
		if err != nil || receipt != nil {
			return err
		}
		var parent catalogueImportPreviewRecord
		if err := tx.Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, preview).Take(&parent).Error; err != nil {
			return err
		}
		var view CatalogueImportPreview
		if err := json.Unmarshal(parent.Snapshot, &view); err != nil {
			return errCatalogueImportUnavailable
		}
		if parent.PreviewVersion != input.PreviewVersion {
			return errCatalogueImportConflict
		}
		needsMappingRead = view.MappingProfile != nil
		return nil
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	if receipt != nil {
		respond.OK(c, receipt)
		return
	}
	refresh := func() bool {
		return authn.Refresh(c) && authz.Refresh(c, PermCatalogueWrite) && (!needsMappingRead || authz.Refresh(c, PermCatalogueRead))
	}
	if !refresh() {
		return
	}
	if h.drugCatalogue == nil {
		drugCatalogueError(c, stockproduct.ErrUnavailable)
		return
	}
	created, admitted := false, true
	err = h.drugCatalogue.WithCatalogueProduct(c.Request.Context(), input.VersionID, func(ctx context.Context, source stockproduct.CatalogueProduct) error {
		if source.VersionID != input.VersionID || source.FormulationVersionID != input.FormulationVersionID {
			return stockproduct.ErrIneligible
		}
		if !refresh() {
			admitted = false
			return errCatalogueImportUnavailable
		}
		return h.transaction(ctx, p, outlet, true, func(tx *gorm.DB) error {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", key).Error; err != nil {
				return err
			}
			if err := catalogueSelectionParent(tx, p, outlet, batch, preview, row); err != nil {
				return err
			}
			var err error
			receipt, err = catalogueSelectionPrior(tx, p, outlet, row, command, hash)
			if err != nil || receipt != nil {
				return err
			}
			rowHash, uploadHash, err := catalogueSelectionAdmission(tx, p, outlet, currentPharmacy(ctx), batch, preview, row, input)
			if err != nil {
				return err
			}
			var now time.Time
			if err := tx.Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
				return err
			}
			receipt = &CatalogueImportSelection{ID: command, TenantID: uuid.MustParse(p.TenantID), OutletID: outlet, BatchID: batch, PreviewID: preview, RowID: row, ActorSubject: p.Subject, Version: input.ExpectedVersion + 1, RowSha256: rowHash, UploadSha256: uploadHash, State: "proposed", Input: input, Source: source, CreatedAt: now.UTC()}
			snapshot, err := json.Marshal(receipt)
			if err != nil {
				return err
			}
			record := catalogueSelectionRecord{ID: command, TenantID: receipt.TenantID, OutletID: outlet, RowID: row, ActorSubject: p.Subject, ExpectedVersion: input.ExpectedVersion, Version: receipt.Version, PreviewVersion: input.PreviewVersion, RequestHash: hash, Snapshot: snapshot, CreatedAt: now}
			if err := tx.Create(&record).Error; err != nil {
				return err
			}
			created = true
			return nil
		})
	})
	if !admitted {
		return
	}
	if err != nil {
		originalError := err
		if !refresh() {
			return
		}
		// A concurrent identical command may have committed before source withdrawal.
		receipt = nil
		err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
			if err := catalogueSelectionParent(tx, p, outlet, batch, preview, row); err != nil {
				return err
			}
			var err error
			receipt, err = catalogueSelectionPrior(tx, p, outlet, row, command, hash)
			return err
		})
		if err == nil && receipt == nil {
			err = originalError
		}
		if err != nil {
			if errors.Is(err, stockproduct.ErrIneligible) || errors.Is(err, stockproduct.ErrUnavailable) {
				drugCatalogueError(c, err)
			} else {
				catalogueImportError(c, err)
			}
			return
		}
		created = false
	}
	if created {
		respond.Created(c, receipt)
	} else {
		respond.OK(c, receipt)
	}
}
