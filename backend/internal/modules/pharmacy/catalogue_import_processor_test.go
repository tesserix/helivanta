package pharmacy_test

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/tesserix/helivanta/internal/modules/pharmacy"                           //nolint:depguard // external test importing its own owner
	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract" //nolint:depguard // own data-only contract
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

type catalogueSourceScenario struct {
	r     *gin.Engine
	db    *tenantdb.DB
	cloud *testinfra.GCSProtocol
	files *attachments.GCS
	path  string
	input pharmacycontract.CatalogueSourceScanInput
}

func newCatalogueSourceScenario(t *testing.T) catalogueSourceScenario {
	t.Helper()
	return newCatalogueSourceScenarioWithResolver(t, nil)
}
func newCatalogueSourceScenarioWithResolver(t *testing.T, resolver authz.Resolver, modules ...platform.Module) catalogueSourceScenario {
	t.Helper()
	r, db, cloud := catalogueImportSourceHarnessWithResolver(t, resolver, modules...)
	path, batch, file, _ := createCatalogueSource(t, r, catalogueSourceCSV, "text/csv")
	result := uploadCatalogueSource(r, path, "editor", "text/csv", catalogueSourceCSV)
	require.Equal(t, 202, result.Code, result.Body.String())
	files, err := attachments.NewGCS(cloud.Client, cloud.Quarantine, cloud.Released)
	require.NoError(t, err)
	return catalogueSourceScenario{r: r, db: db, cloud: cloud, files: files, path: path, input: pharmacycontract.CatalogueSourceScanInput{TenantID: testutil.TenantA, OutletID: pharmaOutlet, BatchID: batch, FileID: file, ScanAttempt: 1}}
}
func (s catalogueSourceScenario) worker(t *testing.T) *tenantdb.DB {
	t.Helper()
	var database string
	require.NoError(t, s.db.WithSystem(t.Context(), func(tx *gorm.DB) error { return tx.Raw("SELECT current_database()").Scan(&database).Error }))
	db, err := tenantdb.OpenRuntime(t.Context(), testinfra.PharmacyEvidenceWorkerDSN(t, database))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}
func (s catalogueSourceScenario) processor(t *testing.T, reply string) *pharmacy.CatalogueSourceProcessor {
	t.Helper()
	scanner, err := attachments.NewClamAV(testinfra.ClamAVProtocol(t, reply), time.Second, attachments.MaxFileBytes)
	require.NoError(t, err)
	processor, err := pharmacy.NewCatalogueSourceProcessor(t.Context(), s.worker(t), s.files, scanner)
	require.NoError(t, err)
	return processor
}
func (s catalogueSourceScenario) progress(t *testing.T) map[string]any {
	t.Helper()
	got := do(s.r, "GET", s.path, "reader", "")
	require.Equal(t, 200, got.Code, got.Body.String())
	var body map[string]any
	require.NoError(t, json.Unmarshal(got.Body.Bytes(), &body))
	return body
}

func (s catalogueSourceScenario) expireAdmission(t *testing.T) {
	t.Helper()
	// Use the existing scoped editor; forced RLS must remain enabled in the fixture.
	sql := fmt.Sprintf(`SELECT set_config('app.tenant_id','%s',true),set_config('app.pharmacy_subject','user-editor',true),set_config('app.pharmacy_outlet','%s',true),set_config('app.pharmacy_id','%s',true);
 ALTER TABLE pharmacy_catalogue_import_scan_admissions DISABLE TRIGGER pharmacy_catalogue_source_admission_immutable;
 DO $$DECLARE changed integer;BEGIN
 UPDATE pharmacy_catalogue_import_scan_admissions SET created_at=created_at-interval '46 minutes' WHERE tenant_id='%s' AND batch_id='%s';
 GET DIAGNOSTICS changed=ROW_COUNT;
 IF changed<>1 THEN RAISE EXCEPTION 'test admission age was not advanced';END IF;
 END $$;
 ALTER TABLE pharmacy_catalogue_import_scan_admissions ENABLE TRIGGER pharmacy_catalogue_source_admission_immutable;`, testutil.TenantA, pharmaOutlet, pharmaOrganization, testutil.TenantA, s.input.BatchID)
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_catalogue_source_expiry", SQL: sql}}))
}

