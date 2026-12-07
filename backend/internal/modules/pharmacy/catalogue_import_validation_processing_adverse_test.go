package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/stockproduct"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

func catalogueMatchedCSV(n int) string {
	var out strings.Builder
	out.WriteString("Code,GTIN,Brand,Form,Strength,Pack,Unit\n")
	for i := range n {
		fmt.Fprintf(&out, "TEST-%03d,8901234567890,TEST Stock,capsule,500 mg,10,capsule\n", i)
	}
	return out.String()
}

func TestCatalogueImportValidationSourceChangesInvalidateRemainingWorkButPreserveReceipts(t *testing.T) {
	s, path := catalogueProcessingFixture(t, catalogueMatchedCSV(101))
	command := path + "/chunks/" + uuid.Must(uuid.NewV7()).String()
	first := do(s.r, "PUT", command, "editor", `{"expected_offset":0}`)
	require.Equal(t, 201, first.Code, first.Body.String())
	testutil.PublishCatalogueSource(t, s.db, "recalled")
	progress := do(s.r, "GET", path+"/progress", "editor", "")
	require.Equal(t, 200, progress.Code, progress.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(progress.Body.Bytes(), &body))
	require.Equal(t, "source_changed", body["state"])
	require.Equal(t, float64(100), body["processed_row_count"])
	next := do(s.r, "PUT", path+"/chunks/"+uuid.Must(uuid.NewV7()).String(), "editor", `{"expected_offset":100}`)
	require.Equal(t, 409, next.Code, next.Body.String())
	for _, method := range []string{"GET", "PUT"} {
		input := ""
		if method == "PUT" {
			input = `{"expected_offset":0}`
		}
		original := do(s.r, method, command, "editor", input)
		require.Equal(t, 200, original.Code, original.Body.String())
		require.JSONEq(t, first.Body.String(), original.Body.String())
	}
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_validation_rows").Count(&count).Error; err != nil {
			return err
		}
		require.EqualValues(t, 100, count)
		return nil
	}))
}

func TestCatalogueImportValidationProposalChangesCannotMixGenerations(t *testing.T) {
	s, path := catalogueProcessingFixture(t, catalogueMatchedCSV(101))
	command := path + "/chunks/" + uuid.Must(uuid.NewV7()).String()
	first := do(s.r, "PUT", command, "editor", `{"expected_offset":0}`)
	require.Equal(t, 201, first.Code, first.Body.String())
	preview := path[:strings.LastIndex(path, "/validations/")]
	previewID := preview[len(preview)-36:]
	var row struct{ ID uuid.UUID }
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		return tx.Table("pharmacy_catalogue_import_preview_rows").Select("id").Where("preview_id=? AND source_row=2", previewID).Scan(&row).Error
	}))
	rowPath := preview + "/rows/" + row.ID.String()
	candidates := do(s.r, "GET", rowPath+"/candidates?q=TEST", "editor", "")
	require.Equal(t, 200, candidates.Code, candidates.Body.String())
	var result stockproduct.CatalogueSearchResult
	require.NoError(t, json.Unmarshal(candidates.Body.Bytes(), &result))
	require.Len(t, result.Data, 1)
	source := result.Data[0]
	input := fmt.Sprintf(`{"preview_version":1,"expected_version":0,"version_id":%q,"formulation_version_id":%q,"reason":"TEST source choice after processing started"}`, source.VersionID.String(), source.FormulationVersionID.String())
	chosen := do(s.r, "PUT", rowPath+"/selections/"+uuid.Must(uuid.NewV7()).String(), "editor", input)
	require.Equal(t, 201, chosen.Code, chosen.Body.String())
	progress := do(s.r, "GET", path+"/progress", "editor", "")
	require.Equal(t, 200, progress.Code, progress.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(progress.Body.Bytes(), &body))
	require.Equal(t, "input_changed", body["state"])
	blocked := do(s.r, "PUT", path+"/chunks/"+uuid.Must(uuid.NewV7()).String(), "editor", `{"expected_offset":100}`)
	require.Equal(t, 409, blocked.Code, blocked.Body.String())
	original := do(s.r, "GET", command, "editor", "")
	require.Equal(t, 200, original.Code, original.Body.String())
	require.JSONEq(t, first.Body.String(), original.Body.String())
}

func TestCatalogueImportValidationChunkRacesHaveOneOffsetWinner(t *testing.T) {
	s, path := catalogueProcessingFixture(t, catalogueMatchedCSV(3))
	start := make(chan struct{})
	codes := make([]int, 2)
	paths := []string{path + "/chunks/" + uuid.Must(uuid.NewV7()).String(), path + "/chunks/" + uuid.Must(uuid.NewV7()).String()}
	var group sync.WaitGroup
	for i := range paths {
		group.Go(func() { <-start; codes[i] = do(s.r, "PUT", paths[i], "editor", `{"expected_offset":0}`).Code })
	}
	close(start)
	group.Wait()
	sort.Ints(codes)
	require.Equal(t, []int{201, 409}, codes)
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		for table, want := range map[string]int64{"pharmacy_catalogue_import_validation_chunks": 1, "pharmacy_catalogue_import_validation_rows": 3} {
			var count int64
			if err := tx.Table(table).Count(&count).Error; err != nil {
				return err
			}
			require.Equal(t, want, count, table)
		}
		return nil
	}))
}

func TestCatalogueImportValidationChunkAuditFailureNeverPersistsPartialRows(t *testing.T) {
	s, path := catalogueProcessingFixture(t, catalogueMatchedCSV(3))
	command := path + "/chunks/" + uuid.Must(uuid.NewV7()).String()
	sql := `CREATE FUNCTION test_chunk_audit_failure()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.resource_type='pharmacy_catalogue_import_validation_chunks' THEN RAISE EXCEPTION 'TEST chunk audit failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_chunk_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_chunk_audit_failure();`
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_chunk_audit_failure", SQL: sql}}))
	blocked := do(s.r, "PUT", command, "editor", `{"expected_offset":0}`)
	require.Equal(t, 503, blocked.Code, blocked.Body.String())
	require.Equal(t, 404, do(s.r, "GET", command, "editor", "").Code)
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		for _, table := range []string{"pharmacy_catalogue_import_validation_chunks", "pharmacy_catalogue_import_validation_rows"} {
			var count int64
			if err := tx.Table(table).Count(&count).Error; err != nil {
				return err
			}
			require.Zero(t, count, table)
		}
		return nil
	}))
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_chunk_audit_restore", SQL: `DROP TRIGGER test_chunk_audit_failure ON audit_events;DROP FUNCTION test_chunk_audit_failure();`}}))
	recovered := do(s.r, "PUT", command, "editor", `{"expected_offset":0}`)
	require.Equal(t, 201, recovered.Code, recovered.Body.String())
}
