package pharmacy_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCatalogueImportPreviewConflictCannotCommitAnEarlierInflightOriginal(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}]}`, s.progress(t)["source_version"])
	original := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	paused, resume := make(chan struct{}), make(chan struct{})
	var release sync.Once
	defer release.Do(func() { close(resume) })
	s.cloud.AfterReleasedRead(func() {
		close(paused)
		select {
		case <-resume:
		case <-t.Context().Done():
		}
	})
	defer s.cloud.AfterReleasedRead(nil)
	pending := make(chan *httptest.ResponseRecorder, 1)
	go func() { pending <- do(s.r, "PUT", original, "editor", body) }()
	deadline := time.NewTimer(30 * time.Second)
	defer deadline.Stop()
	select {
	case <-paused:
	case <-deadline.C:
		t.Fatal("Original source read did not reach the controlled barrier")
	}
	next := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	committed := do(s.r, "PUT", next, "editor", body)
	require.Equal(t, 201, committed.Code, committed.Body.String())
	refused := do(s.r, "PUT", original, "editor", body)
	require.Equal(t, 409, refused.Code, refused.Body.String())
	require.Contains(t, refused.Body.String(), `"error":"catalogue_import_conflict"`)
	release.Do(func() { close(resume) })
	select {
	case completed := <-pending:
		require.Equal(t, 409, completed.Code, completed.Body.String())
	case <-deadline.C:
		t.Fatal("Earlier original command did not finish after release")
	}
	require.Equal(t, 404, do(s.r, "GET", original, "editor", "").Code)
	corrected := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	correctedBody := strings.Replace(body, `"expected_preview_version":0`, `"expected_preview_version":1`, 1)
	require.Equal(t, 201, do(s.r, "PUT", corrected, "editor", correctedBody).Code)
	require.Equal(t, 409, do(s.r, "PUT", original, "editor", body).Code)
	require.Equal(t, 404, do(s.r, "GET", original, "editor", "").Code)
	rows := do(s.r, "GET", original+"/rows", "reader", "")
	require.Equal(t, 404, rows.Code, rows.Body.String())
}
