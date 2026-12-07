package pharmacy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/authn"
)

type catalogueImportBatch struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	OutletID     uuid.UUID
	FileID       uuid.UUID
	Filename     string
	ContentType  string
	Size         int64
	SHA256       string `gorm:"column:sha256"`
	ActorSubject string
	RequestHash  string
	Snapshot     json.RawMessage `gorm:"type:jsonb"`
	CreatedAt    time.Time       `gorm:"autoCreateTime:false"`
}

func (catalogueImportBatch) TableName() string { return "pharmacy_catalogue_import_batches" }

type catalogueImportHandlers struct {
	*catalogueHandlers
	files *attachments.GCS
}

var errCatalogueImportConflict = errors.New("catalogue import source intent conflict")
var errCatalogueImportUnavailable = errors.New("catalogue import unavailable")

func catalogueImportRoutes(s *platform.Router, h *catalogueHandlers, files *attachments.GCS) {
	owner := &catalogueImportHandlers{catalogueHandlers: h, files: files}
	s.PUT("/catalogue/import-mappings/:profile/revisions/:command", PermCatalogueWrite, owner.putMappingRevision)
	s.GET("/catalogue/import-mappings/:profile/revisions/:command", PermCatalogueRead, owner.getMappingRevision)
	s.GET("/catalogue/import-mappings/:profile/latest", PermCatalogueRead, owner.getMappingHead)
	platform.ResourceListRoute(s, "/catalogue/import-mappings", PermCatalogueRead, 100, owner.listMappingHeads)
	platform.ResourceListRoute(s, "/catalogue/import-mappings/:profile/revisions", PermCatalogueRead, 100, owner.listMappingHistory)
	platform.ResourceListRoute(s, "/catalogue/imports", PermCatalogueRead, 100, owner.listSources)
	s.PUT("/catalogue/imports/:batch", PermCatalogueWrite, owner.putSourceIntent)
	s.GET("/catalogue/imports/:batch", PermCatalogueRead, owner.getSourceIntent)
	s.GET("/catalogue/imports/:batch/source/columns", PermCatalogueRead, owner.getSourceColumns)
	s.PUT("/catalogue/imports/:batch/source", PermCatalogueWrite, owner.uploadSource)
	s.POST("/catalogue/imports/:batch/source/retry/:attempt", PermCatalogueWrite, owner.retrySource)
	s.PUT("/catalogue/imports/:batch/previews/:preview", PermCatalogueWrite, owner.putPreview)
	s.GET("/catalogue/imports/:batch/previews/latest", PermCatalogueRead, owner.getLatestPreview)
	s.GET("/catalogue/imports/:batch/previews/:preview", PermCatalogueRead, owner.getPreview)
	s.PUT("/catalogue/imports/:batch/previews/:preview/validations/:validation", PermCatalogueWrite, owner.putValidation)
	s.GET("/catalogue/imports/:batch/previews/:preview/validations/:validation", PermCatalogueRead, owner.getValidation)
	s.GET("/catalogue/imports/:batch/previews/:preview/validations/latest", PermCatalogueRead, owner.getValidationHead)
	s.PUT("/catalogue/imports/:batch/previews/:preview/validations/:validation/chunks/:command", PermCatalogueWrite, owner.putValidationChunk)
	s.GET("/catalogue/imports/:batch/previews/:preview/validations/:validation/chunks/:command", PermCatalogueRead, owner.getValidationChunk)
	s.GET("/catalogue/imports/:batch/previews/:preview/validations/:validation/progress", PermCatalogueRead, owner.getValidationProgress)
	platform.ResourceListRoute(s, "/catalogue/imports/:batch/previews/:preview/validations/:validation/rows", PermCatalogueRead, 100, owner.listValidationRows)
	platform.ResourceListRoute(s, "/catalogue/imports/:batch/previews/:preview/rows", PermCatalogueRead, 100, owner.listPreviewRows)
	s.GET("/catalogue/imports/:batch/previews/:preview/rows/:row/selections/latest", PermCatalogueRead, owner.getSelectionHead)
	s.GET("/catalogue/imports/:batch/previews/:preview/rows/:row/candidates", PermCatalogueRead, owner.searchSelectionCandidates)
	s.PUT("/catalogue/imports/:batch/previews/:preview/rows/:row/selections/:command", PermCatalogueWrite, owner.putSelection)
	s.GET("/catalogue/imports/:batch/previews/:preview/rows/:row/selections/:command", PermCatalogueRead, owner.getSelection)
	platform.ResourceListRoute(s, "/catalogue/imports/:batch/previews/:preview/rows/:row/selections", PermCatalogueRead, 20, owner.listSelections)
}

