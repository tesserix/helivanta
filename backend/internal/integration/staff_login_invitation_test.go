package integration_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/modules/workforce"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/release"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"github.com/tesserix/onboarding-service/api/staffcontract"
	"gorm.io/gorm"
)

// errLedgerAccepted marks a statement the ledger guard let through, so a refusal
// test cannot pass on its own sentinel.
var errLedgerAccepted = errors.New("the ledger accepted the statement")

const inviteEmail = "synthetic.invitee@example.invalid"

// inviteOwner fakes onboarding-service's staff identity create, receipt and
// delivery routes (#1948), counting every call so tests can prove which
// owner mutations happened.
type inviteOwner struct {
	t  *testing.T
	mu sync.Mutex
	// createStatus 0 answers a created receipt; otherwise that status (409
	// with the contact-in-use problem, or 503 for a lost answer).
	createStatus int
	creates      []staffcontract.StaffIdentityCreateInput
	created      map[string]string // command → user id, readable after a lost answer
	actors       map[string]string // command → initiating actor, echoed in receipts
	gets         int
	// deliverStatus 0 accepts; 429 limits; 503 loses the answer; 404 and
	// 409 refuse. deliverState, when set, is the receipt state for a 200.
	deliverStatus int
	deliverState  string
	// deliverUnreadable answers a delivery 200 with a body the client cannot
	// verify (staffclient.ErrProtocol): the owner did the work, the answer is unknown.
	deliverUnreadable bool
	deliveries        []string
	// deliverers and getters hold the requested_by of each delivery and
	// receipt read ("" when the original inviter asked, O2).
	deliverers, getters []string
	// revokeStatus 0 confirms; 503 loses the answer. revocations holds each
	// revoke call, retries included; a repeated ID gets its retained answer.
	revokeStatus int
	// revokeDelivery, when set, is the delivery the owner says it superseded;
	// revokeNamesNoDelivery answers a receipt that names none.
	revokeDelivery string
	revocations    []inviteRevocation
}

type inviteRevocation struct{ ID, Actor, RequestedBy, Delivery string }

// createLostUnclaimed answers a create the owner never claimed: the answer
// is lost and the receipt read is 404 (an in-flight or failed dispatch).
const createLostUnclaimed = 599

const revokeNamesNoDelivery = "none"

func (o *inviteOwner) roundTrip(r *http.Request) (*http.Response, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	parts := strings.Split(r.URL.Path, "/")
	require.GreaterOrEqual(o.t, len(parts), 6)
	require.Equal(o.t, "staff-identities", parts[4])
	tenant, command := parts[3], parts[5]
	answer := func(status int, body any) (*http.Response, error) {
		raw, _ := json.Marshal(body)
		header := make(http.Header)
		if status == 429 {
			header.Set("Retry-After", "60")
		}
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	}
	receipt := func(user string) map[string]any {
		// The real owner binds every receipt to the command's initiating
		// actor; the client refuses any other as unverifiable.
		out := map[string]any{"schema_version": 1, "command_id": command, "tenant_id": tenant, "product_key": "helivanta", "actor_subject": o.actors[command], "command_state": "dispatched", "prepared_at": time.Now().Add(-time.Second).UTC()}
		if user != "" {
			out["command_state"], out["user_id"], out["created_at"] = "created", user, time.Now().Add(-time.Second).UTC()
		}
		return out
	}
	switch {
	case r.Method == http.MethodPut && len(parts) == 6:
		var in staffcontract.StaffIdentityCreateInput
		require.NoError(o.t, json.NewDecoder(r.Body).Decode(&in))
		o.creates = append(o.creates, in)
		o.actors[command] = in.ActorSubject
		user := fmt.Sprintf("invitee-%d", len(o.creates))
		switch o.createStatus {
		case 0:
			o.created[command] = user
			return answer(200, receipt(user))
		case 409:
			return answer(409, map[string]string{"type": "https://onboard.tesserix.app/problems/" + staffcontract.StaffContactInUseProblem})
		case createLostUnclaimed:
			return answer(503, map[string]string{"error": "x"})
		default:
			// The owner created the account, but the answer was lost.
			o.created[command] = user
			return answer(o.createStatus, map[string]string{"error": "x"})
		}
	case r.Method == http.MethodGet && len(parts) == 6:
		o.gets++
		o.getters = append(o.getters, r.URL.Query().Get("requested_by"))
		user, ok := o.created[command]
		if !ok {
			return answer(404, map[string]string{"error": "x"})
		}
		return answer(200, receipt(user))
	case r.Method == http.MethodPut && len(parts) == 8 && parts[6] == "invitations":
		o.deliveries = append(o.deliveries, parts[7])
		var body map[string]string
		require.NoError(o.t, json.NewDecoder(r.Body).Decode(&body))
		o.deliverers = append(o.deliverers, body["requested_by"])
		if o.deliverStatus != 0 {
			return answer(o.deliverStatus, map[string]string{"error": "x"})
		}
		if o.deliverUnreadable {
			return answer(200, map[string]any{"state": "email_action_required", "invitation_id": parts[7], "unexpected": true})
		}
		state := "email_action_required"
		if o.deliverState != "" {
			state = o.deliverState
		}
		return answer(200, map[string]any{"state": state, "invitation_id": parts[7], "phase": "email", "expires_at": time.Now().Add(30 * time.Minute).UTC()})
	case r.Method == http.MethodPut && len(parts) == 8 && parts[6] == "invitation-revocations":
		var body map[string]string
		require.NoError(o.t, json.NewDecoder(r.Body).Decode(&body))
		delivery := ""
		if len(o.deliveries) > 0 {
			delivery = o.deliveries[len(o.deliveries)-1]
		}
		o.revocations = append(o.revocations, inviteRevocation{ID: parts[7], Actor: body["actor_subject"], RequestedBy: body["requested_by"], Delivery: delivery})
		if o.revokeStatus != 0 {
			return answer(o.revokeStatus, map[string]string{"error": "x"})
		}
		receipt := map[string]any{"schema_version": 1, "revocation_id": parts[7], "command_id": command, "revoked_at": time.Now().UTC()}
		if o.revokeDelivery != "" {
			delivery = o.revokeDelivery
		}
		if delivery == revokeNamesNoDelivery {
			delivery = ""
		}
		if delivery != "" {
			receipt["revoked_invitation_id"] = delivery
		}
		return answer(200, receipt)
	}
	o.t.Fatalf("unexpected owner call %s %s", r.Method, r.URL.Path)
	return nil, nil
}

// inviteIAM builds IAM with the synthetic native identity for both services.
type inviteIAM struct {
	*iam.Module
	native *mfaNativeIdentity
}

func (m *inviteIAM) module(deps platform.Deps) *iam.Module {
	return iam.New(iam.NewRevocationChecker(deps.DB)).SetUserStateChecker(m.native).SetMembershipIdentityReader(m.native)
}
func (m *inviteIAM) StaffMFARecovery(deps platform.Deps) platform.StaffMFARecoveryService {
	return m.module(deps).StaffMFARecovery(deps)
}
func (m *inviteIAM) StaffLoginInvitations(deps platform.Deps) platform.StaffLoginInvitationService {
	return m.module(deps).StaffLoginInvitations(deps)
}

type inviteFixture struct {
	t                 *testing.T
	r                 *gin.Engine
	db                *tenantdb.DB
	owner             *inviteOwner
	native            *mfaNativeIdentity
	svc               platform.StaffLoginInvitationService
	service           func(capabilities ...string) platform.StaffLoginInvitationService
	base, staff, path string
}

