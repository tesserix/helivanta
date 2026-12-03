package platform

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
)

// StaffInvitationTarget is the Staff record a sign-in invitation binds (#1948),
// read by Workforce under one actor's own staff-record authority.
type StaffInvitationTarget struct {
	StaffVersion int64
	Active       bool
	// LinkHeld is true while a pending or active account link exists.
	LinkHeld bool
}

// StaffInvitationTargets is Workforce's read of an invitation's Staff record.
// actor must hold manager access to the employer; otherwise, or for a foreign
// record, it answers gorm.ErrRecordNotFound. action names the Workforce audit.
type StaffInvitationTargets interface {
	InvitationTarget(ctx context.Context, tenant, actor string, scope StaffMFARecoveryScope, action string) (StaffInvitationTarget, error)
}

// StaffLoginInvitationInput is the contact an administrator invites, frozen as
// submitted, and the Staff version they saw.
type StaffLoginInvitationInput struct {
	Email                string
	GivenName            string
	FamilyName           string
	ExpectedStaffVersion int64
}

func (StaffLoginInvitationInput) String() string   { return "[redacted staff invitation input]" }
func (StaffLoginInvitationInput) GoString() string { return "[redacted staff invitation input]" }

// StaffLoginInvitation is the Workforce view of one invitation. State is the
// presented state: account_created reads as sending, and a sent invitation
// past valid_until reads as expired.
type StaffLoginInvitation struct {
	ID             uuid.UUID `json:"id"`
	EmployerKind   string    `json:"employer_kind"`
	EmployerID     uuid.UUID `json:"employer_id"`
	StaffID        uuid.UUID `json:"staff_id"`
	Email          string    `json:"email"`
	GivenName      string    `json:"given_name"`
	FamilyName     string    `json:"family_name"`
	AccountSubject string    `json:"account_subject,omitempty"`
	InviterSubject string    `json:"inviter_subject"`
	// StaffVersion is the Staff record version the invitation bound, so the
	// inviter's Check again can retry the exact invitation.
	StaffVersion int64  `json:"staff_version"`
	State        string `json:"state"`
	Version      int64  `json:"version"`
	// Revoked is true once the identity owner confirmed it revoked a cancelled
	// invitation's link; a cancelled invitation without it waits for a retry.
	Revoked bool `json:"revoked"`

	ValidUntil *time.Time `json:"valid_until,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (v StaffLoginInvitation) PageKey() (time.Time, uuid.UUID) { return v.CreatedAt, v.ID }
func (StaffLoginInvitation) String() string                    { return "[redacted staff invitation]" }
func (StaffLoginInvitation) GoString() string                  { return "[redacted staff invitation]" }

// StaffInvitationAdmission is what the setup proxy learns when a recipient
// completes setup: whether to continue sign-in, show that access is pending,
// or neither.
type StaffInvitationAdmission string

const (
	// StaffInvitationNone: no invitation names this account; setup continues as before.
	StaffInvitationNone StaffInvitationAdmission = "none"
	// StaffInvitationAdmitted: the account is a member and sign-in can see it.
	StaffInvitationAdmitted StaffInvitationAdmission = "admitted"
	// StaffInvitationPending: the invitation can no longer admit (expired, or the inviter lost authority).
	StaffInvitationPending StaffInvitationAdmission = "pending"
	// StaffInvitationUnsettled: not admitted yet; the reconciler retries.
	StaffInvitationUnsettled StaffInvitationAdmission = "unsettled"
)

// ErrStaffInvitationExists refuses an invitation for a Staff record that
// already has a live invitation or a pending or active account link.
var ErrStaffInvitationExists = errors.New("staff record already has an invitation or account link")

// ErrStaffInvitationStaffChanged refuses an invitation or resend made from
// a Staff record version that is no longer current.
var ErrStaffInvitationStaffChanged = errors.New("staff record changed")

// ErrStaffInvitationNotRetained marks an unavailable answer given before
// anything was stored: nothing may be on its way to the recipient.
var ErrStaffInvitationNotRetained = errors.New("staff invitation not retained")

// StaffInvitationLimited is Helivanta's own invitation budget (#1948 D7),
// counted before any owner call.
type StaffInvitationLimited struct{ RetryAfter time.Duration }

func (StaffInvitationLimited) Error() string { return "staff invitation limit reached" }

// StaffLoginInvitationService owns the invitation ledger, the owner calls and
// automatic membership on acceptance (#1948). IAM implements it.
type StaffLoginInvitationService interface {
	Invite(ctx context.Context, p authn.Principal, scope StaffMFARecoveryScope, id uuid.UUID, in StaffLoginInvitationInput) (StaffLoginInvitation, error)
	List(ctx context.Context, p authn.Principal, scope StaffMFARecoveryScope, page pagination.Params) ([]StaffLoginInvitation, error)
	Resend(ctx context.Context, p authn.Principal, scope StaffMFARecoveryScope, id, delivery uuid.UUID, expectedVersion int64) (StaffLoginInvitation, error)
	// Cancel stops a sent, expired or waiting invitation: Helivanta first, then the owner's revoke.
	Cancel(ctx context.Context, p authn.Principal, scope StaffMFARecoveryScope, id uuid.UUID, expectedVersion int64) (StaffLoginInvitation, error)
	// GiveAccess admits an accepted recipient under the current administrator's own authority.
	GiveAccess(ctx context.Context, p authn.Principal, scope StaffMFARecoveryScope, id uuid.UUID, expectedVersion int64) (StaffLoginInvitation, error)
	// Admit runs automatic membership for a recipient who just completed setup.
	Admit(ctx context.Context, subject, organization string) (StaffInvitationAdmission, error)
	// RunReconciler settles uncertain owner answers and retries admission until ctx ends.
	RunReconciler(ctx context.Context)
	// Reconcile runs one bounded reconcile pass.
	Reconcile(ctx context.Context) error
}

type staffInvitationTargetProvider interface {
	StaffInvitationTargets(*tenantdb.DB) StaffInvitationTargets
}

// StaffInvitationTargetReader resolves the Workforce reader without sharing its repositories.
func StaffInvitationTargetReader(modules []Module, db *tenantdb.DB) StaffInvitationTargets {
	for _, module := range modules {
		if module.Name() == "workforce" {
			if owner, ok := module.(staffInvitationTargetProvider); ok {
				return owner.StaffInvitationTargets(db)
			}
		}
	}
	return nil
}

type staffLoginInvitationProvider interface {
	StaffLoginInvitations(Deps) StaffLoginInvitationService
}

// StaffLoginInvitations resolves the IAM owner without sharing its repositories.
func StaffLoginInvitations(modules []Module, deps Deps) StaffLoginInvitationService {
	for _, module := range modules {
		if module.Name() == "iam" {
			if owner, ok := module.(staffLoginInvitationProvider); ok {
				return owner.StaffLoginInvitations(deps)
			}
		}
	}
	return nil
}
