package pharmacy_test

import (
	"fmt"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/pkg/tenantdb"
)

type catalogueValidationFixture struct {
	source                 catalogueSourceScenario
	previewID, previewPath string
}

func newCatalogueValidationFixture(t *testing.T) catalogueValidationFixture {
	t.Helper()
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	id := uuid.Must(uuid.NewV7()).String()
	path := s.path + "/previews/" + id
	mapping := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}]}`, s.progress(t)["source_version"])
	require.Equal(t, 201, do(s.r, "PUT", path, "editor", mapping).Code)
	return catalogueValidationFixture{source: s, previewID: id, previewPath: path}
}

func TestCatalogueImportValidationRecoversBeforeCurrentHeadsAndPreservesNoEffects(t *testing.T) {
	f := newCatalogueValidationFixture(t)
	s := f.source
	root := f.previewPath + "/validations/"
	firstID := uuid.Must(uuid.NewV7()).String()
	input := `{"preview_version":1,"expected_version":0}`
	before := selectionPharmacyEvents(t, s.db)
	first := do(s.r, "PUT", root+firstID, "editor", input)
	require.Equal(t, 201, first.Code, first.Body.String())
	second := do(s.r, "PUT", root+uuid.Must(uuid.NewV7()).String(), "editor", `{"preview_version":1,"expected_version":1}`)
	require.Equal(t, 201, second.Code, second.Body.String())
	mapping := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":1,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}]}`, s.progress(t)["source_version"])
	later := do(s.r, "PUT", s.path+"/previews/"+uuid.Must(uuid.NewV7()).String(), "editor", mapping)
	require.Equal(t, 201, later.Code, later.Body.String())
	for _, method := range []string{"GET", "PUT"} {
		body := ""
		if method == "PUT" {
			body = input
		}
		original := do(s.r, method, root+firstID, "editor", body)
		require.Equal(t, 200, original.Code, original.Body.String())
		require.JSONEq(t, first.Body.String(), original.Body.String())
	}
	stale := do(s.r, "PUT", root+uuid.Must(uuid.NewV7()).String(), "editor", `{"preview_version":1,"expected_version":2}`)
	require.Equal(t, 409, stale.Code, stale.Body.String())
	require.Equal(t, before, selectionPharmacyEvents(t, s.db))
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		for table, want := range map[string]int64{"pharmacy_catalogue_import_validations": 2, "pharmacy_catalogue_import_selections": 0, "pharmacy_catalogue_products": 0} {
			var count int64
			if err := tx.Table(table).Count(&count).Error; err != nil {
				return err
			}
			require.Equal(t, want, count, table)
		}
		return nil
	}))
}

func TestCatalogueImportValidationRacesRecoverOneCommandAndOneNextVersion(t *testing.T) {
	f := newCatalogueValidationFixture(t)
	s := f.source
	root := f.previewPath + "/validations/"
	race := func(paths []string, input string) []*httptest.ResponseRecorder {
		start := make(chan struct{})
		results := make([]*httptest.ResponseRecorder, len(paths))
		var group sync.WaitGroup
		for i, path := range paths {
			group.Go(func() { <-start; results[i] = do(s.r, "PUT", path, "editor", input) })
		}
		close(start)
		group.Wait()
		return results
	}
	id := uuid.Must(uuid.NewV7()).String()
	results := race([]string{root + id, root + id}, `{"preview_version":1,"expected_version":0}`)
	codes := []int{results[0].Code, results[1].Code}
	sort.Ints(codes)
	require.Equal(t, []int{200, 201}, codes)
	require.JSONEq(t, results[0].Body.String(), results[1].Body.String())
	results = race([]string{root + uuid.Must(uuid.NewV7()).String(), root + uuid.Must(uuid.NewV7()).String()}, `{"preview_version":1,"expected_version":1}`)
	codes = []int{results[0].Code, results[1].Code}
	sort.Ints(codes)
	require.Equal(t, []int{201, 409}, codes)
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var versions []int64
		if err := tx.Table("pharmacy_catalogue_import_validations").Order("version").Pluck("version", &versions).Error; err != nil {
			return err
		}
		require.Equal(t, []int64{1, 2}, versions)
		return nil
	}))
}

func TestCatalogueImportValidationAuditFailureRefusesDisclosureAndRollsBack(t *testing.T) {
	f := newCatalogueValidationFixture(t)
	s := f.source
	root := f.previewPath + "/validations/"
	id := uuid.Must(uuid.NewV7()).String()
	input := `{"preview_version":1,"expected_version":0}`
	first := do(s.r, "PUT", root+id, "editor", input)
	require.Equal(t, 201, first.Code, first.Body.String())
	sql := `CREATE FUNCTION test_validation_audit_failure()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.resource_type='pharmacy_catalogue_import_validations' OR NEW.action='catalogue_import_validation_read' THEN RAISE EXCEPTION 'TEST validation audit failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_validation_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_validation_audit_failure();`
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_validation_audit_failure", SQL: sql}}))
	for _, method := range []string{"GET", "PUT"} {
		body := ""
		if method == "PUT" {
			body = input
		}
		got := do(s.r, method, root+id, "editor", body)
		require.Equal(t, 503, got.Code, got.Body.String())
		require.NotContains(t, got.Body.String(), id)
	}
	nextID := uuid.Must(uuid.NewV7()).String()
	next := `{"preview_version":1,"expected_version":1}`
	failed := do(s.r, "PUT", root+nextID, "editor", next)
	require.Equal(t, 503, failed.Code, failed.Body.String())
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_validations").Count(&count).Error; err != nil {
			return err
		}
		require.EqualValues(t, 1, count)
		return nil
	}))
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_validation_audit_restore", SQL: `DROP TRIGGER test_validation_audit_failure ON audit_events;DROP FUNCTION test_validation_audit_failure();`}}))
	recovered := do(s.r, "PUT", root+nextID, "editor", next)
	require.Equal(t, 201, recovered.Code, recovered.Body.String())
	original := do(s.r, "GET", root+id, "editor", "")
	require.Equal(t, 200, original.Code, original.Body.String())
	require.JSONEq(t, first.Body.String(), original.Body.String())
}

func TestCatalogueImportValidationRejectsMalformedCommandsBeforeAnyManifest(t *testing.T) {
	f := newCatalogueValidationFixture(t)
	s := f.source
	path := f.previewPath + "/validations/" + uuid.Must(uuid.NewV7()).String()
	for _, input := range []string{`{}`, `{"preview_version":1}`, `{"preview_version":1,"expected_version":0,"expected_version":1}`, `{"preview_version":1,"expected_version":null}`, `{"preview_version":1,"expected_version":9007199254740991}`, `{"preview_version":1,"expected_version":0,"state":"complete"}`} {
		got := do(s.r, "PUT", path, "editor", input)
		require.Equal(t, 400, got.Code, got.Body.String())
	}
	for token, want := range map[string]int{"reader": 403, "foreign": 404, "unknown": 401} {
		got := do(s.r, "PUT", path, token, `{"preview_version":1,"expected_version":0}`)
		require.Equal(t, want, got.Code, got.Body.String())
	}
	got := do(s.r, "PUT", path+"?state=complete", "editor", `{"preview_version":1,"expected_version":0}`)
	require.Equal(t, 400, got.Code, got.Body.String())
	malformed := do(s.r, "GET", strings.Replace(path, path[len(path)-36:], uuid.NewString(), 1), "editor", "")
	require.Equal(t, 404, malformed.Code, malformed.Body.String())
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_validations").Count(&count).Error; err != nil {
			return err
		}
		require.Zero(t, count)
		return nil
	}))
}
