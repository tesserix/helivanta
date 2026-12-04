package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/modules/iam"
	"github.com/tesserix/onboarding-service/api/customercontract"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"gorm.io/gorm"
)

// unlockOwner fakes onboarding-service's PUT /v1/orgs/:id/staff-account-unlocks/:commandId.
type unlockOwner struct {
	t      *testing.T
	client *staffclient.Client
	mu     sync.Mutex
	status int
	result string
	calls  []customercontract.StaffAccountUnlockInput
	// afterUnlock runs before the owner answers, as another settle would.
	afterUnlock func(command string)
	// lockStatus and locked answer GET .../staff-accounts/:subject/lock-state.
	lockStatus int
	locked     bool
	lockReads  []string
	// stored answers GET .../staff-account-unlocks/:commandId by command: a
	// result string, or "" for getStatus (404 when never claimed by default).
	stored    map[string]string
	getStatus int
	gets      int
}

func (o *unlockOwner) roundTrip(r *http.Request) (*http.Response, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	parts := strings.Split(r.URL.Path, "/")
	if r.Method == http.MethodGet && len(parts) == 7 && parts[4] == "staff-accounts" && parts[6] == "lock-state" {
		o.lockReads = append(o.lockReads, parts[5]+" by "+r.URL.Query().Get("actor_subject"))
		body := `{"error":"unavailable"}`
		if o.lockStatus == 200 {
			raw, _ := json.Marshal(map[string]any{"subject": parts[5], "locked": o.locked})
			body = string(raw)
		}
		return &http.Response{StatusCode: o.lockStatus, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	if r.Method == http.MethodGet && len(parts) == 6 && parts[4] == "staff-account-unlocks" {
		o.gets++
		if result := o.stored[parts[5]]; result != "" {
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"commandId":"` + parts[5] + `","result":"` + result + `"}`))}, nil
		}
		return &http.Response{StatusCode: o.getStatus, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"error":"x"}`))}, nil
	}
	require.Equal(o.t, http.MethodPut, r.Method)
	require.Len(o.t, parts, 6)
	require.Equal(o.t, "staff-account-unlocks", parts[4])
	var in customercontract.StaffAccountUnlockInput
	require.NoError(o.t, json.NewDecoder(r.Body).Decode(&in))
	o.calls = append(o.calls, in)
	if o.afterUnlock != nil {
		o.afterUnlock(parts[5])
	}
	body := `{"error":"unavailable"}`
	if o.status == 200 {
		body = `{"commandId":"` + parts[5] + `","result":"` + o.result + `"}`
	}
	return &http.Response{StatusCode: o.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

type unlockFixture struct {
	*mfaResetFixture
	owner  *unlockOwner
	native *mfaNativeIdentity
	intent customercontract.StaffMFAResetInput
	link   string
}

func newUnlockFixture(t *testing.T) *unlockFixture { return newUnlockFixtureAs(t, "tenant_admin") }

func newUnlockFixtureAs(t *testing.T, managerRole string) *unlockFixture {
	t.Helper()
	owner := &unlockOwner{t: t, status: 200, result: "completed", lockStatus: 200, locked: true, stored: map[string]string{}, getStatus: 404}
	client, err := staffclient.New(staffclient.Config{Endpoint: "http://onboarding-api.onboarding.svc.cluster.local:8080", ProductKey: "helivanta", Tokens: mfaOwnerToken{}, HTTP: &http.Client{Transport: mfaOwnerTransport(owner.roundTrip)}})
	require.NoError(t, err)
	owner.client = client
	native := &mfaNativeIdentity{}
	f := newMFAWorkforceFixture(t, client, native)
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'user-manager',?),(?,'user-reviewer','staff_member'),(?,'user-candidate','staff_member')`, staffMFATenantA, managerRole, staffMFATenantA, staffMFATenantA).Error
	}))
	link := uuid.Must(uuid.NewV7()).String()
	f.call("PUT", f.path+"/"+link, "manager", `{"subject":"user-candidate","reason":"Verified synthetic target"}`, 200)
	f.call("POST", f.path+"/"+link+"/decision", "reviewer", `{"expected_version":1,"decision":"approve","reason":"Independent identity review"}`, 200)
	intent := customercontract.StaffMFAResetInput{CommandID: uuid.Must(uuid.NewV7()).String(), ExpectedLinkID: link, ExpectedLinkVersion: 2, ExpectedStaffVersion: 1, Reason: "Locked out after a shift handover"}
	return &unlockFixture{mfaResetFixture: f, owner: owner, native: native, intent: intent, link: link}
}

// due makes an intent's next reconcile attempt due now.
func (f *unlockFixture) due(command string) {
	f.t.Helper()
	require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE iam_staff_account_unlock_attempts SET next_attempt_at=clock_timestamp()-interval '1 second' WHERE command_id=?`, command).Error
	}))
}