func newInviteFixture(t *testing.T) *inviteFixture {
	t.Helper()
	owner := &inviteOwner{t: t, created: map[string]string{}, actors: map[string]string{}}
	client, err := staffclient.New(staffclient.Config{Endpoint: "http://onboarding-api.onboarding.svc.cluster.local:8080", ProductKey: "helivanta", Tokens: mfaOwnerToken{}, HTTP: &http.Client{Transport: mfaOwnerTransport(owner.roundTrip)}})
	require.NoError(t, err)
	endpoint, err := url.Parse(testinfra.StartOpenFGA(t))
	require.NoError(t, err)
	proxy := httptest.NewServer(httputil.NewSingleHostReverseProxy(endpoint))
	t.Cleanup(proxy.Close)
	fga, err := authz.NewClient(t.Context(), proxy.URL, "invite-"+uuid.NewString())
	require.NoError(t, err)
	// A login link names a current tenant account, as in the MFA fixture.
	require.NoError(t, fga.GrantTenantRole(t.Context(), staffMFATenantA, authz.RoleStaffMember))
	require.NoError(t, fga.GrantRole(t.Context(), staffMFATenantA, "user-candidate", authz.RoleStaffMember))
	native := &mfaNativeIdentity{}
	modules := []platform.Module{&inviteIAM{Module: iam.New(nil), native: native}, workforce.New()}
	r, db, bus, _ := testutil.NewHarness(t, testutil.HarnessOptions{StaffAccounts: client, GovernanceSources: testutil.GovernanceReviewProtocol,
		Tokens: map[string]string{"manager": staffMFATenantA, "other": staffMFATenantA, "candidate": staffMFATenantA, "foreign": staffMFATenantB},
		Perms: map[string][]authz.Permission{
			"manager": {workforce.PermHospitalManage, workforce.PermLoginLinkManage, workforce.PermLoginLinkReview, workforce.PermIndependentLoginManage, iam.PermMemberManage},
			"other":   {workforce.PermHospitalManage, workforce.PermLoginLinkManage}, "candidate": {workforce.PermLoginLinkManage}, "foreign": {workforce.PermLoginLinkManage},
		}, Roles: fga, Modules: modules,
	})
	require.NoError(t, db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'user-manager','tenant_admin'),(?,'user-other','tenant_admin'),(?,'user-candidate','staff_member')`, staffMFATenantA, staffMFATenantA, staffMFATenantA).Error
	}))
	f := &inviteFixture{t: t, r: r, db: db, owner: owner, native: native, base: "/v1/workforce/hospitals/" + uuid.NewString(), staff: uuid.NewString()}
	f.service = func(capabilities ...string) platform.StaffLoginInvitationService {
		policy, err := release.DevelopmentFixture("dev", "http://auth.tesserix.localhost:20080", "true", capabilities...)
		require.NoError(t, err)
		require.NoError(t, policy.Refresh(t.Context()))
		return (&inviteIAM{native: native}).StaffLoginInvitations(platform.Deps{DB: db, Bus: bus, StaffAccounts: client, StaffInvitationTargets: platform.StaffInvitationTargetReader(modules, db), Roles: fga, ReleasePolicy: policy})
	}
	f.svc = f.service()
	f.call("PUT", f.base, "manager", `{"name":"Synthetic Invitation Hospital"}`, 200)
	for _, actor := range []string{"manager", "other", "candidate"} {
		f.call("PUT", f.base+"/access/user-"+actor, "manager", `{"level":"manager"}`, 200)
	}
	f.call("PUT", f.base+"/staff/"+f.staff, "manager", `{"employee_code":"INV-01","display_name":"Synthetic Invitee","job_category":"nurse","employment_status":"active"}`, 200)
	f.path = f.base + "/staff/" + f.staff + "/login-invitations"
	return f
}

func (f *inviteFixture) call(method, path, actor, body string, status int) *httptest.ResponseRecorder {
	f.t.Helper()
	var input any
	if body != "" {
		input = json.RawMessage(body)
	}
	response := mfaRequest(f.t, f.r, method, path, actor, input)
	require.Equal(f.t, status, response.Code, response.Body.String())
	return response
}

func inviteBody(email string, version int) string {
	return fmt.Sprintf(`{"email":%q,"given_name":"Synthetic","family_name":"Invitee","expected_staff_version":%d}`, email, version)
}

func (f *inviteFixture) invite(id, actor string, status int) platform.StaffLoginInvitation {
	f.t.Helper()
	response := f.call("PUT", f.path+"/"+id, actor, inviteBody(inviteEmail, 1), status)
	var view platform.StaffLoginInvitation
	if status < 300 {
		require.NoError(f.t, json.Unmarshal(response.Body.Bytes(), &view))
	}
	return view
}

type inviteRecord struct {
	State, AccountSubject, InviterSubject string
	Version                               int64
	DeliveryID                            string
	ValidUntil                            *time.Time
	RevocationID                          string
	RevokedAt                             *time.Time
}

func (f *inviteFixture) record(id string) inviteRecord {
	f.t.Helper()
	var row inviteRecord
	require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT state,COALESCE(account_subject,'') AS account_subject,inviter_subject,version,delivery_id::text AS delivery_id,valid_until,COALESCE(revocation_id::text,'') AS revocation_id,revoked_at FROM iam_staff_login_invitations WHERE id=?`, id).Scan(&row).Error
	}))
	return row
}

func (f *inviteFixture) audits(id string) []string {
	f.t.Helper()
	var actions []string
	require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Table("audit_events").Where("resource_type='iam_staff_login_invitations' AND resource_id=? AND action NOT LIKE '%authorized' AND action<>'staff_login_invitation_disclosed'", id).Order("occurred_at").Pluck("action", &actions).Error
	}))
	return actions
}

func (f *inviteFixture) exec(statement string, args ...any) error {
	return f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error { return tx.Exec(statement, args...).Error })
}

// past ages an invitation's last change, as if its own request had ended.
// The guard keeps updated_at, so this runs as the owner, as other tests do.
func (f *inviteFixture) past(id, interval string) {
	f.t.Helper()
	require.NoError(f.t, f.db.Migrate(f.t.Context(), []tenantdb.Migration{{ID: "test_invitation_past_" + strings.ReplaceAll(id, "-", ""), SQL: `
 SELECT set_config('app.tenant_id','` + staffMFATenantA + `',true);
 ALTER TABLE iam_staff_login_invitations DISABLE TRIGGER iam_staff_login_invitation_guard;
 UPDATE iam_staff_login_invitations SET updated_at=clock_timestamp()-interval '` + interval + `' WHERE id='` + id + `';
 ALTER TABLE iam_staff_login_invitations ENABLE TRIGGER iam_staff_login_invitation_guard;`}}))
}

// due makes every unsettled invitation's next reconcile due now.
func (f *inviteFixture) due() {
	f.t.Helper()
	require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject','user-manager',true)`).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE iam_staff_login_invitations SET next_attempt_at=clock_timestamp()-interval '1 second'`).Error
	}))
}

// refuses proves the ledger guard refuses one attributed statement, and that
// the refusal is the database's, not the test's sentinel.
func (f *inviteFixture) refuses(statement string, args ...any) {
	f.t.Helper()
	err := f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject','user-manager',true)`).Error; err != nil {
			return err
		}
		result := tx.Exec(statement, args...)
		if result.Error == nil {
			return errLedgerAccepted
		}
		return result.Error
	})
	require.Error(f.t, err, statement)
	require.NotErrorIs(f.t, err, errLedgerAccepted, "the database accepted: "+statement)
}

func (f *inviteFixture) members(subject string) int64 {
	f.t.Helper()
	var n int64
	require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Table("iam_members").Where("subject=? AND role_key='staff_member'", subject).Count(&n).Error
	}))
	return n
}

