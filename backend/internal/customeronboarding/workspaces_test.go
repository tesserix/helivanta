package customeronboarding_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/customeronboarding"
	"github.com/tesserix/helivanta/internal/globalapi"
	"github.com/tesserix/helivanta/internal/modules/iam"       //nolint:depguard // composition test exercises the owner boundary
	"github.com/tesserix/helivanta/internal/modules/pharmacy"  //nolint:depguard // composition test exercises the owner boundary
	"github.com/tesserix/helivanta/internal/modules/workforce" //nolint:depguard // composition test exercises the owner boundary
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/onboarding-service/api/customercontract"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestInitialWorkspaceCommandsFailClosedWithoutTheirOwnerGuard(t *testing.T) {
	tenant := uuid.NewString()
	in := customercontract.Workspace{TenantID: tenant, OrganizationID: "helivanta-" + tenant, OwnerSubject: "owner-" + tenant, ResourceID: uuid.Must(uuid.NewV7()).String(), Setup: customercontract.Setup{Name: "TEST Hospital", Kind: customercontract.Hospital, CountryCode: customercontract.India, StateCode: customercontract.Odisha}}
	called := false
	err := iam.NewCustomerWorkspaceAuthority(platform.Deps{})(t.Context(), in, func(context.Context) error { called = true; return nil })
	require.Error(t, err)
	require.False(t, called)
	require.Error(t, workforce.NewCustomerWorkspaceInitializer(platform.Deps{})(t.Context(), in))
	in.Kind = customercontract.Pharmacy
	require.Error(t, pharmacy.NewCustomerWorkspaceInitializer(platform.Deps{})(t.Context(), in))
}

func TestInitialCustomerWorkspaceCreatesOnlyOwnedResourcesAndNeverRestoresRevokedAccess(t *testing.T) {
	verifyCustomerWorkspaceOwnership(t, false)
}

func TestExistingCustomerWorkspaceCreatesOnlyOwnedResourcesAndNeverRestoresRevokedAccess(t *testing.T) {
	verifyCustomerWorkspaceOwnership(t, true)
}

