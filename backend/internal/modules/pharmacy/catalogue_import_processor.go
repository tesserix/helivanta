package pharmacy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract" //nolint:depguard // own data-only contract
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

var ErrCatalogueSourceNotReady = errors.New("catalogue source is not admitted for processing")
var ErrCatalogueSourceIntegrity = errors.New("catalogue source integrity mismatch")

type CatalogueSourceProcessor struct {
	db      *tenantdb.DB
	files   *attachments.GCS
	scanner *attachments.ClamAV
}

func NewCatalogueSourceProcessor(ctx context.Context, db *tenantdb.DB, files *attachments.GCS, scanner *attachments.ClamAV) (*CatalogueSourceProcessor, error) {
	if db == nil || files == nil || scanner == nil {
		return nil, ErrCatalogueSourceNotReady
	}
	if err := requirePharmacyEvidenceWorker(ctx, db); err != nil {
		return nil, err
	}
	return &CatalogueSourceProcessor{db: db, files: files, scanner: scanner}, nil
}

func validCatalogueSourceScanInput(in pharmacycontract.CatalogueSourceScanInput) bool {
	if in.ScanAttempt < 1 || in.ScanAttempt > 9007199254740991 {
		return false
	}
	for _, s := range []string{in.TenantID, in.OutletID, in.BatchID, in.FileID} {
		id, err := uuid.Parse(s)
		if err != nil || id == uuid.Nil || id.String() != s {
			return false
		}
	}
	return uuid.MustParse(in.BatchID).Version() == 7 && uuid.MustParse(in.FileID).Version() == 7
}

func (p *CatalogueSourceProcessor) transaction(ctx context.Context, in pharmacycontract.CatalogueSourceScanInput, fn func(*gorm.DB) error) error {
	return p.db.WithTenant(tenantdb.WithActor(ctx, evidenceWorkerActor), in.TenantID, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.pharmacy_outlet',?,true),set_config('app.pharmacy_catalogue_batch',?,true),set_config('app.pharmacy_file',?,true),set_config('app.pharmacy_scan_attempt',?,true),set_config('app.pharmacy_catalogue_source','true',true),set_config('app.pharmacy_licence','',true),set_config('app.pharmacy_prescription','',true)`, in.OutletID, in.BatchID, in.FileID, fmt.Sprint(in.ScanAttempt)).Error; err != nil {
			return err
		}
		return fn(tx)
	})
}

func workerCatalogueSource(tx *gorm.DB, in pharmacycontract.CatalogueSourceScanInput) (catalogueImportBatch, catalogueImportSourceState, error) {
	var origin catalogueImportBatch
	if err := tx.Select("tenant_id,outlet_id,id,file_id,content_type,size,sha256,created_at").Where("tenant_id=? AND outlet_id=? AND id=? AND file_id=?", in.TenantID, in.OutletID, in.BatchID, in.FileID).Take(&origin).Error; err != nil {
		return origin, catalogueImportSourceState{}, err
	}
	var state catalogueImportSourceState
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("tenant_id=? AND outlet_id=? AND batch_id=? AND file_id=?", in.TenantID, in.OutletID, in.BatchID, in.FileID).Take(&state).Error
	return origin, state, err
}