func TestStaffLoginInvitationSendsOnceAndAdmitsOnAcceptance(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	view := f.invite(id, "manager", 202)
	require.Equal(t, "sent", view.State)
	require.Equal(t, inviteEmail, view.Email)
	require.Equal(t, "user-manager", view.InviterSubject)
	require.NotNil(t, view.ValidUntil)
	require.WithinDuration(t, time.Now().Add(7*24*time.Hour), *view.ValidUntil, time.Minute)
	require.Len(t, f.owner.creates, 1)
	require.Equal(t, staffcontract.StaffIdentityCreateInput{ActorSubject: "user-manager", Email: inviteEmail, GivenName: "Synthetic", FamilyName: "Invitee", Reason: "Invited to sign in from Workforce (invitation " + id + ")"}, f.owner.creates[0])
	require.Len(t, f.owner.deliveries, 1)
	held := f.record(id)
	require.Equal(t, held.DeliveryID, f.owner.deliveries[0])
	require.Equal(t, []string{"staff_login_invitation_requested", "staff_login_invitation_account_created", "staff_login_invitation_sent"}, f.audits(id))

	// An exact retry answers the same without another owner mutation.
	again := f.invite(id, "manager", 202)
	require.Equal(t, view.ID, again.ID)
	require.Equal(t, "sent", again.State)
	require.Len(t, f.owner.creates, 1)
	require.Len(t, f.owner.deliveries, 1)
	// The same ID with changed input, and a second invitation, are refused.
	f.call("PUT", f.path+"/"+id, "manager", inviteBody("changed@example.invalid", 1), 409)
	f.call("PUT", f.path+"/"+uuid.Must(uuid.NewV7()).String(), "manager", inviteBody("second@example.invalid", 1), 409)
	require.Len(t, f.owner.creates, 1)

	var page struct {
		Data []platform.StaffLoginInvitation
	}
	require.NoError(t, json.Unmarshal(f.call("GET", f.path, "manager", "", 200).Body.Bytes(), &page))
	require.Len(t, page.Data, 1)
	require.Equal(t, "sent", page.Data[0].State)

	// Acceptance admits a role-free member, attributed to the inviter.
	subject := held.AccountSubject
	outcome, err := f.svc.Admit(t.Context(), subject, "helivanta-"+staffMFATenantA)
	require.NoError(t, err)
	require.Contains(t, []platform.StaffInvitationAdmission{platform.StaffInvitationAdmitted, platform.StaffInvitationUnsettled}, outcome, "admitted; the FGA projection may not be applied in this harness")
	require.Equal(t, "joined", f.record(id).State)
	require.Equal(t, int64(1), f.members(subject))
	// A second completion, or the reconciler racing it, adds no second epoch.
	_, err = f.svc.Admit(t.Context(), subject, "helivanta-"+staffMFATenantA)
	require.NoError(t, err)
	require.NoError(t, f.svc.Reconcile(t.Context()))
	require.Equal(t, int64(1), f.members(subject))
	var enrollment struct{ ActorSubject, Subject string }
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT actor_subject,subject FROM iam_membership_enrollments WHERE id=?`, id).Scan(&enrollment).Error
	}))
	require.Equal(t, "user-manager", enrollment.ActorSubject, "the enrollment is keyed on the invitation and attributed to the inviter")
	require.Equal(t, subject, enrollment.Subject)
	require.Contains(t, f.audits(id), "staff_login_invitation_admitted")

	// The email is protected: no audit row, history row or outbox payload carries it.
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		for _, query := range []string{`SELECT count(*) FROM audit_events WHERE row_to_json(audit_events)::text ILIKE ?`, `SELECT count(*) FROM iam_staff_login_invitation_history WHERE row_to_json(iam_staff_login_invitation_history)::text ILIKE ?`, `SELECT count(*) FROM outbox_events WHERE payload::text ILIKE ?`} {
			var leaks int64
			require.NoError(t, tx.Raw(query, "%"+inviteEmail+"%").Scan(&leaks).Error)
			require.Zero(t, leaks, query)
		}
		var granted int64
		require.NoError(t, tx.Raw(`SELECT count(*) FROM outbox_events WHERE subject=? AND payload::text LIKE ?`, "helivanta.in.iam.member_granted.v1", "%"+subject+"%").Scan(&granted).Error)
		require.Equal(t, int64(1), granted, "admission publishes MemberGranted once")
		var states []string
		require.NoError(t, tx.Raw(`SELECT state FROM iam_staff_login_invitation_history WHERE invitation_id=? ORDER BY version`, id).Scan(&states).Error)
		require.Equal(t, []string{"sending", "account_created", "sent", "joined"}, states)
		return nil
	}))
	// History is append-only, the ledger is never deleted, and tenants are isolated.
	require.Error(t, f.exec(`UPDATE iam_staff_login_invitation_history SET state='sent' WHERE invitation_id=?`, id))
	require.Error(t, f.exec(`DELETE FROM iam_staff_login_invitation_history WHERE invitation_id=?`, id))
	require.Error(t, f.exec(`DELETE FROM iam_staff_login_invitations WHERE id=?`, id))
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantB, func(tx *gorm.DB) error {
		var count int64
		require.NoError(t, tx.Table("iam_staff_login_invitations").Where("id=?", id).Count(&count).Error)
		require.Zero(t, count)
		return nil
	}))
	f.call("GET", strings.Replace(f.path, f.staff, uuid.NewString(), 1), "manager", "", 404)
}

func TestStaffLoginInvitationRefusesBeforeAnyOwnerCall(t *testing.T) {
	f := newInviteFixture(t)
	other := uuid.NewString()
	f.call("PUT", f.base+"/staff/"+other, "manager", `{"employee_code":"INV-02","display_name":"Synthetic Former","job_category":"nurse","employment_status":"inactive"}`, 200)
	for _, tc := range []struct {
		name, actor, path, body string
		status                  int
	}{
		{"not_tenant_admin", "candidate", f.path, inviteBody(inviteEmail, 1), 403},
		{"foreign_staff", "manager", strings.Replace(f.path, f.staff, uuid.NewString(), 1), inviteBody(inviteEmail, 1), 404},
		{"wrong_employer_kind", "manager", strings.Replace(f.path, "/hospitals/", "/pharmacies/", 1), inviteBody(inviteEmail, 1), 404},
		{"inactive_staff", "manager", f.base + "/staff/" + other + "/login-invitations", inviteBody(inviteEmail, 1), 404},
		{"stale_staff_version", "manager", f.path, inviteBody(inviteEmail, 2), 409},
		{"unknown_field", "manager", f.path, `{"email":"a@example.invalid","given_name":"A","family_name":"B","expected_staff_version":1,"reason":"x"}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.call("PUT", tc.path+"/"+uuid.Must(uuid.NewV7()).String(), tc.actor, tc.body, tc.status)
		})
	}
	// An existing account link also refuses.
	link := uuid.Must(uuid.NewV7()).String()
	f.call("PUT", f.base+"/staff/"+f.staff+"/login-links/"+link, "manager", `{"subject":"user-candidate","reason":"Verified synthetic target"}`, 200)
	f.call("PUT", f.path+"/"+uuid.Must(uuid.NewV7()).String(), "manager", inviteBody(inviteEmail, 1), 409)
	require.Empty(t, f.owner.creates)
	require.Empty(t, f.owner.deliveries)
}

func TestStaffLoginInvitationContactInUseFreesTheStaffRecord(t *testing.T) {
	f := newInviteFixture(t)
	f.owner.createStatus = 409
	id := uuid.Must(uuid.NewV7()).String()
	response := f.call("PUT", f.path+"/"+id, "manager", inviteBody(inviteEmail, 1), 409)
	require.Contains(t, response.Body.String(), `"contact_in_use"`)
	require.Equal(t, "rejected", f.record(id).State)
	require.Empty(t, f.owner.deliveries)
	f.owner.createStatus = 0
	require.Equal(t, "sent", f.invite(uuid.Must(uuid.NewV7()).String(), "manager", 202).State)
}

func TestStaffLoginInvitationLostCreateIsSettledWithoutASecondCreate(t *testing.T) {
	f := newInviteFixture(t)
	f.owner.createStatus = 503
	id := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, "unresolved", f.invite(id, "manager", 202).State)
	require.Len(t, f.owner.creates, 1)
	f.past(id, "2 minutes")
	f.due()
	require.NoError(t, f.svc.Reconcile(t.Context()))
	held := f.record(id)
	require.Equal(t, "account_created", held.State, "the reconciler records the owner's receipt")
	require.Len(t, f.owner.creates, 1, "the reconciler only reads the owner's receipt")
	require.Equal(t, 1, f.owner.gets)
	require.Empty(t, f.owner.deliveries, "only the administrator's own request sends the email (#1948 D2)")
	// The list read settles read-only as well.
	f.call("GET", f.path, "manager", "", 200)
	require.Empty(t, f.owner.deliveries)
	// The inviter's own retry of the same invitation sends it.
	require.Equal(t, "sent", f.invite(id, "manager", 202).State)
	require.Equal(t, []string{f.record(id).DeliveryID}, f.owner.deliveries)
	require.Len(t, f.owner.creates, 1)
}

// A lost delivery answer is never replayed by the reconciler; the inviter's
// own retry replays the same delivery ID, never a new one.
func TestStaffLoginInvitationLostDeliveryReplaysTheSameDelivery(t *testing.T) {
	f := newInviteFixture(t)
	f.owner.deliverStatus = 503
	id := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, "unresolved", f.invite(id, "manager", 202).State)
	f.owner.deliverStatus = 0
	f.past(id, "2 minutes")
	f.due()
	require.NoError(t, f.svc.Reconcile(t.Context()))
	require.Equal(t, "unresolved", f.record(id).State)
	require.Len(t, f.owner.deliveries, 1, "the reconciler sends no delivery")
	f.call("GET", f.path, "manager", "", 200)
	require.Len(t, f.owner.deliveries, 1, "the list read sends no delivery")
	require.Equal(t, "sent", f.invite(id, "manager", 202).State)
	held := f.record(id)
	require.Equal(t, []string{held.DeliveryID, held.DeliveryID}, f.owner.deliveries)
	require.Len(t, f.owner.creates, 1)
}

// H1: the email never went out (mail failed), and by the inviter's retry the
// owner's link has expired. That is not a sent invitation.
func TestStaffLoginInvitationMailFailedThenTheOwnerLinkExpired(t *testing.T) {
	for _, state := range []string{"expired", "superseded", "consumed"} {
		t.Run(state, func(t *testing.T) {
			f := newInviteFixture(t)
			f.owner.deliverStatus = 503
			id := uuid.Must(uuid.NewV7()).String()
			require.Equal(t, "unresolved", f.invite(id, "manager", 202).State)
			f.owner.deliverStatus, f.owner.deliverState = 0, state
			view := f.invite(id, "manager", 202)
			require.Equal(t, "unconfirmed", view.State)
			held := f.record(id)
			require.Equal(t, "unconfirmed", held.State)
			require.Nil(t, held.ValidUntil, "no validity without a sent email")
			require.NotContains(t, f.audits(id), "staff_login_invitation_sent")
		})
	}
	t.Run("proof_unresolved", func(t *testing.T) {
		f := newInviteFixture(t)
		f.owner.deliverState = "proof_unresolved"
		id := uuid.Must(uuid.NewV7()).String()
		require.Equal(t, "unresolved", f.invite(id, "manager", 202).State)
		require.Nil(t, f.record(id).ValidUntil)
	})
}

