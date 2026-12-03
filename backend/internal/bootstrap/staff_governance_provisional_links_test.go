package bootstrap_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/helivanta/internal/modules/workforce"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/testinfra"
	"github.com/tesserix/helivanta/internal/testutil"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"gorm.io/gorm"
)

// #1948 slice 3: ADR-0044 ORG-D7 applied to account links (D3 option B).

type unavailableTopology struct{}

func (unavailableTopology) WithGovernanceTopology(context.Context, authz.GovernanceEstablishmentScope, func(context.Context, authz.GovernanceTopologyReference) error) error {
	return authz.ErrScopedAuthorizationUnavailable
}

type provisionalLinkFixture struct {
	t      *testing.T
	router *gin.Engine
	db     *tenantdb.DB
	ctx    context.Context
}

type provisionalLinkBody struct {
	ID      uuid.UUID `json:"id"`
	Status  string    `json:"status"`
	Version int64     `json:"version"`
}

// newProvisionalLinkFixture seeds owners as tenant_admin; user-reviewer is the
// account being linked and user-auditor a later account-link reviewer.
func newProvisionalLinkFixture(t *testing.T, owners []string, topology authz.CurrentGovernanceTopologyGuard) *provisionalLinkFixture {
	t.Helper()
	graph, err := authz.NewClient(t.Context(), testinfra.StartOpenFGA(t), testinfra.IsolationKey(t))
	require.NoError(t, err)
	require.NoError(t, graph.GrantTenantRole(t.Context(), testutil.TenantA, authz.RoleStaffMember))
	require.NoError(t, graph.GrantTenantRole(t.Context(), testutil.TenantA, authz.RoleTenantAdmin))
	for _, subject := range []string{"user-admin", "user-owner2"} {
		require.NoError(t, graph.GrantRole(t.Context(), testutil.TenantA, subject, authz.RoleTenantAdmin))
	}
	for _, subject := range []string{"user-reviewer", "user-auditor"} {
		require.NoError(t, graph.GrantRole(t.Context(), testutil.TenantA, subject, authz.RoleStaffMember))
	}
	native := &governanceNativeIdentity{}
	options := testutil.HarnessOptions{
		Tokens: map[string]string{"admin": testutil.TenantA, "owner2": testutil.TenantA, "auditor": testutil.TenantA, "reviewer": testutil.TenantA},
		Perms: map[string][]authz.Permission{
			"admin":   {iam.PermGovernanceManage, iam.PermGovernanceRead, iam.PermGovernanceReview, workforce.PermHospitalManage, workforce.PermEnrollmentManage, workforce.PermLoginLinkManage, workforce.PermLoginLinkReview},
			"owner2":  {iam.PermGovernanceRead, iam.PermGovernanceReview, workforce.PermLoginLinkReview},
			"auditor": {iam.PermGovernanceRead, workforce.PermLoginLinkReview},
		},
		Modules: []platform.Module{iam.New(nil).SetMembershipIdentityReader(native), workforce.New()},
		Writer:  graph, Roles: graph, Membership: graph,
	}
	if topology != nil {
		options.GovernanceSources = func(db *tenantdb.DB) authz.CurrentGovernanceSourceGuard {
			return iam.New(nil).GovernanceSources(db, topology)
		}
	}
	router, db, _, _ := testutil.NewHarness(t, options)
	ctx := t.Context()
	members := map[string]string{"user-reviewer": "staff_member", "user-auditor": "staff_member"}
	for _, owner := range owners {
		members[owner] = "tenant_admin"
	}
	require.NoError(t, db.WithTenant(ctx, testutil.TenantA, func(tx *gorm.DB) error {
		for subject, role := range members {
			if err := tx.Exec("INSERT INTO iam_members(tenant_id,subject,role_key)VALUES(?,?,?)", testutil.TenantA, subject, role).Error; err != nil {
				return err
			}
		}
		return nil
	}))
	return &provisionalLinkFixture{t: t, router: router, db: db, ctx: ctx}
}

func (f *provisionalLinkFixture) call(method, path, token, body string, status int) []byte {
	f.t.Helper()
	response := governanceRequest(f.router, method, path, token, body)
	require.Equal(f.t, status, response.Code, response.Body.String())
	return response.Body.Bytes()
}

