package bootstrap_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/modules/pharmacy"
	"github.com/tesserix/helivanta/internal/modules/supply"
	"github.com/tesserix/helivanta/internal/modules/workforce"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

func TestSoleOwnerIndependentEmployerLinkRetainsProvisionalReview(t *testing.T) {
	for _, scenario := range []struct{ kind, extra string }{{"pharmacy", ""}, {"supplier", ""}, {"pharmacy", "pharmacy"}, {"supplier", "pharmacy"}, {"pharmacy", "hospital"}, {"pharmacy", "owner"}, {"pharmacy", "notice_failure"}} {
		kind := scenario.kind
		t.Run(fmt.Sprintf("%s/extra=%s", kind, scenario.extra), func(t *testing.T) {
			graph, err := authz.NewClient(t.Context(), testinfra.StartOpenFGA(t), testinfra.IsolationKey(t))
			require.NoError(t, err)
			for _, role := range []authz.Role{authz.RoleTenantAdmin, authz.RoleStaffMember} {
				require.NoError(t, graph.GrantTenantRole(t.Context(), testutil.TenantA, role))
			}
			require.NoError(t, graph.GrantRole(t.Context(), testutil.TenantA, "user-admin", authz.RoleTenantAdmin))
			require.NoError(t, graph.GrantRole(t.Context(), testutil.TenantA, "user-owner2", authz.RoleStaffMember))
			require.NoError(t, graph.GrantRole(t.Context(), testutil.TenantA, "user-ordinary", authz.RoleStaffMember))
			require.NoError(t, graph.GrantTenantRole(t.Context(), testutil.TenantB, authz.RoleStaffMember))
			require.NoError(t, graph.GrantRole(t.Context(), testutil.TenantB, "user-foreign", authz.RoleStaffMember))
			router, db, _, _ := testutil.NewHarness(t, testutil.HarnessOptions{
				Tokens: map[string]string{"admin": testutil.TenantA, "owner2": testutil.TenantA, "ordinary": testutil.TenantA, "foreign": testutil.TenantB},
				Perms: map[string][]authz.Permission{
					"admin":  {iam.PermGovernanceRead, workforce.PermHospitalManage, workforce.PermSupplierManage, workforce.PermEnrollmentManage, workforce.PermIndependentLoginManage, workforce.PermIndependentLoginReview, pharmacy.PermCatalogueWrite, pharmacy.PermAccessManage, supply.PermPartyWrite, supply.PermOrganizationManage},
					"owner2": {iam.PermGovernanceRead, workforce.PermIndependentLoginReview},
				},
				Modules: []platform.Module{iam.New(nil).SetMembershipIdentityReader(&governanceNativeIdentity{}), workforce.New(), pharmacy.New(), supply.New()}, Writer: graph, Roles: graph, Membership: graph,
			})
			require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
				return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'user-admin','tenant_admin'),(?,'user-owner2','staff_member'),(?,'user-ordinary','staff_member')`, testutil.TenantA, testutil.TenantA, testutil.TenantA).Error
			}))
			require.NoError(t, db.WithTenant(t.Context(), testutil.TenantB, func(tx *gorm.DB) error {
				return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key)VALUES(?,'user-foreign','staff_member')`, testutil.TenantB).Error
			}))
			call := func(method, path, actor, body string, status int) string {
				t.Helper()
				response := governanceRequest(router, method, path, actor, body)
				if actor == "foreign" {
					request := httptest.NewRequest(method, path, strings.NewReader(body))
					request.Header.Set("Authorization", "Bearer "+actor)
					request.Header.Set("Content-Type", "application/json")
					request.Header.Set("X-Helivanta-Expected-Tenant", testutil.TenantB)
					request.Header.Set("X-Helivanta-Expected-Subject", "user-foreign")
					response = httptest.NewRecorder()
					router.ServeHTTP(response, request)
				}
				require.Equal(t, status, response.Code, response.Body.String())
				return response.Body.String()
			}
			employer, staff, link := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
			family := "pharmacies"
			if kind == "pharmacy" {
				call("PUT", "/v1/pharmacy/pharmacies/"+employer.String(), "admin", `{"code":"TEST-RETAIL-OWNER","name":"TEST independent pharmacy","ownership_type":"independent"}`, 200)
			} else {
				family = "suppliers"
				call("PUT", "/v1/supply/parties/"+employer.String(), "admin", `{"expected_version":0,"code":"TEST-SUP-OWNER","record_kind":"owned_organisation","legal_name":"TEST supplier","trading_name":"TEST supplier","business_kind":"wholesaler","country_code":"IN","jurisdiction":"IN-OD","registration_number":"TEST-SUP-1","corporate_group":"","website":"","default_credit_days":30,"contacts":[],"addresses":[],"tax_registrations":[]}`, 200)
			}
			base := "/v1/workforce/" + family + "/" + employer.String()
			call("PUT", base, "admin", `{}`, 200)
			call("PUT", base+"/access/user-admin", "admin", `{"level":"manager"}`, 200)
			staffPath := base + "/staff/" + staff.String()
			call("PUT", staffPath+"?directory_context=v1", "admin", `{"employee_code":"TEST-OWNER","display_name":"TEST owner Staff","job_category":"pharmacist","employment_status":"active","expected_version":0,"directory_context_version":"v1"}`, 200)
			if scenario.extra == "owner" {
				require.NoError(t, graph.GrantRole(t.Context(), testutil.TenantA, "user-owner2", authz.RoleTenantAdmin))
				require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
					return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key)VALUES(?,'user-owner2','tenant_admin')`, testutil.TenantA).Error
				}))
			} else if scenario.extra != "" && scenario.extra != "notice_failure" {
				extra := uuid.Must(uuid.NewV7()).String()
				if scenario.extra == "hospital" {
					call("PUT", "/v1/workforce/hospitals/"+extra, "admin", `{"name":"TEST additional hospital"}`, 200)
				} else {
					call("PUT", "/v1/pharmacy/pharmacies/"+extra, "admin", `{"code":"TEST-OTHER-OWNER","name":"TEST second independent pharmacy","ownership_type":"independent"}`, 200)
					call("PUT", "/v1/workforce/pharmacies/"+extra, "admin", `{}`, 200)
				}
			}
			path := staffPath + "/account-links/" + link.String()
			proposal := `{"expected_staff_version":1,"subject":"user-ordinary","reason":"TEST verified personal owner account"}`
			if scenario.extra == "notice_failure" {
				require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_review_notice_failure", SQL: `CREATE FUNCTION test_review_notice_failure() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'TEST review notice unavailable';END$$;CREATE TRIGGER test_review_notice_failure BEFORE INSERT ON iam_login_link_reviews FOR EACH ROW EXECUTE FUNCTION test_review_notice_failure();`}}))
				call("PUT", path, "admin", proposal, 500)
				require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
					if err := tx.Exec(`SELECT set_config('app.workforce_subject','user-admin',true),set_config('app.workforce_hospital',?,true),set_config('app.workforce_login_link_access','authorized',true)`, employer).Error; err != nil {
						return err
					}
					var count int64
					if err := tx.Table("workforce_login_links").Where("tenant_id=? AND hospital_id=? AND id=?", testutil.TenantA, employer, link).Count(&count).Error; err != nil {
						return err
					}
					require.Zero(t, count, "failed notice rolls back the link admission")
					return nil
				}))
				return
			}
			first := call("PUT", path, "admin", proposal, http.StatusCreated)
			view := call("GET", path, "admin", "", http.StatusOK)
			if scenario.extra != "" {
				require.Contains(t, view, `"status":"pending"`)
				notices := call("GET", "/v1/iam/login-link-reviews", "admin", "", 200)
				require.Contains(t, notices, `"data":[]`)
				return
			}
			require.Contains(t, view, `"status":"provisional_active"`)
			require.Contains(t, view, `"version":2`)
			require.JSONEq(t, first, call("PUT", path, "admin", proposal, http.StatusOK))
			call("PUT", path, "admin", `{"expected_staff_version":1,"subject":"user-ordinary","reason":"Changed intent"}`, 409)
			notices := call("GET", "/v1/iam/login-link-reviews", "admin", "", 200)
			var queue struct {
				Data []map[string]any `json:"data"`
			}
			require.NoError(t, json.Unmarshal([]byte(notices), &queue))
			require.Len(t, queue.Data, 1)
			require.Equal(t, kind, queue.Data[0]["employer_kind"])
			require.Equal(t, link.String(), queue.Data[0]["link_id"])
			call("GET", "/v1/iam/login-link-reviews", "ordinary", "", 403)
			denied := call("GET", path, "foreign", "", 403)
			require.JSONEq(t, denied, call("GET", base+"/staff/"+uuid.Must(uuid.NewV7()).String()+"/account-links/"+uuid.Must(uuid.NewV7()).String(), "foreign", "", 403), "permission-before-object denial does not disclose existence")
			decision := `{"expected_version":2,"decision":"approve","reason":"TEST self review refused"}`
			call("PUT", path+"/commands/"+uuid.Must(uuid.NewV7()).String(), "admin", decision, 409)

			require.NoError(t, graph.GrantRole(t.Context(), testutil.TenantA, "user-owner2", authz.RoleTenantAdmin))
			require.NoError(t, db.WithTenant(t.Context(), testutil.TenantA, func(tx *gorm.DB) error {
				return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'user-owner2','tenant_admin')`, testutil.TenantA).Error
			}))
			call("GET", "/v1/iam/login-link-reviews", "owner2", "", 200)
			commandPath := path + "/commands/" + uuid.Must(uuid.NewV7()).String()
			reject := `{"expected_version":2,"decision":"reject","reason":"TEST independent owner rejects link"}`
			rejected := call("PUT", commandPath, "owner2", reject, 201)
			require.Contains(t, rejected, `"status":"rejected"`)
			call("GET", path, "admin", "", 200)
			require.JSONEq(t, rejected, call("GET", commandPath, "owner2", "", 200))
			require.JSONEq(t, rejected, call("PUT", commandPath, "owner2", reject, 200))
			activePath := staffPath + "/account-links/" + uuid.Must(uuid.NewV7()).String()
			call("PUT", activePath, "admin", proposal, 201)
			call("PUT", activePath+"/commands/"+uuid.Must(uuid.NewV7()).String(), "owner2", `{"expected_version":1,"decision":"approve","reason":"TEST independently restored current identity"}`, 201)
			guard := workforce.New().IndependentStaffIdentities(db)
			calls := 0
			useCurrent := func() error {
				ctx := tenantdb.WithActor(t.Context(), "user-ordinary")
				return db.WithGuardedTenantCommand(ctx, testutil.TenantA, time.Now().Add(5*time.Second), func(*gorm.DB) error { return nil }, func(commandCtx context.Context) error {
					return guard.WithCurrentIndependentStaff(commandCtx, authz.IndependentStaffScope{TenantID: testutil.TenantA, EmployerKind: kind, EmployerID: employer, Subject: "user-ordinary"}, func(_ context.Context, ref authz.IndependentStaffReference) error {
						require.Equal(t, staff, ref.StaffID)
						calls++
						return nil
					})
				})
			}
			require.NoError(t, useCurrent())
			edit := func(version int, status string) {
				body := fmt.Sprintf(`{"employee_code":"TEST-OWNER","display_name":"TEST owner Staff","job_category":"pharmacist","employment_status":%q,"expected_version":%d,"directory_context_version":"v1"}`, status, version)
				call("PUT", staffPath+"?directory_context=v1", "admin", body, 200)
			}
			edit(1, "inactive")
			require.Contains(t, call("GET", activePath, "admin", "", 200), `"status":"revoked"`)
			require.ErrorIs(t, useCurrent(), authz.ErrScopedCommandDenied)
			edit(2, "active")
			require.ErrorIs(t, useCurrent(), authz.ErrScopedCommandDenied, "reactivation cannot revive an old link")
			require.Equal(t, 1, calls)
			require.JSONEq(t, rejected, call("GET", commandPath, "owner2", "", 200))
			require.JSONEq(t, rejected, call("PUT", commandPath, "owner2", reject, 200))
			require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_independent_receipt_audit_failure", SQL: `CREATE FUNCTION test_independent_receipt_audit_failure() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.action='workforce.login_link.read' THEN RAISE EXCEPTION 'TEST receipt read audit unavailable';END IF;RETURN NEW;END$$;CREATE TRIGGER test_independent_receipt_audit_failure BEFORE INSERT ON workforce_audit FOR EACH ROW EXECUTE FUNCTION test_independent_receipt_audit_failure();`}}))
			for _, method := range []string{"GET", "PUT"} {
				body := ""
				if method == "PUT" {
					body = reject
				}
				failure := call(method, commandPath, "owner2", body, 500)
				require.NotContains(t, failure, "TEST independent owner rejects link")
			}
			require.NoError(t, db.Migrate(t.Context(), []tenantdb.Migration{{ID: "test_independent_receipt_audit_restore", SQL: `DROP TRIGGER test_independent_receipt_audit_failure ON workforce_audit;DROP FUNCTION test_independent_receipt_audit_failure();`}}))
			require.JSONEq(t, rejected, call("GET", commandPath, "owner2", "", 200))
			require.JSONEq(t, rejected, call("PUT", commandPath, "owner2", reject, 200))
		})
	}
}
