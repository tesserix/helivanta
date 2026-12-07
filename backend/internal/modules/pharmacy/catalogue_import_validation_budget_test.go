//go:build cataloguevalidationbudget

package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCatalogueImportValidationBudgetAccountsFor5000Rows(t *testing.T) {
	const total = 5000
	setupStarted := time.Now()
	s, path := catalogueProcessingFixture(t, catalogueMatchedCSV(total))
	started := time.Now()
	for offset := 0; offset < total; offset += 100 {
		response := do(s.r, "PUT", path+"/chunks/"+uuid.Must(uuid.NewV7()).String(), "editor", fmt.Sprintf(`{"expected_offset":%d}`, offset))
		require.Equal(t, 201, response.Code, "offset %d: %s", offset, response.Body.String())
		var chunk struct{ RowCount, NextOffset, MatchedRowCount int }
		// Read the actual snake-case wire fields, not an inferred elapsed-job state.
		var wire map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &wire))
		require.NoError(t, json.Unmarshal(wire["row_count"], &chunk.RowCount))
		require.NoError(t, json.Unmarshal(wire["next_offset"], &chunk.NextOffset))
		require.NoError(t, json.Unmarshal(wire["matched_row_count"], &chunk.MatchedRowCount))
		require.Equal(t, 100, chunk.RowCount)
		require.Equal(t, offset+100, chunk.NextOffset)
		require.Equal(t, 100, chunk.MatchedRowCount)
	}
	elapsed := time.Since(started)
	progress := do(s.r, "GET", path+"/progress", "editor", "")
	require.Equal(t, 200, progress.Code, progress.Body.String())
	var actual map[string]any
	require.NoError(t, json.Unmarshal(progress.Body.Bytes(), &actual))
	require.Equal(t, float64(total), actual["processed_row_count"])
	require.Equal(t, true, actual["processing_complete"])
	require.Equal(t, "review_required", actual["state"])
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		for table, want := range map[string]int64{"pharmacy_catalogue_import_validation_chunks": 50, "pharmacy_catalogue_import_validation_rows": total, "pharmacy_catalogue_products": 0} {
			var n int64
			if err := tx.Table(table).Count(&n).Error; err != nil {
				return err
			}
			require.Equal(t, want, n, table)
		}
		return nil
	}))
	metrics := map[string]any{"rows": total, "chunks": 50, "identity_processing_ms": elapsed.Milliseconds(), "setup_and_identity_ms": time.Since(setupStarted).Milliseconds(), "budget_ms": (5 * time.Minute).Milliseconds(), "processing_complete": true, "state": "review_required", "scope": "synthetic repeated-pack identity processing; not full importer or customer automatch acceptance"}
	encoded, err := json.MarshalIndent(metrics, "", "  ")
	require.NoError(t, err)
	t.Logf("identity processing metrics: %s", encoded)
	if dir := os.Getenv("CATALOGUE_VALIDATION_ARTIFACT_DIR"); dir != "" {
		require.NoError(t, os.MkdirAll(dir, 0700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "identity-budget.json"), encoded, 0600))
	}
	require.Less(t, elapsed, 5*time.Minute, "Identity processing alone must fit inside the full validation budget")
}
