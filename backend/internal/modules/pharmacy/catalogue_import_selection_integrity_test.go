package pharmacy_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // own owner contract under test
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

func TestCatalogueImportSelectionRacesRetainOneCommandAndOneNextVersion(t *testing.T) {
	sc := newCatalogueSelectionScenario(t)
	s, root, input := sc.sourceScenario, sc.root, sc.input
	command := uuid.Must(uuid.NewV7()).String()
	race := func(paths []string, body string) []*httptest.ResponseRecorder {
		start := make(chan struct{})
		results := make([]*httptest.ResponseRecorder, len(paths))
		var group sync.WaitGroup
		for i, path := range paths {
			group.Go(func() {
				<-start
				results[i] = do(s.r, "PUT", path, "editor", body)
			})
		}
		close(start)
		group.Wait()
		return results
	}
	responses := race([]string{root + "/" + command, root + "/" + command}, input)
	codes := []int{responses[0].Code, responses[1].Code}
	sort.Ints(codes)
	require.Equal(t, []int{200, 201}, codes)
	require.JSONEq(t, responses[0].Body.String(), responses[1].Body.String())
	next := strings.Replace(input, `"expected_version":0`, `"expected_version":1`, 1)
	responses = race([]string{root + "/" + uuid.Must(uuid.NewV7()).String(), root + "/" + uuid.Must(uuid.NewV7()).String()}, next)
	codes = []int{responses[0].Code, responses[1].Code}
	sort.Ints(codes)
	require.Equal(t, []int{201, 409}, codes)
	head := do(s.r, "GET", root+"/latest", "editor", "")
	require.Equal(t, 200, head.Code, head.Body.String())
	var current pharmacy.CatalogueImportSelectionHead
	require.NoError(t, json.Unmarshal(head.Body.Bytes(), &current))
	require.NotNil(t, current.Selection)
	require.EqualValues(t, 2, current.Selection.Version)
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var versions []int64
		if err := tx.Table("pharmacy_catalogue_import_selections").Order("version").Pluck("version", &versions).Error; err != nil {
			return err
		}
		require.Equal(t, []int64{1, 2}, versions)
		return nil
	}))
}

func TestCatalogueImportSelectionAuditFailureRefusesDisclosureAndRollsBack(t *testing.T) {
	sc := newCatalogueSelectionScenario(t)
	s, root, input := sc.sourceScenario, sc.root, sc.input
	command := uuid.Must(uuid.NewV7()).String()
	first := do(s.r, "PUT", root+"/"+command, "editor", input)
	require.Equal(t, 201, first.Code, first.Body.String())
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_selection_audit_failure", SQL: `CREATE FUNCTION test_selection_audit_failure()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.resource_type='pharmacy_catalogue_import_selections' OR NEW.action='catalogue_import_selection_read' THEN RAISE EXCEPTION 'TEST private selection audit failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_selection_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_selection_audit_failure();`}}))
	for _, path := range []string{root + "/" + command, root + "/latest", root + "?limit=1", strings.TrimSuffix(root, "/selections") + "/candidates?q=Test"} {
		got := do(s.r, "GET", path, "editor", "")
		require.Equal(t, 503, got.Code, got.Body.String())
		require.NotContains(t, got.Body.String(), sc.product.BrandName)
		require.NotContains(t, got.Body.String(), "TEST deliberate proposal")
	}
	replay := do(s.r, "PUT", root+"/"+command, "editor", input)
	require.Equal(t, 503, replay.Code, replay.Body.String())
	nextID := uuid.Must(uuid.NewV7()).String()
	next := strings.Replace(input, `"expected_version":0`, `"expected_version":1`, 1)
	failed := do(s.r, "PUT", root+"/"+nextID, "editor", next)
	require.Equal(t, 503, failed.Code, failed.Body.String())
	require.NoError(t, catalogueTx(t, s.db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_selections").Count(&count).Error; err != nil {
			return err
		}
		require.EqualValues(t, 1, count)
		return nil
	}))
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_selection_audit_restore", SQL: `DROP TRIGGER test_selection_audit_failure ON audit_events;DROP FUNCTION test_selection_audit_failure();`}}))
	retried := do(s.r, "PUT", root+"/"+nextID, "editor", next)
	require.Equal(t, 201, retried.Code, retried.Body.String())
	recovered := do(s.r, "GET", root+"/"+command, "editor", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, first.Body.String(), recovered.Body.String())
}

func TestCatalogueImportSelectionRowsAreForcedScopedAndImmutable(t *testing.T) {
	sc := newCatalogueSelectionScenario(t)
	s := sc.sourceScenario
	created := do(s.r, "PUT", sc.root+"/"+uuid.Must(uuid.NewV7()).String(), "editor", sc.input)
	require.Equal(t, 201, created.Code, created.Body.String())
	for _, tenant := range []string{testutil.TenantA, testutil.TenantB} {
		require.NoError(t, s.db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
			var count int64
			if err := tx.Table("pharmacy_catalogue_import_selections").Count(&count).Error; err != nil {
				return err
			}
			require.Zero(t, count, "Tenant identity alone cannot disclose private selections")
			return nil
		}))
	}
	for _, statement := range []string{"UPDATE pharmacy_catalogue_import_selections SET snapshot=snapshot", "DELETE FROM pharmacy_catalogue_import_selections", "TRUNCATE pharmacy_catalogue_import_selections"} {
		require.Error(t, catalogueTx(t, s.db, func(tx *gorm.DB) error { return tx.Exec(statement).Error }))
	}
	retained := do(s.r, "GET", sc.root+"/latest", "editor", "")
	require.Equal(t, 200, retained.Code, retained.Body.String())
}