func (f *unlockFixture) reconcile() {
	f.t.Helper()
	require.NoError(f.t, iam.ReconcileStaffAccountUnlocks(f.t.Context(), f.db, f.owner.client))
}

// audited returns the actors of one audit action for a command.
func (f *unlockFixture) audited(action, command string) []string {
	f.t.Helper()
	var actors []string
	require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Table("audit_events").Where("action=? AND resource_id=?", action, command).Pluck("actor_subject", &actors).Error
	}))
	return actors
}

func (f *unlockFixture) unlockPath(command string) string {
	return f.base + "/staff/" + f.staff + "/account-unlocks/" + command
}

type unlockRecord struct{ ActorSubject, TargetSubject, StaffID, Reason, Result string }

// unlocks returns the retained intents with their recorded owner outcome
// (empty while unsettled) and the staff_account_unlocked audit actors.
func (f *unlockFixture) unlocks(command string) ([]unlockRecord, []string) {
	f.t.Helper()
	var records []unlockRecord
	var audits []string
	require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		if err := tx.Raw(`SELECT u.actor_subject,u.target_subject,u.staff_id::text AS staff_id,u.reason,COALESCE(o.result,'') AS result
FROM iam_staff_account_unlocks u LEFT JOIN iam_staff_account_unlock_outcomes o ON o.tenant_id=u.tenant_id AND o.command_id=u.command_id WHERE u.command_id=?`, command).Scan(&records).Error; err != nil {
			return err
		}
		return tx.Table("audit_events").Where("action='staff_account_unlocked' AND resource_type='iam_staff_account_unlocks' AND resource_id=?", command).Pluck("actor_subject", &audits).Error
	}))
	return records, audits
}

// requested returns the staff_account_unlock_requested audit actors for a command.
func (f *unlockFixture) requested(command string) []string {
	f.t.Helper()
	var audits []string
	require.NoError(f.t, f.db.WithTenant(f.t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Table("audit_events").Where("action='staff_account_unlock_requested' AND resource_type='iam_staff_account_unlocks' AND resource_id=?", command).Pluck("actor_subject", &audits).Error
	}))
	return audits
}

func TestStaffAccountUnlockRecordsOnlyACompletedOwnerResultOnce(t *testing.T) {
	f := newUnlockFixture(t)
	path := f.unlockPath(f.intent.CommandID)
	response := mfaRequest(t, f.r, "PUT", path, "manager", f.intent)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.JSONEq(t, `{"commandId":"`+f.intent.CommandID+`","result":"completed"}`, response.Body.String())
	require.Equal(t, []customercontract.StaffAccountUnlockInput{{ActorSubject: "user-manager", Subject: "user-candidate", StaffID: f.staff, ExpectedStaffVersion: 1, Reason: f.intent.Reason}}, f.owner.calls)
	records, audits := f.unlocks(f.intent.CommandID)
	require.Equal(t, []unlockRecord{{ActorSubject: "user-manager", TargetSubject: "user-candidate", StaffID: f.staff, Reason: f.intent.Reason, Result: "completed"}}, records)
	require.Equal(t, []string{"user-manager"}, audits)
	require.Equal(t, []string{"user-manager"}, f.requested(f.intent.CommandID))
	// The owner replays a final command's receipt; Helivanta must not record a second unlock.
	response = mfaRequest(t, f.r, "PUT", path, "manager", f.intent)
	require.Equal(t, 200, response.Code, response.Body.String())
	records, audits = f.unlocks(f.intent.CommandID)
	require.Len(t, records, 1)
	require.Len(t, audits, 1)
	require.Len(t, f.requested(f.intent.CommandID), 1, "a resend retains no second intent")
	f.assertSelectionPrivate("iam_staff_account_unlocks", "iam_staff_account_unlock_outcomes")
	for _, statement := range []string{`UPDATE iam_staff_account_unlocks SET reason='rewritten' WHERE command_id=?`, `DELETE FROM iam_staff_account_unlocks WHERE command_id=?`, `UPDATE iam_staff_account_unlock_outcomes SET result='rejected' WHERE command_id=?`, `DELETE FROM iam_staff_account_unlock_outcomes WHERE command_id=?`} {
		require.Error(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error { return tx.Exec(statement, f.intent.CommandID).Error }), "an unlock record is append-only")
	}
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantB, func(tx *gorm.DB) error {
		var count int64
		require.NoError(t, tx.Table("iam_staff_account_unlocks").Where("command_id=?", f.intent.CommandID).Count(&count).Error)
		require.Zero(t, count, "unlock records must not cross verified tenants")
		return nil
	}))
}

