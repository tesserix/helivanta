package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	pharmacy "github.com/tesserix/helivanta/internal/modules/pharmacy"                  //nolint:depguard // own processing owner under test
	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract" //nolint:depguard // own data-only contract
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/attachments"
)

func catalogueProcessingFixture(t *testing.T, csv string) (catalogueSourceScenario, string) {
	t.Helper()
	r, db, cloud := catalogueImportSourceHarnessWithResolver(t, nil, testutil.CatalogueSourceModule(), pharmacy.New())
	data := []byte(csv)
	path, batch, file, _ := createCatalogueSource(t, r, data, "text/csv")
	uploaded := uploadCatalogueSource(r, path, "editor", "text/csv", data)
	require.Equal(t, 202, uploaded.Code, uploaded.Body.String())
	files, err := attachments.NewGCS(cloud.Client, cloud.Quarantine, cloud.Released)
	require.NoError(t, err)
	s := catalogueSourceScenario{r: r, db: db, cloud: cloud, files: files, path: path, input: pharmacycontract.CatalogueSourceScanInput{TenantID: testutil.TenantA, OutletID: pharmaOutlet, BatchID: batch, FileID: file, ScanAttempt: 1}}
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	testutil.PublishCatalogueSource(t, db, "active")
	preview := path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	mapping := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"GTIN","field":"gtin"},{"header":"Brand","field":"brand_name"},{"header":"Form","field":"dosage_form"},{"header":"Strength","field":"strength"},{"header":"Pack","field":"pack_size"},{"header":"Unit","field":"unit_of_issue"}]}`, s.progress(t)["source_version"])
	prepared := do(r, "PUT", preview, "editor", mapping)
	require.Equal(t, 201, prepared.Code, prepared.Body.String())
	validation := preview + "/validations/" + uuid.Must(uuid.NewV7()).String()
	manifest := do(r, "PUT", validation, "editor", `{"preview_version":1,"expected_version":0}`)
	require.Equal(t, 201, manifest.Code, manifest.Body.String())
	return s, validation
}

func TestCatalogueImportValidationProcessesEveryRowAcrossRecoveredBoundedChunks(t *testing.T) {
	var csv strings.Builder
	csv.WriteString("Code,GTIN,Brand,Form,Strength,Pack,Unit\n")
	for i := range 101 {
		gtin := "8901234567890"
		if i == 100 {
			gtin = "8901234567891"
		}
		fmt.Fprintf(&csv, "TEST-%03d,%s,TEST Stock,capsule,500 mg,10,capsule\n", i, gtin)
	}
	s, validation := catalogueProcessingFixture(t, csv.String())
	before := selectionPharmacyEvents(t, s.db)
	firstPath := validation + "/chunks/" + uuid.Must(uuid.NewV7()).String()
	first := do(s.r, "PUT", firstPath, "editor", `{"expected_offset":0}`)
	require.Equal(t, 201, first.Code, first.Body.String())
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(first.Body.Bytes(), &receipt))
	require.Equal(t, float64(100), receipt["row_count"])
	require.Equal(t, float64(100), receipt["next_offset"])
	require.Equal(t, float64(100), receipt["matched_row_count"])
	require.Equal(t, float64(0), receipt["rejected_row_count"])
	require.Len(t, receipt["rows"], 100)
	recovered := do(s.r, "GET", firstPath, "editor", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, first.Body.String(), recovered.Body.String())
	replay := do(s.r, "PUT", firstPath, "editor", `{"expected_offset":0}`)
	require.Equal(t, 200, replay.Code, replay.Body.String())
	require.JSONEq(t, first.Body.String(), replay.Body.String())
	duplicate := do(s.r, "PUT", validation+"/chunks/"+uuid.Must(uuid.NewV7()).String(), "editor", `{"expected_offset":0}`)
	require.Equal(t, 409, duplicate.Code, duplicate.Body.String())
	progress := do(s.r, "GET", validation+"/progress", "editor", "")
	require.Equal(t, 200, progress.Code, progress.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(progress.Body.Bytes(), &body))
	require.Equal(t, "processing", body["state"])
	require.Equal(t, float64(100), body["processed_row_count"])
	require.Equal(t, false, body["processing_complete"])
	secondPath := validation + "/chunks/" + uuid.Must(uuid.NewV7()).String()
	second := do(s.r, "PUT", secondPath, "editor", `{"expected_offset":100}`)
	require.Equal(t, 201, second.Code, second.Body.String())
	require.NoError(t, json.Unmarshal(second.Body.Bytes(), &receipt))
	require.Equal(t, float64(1), receipt["row_count"])
	require.Equal(t, float64(101), receipt["next_offset"])
	require.Equal(t, float64(1), receipt["rejected_row_count"])
	complete := do(s.r, "GET", validation+"/progress", "editor", "")
	require.Equal(t, 200, complete.Code, complete.Body.String())
	require.NoError(t, json.Unmarshal(complete.Body.Bytes(), &body))
	require.Equal(t, "review_required", body["state"])
	require.Equal(t, true, body["processing_complete"])
	require.Equal(t, float64(101), body["processed_row_count"])
	require.Equal(t, float64(100), body["matched_row_count"])
	require.Equal(t, float64(1), body["rejected_row_count"])
	var page struct {
		Data []map[string]any `json:"data"`
		Page struct {
			HasMore    bool    `json:"has_more"`
			NextCursor *string `json:"next_cursor"`
		} `json:"page"`
	}
	rows := do(s.r, "GET", validation+"/rows?limit=100", "editor", "")
	require.Equal(t, 200, rows.Code, rows.Body.String())
	require.NoError(t, json.Unmarshal(rows.Body.Bytes(), &page))
	require.Len(t, page.Data, 100)
	require.True(t, page.Page.HasMore)
	require.NotNil(t, page.Page.NextCursor)
	next := do(s.r, "GET", validation+"/rows?limit=100&cursor="+url.QueryEscape(*page.Page.NextCursor), "editor", "")
	require.Equal(t, 200, next.Code, next.Body.String())
	require.NoError(t, json.Unmarshal(next.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.False(t, page.Page.HasMore)
	require.Equal(t, float64(102), page.Data[0]["source_row"])
	require.Equal(t, "invalid", page.Data[0]["status"])
	if directory := os.Getenv("CATALOGUE_VALIDATION_ARTIFACT_DIR"); directory != "" {
		require.NoError(t, os.MkdirAll(directory, 0700))
		for name, data := range map[string][]byte{"chunk-first.json": first.Body.Bytes(), "chunk-last.json": second.Body.Bytes(), "progress.json": complete.Body.Bytes()} {
			require.NoError(t, os.WriteFile(filepath.Join(directory, name), data, 0600))
		}
	}
	for _, suffix := range []string{"/progress", "/rows?limit=1"} {
		denied := do(s.r, "GET", validation+suffix, "foreign", "")
		require.Equal(t, 404, denied.Code, denied.Body.String())
	}
	require.Equal(t, before, selectionPharmacyEvents(t, s.db), "Identity results never publish catalogue or stock effects")
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		for table, want := range map[string]int64{"pharmacy_catalogue_import_validation_chunks": 2, "pharmacy_catalogue_import_validation_rows": 101, "pharmacy_catalogue_products": 0} {
			var count int64
			if err := tx.Table(table).Count(&count).Error; err != nil {
				return err
			}
			require.Equal(t, want, count, table)
		}
		return nil
	}))
}
