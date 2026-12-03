package iam

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/onboarding-service/api/staffclient"
)

type refusingTargets struct{ t *testing.T }

func (r refusingTargets) InvitationTarget(context.Context, string, string, platform.StaffMFARecoveryScope, string) (platform.StaffInvitationTarget, error) {
	r.t.Fatal("invalid authority reached Workforce")
	return platform.StaffInvitationTarget{}, nil
}

func TestStaffLoginInvitationRejectsInvalidAuthorityBeforeWorkforceOrOwnerIO(t *testing.T) {
	now := time.Now().UTC()
	valid := authn.Principal{TenantID: "11111111-1111-4111-8111-111111111111", Subject: "admin-user", AuthTime: now.Add(-time.Minute), IdleDeadline: now.Add(time.Hour)}
	scope := platform.StaffMFARecoveryScope{EmployerKind: "hospital", EmployerID: uuid.New(), StaffID: uuid.New()}
	id, delivery := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	in := platform.StaffLoginInvitationInput{Email: "synthetic@example.invalid", GivenName: "Synthetic", FamilyName: "Staff", ExpectedStaffVersion: 1}
	for _, tc := range []struct {
		name   string
		mutate func(*authn.Principal)
		want   error
	}{
		{"expired", func(p *authn.Principal) { p.IdleDeadline = now.Add(-time.Second) }, authz.ErrScopedCredentialRevoked},
		// Inviting creates a credential path into the tenant: five-minute fresh auth (D1).
		{"stale_authentication", func(p *authn.Principal) { p.AuthTime = now.Add(-6 * time.Minute) }, authz.ErrScopedCredentialRevoked},
		{"missing_authentication", func(p *authn.Principal) { p.AuthTime = time.Time{} }, authz.ErrScopedCredentialRevoked},
		{"invalid_tenant", func(p *authn.Principal) { p.TenantID = "foreign" }, staffclient.ErrInvalid},
		{"dependencies_absent", func(*authn.Principal) {}, staffclient.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := valid
			tc.mutate(&p)
			svc := New(nil).StaffLoginInvitations(platform.Deps{StaffInvitationTargets: refusingTargets{t}})
			out, err := svc.Invite(t.Context(), p, scope, id, in)
			require.ErrorIs(t, err, tc.want)
			require.Empty(t, out.State)
			out, err = svc.Resend(t.Context(), p, scope, id, delivery, 1)
			require.ErrorIs(t, err, tc.want)
			require.Empty(t, out.State)
			out, err = svc.Cancel(t.Context(), p, scope, id, 1)
			require.ErrorIs(t, err, tc.want)
			require.Empty(t, out.State)
			out, err = svc.GiveAccess(t.Context(), p, scope, id, 1)
			require.ErrorIs(t, err, tc.want)
			require.Empty(t, out.State)
		})
	}
}

func TestStaffLoginInvitationListAndAdmitFailClosedWithoutDependencies(t *testing.T) {
	now := time.Now().UTC()
	p := authn.Principal{TenantID: "11111111-1111-4111-8111-111111111111", Subject: "admin-user", AuthTime: now.Add(-time.Hour), IdleDeadline: now.Add(time.Hour)}
	scope := platform.StaffMFARecoveryScope{EmployerKind: "hospital", EmployerID: uuid.New(), StaffID: uuid.New()}
	svc := New(nil).StaffLoginInvitations(platform.Deps{StaffInvitationTargets: refusingTargets{t}})
	_, err := svc.List(t.Context(), p, scope, pagination.Params{Limit: 20})
	require.ErrorIs(t, err, staffclient.ErrUnavailable)
	_, err = svc.List(t.Context(), p, platform.StaffMFARecoveryScope{EmployerKind: "clinic", EmployerID: uuid.New(), StaffID: uuid.New()}, pagination.Params{Limit: 20})
	require.ErrorIs(t, err, staffclient.ErrInvalid)
	// An organisation that is not a Helivanta workspace names no invitation.
	for _, org := range []string{"", "other-11111111-1111-4111-8111-111111111111", "helivanta-not-a-tenant", "helivanta-11111111-1111-4111-8111-11111111111X"} {
		outcome, err := svc.Admit(t.Context(), "invitee", org)
		require.NoError(t, err)
		require.Equal(t, platform.StaffInvitationNone, outcome, org)
	}
	outcome, err := svc.Admit(t.Context(), "invitee", "helivanta-11111111-1111-4111-8111-111111111111")
	require.ErrorIs(t, err, staffclient.ErrUnavailable)
	require.Equal(t, platform.StaffInvitationUnsettled, outcome)
}

