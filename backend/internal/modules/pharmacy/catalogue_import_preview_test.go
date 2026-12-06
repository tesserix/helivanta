package pharmacy_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tesserix/helivanta/pkg/tenantdb"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	pharmacy "github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // own module public input and receipt models under test
	"github.com/tesserix/helivanta/pkg/authz"
	"gorm.io/gorm"
)

func TestCatalogueImportPreviewRetainsCleanSourceLineageAndMappedRows(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	version := s.progress(t)["source_version"]
	id := uuid.Must(uuid.NewV7())
	path := s.path + "/previews/" + id.String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, version)
	created := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 201, created.Code, created.Body.String())
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &receipt))
	require.Equal(t, id.String(), receipt["id"])
	require.Equal(t, version, receipt["source_version"])
	require.Equal(t, s.input.FileID, receipt["file_id"])
	require.Equal(t, "", receipt["sheet_name"])
	require.Equal(t, float64(1), receipt["preview_version"])
	require.Equal(t, float64(1), receipt["row_count"])
	require.Equal(t, "staged", receipt["status"])
	reader := s.r
	recovered := do(reader, "GET", path, "reader", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, created.Body.String(), recovered.Body.String())
	rows := do(reader, "GET", path+"/rows", "reader", "")
	require.Equal(t, 200, rows.Code, rows.Body.String())
	var page struct {
		Data []pharmacy.CatalogueImportPreviewRow `json:"data"`
		Page struct {
			NextCursor *string `json:"next_cursor"`
			HasMore    bool    `json:"has_more"`
		} `json:"page"`
	}
	require.NoError(t, json.Unmarshal(rows.Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.Equal(t, 2, page.Data[0].SourceRow)
	require.Equal(t, "TEST-001", page.Data[0].LocalCode)
	require.Contains(t, page.Data[0].Fields, pharmacy.CatalogueImportMappedCell{Field: "brand_name", Kind: "text", Text: "TEST private item"})
	require.Empty(t, page.Data[0].SourceIssues)
	require.Empty(t, page.Data[0].Concerns)
	require.Nil(t, page.Page.NextCursor)
	require.False(t, page.Page.HasMore)
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_previews").Where("id=?", id).Count(&count).Error; err != nil {
			return err
		}
		require.Equal(t, int64(1), count)
		return nil
	}))
	require.Equal(t, version, s.progress(t)["source_version"])
}

type cataloguePreviewAuthority struct{ withdrawn atomic.Bool }

func (a *cataloguePreviewAuthority) Resolve(_ context.Context, _, _ string) (authz.PermissionSet, error) {
	if a.withdrawn.Load() {
		return authz.NewPermissionSet(pharmacy.PermCatalogueRead, pharmacy.PermAccessManage), nil
	}
	return authz.NewPermissionSet(pharmacy.PermCatalogueRead, pharmacy.PermCatalogueWrite, pharmacy.PermAccessManage), nil
}

func TestCatalogueImportPreviewRechecksIAMAfterReadingPrivateSource(t *testing.T) {
	authority := &cataloguePreviewAuthority{}
	s := newCatalogueSourceScenarioWithResolver(t, authority)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	id := uuid.Must(uuid.NewV7())
	path := s.path + "/previews/" + id.String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, s.progress(t)["source_version"])
	s.cloud.AfterReleasedRead(func() { authority.withdrawn.Store(true) })
	denied := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 403, denied.Code, denied.Body.String())
	require.NotContains(t, denied.Body.String(), "TEST private item")
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_previews").Count(&count).Error; err != nil {
			return err
		}
		require.Zero(t, count)
		return nil
	}))
	authority.withdrawn.Store(false)
	retried := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 201, retried.Code, retried.Body.String())
}

func TestCatalogueImportPreviewConcurrentReplayRetainsOriginalAfterNewRevision(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	id := uuid.Must(uuid.NewV7())
	path := s.path + "/previews/" + id.String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, s.progress(t)["source_version"])
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 4)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results <- do(s.r, "PUT", path, "editor", body)
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	var original string
	created := 0
	for result := range results {
		require.Contains(t, []int{200, 201}, result.Code, result.Body.String())
		if result.Code == 201 {
			created++
		}
		if original == "" {
			original = result.Body.String()
		}
		require.JSONEq(t, original, result.Body.String())
	}
	require.Equal(t, 1, created)
	nextPath := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	nextBody := strings.Replace(body, `"expected_preview_version":0`, `"expected_preview_version":1`, 1)
	next := do(s.r, "PUT", nextPath, "editor", nextBody)
	require.Equal(t, 201, next.Code, next.Body.String())
	recovered := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, original, recovered.Body.String())
	changed := do(s.r, "PUT", path, "editor", nextBody)
	require.Equal(t, 409, changed.Code, changed.Body.String())
	stale := do(s.r, "PUT", s.path+"/previews/"+uuid.Must(uuid.NewV7()).String(), "editor", body)
	require.Equal(t, 409, stale.Code, stale.Body.String())
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_previews").Count(&count).Error; err != nil {
			return err
		}
		require.Equal(t, int64(2), count)
		return nil
	}))
}