// M1: an expired invitation no longer blocks the Staff record.
func TestStaffLoginInvitationExpiredDoesNotBlockANewInvitation(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject','user-manager',true)`).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE iam_staff_login_invitations SET state='expired',valid_until=clock_timestamp()-interval '1 second' WHERE id=?`, id).Error
	}))
	response := f.call("PUT", f.path+"/"+uuid.Must(uuid.NewV7()).String(), "manager", inviteBody("corrected@example.invalid", 1), 202)
	require.Contains(t, response.Body.String(), `"state":"sent"`)
}

// M2 and L3: a resend the owner refuses or limits keeps the invitation as it
// was, including its delivery, so a retry of that delivery is never "sent".
func TestStaffLoginInvitationRefusedResendKeepsTheSentInvitation(t *testing.T) {
	for _, status := range []int{404, 409, 429} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			f := newInviteFixture(t)
			id := uuid.Must(uuid.NewV7()).String()
			f.invite(id, "manager", 202)
			before := f.record(id)
			f.owner.deliverStatus = status
			delivery := uuid.Must(uuid.NewV7()).String()
			f.call("PUT", f.path+"/"+id+"/deliveries/"+delivery, "manager", fmt.Sprintf(`{"expected_version":%d}`, before.Version), status)
			after := f.record(id)
			require.Equal(t, "sent", after.State, "a refused resend is not final")
			require.Equal(t, before.DeliveryID, after.DeliveryID, "the unsent delivery is not retained")
			require.Equal(t, before.ValidUntil.UTC(), after.ValidUntil.UTC())
			f.owner.deliverStatus = 0
			retry := mfaRequest(t, f.r, "PUT", f.path+"/"+id+"/deliveries/"+delivery, "manager", json.RawMessage(fmt.Sprintf(`{"expected_version":%d}`, before.Version)))
			require.NotEqual(t, 200, retry.Code, "a retry of the unsent delivery must not answer sent: %s", retry.Body.String())
		})
	}
}

// L4: settling never treats a create still in flight as abandoned.
func TestStaffLoginInvitationSettleWaitsForAnInFlightCreate(t *testing.T) {
	f := newInviteFixture(t)
	f.owner.createStatus = createLostUnclaimed
	id := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, "unresolved", f.invite(id, "manager", 202).State)
	f.due()
	require.NoError(t, f.svc.Reconcile(t.Context()))
	f.call("GET", f.path, "manager", "", 200)
	require.Equal(t, "unresolved", f.record(id).State)
	require.Zero(t, f.owner.gets, "a recent invitation is left to its own request")
}

// M3: turning the release flag off stops automatic membership.
func TestStaffLoginInvitationAdmissionNeedsTheReleaseCapability(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	subject := f.record(id).AccountSubject
	off := f.service("team_accounts", "staff_core")
	outcome, err := off.Admit(t.Context(), subject, "helivanta-"+staffMFATenantA)
	require.NoError(t, err)
	require.Equal(t, platform.StaffInvitationPending, outcome)
	f.due()
	require.NoError(t, off.Reconcile(t.Context()))
	require.Zero(t, f.members(subject))
	require.Equal(t, "sent", f.record(id).State)
}

// L5: an admission that can never succeed settles instead of retrying.
func TestStaffLoginInvitationAdmissionSettlesWhenEnrollmentCannotApply(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		prepare     func(f *inviteFixture, subject string)
		members     int64
	}{
		{"already a member", "joined", func(f *inviteFixture, subject string) {
			require.NoError(f.t, f.exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,?,'staff_member')`, staffMFATenantA, subject))
		}, 1},
		{"earlier membership removed", "needs_admin", func(f *inviteFixture, subject string) {
			require.NoError(f.t, f.exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,?,'staff_member')`, staffMFATenantA, subject))
			var membership string
			require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
				return tx.Raw(`SELECT id::text FROM iam_members WHERE subject=?`, subject).Scan(&membership).Error
			}))
			f.call("PUT", "/v1/iam/membership-commands/"+uuid.Must(uuid.NewV7()).String(), "manager", fmt.Sprintf(`{"operation":"remove","basis_id":%q,"subject":%q,"role_key":"staff_member","expected_membership_epoch":1,"reason":"Synthetic earlier membership ended"}`, membership, subject), 202)
		}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newInviteFixture(t)
			id := uuid.Must(uuid.NewV7()).String()
			f.invite(id, "manager", 202)
			subject := f.record(id).AccountSubject
			tc.prepare(f, subject)
			_, err := f.svc.Admit(t.Context(), subject, "helivanta-"+staffMFATenantA)
			require.NoError(t, err)
			require.Equal(t, tc.state, f.record(id).State)
			require.Equal(t, tc.members, f.members(subject))
		})
	}
}

func TestStaffLoginInvitationAdmissionChecksCurrentAuthorityAndValidity(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(f *inviteFixture, id string)
		state   string
		outcome platform.StaffInvitationAdmission
	}{
		{"ineligible account stays sent", func(f *inviteFixture, _ string) { f.native.ineligible.Store(true) }, "sent", platform.StaffInvitationUnsettled},
		{"expired invitation never admits", func(f *inviteFixture, id string) {
			require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
				if err := tx.Exec(`SELECT set_config('app.actor_subject','user-manager',true)`).Error; err != nil {
					return err
				}
				return tx.Exec(`UPDATE iam_staff_login_invitations SET valid_until=clock_timestamp()-interval '1 second' WHERE id=?`, id).Error
			}))
		}, "sent", platform.StaffInvitationPending},
		{"inviter lost the Staff record", func(f *inviteFixture, _ string) {
			f.call("PUT", f.base+"/access/user-manager", "other", `{"level":"reader"}`, 200)
		}, "needs_admin", platform.StaffInvitationPending},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newInviteFixture(t)
			id := uuid.Must(uuid.NewV7()).String()
			f.invite(id, "manager", 202)
			tc.prepare(f, id)
			subject := f.record(id).AccountSubject
			outcome, err := f.svc.Admit(t.Context(), subject, "helivanta-"+staffMFATenantA)
			require.NoError(t, err)
			require.Equal(t, tc.outcome, outcome)
			require.Equal(t, tc.state, f.record(id).State)
			require.Zero(t, f.members(subject), "no membership without a current, valid, eligible invitation")
		})
	}
}