// hospital creates a hospital the owner manages, with one active Staff record.
func (f *provisionalLinkFixture) hospital() (uuid.UUID, string) {
	f.t.Helper()
	root := uuid.Must(uuid.NewV7())
	base := "/v1/workforce/hospitals/" + root.String()
	f.call(http.MethodPut, base, "admin", `{"name":"Synthetic single-owner hospital"}`, 200)
	f.call(http.MethodPut, base+"/access/user-admin", "admin", `{"level":"manager"}`, 200)
	staff := base + "/staff/" + uuid.Must(uuid.NewV7()).String()
	f.call(http.MethodPut, staff, "admin", `{"employee_code":"SYN-D3","display_name":"Synthetic invited colleague","job_category":"nurse","employment_status":"active"}`, 200)
	return root, staff + "/login-links/"
}

func (f *provisionalLinkFixture) propose(links, subject string) (string, provisionalLinkBody) {
	f.t.Helper()
	link := links + uuid.Must(uuid.NewV7()).String()
	var body provisionalLinkBody
	raw := f.call(http.MethodPut, link, "admin", `{"subject":"`+subject+`","reason":"Joined from invitation"}`, 200)
	require.NoError(f.t, json.Unmarshal(raw, &body))
	return link, body
}

func (f *provisionalLinkFixture) reviews(token string) []iam.LoginLinkReviewNotice {
	f.t.Helper()
	var page struct {
		Data []iam.LoginLinkReviewNotice `json:"data"`
	}
	require.NoError(f.t, json.Unmarshal(f.call(http.MethodGet, "/v1/iam/login-link-reviews?limit=50", token, "", 200), &page))
	return page.Data
}

func (f *provisionalLinkFixture) stored(root, link uuid.UUID) (status, mode string, version int64) {
	f.t.Helper()
	require.NoError(f.t, f.db.WithTenant(f.ctx, testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.workforce_subject','user-admin',true),set_config('app.workforce_hospital',?,true),set_config('app.workforce_login_link_access','authorized',true)", root.String()).Error; err != nil {
			return err
		}
		var row struct {
			Status, AuthorizationMode string
			Version                   int64
		}
		if err := tx.Table("workforce_login_links").Select("status,authorization_mode,version").Where("tenant_id=? AND hospital_id=? AND id=?", testutil.TenantA, root, link).Take(&row).Error; err != nil {
			return err
		}
		status, mode, version = row.Status, row.AuthorizationMode, row.Version
		return nil
	}))
	return status, mode, version
}

