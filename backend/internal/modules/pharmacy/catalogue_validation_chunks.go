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

	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/stockproduct"
)

type catalogueChunkWork struct {
	manifest     CatalogueImportValidation
	parent       CatalogueImportPreview
	rows         []catalogueValidationWork
	queries      []stockproduct.CatalogueSearch
	queryRows    []int
	proposalHash string
}

func loadCatalogueChunkWork(tx *gorm.DB, p authn.Principal, outlet, batch, preview, validation uuid.UUID, input CatalogueValidationChunkInput) (catalogueChunkWork, error) {
	var work catalogueChunkWork
	_, manifest, parent, err := loadCatalogueValidation(tx, p, outlet, batch, preview, validation, false)
	if err != nil {
		return work, err
	}
	work.manifest = manifest
	work.parent = parent
	state, _, err := catalogueChunkState(tx, p, outlet, validation)
	if err != nil {
		return work, err
	}
	if state.ProcessedRowCount != input.ExpectedOffset || input.ExpectedOffset >= manifest.RowCount {
		return work, errCatalogueImportConflict
	}
	work.proposalHash, err = catalogueProposalFingerprint(tx, p, outlet, preview)
	if err != nil {
		return work, err
	}
	var raw []catalogueValidationRaw
	err = tx.Table("pharmacy_catalogue_import_preview_rows").Select("id,snapshot,encode(sha256(convert_to(snapshot::text,'UTF8')),'hex') AS row_hash").Where("tenant_id=? AND outlet_id=? AND preview_id=?", p.TenantID, outlet, preview).Order("source_row").Offset(input.ExpectedOffset).Limit(100).Find(&raw).Error
	if err != nil {
		return work, err
	}
	expected := min(100, manifest.RowCount-input.ExpectedOffset)
	if len(raw) != expected {
		return work, errCatalogueImportUnavailable
	}
	ids := make([]uuid.UUID, len(raw))
	for i, row := range raw {
		ids[i] = row.ID
	}
	var selections []catalogueSelectionRecord
	if err := tx.Select("DISTINCT ON(row_id) "+catalogueSelectionColumns).Where("tenant_id=? AND outlet_id=? AND row_id IN ? AND actor_subject=?", p.TenantID, outlet, ids, p.Subject).Order("row_id,version DESC").Find(&selections).Error; err != nil {
		return work, err
	}
	proposals := make(map[uuid.UUID]*CatalogueImportSelection, len(selections))
	for _, selection := range selections {
		var view CatalogueImportSelection
		if err := json.Unmarshal(selection.Snapshot, &view); err != nil {
			return work, errCatalogueImportUnavailable
		}
		proposals[selection.RowID] = &view
	}
	for _, row := range raw {
		var view CatalogueImportPreviewRow
		if err := json.Unmarshal(row.Snapshot, &view); err != nil {
			return work, errCatalogueImportUnavailable
		}
		next, err := prepareValidationWork(view, row.RowHash, manifest.UploadSha256, parent.Columns)
		if err != nil {
			return work, errCatalogueImportUnavailable
		}
		next.proposal = proposals[row.ID]
		if next.proposal != nil {
			next.row.ProposalVersion = next.proposal.Version
		}
		if next.query != nil {
			work.queryRows = append(work.queryRows, len(work.rows))
			work.queries = append(work.queries, *next.query)
		}
		work.rows = append(work.rows, next)
	}
	return work, nil
}

func resolveCatalogueChunk(ctx context.Context, source stockproduct.CatalogueSnapshotSource, work catalogueChunkWork, results []stockproduct.CatalogueSearchResult) ([]CatalogueValidationRowResult, error) {
	if len(results) != len(work.queryRows) {
		return nil, errCatalogueImportUnavailable
	}
	byRow := make(map[int]*stockproduct.CatalogueSearchResult, len(results))
	for i, row := range work.queryRows {
		byRow[row] = &results[i]
	}
	current := make(map[uuid.UUID]*stockproduct.CatalogueProduct)
	for _, row := range work.rows {
		if row.proposal == nil || row.row.Status == "invalid" {
			continue
		}
		id := row.proposal.Source.VersionID
		if _, ok := current[id]; ok {
			continue
		}
		current[id] = nil
		err := source.WithCatalogueProducts(ctx, []uuid.UUID{id}, func(_ context.Context, rows []stockproduct.CatalogueProduct) error {
			if len(rows) != 1 {
				return errCatalogueImportUnavailable
			}
			current[id] = &rows[0]
			return nil
		})
		if err != nil && !errors.Is(err, stockproduct.ErrIneligible) {
			return nil, errCatalogueImportUnavailable
		}
	}
	out := make([]CatalogueValidationRowResult, len(work.rows))
	for i, row := range work.rows {
		var proposed *stockproduct.CatalogueProduct
		if row.proposal != nil {
			proposed = current[row.proposal.Source.VersionID]
		}
		out[i] = resolveValidationWork(row, byRow[i], proposed)
	}
	return out, nil
}