// O2: any current authorised administrator may resend, not only the inviter.
func TestStaffLoginInvitationResendByAnyCurrentAdministrator(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	before := f.record(id)
	f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "manager", `{"expected_version":99}`, 409)
	f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "candidate", fmt.Sprintf(`{"expected_version":%d}`, before.Version), 403)
	f.owner.deliverStatus = 429
	limited := f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "manager", fmt.Sprintf(`{"expected_version":%d}`, before.Version), 429)
	require.Contains(t, limited.Body.String(), `"resend_limited"`)
	require.Equal(t, "60", limited.Header().Get("Retry-After"))
	require.Equal(t, "sent", f.record(id).State)
	f.owner.deliverStatus = 0
	current := f.record(id)
	delivery := uuid.Must(uuid.NewV7()).String()
	f.call("PUT", f.path+"/"+id+"/deliveries/"+delivery, "manager", fmt.Sprintf(`{"expected_version":%d}`, current.Version), 200)
	after := f.record(id)
	require.Equal(t, "sent", after.State)
	require.Equal(t, delivery, after.DeliveryID)
	require.Equal(t, delivery, f.owner.deliveries[len(f.owner.deliveries)-1])
	require.True(t, after.ValidUntil.After(*before.ValidUntil), "a resend extends validity")
	require.Contains(t, f.audits(id), "staff_login_invitation_resent")
	require.Len(t, f.owner.creates, 1)
	require.Equal(t, "", f.owner.deliverers[len(f.owner.deliverers)-1], "the inviter's own resend names no other requester")

	// Another administrator resends: the owner scope keeps the original
	// inviter and records the requester.
	other := uuid.Must(uuid.NewV7()).String()
	f.call("PUT", f.path+"/"+id+"/deliveries/"+other, "other", fmt.Sprintf(`{"expected_version":%d}`, after.Version), 200)
	byOther := f.record(id)
	require.Equal(t, "sent", byOther.State)
	require.Equal(t, other, byOther.DeliveryID)
	require.Equal(t, "user-manager", byOther.InviterSubject, "the inviter stays the scope key")
	require.Equal(t, "user-other", f.owner.deliverers[len(f.owner.deliverers)-1])
	require.Equal(t, other, f.owner.deliveries[len(f.owner.deliveries)-1])
	var actor string
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT actor_subject FROM iam_staff_login_invitation_history WHERE invitation_id=? AND version=?`, id, byOther.Version).Scan(&actor).Error
	}))
	require.Equal(t, "user-other", actor, "the history attributes the move to the requesting administrator")
	require.Len(t, f.owner.creates, 1)
}

// O2 and H2: another administrator's Check again retries only the delivery,
// as the requester; it never sends a create, which names no requester.
func TestStaffLoginInvitationCheckAgainByAnotherAdministrator(t *testing.T) {
	f := newInviteFixture(t)
	f.owner.createStatus = 503
	id := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, "unresolved", f.invite(id, "manager", 202).State)
	require.Len(t, f.owner.creates, 1)
	require.Equal(t, "unresolved", f.invite(id, "other", 202).State)
	require.Len(t, f.owner.creates, 1, "only the inviter's own request may retry a create")
	require.Empty(t, f.owner.deliveries)
	f.past(id, "2 minutes")
	f.due()
	require.NoError(t, f.svc.Reconcile(t.Context()))
	require.Equal(t, "account_created", f.record(id).State)
	require.Equal(t, []string{""}, f.owner.getters, "the reconciler reads as the inviter")
	require.Equal(t, "sent", f.invite(id, "other", 202).State)
	require.Equal(t, []string{f.record(id).DeliveryID}, f.owner.deliveries)
	require.Equal(t, []string{"user-other"}, f.owner.deliverers)
	require.Len(t, f.owner.creates, 1)
}

func (f *inviteFixture) hospital() uuid.UUID {
	return uuid.MustParse(strings.TrimPrefix(f.base, "/v1/workforce/hospitals/"))
}

func (f *inviteFixture) scope() platform.StaffMFARecoveryScope {
	return platform.StaffMFARecoveryScope{EmployerKind: "hospital", EmployerID: f.hospital(), StaffID: uuid.MustParse(f.staff)}
}

func (f *inviteFixture) principal(actor string) authn.Principal {
	now := time.Now()
	return authn.Principal{TenantID: staffMFATenantA, Subject: "user-" + actor, AuthTime: now.Add(-time.Minute), IdleDeadline: now.Add(time.Hour)}
}

func (f *inviteFixture) command(action, id, actor string, version int64, status int) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.call("POST", f.path+"/"+id+"/"+action, actor, fmt.Sprintf(`{"expected_version":%d}`, version), status)
}

// foreign sends one request as a administrator of another tenant.
func (f *inviteFixture) foreign(method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantB, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'user-foreign','tenant_admin') ON CONFLICT DO NOTHING`, staffMFATenantB).Error
	}))
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer foreign")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Helivanta-Expected-Tenant", staffMFATenantB)
	request.Header.Set("X-Helivanta-Expected-Subject", "user-foreign")
	response := httptest.NewRecorder()
	f.r.ServeHTTP(response, request)
	return response
}

// needsAdmin leaves the invitation waiting for an administrator: the inviter
// loses the Staff record, then the recipient completes setup.
func (f *inviteFixture) needsAdmin(id string) string {
	f.t.Helper()
	subject := f.record(id).AccountSubject
	f.call("PUT", f.base+"/access/user-manager", "other", `{"level":"reader"}`, 200)
	outcome, err := f.svc.Admit(f.t.Context(), subject, "helivanta-"+staffMFATenantA)
	require.NoError(f.t, err)
	require.Equal(f.t, platform.StaffInvitationPending, outcome)
	require.Equal(f.t, "needs_admin", f.record(id).State)
	return subject
}

func TestStaffLoginInvitationCancelBlocksAdmissionAndRevokesOnce(t *testing.T) {
	for _, state := range []string{"sent", "expired", "needs_admin"} {
		t.Run(state, func(t *testing.T) {
			f := newInviteFixture(t)
			id := uuid.Must(uuid.NewV7()).String()
			f.invite(id, "manager", 202)
			subject := f.record(id).AccountSubject
			switch state {
			case "expired":
				require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
					if err := tx.Exec(`SELECT set_config('app.actor_subject','user-manager',true)`).Error; err != nil {
						return err
					}
					return tx.Exec(`UPDATE iam_staff_login_invitations SET valid_until=clock_timestamp()-interval '1 second' WHERE id=?`, id).Error
				}))
			case "needs_admin":
				f.needsAdmin(id)
			}
			held := f.record(id)
			// Another administrator cancels, as the requester.
			response := f.command("cancellation", id, "other", held.Version, 200)
			var view platform.StaffLoginInvitation
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &view))
			require.Equal(t, "cancelled", view.State)
			after := f.record(id)
			require.Equal(t, "cancelled", after.State)
			require.NotEmpty(t, after.RevocationID)
			require.NotNil(t, after.RevokedAt, "the owner confirmed the revoke")
			require.Len(t, f.owner.revocations, 1)
			require.Equal(t, inviteRevocation{ID: after.RevocationID, Actor: "user-manager", RequestedBy: "user-other", Delivery: after.DeliveryID}, f.owner.revocations[0])
			require.Contains(t, f.audits(id), "staff_login_invitation_cancelled")
			require.Contains(t, f.audits(id), "staff_login_invitation_revoked")
			// Admission is blocked at once, for the recipient and the reconciler.
			outcome, err := f.svc.Admit(t.Context(), subject, "helivanta-"+staffMFATenantA)
			require.NoError(t, err)
			require.Equal(t, platform.StaffInvitationPending, outcome)
			f.due()
			require.NoError(t, f.svc.Reconcile(t.Context()))
			require.Zero(t, f.members(subject))
			require.Equal(t, "cancelled", f.record(id).State)
			// A stale cancel conflicts; a repeat at the current version revokes nothing twice.
			f.command("cancellation", id, "other", held.Version, 409)
			f.command("cancellation", id, "other", after.Version, 200)
			require.Len(t, f.owner.revocations, 1)
			require.Len(t, f.owner.creates, 1)
		})
	}
}

func TestStaffLoginInvitationCancelRefusals(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	held := f.record(id)
	path := f.path + "/" + id + "/cancellation"
	body := fmt.Sprintf(`{"expected_version":%d}`, held.Version)
	f.call("POST", path, "candidate", body, 403)
	f.call("POST", strings.Replace(path, f.staff, uuid.NewString(), 1), "manager", body, 404)
	f.call("POST", f.path+"/"+uuid.Must(uuid.NewV7()).String()+"/cancellation", "manager", body, 404)
	f.call("POST", path, "manager", `{"expected_version":0}`, 400)
	f.call("POST", path, "manager", `{"expected_version":1,"reason":"x"}`, 400)
	require.Equal(t, http.StatusNotFound, f.foreign("POST", path, body).Code, "another tenant never sees the invitation")
	f.native.ineligible.Store(true)
	stale := f.call("POST", path, "manager", body, 401)
	require.Contains(t, stale.Body.String(), "fresh_auth_required")
	f.native.ineligible.Store(false)
	require.Equal(t, "sent", f.record(id).State)
	require.Empty(t, f.owner.revocations)
	// An invitation still being sent is not cancelled here.
	f.command("cancellation", id, "manager", held.Version, 200)
	f.owner.createStatus = 503
	pending := uuid.Must(uuid.NewV7()).String()
	require.Equal(t, "unresolved", f.invite(pending, "manager", 202).State)
	f.command("cancellation", pending, "manager", f.record(pending).Version, 409)
}

// A lost revoke answer is retried with the same revocation ID by an
// administrator's own later cancel, never by the reconciler or a read.
func TestStaffLoginInvitationLostRevokeIsRetriedOnlyByAnAdministrator(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	f.owner.revokeStatus = 503
	f.command("cancellation", id, "manager", f.record(id).Version, 200)
	held := f.record(id)
	require.Equal(t, "cancelled", held.State, "the row shows cancelled either way")
	require.Nil(t, held.RevokedAt)
	require.Len(t, f.owner.revocations, 1)
	// Reads and the reconciler never revoke.
	f.owner.revokeStatus = 0
	f.due()
	require.NoError(t, f.svc.Reconcile(t.Context()))
	f.call("GET", f.path, "manager", "", 200)
	_, err := f.svc.Admit(t.Context(), held.AccountSubject, "helivanta-"+staffMFATenantA)
	require.NoError(t, err)
	require.Len(t, f.owner.revocations, 1)
	// The administrator's own request retries it with the same ID.
	f.command("cancellation", id, "other", held.Version, 200)
	require.Len(t, f.owner.revocations, 2)
	require.Equal(t, f.owner.revocations[0].ID, f.owner.revocations[1].ID)
	require.Equal(t, "user-other", f.owner.revocations[1].RequestedBy)
	require.NotNil(t, f.record(id).RevokedAt)
	f.command("cancellation", id, "other", held.Version, 200)
	require.Len(t, f.owner.revocations, 2, "a confirmed revoke is not sent again")
}