func TestProvisionalLinkSoleOwnerSingleHospitalTakesEffectAndWaitsForReview(t *testing.T) {
	f := newProvisionalLinkFixture(t, []string{"user-admin"}, nil)
	root, links := f.hospital()
	link, body := f.propose(links, "user-reviewer")
	require.Equal(t, "provisional_active", body.Status)
	require.EqualValues(t, 2, body.Version)
	status, mode, version := f.stored(root, body.ID)
	require.Equal(t, "active", status, "a provisional link is in effect for every consumer")
	require.Equal(t, "single_owner_provisional", mode)
	require.EqualValues(t, 2, version)

	replay := f.call(http.MethodPut, link, "admin", `{"subject":"user-reviewer","reason":"Joined from invitation"}`, 200)
	var replayed provisionalLinkBody
	require.NoError(t, json.Unmarshal(replay, &replayed))
	require.Equal(t, body, replayed)

	notices := f.reviews("admin")
	require.Len(t, notices, 1, "the sole owner's durable notice is recorded once")
	require.Equal(t, body.ID, notices[0].LinkID)
	require.Equal(t, root, notices[0].EmployerID)
	require.Equal(t, "user-admin", notices[0].ProposerSubject)
	require.Equal(t, "user-reviewer", notices[0].AccountSubject)

	var history struct {
		Data []struct {
			Version int64  `json:"version"`
			Status  string `json:"status"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(f.call(http.MethodGet, link+"/history", "admin", "", 200), &history))
	statuses := map[int64]string{}
	for _, entry := range history.Data {
		statuses[entry.Version] = entry.Status
	}
	require.Equal(t, map[int64]string{1: "pending", 2: "provisional_active"}, statuses)

	// Never self-approved: refused by the API and, independently, by the database guard.
	f.call(http.MethodPost, link+"/decision", "admin", `{"expected_version":2,"decision":"approve","reason":"Self approval"}`, 403)
	err := f.db.WithTenant(tenantdb.WithActor(f.ctx, "user-admin"), testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.workforce_subject','user-admin',true),set_config('app.actor_subject','user-admin',true),set_config('app.workforce_hospital',?,true),set_config('app.workforce_login_link_access','authorized',true),set_config('app.workforce_login_link_command','review',true)", root.String()).Error; err != nil {
			return err
		}
		return tx.Exec("UPDATE workforce_login_links SET status='active',version=3,actor_subject='user-admin',reason='Self approval bypassing the API' WHERE tenant_id=? AND hospital_id=? AND id=?", testutil.TenantA, root, body.ID).Error
	})
	var pg *pgconn.PgError
	require.True(t, errors.As(err, &pg), "%v", err)
	require.Equal(t, "23514", pg.Code)
	require.Contains(t, pg.Message, "independent reviewer")
	status, _, version = f.stored(root, body.ID)
	require.Equal(t, "active", status)
	require.EqualValues(t, 2, version)

	// A later second owner reads the queue and approves.
	require.NoError(t, f.db.WithTenant(f.ctx, testutil.TenantA, func(tx *gorm.DB) error {
		return tx.Exec("INSERT INTO iam_members(tenant_id,subject,role_key)VALUES(?,'user-owner2','tenant_admin')", testutil.TenantA).Error
	}))
	require.Len(t, f.reviews("owner2"), 1)
	var approved provisionalLinkBody
	require.NoError(t, json.Unmarshal(f.call(http.MethodPost, link+"/decision", "owner2", `{"expected_version":2,"decision":"approve","reason":"Second owner confirms the account"}`, 200), &approved))
	require.Equal(t, provisionalLinkBody{ID: body.ID, Status: "active", Version: 3}, approved)
	require.NoError(t, f.db.WithTenant(f.ctx, testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.workforce_subject','user-admin',true),set_config('app.workforce_hospital',?,true)", root.String()).Error; err != nil {
			return err
		}
		var authority struct {
			AuthorityKind, ActorSubject string
			LinkVersion                 int64
		}
		if err := tx.Table("workforce_login_link_authorities").Select("authority_kind,actor_subject,link_version").Where("tenant_id=? AND employer_id=? AND link_id=?", testutil.TenantA, root, body.ID).Take(&authority).Error; err != nil {
			return err
		}
		require.Equal(t, "owner", authority.AuthorityKind)
		require.Equal(t, "user-owner2", authority.ActorSubject)
		require.EqualValues(t, 3, authority.LinkVersion)
		return nil
	}))
	require.Len(t, f.reviews("admin"), 1, "the notice is history; it is not deleted by the review")
}

func TestProvisionalLinkAuditorRejectionEndsTheLink(t *testing.T) {
	f := newProvisionalLinkFixture(t, []string{"user-admin"}, nil)
	root, links := f.hospital()
	before := f.linkAuthority(root, "user-reviewer")
	require.Zero(t, before.ActiveLinks)
	link, body := f.propose(links, "user-reviewer")
	require.Equal(t, "provisional_active", body.Status)
	admitted := f.linkAuthority(root, "user-reviewer")
	require.EqualValues(t, 1, admitted.ActiveLinks, "the linked account is the hospital's current Staff actor")
	require.Equal(t, before.Memberships, admitted.Memberships, "admission grants no IAM membership")
	// The sole owner appoints an account-link reviewer; that appointment is itself
	// provisional and waits in the governance queue.
	grant := uuid.Must(uuid.NewV7())
	input := iam.GovernanceGrantInput{Subject: "user-auditor", ExpectedMembershipEpoch: 1, TemplateKey: "workforce.account_link_reviewer.v1", ScopeKind: "hospital", ScopeID: &root, Reason: "Synthetic account-link reviewer", ValidFrom: time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond), ExpiresAt: time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)}
	raw, err := json.Marshal(input)
	require.NoError(t, err)
	f.call(http.MethodPut, "/v1/iam/governance-grants/"+grant.String(), "admin", string(raw), 202)
	var rejected provisionalLinkBody
	require.NoError(t, json.Unmarshal(f.call(http.MethodPost, link+"/decision", "auditor", `{"expected_version":2,"decision":"reject","reason":"Not this person's account"}`, 200), &rejected))
	require.Equal(t, provisionalLinkBody{ID: body.ID, Status: "rejected", Version: 3}, rejected)
	status, _, _ := f.stored(root, body.ID)
	require.Equal(t, "rejected", status, "rejection ends the link for every consumer")
	after := f.linkAuthority(root, "user-reviewer")
	require.Zero(t, after.ActiveLinks, "no current-link consumer resolves the account after rejection")
	require.Equal(t, before.Memberships, after.Memberships)
	// The Staff record is free again: a new proposal is accepted.
	_, next := f.propose(links, "user-reviewer")
	require.Equal(t, "provisional_active", next.Status)
}

func TestProvisionalLinkStaysStrictOutsideTheSingleOwnerTopology(t *testing.T) {
	for _, tc := range []struct {
		name      string
		owners    []string
		hospitals int
		topology  authz.CurrentGovernanceTopologyGuard
		subject   string
	}{
		{"second_owner", []string{"user-admin", "user-owner2"}, 1, nil, "user-reviewer"},
		{"multi_hospital", []string{"user-admin"}, 2, nil, "user-reviewer"},
		{"unverifiable_topology", []string{"user-admin"}, 1, unavailableTopology{}, "user-reviewer"},
		{"owner_own_account", []string{"user-admin"}, 1, nil, "user-admin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProvisionalLinkFixture(t, tc.owners, tc.topology)
			var root uuid.UUID
			var links string
			for range tc.hospitals {
				root, links = f.hospital()
			}
			_, body := f.propose(links, tc.subject)
			require.Equal(t, "pending", body.Status)
			require.EqualValues(t, 1, body.Version)
			status, mode, _ := f.stored(root, body.ID)
			require.Equal(t, "pending", status)
			require.Equal(t, "independent_review", mode)
			require.NoError(t, f.db.WithTenant(f.ctx, testutil.TenantA, func(tx *gorm.DB) error {
				if err := tx.Exec("SELECT set_config('app.iam_governance_access','owner',true),set_config('app.actor_subject','user-admin',true)").Error; err != nil {
					return err
				}
				var queued int64
				if err := tx.Table("iam_login_link_reviews").Where("tenant_id=?", testutil.TenantA).Count(&queued).Error; err != nil {
					return err
				}
				require.Zero(t, queued)
				return nil
			}))
		})
	}
}

// sql runs statements as subject with the Workforce account-link GUCs a real
// command sets, so the database guards are exercised without the API.
func (f *provisionalLinkFixture) sql(root uuid.UUID, subject, command, proof string, statements ...func(*gorm.DB) error) error {
	f.t.Helper()
	return f.db.WithTenant(tenantdb.WithActor(f.ctx, subject), testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.workforce_subject',?,true),set_config('app.actor_subject',?,true),set_config('app.workforce_hospital',?,true),set_config('app.workforce_login_link_access','authorized',true),set_config('app.workforce_login_link_command',?,true),set_config('app.workforce_login_provisional_authority',?,true)", subject, subject, root.String(), command, proof).Error; err != nil {
			return err
		}
		for _, statement := range statements {
			if err := statement(tx); err != nil {
				return err
			}
		}
		return nil
	})
}

func (f *provisionalLinkFixture) staffID(root uuid.UUID) uuid.UUID {
	f.t.Helper()
	var row struct{ ID uuid.UUID }
	require.NoError(f.t, f.db.WithTenant(f.ctx, testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.workforce_subject','user-admin',true),set_config('app.workforce_hospital',?,true)", root.String()).Error; err != nil {
			return err
		}
		return tx.Table("workforce_staff").Select("id").Where("tenant_id=? AND hospital_id=?", testutil.TenantA, root).Take(&row).Error
	}))
	return row.ID
}

// forgedProof is evidence shaped exactly like IAM's for one link; only the
// database rechecks can refuse it.
func forgedProof(root, staff, link uuid.UUID) string {
	raw, _ := json.Marshal(map[string]any{"capability": "workforce.account_link.provisional", "kind": "owner", "owner_count": 1, "owner_membership_id": uuid.New(), "tenant_id": testutil.TenantA, "employer_kind": "hospital", "employer_id": root, "staff_id": staff, "link_id": link, "actor_subject": "user-admin", "expires_at": time.Now().Add(time.Hour).UTC()})
	return string(raw)
}

func insertProvisional(root, staff, link uuid.UUID) func(*gorm.DB) error {
	return func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO workforce_login_links(tenant_id,hospital_id,staff_id,id,subject,status,version,proposed_by_subject,proposal_reason,actor_subject,reason,authorization_mode) VALUES(?,?,?,?,'user-reviewer','pending',1,'user-admin','Direct insert','user-admin','Direct insert','single_owner_provisional')`, testutil.TenantA, root, staff, link).Error
	}
}

