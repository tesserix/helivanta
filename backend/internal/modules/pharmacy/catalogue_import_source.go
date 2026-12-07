package pharmacy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/tesserix/helivanta/internal/modules/pharmacy/catalogueimport" //nolint:depguard // own module's bounded passive source parser
	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract"
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/events"
)

const catalogueSourceInspectorVersion = "catalogue-source-v1"

type catalogueImportSourceState struct {
	TenantID               uuid.UUID
	OutletID               uuid.UUID
	BatchID                uuid.UUID
	FileID                 uuid.UUID
	SourceVersion          int64
	SourceStatus           string
	ScanAttempt            int64
	ScanRequestedBy        string
	UploadStartedAt        *time.Time
	UploadedAt             *time.Time
	SourceGeneration       *int64
	SourceInspectorVersion *string
	SheetNames             json.RawMessage `gorm:"type:jsonb"`
	ReleasedGeneration     *int64
	ReleasedSHA256         *string `gorm:"column:released_sha256"`
	EngineVersion          *string
	DefinitionVersion      *string
	DefinitionsUpdatedAt   *time.Time
	ScannedAt              *time.Time
	FailureCode            *string
	CreatedAt              time.Time `gorm:"autoCreateTime:false"`
	UpdatedAt              time.Time `gorm:"autoUpdateTime:false"`
}

func (catalogueImportSourceState) TableName() string { return "pharmacy_catalogue_import_source_state" }

type catalogueImportScanAdmission struct {
	TenantID         uuid.UUID
	OutletID         uuid.UUID
	BatchID          uuid.UUID
	FileID           uuid.UUID
	ScanAttempt      int64
	ActorSubject     string
	SourceGeneration int64
	Snapshot         json.RawMessage `gorm:"type:jsonb"`
	CreatedAt        time.Time       `gorm:"autoCreateTime:false"`
}

func (catalogueImportScanAdmission) TableName() string {
	return "pharmacy_catalogue_import_scan_admissions"
}

func catalogueSourceState(tx *gorm.DB, p authn.Principal, outlet, id uuid.UUID, lock bool) (catalogueImportSourceState, error) {
	var state catalogueImportSourceState
	query := tx.Where("tenant_id=? AND outlet_id=? AND batch_id=?", p.TenantID, outlet, id)
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := query.Take(&state).Error
	return state, err
}

func catalogueSourceProgress(origin catalogueImportBatch, state catalogueImportSourceState) (CatalogueImportBatchSource, error) {
	var receipt CatalogueImportBatchSource
	if err := json.Unmarshal(origin.Snapshot, &receipt); err != nil {
		return receipt, err
	}
	receipt.SourceVersion = state.SourceVersion
	receipt.SourceStatus = state.SourceStatus
	receipt.ScanAttempt = state.ScanAttempt
	receipt.UpdatedAt = state.UpdatedAt.UTC().Format(time.RFC3339Nano)
	receipt.FailureCode = state.FailureCode
	if state.UploadedAt != nil {
		s := state.UploadedAt.UTC().Format(time.RFC3339Nano)
		receipt.UploadedAt = &s
	}
	if state.ScannedAt != nil {
		s := state.ScannedAt.UTC().Format(time.RFC3339Nano)
		receipt.ScannedAt = &s
	}
	if state.SourceStatus == "available" {
		var names []string
		if err := json.Unmarshal(state.SheetNames, &names); err != nil {
			return receipt, err
		}
		if names == nil || len(names) > 16 || origin.ContentType != "text/csv" && len(names) == 0 {
			return receipt, errCatalogueImportUnavailable
		}
		receipt.SheetNames = &names
	}
	return receipt, nil
}

func catalogueSourceAdmission(tx *gorm.DB, p authn.Principal, outlet, id uuid.UUID, attempt int64) (*CatalogueImportBatchSource, error) {
	var admission catalogueImportScanAdmission
	err := tx.Where("tenant_id=? AND outlet_id=? AND batch_id=? AND scan_attempt=?", p.TenantID, outlet, id, attempt).Take(&admission).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if admission.ActorSubject != p.Subject {
		return nil, errCatalogueImportConflict
	}
	var receipt CatalogueImportBatchSource
	if err := json.Unmarshal(admission.Snapshot, &receipt); err != nil {
		return nil, err
	}
	return &receipt, nil
}

func catalogueSourceAttemptOpen(tx *gorm.DB, state catalogueImportSourceState) (bool, error) {
	var result struct{ Open *bool }
	if err := tx.Raw(`SELECT pharmacy_catalogue_source_attempt_open(?,?,?,?,?) AS open`, state.TenantID, state.OutletID, state.BatchID, state.FileID, state.ScanAttempt).Scan(&result).Error; err != nil {
		return false, err
	}
	if result.Open == nil {
		return false, ErrCatalogueSourceNotReady
	}
	return *result.Open, nil
}

func inspectCatalogueSource(data []byte, contentType string) ([]string, error) {
	if contentType == "text/csv" {
		_, err := catalogueimport.ParseCSV(data)
		return []string{}, err
	}
	if contentType == "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		return catalogueimport.XLSXSheetNames(data)
	}
	return nil, errCatalogueImportInput
}

func catalogueSourceScope(origin catalogueImportBatch, state catalogueImportSourceState) (attachments.ObjectScope, error) {
	if state.UploadStartedAt == nil {
		return attachments.ObjectScope{}, errCatalogueImportUnavailable
	}
	return attachments.ObjectScope{TenantID: origin.TenantID, OwnerKind: "pharmacy_outlet", OwnerID: origin.OutletID, RecordKind: "catalogue_import", RecordID: origin.ID, FileID: origin.FileID, Version: 1, UploadedAt: *state.UploadStartedAt}, nil
}