func TestStaffLoginInvitationInviteAgainReusesTheOwnerCommand(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	first := f.record(id)
	f.command("cancellation", id, "manager", first.Version, 200)
	cancelled := f.record(id)
	delivery := uuid.Must(uuid.NewV7()).String()
	// Another administrator invites again.
	response := f.call("PUT", f.path+"/"+id+"/deliveries/"+delivery, "other", fmt.Sprintf(`{"expected_version":%d}`, cancelled.Version), 200)
	require.Contains(t, response.Body.String(), `"state":"sent"`)
	require.Contains(t, response.Body.String(), `"revoked":false`, "a sent invitation is not shown revoked")
	again := f.record(id)
	require.Equal(t, "sent", again.State)
	require.Equal(t, delivery, again.DeliveryID)
	require.Equal(t, first.AccountSubject, again.AccountSubject, "the same owner account")
	require.Len(t, f.owner.creates, 1, "one command per email per workspace")
	require.Equal(t, "user-other", f.owner.deliverers[len(f.owner.deliverers)-1])
	require.True(t, again.ValidUntil.After(*first.ValidUntil), "a new validity")
	// A retry of the same delivery answers the same, without another email.
	f.call("PUT", f.path+"/"+id+"/deliveries/"+delivery, "other", fmt.Sprintf(`{"expected_version":%d}`, cancelled.Version), 200)
	// The recipient who then completes setup is admitted.
	outcome, err := f.svc.Admit(t.Context(), again.AccountSubject, "helivanta-"+staffMFATenantA)
	require.NoError(t, err)
	require.Contains(t, []platform.StaffInvitationAdmission{platform.StaffInvitationAdmitted, platform.StaffInvitationUnsettled}, outcome)
	require.Equal(t, "joined", f.record(id).State)
	require.Equal(t, int64(1), f.members(again.AccountSubject))
}

func TestStaffLoginInvitationInviteAgainRefusals(t *testing.T) {
	t.Run("the owner refuses the new delivery", func(t *testing.T) {
		f := newInviteFixture(t)
		id := uuid.Must(uuid.NewV7()).String()
		f.invite(id, "manager", 202)
		f.command("cancellation", id, "manager", f.record(id).Version, 200)
		cancelled := f.record(id)
		f.owner.deliverStatus = 409
		f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", fmt.Sprintf(`{"expected_version":%d}`, cancelled.Version), 409)
		after := f.record(id)
		require.Equal(t, "cancelled", after.State, "a refused invite again leaves the invitation cancelled")
		require.Equal(t, cancelled.DeliveryID, after.DeliveryID)
		outcome, err := f.svc.Admit(t.Context(), after.AccountSubject, "helivanta-"+staffMFATenantA)
		require.NoError(t, err)
		require.Equal(t, platform.StaffInvitationPending, outcome)
	})
	t.Run("another live invitation or an account link holds the record", func(t *testing.T) {
		f := newInviteFixture(t)
		id := uuid.Must(uuid.NewV7()).String()
		f.invite(id, "manager", 202)
		f.command("cancellation", id, "manager", f.record(id).Version, 200)
		cancelled := f.record(id)
		body := fmt.Sprintf(`{"expected_version":%d}`, cancelled.Version)
		replacement := uuid.Must(uuid.NewV7()).String()
		require.Equal(t, "sent", f.invite(replacement, "manager", 202).State)
		f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", body, 409)
		require.Equal(t, "cancelled", f.record(id).State)
		f.command("cancellation", replacement, "manager", f.record(replacement).Version, 200)
		link := uuid.Must(uuid.NewV7()).String()
		f.call("PUT", f.base+"/staff/"+f.staff+"/login-links/"+link, "manager", `{"subject":"user-candidate","reason":"Verified synthetic target"}`, 200)
		f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", body, 409)
		require.Equal(t, "cancelled", f.record(id).State)
	})
	t.Run("the delivery the owner revoked is never reused", func(t *testing.T) {
		f := newInviteFixture(t)
		id := uuid.Must(uuid.NewV7()).String()
		f.invite(id, "manager", 202)
		f.command("cancellation", id, "manager", f.record(id).Version, 200)
		cancelled := f.record(id)
		f.call("PUT", f.path+"/"+id+"/deliveries/"+cancelled.DeliveryID, "other", fmt.Sprintf(`{"expected_version":%d}`, cancelled.Version), 409)
		require.Equal(t, "cancelled", f.record(id).State)
	})
}

func TestStaffLoginInvitationGiveAccessUnderTheCurrentAdministrator(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	sent := f.record(id)
	// A sent invitation is not waiting for an administrator.
	f.command("admission", id, "other", sent.Version, 409)
	subject := f.needsAdmin(id)
	waiting := f.record(id)
	body := fmt.Sprintf(`{"expected_version":%d}`, waiting.Version)
	path := f.path + "/" + id + "/admission"
	f.call("POST", path, "candidate", body, 403)
	require.Equal(t, http.StatusNotFound, f.foreign("POST", path, body).Code)
	f.call("POST", path, "other", fmt.Sprintf(`{"expected_version":%d}`, waiting.Version+1), 409)
	for _, tc := range []struct {
		name    string
		prepare func() func()
		status  int
	}{
		{"stale sign-in", func() func() { f.native.ineligible.Store(true); return func() { f.native.ineligible.Store(false) } }, 401},
		{"the account is not eligible", func() func() { f.native.blocked.Store(&subject); return func() { f.native.blocked.Store(nil) } }, 403},
		{"the capability is off", nil, 403},
		{"the Staff record is inactive", func() func() {
			f.call("PUT", f.base+"/staff/"+f.staff, "other", `{"employee_code":"INV-01","display_name":"Synthetic Invitee","job_category":"nurse","employment_status":"inactive"}`, 200)
			return func() {
				f.call("PUT", f.base+"/staff/"+f.staff, "other", `{"employee_code":"INV-01","display_name":"Synthetic Invitee","job_category":"nurse","employment_status":"active"}`, 200)
			}
		}, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.prepare == nil {
				_, err := f.service("team_accounts", "staff_core").GiveAccess(t.Context(), f.principal("other"), f.scope(), uuid.MustParse(id), waiting.Version)
				require.ErrorIs(t, err, authz.ErrScopedCommandDenied)
			} else {
				restore := tc.prepare()
				defer restore()
				f.call("POST", path, "other", body, tc.status)
			}
			require.Equal(t, "needs_admin", f.record(id).State)
			require.Zero(t, f.members(subject), "no membership when any condition fails")
		})
	}
	// The current administrator gives access under their own authority.
	response := f.call("POST", path, "other", body, 200)
	require.Contains(t, response.Body.String(), `"state":"joined"`)
	require.Equal(t, "joined", f.record(id).State)
	require.Equal(t, int64(1), f.members(subject))
	var enrollment struct{ ActorSubject, Subject string }
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT actor_subject,subject FROM iam_membership_enrollments WHERE id=?`, id).Scan(&enrollment).Error
	}))
	require.Equal(t, "user-other", enrollment.ActorSubject, "attributed to the administrator who gave access, not the inviter")
	require.Equal(t, subject, enrollment.Subject)
	var granted int64
	var actor string
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		if err := tx.Raw(`SELECT count(*) FROM outbox_events WHERE subject=? AND payload::text LIKE ?`, "helivanta.in.iam.member_granted.v1", "%"+subject+"%").Scan(&granted).Error; err != nil {
			return err
		}
		return tx.Raw(`SELECT actor_subject FROM audit_events WHERE resource_id=? AND action='staff_login_invitation_admitted'`, id).Scan(&actor).Error
	}))
	require.Equal(t, int64(1), granted)
	require.Equal(t, "user-other", actor)
	// A second request is a stale one; nothing is granted twice.
	f.call("POST", path, "other", fmt.Sprintf(`{"expected_version":%d}`, f.record(id).Version), 409)
	require.Equal(t, int64(1), f.members(subject))
	require.Empty(t, f.owner.revocations)
}

// An invitation that waits for an administrator can be cancelled, and the
// administrator who gives access cannot be the recipient.
func TestStaffLoginInvitationGiveAccessRefusesTheRecipientThemself(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	subject := f.needsAdmin(id)
	require.NoError(t, f.exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,?,'tenant_admin')`, staffMFATenantA, subject))
	f.call("PUT", f.base+"/access/"+subject, "other", `{"level":"manager"}`, 200)
	p := f.principal("other")
	p.Subject = subject
	_, err := f.svc.GiveAccess(t.Context(), p, f.scope(), uuid.MustParse(id), f.record(id).Version)
	require.ErrorIs(t, err, authz.ErrScopedCommandDenied)
	require.Equal(t, "needs_admin", f.record(id).State)
	require.Zero(t, f.members(subject))
}