func TestStaffLoginInvitationViewPresentsAdministratorStates(t *testing.T) {
	now := time.Now()
	past, future := now.Add(-time.Minute), now.Add(time.Hour)
	subject := "invitee"
	for _, tc := range []struct {
		state string
		until *time.Time
		want  string
	}{
		{"sending", nil, "sending"},
		{"account_created", nil, "sending"},
		{"unresolved", nil, "unresolved"},
		{"sent", &future, "sent"},
		// Expiry shows before the reconciler records it.
		{"sent", &past, "expired"},
		{"expired", &past, "expired"},
		{"joined", &future, "joined"},
		{"needs_admin", &future, "needs_admin"},
		{"cancelled", &future, "cancelled"},
		// Cancelling an expired invitation shows cancelled, not expired.
		{"cancelled", &past, "cancelled"},
	} {
		row := invitationRow{ID: uuid.Must(uuid.NewV7()), State: tc.state, ValidUntil: tc.until, AccountSubject: &subject, Email: "synthetic@example.invalid"}
		require.Equal(t, tc.want, row.view(now).State, tc.state)
	}
	require.Equal(t, "[redacted staff invitation]", invitationRow{Email: "synthetic@example.invalid"}.String())
	require.Equal(t, "[redacted staff invitation]", platform.StaffLoginInvitation{Email: "synthetic@example.invalid"}.GoString())
}

func TestStaffLoginInvitationOwnerReasonNamesOnlyTheInvitation(t *testing.T) {
	id := uuid.MustParse("019f39c2-1738-7998-b5de-6d4214f614e0")
	require.Equal(t, "Invited to sign in from Workforce (invitation 019f39c2-1738-7998-b5de-6d4214f614e0)", invitationReason(id))
}

func TestStaffLoginInvitationErrorsKeepLedgerRefusals(t *testing.T) {
	limited := &platform.StaffInvitationLimited{RetryAfter: time.Minute}
	require.Equal(t, *limited, invitationError(limited))
	require.ErrorIs(t, invitationError(platform.ErrStaffInvitationExists), platform.ErrStaffInvitationExists)
	require.ErrorIs(t, invitationError(errInvitationStaffChanged), staffclient.ErrConflict)
	require.ErrorIs(t, invitationError(errInvitationReuse), staffclient.ErrConflict)
	require.ErrorIs(t, invitationError(context.DeadlineExceeded), staffclient.ErrUnavailable)
}

// H1: only a receipt proving the email went out, or setup moved past it, is sent.
func TestStaffLoginInvitationDeliveryOutcomeCountsOnlyProvenDeliveries(t *testing.T) {
	for state, want := range map[string]string{
		"email_action_required":    "sent",
		"password_action_required": "sent",
		"complete":                 "sent",
		"already_verified":         "sent",
		"expired":                  "unconfirmed",
		"superseded":               "unconfirmed",
		"consumed":                 "unconfirmed",
		"proof_unresolved":         "unresolved",
		"delivery_unresolved":      "unresolved",
		"":                         "unresolved",
	} {
		require.Equal(t, want, deliveryOutcome(state), state)
	}
}

// O2: the original inviter stays the immutable scope key, and a different
// current administrator is recorded as the requester. Create takes none.
func TestStaffLoginInvitationOwnerScopeNamesTheRequestingAdministrator(t *testing.T) {
	row := invitationRow{TenantID: uuid.New(), OwnerCommandID: uuid.Must(uuid.NewV7()), InviterSubject: "inviter"}
	require.Equal(t, staffclient.Scope{TenantID: row.TenantID, CommandID: row.OwnerCommandID, ActorSubject: "inviter"}, row.scope())
	require.Equal(t, row.scope(), row.scopeFor("inviter"), "the inviter's own request names no other requester")
	other := row.scopeFor("current-admin")
	require.Equal(t, "inviter", other.ActorSubject)
	require.Equal(t, "current-admin", other.RequestedBy)
}

// M1: the view says whether the owner confirmed a cancelled invitation's revoke.
func TestStaffLoginInvitationViewReportsAConfirmedRevoke(t *testing.T) {
	now := time.Now()
	subject, revocation := "invitee", uuid.Must(uuid.NewV7())
	row := invitationRow{ID: uuid.Must(uuid.NewV7()), State: "cancelled", AccountSubject: &subject, RevocationID: &revocation}
	require.False(t, row.view(now).Revoked)
	row.RevokedAt = &now
	require.True(t, row.view(now).Revoked)
	sent := invitationRow{ID: uuid.Must(uuid.NewV7()), State: "sent", AccountSubject: &subject, ValidUntil: &now}
	require.False(t, sent.view(now.Add(-time.Hour)).Revoked)
	// An invitation invited again keeps its earlier revocation, but is not revoked.
	for _, state := range []string{"sending", "unresolved", "sent", "joined", "needs_admin", "expired", "unconfirmed"} {
		again := invitationRow{ID: uuid.Must(uuid.NewV7()), State: state, AccountSubject: &subject, ValidUntil: &now, RevocationID: &revocation, RevokedAt: &now}
		require.False(t, again.view(now.Add(-time.Hour)).Revoked, state)
	}
}

// L3: after Cancel or Give access committed, a failed disclosure must not say
// an email may be on its way. Authority answers keep their meaning.
func TestStaffLoginInvitationCommittedFollowUpNeverSaysAnEmailMayBeOnItsWay(t *testing.T) {
	require.ErrorIs(t, committedError(staffclient.ErrUnavailable), platform.ErrStaffInvitationNotRetained)
	require.ErrorIs(t, committedError(authz.ErrScopedCredentialRevoked), authz.ErrScopedCredentialRevoked)
	require.ErrorIs(t, committedError(authz.ErrScopedCommandDenied), authz.ErrScopedCommandDenied)
	require.NoError(t, committedError(nil))
}
