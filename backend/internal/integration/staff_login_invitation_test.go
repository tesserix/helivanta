package integration_test

import (
	"encoding/json"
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
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"github.com/tesserix/onboarding-service/api/staffcontract"
	"gorm.io/gorm"
)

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
	deliveries    []string
}

// createLostUnclaimed answers a create the owner never claimed: the answer
// is lost and the receipt read is 404 (an in-flight or failed dispatch).
const createLostUnclaimed = 599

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
		user, ok := o.created[command]
		if !ok {
			return answer(404, map[string]string{"error": "x"})
		}
		return answer(200, receipt(user))
	case r.Method == http.MethodPut && len(parts) == 8 && parts[6] == "invitations":
		o.deliveries = append(o.deliveries, parts[7])
		if o.deliverStatus != 0 {
			return answer(o.deliverStatus, map[string]string{"error": "x"})
		}
		state := "email_action_required"
		if o.deliverState != "" {
			state = o.deliverState
		}
		return answer(200, map[string]any{"state": state, "invitation_id": parts[7], "phase": "email", "expires_at": time.Now().Add(30 * time.Minute).UTC()})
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
}

func (f *inviteFixture) record(id string) inviteRecord {
	f.t.Helper()
	var row inviteRecord
	require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT state,COALESCE(account_subject,'') AS account_subject,inviter_subject,version,delivery_id::text AS delivery_id,valid_until FROM iam_staff_login_invitations WHERE id=?`, id).Scan(&row).Error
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

func TestStaffLoginInvitationResendIsTheInvitersOnly(t *testing.T) {
	f := newInviteFixture(t)
	id := uuid.Must(uuid.NewV7()).String()
	f.invite(id, "manager", 202)
	before := f.record(id)
	f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "other", fmt.Sprintf(`{"expected_version":%d}`, before.Version), 403)
	f.call("PUT", f.path+"/"+id+"/deliveries/"+uuid.Must(uuid.NewV7()).String(), "manager", `{"expected_version":99}`, 409)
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
		require.Error(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT set_config('app.actor_subject','user-manager',true)`).Error; err != nil {
				return err
			}
			result := tx.Exec(statement, id)
			if result.Error == nil {
				return fmt.Errorf("accepted %d rows", result.RowsAffected)
			}
			return result.Error
		}), statement)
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
