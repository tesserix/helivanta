package pharmacy_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

const catalogueSourceScanSubject = "helivanta.in.pharmacy.catalogue_source_scan_requested.v1"

var catalogueSourceCSV = []byte("Code,Label\nTEST-001,TEST private item\n")

func createCatalogueSource(t *testing.T, r *gin.Engine, data []byte, contentType string) (string, string, string, string) {
	t.Helper()
	batch, file := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	digest := sha256.Sum256(data)
	body := fmt.Sprintf(`{"file_id":%q,"filename":"TEST source","content_type":%q,"size":%d,"sha256":%q}`, file, contentType, len(data), hex.EncodeToString(digest[:]))
	path := catalogueImportPath(batch)
	result := do(r, "PUT", path, "editor", body)
	require.Equal(t, 201, result.Code, result.Body.String())
	return path, batch, file, result.Body.String()
}

func uploadCatalogueSource(r *gin.Engine, path, token, contentType string, data []byte) *httptest.ResponseRecorder {
	request := httptest.NewRequest("PUT", path+"/source", bytes.NewReader(data))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", contentType)
	result := httptest.NewRecorder()
	r.ServeHTTP(result, request)
	return result
}

func catalogueSourceEvents(t *testing.T, db *tenantdb.DB) []string {
	t.Helper()
	var events []string
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		return tx.Table("outbox_events").Where("subject=?", catalogueSourceScanSubject).Pluck("payload", &events).Error
	}))
	return events
}

func TestCatalogueImportUploadQueuesOneBoundSourceAndKeepsOriginalIntentReceipt(t *testing.T) {
	r, db, cloud := catalogueImportSourceHarness(t)
	path, batch, file, original := createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
	uploaded := uploadCatalogueSource(r, path, "editor", "text/csv", catalogueSourceCSV)
	require.Equal(t, 202, uploaded.Code, uploaded.Body.String())
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(uploaded.Body.Bytes(), &receipt))
	require.Equal(t, "scan_pending", receipt["source_status"])
	require.NotNil(t, receipt["uploaded_at"])
	require.Nil(t, receipt["scanned_at"])
	require.Nil(t, receipt["sheet_names"], "unscanned metadata is not an available workbook")
	replay := uploadCatalogueSource(r, path, "editor", "text/csv", catalogueSourceCSV)
	require.Equal(t, 200, replay.Code, replay.Body.String())
	require.JSONEq(t, uploaded.Body.String(), replay.Body.String())
	require.Zero(t, cloud.CopyCount(), "upload cannot release an unscanned source")
	events := catalogueSourceEvents(t, db)
	require.Len(t, events, 1)
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(events[0]), &envelope))
	require.Equal(t, map[string]any{"outlet_id": pharmaOutlet, "batch_id": batch, "file_id": file, "scan_attempt": float64(1)}, envelope.Data)
	require.NotContains(t, events[0], "TEST source")
	require.NotContains(t, events[0], "TEST private item")
	require.JSONEq(t, uploaded.Body.String(), do(r, "GET", path, "editor", "").Body.String())
	originalBody := fmt.Sprintf(`{"file_id":%q,"filename":"TEST source","content_type":"text/csv","size":38,"sha256":%q}`, file, func() string { h := sha256.Sum256(catalogueSourceCSV); return hex.EncodeToString(h[:]) }())
	require.JSONEq(t, original, do(r, "PUT", path, "editor", originalBody).Body.String())
}

