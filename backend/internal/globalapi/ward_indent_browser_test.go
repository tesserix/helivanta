package globalapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/modules/iam/loginclient"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract"
	"github.com/tesserix/helivanta/internal/release"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

// wardBrowserProfiles supplies only the external identity provider's display data.
// IAM still resolves roles and credentials through its real owners.
type wardBrowserProfiles struct{ users sync.Map }

func (f *wardBrowserProfiles) add(subject, name string) {
	f.users.Store(subject, loginclient.UserProfile{DisplayName: name, Email: "synthetic-ward@example.test", TenantName: "TEST Ward Hospital"})
}
func (f *wardBrowserProfiles) UserProfile(_ context.Context, tenant, subject string) (loginclient.UserProfile, error) {
	if tenant != testutil.TenantA {
		return loginclient.UserProfile{}, loginclient.ErrUnavailable
	}
	profile, ok := f.users.Load(subject)
	if !ok {
		return loginclient.UserProfile{}, loginclient.ErrUnavailable
	}
	return profile.(loginclient.UserProfile), nil
}

type wardIndentHTTPFixture struct{ pharmacy, outlet, product, hospital, department string }

func assertWardIndentBrowser(t *testing.T, db *tenantdb.DB, files *attachments.GCS, gateway http.Handler, verifier authn.TokenVerifier, tokens map[string]string, f wardIndentHTTPFixture, owner, pharmacist, requester string, call func(*testing.T, string, string, string, any, int) map[string]any, upload func(string, string, string, []byte, string) *httptest.ResponseRecorder, pharmacistOnly func()) {
	t.Helper()
	appURL := os.Getenv("HELIVANTA_WARD_INDENT_BROWSER_URL")
	if appURL == "" {
		return
	}
	require.NoError(t, hospitalStocktakeBrowserOrigin(appURL))
	// This is the synthetic tenant's onboarding registration used by the real
	// workspace-context reader, independently of all department and Staff grants.
	require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "system:serviceaccount:onboarding:onboarding-api"), testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) SELECT ?,'system:serviceaccount:onboarding:onboarding-api','workspace_initialized','workforce_workspace_onboarding',? WHERE NOT EXISTS(SELECT 1 FROM audit_events WHERE tenant_id=? AND resource_type='workforce_workspace_onboarding' AND action='workspace_initialized')`, testutil.TenantA, f.hospital, testutil.TenantA).Error
	}))
	call(t, "GET", "/v1/iam/me/profile", requester, nil, 200)
	call(t, "GET", "/v1/workforce/workspace-context", requester, nil, 200)
	call(t, "POST", "/v1/auth/session/activity", requester, nil, 200)

	base := "/v1/pharmacy/pharmacies/" + f.pharmacy + "/outlets/" + f.outlet
	call(t, "PUT", base+"/access/"+pharmacist, owner, map[string]any{"level": "editor"}, 200)
	today := time.Now().In(time.FixedZone("IST", 19800)).Format("2006-01-02")
	licence, file := v7(), v7()
	call(t, "PUT", base+"/licences/"+licence, owner, map[string]any{"licence_kind": "retail", "form_label": "TEST-FORM-20", "licence_number": "TEST-WARD-LICENCE", "issuing_authority": "TEST Synthetic Controller", "valid_from": today, "valid_until": "2030-12-31", "pharmacist_name": "TEST Pharmacist", "pharmacist_registration": "TEST-PCI-001"}, 201)
	root, err := filepath.Abs("../../..")
	require.NoError(t, err)
	image, err := os.ReadFile(filepath.Join(root, "e2e/fixtures/licence-test-page.png"))
	require.NoError(t, err)
	digest := sha256.Sum256(image)
	evidence := base + "/licences/" + licence + "/evidence/" + file
	call(t, "PUT", evidence, owner, map[string]any{"filename": "TEST-ward-licence.png", "content_type": "image/png", "size": len(image), "sha256": hex.EncodeToString(digest[:])}, 201)
	response := upload("PUT", evidence+"/content", owner, image, "image/png")
	require.Equal(t, 202, response.Code, response.Body.String())
	var database string
	require.NoError(t, db.WithSystem(t.Context(), func(tx *gorm.DB) error { return tx.Raw(`SELECT current_database()`).Scan(&database).Error }))
	worker, err := tenantdb.OpenRuntime(t.Context(), testinfra.PharmacyEvidenceWorkerDSN(t, database))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, worker.Close()) })
	scanner, err := attachments.NewClamAV(testinfra.ClamAVProtocol(t, "stream: OK\x00"), time.Second, attachments.MaxFileBytes)
	require.NoError(t, err)
	processor, err := pharmacy.NewLicenceEvidenceProcessor(t.Context(), worker, files, scanner)
	require.NoError(t, err)
	state, err := processor.Process(t.Context(), pharmacycontract.LicenceEvidenceScanInput{TenantID: testutil.TenantA, OutletID: f.outlet, LicenceID: licence, FileID: file, ScanAttempt: 1})
	require.NoError(t, err)
	require.Equal(t, "available", state)
	call(t, "POST", base+"/licences/"+licence+"/review", pharmacist, map[string]any{"decision": "approved", "reason": "TEST independent synthetic licence review"}, 200)
	call(t, "PUT", base+"/tax-registrations/"+v7(), owner, map[string]any{"jurisdiction_code": "27", "identifier": "27PQRST5678K2Z1", "effective_from": today}, 201)
	call(t, "PUT", base+"/invoice-profile/"+v7(), owner, map[string]any{"legal_name": "TEST Ward Pharmacy", "address": "TEST Pune", "invoice_prefix": "WI"}, 201)
	declaration := v7()
	call(t, "PUT", base+"/catalogue/products/"+f.product+"/schedule/"+declaration, owner, map[string]any{"regulatory_class": "none", "ndps": false, "source": "TEST synthetic unscheduled product"}, 201)
	call(t, "POST", base+"/catalogue/products/"+f.product+"/schedule/"+declaration+"/review", pharmacist, map[string]any{"decision": "approved", "reason": "TEST independent synthetic classification"}, 200)
	call(t, "PUT", base+"/catalogue/products/"+f.product+"/tax-classifications/"+v7(), owner, map[string]any{"classification_code": "30049099", "supply_nature": "taxable", "rate_percent": "12", "effective_from": today}, 201)
	quarantine, shelf, batch := v7(), v7(), v7()
	call(t, "PUT", base+"/stock/locations/"+quarantine, owner, map[string]any{"code": "TEST-WARD-Q", "name": "TEST Ward quarantine"}, 200)
	call(t, "PUT", base+"/stock/locations/"+shelf, owner, map[string]any{"code": "TEST-WARD-S", "name": "TEST Ward shelf", "stock_status": "sellable"}, 200)
	call(t, "PUT", base+"/stock/batches/"+batch, owner, map[string]any{"product_id": f.product, "lot_number": "TEST-WARD-LOT", "expires_on": "2030-12-31", "mrp_minor": 12500}, 200)
	call(t, "PUT", base+"/stock/movements/"+v7(), owner, map[string]any{"batch_id": batch, "location_id": quarantine, "kind": "receipt", "quantity_units": 20, "reason": "TEST ward receipt", "source_reference": "TEST-WARD-GRN"}, 200)
	call(t, "PUT", base+"/stock/releases/"+v7(), pharmacist, map[string]any{"batch_id": batch, "from_location_id": quarantine, "to_location_id": shelf, "quantity_units": 20, "reason": "TEST physical release"}, 200)
	pharmacistOnly()
	snapshot := gin.New()
	source, err := release.DevelopmentFixture("dev", "http://auth.tesserix.localhost:20080", "true")
	require.NoError(t, err)
	require.NoError(t, source.Refresh(t.Context()))
	go source.Run(t.Context())
	snapshot.GET("/v1/workspace/release-capabilities", authn.Middleware(verifier, iam.NewRevocationChecker(db)), source.Capabilities)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/workspace/release-capabilities" {
			snapshot.ServeHTTP(w, r)
			return
		}
		gateway.ServeHTTP(w, r)
	}))
	defer server.Close()
	material, err := json.Marshal(map[string]any{"app_url": appURL, "gateway_url": server.URL, "tenant_id": testutil.TenantA, "pharmacy": f.pharmacy, "outlet": f.outlet, "hospital": f.hospital, "department": f.department, "accounts": map[string]any{"requester": map[string]string{"token": tokens[requester], "subject": requester}, "pharmacist": map[string]string{"token": tokens[pharmacist], "subject": pharmacist}}})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "node", filepath.Join(root, "scripts/verify-ward-indent.mjs"))
	command.Dir = root
	command.Stdin = bytes.NewReader(material)
	output, err := command.CombinedOutput()
	for _, token := range tokens {
		output = bytes.ReplaceAll(output, []byte(token), []byte("[redacted]"))
	}
	require.NoError(t, err, "ward indent browser acceptance: %s", output)
	t.Log(string(output))
	var receipt struct {
		SaleID string `json:"sale_id"`
	}
	require.NoError(t, json.Unmarshal(output, &receipt))
	require.NotEmpty(t, receipt.SaleID)
	var reversals int64
	require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT count(*) FROM outbox_events WHERE subject=? AND payload->'data'->>'sale_id'=?`, pharmacycontract.SubjectAdmissionChargeReversed, receipt.SaleID).Scan(&reversals).Error
	}))
	require.EqualValues(t, 1, reversals, "browser return creates one admission reversal")
}