func TestCatalogueImportPreviewPrivateReadsAndWritesFailWhenAuditIsUnavailable(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	path := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, s.progress(t)["source_version"])
	original := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 201, original.Code, original.Body.String())
	for _, token := range []string{"foreign", "sibling", "denied"} {
		for _, suffix := range []string{"", "/rows"} {
			result := do(s.r, "GET", path+suffix, token, "")
			require.Contains(t, []int{403, 404}, result.Code, result.Body.String())
			require.NotContains(t, result.Body.String(), "TEST private item")
		}
	}
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_preview_audit_failure", SQL: `CREATE FUNCTION test_preview_audit_failure()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.resource_type IN ('pharmacy_catalogue_import_previews','pharmacy_catalogue_import_preview_rows')THEN RAISE EXCEPTION 'TEST private audit failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_preview_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_preview_audit_failure();`}}))
	for _, suffix := range []string{"", "/rows"} {
		result := do(s.r, "GET", path+suffix, "reader", "")
		require.Equal(t, 503, result.Code, result.Body.String())
		require.NotContains(t, result.Body.String(), "TEST private")
	}
	replay := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 503, replay.Code, replay.Body.String())
	nextPath := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	nextBody := strings.Replace(body, `"expected_preview_version":0`, `"expected_preview_version":1`, 1)
	failed := do(s.r, "PUT", nextPath, "editor", nextBody)
	require.Equal(t, 503, failed.Code, failed.Body.String())
	require.NotContains(t, failed.Body.String(), "TEST private")
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		for _, table := range []string{"pharmacy_catalogue_import_previews", "pharmacy_catalogue_import_preview_rows"} {
			var count int64
			if err := tx.Table(table).Count(&count).Error; err != nil {
				return err
			}
			require.Equal(t, int64(1), count, table)
		}
		return nil
	}))
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_preview_audit_recovery", SQL: `DROP TRIGGER test_preview_audit_failure ON audit_events;`}}))
	recovered := do(s.r, "GET", path, "reader", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, original.Body.String(), recovered.Body.String())
	retry := do(s.r, "PUT", nextPath, "editor", nextBody)
	require.Equal(t, 201, retry.Code, retry.Body.String())
}

func TestCatalogueImportPreviewPersistsTenThousandRowsAndBoundsPages(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	var data strings.Builder
	data.WriteString("Code,Label\n")
	for row := 0; row < 10000; row++ {
		fmt.Fprintf(&data, "TEST-%05d,%s\n", row, strings.Repeat("x", 500))
	}
	path, batch, file, _ := createCatalogueSource(t, s.r, []byte(data.String()), "text/csv")
	uploaded := uploadCatalogueSource(s.r, path, "editor", "text/csv", []byte(data.String()))
	require.Equal(t, 202, uploaded.Code, uploaded.Body.String())
	s.path = path
	s.input.BatchID = batch
	s.input.FileID = file
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	previewPath := path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, s.progress(t)["source_version"])
	started := time.Now()
	created := do(s.r, "PUT", previewPath, "editor", body)
	t.Logf("Persisted 10000 rows from %d-byte CSV in %s", data.Len(), time.Since(started))
	require.Equal(t, 201, created.Code, created.Body.String())
	var receipt pharmacy.CatalogueImportPreview
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &receipt))
	require.Equal(t, 10000, receipt.RowCount)
	require.Zero(t, receipt.BlockingRowCount)
	var previous []uuid.UUID
	cursor := ""
	for range 2 {
		result := do(s.r, "GET", previewPath+"/rows?limit=2"+cursor, "reader", "")
		require.Equal(t, 200, result.Code, result.Body.String())
		var page struct {
			Data []pharmacy.CatalogueImportPreviewRow `json:"data"`
			Page struct {
				NextCursor *string `json:"next_cursor"`
				HasMore    bool    `json:"has_more"`
			} `json:"page"`
		}
		require.NoError(t, json.Unmarshal(result.Body.Bytes(), &page))
		require.Len(t, page.Data, 2)
		require.True(t, page.Page.HasMore)
		require.NotNil(t, page.Page.NextCursor)
		for _, row := range page.Data {
			require.NotContains(t, previous, row.ID)
			require.GreaterOrEqual(t, row.SourceRow, 2)
			require.LessOrEqual(t, row.SourceRow, 10001)
			previous = append(previous, row.ID)
		}
		cursor = "&cursor=" + *page.Page.NextCursor
	}
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_preview_rows").Where("preview_id=?", receipt.ID).Count(&count).Error; err != nil {
			return err
		}
		require.Equal(t, int64(10000), count)
		return nil
	}))
}

