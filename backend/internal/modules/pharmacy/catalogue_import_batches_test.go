package pharmacy_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/pharmacy" //nolint:depguard // external test importing its own owner module
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func catalogueImportPath(id string) string {
	return "/v1/pharmacy/pharmacies/" + pharmaOrganization + "/outlets/" + pharmaOutlet + "/catalogue/imports/" + id
}

func catalogueImportBody(file string) string {
	digest := sha256.Sum256([]byte("Code,Label\nTEST-001,TEST private item\n"))
	return fmt.Sprintf(`{"file_id":%q,"filename":"TEST private catalogue.csv","content_type":"text/csv","size":38,"sha256":%q}`, file, hex.EncodeToString(digest[:]))
}

func catalogueImportHarness(t *testing.T) (*gin.Engine, *tenantdb.DB) {
	t.Helper()
	r, db, _ := catalogueImportSourceHarness(t)
	return r, db
}

func catalogueImportSourceHarness(t *testing.T) (*gin.Engine, *tenantdb.DB, *testinfra.GCSProtocol) {
	t.Helper()
	return catalogueImportSourceHarnessWithResolver(t, nil)
}
func catalogueImportSourceHarnessWithResolver(t *testing.T, resolver authz.Resolver, modules ...platform.Module) (*gin.Engine, *tenantdb.DB, *testinfra.GCSProtocol) {
	t.Helper()
	cloud := testinfra.NewGCSProtocol(t)
	files, err := attachments.NewGCS(cloud.Client, cloud.Quarantine, cloud.Released)
	require.NoError(t, err)
	permissions := []authz.Permission{pharmacy.PermCatalogueRead, pharmacy.PermCatalogueWrite, pharmacy.PermAccessManage}
	if len(modules) == 0 {
		modules = []platform.Module{pharmacy.New()}
	}
	r, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{
		Resolver: resolver,
		Tokens:   map[string]string{"editor": testutil.TenantA, "reader": testutil.TenantA, "sibling": testutil.TenantA, "foreign": testutil.TenantB, "denied": testutil.TenantA},
		Perms:    map[string][]authz.Permission{"editor": permissions, "reader": permissions, "sibling": permissions, "foreign": permissions},
		Modules:  modules, Documents: files, PharmacyEvidenceEnabled: true,
	})
	seedPharmacyOutlet(t, r)
	grantCatalogue(t, r, "user-editor", "editor")
	grantCatalogue(t, r, "user-reader", "reader")
	return r, db, cloud
}

func TestCatalogueImportSourceIntentRecoversTheOriginalWithoutAnotherSource(t *testing.T) {
	r, db := catalogueImportHarness(t)
	batch, file := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	path, body := catalogueImportPath(batch), catalogueImportBody(file)
	created := do(r, "PUT", path, "editor", body)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	var receipt map[string]any
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &receipt))
	require.Equal(t, batch, receipt["id"])
	require.Equal(t, file, receipt["file_id"])
	require.Equal(t, pharmaOutlet, receipt["outlet_id"])
	require.Equal(t, "upload_pending", receipt["source_status"])
	require.Equal(t, "user-editor", receipt["actor_subject"])
	require.NotContains(t, created.Body.String(), "storage.googleapis.com")
	for _, method := range []string{"GET", "PUT"} {
		request := ""
		if method == "PUT" {
			request = body
		}
		recovered := do(r, method, path, "editor", request)
		require.Equal(t, http.StatusOK, recovered.Code, recovered.Body.String())
		require.JSONEq(t, created.Body.String(), recovered.Body.String())
	}
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_batches").Where("tenant_id=? AND outlet_id=? AND id=?", testutil.TenantA, pharmaOutlet, batch).Count(&count).Error; err != nil {
			return err
		}
		require.EqualValues(t, 1, count)
		return nil
	}))
}

func TestCatalogueImportSourceIntentScopesReadsAndActorBoundRetries(t *testing.T) {
	r, _ := catalogueImportHarness(t)
	batch, file := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	path, body := catalogueImportPath(batch), catalogueImportBody(file)
	require.Equal(t, 201, do(r, "PUT", path, "editor", body).Code)
	for token, status := range map[string]int{"reader": 200, "sibling": 404, "foreign": 404, "denied": 403, "unknown": 401} {
		got := do(r, "GET", path, token, "")
		require.Equal(t, status, got.Code, got.Body.String())
	}
	for _, token := range []string{"reader", "sibling", "foreign"} {
		require.Equal(t, 404, do(r, "PUT", path, token, body).Code)
	}
	grantCatalogue(t, r, "user-sibling", "editor")
	require.Equal(t, 409, do(r, "PUT", path, "sibling", body).Code, "a matching body cannot transfer a committed command to another actor")
	changed := strings.Replace(body, "TEST private catalogue.csv", "TEST changed catalogue.csv", 1)
	require.Equal(t, 409, do(r, "PUT", path, "editor", changed).Code)
	require.Equal(t, 409, do(r, "PUT", catalogueImportPath(uuid.Must(uuid.NewV7()).String()), "editor", body).Code, "a file identity cannot be rebound to another batch")
	wrongParent := strings.Replace(path, pharmaOrganization, "0199e000-0000-7000-8000-000000000002", 1)
	require.Equal(t, 404, do(r, "GET", wrongParent, "editor", "").Code)
}