func TestCatalogueImportUploadRejectsWrongBytesFormatsAndActorsBeforeStorage(t *testing.T) {
	r, db, cloud := catalogueImportSourceHarness(t)
	var writes atomic.Int64
	cloud.AfterQuarantineWrite(func() { writes.Add(1) })
	path, _, _, _ := createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
	for _, tt := range []struct {
		token, mime string
		data        []byte
		status      int
	}{
		{"reader", "text/csv", catalogueSourceCSV, 404},
		{"foreign", "text/csv", catalogueSourceCSV, 404},
		{"editor", "image/png", catalogueSourceCSV, 400},
		{"editor", "text/csv; charset=utf-8", catalogueSourceCSV, 400},
		{"editor", "text/csv", append(append([]byte{}, catalogueSourceCSV...), byte('x')), 400},
		{"editor", "text/csv", []byte(strings.ReplaceAll(string(catalogueSourceCSV), "private", "changed")), 400},
	} {
		got := uploadCatalogueSource(r, path, tt.token, tt.mime, tt.data)
		require.Equal(t, tt.status, got.Code, got.Body.String())
	}
	grantCatalogue(t, r, "user-sibling", "editor")
	require.Equal(t, 409, uploadCatalogueSource(r, path, "sibling", "text/csv", catalogueSourceCSV).Code)
	for _, tt := range []struct {
		mime string
		data []byte
	}{{"text/csv", []byte{0xff, 0x89, 0x00}}, {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", []byte("not a workbook")}} {
		invalid, _, _, _ := createCatalogueSource(t, r, tt.data, tt.mime)
		got := uploadCatalogueSource(r, invalid, "editor", tt.mime, tt.data)
		require.Equal(t, 400, got.Code, got.Body.String())
	}
	require.Empty(t, catalogueSourceEvents(t, db))
	require.Zero(t, cloud.CopyCount())
	require.Zero(t, writes.Load())
}

func TestCatalogueImportConcurrentUploadsShareOneAdmission(t *testing.T) {
	r, db, _ := catalogueImportSourceHarness(t)
	path, _, _, _ := createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 4)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- uploadCatalogueSource(r, path, "editor", "text/csv", catalogueSourceCSV)
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	admitted := 0
	var original string
	for result := range results {
		require.Contains(t, []int{200, 202}, result.Code, result.Body.String())
		if result.Code == 202 {
			admitted++
		}
		if original == "" {
			original = result.Body.String()
		}
		require.JSONEq(t, original, result.Body.String())
	}
	require.Equal(t, 1, admitted)
	require.Len(t, catalogueSourceEvents(t, db), 1)
}

func TestCatalogueImportUploadInspectsAllWorkbookNamesWithoutExposingUnscannedRows(t *testing.T) {
	r, db, _ := catalogueImportSourceHarness(t)
	book := excelize.NewFile()
	t.Cleanup(func() { require.NoError(t, book.Close()) })
	require.NoError(t, book.SetSheetName("Sheet1", "TEST Items"))
	require.NoError(t, book.SetSheetRow("TEST Items", "A1", &[]any{"Code", "Label"}))
	require.NoError(t, book.SetSheetRow("TEST Items", "A2", &[]any{"TEST-001", "TEST private product"}))
	_, err := book.NewSheet("TEST Other")
	require.NoError(t, err)
	require.NoError(t, book.SetSheetRow("TEST Other", "A1", &[]any{"Code", "Label"}))
	require.NoError(t, book.SetSheetRow("TEST Other", "A2", &[]any{"TEST-002", "TEST another private product"}))
	data, err := book.WriteToBuffer()
	require.NoError(t, err)
	contentType := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	path, batch, _, _ := createCatalogueSource(t, r, data.Bytes(), contentType)
	result := uploadCatalogueSource(r, path, "editor", contentType, data.Bytes())
	require.Equal(t, 202, result.Code, result.Body.String())
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(result.Body.Bytes(), &receipt))
	require.Nil(t, receipt["sheet_names"])
	require.NotContains(t, result.Body.String(), "TEST private product")
	var names string
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		return tx.Raw("SELECT sheet_names::text FROM pharmacy_catalogue_import_source_state WHERE batch_id=?", batch).Scan(&names).Error
	}))
	require.JSONEq(t, `["TEST Items","TEST Other"]`, names)
	require.Len(t, catalogueSourceEvents(t, db), 1)
}

func TestCatalogueImportUploadReconcilesStoredBytesAfterQueueRollback(t *testing.T) {
	r, db, cloud := catalogueImportSourceHarness(t)
	path, _, _, _ := createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
	var writes atomic.Int64
	cloud.AfterQuarantineWrite(func() { writes.Add(1) })
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_catalogue_source_queue_fault", SQL: `CREATE FUNCTION test_catalogue_source_queue_fault()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.subject='helivanta.in.pharmacy.catalogue_source_scan_requested.v1'THEN RAISE EXCEPTION 'TEST private queue failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_catalogue_source_queue_fault BEFORE INSERT ON outbox_events FOR EACH ROW EXECUTE FUNCTION test_catalogue_source_queue_fault();`}}))
	failed := uploadCatalogueSource(r, path, "editor", "text/csv", catalogueSourceCSV)
	require.Equal(t, 503, failed.Code, failed.Body.String())
	require.NotContains(t, failed.Body.String(), "TEST private")
	require.EqualValues(t, 1, writes.Load())
	require.Empty(t, catalogueSourceEvents(t, db))
	var pending map[string]any
	require.NoError(t, json.Unmarshal(do(r, "GET", path, "editor", "").Body.Bytes(), &pending))
	require.Equal(t, "upload_pending", pending["source_status"])
	require.Nil(t, pending["uploaded_at"])
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_catalogue_source_queue_recover", SQL: `DROP TRIGGER test_catalogue_source_queue_fault ON outbox_events;`}}))
	recovered := uploadCatalogueSource(r, path, "editor", "text/csv", catalogueSourceCSV)
	require.Equal(t, 202, recovered.Code, recovered.Body.String())
	require.EqualValues(t, 1, writes.Load())
	require.Len(t, catalogueSourceEvents(t, db), 1)
	require.Zero(t, cloud.CopyCount())
}