func admitProvisional(root, link uuid.UUID) func(*gorm.DB) error {
	return func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.workforce_login_link_command','provisional',true)`).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE workforce_login_links SET status='active',version=2,actor_subject='user-admin',reason='Direct insert' WHERE tenant_id=? AND hospital_id=? AND id=?`, testutil.TenantA, root, link).Error
	}
}

func requireCheckViolation(t *testing.T, err error, message string) {
	t.Helper()
	var pg *pgconn.PgError
	require.True(t, errors.As(err, &pg), "%v", err)
	require.Equal(t, "23514", pg.Code)
	require.Contains(t, pg.Message, message)
}

func TestProvisionalLinkDatabaseRefusesUnprovenSingleOwnerMode(t *testing.T) {
	f := newProvisionalLinkFixture(t, []string{"user-admin"}, nil)
	root, links := f.hospital()
	staff := f.staffID(root)

	link := uuid.Must(uuid.NewV7())
	requireCheckViolation(t, f.sql(root, "user-admin", "manage", "", insertProvisional(root, staff, link)), "attributable proposal")
	other := forgedProof(root, staff, uuid.Must(uuid.NewV7()))
	requireCheckViolation(t, f.sql(root, "user-admin", "manage", other, insertProvisional(root, staff, link)), "attributable proposal")

	// Evidence for this link inserted but never admitted: the deferred check refuses the commit.
	proof := forgedProof(root, staff, link)
	requireCheckViolation(t, f.sql(root, "user-admin", "manage", proof, insertProvisional(root, staff, link)), "admitted in its own transaction")

	// Admission without evidence is refused; so is switching an independent link's mode.
	requireCheckViolation(t, f.sql(root, "user-admin", "manage", proof, insertProvisional(root, staff, link), func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.workforce_login_provisional_authority','',true)`).Error; err != nil {
			return err
		}
		return admitProvisional(root, link)(tx)
	}), "sole-owner evidence")
	pending := uuid.Must(uuid.NewV7())
	f.call(http.MethodPut, links+pending.String(), "admin", `{"subject":"user-auditor","reason":"Joined from invitation"}`, 200)
	status, mode, _ := f.stored(root, pending)
	require.Equal(t, []string{"active", "single_owner_provisional"}, []string{status, mode})
	requireCheckViolation(t, f.sql(root, "user-admin", "review", "", func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE workforce_login_links SET authorization_mode='independent_review',status='active',version=3,actor_subject='user-admin',reason='Mode change' WHERE tenant_id=? AND hospital_id=? AND id=?`, testutil.TenantA, root, pending).Error
	}), "immutable")
}

// Topology is rechecked by the database, not trusted from the evidence: a
// second hospital makes the same well-formed proof unusable.
func TestProvisionalLinkDatabaseRefusesProofOnMultiHospitalTenant(t *testing.T) {
	f := newProvisionalLinkFixture(t, []string{"user-admin"}, nil)
	root, _ := f.hospital()
	f.hospital()
	staff := f.staffID(root)
	link := uuid.Must(uuid.NewV7())
	proof := forgedProof(root, staff, link)
	requireCheckViolation(t, f.sql(root, "user-admin", "manage", proof, insertProvisional(root, staff, link), admitProvisional(root, link)), "attributable proposal")
}

func TestProvisionalLinkReviewQueueRefusesWhenTwoOwnersExist(t *testing.T) {
	f := newProvisionalLinkFixture(t, []string{"user-admin", "user-owner2"}, nil)
	root, _ := f.hospital()
	err := f.db.WithTenant(tenantdb.WithActor(f.ctx, "user-admin"), testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject','user-admin',true),set_config('app.iam_governance_access','owner',true),set_config('app.iam_governance_command','provisional_link',true)`).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO iam_login_link_reviews(tenant_id,id,employer_kind,employer_id,staff_id,link_id,proposer_subject,account_subject,owner_count)VALUES(?,?,'hospital',?,?,?,'user-admin','user-reviewer',1)`, testutil.TenantA, uuid.Must(uuid.NewV7()), root, uuid.New(), uuid.Must(uuid.NewV7())).Error
	})
	requireCheckViolation(t, err, "sole current owner")
}

func TestProvisionalLinkEndsOnRevocationAndStaffInactivation(t *testing.T) {
	f := newProvisionalLinkFixture(t, []string{"user-admin"}, nil)
	root, links := f.hospital()
	link, body := f.propose(links, "user-reviewer")
	require.Equal(t, "provisional_active", body.Status)
	var revoked provisionalLinkBody
	require.NoError(t, json.Unmarshal(f.call(http.MethodPost, link+"/decision", "admin", `{"expected_version":2,"decision":"revoke","reason":"Wrong account"}`, 200), &revoked))
	require.Equal(t, provisionalLinkBody{ID: body.ID, Status: "revoked", Version: 3}, revoked)
	status, _, _ := f.stored(root, body.ID)
	require.Equal(t, "revoked", status)

	_, next := f.propose(links, "user-reviewer")
	require.Equal(t, "provisional_active", next.Status)
	staffPath := links[:len(links)-len("/login-links/")]
	f.call(http.MethodPut, staffPath, "admin", `{"employee_code":"SYN-D3","display_name":"Synthetic invited colleague","job_category":"nurse","employment_status":"inactive"}`, 200)
	status, _, version := f.stored(root, next.ID)
	require.Equal(t, "revoked", status, "inactivating the Staff record ends a provisional link like an active one")
	require.EqualValues(t, 3, version)
}

// The admission names its proof: the mode and the verified owner membership,
// identifiers only.
func TestProvisionalLinkAdmissionAuditRecordsTheProof(t *testing.T) {
	f := newProvisionalLinkFixture(t, []string{"user-admin"}, nil)
	root, links := f.hospital()
	_, body := f.propose(links, "user-reviewer")
	require.NoError(t, f.db.WithTenant(f.ctx, testutil.TenantA, func(tx *gorm.DB) error {
		var member struct{ ID uuid.UUID }
		if err := tx.Table("iam_members").Select("id").Where("tenant_id=? AND subject='user-admin' AND role_key='tenant_admin'", testutil.TenantA).Take(&member).Error; err != nil {
			return err
		}
		var rows []struct{ Changes json.RawMessage }
		if err := tx.Table("workforce_audit").Select("changes").Where("tenant_id=? AND hospital_id=? AND resource_id=? AND action='workforce.login_link.changed'", testutil.TenantA, root, body.ID).Order("changes->>'version'").Find(&rows).Error; err != nil {
			return err
		}
		require.Len(t, rows, 2)
		var proposal, admission map[string]any
		require.NoError(t, json.Unmarshal(rows[0].Changes, &proposal))
		require.NoError(t, json.Unmarshal(rows[1].Changes, &admission))
		require.Equal(t, map[string]any{"staff_id": f.staffID(root).String(), "version": float64(1), "status": "pending", "authorization_mode": "single_owner_provisional"}, proposal)
		require.Equal(t, map[string]any{"staff_id": f.staffID(root).String(), "version": float64(2), "status": "active", "authorization_mode": "single_owner_provisional", "owner_membership_id": member.ID.String()}, admission)
		return nil
	}))
}

type linkAuthority struct {
	// ActiveLinks counts what every link consumer resolves (Staff actor,
	// posting and leave discovery, assignment-target qualification, account
	// recovery): a current active link for this account at this hospital.
	ActiveLinks int64
	// Memberships is the account's IAM membership rows; a link never writes them.
	Memberships []string
}

func (f *provisionalLinkFixture) linkAuthority(root uuid.UUID, subject string) linkAuthority {
	f.t.Helper()
	var out linkAuthority
	require.NoError(f.t, f.db.WithTenant(f.ctx, testutil.TenantA, func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.workforce_subject','user-admin',true),set_config('app.workforce_hospital',?,true),set_config('app.workforce_login_link_access','authorized',true)", root.String()).Error; err != nil {
			return err
		}
		if err := tx.Table("workforce_login_links").Where("tenant_id=? AND hospital_id=? AND subject=? AND status='active'", testutil.TenantA, root, subject).Count(&out.ActiveLinks).Error; err != nil {
			return err
		}
		return tx.Table("iam_members").Where("tenant_id=? AND subject=?", testutil.TenantA, subject).Order("role_key").Pluck("role_key", &out.Memberships).Error
	}))
	return out
}