func TestCatalogueImportConcurrentSourceIntentHasOneOriginalReceipt(t *testing.T) {
	r, db := catalogueImportHarness(t)
	batch, file := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	path, body := catalogueImportPath(batch), catalogueImportBody(file)
	start := make(chan struct{})
	codes := make(chan int, 4)
	responses := make(chan string, 4)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			got := do(r, "PUT", path, "editor", body)
			codes <- got.Code
			responses <- got.Body.String()
		}()
	}
	close(start)
	wg.Wait()
	close(codes)
	close(responses)
	created := 0
	for code := range codes {
		require.Contains(t, []int{200, 201}, code)
		if code == 201 {
			created++
		}
	}
	require.Equal(t, 1, created)
	var original string
	for response := range responses {
		if original == "" {
			original = response
		}
		require.JSONEq(t, original, response)
	}
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("pharmacy_catalogue_import_batches").Where("tenant_id=? AND outlet_id=? AND id=?", testutil.TenantA, pharmaOutlet, batch).Count(&count).Error; err != nil {
			return err
		}
		require.EqualValues(t, 1, count)
		return nil
	}))
}

func TestCatalogueImportSourceIntentRefusesAnAbsentProcessor(t *testing.T) {
	r, _ := catalogueHarness(t)
	grantCatalogue(t, r, "user-editor", "editor")
	got := do(r, "PUT", catalogueImportPath(uuid.Must(uuid.NewV7()).String()), "editor", catalogueImportBody(uuid.Must(uuid.NewV7()).String()))
	require.Equal(t, 503, got.Code, got.Body.String())
}

func TestCatalogueImportSourceIntentAuditFailureRollsBackAndRefusesDisclosure(t *testing.T) {
	r, db := catalogueImportHarness(t)
	batch, file := uuid.Must(uuid.NewV7()).String(), uuid.Must(uuid.NewV7()).String()
	path, body := catalogueImportPath(batch), catalogueImportBody(file)
	require.Equal(t, 201, do(r, "PUT", path, "editor", body).Code)
	require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_catalogue_import_audit_failure", SQL: `CREATE FUNCTION test_catalogue_import_audit_failure()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.resource_type='pharmacy_catalogue_import_batches'THEN RAISE EXCEPTION 'TEST private audit failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_catalogue_import_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_catalogue_import_audit_failure();`}}))
	for _, method := range []string{"GET", "PUT"} {
		request := ""
		if method == "PUT" {
			request = body
		}
		got := do(r, method, path, "editor", request)
		require.Equal(t, 503, got.Code, got.Body.String())
		require.NotContains(t, got.Body.String(), "TEST private catalogue")
		require.NotContains(t, got.Body.String(), "TEST private audit failure")
	}
	another := uuid.Must(uuid.NewV7()).String()
	failed := do(r, "PUT", catalogueImportPath(another), "editor", catalogueImportBody(uuid.Must(uuid.NewV7()).String()))
	require.Equal(t, 503, failed.Code, failed.Body.String())
	var count int64
	require.NoError(t, catalogueTx(t, db, func(tx *gorm.DB) error {
		return tx.Table("pharmacy_catalogue_import_batches").Where("id=?", another).Count(&count).Error
	}))
	require.Zero(t, count)
}

func TestCatalogueImportSourceIntentIsImmutableAndHiddenWithoutOutletScope(t *testing.T) {
	r, db := catalogueImportHarness(t)
	batch := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, 201, do(r, "PUT", catalogueImportPath(batch), "editor", catalogueImportBody(uuid.Must(uuid.NewV7()).String())).Code)
	for _, statement := range []string{`UPDATE pharmacy_catalogue_import_batches SET filename='TEST changed.csv' WHERE id=?`, `DELETE FROM pharmacy_catalogue_import_batches WHERE id=?`, `TRUNCATE pharmacy_catalogue_import_batches`} {
		require.Error(t, catalogueTx(t, db, func(tx *gorm.DB) error {
			if strings.Contains(statement, "?") {
				return tx.Exec(statement, batch).Error
			}
			return tx.Exec(statement).Error
		}))
	}
	for _, tenant := range []string{testutil.TenantA, testutil.TenantB} {
		var count int64
		require.NoError(t, db.WithTenant(t.Context(), tenant, func(tx *gorm.DB) error {
			return tx.Table("pharmacy_catalogue_import_batches").Where("id=?", batch).Count(&count).Error
		}))
		require.Zero(t, count, "a tenant session alone does not disclose private outlet metadata")
	}
	require.Equal(t, 200, do(r, "GET", catalogueImportPath(batch), "editor", "").Code)
}

type catalogueUploadAuthority struct {
	withdrawn   atomic.Bool
	unavailable atomic.Bool
}

func (a *catalogueUploadAuthority) Resolve(_ context.Context, _, _ string) (authz.PermissionSet, error) {
	if a.unavailable.Load() {
		return authz.PermissionSet{}, errors.New("TEST authority unavailable")
	}
	permissions := []authz.Permission{pharmacy.PermCatalogueRead, pharmacy.PermAccessManage}
	if !a.withdrawn.Load() {
		permissions = append(permissions, pharmacy.PermCatalogueWrite)
	}
	return authz.NewPermissionSet(permissions...), nil
}