func TestCatalogueImportWorkerReleasesOnlyTheAdmittedSourceAndRecoversCompletion(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	processor := s.processor(t, "stream: OK\x00")
	status, err := processor.Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	require.Equal(t, 1, s.cloud.CopyCount())
	body := s.progress(t)
	require.Equal(t, "available", body["source_status"])
	require.NotNil(t, body["scanned_at"])
	require.Equal(t, []any{}, body["sheet_names"])
	status, err = processor.Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	require.Equal(t, 1, s.cloud.CopyCount())
	for _, change := range []func(*pharmacycontract.CatalogueSourceScanInput){
		func(in *pharmacycontract.CatalogueSourceScanInput) { in.TenantID = testutil.TenantB },
		func(in *pharmacycontract.CatalogueSourceScanInput) { in.OutletID = uuid.Must(uuid.NewV7()).String() },
		func(in *pharmacycontract.CatalogueSourceScanInput) { in.BatchID = uuid.Must(uuid.NewV7()).String() },
		func(in *pharmacycontract.CatalogueSourceScanInput) { in.FileID = uuid.Must(uuid.NewV7()).String() },
	} {
		in := s.input
		change(&in)
		_, err := processor.Process(t.Context(), in)
		require.Error(t, err)
	}
	require.Equal(t, 1, s.cloud.CopyCount())
	scanner, err := attachments.NewClamAV(testinfra.ClamAVProtocol(t, "stream: OK\x00"), time.Second, attachments.MaxFileBytes)
	require.NoError(t, err)
	_, err = pharmacy.NewCatalogueSourceProcessor(t.Context(), s.db, s.files, scanner)
	require.Error(t, err)
}

func TestCatalogueImportWorkerPreservesMalwareAndUnavailableOutcomes(t *testing.T) {
	for _, tt := range []struct {
		name, reply, status, code string
		failed                    bool
	}{
		{"malware", "stream: TEST-Signature FOUND\x00", "rejected", "malware_detected", false},
		{"unavailable", "stream: scanner offline ERROR\x00", "scan_error", "scanner_unavailable", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newCatalogueSourceScenario(t)
			processor := s.processor(t, tt.reply)
			status, err := processor.Process(t.Context(), s.input)
			if tt.failed {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tt.status, status)
			require.Zero(t, s.cloud.CopyCount())
			body := s.progress(t)
			require.Equal(t, tt.status, body["source_status"])
			require.Equal(t, tt.code, body["failure_code"])
			require.Nil(t, body["sheet_names"])
			before := body["source_version"]
			_, _ = processor.Process(t.Context(), s.input)
			require.Equal(t, before, s.progress(t)["source_version"], "identical failure does not invent another transition")
		})
	}
}

func TestCatalogueImportWorkerDetectsChangedQuarantineBytes(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	s.cloud.CorruptQuarantine([]byte("Code,Label\nTEST-001,TEST changed item\n"))
	status, err := s.processor(t, "stream: OK\x00").Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "rejected", status)
	require.Zero(t, s.cloud.CopyCount())
	require.Equal(t, "integrity_mismatch", s.progress(t)["failure_code"])
}

