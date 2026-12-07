package pharmacy_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	pharmacy "github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // own module permission contract under test
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

func TestCatalogueImportSourceColumnsDescribeOnlyTheReleasedSourceVersion(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	version := s.progress(t)["source_version"]
	path := fmt.Sprintf("%s/source/columns?source_version=%.0f&sheet_name=", s.path, version)
	response := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 200, response.Code, response.Body.String())
	var result map[string]any
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	digest := sha256.Sum256(catalogueSourceCSV)
	require.Equal(t, map[string]any{
		"batch_id":       s.input.BatchID,
		"outlet_id":      s.input.OutletID,
		"file_id":        s.input.FileID,
		"source_version": version,
		"source_sha256":  hex.EncodeToString(digest[:]),
		"parser_version": "catalogue-source-v1",
		"sheet_name":     "",
		"columns": []any{
			map[string]any{"position": float64(1), "header": "Code"},
			map[string]any{"position": float64(2), "header": "Label"},
		},
	}, result)
	require.NotContains(t, response.Body.String(), "TEST private item")
	require.NotContains(t, response.Body.String(), "storage.googleapis.com")
	require.Equal(t, version, s.progress(t)["source_version"])
}

func availableCatalogueColumnSource(t *testing.T, resolver authz.Resolver) (catalogueSourceScenario, string) {
	t.Helper()
	s := newCatalogueSourceScenarioWithResolver(t, resolver)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	return s, fmt.Sprintf("%s/source/columns?source_version=%.0f&sheet_name=", s.path, s.progress(t)["source_version"])
}

func TestCatalogueImportSourceColumnsRejectUnscannedStaleAndMalformedSelectorsBeforeStorage(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	var reads atomic.Int64
	s.cloud.AfterReleasedRead(func() { reads.Add(1) })
	pending := do(s.r, "GET", fmt.Sprintf("%s/source/columns?source_version=%.0f&sheet_name=", s.path, s.progress(t)["source_version"]), "reader", "")
	require.Equal(t, 409, pending.Code, pending.Body.String())
	require.Zero(t, reads.Load())
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	reads.Store(0)
	s.cloud.AfterReleasedRead(func() { reads.Add(1) })
	version := s.progress(t)["source_version"]
	v := fmt.Sprintf("%.0f", version)
	query := "source_version=" + v + "&sheet_name="
	for _, invalid := range []string{
		"source_version=" + v, "sheet_name=", "source_version=0&sheet_name=",
		"source_version=0" + v + "&sheet_name=", "source_version=9007199254740992&sheet_name=",
		"source_version=4.0&sheet_name=", query + "&source_version=" + v, query + "&sheet_name=Other",
		query + "&actor_subject=user-other", "source_version=" + v + "&sheet_name=%00",
		"source_version=" + v + "&sheet_name=%FF", "source_version=" + v + "&sheet_name=%20",
		query + strings.Repeat("x", 4097),
	} {
		result := do(s.r, "GET", s.path+"/source/columns?"+invalid, "reader", "")
		require.Equal(t, 400, result.Code, result.Body.String())
		require.NotContains(t, result.Body.String(), `"header":`)
	}
	for _, selector := range []string{fmt.Sprintf("source_version=%.0f&sheet_name=", version.(float64)-1), query + "CSV"} {
		result := do(s.r, "GET", s.path+"/source/columns?"+selector, "reader", "")
		require.Equal(t, 409, result.Code, result.Body.String())
	}
	for _, token := range []string{"foreign", "sibling", "denied"} {
		result := do(s.r, "GET", s.path+"/source/columns?"+query, token, "")
		require.Contains(t, []int{403, 404}, result.Code, result.Body.String())
		require.NotContains(t, result.Body.String(), `"header":`)
	}
	otherOutlet := uuid.Must(uuid.NewV7()).String()
	otherRoot := "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + otherOutlet
	created := do(s.r, "PUT", otherRoot, "editor", `{"code":"TEST-SECOND","name":"TEST Second Outlet","country_code":"IN","timezone":"Asia/Kolkata"}`)
	require.Equal(t, 200, created.Code, created.Body.String())
	grant := do(s.r, "PUT", otherRoot+"/access/user-reader", "editor", `{"level":"reader"}`)
	require.Equal(t, 200, grant.Code, grant.Body.String())
	access := do(s.r, "GET", otherRoot+"/access", "reader", "")
	require.Equal(t, 200, access.Code, access.Body.String())
	wrongOutlet := do(s.r, "GET", strings.Replace(s.path, pharmaOutlet, otherOutlet, 1)+"/source/columns?"+query, "reader", "")
	require.Equal(t, 404, wrongOutlet.Code, wrongOutlet.Body.String())
	unknownBatch := do(s.r, "GET", strings.Replace(s.path, s.input.BatchID, uuid.Must(uuid.NewV7()).String(), 1)+"/source/columns?"+query, "reader", "")
	require.Equal(t, 404, unknownBatch.Code, unknownBatch.Body.String())
	require.Zero(t, reads.Load())
	good := do(s.r, "GET", s.path+"/source/columns?"+query, "reader", "")
	require.Equal(t, 200, good.Code, good.Body.String())
	require.EqualValues(t, 1, reads.Load())
	require.Equal(t, "no-store", good.Header().Get("Cache-Control"))
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_previews").Count(&count).Error; err != nil {
			return err
		}
		require.Zero(t, count)
		return nil
	}))
}

type catalogueColumnAuthority struct{ withdrawn atomic.Bool }