func TestStaffAccountUnlockOwnerOutcomesOtherThanCompletedRecordNothing(t *testing.T) {
	for _, tc := range []struct {
		name, result string
		status, want int
	}{
		{"not_locked", "not_locked", 200, 200},
		{"rejected", "rejected", 200, 200},
		{"unavailable", "", 503, 503},
		{"protocol_unavailable_receipt", "unavailable", 200, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUnlockFixture(t)
			f.owner.status, f.owner.result = tc.status, tc.result
			response := mfaRequest(t, f.r, "PUT", f.unlockPath(f.intent.CommandID), "manager", f.intent)
			require.Equal(t, tc.want, response.Code, response.Body.String())
			if tc.want == 200 {
				require.JSONEq(t, `{"commandId":"`+f.intent.CommandID+`","result":"`+tc.result+`"}`, response.Body.String())
			}
			require.Len(t, f.owner.calls, 1)
			records, audits := f.unlocks(f.intent.CommandID)
			want := tc.result
			if tc.want != 200 {
				want = ""
			}
			require.Equal(t, []unlockRecord{{ActorSubject: "user-manager", TargetSubject: "user-candidate", StaffID: f.staff, Reason: f.intent.Reason, Result: want}}, records, "the intent is retained before the owner call")
			require.Empty(t, audits)
		})
	}
}

func TestStaffAccountUnlockRetryAfterUnavailableRecordsTheConfirmedUnlock(t *testing.T) {
	f := newUnlockFixture(t)
	path := f.unlockPath(f.intent.CommandID)
	f.owner.status = 503
	response := mfaRequest(t, f.r, "PUT", path, "manager", f.intent)
	require.Equal(t, 503, response.Code, response.Body.String())
	records, audits := f.unlocks(f.intent.CommandID)
	require.Len(t, records, 1)
	require.Empty(t, records[0].Result)
	require.Empty(t, audits)
	// A lost acknowledgement: the owner now confirms completed for the same command.
	f.owner.status, f.owner.result = 200, "completed"
	response = mfaRequest(t, f.r, "PUT", path, "manager", f.intent)
	require.Equal(t, 200, response.Code, response.Body.String())
	records, audits = f.unlocks(f.intent.CommandID)
	require.Len(t, records, 1)
	require.Equal(t, []string{"user-manager"}, audits)
	require.Len(t, f.owner.calls, 2)
	require.Equal(t, f.owner.calls[0], f.owner.calls[1], "a retry sends the same command")
}

