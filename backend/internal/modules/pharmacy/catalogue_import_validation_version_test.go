package pharmacy_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestCatalogueImportValidationVersionPreservesLegacyReceiptsWithoutMixingAlgorithms(t *testing.T) {
	for _, legacyVersion := range []string{"catalogue-identity-v1", "catalogue-identity-v2"} {
		t.Run(legacyVersion, func(t *testing.T) {
			s, original := catalogueProcessingFixture(t, catalogueMatchedCSV(101))
			firstID := uuid.Must(uuid.NewV7()).String()
			first := do(s.r, "PUT", original+"/chunks/"+firstID, "editor", `{"expected_offset":0}`)
			require.Equal(t, 201, first.Code, first.Body.String())
			var current map[string]any
			require.NoError(t, json.Unmarshal(first.Body.Bytes(), &current))
			require.Equal(t, "catalogue-identity-v3", current["validator_version"])
			preview := original[:strings.LastIndex(original, "/validations/")]
			legacyID, legacyChunk := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
			legacy := preview + "/validations/" + legacyID
			prepared := do(s.r, "PUT", legacy, "editor", `{"preview_version":1,"expected_version":1}`)
			require.Equal(t, 201, prepared.Code, prepared.Body.String())
			// Install retained prior-algorithm evidence through the same forced SQL admission and completion guards.
			require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
				if err := tx.Exec(`SELECT set_config('app.pharmacy_catalogue_source_snapshot',(snapshot->'source_snapshot')::text,true)
FROM pharmacy_catalogue_import_validation_chunks WHERE id=?`, firstID).Error; err != nil {
					return err
				}
				var at time.Time
				if err := tx.Raw("SELECT clock_timestamp()").Scan(&at).Error; err != nil {
					return err
				}
				if err := tx.Exec(`INSERT INTO pharmacy_catalogue_import_validation_chunks
(id,tenant_id,outlet_id,validation_id,preview_id,actor_subject,start_offset,row_count,matched_row_count,review_row_count,rejected_row_count,request_hash,proposal_sha256,snapshot,created_at)
SELECT ?::uuid,tenant_id,outlet_id,?::uuid,preview_id,actor_subject,start_offset,row_count,matched_row_count,review_row_count,rejected_row_count,request_hash,proposal_sha256,
snapshot||jsonb_build_object('id',?::text,'validation_id',?::text,'validator_version',?::text,'created_at',?::text),?::timestamptz
FROM pharmacy_catalogue_import_validation_chunks WHERE id=?`, legacyChunk, legacyID, legacyChunk, legacyID, legacyVersion, at.UTC().Format(time.RFC3339Nano), at, firstID).Error; err != nil {
					return err
				}
				return tx.Exec(`INSERT INTO pharmacy_catalogue_import_validation_rows
(id,tenant_id,outlet_id,validation_id,chunk_id,preview_id,actor_subject,ordinal,snapshot,created_at)
SELECT id,tenant_id,outlet_id,?::uuid,?::uuid,preview_id,actor_subject,ordinal,snapshot,?::timestamptz
FROM pharmacy_catalogue_import_validation_rows WHERE validation_id=?`, legacyID, legacyChunk, at, original[len(original)-36:]).Error
			}))
			legacyPath := legacy + "/chunks/" + legacyChunk
			recovered := do(s.r, "GET", legacyPath, "editor", "")
			require.Equal(t, 200, recovered.Code, recovered.Body.String())
			var retained map[string]any
			require.NoError(t, json.Unmarshal(recovered.Body.Bytes(), &retained))
			require.Equal(t, legacyVersion, retained["validator_version"])
			require.Equal(t, current["rows"], retained["rows"])
			replay := do(s.r, "PUT", legacyPath, "editor", `{"expected_offset":0}`)
			require.Equal(t, 200, replay.Code, replay.Body.String())
			require.JSONEq(t, recovered.Body.String(), replay.Body.String())
			progress := do(s.r, "GET", legacy+"/progress", "editor", "")
			require.Equal(t, 200, progress.Code, progress.Body.String())
			var state map[string]any
			require.NoError(t, json.Unmarshal(progress.Body.Bytes(), &state))
			require.Equal(t, "input_changed", state["state"])
			require.Equal(t, legacyVersion, state["validator_version"])
			require.Equal(t, float64(100), state["processed_row_count"])
			refused := do(s.r, "PUT", legacy+"/chunks/"+uuid.Must(uuid.NewV7()).String(), "editor", `{"expected_offset":100}`)
			require.Equal(t, 409, refused.Code, refused.Body.String())
			again := do(s.r, "GET", legacyPath, "editor", "")
			require.Equal(t, 200, again.Code, again.Body.String())
			require.JSONEq(t, recovered.Body.String(), again.Body.String())
			fresh := preview + "/validations/" + uuid.Must(uuid.NewV7()).String()
			manifest := do(s.r, "PUT", fresh, "editor", `{"preview_version":1,"expected_version":2}`)
			require.Equal(t, 201, manifest.Code, manifest.Body.String())
			newChunk := do(s.r, "PUT", fresh+"/chunks/"+uuid.Must(uuid.NewV7()).String(), "editor", `{"expected_offset":0}`)
			require.Equal(t, 201, newChunk.Code, newChunk.Body.String())
			var result map[string]any
			require.NoError(t, json.Unmarshal(newChunk.Body.Bytes(), &result))
			require.Equal(t, "catalogue-identity-v3", result["validator_version"])
			denied := do(s.r, "GET", legacyPath, "foreign", "")
			require.Equal(t, 404, denied.Code, denied.Body.String())
		})
	}
}
