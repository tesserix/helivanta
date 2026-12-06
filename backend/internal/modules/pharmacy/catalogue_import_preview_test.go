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