func (h *catalogueImportHandlers) uploadSource(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	id, ok := catalogueImportID(c)
	if !ok {
		return
	}
	var origin catalogueImportBatch
	var state catalogueImportSourceState
	var previous *CatalogueImportBatchSource
	err := h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		if err := tx.Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, id).Take(&origin).Error; err != nil {
			return err
		}
		if origin.ActorSubject != p.Subject {
			return errCatalogueImportConflict
		}
		var err error
		state, err = catalogueSourceState(tx, p, outlet, id, false)
		if err != nil {
			return err
		}
		previous, err = catalogueSourceAdmission(tx, p, outlet, id, 1)
		if err != nil {
			return err
		}
		return auditCatalogueImportRead(tx, p, id)
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	contentType, params, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || len(params) != 0 || contentType != origin.ContentType || c.GetHeader("Content-Encoding") != "" {
		respond.Error(c, 400, "invalid_source", "The source does not match its original intent.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, origin.Size+1)
	data, err := io.ReadAll(c.Request.Body)
	if err != nil || int64(len(data)) != origin.Size {
		respond.Error(c, 400, "invalid_source", "The source does not match its original intent.")
		return
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != origin.SHA256 {
		respond.Error(c, 400, "invalid_source", "The source does not match its original intent.")
		return
	}
	if previous != nil {
		respond.OK(c, *previous)
		return
	}
	if h.files == nil {
		catalogueImportError(c, errCatalogueImportUnavailable)
		return
	}
	sheets, err := inspectCatalogueSource(data, origin.ContentType)
	if err != nil {
		respond.Error(c, 400, "invalid_source", "The source format could not be validated.")
		return
	}
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		current, err := catalogueSourceState(tx, p, outlet, id, true)
		if err != nil {
			return err
		}
		prior, err := catalogueSourceAdmission(tx, p, outlet, id, 1)
		if err != nil {
			return err
		}
		if prior != nil {
			previous = prior
			return auditCatalogueImportRead(tx, p, id)
		}
		if current.SourceStatus != "upload_pending" {
			return errCatalogueImportConflict
		}
		if current.UploadStartedAt == nil {
			if err := tx.Exec(`UPDATE pharmacy_catalogue_import_source_state SET upload_started_at=clock_timestamp() WHERE tenant_id=? AND outlet_id=? AND batch_id=?`, p.TenantID, outlet, id).Error; err != nil {
				return err
			}
			current, err = catalogueSourceState(tx, p, outlet, id, false)
			if err != nil {
				return err
			}
		}
		state = current
		return nil
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	if previous != nil {
		respond.OK(c, *previous)
		return
	}
	scope, err := catalogueSourceScope(origin, state)
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	object, err := h.files.EnsureQuarantine(c.Request.Context(), scope, data)
	if err != nil || object.Generation < 1 || object.Size != origin.Size || object.SHA256 != origin.SHA256 {
		catalogueImportError(c, errCatalogueImportUnavailable)
		return
	}
	if !authn.Refresh(c) || !authz.Refresh(c, PermCatalogueWrite) {
		return
	}
	created := false
	var receipt CatalogueImportBatchSource
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		current, err := catalogueSourceState(tx, p, outlet, id, true)
		if err != nil {
			return err
		}
		prior, err := catalogueSourceAdmission(tx, p, outlet, id, 1)
		if err != nil {
			return err
		}
		if prior != nil {
			receipt = *prior
			return auditCatalogueImportRead(tx, p, id)
		}
		if current.SourceStatus != "upload_pending" {
			return errCatalogueImportConflict
		}
		names, err := json.Marshal(sheets)
		if err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE pharmacy_catalogue_import_source_state SET source_status='scan_pending',source_generation=?,uploaded_at=clock_timestamp(),source_inspector_version=?,sheet_names=?::jsonb WHERE tenant_id=? AND outlet_id=? AND batch_id=? AND source_status='upload_pending'`, object.Generation, catalogueSourceInspectorVersion, string(names), p.TenantID, outlet, id).Error; err != nil {
			return err
		}
		current, err = catalogueSourceState(tx, p, outlet, id, false)
		if err != nil {
			return err
		}
		receipt, err = catalogueSourceProgress(origin, current)
		if err != nil {
			return err
		}
		snapshot, err := json.Marshal(receipt)
		if err != nil {
			return err
		}
		admission := catalogueImportScanAdmission{TenantID: origin.TenantID, OutletID: outlet, BatchID: id, FileID: origin.FileID, ScanAttempt: 1, ActorSubject: p.Subject, SourceGeneration: object.Generation, Snapshot: snapshot, CreatedAt: current.UpdatedAt}
		if err := tx.Create(&admission).Error; err != nil {
			return err
		}
		payload, err := json.Marshal(pharmacycontract.CatalogueSourceScanRequestedData{OutletID: outlet.String(), BatchID: id.String(), FileID: origin.FileID.String(), ScanAttempt: 1})
		if err != nil {
			return err
		}
		if err := h.bus.Publish(tx, pharmacycontract.SubjectCatalogueSourceScanRequested, events.Event{Type: pharmacycontract.SubjectCatalogueSourceScanRequested, Version: 1, TenantID: p.TenantID, Data: payload}); err != nil {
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
		c.JSON(202, receipt)
	} else {
		respond.OK(c, receipt)
	}
}