func (a *catalogueColumnAuthority) Resolve(_ context.Context, _, _ string) (authz.PermissionSet, error) {
	permissions := []authz.Permission{pharmacy.PermCatalogueWrite, pharmacy.PermAccessManage}
	if !a.withdrawn.Load() {
		permissions = append(permissions, pharmacy.PermCatalogueRead)
	}
	return authz.NewPermissionSet(permissions...), nil
}
func TestCatalogueImportSourceColumnsRecheckIAMAfterPrivateStorage(t *testing.T) {
	authority := &catalogueColumnAuthority{}
	s, path := availableCatalogueColumnSource(t, authority)
	s.cloud.AfterReleasedRead(func() { authority.withdrawn.Store(true) })
	denied := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 403, denied.Code, denied.Body.String())
	require.NotContains(t, denied.Body.String(), `"header":`)
	authority.withdrawn.Store(false)
	recovered := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
}
func TestCatalogueImportSourceColumnsRecheckOutletAccessAfterPrivateStorage(t *testing.T) {
	s, path := availableCatalogueColumnSource(t, nil)
	var revoked atomic.Int64
	s.cloud.AfterReleasedRead(func() {
		result := do(s.r, "DELETE", "/v1/pharmacy/pharmacies/"+pharmaOrganization+"/outlets/"+pharmaOutlet+"/access/user-reader", "editor", "")
		revoked.Store(int64(result.Code))
	})
	denied := do(s.r, "GET", path, "reader", "")
	require.EqualValues(t, 200, revoked.Load())
	require.Equal(t, 404, denied.Code, denied.Body.String())
	require.NotContains(t, denied.Body.String(), `"header":`)
	grantCatalogue(t, s.r, "user-reader", "reader")
	recovered := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
}
func TestCatalogueImportSourceColumnsDoNotDiscloseHeadersWhenFinalAuditFails(t *testing.T) {
	s, path := availableCatalogueColumnSource(t, nil)
	faults := make(chan error, 1)
	s.cloud.AfterReleasedRead(func() {
		faults <- s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_source_columns_audit_fault", SQL: `CREATE FUNCTION test_source_columns_audit_fault()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.action='catalogue_import_source_columns_read'THEN RAISE EXCEPTION 'TEST private header audit failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_source_columns_audit_fault BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_source_columns_audit_fault();`}})
	})
	failed := do(s.r, "GET", path, "reader", "")
	select {
	case fault := <-faults:
		require.NoError(t, fault)
	default:
		t.Fatal("Final-audit fault was not installed after the private read")
	}
	require.Equal(t, 503, failed.Code, failed.Body.String())
	require.NotContains(t, failed.Body.String(), `"header":`)
	require.NotContains(t, failed.Body.String(), "TEST private")
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_source_columns_audit_recover", SQL: `DROP TRIGGER test_source_columns_audit_fault ON audit_events;`}}))
	recovered := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
}
func TestCatalogueImportSourceColumnsRefuseUnavailableAndChangedReleasedBytes(t *testing.T) {
	s, path := availableCatalogueColumnSource(t, nil)
	s.cloud.DenyReads(true)
	denied := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 503, denied.Code, denied.Body.String())
	require.NotContains(t, denied.Body.String(), `"header":`)
	s.cloud.DenyReads(false)
	changedBytes := []byte(strings.Replace(string(catalogueSourceCSV), "TEST-001", "TEST-999", 1))
	require.Len(t, changedBytes, len(catalogueSourceCSV))
	s.cloud.CorruptReleased(changedBytes)
	changed := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 503, changed.Code, changed.Body.String())
	require.NotContains(t, changed.Body.String(), "TEST private")
	require.NotContains(t, changed.Body.String(), `"header":`)
	s.cloud.CorruptReleased(catalogueSourceCSV)
	recovered := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
}
func TestCatalogueImportSourceColumnsUseTheExplicitCleanWorksheet(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	workbook := excelize.NewFile()
	defer func() { require.NoError(t, workbook.Close()) }()
	require.NoError(t, workbook.SetCellValue("Sheet1", "A1", "First column"))
	_, err := workbook.NewSheet("Stock α")
	require.NoError(t, err)
	require.NoError(t, workbook.SetCellValue("Stock α", "A1", " Item code "))
	require.NoError(t, workbook.SetCellValue("Stock α", "B1", "Label"))
	require.NoError(t, workbook.SetCellValue("Stock α", "A2", "TEST-002"))
	require.NoError(t, workbook.SetCellValue("Stock α", "B2", "TEST private second sheet value"))
	buffer, err := workbook.WriteToBuffer()
	require.NoError(t, err)
	content := buffer.Bytes()
	mime := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	path, batch, file, _ := createCatalogueSource(t, s.r, content, mime)
	upload := uploadCatalogueSource(s.r, path, "editor", mime, content)
	require.Equal(t, 202, upload.Code, upload.Body.String())
	s.path = path
	s.input.BatchID = batch
	s.input.FileID = file
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	version := s.progress(t)["source_version"]
	base := fmt.Sprintf("%s/source/columns?source_version=%.0f&sheet_name=", path, version)
	result := do(s.r, "GET", base+"Stock+%CE%B1", "reader", "")
	require.Equal(t, 200, result.Code, result.Body.String())
	var description pharmacy.CatalogueImportSourceColumns
	require.NoError(t, json.Unmarshal(result.Body.Bytes(), &description))
	require.Equal(t, "Stock α", description.SheetName)
	require.Equal(t, []pharmacy.CatalogueImportSourceColumn{{Position: 1, Header: "Item code"}, {Position: 2, Header: "Label"}}, description.Columns)
	require.NotContains(t, result.Body.String(), "TEST private second sheet value")
	for _, sheet := range []string{"", "stock+%CE%B1", "Unknown"} {
		wrong := do(s.r, "GET", base+sheet, "reader", "")
		require.Equal(t, 409, wrong.Code, wrong.Body.String())
	}
}