func TestCatalogueImportPreviewCommandIDCannotRaceAcrossBatches(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	processor := s.processor(t, "stream: OK\x00")
	id := uuid.Must(uuid.NewV7())
	paths := make([]string, 4)
	bodies := make([]string, 4)
	for i := range paths {
		path, batch, file, _ := createCatalogueSource(t, s.r, catalogueSourceCSV, "text/csv")
		uploaded := uploadCatalogueSource(s.r, path, "editor", "text/csv", catalogueSourceCSV)
		require.Equal(t, 202, uploaded.Code, uploaded.Body.String())
		current := s
		current.path = path
		current.input.BatchID = batch
		current.input.FileID = file
		status, err := processor.Process(t.Context(), current.input)
		require.NoError(t, err)
		require.Equal(t, "available", status)
		paths[i] = path + "/previews/" + id.String()
		bodies[i] = fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, current.progress(t)["source_version"])
	}
	paused := make(chan struct{}, len(paths))
	resume := make(chan struct{})
	var release sync.Once
	defer release.Do(func() { close(resume) })
	s.cloud.AfterReleasedReads(len(paths), func() {
		select {
		case paused <- struct{}{}:
		case <-t.Context().Done():
			return
		}
		select {
		case <-resume:
		case <-t.Context().Done():
		}
	})
	defer s.cloud.AfterReleasedRead(nil)
	results := make(chan *httptest.ResponseRecorder, len(paths))
	for i := range paths {
		go func() { results <- do(s.r, "PUT", paths[i], "editor", bodies[i]) }()
	}
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	for range paths {
		select {
		case <-paused:
		case <-deadline.C:
			t.Fatal("Concurrent source reads did not reach the controlled barrier")
		}
	}
	release.Do(func() { close(resume) })
	outcomes := make([]*httptest.ResponseRecorder, 0, len(paths))
	for range paths {
		select {
		case result := <-results:
			outcomes = append(outcomes, result)
		case <-deadline.C:
			t.Fatal("Concurrent preview commands did not finish")
		}
	}
	created := 0
	for _, result := range outcomes {
		require.Contains(t, []int{201, 409}, result.Code, result.Body.String())
		if result.Code == 201 {
			created++
		}
	}
	require.Equal(t, 1, created)
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_previews").Where("id=?", id).Count(&count).Error; err != nil {
			return err
		}
		require.Equal(t, int64(1), count)
		return nil
	}))
}

func TestCatalogueImportPreviewRechecksOutletGrantAfterPrivateSourceRead(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	path := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"}]}`, s.progress(t)["source_version"])
	var grantStatus atomic.Int64
	s.cloud.AfterReleasedRead(func() {
		result := do(s.r, "PUT", "/v1/pharmacy/pharmacies/"+pharmaOrganization+"/outlets/"+pharmaOutlet+"/access/user-editor", "editor", `{"level":"reader"}`)
		grantStatus.Store(int64(result.Code))
	})
	denied := do(s.r, "PUT", path, "editor", body)
	require.EqualValues(t, 200, grantStatus.Load())
	require.Equal(t, 404, denied.Code, denied.Body.String())
	require.NotContains(t, denied.Body.String(), "TEST private item")
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_previews").Count(&count).Error; err != nil {
			return err
		}
		require.Zero(t, count)
		return nil
	}))
	grantCatalogue(t, s.r, "user-editor", "editor")
	recovered := do(s.r, "PUT", path, "editor", body)
	require.Equal(t, 201, recovered.Code, recovered.Body.String())
	grantCatalogue(t, s.r, "user-sibling", "editor")
	otherActor := do(s.r, "PUT", path, "sibling", body)
	require.Equal(t, 409, otherActor.Code, otherActor.Body.String())
	require.NotContains(t, otherActor.Body.String(), "TEST private item")
	readerWrite := do(s.r, "PUT", path, "reader", body)
	require.Equal(t, 404, readerWrite.Code, readerWrite.Body.String())
}