func TestCatalogueImportUploadCannotPublishAfterGrantWithdrawalDuringStorage(t *testing.T) {
	r, db, cloud := catalogueImportSourceHarness(t)
	path, _, _, _ := createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
	var grantStatus atomic.Int64
	cloud.AfterQuarantineWrite(func() {
		result := do(r, "PUT", "/v1/pharmacy/pharmacies/"+pharmaOrganization+"/outlets/"+pharmaOutlet+"/access/user-editor", "editor", `{"level":"reader"}`)
		grantStatus.Store(int64(result.Code))
	})
	result := uploadCatalogueSource(r, path, "editor", "text/csv", catalogueSourceCSV)
	require.EqualValues(t, 200, grantStatus.Load())
	require.Equal(t, 404, result.Code, result.Body.String())
	require.Empty(t, catalogueSourceEvents(t, db))
	require.Zero(t, cloud.CopyCount())
	progress := do(r, "GET", path, "reader", "")
	require.Equal(t, 200, progress.Code, progress.Body.String())
	var state map[string]any
	require.NoError(t, json.Unmarshal(progress.Body.Bytes(), &state))
	require.Equal(t, "upload_pending", state["source_status"])
	require.Nil(t, state["uploaded_at"])
}

type catalogueUploadAuthority struct {
	withdrawn   atomic.Bool
	unavailable atomic.Bool
}

func (a *catalogueUploadAuthority) Resolve(_ context.Context, _, _ string) (authz.PermissionSet, error) {
	if a.unavailable.Load() {
		return authz.PermissionSet{}, errors.New("TEST authority unavailable")
	}
	permissions := []authz.Permission{pharmacy.PermCatalogueRead, pharmacy.PermAccessManage}
	if !a.withdrawn.Load() {
		permissions = append(permissions, pharmacy.PermCatalogueWrite)
	}
	return authz.NewPermissionSet(permissions...), nil
}

func TestCatalogueImportUploadRechecksIAMBeforeAdmittingStoredBytes(t *testing.T) {
	for _, test := range []struct {
		name        string
		unavailable bool
		status      int
	}{
		{name: "permission withdrawn", status: 403},
		{name: "authority unavailable", unavailable: true, status: 503},
	} {
		t.Run(test.name, func(t *testing.T) {
			authority := &catalogueUploadAuthority{}
			r, db, cloud := catalogueImportSourceHarnessWithResolver(t, authority)
			path, _, _, _ := createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
			var writes atomic.Int64
			cloud.AfterQuarantineWrite(func() {
				writes.Add(1)
				authority.withdrawn.Store(true)
				authority.unavailable.Store(test.unavailable)
			})
			denied := uploadCatalogueSource(r, path, "editor", "text/csv", catalogueSourceCSV)
			require.Equal(t, test.status, denied.Code, denied.Body.String())
			require.EqualValues(t, 1, writes.Load())
			require.Empty(t, catalogueSourceEvents(t, db))
			require.Zero(t, cloud.CopyCount())
			authority.unavailable.Store(false)
			progress := do(r, "GET", path, "reader", "")
			require.Equal(t, 200, progress.Code, progress.Body.String())
			var state map[string]any
			require.NoError(t, json.Unmarshal(progress.Body.Bytes(), &state))
			require.Equal(t, "upload_pending", state["source_status"])
			require.Nil(t, state["uploaded_at"])
			cloud.AfterQuarantineWrite(func() { writes.Add(1) })
			authority.withdrawn.Store(false)
			recovered := uploadCatalogueSource(r, path, "editor", "text/csv", catalogueSourceCSV)
			require.Equal(t, 202, recovered.Code, recovered.Body.String())
			require.EqualValues(t, 1, writes.Load())
			require.Len(t, catalogueSourceEvents(t, db), 1)
			require.Zero(t, cloud.CopyCount())
		})
	}
}
