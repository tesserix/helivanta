//go:build catalogueproposalbrowser

package globalapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	pharmacycontract "github.com/tesserix/helivanta/internal/modules/pharmacy/contract"
	"github.com/tesserix/helivanta/internal/modules/workforce"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/release"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/attachments"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/onboarding-service/api/customercontract"
	"gorm.io/gorm"
)

type identityBoundaryFlags []byte

func (payload identityBoundaryFlags) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(payload))}, nil
}

func TestCatalogueProposalBuiltBrowser(t *testing.T) {
	appURL := os.Getenv("HELIVANTA_PROPOSAL_BROWSER_URL")
	require.NotEmpty(t, appURL, "the hosted built shell must be running")
	for _, ownership := range []string{"independent", "hospital_owned"} {
		t.Run(ownership, func(t *testing.T) {
			cloud := testinfra.NewGCSProtocol(t)
			files, err := attachments.NewGCS(cloud.Client, cloud.Quarantine, cloud.Released)
			require.NoError(t, err)
			policy, err := release.DevelopmentFixture("dev", "http://auth.tesserix.localhost:20080", "true", "team_accounts", "pharmacy_setup", "pharmacy_catalogue_proposals", "pharmacy_catalogue_identity")
			require.NoError(t, err)
			require.NoError(t, policy.Refresh(t.Context()))
			go policy.Run(t.Context())
			names, err := policy.Snapshot(t.Context(), uuid.MustParse(testutil.TenantA), "user-owner")
			require.NoError(t, err)
			features := map[string]any{}
			for _, capability := range names.Capabilities {
				features["helivanta.release."+capability.Key] = map[string]bool{"defaultValue": true}
			}
			flags, err := json.Marshal(map[string]any{"features": features})
			require.NoError(t, err)
			normal, err := release.New(release.Config{URL: "https://normal-release.invalid", ClientKey: "synthetic-browser", Client: &http.Client{Transport: identityBoundaryFlags(flags)}})
			require.NoError(t, err)
			require.NoError(t, normal.Refresh(t.Context()))
			go normal.Run(t.Context())
			var activePolicy atomic.Pointer[release.Service]
			activePolicy.Store(policy)

			var enforce atomic.Bool
			signer, verifier := testutil.NewSessionSignerForTest(t)
			admin := []authz.Permission{pharmacy.PermCatalogueRead, pharmacy.PermCatalogueWrite, pharmacy.PermAccessManage}
			tenants := map[string]string{"owner": testutil.TenantA, "reader": testutil.TenantA, "foreign": testutil.TenantB}
			owner, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{
				Tokens: tenants, Perms: map[string][]authz.Permission{"owner": admin, "reader": {pharmacy.PermCatalogueRead}, "foreign": admin},
				Verifier: authn.NewSessionVerifier(verifier), Modules: []platform.Module{iam.New(nil), testutil.CatalogueSourceModule(), pharmacy.New(), workforce.New()},
				Documents: files, PharmacyEvidenceEnabled: true, ReleasePolicy: policy,
				ReleaseAdmission: func(method, path string) gin.HandlerFunc {
					return func(c *gin.Context) {
						if enforce.Load() {
							activePolicy.Load().Admission(method, path)(c)
							return
						}
						c.Next()
					}
				},
			})
			owner.GET("/v1/workspace/release-capabilities", authn.Middleware(authn.NewSessionVerifier(verifier), revocationState{}), func(c *gin.Context) { activePolicy.Load().Capabilities(c) })
			owner.POST("/v1/_fixture/normal-policy", authn.Middleware(authn.NewSessionVerifier(verifier), revocationState{}), func(c *gin.Context) {
				principal, ok := authn.PrincipalFrom(c)
				if !ok || principal.Subject != "user-owner" || principal.TenantID != testutil.TenantA {
					c.AbortWithStatus(404)
					return
				}
				activePolicy.Store(normal)
				c.Status(204)
			})
			upstream := httptest.NewServer(owner)
			t.Cleanup(upstream.Close)
			gateway, err := New(Config{Development: true, Timeout: 10 * time.Second, Upstreams: map[string]string{"platform": upstream.URL, "pharmacy": upstream.URL, "workforce": upstream.URL}})
			require.NoError(t, err)
			server := httptest.NewServer(gateway)
			t.Cleanup(server.Close)
			tokens := map[string]string{}
			for actor, tenant := range tenants {
				tokens[actor], err = signer.Mint("user-"+actor, tenant, time.Now(), time.Now().Add(15*time.Minute), "", "")
				require.NoError(t, err)
			}
			call := func(method, path, contentType string, body []byte, status int) []byte {
				t.Helper()
				r := httptest.NewRequest(method, path, bytes.NewReader(body))
				r.Header.Set("Authorization", "Bearer "+tokens["owner"])
				r.Header.Set("Content-Type", contentType)
				w := httptest.NewRecorder()
				gateway.ServeHTTP(w, r)
				require.Equal(t, status, w.Code, "%s %s: %s", method, path, w.Body.String())
				return w.Body.Bytes()
			}
			pharmacyID, outletID, batchID, fileID, previewID := v7(), v7(), v7(), v7(), v7()
			root := "/v1/pharmacy/pharmacies/" + pharmacyID
			call("PUT", root, "application/json", fmt.Appendf(nil, `{"code":"TEST-PROPOSAL","name":"TEST Proposal pharmacy","ownership_type":%q}`, ownership), 200)
			root += "/outlets/" + outletID
			call("PUT", root, "application/json", []byte(`{"code":"TEST-MAIN","name":"TEST Proposal outlet","country_code":"IN","timezone":"Asia/Kolkata"}`), 200)
			call("PUT", root+"/access/user-owner", "application/json", []byte(`{"level":"editor"}`), 200)
			call("PUT", root+"/access/user-reader", "application/json", []byte(`{"level":"reader"}`), 200)
			kind, resource := customercontract.Pharmacy, pharmacyID
			if ownership == "hospital_owned" {
				kind, resource = customercontract.Hospital, v7()
			}
			workspace := customercontract.Workspace{TenantID: testutil.TenantA, OrganizationID: "helivanta-" + testutil.TenantA, OwnerSubject: "user-owner", ExistingOwner: true, ResourceID: resource, Setup: customercontract.Setup{Name: "TEST Proposal workspace", Kind: kind, CountryCode: customercontract.India, StateCode: customercontract.Odisha}}
			require.NoError(t, workspace.Validate())
			fixtureContext := tenantdb.WithActor(t.Context(), "synthetic-onboarding-fixture")
			require.NoError(t, db.WithGuardedTenantCommand(fixtureContext, testutil.TenantA, time.Now().Add(time.Minute), func(*gorm.DB) error { return nil }, func(ctx context.Context) error {
				return workforce.NewCustomerWorkspaceInitializer(platform.Deps{DB: db, PharmacyEmployers: pharmacy.New().PharmacyEmployers(db)})(ctx, workspace)
			}))
			source := []byte("Code,Label,Kind,GTIN,Maker\n,TEST private medicine row,,,  TEST source maker  \nTEST-PACK,TEST Stock,medicine,8901234567890,\n")
			batchRoot := root + "/catalogue/imports/" + batchID
			call("PUT", batchRoot, "application/json", fmt.Appendf(nil, `{"file_id":%q,"filename":"TEST proposal.csv","content_type":"text/csv","size":%d,"sha256":"%x"}`, fileID, len(source), sha256.Sum256(source)), 201)
			call("PUT", batchRoot+"/source", "text/csv", source, 202)
			var database string
			require.NoError(t, db.WithSystem(t.Context(), func(tx *gorm.DB) error { return tx.Raw("SELECT current_database()").Scan(&database).Error }))
			workerDB, err := tenantdb.OpenRuntime(t.Context(), testinfra.PharmacyEvidenceWorkerDSN(t, database))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, workerDB.Close()) })
			scanner, err := attachments.NewClamAV(testinfra.ClamAVProtocol(t, "stream: OK\x00"), time.Second, attachments.MaxFileBytes)
			require.NoError(t, err)
			processor, err := pharmacy.NewCatalogueSourceProcessor(t.Context(), workerDB, files, scanner)
			require.NoError(t, err)
			status, err := processor.Process(t.Context(), pharmacycontract.CatalogueSourceScanInput{TenantID: testutil.TenantA, OutletID: outletID, BatchID: batchID, FileID: fileID, ScanAttempt: 1})
			require.NoError(t, err)
			require.Equal(t, "available", status)
			testutil.PublishCatalogueSource(t, db, "active")
			var progress struct {
				SourceVersion int64 `json:"source_version"`
			}
			require.NoError(t, json.Unmarshal(call("GET", batchRoot, "application/json", nil, 200), &progress))
			require.Positive(t, progress.SourceVersion)
			previewRoot := batchRoot + "/previews/" + previewID
			call("PUT", previewRoot, "application/json", fmt.Appendf(nil, `{"source_version":%d,"expected_preview_version":0,"sheet_name":"","columns":[{"header":"Code","field":"local_code"},{"header":"Label","field":"brand_name"},{"header":"Kind","field":"item_class"},{"header":"GTIN","field":"gtin"},{"header":"Maker","field":"manufacturer"}]}`, progress.SourceVersion), 201)
			var rows struct {
				Data []pharmacy.CatalogueImportPreviewRow `json:"data"`
			}
			require.NoError(t, json.Unmarshal(call("GET", previewRoot+"/rows", "application/json", nil, 200), &rows))
			require.Len(t, rows.Data, 2)
			var original *pharmacy.CatalogueImportPreviewRow
			for index := range rows.Data {
				if rows.Data[index].SourceRow == 2 {
					original = &rows.Data[index]
				}
			}
			require.NotNil(t, original)
			manufacturers := []string{}
			for _, field := range original.Fields {
				if field.Field == "manufacturer" {
					manufacturers = append(manufacturers, field.Text)
				}
			}
			require.Equal(t, []string{"  TEST source maker  "}, manufacturers)
			require.NotEmpty(t, original.Concerns)

			enforce.Store(true)
			material, err := json.Marshal(map[string]any{"app_url": appURL, "gateway_url": server.URL, "control_url": upstream.URL, "tenant_id": testutil.TenantA, "pharmacy": pharmacyID, "outlet": outletID, "batch": batchID, "preview": previewID, "row": original.ID, "tokens": tokens, "ownership": ownership})
			require.NoError(t, err)
			workspaceDir, err := filepath.Abs("../../..")
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
			defer cancel()
			command := exec.CommandContext(ctx, "node", filepath.Join(workspaceDir, "scripts/verify-catalogue-proposals.mjs"))
			command.Dir, command.Stdin = workspaceDir, bytes.NewReader(material)
			output, err := command.CombinedOutput()
			require.NoError(t, err, "built proposal acceptance: %s", output)
			t.Log(string(output))
			require.NoError(t, db.WithTenant(tenantdb.WithActor(t.Context(), "user-owner"), testutil.TenantA, func(tx *gorm.DB) error {
				if err := tx.Exec("SELECT set_config('app.pharmacy_subject','user-owner',true),set_config('app.pharmacy_outlet',?,true),set_config('app.pharmacy_id',?,true)", outletID, pharmacyID).Error; err != nil {
					return err
				}
				for table, expected := range map[string]int64{"pharmacy_catalogue_import_selections": 1, "pharmacy_catalogue_import_validations": 1, "pharmacy_catalogue_import_validation_chunks": 1, "pharmacy_catalogue_import_validation_rows": 2, "pharmacy_catalogue_products": 0, "pharmacy_stock_movements": 0} {
					var count int64
					if err := tx.Table(table).Where("tenant_id=? AND outlet_id=?", testutil.TenantA, outletID).Count(&count).Error; err != nil {
						return err
					}
					require.Equal(t, expected, count, table)
				}
				return nil
			}))
		})
	}
}