func (h *catalogueImportHandlers) putValidationChunk(c *gin.Context) {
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
	var input CatalogueValidationChunkInput
	if !decodeCatalogueWithin(c, &input, 4096) {
		return
	}
	if !authn.Refresh(c) || !authz.Refresh(c, PermCatalogueRead) || !authz.Refresh(c, PermCatalogueWrite) {
		return
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	sum := sha256.Sum256(encoded)
	hash := hex.EncodeToString(sum[:])
	key := "catalogue-validation-chunk:" + p.TenantID + ":" + outlet.String() + ":" + command.String()
	var receipt *CatalogueValidationChunk
	var work catalogueChunkWork
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		if _, _, _, err := loadCatalogueValidation(tx, p, outlet, batch, preview, validation, false); err != nil {
			return err
		}
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", key).Error; err != nil {
			return err
		}
		var err error
		receipt, err = catalogueChunkPrior(tx, p, outlet, validation, command, hash)
		if err != nil || receipt != nil {
			return err
		}
		work, err = loadCatalogueChunkWork(tx, p, outlet, batch, preview, validation, input)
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
	source, ok := h.drugCatalogue.(stockproduct.CatalogueSnapshotSource)
	if !ok {
		catalogueImportError(c, errCatalogueImportUnavailable)
		return
	}
	created := false
	err = source.WithCatalogueSnapshot(c.Request.Context(), work.queries, func(frame context.Context, stamp stockproduct.CatalogueSnapshot, results []stockproduct.CatalogueSearchResult) error {
		outcomes, err := resolveCatalogueChunk(frame, source, work, results)
		if err != nil {
			return err
		}
		if !authn.Refresh(c) || !authz.Refresh(c, PermCatalogueRead) || !authz.Refresh(c, PermCatalogueWrite) {
			return errCatalogueImportUnavailable
		}
		return h.transaction(frame, p, outlet, true, func(tx *gorm.DB) error {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", key).Error; err != nil {
				return err
			}
			var err error
			receipt, err = catalogueChunkPrior(tx, p, outlet, validation, command, hash)
			if err != nil || receipt != nil {
				return err
			}
			record, manifest, parent, err := loadCatalogueValidation(tx, p, outlet, batch, preview, validation, true)
			if err != nil {
				return err
			}
			if err := catalogueValidationFresh(tx, p, outlet, currentPharmacy(c.Request.Context()), batch, preview, record, parent); err != nil {
				return err
			}
			state, first, err := catalogueChunkState(tx, p, outlet, validation)
			if err != nil {
				return err
			}
			if state.ProcessedRowCount != input.ExpectedOffset || input.ExpectedOffset >= manifest.RowCount {
				return errCatalogueImportConflict
			}
			proposalHash, err := catalogueProposalFingerprint(tx, p, outlet, preview)
			if err != nil {
				return err
			}
			if proposalHash != work.proposalHash || (first != nil && (first.SourceSnapshot != stamp || first.ProposalSha256 != proposalHash || first.ValidatorVersion != catalogueIdentityVersion)) {
				return errCatalogueImportConflict
			}
			var now time.Time
			if err := tx.Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
				return err
			}
			receipt = &CatalogueValidationChunk{ID: command, TenantID: uuid.MustParse(p.TenantID), OutletID: outlet, BatchID: batch, PreviewID: preview, ValidationID: validation, ActorSubject: p.Subject, Input: input, StartOffset: input.ExpectedOffset, NextOffset: input.ExpectedOffset + len(outcomes), RowCount: len(outcomes), ValidatorVersion: catalogueIdentityVersion, ProposalSha256: proposalHash, SourceSnapshot: stamp, Rows: outcomes, CreatedAt: now.UTC()}
			for _, row := range outcomes {
				switch row.Status {
				case "matched":
					receipt.MatchedRowCount++
				case "invalid":
					receipt.RejectedRowCount++
				default:
					receipt.ReviewRowCount++
				}
			}
			snapshot, err := json.Marshal(receipt)
			if err != nil {
				return err
			}
			stored := catalogueValidationChunkRecord{ID: command, TenantID: receipt.TenantID, OutletID: outlet, ValidationID: validation, PreviewID: preview, ActorSubject: p.Subject, StartOffset: input.ExpectedOffset, RowCount: len(outcomes), MatchedRowCount: receipt.MatchedRowCount, ReviewRowCount: receipt.ReviewRowCount, RejectedRowCount: receipt.RejectedRowCount, RequestHash: hash, ProposalSha256: proposalHash, Snapshot: snapshot, CreatedAt: now}
			sourceStamp, err := json.Marshal(stamp)
			if err != nil {
				return err
			}
			if err := tx.Exec("SELECT set_config('app.pharmacy_catalogue_source_snapshot',?,true)", string(sourceStamp)).Error; err != nil {
				return err
			}
			if err := tx.Create(&stored).Error; err != nil {
				return err
			}
			rows := make([]catalogueValidationRowRecord, len(outcomes))
			for i, outcome := range outcomes {
				data, err := json.Marshal(outcome)
				if err != nil {
					return err
				}
				rows[i] = catalogueValidationRowRecord{ID: outcome.RowID, TenantID: receipt.TenantID, OutletID: outlet, ValidationID: validation, ChunkID: command, PreviewID: preview, ActorSubject: p.Subject, Ordinal: input.ExpectedOffset + i, Snapshot: data, CreatedAt: now}
			}
			if err := tx.CreateInBatches(rows, 100).Error; err != nil {
				return err
			}
			created = true
			return nil
		})
	})
	if c.IsAborted() {
		return
	}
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
