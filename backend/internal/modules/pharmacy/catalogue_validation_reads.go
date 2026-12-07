package pharmacy

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

func (h *catalogueImportHandlers) getValidationChunk(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, preview, validation, ok := catalogueValidationIDs(c)
	if !ok {
		return
	}
	command, ok := catalogueChunkID(c)
	if !ok {
		return
	}
	var receipt CatalogueValidationChunk
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		if _, _, _, err := loadCatalogueValidation(tx, p, outlet, batch, preview, validation, false); err != nil {
			return err
		}
		var row catalogueValidationChunkRecord
		if err := tx.Where("tenant_id=? AND outlet_id=? AND validation_id=? AND id=? AND actor_subject=?", p.TenantID, outlet, validation, command, p.Subject).Take(&row).Error; err != nil {
			return err
		}
		if err := json.Unmarshal(row.Snapshot, &receipt); err != nil {
			return errCatalogueImportUnavailable
		}
		return catalogueChunkAudit(tx, p, command, "catalogue_validation_chunk_read")
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	respond.OK(c, receipt)
}

func validationProgressMetadata(state CatalogueValidationProgress, manifest CatalogueImportValidation, parent CatalogueImportPreview) CatalogueValidationProgress {
	state.ValidationID = manifest.ID
	state.PreviewID = manifest.PreviewID
	state.BatchID = manifest.BatchID
	state.OutletID = manifest.OutletID
	state.RowCount = manifest.RowCount
	state.IgnoredBlankRows = parent.IgnoredBlankRows
	state.ValidatorVersion = catalogueIdentityVersion
	state.ProcessingComplete = manifest.RowCount > 0 && state.ProcessedRowCount == manifest.RowCount
	switch {
	case manifest.RowCount == 0:
		state.State = "empty"
	case state.ProcessedRowCount == 0:
		state.State = "prepared"
	case state.ProcessingComplete:
		state.State = "review_required"
	default:
		state.State = "processing"
	}
	return state
}

func (h *catalogueImportHandlers) getValidationProgress(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, preview, validation, ok := catalogueValidationIDs(c)
	if !ok {
		return
	}
	var state CatalogueValidationProgress
	var first *CatalogueValidationChunk
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		_, manifest, parent, err := loadCatalogueValidation(tx, p, outlet, batch, preview, validation, false)
		if err != nil {
			return err
		}
		state, first, err = catalogueChunkState(tx, p, outlet, validation)
		if err != nil {
			return err
		}
		state = validationProgressMetadata(state, manifest, parent)
		if first == nil {
			return catalogueChunkAudit(tx, p, validation, "catalogue_validation_progress_read")
		}
		return nil
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	if first == nil {
		respond.OK(c, state)
		return
	}
	source, ok := h.drugCatalogue.(stockproduct.CatalogueSnapshotSource)
	if !ok {
		catalogueImportError(c, errCatalogueImportUnavailable)
		return
	}
	err = source.WithCatalogueSnapshot(c.Request.Context(), nil, func(frame context.Context, current stockproduct.CatalogueSnapshot, _ []stockproduct.CatalogueSearchResult) error {
		if !authn.Refresh(c) || !authz.Refresh(c, PermCatalogueRead) {
			return errCatalogueImportUnavailable
		}
		return h.transaction(frame, p, outlet, false, func(tx *gorm.DB) error {
			record, manifest, parent, err := loadCatalogueValidation(tx, p, outlet, batch, preview, validation, false)
			if err != nil {
				return err
			}
			state, first, err = catalogueChunkState(tx, p, outlet, validation)
			if err != nil {
				return err
			}
			state = validationProgressMetadata(state, manifest, parent)
			if first == nil {
				return errCatalogueImportUnavailable
			}
			state.SourceSnapshot = &first.SourceSnapshot
			fingerprint, err := catalogueProposalFingerprint(tx, p, outlet, preview)
			if err != nil {
				return err
			}
			if first.SourceSnapshot != current {
				state.State = "source_changed"
			}
			if first.ProposalSha256 != fingerprint || first.ValidatorVersion != catalogueIdentityVersion {
				state.State = "input_changed"
			}
			err = catalogueValidationFresh(tx, p, outlet, currentPharmacy(c.Request.Context()), batch, preview, record, parent)
			if errors.Is(err, errCatalogueImportConflict) {
				state.State = "input_changed"
			} else if err != nil {
				return err
			}
			return catalogueChunkAudit(tx, p, validation, "catalogue_validation_progress_read")
		})
	})
	if c.IsAborted() {
		return
	}
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	respond.OK(c, state)
}

type catalogueValidationPageRow struct {
	CatalogueValidationRowResult
	cursorAt time.Time
}

func (r catalogueValidationPageRow) PageKey() (time.Time, uuid.UUID) { return r.cursorAt, r.RowID }

// The timestamp-shaped cursor encodes a bounded ordinal, not an event time.
// This lets the existing sealed resource cursor retain ascending source order.
const catalogueValidationPosition = "(timestamp '2000-01-01'-ordinal*interval '1 microsecond') AT TIME ZONE 'UTC'"

func (h *catalogueImportHandlers) listValidationRows(c *gin.Context, params pagination.Params) ([]catalogueValidationPageRow, error) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return nil, nil
	}
	batch, preview, validation, ok := catalogueValidationResource(c)
	if !ok {
		return nil, nil
	}
	for key := range c.Request.URL.Query() {
		if key != "limit" && key != "cursor" {
			respond.Error(c, 400, "invalid_query", "Validation rows accept only page controls.")
			return nil, nil
		}
	}
	var out []catalogueValidationPageRow
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		if _, _, _, err := loadCatalogueValidation(tx, p, outlet, batch, preview, validation, false); err != nil {
			return err
		}
		scoped := tx.Model(&catalogueValidationRowRecord{}).Select("*,"+catalogueValidationPosition+" AS cursor_at").Where("tenant_id=? AND outlet_id=? AND validation_id=? AND actor_subject=?", p.TenantID, outlet, validation, p.Subject)
		query := tx.Table("(?) AS positioned", scoped)
		var rows []catalogueValidationRowRecord
		if err := tenantdb.ApplyOrderedKeyset(query, params, tenantdb.Keyset{Column: "cursor_at", Direction: pagination.NewestFirst}).Find(&rows).Error; err != nil {
			return err
		}
		out = make([]catalogueValidationPageRow, len(rows))
		for i, row := range rows {
			if err := json.Unmarshal(row.Snapshot, &out[i].CatalogueValidationRowResult); err != nil {
				return errCatalogueImportUnavailable
			}
			out[i].cursorAt = row.CursorAt
		}
		return catalogueChunkAudit(tx, p, validation, "catalogue_validation_rows_read")
	})
	if err != nil {
		catalogueImportError(c, err)
		return nil, nil
	}
	return out, nil
}