func TestStaffAccountUnlockRefusesWithTheResetAuthorityBeforeOwnerIO(t *testing.T) {
	f := newUnlockFixture(t)
	path := f.unlockPath(f.intent.CommandID)
	for _, tc := range []struct {
		name, actor, path string
		mutate            func(*customercontract.StaffMFAResetInput)
		status            int
		message           string
	}{
		{"stale_link", "manager", path, func(v *customercontract.StaffMFAResetInput) { v.ExpectedLinkVersion++ }, 409, ""},
		{"stale_staff", "manager", path, func(v *customercontract.StaffMFAResetInput) { v.ExpectedStaffVersion++ }, 409, ""},
		{"unknown_link", "manager", path, func(v *customercontract.StaffMFAResetInput) { v.ExpectedLinkID = uuid.Must(uuid.NewV7()).String() }, 404, "You can't unlock this account"},
		{"foreign_staff", "manager", strings.Replace(path, f.staff, uuid.NewString(), 1), func(*customercontract.StaffMFAResetInput) {}, 404, "You can't unlock this account"},
		{"member_without_administration", "candidate", path, func(*customercontract.StaffMFAResetInput) {}, 403, "You can't unlock this account"},
		{"member_without_permission", "reviewer", path, func(*customercontract.StaffMFAResetInput) {}, 403, ""},
		{"missing_reason", "manager", path, func(v *customercontract.StaffMFAResetInput) { v.Reason = "" }, 400, ""},
		{"oversized_reason", "manager", path, func(v *customercontract.StaffMFAResetInput) { v.Reason = strings.Repeat("r", 501) }, 400, ""},
		{"command_mismatch", "manager", f.unlockPath(uuid.Must(uuid.NewV7()).String()), func(*customercontract.StaffMFAResetInput) {}, 400, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := f.intent
			tc.mutate(&in)
			response := mfaRequest(t, f.r, "PUT", tc.path, tc.actor, in)
			require.Equal(t, tc.status, response.Code, response.Body.String())
			if tc.message != "" {
				require.Contains(t, response.Body.String(), `"message":"`+tc.message+`"`)
			}
			require.Empty(t, f.owner.calls)
		})
	}
	t.Run("stale_sign_in", func(t *testing.T) {
		f.native.ineligible.Store(true)
		t.Cleanup(func() { f.native.ineligible.Store(false) })
		response := mfaRequest(t, f.r, "PUT", path, "manager", f.intent)
		require.Equal(t, 401, response.Code, response.Body.String())
		require.JSONEq(t, `{"error":"fresh_auth_required","message":"Sign in again to unlock accounts"}`, response.Body.String())
		require.Empty(t, f.owner.calls)
	})
	t.Run("cross_tenant", func(t *testing.T) {
		require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantB, func(tx *gorm.DB) error {
			return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'user-foreign','tenant_admin') ON CONFLICT DO NOTHING`, staffMFATenantB).Error
		}))
		raw, err := json.Marshal(f.intent)
		require.NoError(t, err)
		request := httptest.NewRequest("PUT", path, strings.NewReader(string(raw)))
		request.Header.Set("Authorization", "Bearer foreign")
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Helivanta-Expected-Tenant", staffMFATenantB)
		request.Header.Set("X-Helivanta-Expected-Subject", "user-foreign")
		response := httptest.NewRecorder()
		f.r.ServeHTTP(response, request)
		require.Equal(t, 404, response.Code, response.Body.String())
		require.Empty(t, f.owner.calls)
	})
	// Promote the linked account: it is now both an owner-class target and, for itself, the actor.
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'user-candidate','tenant_admin')`, staffMFATenantA).Error
	}))
	t.Run("self", func(t *testing.T) {
		response := mfaRequest(t, f.r, "PUT", path, "candidate", f.intent)
		require.Equal(t, 403, response.Code, response.Body.String())
		require.Empty(t, f.owner.calls)
	})
	t.Run("owner_target", func(t *testing.T) {
		response := mfaRequest(t, f.r, "PUT", path, "manager", f.intent)
		require.Equal(t, 403, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), `"message":"You can't unlock this account"`)
		require.Empty(t, f.owner.calls)
	})
	records, audits := f.unlocks(f.intent.CommandID)
	require.Empty(t, records, "a refused unlock retains no intent")
	require.Empty(t, audits)
	require.Empty(t, f.requested(f.intent.CommandID))
}

func TestStaffAccountUnlockRefusesAWorkforceManagerWithoutTenantAdministration(t *testing.T) {
	f := newUnlockFixtureAs(t, "staff_member")
	response := mfaRequest(t, f.r, "PUT", f.unlockPath(f.intent.CommandID), "manager", f.intent)
	require.Equal(t, 403, response.Code, response.Body.String())
	require.Contains(t, response.Body.String(), `"message":"You can't unlock this account"`)
	require.Empty(t, f.owner.calls)
}