func catalogueImportID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("batch"))
	if err != nil || id.Version() != 7 || id.Variant() != uuid.RFC4122 {
		respond.NotFound(c, "catalogue import")
		return uuid.Nil, false
	}
	return id, true
}

func catalogueImportError(c *gin.Context, err error) {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		respond.NotFound(c, "catalogue import")
	case errors.Is(err, errCatalogueImportConflict) || errors.As(err, &pg) && pg.Code == "23505" && (pg.ConstraintName == "pharmacy_catalogue_import_batches_pkey" || pg.ConstraintName == "pharmacy_catalogue_import_source_file"):
		respond.Error(c, 409, "catalogue_import_conflict", "Recover the original import or choose a new source intent.")
	default:
		respond.Error(c, 503, "catalogue_import_unavailable", "Catalogue import preparation is temporarily unavailable.")
	}
}

func auditCatalogueImportRead(tx *gorm.DB, p authn.Principal, id uuid.UUID) error {
	return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'catalogue_import_source_read','pharmacy_catalogue_import_batches',?)`, p.TenantID, p.Subject, id).Error
}

func (h *catalogueImportHandlers) putSourceIntent(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	id, ok := catalogueImportID(c)
	if !ok {
		return
	}
	if err := h.transaction(c.Request.Context(), p, outlet, true, func(*gorm.DB) error { return nil }); err != nil {
		catalogueImportError(c, err)
		return
	}
	var input CatalogueImportSourceInput
	if !decodeCatalogueWithin(c, &input, 4096) {
		return
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	digest := sha256.Sum256(encoded)
	requestHash := hex.EncodeToString(digest[:])
	var receipt CatalogueImportBatchSource
	created := false
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, "catalogue-import:"+p.TenantID+":"+outlet.String()+":"+id.String()).Error; err != nil {
			return err
		}
		var prior catalogueImportBatch
		err := tx.Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, id).Take(&prior).Error
		if err == nil {
			if prior.ActorSubject != p.Subject || prior.RequestHash != requestHash {
				return errCatalogueImportConflict
			}
			if err := json.Unmarshal(prior.Snapshot, &receipt); err != nil {
				return err
			}
			return auditCatalogueImportRead(tx, p, id)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if h.files == nil {
			return errCatalogueImportUnavailable
		}
		var at time.Time
		if err := tx.Raw(`SELECT clock_timestamp()`).Scan(&at).Error; err != nil {
			return err
		}
		timestamp := at.UTC().Format(time.RFC3339Nano)
		receipt = CatalogueImportBatchSource{ID: id, OutletID: outlet, FileID: input.FileID, Filename: input.Filename, ContentType: input.ContentType, Size: input.Size, Sha256: input.Sha256, SourceStatus: "upload_pending", ScanAttempt: 1, SourceVersion: 1, ActorSubject: p.Subject, CreatedAt: timestamp, UpdatedAt: timestamp}
		snapshot, err := json.Marshal(receipt)
		if err != nil {
			return err
		}
		tenant, err := uuid.Parse(p.TenantID)
		if err != nil {
			return err
		}
		row := catalogueImportBatch{ID: id, TenantID: tenant, OutletID: outlet, FileID: input.FileID, Filename: input.Filename, ContentType: input.ContentType, Size: input.Size, SHA256: input.Sha256, ActorSubject: p.Subject, RequestHash: requestHash, Snapshot: snapshot, CreatedAt: at}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		state := catalogueImportSourceState{TenantID: tenant, OutletID: outlet, BatchID: id, FileID: input.FileID, SourceVersion: 1, SourceStatus: "upload_pending", ScanAttempt: 1, ScanRequestedBy: p.Subject, SheetNames: json.RawMessage("[]"), CreatedAt: at, UpdatedAt: at}
		if err := tx.Create(&state).Error; err != nil {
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
		c.JSON(http.StatusCreated, receipt)
	} else {
		respond.OK(c, receipt)
	}
}

func (h *catalogueImportHandlers) getSourceIntent(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	id, ok := catalogueImportID(c)
	if !ok {
		return
	}
	var receipt CatalogueImportBatchSource
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var row catalogueImportBatch
		if err := tx.Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, id).Take(&row).Error; err != nil {
			return err
		}
		state, err := catalogueSourceState(tx, p, outlet, id, false)
		if err != nil {
			return errCatalogueImportUnavailable
		}
		receipt, err = catalogueSourceProgress(row, state)
		if err != nil {
			return err
		}
		return auditCatalogueImportRead(tx, p, id)
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	respond.OK(c, receipt)
}