func TestCatalogueImportWorkerRecoversReleaseStoredBeforeAuditFailure(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_source_scan_audit_failure", SQL: `CREATE FUNCTION test_source_scan_audit_failure()RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.resource_type='pharmacy_catalogue_import_source_state' THEN RAISE EXCEPTION 'TEST private source audit failure';END IF;RETURN NEW;END $$;CREATE TRIGGER test_source_scan_audit_failure BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION test_source_scan_audit_failure();`}}))
	processor := s.processor(t, "stream: OK\x00")
	_, err := processor.Process(t.Context(), s.input)
	require.Error(t, err)
	require.Equal(t, 1, s.cloud.CopyCount())
	require.Equal(t, "scan_pending", s.progress(t)["source_status"])
	require.NoError(t, s.db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_source_scan_audit_recover", SQL: `DROP TRIGGER test_source_scan_audit_failure ON audit_events;`}}))
	status, err := processor.Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	require.Equal(t, 1, s.cloud.CopyCount())
}

func TestCatalogueImportRetryAdmitsOneActorBoundAttemptAndFencesOldWork(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	status, err := s.processor(t, "stream: offline ERROR\x00").Process(t.Context(), s.input)
	require.Error(t, err)
	require.Equal(t, "scan_error", status)
	retried := do(s.r, "POST", s.path+"/source/retry/2", "editor", "")
	require.Equal(t, 202, retried.Code, retried.Body.String())
	repeated := do(s.r, "POST", s.path+"/source/retry/2", "editor", "")
	require.Equal(t, 200, repeated.Code, repeated.Body.String())
	require.JSONEq(t, retried.Body.String(), repeated.Body.String())
	grantCatalogue(t, s.r, "user-sibling", "editor")
	require.Equal(t, 409, do(s.r, "POST", s.path+"/source/retry/2", "sibling", "").Code)
	require.Equal(t, 409, do(s.r, "POST", s.path+"/source/retry/4", "editor", "").Code)
	require.Equal(t, 400, do(s.r, "POST", s.path+"/source/retry/3", "editor", `{"source_status":"available"}`).Code)
	processor := s.processor(t, "stream: OK\x00")
	status, err = processor.Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "superseded", status)
	require.Zero(t, s.cloud.CopyCount())
	next := s.input
	next.ScanAttempt = 2
	status, err = processor.Process(t.Context(), next)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	require.Equal(t, 409, do(s.r, "POST", s.path+"/source/retry/3", "editor", "").Code)
	require.Len(t, catalogueSourceEvents(t, s.db), 2)
}

func TestCatalogueImportExpiredPendingAttemptCannotReleaseAndCanBeRetried(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	require.Equal(t, 409, do(s.r, "POST", s.path+"/source/retry/2", "editor", "").Code)
	// Advance only this isolated fixture's admission age without sleeping 45 minutes.
	s.expireAdmission(t)
	processor := s.processor(t, "stream: OK\x00")
	status, err := processor.Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "expired", status)
	require.Zero(t, s.cloud.CopyCount())
	retried := do(s.r, "POST", s.path+"/source/retry/2", "editor", "")
	require.Equal(t, 202, retried.Code, retried.Body.String())
	next := s.input
	next.ScanAttempt = 2
	status, err = processor.Process(t.Context(), next)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	require.Equal(t, 1, s.cloud.CopyCount())
}

func TestCatalogueImportExpiryDuringStorageCannotPublishAvailability(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	s.cloud.AfterCopy(func() {
		s.expireAdmission(t)
	})
	processor := s.processor(t, "stream: OK\x00")
	status, err := processor.Process(t.Context(), s.input)
	require.NoError(t, err)
	require.Equal(t, "expired", status)
	before := s.progress(t)
	require.Equal(t, "scan_pending", before["source_status"])
	require.Nil(t, before["sheet_names"])
	require.Nil(t, before["scanned_at"])
	retried := do(s.r, "POST", s.path+"/source/retry/2", "editor", "")
	require.Equal(t, 202, retried.Code, retried.Body.String())
	next := s.input
	next.ScanAttempt = 2
	status, err = processor.Process(t.Context(), next)
	require.NoError(t, err)
	require.Equal(t, "available", status)
	require.Equal(t, 1, s.cloud.CopyCount())
}

func TestCatalogueImportConcurrentRetriesRetainOneAdmission(t *testing.T) {
	s := newCatalogueSourceScenario(t)
	_, err := s.processor(t, "stream: offline ERROR\x00").Process(t.Context(), s.input)
	require.Error(t, err)
	type result struct {
		code int
		body string
	}
	results := make(chan result, 6)
	start := make(chan struct{})
	var group sync.WaitGroup
	for range 6 {
		group.Go(func() {
			<-start
			reply := do(s.r, "POST", s.path+"/source/retry/2", "editor", "")
			results <- result{reply.Code, reply.Body.String()}
		})
	}
	close(start)
	group.Wait()
	close(results)
	admitted := 0
	var original string
	for reply := range results {
		require.Contains(t, []int{200, 202}, reply.code, reply.body)
		if reply.code == 202 {
			admitted++
		}
		if original == "" {
			original = reply.body
		}
		require.JSONEq(t, original, reply.body)
	}
	require.Equal(t, 1, admitted)
	require.Len(t, catalogueSourceEvents(t, s.db), 2)
	require.Equal(t, float64(2), s.progress(t)["scan_attempt"])
}