// An owner 503 the administrator never retries must still be recorded: the
// unlock may have happened natively. Unattended settling only reads the
// owner's stored receipt and never resends the unlock (#855 I2).
func TestStaffAccountUnlockUnsettledIntentIsSettledReadOnlyWithoutAClientRetry(t *testing.T) {
	for _, via := range []string{"sweep", "status_read"} {
		t.Run(via, func(t *testing.T) {
			f := newUnlockFixture(t)
			f.owner.status = 503
			response := mfaRequest(t, f.r, "PUT", f.unlockPath(f.intent.CommandID), "manager", f.intent)
			require.Equal(t, 503, response.Code, response.Body.String())
			// The owner did unlock before its answer was lost.
			f.owner.stored[f.intent.CommandID] = "completed"
			if via == "sweep" {
				f.due(f.intent.CommandID)
				f.reconcile()
			} else {
				response = mfaRequest(t, f.r, "GET", f.unlockPath(f.intent.CommandID), "manager", nil)
				require.Equal(t, 200, response.Code, response.Body.String())
				require.JSONEq(t, `{"commandId":"`+f.intent.CommandID+`","result":"completed"}`, response.Body.String())
			}
			records, audits := f.unlocks(f.intent.CommandID)
			require.Equal(t, []unlockRecord{{ActorSubject: "user-manager", TargetSubject: "user-candidate", StaffID: f.staff, Reason: f.intent.Reason, Result: "completed"}}, records)
			require.Equal(t, []string{"user-manager"}, audits)
			require.Len(t, f.owner.calls, 1, "settling never resends the unlock")
			gets := f.owner.gets
			f.due(f.intent.CommandID)
			f.reconcile()
			mfaRequest(t, f.r, "GET", f.unlockPath(f.intent.CommandID), "manager", nil)
			require.Equal(t, 200, mfaRequest(t, f.r, "PUT", f.unlockPath(f.intent.CommandID), "manager", f.intent).Code)
			_, audits = f.unlocks(f.intent.CommandID)
			require.Len(t, audits, 1, "replay never audits twice")
			require.Len(t, f.owner.calls, 1)
			require.Equal(t, gets, f.owner.gets, "a settled outcome is answered from Helivanta's record")
		})
	}
}

func TestStaffAccountUnlockReconcilerRecordsTerminalOutcomesWithoutResending(t *testing.T) {
	for _, tc := range []struct {
		name, stored, want, audit string
		getStatus                 int
		expire                    bool
	}{
		{"never_claimed", "", "abandoned", "staff_account_unlock_abandoned", 404, false},
		{"owner_refused_read", "", "unconfirmed", "staff_account_unlock_unconfirmed", 400, false},
		{"past_horizon", "", "unconfirmed", "staff_account_unlock_unconfirmed", 503, true},
		{"stored_not_locked", "not_locked", "not_locked", "", 503, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUnlockFixture(t)
			f.owner.status = 503
			mfaRequest(t, f.r, "PUT", f.unlockPath(f.intent.CommandID), "manager", f.intent)
			f.owner.getStatus = tc.getStatus
			if tc.stored != "" {
				f.owner.stored[f.intent.CommandID] = tc.stored
			}
			if tc.expire {
				require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
					return tx.Exec(`UPDATE iam_staff_account_unlock_attempts SET expires_at=clock_timestamp()-interval '1 second' WHERE command_id=?`, f.intent.CommandID).Error
				}))
			}
			gets := f.owner.gets
			f.due(f.intent.CommandID)
			f.reconcile()
			records, audits := f.unlocks(f.intent.CommandID)
			require.Equal(t, tc.want, records[0].Result)
			require.Empty(t, audits, "nothing is recorded as unlocked")
			if tc.audit != "" {
				require.Equal(t, []string{"user-manager"}, f.audited(tc.audit, f.intent.CommandID), "attributed to the original actor")
			}
			if tc.expire {
				require.Equal(t, gets, f.owner.gets, "past the horizon the owner is not read")
			}
			require.Len(t, f.owner.calls, 1, "the reconciler never resends the unlock")
		})
	}
}