func TestStaffLoginInvitationBudgetIsCountedBeforeTheOwner(t *testing.T) {
	f := newInviteFixture(t)
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject','user-manager',true)`).Error; err != nil {
			return err
		}
		for range 20 {
			if err := tx.Exec(`INSERT INTO iam_staff_login_invitations(tenant_id,id,employer_kind,employer_id,staff_id,staff_version,owner_command_id,email,given_name,family_name,inviter_subject,state,version,delivery_id,next_attempt_at,settle_by)
VALUES(?,?,'hospital',?,?,1,?,'seeded@example.invalid','Seeded','Row','user-manager','sending',1,?,clock_timestamp()+interval '1 day',clock_timestamp()+interval '7 days')`, staffMFATenantA, uuid.Must(uuid.NewV7()), uuid.New(), uuid.New(), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())).Error; err != nil {
				return err
			}
		}
		return nil
	}))
	response := f.call("PUT", f.path+"/"+uuid.Must(uuid.NewV7()).String(), "manager", inviteBody(inviteEmail, 1), 429)
	require.Contains(t, response.Body.String(), `"rate_limited"`)
	require.NotEmpty(t, response.Header().Get("Retry-After"))
	require.Empty(t, f.owner.creates)
	// The budget is per administrator: another administrator may still invite.
	require.Equal(t, "sent", f.invite(uuid.Must(uuid.NewV7()).String(), "other", 202).State)
}

// The ledger refuses an unattributed write and an illegal transition at the database.
func TestStaffLoginInvitationLedgerEnforcesItsStateMachine(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	require.Error(t, f.exec(`UPDATE iam_staff_login_invitations SET state='expired' WHERE id=?`, id), "unattributed")
	for _, statement := range []string{
		`UPDATE iam_staff_login_invitations SET state='sending',account_subject=NULL WHERE id=?`,
		`UPDATE iam_staff_login_invitations SET email='rewritten@example.invalid' WHERE id=?`,
		`UPDATE iam_staff_login_invitations SET state='abandoned' WHERE id=?`,
	} {
		err := f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT set_config('app.actor_subject','user-manager',true)`).Error; err != nil {
				return err
			}
			result := tx.Exec(statement, id)
			if result.Error == nil {
				return errLedgerAccepted
			}
			return result.Error
		})
		require.Error(t, err, statement)
		require.NotErrorIs(t, err, errLedgerAccepted, "the database accepted: "+statement)
	}
	// The legal move the guard allows, so the refusals above are the guard's.
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject','user-manager',true)`).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE iam_staff_login_invitations SET state='expired' WHERE id=?`, id).Error
	}))
	require.Equal(t, "expired", f.record(id).State)
}

// M1: the view says whether the owner confirmed the revoke, so the panel can
// offer to retry it.
func TestStaffLoginInvitationViewSaysWhetherTheRevokeWasConfirmed(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	f.owner.revokeStatus = 503
	lost := f.command("cancellation", id, "manager", f.record(id).Version, 200)
	require.Contains(t, lost.Body.String(), `"state":"cancelled"`)
	require.Contains(t, lost.Body.String(), `"revoked":false`)
	f.owner.revokeStatus = 0
	retried := f.command("cancellation", id, "other", f.record(id).Version, 200)
	require.Contains(t, retried.Body.String(), `"revoked":true`)
	var page struct{ Data []map[string]any }
	require.NoError(t, json.Unmarshal(f.call("GET", f.path, "manager", "", 200).Body.Bytes(), &page))
	require.Equal(t, true, page.Data[0]["revoked"])
}

// M2: a cancel whose revoke the owner has not confirmed may still supersede a
// later delivery, so Invite again waits for the confirmed revoke.
func TestStaffLoginInvitationInviteAgainNeedsAConfirmedRevoke(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	f.owner.revokeStatus = 503
	f.command("cancellation", id, "manager", f.record(id).Version, 200)
	cancelled := f.record(id)
	deliveries := len(f.owner.deliveries)
	f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", fmt.Sprintf(`{"expected_version":%d}`, cancelled.Version), 409)
	after := f.record(id)
	require.Equal(t, "cancelled", after.State)
	require.Equal(t, cancelled.DeliveryID, after.DeliveryID)
	require.Len(t, f.owner.deliveries, deliveries, "no email is sent while the revoke is unconfirmed")
	// The administrator's retry confirms it; then Invite again goes through.
	f.owner.revokeStatus = 0
	f.command("cancellation", id, "other", cancelled.Version, 200)
	require.NotNil(t, f.record(id).RevokedAt)
	f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", fmt.Sprintf(`{"expected_version":%d}`, cancelled.Version), 200)
	require.Equal(t, "sent", f.record(id).State)
}

// The owner revokes every delivery of the command through its latest attempt
// and names that attempt, which after the invitee renewed their own link is one
// Helivanta never stored. Any successful receipt for the stored revocation that
// names a delivery confirms it; Invite again already waits for that, so no later
// product delivery can exist. A refusal, or a receipt naming none, does not.
func TestStaffLoginInvitationRevokeAfterARenewalIsConfirmed(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	f.owner.revokeStatus = 404
	view := f.command("cancellation", id, "manager", f.record(id).Version, 200)
	require.Contains(t, view.Body.String(), `"revoked":false`)
	held := f.record(id)
	require.Equal(t, "cancelled", held.State)
	require.Nil(t, held.RevokedAt)
	f.owner.revokeStatus, f.owner.revokeDelivery = 0, revokeNamesNoDelivery
	view = f.command("cancellation", id, "manager", held.Version, 200)
	require.Contains(t, view.Body.String(), `"revoked":false`)
	require.Nil(t, f.record(id).RevokedAt)
	f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", fmt.Sprintf(`{"expected_version":%d}`, held.Version), 409)
	// The invitee renewed their link: the owner names its own later attempt.
	renewal := uuid.Must(uuid.NewV7()).String()
	require.NotEqual(t, held.DeliveryID, renewal)
	f.owner.revokeDelivery = renewal
	view = f.command("cancellation", id, "other", held.Version, 200)
	require.Contains(t, view.Body.String(), `"revoked":true`)
	confirmed := f.record(id)
	require.NotNil(t, confirmed.RevokedAt)
	require.Equal(t, held.RevocationID, confirmed.RevocationID)
	require.Len(t, f.owner.revocations, 3)
	for _, revocation := range f.owner.revocations {
		require.Equal(t, held.RevocationID, revocation.ID, "every retry carries the stored revocation")
	}
	require.Contains(t, f.audits(id), "staff_login_invitation_revoked")
	f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", fmt.Sprintf(`{"expected_version":%d}`, held.Version), 200)
	require.Equal(t, "sent", f.record(id).State)
}

// An owner 400 refuses a delivery. An unreadable 200 is not a refusal: the owner
// did the work and may have sent the email, so it is the unknown outcome, settled
// only by an administrator's own replay of the same delivery.
func TestStaffLoginInvitationUnreadableDeliveryIsUncertain(t *testing.T) {
	t.Run("first delivery", func(t *testing.T) {
		f := newInviteFixture(t)
		f.owner.deliverStatus = 400
		refused := uuid.Must(uuid.NewV7()).String()
		require.Equal(t, "unconfirmed", f.invite(refused, "manager", 202).State)
		f.owner.deliverStatus, f.owner.deliverUnreadable = 0, true
		id := uuid.Must(uuid.NewV7()).String()
		require.Equal(t, "unresolved", f.invite(id, "manager", 202).State)
		held := f.record(id)
		require.Equal(t, "unresolved", held.State)
		require.Nil(t, held.ValidUntil, "no validity without a proven email")
		f.owner.deliverUnreadable = false
		require.Equal(t, "sent", f.invite(id, "manager", 202).State)
		require.Equal(t, []string{held.DeliveryID, held.DeliveryID}, f.owner.deliveries[len(f.owner.deliveries)-2:], "the replay reuses the delivery")
	})
	t.Run("resend", func(t *testing.T) {
		f := newInviteFixture(t)
		id := uuid.Must(uuid.NewV7()).String()
		f.invite(id, "manager", 202)
		before := f.record(id)
		body := fmt.Sprintf(`{"expected_version":%d}`, before.Version)
		f.owner.deliverStatus = 400
		f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "manager", body, 400)
		after := f.record(id)
		require.Equal(t, "sent", after.State, "a refused resend keeps the sent invitation")
		require.Equal(t, before.DeliveryID, after.DeliveryID)
		body = fmt.Sprintf(`{"expected_version":%d}`, after.Version)
		f.owner.deliverStatus, f.owner.deliverUnreadable = 0, true
		delivery := uuid.Must(uuid.NewV7()).String()
		response := f.call("PUT", f.path+"/"+id+"/deliveries/"+delivery, "manager", body, 200)
		require.Contains(t, response.Body.String(), `"state":"unresolved"`)
		held := f.record(id)
		require.Equal(t, "unresolved", held.State)
		require.Equal(t, delivery, held.DeliveryID, "the delivery the owner may have sent is retained")
		f.owner.deliverUnreadable = false
		// The stale expected_version is deliberate: a replay of the held delivery settles before the version check.
		response = f.call("PUT", f.path+"/"+id+"/deliveries/"+delivery, "manager", body, 200)
		require.Contains(t, response.Body.String(), `"state":"sent"`)
		require.Equal(t, delivery, f.record(id).DeliveryID)
	})
	t.Run("invite again", func(t *testing.T) {
		f := newInviteFixture(t)
		id := uuid.Must(uuid.NewV7()).String()
		f.invite(id, "manager", 202)
		f.command("cancellation", id, "manager", f.record(id).Version, 200)
		cancelled := f.record(id)
		require.NotNil(t, cancelled.RevokedAt)
		body := fmt.Sprintf(`{"expected_version":%d}`, cancelled.Version)
		f.owner.deliverStatus = 400
		f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", body, 400)
		after := f.record(id)
		require.Equal(t, "cancelled", after.State, "a refused invite again stays cancelled")
		require.Equal(t, cancelled.DeliveryID, after.DeliveryID)
		require.NotNil(t, after.RevokedAt)
		body = fmt.Sprintf(`{"expected_version":%d}`, after.Version)
		f.owner.deliverStatus, f.owner.deliverUnreadable = 0, true
		response := f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", body, 200)
		require.Contains(t, response.Body.String(), `"state":"unresolved"`)
		require.Contains(t, response.Body.String(), `"revoked":false`, "an uncertain invite again is not shown as a cancelled one")
		held := f.record(id)
		require.Equal(t, "unresolved", held.State)
		// A return to cancelled keeps the revocation it was cancelled with (L2).
		f.refuses(`UPDATE iam_staff_login_invitations SET state='cancelled',delivery_id=?,revocation_id=? WHERE id=?`, cancelled.DeliveryID, uuid.Must(uuid.NewV7()), id)
		// Settling sends no owner mutation, admits no one and misreports nothing.
		f.owner.deliverUnreadable = false
		deliveries, revocations, creates, gets := len(f.owner.deliveries), len(f.owner.revocations), len(f.owner.creates), f.owner.gets
		settled := func(state string) {
			t.Helper()
			f.due()
			require.NoError(t, f.svc.Reconcile(t.Context()))
			var page struct {
				Data []platform.StaffLoginInvitation
			}
			require.NoError(t, json.Unmarshal(f.call("GET", f.path, "manager", "", 200).Body.Bytes(), &page))
			require.Equal(t, state, page.Data[0].State)
			require.False(t, page.Data[0].Revoked)
			outcome, err := f.svc.Admit(t.Context(), held.AccountSubject, "helivanta-"+staffMFATenantA)
			require.NoError(t, err)
			require.NotEqual(t, platform.StaffInvitationAdmitted, outcome)
			require.Zero(t, f.members(held.AccountSubject))
			require.Equal(t, state, f.record(id).State)
			require.Len(t, f.owner.deliveries, deliveries, "no delivery from a read or the reconciler")
			require.Len(t, f.owner.revocations, revocations)
			require.Len(t, f.owner.creates, creates)
			require.Equal(t, gets, f.owner.gets, "the account exists; no receipt read is needed")
		}
		f.past(id, "2 minutes")
		settled("unresolved")
		// At the settle horizon it fails closed to unconfirmed, for support.
		require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT set_config('app.actor_subject','user-manager',true)`).Error; err != nil {
				return err
			}
			return tx.Exec(`UPDATE iam_staff_login_invitations SET settle_by=clock_timestamp()-interval '1 second' WHERE id=?`, id).Error
		}))
		settled("unconfirmed")
	})
}

