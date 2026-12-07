package pharmacy

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/pharmacy/catalogueimport" //nolint:depguard // own source parsing
	"github.com/tesserix/helivanta/internal/platform/respond"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
)

func catalogueAvailableSource(tx *gorm.DB, p authn.Principal, outlet, batch uuid.UUID, sourceVersion int64, sheetName string, lock bool) (catalogueImportBatch, catalogueImportSourceState, error) {
	var origin catalogueImportBatch
	if err := tx.Where("tenant_id=? AND outlet_id=? AND id=?", p.TenantID, outlet, batch).Take(&origin).Error; err != nil {
		return origin, catalogueImportSourceState{}, err
	}
	state, err := catalogueSourceState(tx, p, outlet, batch, lock)
	if err != nil {
		return origin, state, err
	}
	if state.SourceStatus != "available" || state.SourceVersion != sourceVersion || state.SourceGeneration == nil || state.ReleasedGeneration == nil || state.ReleasedSHA256 == nil || *state.ReleasedSHA256 != origin.SHA256 || state.SourceInspectorVersion == nil || *state.SourceInspectorVersion != catalogueSourceInspectorVersion {
		return origin, state, errCatalogueImportConflict
	}
	var names []string
	if err := json.Unmarshal(state.SheetNames, &names); err != nil {
		return origin, state, err
	}
	found := origin.ContentType == "text/csv" && sheetName == ""
	for _, name := range names {
		if name == sheetName {
			found = true
		}
	}
	if !found {
		return origin, state, errCatalogueImportConflict
	}
	return origin, state, nil
}

func (h *catalogueImportHandlers) readAvailableSource(ctx context.Context, origin catalogueImportBatch, saved catalogueImportSourceState, sheetName string) (catalogueimport.Source, error) {
	if h.files == nil {
		return catalogueimport.Source{}, errCatalogueImportUnavailable
	}
	scope, err := catalogueSourceScope(origin, saved)
	if err != nil {
		return catalogueimport.Source{}, errCatalogueImportUnavailable
	}
	content, err := h.files.ReadReleased(ctx, scope, *saved.ReleasedGeneration)
	if err != nil || content.Generation != *saved.ReleasedGeneration || content.SHA256 != origin.SHA256 || content.Size != origin.Size {
		return catalogueimport.Source{}, errCatalogueImportUnavailable
	}
	var source catalogueimport.Source
	if origin.ContentType == "text/csv" {
		source, err = catalogueimport.ParseCSV(content.Bytes)
	} else {
		source, err = catalogueimport.ParseXLSX(content.Bytes, sheetName)
	}
	if err != nil || source.SHA256 != origin.SHA256 {
		return catalogueimport.Source{}, errCatalogueImportUnavailable
	}
	return source, nil
}

func catalogueSourceSelection(c *gin.Context) (CatalogueImportSourceSelection, bool) {
	var result CatalogueImportSourceSelection
	invalid := func() (CatalogueImportSourceSelection, bool) {
		respond.Error(c, 400, "invalid_catalogue_source_selection", "Choose a current source version and an exact worksheet.")
		return result, false
	}
	if len(c.Request.URL.RawQuery) > 4096 {
		return invalid()
	}
	values, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil || len(values) != 2 || len(values["source_version"]) != 1 || len(values["sheet_name"]) != 1 {
		return invalid()
	}
	version := values.Get("source_version")
	result.SourceVersion, err = strconv.ParseInt(version, 10, 64)
	if err != nil || result.SourceVersion < 1 || result.SourceVersion > 9007199254740991 || strconv.FormatInt(result.SourceVersion, 10) != version {
		return invalid()
	}
	result.SheetName = values.Get("sheet_name")
	if len(result.SheetName) > 256 || !utf8.ValidString(result.SheetName) || result.SheetName != "" && strings.TrimSpace(result.SheetName) == "" {
		return invalid()
	}
	for _, r := range result.SheetName {
		if unicode.IsControl(r) {
			return invalid()
		}
	}
	return result, true
}

func (h *catalogueImportHandlers) getSourceColumns(c *gin.Context) {
	p, outlet, ok := catalogueScope(c)
	if !ok {
		return
	}
	batch, ok := catalogueImportID(c)
	if !ok {
		return
	}
	if err := h.transaction(c.Request.Context(), p, outlet, false, func(*gorm.DB) error { return nil }); err != nil {
		catalogueImportError(c, err)
		return
	}
	input, ok := catalogueSourceSelection(c)
	if !ok {
		return
	}
	var origin catalogueImportBatch
	var saved catalogueImportSourceState
	err := h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		var err error
		origin, saved, err = catalogueAvailableSource(tx, p, outlet, batch, input.SourceVersion, input.SheetName, false)
		if err != nil {
			return err
		}
		return auditCatalogueImportRead(tx, p, batch)
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	source, err := h.readAvailableSource(c.Request.Context(), origin, saved, input.SheetName)
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	if !authn.Refresh(c) || !authz.Refresh(c, PermCatalogueRead) {
		return
	}
	result := CatalogueImportSourceColumns{
		BatchID: batch, OutletID: outlet, FileID: origin.FileID, SourceVersion: input.SourceVersion,
		SourceSha256: origin.SHA256, ParserVersion: catalogueSourceInspectorVersion, SheetName: source.SheetName,
		Columns: make([]CatalogueImportSourceColumn, 0, len(source.Headers)),
	}
	for index, header := range source.Headers {
		result.Columns = append(result.Columns, CatalogueImportSourceColumn{Position: index + 1, Header: header})
	}
	err = h.transaction(c.Request.Context(), p, outlet, false, func(tx *gorm.DB) error {
		currentOrigin, current, err := catalogueAvailableSource(tx, p, outlet, batch, input.SourceVersion, input.SheetName, false)
		if err != nil {
			return err
		}
		if currentOrigin.FileID != origin.FileID || currentOrigin.SHA256 != origin.SHA256 || currentOrigin.Size != origin.Size || *current.SourceGeneration != *saved.SourceGeneration || *current.ReleasedGeneration != *saved.ReleasedGeneration {
			return errCatalogueImportUnavailable
		}
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id)VALUES(?,?,'catalogue_import_source_columns_read','pharmacy_catalogue_import_batches',?)`, p.TenantID, p.Subject, batch).Error
	})
	if err != nil {
		catalogueImportError(c, err)
		return
	}
	respond.OK(c, result)
}