func TestStaffAccountUnlockReconcilerBacksOffAnUnavailableOwner(t *testing.T) {
	f := newUnlockFixture(t)
	f.owner.status, f.owner.getStatus = 503, 503
	mfaRequest(t, f.r, "PUT", f.unlockPath(f.intent.CommandID), "manager", f.intent)
	f.reconcile()
	require.Zero(t, f.owner.gets, "a new intent is left to its own request for a minute")
	f.due(f.intent.CommandID)
	f.reconcile()
	require.Equal(t, 1, f.owner.gets)
	records, audits := f.unlocks(f.intent.CommandID)
	require.Empty(t, records[0].Result)
	require.Empty(t, audits)
	var attempts int
	var deferred bool
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT attempts,next_attempt_at>clock_timestamp()+interval '50 seconds' FROM iam_staff_account_unlock_attempts WHERE command_id=?`, f.intent.CommandID).Row().Scan(&attempts, &deferred)
	}))
	require.Equal(t, 1, attempts)
	require.True(t, deferred, "an unavailable owner is retried later, not on the next pass")
	f.reconcile()
	require.Equal(t, 1, f.owner.gets)
	require.Len(t, f.owner.calls, 1)
}

// Twenty-one intents the owner cannot answer must not starve one it can (#855 I3).
func TestStaffAccountUnlockReconcilerDoesNotStarveASettleableIntent(t *testing.T) {
	f := newUnlockFixture(t)
	f.owner.status, f.owner.getStatus = 503, 503
	var commands []string
	for range 22 {
		in := f.intent
		in.CommandID = uuid.Must(uuid.NewV7()).String()
		require.Equal(t, 503, mfaRequest(t, f.r, "PUT", f.unlockPath(in.CommandID), "manager", in).Code)
		commands = append(commands, in.CommandID)
	}
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Exec(`UPDATE iam_staff_account_unlock_attempts a SET next_attempt_at=u.requested_at-interval '1 hour' FROM iam_staff_account_unlocks u WHERE u.tenant_id=a.tenant_id AND u.command_id=a.command_id`).Error
	}))
	settleable := commands[21]
	f.owner.stored[settleable] = "completed"
	f.reconcile()
	f.reconcile()
	records, _ := f.unlocks(settleable)
	require.Equal(t, "completed", records[0].Result)
}

func TestStaffAccountUnlockStatusReadIsTheInitiatorsOnly(t *testing.T) {
	f := newUnlockFixture(t)
	mfaRequest(t, f.r, "PUT", f.unlockPath(f.intent.CommandID), "manager", f.intent)
	response := mfaRequest(t, f.r, "GET", f.unlockPath(uuid.Must(uuid.NewV7()).String()), "manager", nil)
	require.Equal(t, 404, response.Code, response.Body.String())
	response = mfaRequest(t, f.r, "GET", f.unlockPath(f.intent.CommandID), "candidate", nil)
	require.Equal(t, 403, response.Code, response.Body.String())
}

// Two settles of one command (a resend racing the reconciler) record one
// outcome; the loser neither overwrites it nor audits a second unlock.
func TestStaffAccountUnlockConcurrentSettleKeepsTheFirstOutcome(t *testing.T) {
	f := newUnlockFixture(t)
	f.owner.afterUnlock = func(command string) {
		require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
			return tx.Exec(`INSERT INTO iam_staff_account_unlock_outcomes(tenant_id,command_id,result) VALUES(?,?,'completed')`, staffMFATenantA, command).Error
		}))
	}
	response := mfaRequest(t, f.r, "PUT", f.unlockPath(f.intent.CommandID), "manager", f.intent)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.JSONEq(t, `{"commandId":"`+f.intent.CommandID+`","result":"completed"}`, response.Body.String())
	_, audits := f.unlocks(f.intent.CommandID)
	require.Empty(t, audits, "the settle that recorded the outcome owns its audit")
}

func TestStaffAccountLockStateShowsTheBadgeAndOnlyOffersAnOrdinaryUnlock(t *testing.T) {
	f := newUnlockFixture(t)
	path := f.base + "/staff/" + f.staff + "/account-lock-state"
	read := func(actor string, status int) string {
		response := mfaRequest(t, f.r, "GET", path, actor, nil)
		require.Equal(t, status, response.Code, response.Body.String())
		return response.Body.String()
	}
	require.JSONEq(t, `{"locked":true,"unlockable":true}`, read("manager", 200))
	require.Equal(t, []string{"user-candidate by user-manager"}, f.owner.lockReads, "the reviewed account is read for the acting administrator")
	f.owner.locked = false
	require.JSONEq(t, `{"locked":false,"unlockable":false}`, read("manager", 200))
	for _, status := range []int{503, 404} {
		f.owner.lockStatus = status
		read("manager", status)
	}
	f.owner.lockStatus, f.owner.locked = 200, true
	reads := len(f.owner.lockReads)
	read("candidate", 403)
	require.Len(t, f.owner.lockReads, reads, "a member without tenant administration reads nothing")
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'user-candidate','tenant_admin')`, staffMFATenantA).Error
	}))
	require.JSONEq(t, `{"locked":true,"unlockable":false}`, read("manager", 200), "a locked owner shows the badge without the action")
	response := mfaRequest(t, f.r, "GET", f.base+"/staff/"+uuid.NewString()+"/account-lock-state", "manager", nil)
	require.Equal(t, 404, response.Code, response.Body.String())
	var audit struct{ ActorSubject, ResourceType string }
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantA, func(tx *gorm.DB) error {
		return tx.Table("audit_events").Select("actor_subject,resource_type").Where("action='staff_account_lock_state_read'").Order("occurred_at DESC").Limit(1).Take(&audit).Error
	}))
	require.Equal(t, "user-manager", audit.ActorSubject)
	require.Equal(t, "staff_account", audit.ResourceType)
}

