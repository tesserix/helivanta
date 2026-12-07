package pharmacy

import (
	"encoding/json"
	"io"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract" //nolint:depguard // own data-only contract
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/events"
)

func (h *catalogueImportHandlers) retrySource(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	id, ok := catalogueImportID(c)
	if !ok {
		return
	}
	attempt, err := strconv.ParseInt(c.Param("attempt"), 10, 64)
	if err != nil || attempt < 2 || attempt > 9007199254740991 || strconv.FormatInt(attempt, 10) != c.Param("attempt") {
		respond.Error(c, 400, "invalid_scan_attempt", "Choose a valid next scan attempt.")
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1))
	if err != nil || len(body) != 0 {
		respond.Error(c, 400, "invalid_scan_retry", "A scan retry has no request body.")
		return
	}
	var receipt CatalogueImportBatchSource
	created := false
	err = h.transaction(c.Request.Context(), p, outlet, true, func(tx *gorm.DB) error {
		var origin catalogueImportBatch
		if err := tx.Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, id).Take(&origin).Error; err != nil {
			return err
		}
		current, err := catalogueSourceState(tx, p, outlet, id, true)
		if err != nil {
			return err
		}
		prior, err := catalogueSourceAdmission(tx, p, outlet, id, attempt)
		if err != nil {
			return err
		}
		if prior != nil {
			receipt = *prior
			return auditCatalogueImportRead(tx, p, id)
		}
		if attempt != current.ScanAttempt+1 || current.SourceGeneration == nil || current.SourceStatus != "scan_error" && current.SourceStatus != "scan_pending" {
			return errCatalogueImportConflict
		}
		if current.SourceStatus == "scan_pending" {
			open, err := catalogueSourceAttemptOpen(tx, current)
			if err != nil {
				return err
			}
			if open {
				return errCatalogueImportConflict
			}
		}
		if h.files == nil {
			return errCatalogueImportUnavailable
		}
		if err := tx.Exec(`UPDATE pharmacy_catalogue_import_source_state SET source_status='scan_pending',scan_attempt=?,scan_requested_by=?,failure_code=NULL,scanned_at=NULL,engine_version=NULL,definition_version=NULL,definitions_updated_at=NULL WHERE tenant_id=? AND outlet_id=? AND batch_id=?`, attempt, p.Subject, p.TenantID, outlet, id).Error; err != nil {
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
		admission := catalogueImportScanAdmission{TenantID: origin.TenantID, OutletID: outlet, BatchID: id, FileID: origin.FileID, ScanAttempt: attempt, ActorSubject: p.Subject, SourceGeneration: *current.SourceGeneration, Snapshot: snapshot, CreatedAt: current.UpdatedAt}
		if err := tx.Create(&admission).Error; err != nil {
			return err
		}
		payload, err := json.Marshal(pharmacycontract.CatalogueSourceScanRequestedData{OutletID: outlet.String(), BatchID: id.String(), FileID: origin.FileID.String(), ScanAttempt: attempt})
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