func verifyCustomerWorkspaceOwnership(t *testing.T, existingOwner bool) {
	t.Helper()
	r, db, _, ctx := testutil.NewHarness(t, testutil.HarnessOptions{
		Modules: []platform.Module{iam.New(nil), pharmacy.New(), workforce.New()},
		Tokens:  map[string]string{"onboarding-a": testutil.TenantA, "onboarding-b": testutil.TenantB},
	})
	ctx = tenantdb.WithActor(ctx, "synthetic-customer-setup-reviewer")
	deps := platform.Deps{DB: db, PharmacyEmployers: pharmacy.New().PharmacyEmployers(db)}
	authority := iam.NewCustomerWorkspaceAuthority(deps)
	workforceInit := workforce.NewCustomerWorkspaceInitializer(deps)
	pharmacyInit := pharmacy.NewCustomerWorkspaceInitializer(deps)
	gin.SetMode(gin.TestMode)
	private := gin.New()
	initializationErrors := make(chan error, 1)
	observedAuthority := func(current context.Context, in customercontract.Workspace, action func(context.Context) error) error {
		err := authority(current, in, action)
		initializationErrors <- err
		return err
	}
	private.POST("/internal/v1/customer-workspaces", customeronboarding.NewWorkspaceHandler(provisioningCaller{}, observedAuthority, workforceInit, pharmacyInit))
	server := httptest.NewServer(private)
	t.Cleanup(server.Close)
	gateway, err := globalapi.New(globalapi.Config{Upstreams: map[string]string{"platform": server.URL}, Development: true, Timeout: 10 * time.Second})
	require.NoError(t, err)
	submit := func(in customercontract.Workspace) *httptest.ResponseRecorder {
		raw, e := json.Marshal(in)
		require.NoError(t, e)
		request := httptest.NewRequest(http.MethodPost, "/internal/v1/customer-workspaces", bytes.NewReader(raw))
		request.Header.Set("X-Onboarding-Token", "Bearer synthetic-provisioner")
		response := httptest.NewRecorder()
		gateway.ServeHTTP(response, request)
		select {
		case err := <-initializationErrors:
			if response.Code >= 500 {
				require.NoError(t, err, "initialization owner command failed")
			}
		default:
		}
		return response
	}
	for _, kind := range []customercontract.Kind{customercontract.Hospital, customercontract.Pharmacy} {
		tenant := testutil.TenantA
		if kind == customercontract.Pharmacy {
			tenant = testutil.TenantB
		}
		subject := "owner-" + tenant
		if existingOwner {
			subject = "existing-native-customer-owner"
		}
		in := customercontract.Workspace{TenantID: tenant, OrganizationID: "helivanta-" + tenant, OwnerSubject: subject, ExistingOwner: existingOwner, ResourceID: uuid.Must(uuid.NewV7()).String(), Setup: customercontract.Setup{Name: "TEST Workspace", Kind: kind, CountryCode: customercontract.India, StateCode: customercontract.Odisha}}
		address := customercontract.BusinessAddress{Line1: "10 Test Road", Line2: "Test Building", City: "Bhubaneswar", District: "Khordha", PostalCode: "751001", StateCode: customercontract.Odisha, CountryCode: customercontract.India}
		in.Profile = &customercontract.OrganizationProfile{Contact: customercontract.BusinessContact{Phone: "+919876543210", Email: "office@example.test"}, HeadOffice: address, MainBranch: customercontract.MainBranch{Name: "Main branch", Address: address}}
		require.NoError(t, db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
			if err := tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,?,'tenant_admin')`, tenant, subject).Error; err != nil {
				return err
			}
			return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) VALUES(?,'system:serviceaccount:onboarding:onboarding-api','membership_verified','hospital_onboarding',?)`, tenant, tenant).Error
		}))
		response := submit(in)
		require.Equal(t, 200, response.Code, response.Body.String())
		var receipt customercontract.Receipt
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &receipt))
		require.NoError(t, receipt.Validate())
		require.Equal(t, customercontract.Ready, receipt.State)
		require.Equal(t, in.ResourceID, receipt.ResourceID)
		contextToken := "onboarding-a"
		if kind == customercontract.Pharmacy {
			contextToken = "onboarding-b"
		}
		workspaceContext := testutil.Do(r, "GET", "/v1/workforce/workspace-context", contextToken, "")
		require.Equal(t, 200, workspaceContext.Code, workspaceContext.Body.String())
		require.JSONEq(t, fmt.Sprintf(`{"tenant_id":%q,"subject":%q,"kind":%q}`, tenant, "user-"+contextToken, kind), workspaceContext.Body.String())

		require.NoError(t, db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
			table := "workforce_hospitals"
			if kind == customercontract.Pharmacy {
				table = "pharmacy_organizations"
			}
			var stored []byte
			if err := tx.Raw("SELECT onboarding_profile FROM "+table+" WHERE tenant_id=? AND id=?", tenant, in.ResourceID).Row().Scan(&stored); err != nil {
				return err
			}
			var profile customercontract.OrganizationProfile
			require.NoError(t, json.Unmarshal(stored, &profile))
			require.Equal(t, *in.Profile, profile, "business owner lost the submitted contact or address")
			read, edit := currentProfileSQL(kind)
			var current struct {
				Profile []byte
				Version int64
			}
			if err := tx.Raw(read, tenant, in.ResourceID).Scan(&current).Error; err != nil {
				return err
			}
			require.Equal(t, int64(1), current.Version, "signup details did not become the current profile")
			require.JSONEq(t, string(stored), string(current.Profile))
			// The owner edits its details before the provisioner's replay (#1767): the replay compares intake, not this.
			edited := *in.Profile
			edited.Contact.Phone = "+919812345678"
			raw, err := json.Marshal(edited)
			require.NoError(t, err)
			if kind == customercontract.Hospital {
				if err := tx.Exec(`SELECT set_config('app.workforce_subject','synthetic-profile-editor',true)`).Error; err != nil {
					return err
				}
			}
			if err := tx.Exec(edit, string(raw), tenant, in.ResourceID).Error; err != nil {
				return err
			}
			if kind == customercontract.Pharmacy {
				var branch struct {
					Name             string
					RegulatoryStatus string
				}
				if err := tx.Table("pharmacy_outlets").Select("name,regulatory_status").Where("tenant_id=? AND pharmacy_id=? AND id=?", tenant, in.ResourceID, in.ResourceID).Take(&branch).Error; err != nil {
					return err
				}
				require.Equal(t, in.Profile.MainBranch.Name, branch.Name)
				require.Equal(t, "pending_review", branch.RegulatoryStatus)
			}
			var count int64
			if err := tx.Table("workforce_hospitals").Where("tenant_id=? AND id=? AND establishment_kind=?", tenant, in.ResourceID, kind).Count(&count).Error; err != nil {
				return err
			}
			require.Equal(t, int64(1), count, "initial workspace is not registered by its owner")
			if err := tx.Table("workforce_hospital_access").Where("tenant_id=? AND hospital_id=? AND subject=? AND level='manager'", tenant, in.ResourceID, subject).Count(&count).Error; err != nil {
				return err
			}
			require.Equal(t, int64(1), count, "initial HR governance access missing")
			if kind == customercontract.Pharmacy {
				if err := tx.Table("pharmacy_organizations").Where("tenant_id=? AND id=? AND ownership_type='independent' AND onboarding_status='draft'", tenant, in.ResourceID).Count(&count).Error; err != nil {
					return err
				}
				require.Equal(t, int64(1), count, "pharmacy owner did not create an independent draft business")
				if err := tx.Table("workforce_hospitals").Where("tenant_id=? AND establishment_kind='hospital'", tenant).Count(&count).Error; err != nil {
					return err
				}
				require.Zero(t, count, "independent signup invented a hospital")
			}
			if err := tx.Exec(`SELECT set_config('app.workforce_subject','synthetic-access-reviewer',true)`).Error; err != nil {
				return err
			}
			return tx.Exec(`DELETE FROM workforce_hospital_access WHERE tenant_id=? AND hospital_id=? AND subject=?`, tenant, in.ResourceID, subject).Error
		}))
		require.Equal(t, 200, submit(in).Code, "a replay after the owner edited its details still succeeds")
		require.NoError(t, db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
			var count int64
			if err := tx.Table("workforce_hospital_access").Where("tenant_id=? AND hospital_id=? AND subject=?", tenant, in.ResourceID, subject).Count(&count).Error; err != nil {
				return err
			}
			require.Zero(t, count, "replayed signup restored deliberately revoked access")
			read, _ := currentProfileSQL(kind)
			var current struct {
				Profile []byte
				Version int64
			}
			if err := tx.Raw(read, tenant, in.ResourceID).Scan(&current).Error; err != nil {
				return err
			}
			require.Equal(t, int64(2), current.Version, "a replay must not reset edited details")
			return tx.Exec(`DELETE FROM iam_members WHERE tenant_id=? AND subject=?`, tenant, subject).Error
		}))
		require.Equal(t, 403, submit(in).Code, "revoked tenant owner still provisioned resources")
	}
}

// currentProfileSQL reads and edits each owner's current profile (#1767): a hospital's beside its
// intake columns, a pharmacy's in its own table.
func currentProfileSQL(kind customercontract.Kind) (read, edit string) {
	if kind == customercontract.Hospital {
		return "SELECT business_profile AS profile,business_profile_version AS version FROM workforce_hospitals WHERE tenant_id=? AND id=?",
			"UPDATE workforce_hospitals SET business_profile=?::jsonb,business_profile_version=business_profile_version+1 WHERE tenant_id=? AND id=?"
	}
	return "SELECT profile,version FROM pharmacy_business_profiles WHERE tenant_id=? AND pharmacy_id=?",
		"UPDATE pharmacy_business_profiles SET profile=?::jsonb,version=version+1 WHERE tenant_id=? AND pharmacy_id=?"
}

type provisioningCaller struct{}

func (provisioningCaller) Verify(_ context.Context, credential string) error {
	if credential != "Bearer synthetic-provisioner" {
		return errors.New("denied")
	}
	return nil
}