func TestStaffAccountLockStateRefusesAForeignTenantAndARevokedCredential(t *testing.T) {
	f := newUnlockFixture(t)
	path := f.base + "/staff/" + f.staff + "/account-lock-state"
	require.NoError(t, f.db.WithTenant(t.Context(), staffMFATenantB, func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO iam_members(tenant_id,subject,role_key) VALUES(?,'user-foreign','tenant_admin') ON CONFLICT DO NOTHING`, staffMFATenantB).Error
	}))
	request := httptest.NewRequest("GET", path, nil)
	request.Header.Set("Authorization", "Bearer foreign")
	request.Header.Set("X-Helivanta-Expected-Tenant", staffMFATenantB)
	request.Header.Set("X-Helivanta-Expected-Subject", "user-foreign")
	response := httptest.NewRecorder()
	f.r.ServeHTTP(response, request)
	require.Equal(t, 404, response.Code, response.Body.String())
	require.NoError(t, f.db.WithSystem(t.Context(), func(tx *gorm.DB) error {
		return tx.Exec(`INSERT INTO iam_credential_revocations(subject,revoked_at,reason,actor,updated_at) VALUES('user-manager',clock_timestamp()+interval '1 second','admin_revoke','synthetic-test',now())`).Error
	}))
	require.Equal(t, 401, mfaRequest(t, f.r, "GET", path, "manager", nil).Code)
	require.Empty(t, f.owner.lockReads, "neither principal reads the owner")
}

// The lock-state read discloses a flag and must not queue behind, or block,
// a membership change (#855 I4): it takes no row or advisory lock.
func TestStaffAccountLockStateTakesNoMembershipLocks(t *testing.T) {
	f := newUnlockFixture(t)
	held, release := make(chan struct{}), make(chan struct{})
	go func() {
		_ = f.db.WithTenant(context.Background(), staffMFATenantA, func(tx *gorm.DB) error {
			if err := tx.Exec(`SELECT 1 FROM iam_subject_membership_epochs WHERE tenant_id=? AND subject='user-candidate' FOR UPDATE`, staffMFATenantA).Error; err != nil {
				return err
			}
			if err := tx.Exec(`SELECT 1 FROM iam_members WHERE tenant_id=? AND subject='user-manager' FOR UPDATE`, staffMFATenantA).Error; err != nil {
				return err
			}
			if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended('iam.credential:user-manager',0))`).Error; err != nil {
				return err
			}
			close(held)
			select {
			case <-release:
			case <-time.After(10 * time.Second):
			}
			return errors.New("roll back the synthetic lock holder")
		})
	}()
	<-held
	started := time.Now()
	response := mfaRequest(t, f.r, "GET", f.base+"/staff/"+f.staff+"/account-lock-state", "manager", nil)
	elapsed := time.Since(started)
	close(release)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.Less(t, elapsed, 3*time.Second, "the read waited on a membership lock")
}