func (p *CatalogueSourceProcessor) Process(ctx context.Context, in pharmacycontract.CatalogueSourceScanInput) (string, error) {
	if !validCatalogueSourceScanInput(in) {
		return "", ErrCatalogueSourceNotReady
	}
	var origin catalogueImportBatch
	var saved catalogueImportSourceState
	expired := false
	if err := p.transaction(ctx, in, func(tx *gorm.DB) (err error) {
		origin, saved, err = workerCatalogueSource(tx, in)
		if err != nil {
			return err
		}
		if saved.ScanAttempt != in.ScanAttempt {
			return nil
		}
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_scan_admissions").Where("tenant_id=? AND outlet_id=? AND batch_id=? AND file_id=? AND scan_attempt=? AND source_generation=?", in.TenantID, in.OutletID, in.BatchID, in.FileID, in.ScanAttempt, saved.SourceGeneration).Count(&count).Error; err != nil {
			return err
		}
		if count != 1 {
			return ErrCatalogueSourceNotReady
		}
		if saved.SourceStatus == "scan_pending" || saved.SourceStatus == "scan_error" {
			open, err := catalogueSourceAttemptOpen(tx, saved)
			if err != nil {
				return err
			}
			expired = !open
		}
		return nil
	}); err != nil {
		return "", err
	}
	if saved.ScanAttempt != in.ScanAttempt {
		return "superseded", nil
	}
	if expired {
		return "expired", nil
	}
	if saved.SourceStatus == "available" || saved.SourceStatus == "rejected" {
		return saved.SourceStatus, nil
	}
	if saved.SourceStatus != "scan_pending" && saved.SourceStatus != "scan_error" || saved.SourceGeneration == nil || saved.UploadedAt == nil || saved.SourceInspectorVersion == nil || *saved.SourceInspectorVersion != catalogueSourceInspectorVersion {
		return "", ErrCatalogueSourceNotReady
	}
	scope, err := catalogueSourceScope(origin, saved)
	if err != nil {
		return "", err
	}
	scan, err := p.files.ScanCatalogueSourceQuarantine(ctx, scope, *saved.SourceGeneration, origin.ContentType, p.scanner, func(data []byte, kind string) error { _, err := inspectCatalogueSource(data, kind); return err })
	if err != nil {
		if errors.Is(err, attachments.ErrInfected) {
			return p.failure(ctx, in, "rejected", "malware_detected")
		}
		if errors.Is(err, attachments.ErrUnsupportedContent) {
			return p.failure(ctx, in, "rejected", "unsupported_content")
		}
		code := "scanner_unavailable"
		if errors.Is(err, attachments.ErrStorageUnavailable) {
			code = "storage_unavailable"
		}
		status, commitErr := p.failure(ctx, in, "scan_error", code)
		if commitErr != nil {
			return "", commitErr
		}
		if status != "scan_error" {
			return status, nil
		}
		return status, errors.New("catalogue source processing unavailable")
	}
	if !scan.Matches(*saved.SourceGeneration, origin.Size, origin.SHA256) {
		return p.failure(ctx, in, "rejected", "integrity_mismatch")
	}
	released, err := p.files.Promote(ctx, scan)
	if err != nil {
		status, e := p.failure(ctx, in, "scan_error", "storage_unavailable")
		if e != nil {
			return "", e
		}
		if status != "scan_error" {
			return status, nil
		}
		return status, errors.New("catalogue source storage unavailable")
	}
	status := ""
	err = p.transaction(ctx, in, func(tx *gorm.DB) error {
		currentOrigin, current, err := workerCatalogueSource(tx, in)
		if err != nil {
			return err
		}
		if current.ScanAttempt != in.ScanAttempt {
			status = "superseded"
			return nil
		}
		if current.SourceStatus != "scan_pending" && current.SourceStatus != "scan_error" {
			status = current.SourceStatus
			return nil
		}
		open, err := catalogueSourceAttemptOpen(tx, current)
		if err != nil {
			return err
		}
		if !open {
			status = "expired"
			return nil
		}
		if current.SourceGeneration == nil || *current.SourceGeneration != released.SourceGeneration || currentOrigin.Size != released.Object.Size || currentOrigin.SHA256 != released.Object.SHA256 || currentOrigin.ContentType != released.ContentType || current.SourceInspectorVersion == nil || *current.SourceInspectorVersion != catalogueSourceInspectorVersion {
			return ErrCatalogueSourceIntegrity
		}
		result := tx.Exec(`UPDATE pharmacy_catalogue_import_source_state SET source_status='available',released_generation=?,released_sha256=?,engine_version=?,definition_version=?,definitions_updated_at=?,scanned_at=?,failure_code=NULL WHERE tenant_id=? AND outlet_id=? AND batch_id=? AND file_id=? AND scan_attempt=? AND source_generation=? AND source_status IN('scan_pending','scan_error')`, released.Object.Generation, released.Object.SHA256, released.Scanner.EngineVersion, fmt.Sprint(released.Scanner.DefinitionVersion), released.Scanner.DefinitionsUpdatedAt, released.ScannedAt, in.TenantID, in.OutletID, in.BatchID, in.FileID, in.ScanAttempt, released.SourceGeneration)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrCatalogueSourceIntegrity
		}
		if err := catalogueSourceStateEvent(tx, in, "available"); err != nil {
			return err
		}
		status = "available"
		return nil
	})
	return status, err
}

func (p *CatalogueSourceProcessor) failure(ctx context.Context, in pharmacycontract.CatalogueSourceScanInput, status, code string) (string, error) {
	outcome := ""
	err := p.transaction(ctx, in, func(tx *gorm.DB) error {
		_, current, err := workerCatalogueSource(tx, in)
		if err != nil {
			return err
		}
		if current.ScanAttempt != in.ScanAttempt {
			outcome = "superseded"
			return nil
		}
		if current.SourceStatus != "scan_pending" && current.SourceStatus != "scan_error" {
			outcome = current.SourceStatus
			return nil
		}
		open, err := catalogueSourceAttemptOpen(tx, current)
		if err != nil {
			return err
		}
		if !open {
			outcome = "expired"
			return nil
		}
		if current.SourceStatus == status && current.FailureCode != nil && *current.FailureCode == code {
			outcome = status
			return nil
		}
		result := tx.Exec(`UPDATE pharmacy_catalogue_import_source_state SET source_status=?,failure_code=? WHERE tenant_id=? AND outlet_id=? AND batch_id=? AND file_id=? AND scan_attempt=? AND source_status IN('scan_pending','scan_error')`, status, code, in.TenantID, in.OutletID, in.BatchID, in.FileID, in.ScanAttempt)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrCatalogueSourceIntegrity
		}
		if err := catalogueSourceStateEvent(tx, in, status); err != nil {
			return err
		}
		outcome = status
		return nil
	})
	return outcome, err
}

func catalogueSourceStateEvent(tx *gorm.DB, in pharmacycontract.CatalogueSourceScanInput, status string) error {
	var version int64
	if err := tx.Raw("SELECT source_version FROM pharmacy_catalogue_import_source_state WHERE tenant_id=? AND outlet_id=? AND batch_id=? AND file_id=? AND scan_attempt=?", in.TenantID, in.OutletID, in.BatchID, in.FileID, in.ScanAttempt).Scan(&version).Error; err != nil {
		return err
	}
	data, err := json.Marshal(pharmacycontract.CatalogueSourceChangedData{CatalogueSourceScanRequestedData: pharmacycontract.CatalogueSourceScanRequestedData{OutletID: in.OutletID, BatchID: in.BatchID, FileID: in.FileID, ScanAttempt: in.ScanAttempt}, SourceVersion: version, Status: status})
	if err != nil {
		return err
	}
	return events.Enqueue(tx, pharmacycontract.SubjectCatalogueSourceChanged, events.Event{Type: pharmacycontract.SubjectCatalogueSourceChanged, Version: 1, TenantID: in.TenantID, Data: data})
}