func TestCatalogueImportSelectionDatabaseRejectsShortUnicodeReason(t *testing.T) {
	sc := newCatalogueSelectionScenario(t)
	command := uuid.Must(uuid.NewV7()).String()
	created := do(sc.sourceScenario.r, "PUT", sc.root+"/"+command, "editor", sc.input)
	require.Equal(t, 201, created.Code, created.Body.String())
	insert := func(tx *gorm.DB, reason string) error {
		next := uuid.Must(uuid.NewV7()).String()
		return tx.Exec(`INSERT INTO pharmacy_catalogue_import_selections
		 (id,tenant_id,outlet_id,row_id,actor_subject,expected_version,version,preview_version,request_hash,snapshot,created_at)
		 SELECT ?::uuid,tenant_id,outlet_id,row_id,actor_subject,1,2,preview_version,request_hash,
		 snapshot||jsonb_build_object('id',?::text,'version',2,'input',(snapshot->'input')||jsonb_build_object('expected_version',1,'reason',?::text)),created_at
		 FROM pharmacy_catalogue_import_selections WHERE id=?`, next, next, reason, command).Error
	}
	rollback := errors.New("TEST roll back valid Unicode control")
	err := catalogueTx(t, sc.sourceScenario.db, func(tx *gorm.DB) error {
		if err := insert(tx, "😀😀😀😀😀"); err != nil {
			return err
		}
		return rollback
	})
	require.ErrorIs(t, err, rollback, "A complete bounded Unicode reason passes the real insert constraints")
	require.Error(t, catalogueTx(t, sc.sourceScenario.db, func(tx *gorm.DB) error {
		return insert(tx, "😀😀😀")
	}), "The database must refuse fewer than five code points even when byte length exceeds five")
}

func TestCatalogueImportSelectionNewPreviewBlocksNewWritesAndPreservesOriginal(t *testing.T) {
	sc := newCatalogueSelectionScenario(t)
	s := sc.sourceScenario
	command := uuid.Must(uuid.NewV7()).String()
	first := do(s.r, "PUT", sc.root+"/"+command, "editor", sc.input)
	require.Equal(t, 201, first.Code, first.Body.String())
	nextPreview := s.path + "/previews/" + uuid.Must(uuid.NewV7()).String()
	body := fmt.Sprintf(`{"source_version":%.0f,"expected_preview_version":1,"sheet_name":"","columns":[{"header":"Code","field":"local_code"}]}`, s.progress(t)["source_version"])
	created := do(s.r, "PUT", nextPreview, "editor", body)
	require.Equal(t, 201, created.Code, created.Body.String())
	stale := strings.Replace(sc.input, `"expected_version":0`, `"expected_version":1`, 1)
	for _, input := range []string{stale, strings.Replace(stale, `"preview_version":1`, `"preview_version":2`, 1)} {
		refused := do(s.r, "PUT", sc.root+"/"+uuid.Must(uuid.NewV7()).String(), "editor", input)
		require.Equal(t, 409, refused.Code, refused.Body.String())
	}
	for _, method := range []string{"GET", "PUT"} {
		input := ""
		if method == "PUT" {
			input = sc.input
		}
		original := do(s.r, method, sc.root+"/"+command, "editor", input)
		require.Equal(t, 200, original.Code, original.Body.String())
		require.JSONEq(t, first.Body.String(), original.Body.String())
	}
}

func TestCatalogueImportSelectionReadRecoverySurvivesEditorLossAndStopsAtReadRevocation(t *testing.T) {
	sc := newCatalogueSelectionScenario(t)
	s := sc.sourceScenario
	path := sc.root + "/" + uuid.Must(uuid.NewV7()).String()
	created := do(s.r, "PUT", path, "editor", sc.input)
	require.Equal(t, 201, created.Code, created.Body.String())
	grantCatalogue(t, s.r, "user-editor", "reader")
	recovered := do(s.r, "GET", path, "editor", "")
	require.Equal(t, 200, recovered.Code, recovered.Body.String())
	require.JSONEq(t, created.Body.String(), recovered.Body.String())
	for _, route := range []string{path, sc.root + "/latest", sc.root + "?limit=2", strings.TrimSuffix(sc.root, "/selections") + "/candidates?q=Test"} {
		got := do(s.r, "GET", route, "editor", "")
		require.Equal(t, 200, got.Code, got.Body.String())
	}
	for _, route := range []string{path, sc.root + "/" + uuid.Must(uuid.NewV7()).String()} {
		got := do(s.r, "PUT", route, "editor", sc.input)
		require.Equal(t, 404, got.Code, got.Body.String())
	}
	revoked := do(s.r, "DELETE", "/v1/pharmacy/pharmacies/"+pharmaOrganization+"/outlets/"+pharmaOutlet+"/access/user-editor", "editor", "")
	require.Equal(t, 200, revoked.Code, revoked.Body.String())
	for _, route := range []string{path, sc.root + "/latest", sc.root + "?limit=2", strings.TrimSuffix(sc.root, "/selections") + "/candidates?q=Test"} {
		got := do(s.r, "GET", route, "editor", "")
		require.Equal(t, 404, got.Code, got.Body.String())
		require.NotContains(t, got.Body.String(), sc.product.BrandName)
	}
}