// M3: Invite again re-sends to the frozen contact, so a Staff record that
// changed since the invitation is a new invitation, not a re-send.
func TestStaffLoginInvitationInviteAgainRefusesAChangedStaffRecord(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	f.command("cancellation", id, "manager", f.record(id).Version, 200)
	cancelled := f.record(id)
	f.call("PUT", f.base+"/staff/"+f.staff, "other", `{"employee_code":"INV-01","display_name":"Synthetic Renamed","job_category":"nurse","employment_status":"active"}`, 200)
	deliveries := len(f.owner.deliveries)
	response := f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", fmt.Sprintf(`{"expected_version":%d}`, cancelled.Version), 409)
	require.Contains(t, response.Body.String(), `"staff_changed"`)
	require.Equal(t, "cancelled", f.record(id).State)
	require.Len(t, f.owner.deliveries, deliveries)
}

// L1 and L2: the database refuses the follow-up moves the service never makes.
func TestStaffLoginInvitationLedgerRefusesIllegalFollowUpMoves(t *testing.T) {
	f := newInviteFixture(t)
	refuses := f.refuses
	joined := uuid.Must(uuid.NewV7()).String()
	f.invite(joined, "manager", 202)
	_, err := f.svc.Admit(t.Context(), f.record(joined).AccountSubject, "helivanta-"+staffMFATenantA)
	require.NoError(t, err)
	require.Equal(t, "joined", f.record(joined).State)
	refuses(`UPDATE iam_staff_login_invitations SET state='cancelled',revocation_id=? WHERE id=?`, uuid.Must(uuid.NewV7()), joined)

	cancelled := uuid.Must(uuid.NewV7()).String()
	f.invite(cancelled, "manager", 202)
	f.command("cancellation", cancelled, "manager", f.record(cancelled).Version, 200)
	require.NotNil(t, f.record(cancelled).RevokedAt)
	refuses(`UPDATE iam_staff_login_invitations SET state='joined' WHERE id=?`, cancelled)
	refuses(`UPDATE iam_staff_login_invitations SET revocation_id=? WHERE id=?`, uuid.Must(uuid.NewV7()), cancelled)
	refuses(`UPDATE iam_staff_login_invitations SET revoked_at=clock_timestamp() WHERE id=?`, cancelled)
	refuses(`UPDATE iam_staff_login_invitations SET state='sending',delivery_id=?,resume_state='sent' WHERE id=?`, uuid.Must(uuid.NewV7()), cancelled)
	refuses(`UPDATE iam_staff_login_invitations SET state='sent' WHERE id=?`, cancelled)

	// Invite again needs the confirmed revoke, and a refused one goes back with its own revocation.
	unconfirmed := uuid.Must(uuid.NewV7()).String()
	f.invite(unconfirmed, "manager", 202)
	f.owner.revokeStatus = 503
	f.command("cancellation", unconfirmed, "manager", f.record(unconfirmed).Version, 200)
	require.Nil(t, f.record(unconfirmed).RevokedAt)
	refuses(`UPDATE iam_staff_login_invitations SET state='sending',delivery_id=?,resume_state='cancelled' WHERE id=?`, uuid.Must(uuid.NewV7()), unconfirmed)
	f.owner.revokeStatus = 0

	// An uncertain resend after an invite again still holds the old revocation,
	// but only a refused invite again returns to cancelled.
	resent := uuid.Must(uuid.NewV7()).String()
	f.invite(resent, "manager", 202)
	f.command("cancellation", resent, "manager", f.record(resent).Version, 200)
	f.call("PUT", f.path+"/"+resent+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "manager", fmt.Sprintf(`{"expected_version":%d}`, f.record(resent).Version), 200)
	f.owner.deliverStatus = 503
	f.call("PUT", f.path+"/"+resent+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "manager", fmt.Sprintf(`{"expected_version":%d}`, f.record(resent).Version), 200)
	f.owner.deliverStatus = 0
	require.Equal(t, "unresolved", f.record(resent).State)
	require.NotEmpty(t, f.record(resent).RevocationID)
	refuses(`UPDATE iam_staff_login_invitations SET state='cancelled' WHERE id=?`, resent)
	// Settle and cancel it, so it no longer holds the Staff record.
	f.invite(resent, "manager", 202)
	require.Equal(t, "sent", f.record(resent).State)
	f.command("cancellation", resent, "manager", f.record(resent).Version, 200)

	waiting := uuid.Must(uuid.NewV7()).String()
	f.invite(waiting, "manager", 202)
	f.needsAdmin(waiting)
	refuses(`UPDATE iam_staff_login_invitations SET state='sending',delivery_id=?,resume_state='sent' WHERE id=?`, uuid.Must(uuid.NewV7()), waiting)
}
