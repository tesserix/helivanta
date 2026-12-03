package iam

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	iamcontract "github.com/tesserix/helivanta/internal/modules/iam/contract"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/internal/release"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/events"
	"github.com/tesserix/helivanta/pkg/pagination"
	"github.com/tesserix/helivanta/pkg/tenantdb"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"github.com/tesserix/onboarding-service/api/staffcontract"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

//go:embed staff_login_invitations.sql
var staffLoginInvitationsSchema string

const (
	// invitationValidity is how long an admin delivery can admit (#1948 D5).
	invitationValidity = 7 * 24 * time.Hour
	// invitationSettleHorizon ends reconciliation of an uncertain owner answer as unconfirmed.
	invitationSettleHorizon = 7 * 24 * time.Hour
	// invitationReconcileDelay leaves a new or changed invitation to its own
	// request first; it is well past that request's 30 s deadline.
	invitationReconcileDelay = 2 * time.Minute
	// invitationInFlightWindow: an invitation changed this recently may still
	// be inside its own request (30 s deadline, 25 s owner timeout), so
	// settling leaves it alone rather than reading a create mid-dispatch as
	// never claimed (#1948 review L4).
	invitationInFlightWindow = 90 * time.Second
	invitationReconcileBatch = 20
	// Helivanta's own budget for new invitations (#1948 D7).
	invitationsPerAdminHour = 20
	invitationsPerTenantDay = 100
	// invitationProjectionWait bounds the proxy's wait for the OpenFGA binding (#1948 D4).
	invitationProjectionWait = 5 * time.Second
	invitationResource       = "iam_staff_login_invitations"
)

// staffLoginInvitations is the invitation ledger (#1948 D2). It reuses the
// authenticator reset's administrator authority: fresh authentication, a
// current credential and membership, and tenant administration.
type staffLoginInvitations struct {
	*staffMFAResetService
	targets platform.StaffInvitationTargets
	roles   platform.RoleLister
	release *release.Service
}

// StaffLoginInvitations exposes the invitation ledger to Workforce and the setup proxy.
func (m *Module) StaffLoginInvitations(deps platform.Deps) platform.StaffLoginInvitationService {
	reset := &staffMFAResetService{db: deps.DB, owner: deps.StaffAccounts, identity: m.userState, membership: m.membershipIdentity, revocations: &revocationHandlers{db: deps.DB, bus: deps.Bus, checker: m.checker}}
	return &staffLoginInvitations{staffMFAResetService: reset, targets: deps.StaffInvitationTargets, roles: deps.Roles, release: deps.ReleasePolicy}
}

type invitationRow struct {
	TenantID           uuid.UUID
	ID                 uuid.UUID
	EmployerKind       string
	EmployerID         uuid.UUID
	StaffID            uuid.UUID
	StaffVersion       int64
	OwnerCommandID     uuid.UUID
	AccountSubject     *string
	Email              string
	GivenName          string
	FamilyName         string
	InviterSubject     string
	State              string
	Version            int64
	DeliveryID         uuid.UUID
	PreviousDeliveryID *uuid.UUID
	ValidUntil         *time.Time
	// RevocationID is the owner revocation chosen when the invitation was
	// cancelled; RevokedAt is set once the owner confirmed it. ResumeState is
	// where a refused resend or invite again puts the invitation back.
	RevocationID *uuid.UUID
	RevokedAt    *time.Time
	ResumeState  *string
	SettleBy     time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (invitationRow) TableName() string { return "iam_staff_login_invitations" }
func (invitationRow) String() string    { return "[redacted staff invitation]" }
func (invitationRow) GoString() string  { return "[redacted staff invitation]" }

func (r invitationRow) subject() string {
	if r.AccountSubject == nil {
		return ""
	}
	return *r.AccountSubject
}

func (r invitationRow) scope() staffclient.Scope {
	return staffclient.Scope{TenantID: r.TenantID, CommandID: r.OwnerCommandID, ActorSubject: r.InviterSubject}
}

// scopeFor is the owner scope for one administrator's own request (O2): the
// original inviter stays the immutable scope key, and a different current
// administrator is recorded as the requester. Create takes no requester.
func (r invitationRow) scopeFor(requester string) staffclient.Scope {
	scope := r.scope()
	if requester != r.InviterSubject {
		scope.RequestedBy = requester
	}
	return scope
}

func invitationReason(id uuid.UUID) string {
	return "Invited to sign in from Workforce (invitation " + id.String() + ")"
}

// view presents the ledger row. account_created is still sending to an
// administrator; a sent invitation past its validity has expired even before
// the reconciler records it. An invitation invited again keeps its earlier
// revocation, so revoked is shown only for a cancelled one.
func (r invitationRow) view(now time.Time) platform.StaffLoginInvitation {
	state := r.State
	switch {
	case state == "account_created":
		state = "sending"
	case state == "sent" && r.ValidUntil != nil && !now.Before(*r.ValidUntil):
		state = "expired"
	}
	var until *time.Time
	if r.ValidUntil != nil {
		u := r.ValidUntil.UTC()
		until = &u
	}
	return platform.StaffLoginInvitation{ID: r.ID, EmployerKind: r.EmployerKind, EmployerID: r.EmployerID, StaffID: r.StaffID, Email: r.Email, GivenName: r.GivenName, FamilyName: r.FamilyName, AccountSubject: r.subject(), InviterSubject: r.InviterSubject, StaffVersion: r.StaffVersion, State: state, Version: r.Version, Revoked: state == "cancelled" && r.RevokedAt != nil, ValidUntil: until, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
}

func validInvitationScope(scope platform.StaffMFARecoveryScope) bool {
	return validStaffMFAScope(scope)
}

func uuidV7(id uuid.UUID) bool { return id.Version() == 7 && id.Variant() == uuid.RFC4122 }

// Invite retains the invitation, then creates the owner account and sends
// the owner's email (#1948 D2). Only this request, the administrator's own
// inside their five-minute fresh-auth window, ever sends an owner mutation.
func (s *staffLoginInvitations) Invite(ctx context.Context, p authn.Principal, scope platform.StaffMFARecoveryScope, id uuid.UUID, in platform.StaffLoginInvitationInput) (platform.StaffLoginInvitation, error) {
	var empty platform.StaffLoginInvitation
	if err := s.validate(p); err != nil {
		return empty, notRetained(err)
	}
	if !uuidV7(id) || !validInvitationScope(scope) || in.ExpectedStaffVersion < 1 || s.targets == nil {
		return empty, staffclient.ErrInvalid
	}
	ctx, cancel := staffMFAResetContext(ctx, p)
	defer cancel()
	if err := s.authorizeStaffRecovery(ctx, p, "", id, "staff_login_invitation_actor_authorized", invitationResource, nil); err != nil {
		return empty, notRetained(err)
	}
	target, err := s.targets.InvitationTarget(ctx, p.TenantID, p.Subject, scope, "staff_login_invitation_target_read")
	if err != nil {
		return empty, notRetained(mfaAuthorityError(err))
	}
	if !target.Active {
		return empty, staffclient.ErrNotFound
	}
	var refused error
	retain := func(tx *gorm.DB) error {
		refused = retainInvitation(tx, p, scope, id, in, target)
		return refused
	}
	if err = s.authorizeStaffRecovery(ctx, p, "", id, "staff_login_invitation_authorized", invitationResource, retain); err != nil {
		if refused != nil {
			return empty, invitationError(refused)
		}
		// The retaining transaction rolled back: nothing was stored.
		return empty, notRetained(err)
	}
	return s.drive(ctx, p, id, false)
}

// notRetained marks an unavailable answer given before anything was stored,
// so the administrator is not told an invitation may be on its way
// (#1948 review L2). Refusals keep their own meaning.
// committedError is the answer after a follow-up already committed: a failed
// disclosure never says an email may be on its way (#1948 review L3). Authority
// answers keep their meaning; anything else is the generic retry copy.
func committedError(err error) error {
	if errors.Is(err, staffclient.ErrUnavailable) {
		return notRetained(err)
	}
	return err
}

func notRetained(err error) error {
	if errors.Is(err, staffclient.ErrUnavailable) {
		return fmt.Errorf("%w: %w", platform.ErrStaffInvitationNotRetained, err)
	}
	return err
}

// retainInvitation inserts the invitation once, under a tenant lock that also
// serializes the invitation budget. An exact retry by the same administrator
// with the same input is accepted; anything else conflicts.
func retainInvitation(tx *gorm.DB, p authn.Principal, scope platform.StaffMFARecoveryScope, id uuid.UUID, in platform.StaffLoginInvitationInput, target platform.StaffInvitationTarget) error {
	if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, p.Subject).Error; err != nil {
		return err
	}
	if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, "iam.staff-login-invitation:"+p.TenantID).Error; err != nil {
		return err
	}
	var held invitationRow
	err := tx.Where("tenant_id=? AND id=?", p.TenantID, id).Take(&held).Error
	if err == nil {
		// Any current administrator may retry the exact invitation (O2); the
		// frozen input and target must still match.
		if held.EmployerKind != scope.EmployerKind || held.EmployerID != scope.EmployerID || held.StaffID != scope.StaffID || held.StaffVersion != in.ExpectedStaffVersion || held.Email != in.Email || held.GivenName != in.GivenName || held.FamilyName != in.FamilyName {
			return errInvitationReuse
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if target.StaffVersion != in.ExpectedStaffVersion {
		return errInvitationStaffChanged
	}
	if target.LinkHeld {
		return errInvitationExists
	}
	var live bool
	if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM iam_staff_login_invitations WHERE tenant_id=? AND employer_kind=? AND employer_id=? AND staff_id=? AND state IN('sending','unresolved','account_created','sent','needs_admin'))`, p.TenantID, scope.EmployerKind, scope.EmployerID, scope.StaffID).Scan(&live).Error; err != nil {
		return err
	}
	if live {
		return errInvitationExists
	}
	if limited, err := invitationBudget(tx, p); err != nil {
		return err
	} else if limited != nil {
		return limited
	}
	command, err := uuid.NewV7()
	if err != nil {
		return err
	}
	delivery, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO iam_staff_login_invitations(tenant_id,id,employer_kind,employer_id,staff_id,staff_version,owner_command_id,email,given_name,family_name,inviter_subject,state,version,delivery_id,next_attempt_at,settle_by)
VALUES(?,?,?,?,?,?,?,?,?,?,?,'sending',1,?,clock_timestamp()+make_interval(secs=>?),clock_timestamp()+make_interval(secs=>?))`,
		p.TenantID, id, scope.EmployerKind, scope.EmployerID, scope.StaffID, in.ExpectedStaffVersion, command, in.Email, in.GivenName, in.FamilyName, p.Subject, delivery, invitationReconcileDelay.Seconds(), invitationSettleHorizon.Seconds()).Error; err != nil {
		return err
	}
	return auditInvitation(tx, p.TenantID, p.Subject, "staff_login_invitation_requested", id)
}

// invitationBudget counts new invitations before any owner call (#1948 D7):
// 20 per administrator per hour and 100 per tenant per day. The ledger is the
// count, so every replica agrees; the caller holds the tenant lock.
func invitationBudget(tx *gorm.DB, p authn.Principal) (*platform.StaffInvitationLimited, error) {
	var window struct {
		AdminCount, TenantCount int64
		AdminRetry, TenantRetry float64
	}
	if err := tx.Raw(`SELECT
 count(*) FILTER (WHERE inviter_subject=? AND created_at>clock_timestamp()-interval '1 hour') AS admin_count,
 count(*) AS tenant_count,
 COALESCE(EXTRACT(EPOCH FROM min(created_at) FILTER (WHERE inviter_subject=? AND created_at>clock_timestamp()-interval '1 hour')+interval '1 hour'-clock_timestamp()),0) AS admin_retry,
 COALESCE(EXTRACT(EPOCH FROM min(created_at)+interval '1 day'-clock_timestamp()),0) AS tenant_retry
FROM iam_staff_login_invitations WHERE tenant_id=? AND created_at>clock_timestamp()-interval '1 day'`, p.Subject, p.Subject, p.TenantID).Scan(&window).Error; err != nil {
		return nil, err
	}
	retry := 0.0
	if window.AdminCount >= invitationsPerAdminHour {
		retry = window.AdminRetry
	}
	if window.TenantCount >= invitationsPerTenantDay {
		retry = math.Max(retry, window.TenantRetry)
	}
	if window.AdminCount < invitationsPerAdminHour && window.TenantCount < invitationsPerTenantDay {
		return nil, nil
	}
	return &platform.StaffInvitationLimited{RetryAfter: time.Duration(math.Max(math.Ceil(retry), 1)) * time.Second}, nil
}

func auditInvitation(tx *gorm.DB, tenant, actor, action string, id uuid.UUID) error {
	return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id,changed_fields) VALUES(?,?,?,?,?,ARRAY['state'])`, tenant, actor, action, invitationResource, id).Error
}

var (
	errInvitationReuse        = fmt.Errorf("invitation id reused with different input: %w", staffclient.ErrConflict)
	errInvitationStaffChanged = fmt.Errorf("%w: %w", platform.ErrStaffInvitationStaffChanged, staffclient.ErrConflict)
	errInvitationExists       = platform.ErrStaffInvitationExists
)

// invitationError keeps the invitation's own refusals through the shared
// authority mapping, which would otherwise turn them into unavailable.
func invitationError(err error) error {
	var limited *platform.StaffInvitationLimited
	switch {
	case err == nil:
		return nil
	case errors.As(err, &limited):
		return *limited
	case errors.Is(err, platform.ErrStaffInvitationExists):
		return platform.ErrStaffInvitationExists
	case errors.Is(err, errInvitationStaffChanged):
		return errInvitationStaffChanged
	case errors.Is(err, errInvitationReuse):
		return errInvitationReuse
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "iam_staff_login_invitations_live_staff" {
		return platform.ErrStaffInvitationExists
	}
	return mfaAuthorityError(err)
}

// load reads one invitation under its tenant; scope narrows it to a route.
func (s *staffLoginInvitations) load(ctx context.Context, tenant string, id uuid.UUID, scope *platform.StaffMFARecoveryScope) (invitationRow, error) {
	var row invitationRow
	err := s.db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		q := tx.Where("tenant_id=? AND id=?", tenant, id)
		if scope != nil {
			q = q.Where("employer_kind=? AND employer_id=? AND staff_id=?", scope.EmployerKind, scope.EmployerID, scope.StaffID)
		}
		return q.Take(&row).Error
	})
	return row, mfaAuthorityError(err)
}

// transition moves one invitation from the state it was read in, attributed
// to actor. A concurrent move wins: zero rows means someone else settled it.
func (s *staffLoginInvitations) transition(ctx context.Context, row invitationRow, actor, to, audit string, set map[string]any) (bool, error) {
	moved := false
	err := s.db.WithTenant(ctx, row.TenantID.String(), func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, actor).Error; err != nil {
			return err
		}
		values := map[string]any{"state": to}
		for k, v := range set {
			values[k] = v
		}
		result := tx.Model(&invitationRow{}).Where("tenant_id=? AND id=? AND state=? AND version=?", row.TenantID, row.ID, row.State, row.Version).Updates(values)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		moved = true
		if audit == "" {
			return nil
		}
		return auditInvitation(tx, row.TenantID.String(), actor, audit, row.ID)
	})
	if err != nil {
		return false, fmt.Errorf("record staff invitation: %w: %w", staffclient.ErrUnavailable, err)
	}
	return moved, nil
}

func scheduled(delay time.Duration) map[string]any {
	return map[string]any{"attempts": 0, "next_attempt_at": gorm.Expr("clock_timestamp()+make_interval(secs=>?)", delay.Seconds())}
}

// drive advances an invitation by the owner mutations its state still needs.
// Only an administrator's own fresh request reaches it.
func (s *staffLoginInvitations) drive(ctx context.Context, p authn.Principal, id uuid.UUID, resend bool) (platform.StaffLoginInvitation, error) {
	var empty platform.StaffLoginInvitation
	row, err := s.load(ctx, p.TenantID, id, nil)
	if err != nil {
		return empty, err
	}
	// A retried delivery that replaced an earlier one is a resend, so a
	// refusal restores the earlier state instead of ending the invitation.
	resend = resend || row.PreviousDeliveryID != nil
	if (row.State == "sending" || row.State == "unresolved") && row.AccountSubject == nil && row.InviterSubject == p.Subject {
		// Create takes no requester (O2): only the inviter's own fresh request
		// may retry it; another administrator's request rereads.
		if row, err = s.create(ctx, row); err != nil {
			return empty, err
		}
	}
	if row.AccountSubject != nil && (row.State == "sending" || row.State == "unresolved" || row.State == "account_created") {
		if row, err = s.deliver(ctx, row, p.Subject, resend); err != nil {
			return empty, err
		}
	}
	// Recheck authority and audit the disclosure before answering.
	if err = s.authorizeStaffRecovery(ctx, p, "", id, "staff_login_invitation_disclosed", invitationResource, nil); err != nil {
		return empty, err
	}
	return row.view(time.Now()), nil
}

// create sends the owner's Create for a retained invitation.
func (s *staffLoginInvitations) create(ctx context.Context, row invitationRow) (invitationRow, error) {
	actor := row.InviterSubject
	receipt, err := s.owner.Create(ctx, row.scope(), staffcontract.StaffIdentityCreateInput{ActorSubject: actor, Email: row.Email, GivenName: row.GivenName, FamilyName: row.FamilyName, Reason: invitationReason(row.ID)})
	switch {
	case errors.Is(err, staffclient.ErrContactInUse):
		// O1: the organisation already has an account or reservation for the
		// mailbox, so nothing was created. The row frees the Staff record.
		if _, recordErr := s.transition(ctx, row, actor, "rejected", "", nil); recordErr != nil {
			return row, recordErr
		}
		return row, staffclient.ErrContactInUse
	case errors.Is(err, staffclient.ErrInvalid):
		if _, recordErr := s.transition(ctx, row, actor, "rejected", "", nil); recordErr != nil {
			return row, recordErr
		}
		return row, staffclient.ErrInvalid
	case err != nil:
		// Unknown outcome, including a plain conflict this fresh command
		// cannot explain: never resend Create; the receipt read settles it.
		return s.unresolved(ctx, row, actor)
	case receipt.CommandState != "created" || receipt.RecoveryState != "":
		return s.unresolved(ctx, row, actor)
	}
	return s.accountCreated(ctx, row, receipt.UserID)
}

func (s *staffLoginInvitations) accountCreated(ctx context.Context, row invitationRow, subject string) (invitationRow, error) {
	if !identitySubjectValid(subject) {
		return s.unresolved(ctx, row, row.InviterSubject)
	}
	_, err := s.transition(ctx, row, row.InviterSubject, "account_created", "staff_login_invitation_account_created", map[string]any{"account_subject": subject})
	if err != nil {
		return row, err
	}
	return s.reload(ctx, row)
}

func (s *staffLoginInvitations) unresolved(ctx context.Context, row invitationRow, actor string) (invitationRow, error) {
	if row.State == "unresolved" {
		return row, nil
	}
	_, err := s.transition(ctx, row, actor, "unresolved", "staff_login_invitation_unresolved", nil)
	if err != nil {
		return row, err
	}
	return s.reload(ctx, row)
}

func (s *staffLoginInvitations) reload(ctx context.Context, row invitationRow) (invitationRow, error) {
	return s.load(ctx, row.TenantID.String(), row.ID, nil)
}

// deliveryOutcome reads the owner's delivery receipt (#1948 review H1). Only
// a receipt that proves the email went out, or that setup has moved past it,
// is sent. A replayed delivery the owner answers expired, superseded or
// consumed proves no email reached the recipient from this request: the
// mail may have failed before the link lapsed. proof_unresolved and
// delivery_unresolved are still unknown.
func deliveryOutcome(state string) string {
	switch {
	case state == "complete", state == "already_verified", strings.HasSuffix(state, "_action_required"):
		return "sent"
	case state == "expired", state == "superseded", state == "consumed":
		return "unconfirmed"
	default:
		return "unresolved"
	}
}

// deliver sends, or replays, the owner delivery with the retained delivery
// ID. The owner answers a repeated ID from its retained state without
// sending again. Only the administrator's own fresh request reaches it.
func (s *staffLoginInvitations) deliver(ctx context.Context, row invitationRow, actor string, resend bool) (invitationRow, error) {
	receipt, err := s.owner.Deliver(ctx, row.scopeFor(actor), row.DeliveryID)
	var limited staffclient.RateLimitError
	outcome := deliveryOutcome(receipt.State)
	switch {
	case errors.As(err, &limited):
		return s.refusedResend(ctx, row, actor, resend, limited)
	case errors.Is(err, staffclient.ErrNotFound), errors.Is(err, staffclient.ErrConflict), errors.Is(err, staffclient.ErrInvalid):
		// An owner refusal is a hard failure, not an uncertain one: nothing
		// will settle it by waiting (#1948 M4).
		slog.ErrorContext(ctx, "identity owner refused a staff invitation delivery", "tenant_id", row.TenantID, "invitation_id", row.ID, "owner_not_found", errors.Is(err, staffclient.ErrNotFound))
		if resend {
			// The invitation already sent stands; only this resend is refused.
			return s.refusedResend(ctx, row, actor, resend, err)
		}
		// The owner no longer has a deliverable account for this command
		// (closed or superseded by recovery): support must look.
		return s.unconfirmed(ctx, row, actor)
	case errors.Is(err, staffclient.ErrProtocol):
		// The owner answered 200 or 202, so it did the work and may have sent
		// the email; only the body is unreadable. That is an unknown outcome,
		// never a refusal: only the same delivery's replay settles it.
		slog.ErrorContext(ctx, "identity owner answer to a staff invitation delivery is unreadable", "tenant_id", row.TenantID, "invitation_id", row.ID)
		return s.unresolved(ctx, row, actor)
	case err != nil, outcome == "unresolved":
		return s.unresolved(ctx, row, actor)
	case outcome == "unconfirmed":
		if resend {
			return s.refusedResend(ctx, row, actor, resend, staffclient.ErrConflict)
		}
		return s.unconfirmed(ctx, row, actor)
	}
	audit := "staff_login_invitation_sent"
	if resend {
		audit = "staff_login_invitation_resent"
	}
	set := scheduled(invitationReconcileDelay)
	set["valid_until"] = gorm.Expr("clock_timestamp()+make_interval(secs=>?)", invitationValidity.Seconds())
	set["previous_delivery_id"], set["resume_state"] = nil, nil
	_, err = s.transition(ctx, row, actor, "sent", audit, set)
	if err != nil {
		return row, err
	}
	return s.reload(ctx, row)
}

// refusedResend puts a resend the owner refused or limited back as it was:
// the earlier delivery and validity stand, and the unsent delivery ID is not
// retained, so a retry with it can never answer sent (#1948 review M2, L3).
// A first delivery has no earlier state; it keeps its own row.
func (s *staffLoginInvitations) refusedResend(ctx context.Context, row invitationRow, actor string, resend bool, cause error) (invitationRow, error) {
	if resend && row.PreviousDeliveryID != nil && (row.State == "sending" || row.State == "unresolved") {
		set := scheduled(invitationReconcileDelay)
		set["delivery_id"], set["previous_delivery_id"], set["resume_state"] = *row.PreviousDeliveryID, nil, nil
		// An invite again that the owner refuses leaves the invitation cancelled.
		back := "sent"
		if row.ResumeState != nil && *row.ResumeState == "cancelled" {
			back = "cancelled"
		}
		if _, err := s.transition(ctx, row, actor, back, "", set); err != nil {
			return row, err
		}
	}
	return row, cause
}

func (s *staffLoginInvitations) unconfirmed(ctx context.Context, row invitationRow, actor string) (invitationRow, error) {
	_, err := s.transition(ctx, row, actor, "unconfirmed", "staff_login_invitation_unconfirmed", nil)
	if err != nil {
		return row, err
	}
	return s.reload(ctx, row)
}

// Resend sends a fresh owner delivery for a sent or expired invitation and
// extends its validity (#1948 D5). For a cancelled invitation it is Invite
// again: the same owner command, a new delivery and a new validity. Any
// current administrator may do either (O2): the owner keeps the original
// inviter as the scope key and records the requesting administrator.
func (s *staffLoginInvitations) Resend(ctx context.Context, p authn.Principal, scope platform.StaffMFARecoveryScope, id, delivery uuid.UUID, expectedVersion int64) (platform.StaffLoginInvitation, error) {
	var empty platform.StaffLoginInvitation
	if err := s.validate(p); err != nil {
		return empty, notRetained(err)
	}
	if !uuidV7(id) || !uuidV7(delivery) || !validInvitationScope(scope) || expectedVersion < 1 || s.targets == nil {
		return empty, staffclient.ErrInvalid
	}
	ctx, cancel := staffMFAResetContext(ctx, p)
	defer cancel()
	if err := s.authorizeStaffRecovery(ctx, p, "", id, "staff_login_invitation_actor_authorized", invitationResource, nil); err != nil {
		return empty, notRetained(err)
	}
	target, err := s.targets.InvitationTarget(ctx, p.TenantID, p.Subject, scope, "staff_login_invitation_target_read")
	if err != nil {
		return empty, notRetained(mfaAuthorityError(err))
	}
	if !target.Active {
		return empty, staffclient.ErrNotFound
	}
	var refused error
	retain := func(tx *gorm.DB) error {
		refused = retainResend(tx, p, scope, id, delivery, expectedVersion, target)
		return refused
	}
	if err = s.authorizeStaffRecovery(ctx, p, "", id, "staff_login_invitation_resend_authorized", invitationResource, retain); err != nil {
		if refused != nil {
			return empty, invitationError(refused)
		}
		return empty, notRetained(err)
	}
	return s.drive(ctx, p, id, true)
}

// retainResend records the new delivery before the owner is called. A retry
// with the same delivery ID continues it; a sent answer for it replays. An
// invitation cancelled earlier re-opens the Staff record, so a live
// invitation or an account link refuses it.
func retainResend(tx *gorm.DB, p authn.Principal, scope platform.StaffMFARecoveryScope, id, delivery uuid.UUID, expectedVersion int64, target platform.StaffInvitationTarget) error {
	if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, p.Subject).Error; err != nil {
		return err
	}
	var row invitationRow
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("tenant_id=? AND id=? AND employer_kind=? AND employer_id=? AND staff_id=?", p.TenantID, id, scope.EmployerKind, scope.EmployerID, scope.StaffID).Take(&row).Error; err != nil {
		return err
	}
	if row.DeliveryID == delivery {
		if row.State == "sending" || row.State == "unresolved" || row.State == "sent" {
			return nil
		}
		// A delivery the owner revoked or replaced is never reused.
		return staffclient.ErrConflict
	}
	if row.Version != expectedVersion || (row.State != "sent" && row.State != "expired" && row.State != "cancelled") {
		return staffclient.ErrConflict
	}
	resume := "sent"
	if row.State == "cancelled" {
		// The revoke must be confirmed first: an unconfirmed one may still
		// supersede this delivery at the owner (#1948 M2).
		if row.RevokedAt == nil {
			return staffclient.ErrConflict
		}
		if target.LinkHeld {
			return errInvitationExists
		}
		// The email is the frozen one, so a Staff record that changed since
		// is a new invitation, not a re-send (#1948 M3).
		if target.StaffVersion != row.StaffVersion {
			return errInvitationStaffChanged
		}
		resume = "cancelled"
	}
	return tx.Model(&invitationRow{}).Where("tenant_id=? AND id=? AND version=?", p.TenantID, id, row.Version).
		Updates(map[string]any{"state": "sending", "delivery_id": delivery, "previous_delivery_id": row.DeliveryID, "resume_state": resume, "attempts": 0, "next_attempt_at": gorm.Expr("clock_timestamp()+make_interval(secs=>?)", invitationReconcileDelay.Seconds()), "settle_by": gorm.Expr("clock_timestamp()+make_interval(secs=>?)", invitationSettleHorizon.Seconds())}).Error
}

// List returns one Staff record's invitations, newest first, with an audited
// read. It needs a current tenant administrator but not a fresh sign-in: it
// changes no owner state. An unsettled newest invitation is settled first by
// reading the owner's command receipt only (#1948 §6); it never delivers.
func (s *staffLoginInvitations) List(ctx context.Context, p authn.Principal, scope platform.StaffMFARecoveryScope, page pagination.Params) ([]platform.StaffLoginInvitation, error) {
	tenant, err := uuid.Parse(p.TenantID)
	if err != nil || tenant == uuid.Nil || tenant.String() != p.TenantID || !identitySubjectValid(p.Subject) || !validInvitationScope(scope) {
		return nil, staffclient.ErrInvalid
	}
	if s == nil || s.staffMFAResetService == nil || s.db == nil || s.owner == nil || s.targets == nil {
		return nil, staffclient.ErrUnavailable
	}
	ctx, cancel := staffMFAResetContext(ctx, p)
	defer cancel()
	if err := s.db.WithTenantSnapshot(ctx, p.TenantID, func(tx *gorm.DB) error { return membershipActorProof(tx, p, "", false) }); err != nil {
		return nil, mfaAuthorityError(err)
	}
	if _, err := s.targets.InvitationTarget(ctx, p.TenantID, p.Subject, scope, "staff_login_invitations_target_read"); err != nil {
		return nil, mfaAuthorityError(err)
	}
	if page.After == nil {
		s.settleLive(ctx, p.TenantID, scope)
	}
	var rows []invitationRow
	err = s.db.WithTenant(ctx, p.TenantID, func(tx *gorm.DB) error {
		q := tx.Where("tenant_id=? AND employer_kind=? AND employer_id=? AND staff_id=?", p.TenantID, scope.EmployerKind, scope.EmployerID, scope.StaffID)
		if err := tenantdb.ApplyKeyset(q, page).Find(&rows).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id) VALUES(?,?,'staff_login_invitation_read',?,?)`, p.TenantID, p.Subject, invitationResource, scope.StaffID).Error
	})
	if err != nil {
		return nil, mfaAuthorityError(err)
	}
	now := time.Now()
	out := make([]platform.StaffLoginInvitation, len(rows))
	for i, row := range rows {
		out[i] = row.view(now)
	}
	return out, nil
}

// settleLive settles the Staff record's open, unsettled invitation, if any,
// once its own request is certainly over. Failures leave it for the
// reconciler; the list still answers.
func (s *staffLoginInvitations) settleLive(ctx context.Context, tenant string, scope platform.StaffMFARecoveryScope) {
	var ids []uuid.UUID
	err := s.db.WithTenant(ctx, tenant, func(tx *gorm.DB) error {
		return tx.Model(&invitationRow{}).Where("tenant_id=? AND employer_kind=? AND employer_id=? AND staff_id=? AND state IN('sending','unresolved','account_created') AND updated_at<clock_timestamp()-make_interval(secs=>?)", tenant, scope.EmployerKind, scope.EmployerID, scope.StaffID, invitationInFlightWindow.Seconds()).Limit(1).Pluck("id", &ids).Error
	})
	if err != nil || len(ids) == 0 {
		return
	}
	if err := s.settle(ctx, tenant, ids[0]); err != nil {
		slog.WarnContext(ctx, "staff invitation still unsettled", "tenant_id", tenant, "invitation_id", ids[0], "unavailable", errors.Is(err, staffclient.ErrUnavailable))
	}
}

// settle advances one invitation with no owner mutation at all (#1948 D2,
// §6): it reads the owner's command receipt, records expiry and retries
// admission. An email that may not have gone out is never sent from here:
// the invitation waits for the inviter's own fresh request (Check again or
// Resend) and, failing that, becomes unconfirmed at the settle horizon.
func (s *staffLoginInvitations) settle(ctx context.Context, tenant string, id uuid.UUID) error {
	row, err := s.load(ctx, tenant, id, nil)
	if err != nil {
		return err
	}
	switch row.State {
	case "sending", "unresolved", "account_created":
		if !time.Now().Before(row.SettleBy) {
			_, err = s.unconfirmed(ctx, row, row.InviterSubject)
			return err
		}
		if time.Since(row.UpdatedAt) < invitationInFlightWindow {
			return s.backoff(ctx, row, nil)
		}
		if row.AccountSubject == nil {
			if row, err = s.settleCreate(ctx, row); err != nil || row.AccountSubject == nil {
				return err
			}
		}
		if row.State == "sending" || row.State == "unresolved" || row.State == "account_created" {
			return s.awaitInviter(ctx, row)
		}
		return nil
	case "sent":
		if row.ValidUntil != nil && !time.Now().Before(*row.ValidUntil) {
			_, err = s.transition(ctx, row, row.InviterSubject, "expired", "staff_login_invitation_expired", nil)
			return err
		}
		outcome, err := s.admit(ctx, row)
		if err != nil || outcome != platform.StaffInvitationAdmitted {
			return s.backoff(ctx, row, err)
		}
		return nil
	}
	return nil
}

// awaitInviter parks an undelivered invitation until its settle horizon:
// only the inviter's own request may send its email.
func (s *staffLoginInvitations) awaitInviter(ctx context.Context, row invitationRow) error {
	err := s.db.WithTenant(ctx, row.TenantID.String(), func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, row.InviterSubject).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE iam_staff_login_invitations SET next_attempt_at=settle_by WHERE tenant_id=? AND id=? AND state IN('sending','unresolved','account_created')`, row.TenantID, row.ID).Error
	})
	if err != nil {
		return fmt.Errorf("defer staff invitation: %w: %w", staffclient.ErrUnavailable, err)
	}
	return nil
}

func (s *staffLoginInvitations) settleCreate(ctx context.Context, row invitationRow) (invitationRow, error) {
	receipt, err := s.owner.Get(ctx, row.scope())
	switch {
	case errors.Is(err, staffclient.ErrNotFound):
		// The owner never claimed the command: nothing happened natively.
		_, err = s.transition(ctx, row, row.InviterSubject, "abandoned", "staff_login_invitation_abandoned", nil)
		return row, err
	case errors.Is(err, staffclient.ErrInvalid), errors.Is(err, staffclient.ErrConflict):
		return s.unconfirmed(ctx, row, row.InviterSubject)
	case err != nil:
		return row, s.backoff(ctx, row, err)
	case receipt.RecoveryState != "":
		return s.unconfirmed(ctx, row, row.InviterSubject)
	case receipt.CommandState != "created":
		return row, s.backoff(ctx, row, nil)
	}
	return s.accountCreated(ctx, row, receipt.UserID)
}

// backoff schedules the next reconcile exponentially, capped at an hour.
func (s *staffLoginInvitations) backoff(ctx context.Context, row invitationRow, cause error) error {
	err := s.db.WithTenant(ctx, row.TenantID.String(), func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, row.InviterSubject).Error; err != nil {
			return err
		}
		return tx.Exec(`UPDATE iam_staff_login_invitations SET attempts=attempts+1,next_attempt_at=clock_timestamp()+LEAST(make_interval(secs=>60*power(2,LEAST(attempts,6))),interval '1 hour') WHERE tenant_id=? AND id=? AND state IN('sending','unresolved','account_created','sent')`, row.TenantID, row.ID).Error
	})
	if err != nil {
		return fmt.Errorf("defer staff invitation: %w: %w", staffclient.ErrUnavailable, err)
	}
	if cause != nil {
		return cause
	}
	return fmt.Errorf("staff invitation not yet settled: %w", staffclient.ErrUnavailable)
}

// admit grants membership for an accepted invitation (#1948 D4): the
// invitation is sent and within its validity, the inviter is still a current
// tenant administrator with manager access to the Staff record, the record
// is active, and the owner reports the account eligible. It reuses the
// enrollment path: one staff_member membership keyed on the invitation ID,
// membership_enroll audit and MemberGranted, attributed to the inviter.
func (s *staffLoginInvitations) admit(ctx context.Context, row invitationRow) (platform.StaffInvitationAdmission, error) {
	subject := row.subject()
	if row.State != "sent" || subject == "" || row.ValidUntil == nil || !time.Now().Before(*row.ValidUntil) {
		return platform.StaffInvitationPending, nil
	}
	if s.membership == nil || s.targets == nil || s.revocations == nil || s.revocations.bus == nil {
		return platform.StaffInvitationUnsettled, staffclient.ErrUnavailable
	}
	// Turning the release flag off stops automatic membership (#1948 review
	// M3). Fail closed: an unknown release state admits no one.
	enabled, err := s.capabilityEnabled(ctx, row, row.InviterSubject)
	if err != nil {
		return platform.StaffInvitationUnsettled, staffclient.ErrUnavailable
	}
	if !enabled {
		return platform.StaffInvitationPending, nil
	}
	eligible, err := s.membership.MembershipEligible(ctx, row.TenantID.String(), subject)
	if err != nil {
		return platform.StaffInvitationUnsettled, staffclient.ErrUnavailable
	}
	if !eligible {
		// An unverified or inactive account is never admitted; the reconciler retries.
		return platform.StaffInvitationUnsettled, nil
	}
	scope := platform.StaffMFARecoveryScope{EmployerKind: row.EmployerKind, EmployerID: row.EmployerID, StaffID: row.StaffID}
	target, err := s.targets.InvitationTarget(ctx, row.TenantID.String(), row.InviterSubject, scope, "staff_login_invitation_admission_target_read")
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound) || err == nil && !target.Active:
		// The inviter lost the Staff record, or the record left active
		// service: another administrator must decide.
		_, err = s.transition(ctx, row, row.InviterSubject, "needs_admin", "staff_login_invitation_needs_admin", nil)
		if err != nil {
			return platform.StaffInvitationUnsettled, err
		}
		return platform.StaffInvitationPending, nil
	case err != nil:
		return platform.StaffInvitationUnsettled, staffclient.ErrUnavailable
	}
	outcome := platform.StaffInvitationUnsettled
	err = s.db.WithTenant(ctx, row.TenantID.String(), func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, "iam.staff-login-invitation-admission:"+row.TenantID.String()+":"+row.ID.String()).Error; err != nil {
			return err
		}
		var current invitationRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("tenant_id=? AND id=?", row.TenantID, row.ID).Take(&current).Error; err != nil {
			return err
		}
		switch {
		case current.State == "joined":
			outcome = platform.StaffInvitationAdmitted
			return nil
		case current.State != "sent" || current.subject() != subject || current.ValidUntil == nil || !time.Now().Before(*current.ValidUntil):
			outcome = platform.StaffInvitationPending
			return nil
		}
		switch enrolled, err := s.enroll(tx, current, current.InviterSubject); {
		case err != nil:
			return err
		case enrolled == enrollNotAdministrator || enrolled == enrollEnded:
			// The inviter lost authority, or an earlier membership ended, which
			// first enrollment cannot replace: another administrator decides.
			outcome = platform.StaffInvitationPending
			return s.settleAdmission(tx, current, current.InviterSubject, "sent", "needs_admin", "staff_login_invitation_needs_admin")
		case enrolled == enrollAlreadyMember:
			outcome = platform.StaffInvitationAdmitted
			return s.settleAdmission(tx, current, current.InviterSubject, "sent", "joined", "staff_login_invitation_already_member")
		}
		outcome = platform.StaffInvitationAdmitted
		return s.settleAdmission(tx, current, current.InviterSubject, "sent", "joined", "staff_login_invitation_admitted")
	})
	if err != nil {
		return platform.StaffInvitationUnsettled, fmt.Errorf("admit staff invitation: %w: %w", staffclient.ErrUnavailable, err)
	}
	return outcome, nil
}

type enrollOutcome int

const (
	enrolledNow enrollOutcome = iota
	enrollNotAdministrator
	enrollAlreadyMember
	enrollEnded
)

// enroll grants the invitation's role-free staff_member membership under
// actor's authority, inside the caller's transaction (#1948 D4). It is the
// enrollment path's insert, audit and MemberGranted event, keyed on the
// invitation ID. A first enrollment cannot apply to an account with
// membership history (review L5): a current member has joined, an ended
// membership needs an administrator's recovery, never a retry.
func (s *staffLoginInvitations) enroll(tx *gorm.DB, current invitationRow, actor string) (enrollOutcome, error) {
	subject := current.subject()
	if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, actor).Error; err != nil {
		return 0, err
	}
	var administrator bool
	if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM iam_members WHERE tenant_id=? AND subject=? AND role_key=? FOR SHARE)`, current.TenantID, actor, authz.RoleTenantAdmin).Scan(&administrator).Error; err != nil {
		return 0, err
	}
	if !administrator {
		return enrollNotAdministrator, nil
	}
	var counts []int64
	if err := tx.Raw(`SELECT member_count FROM iam_subject_membership_epochs WHERE tenant_id=? AND subject=?`, current.TenantID, subject).Scan(&counts).Error; err != nil {
		return 0, err
	}
	if len(counts) > 0 {
		if counts[0] > 0 {
			return enrollAlreadyMember, nil
		}
		return enrollEnded, nil
	}
	if err := tx.Exec(`SELECT set_config('app.membership_enrollment',?,true),set_config('app.membership_reason',?,true)`, current.ID.String(), invitationReason(current.ID)).Error; err != nil {
		return 0, err
	}
	memberID, err := uuid.NewV7()
	if err != nil {
		return 0, err
	}
	if err := tx.Create(&member{ID: memberID, TenantID: current.TenantID, Subject: subject, RoleKey: string(authz.RoleStaffMember)}).Error; err != nil {
		return 0, err
	}
	if err := tx.Exec(`INSERT INTO audit_events(tenant_id,actor_subject,action,resource_type,resource_id,changed_fields) VALUES(?,?,'membership_enroll','iam_membership_enrollments',?,ARRAY['role_key','membership_epoch'])`, current.TenantID, actor, current.ID).Error; err != nil {
		return 0, err
	}
	data, err := json.Marshal(iamcontract.MemberChangedData{Subject: subject, RoleKey: string(authz.RoleStaffMember)})
	if err != nil {
		return 0, err
	}
	if err := s.revocations.bus.Publish(tx, iamcontract.SubjectMemberGranted, events.Event{Type: "MemberGranted", Version: 1, TenantID: current.TenantID.String(), Data: data}); err != nil {
		return 0, err
	}
	return enrolledNow, nil
}

// settleAdmission moves the invitation from the state the caller locked it in
// and audits it as actor.
func (s *staffLoginInvitations) settleAdmission(tx *gorm.DB, current invitationRow, actor, from, to, action string) error {
	if err := tx.Model(&invitationRow{}).Where("tenant_id=? AND id=? AND state=?", current.TenantID, current.ID, from).Update("state", to).Error; err != nil {
		return err
	}
	return auditInvitation(tx, current.TenantID.String(), actor, action, current.ID)
}

// capabilityEnabled reads the tenant's effective staff_login_invitations
// release capability for one account.
func (s *staffLoginInvitations) capabilityEnabled(ctx context.Context, row invitationRow, subject string) (bool, error) {
	if s.release == nil {
		return false, staffclient.ErrUnavailable
	}
	return s.release.Enabled(ctx, row.TenantID, subject, "staff_login_invitations")
}

// Admit is the setup proxy's step when a recipient completes setup (#1948
// D4). It never sends an owner mutation and changes nothing for an account
// no invitation names.
func (s *staffLoginInvitations) Admit(ctx context.Context, subject, organization string) (platform.StaffInvitationAdmission, error) {
	raw, ok := strings.CutPrefix(organization, "helivanta-")
	tenant, err := uuid.Parse(raw)
	if !ok || err != nil || tenant == uuid.Nil || tenant.String() != raw || !identitySubjectValid(subject) {
		return platform.StaffInvitationNone, nil
	}
	if s == nil || s.staffMFAResetService == nil || s.db == nil {
		return platform.StaffInvitationUnsettled, staffclient.ErrUnavailable
	}
	var row invitationRow
	err = s.db.WithTenant(ctx, tenant.String(), func(tx *gorm.DB) error {
		return tx.Where("tenant_id=? AND account_subject=?", tenant, subject).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return platform.StaffInvitationNone, nil
	}
	if err != nil {
		return platform.StaffInvitationUnsettled, staffclient.ErrUnavailable
	}
	outcome := platform.StaffInvitationUnsettled
	switch row.State {
	case "joined":
		outcome = platform.StaffInvitationAdmitted
	case "needs_admin", "expired", "cancelled":
		return platform.StaffInvitationPending, nil
	case "sent":
		if outcome, err = s.admit(ctx, row); err != nil {
			return platform.StaffInvitationUnsettled, err
		}
	}
	if outcome != platform.StaffInvitationAdmitted {
		return outcome, nil
	}
	return s.awaitProjection(ctx, tenant.String(), subject), nil
}

// awaitProjection waits, bounded, for iam-fga-sync to bind the member, so the
// parked sign-in finds the tenant. A timeout is unsettled: sign-in then
// starts normally, without the parked session.
func (s *staffLoginInvitations) awaitProjection(ctx context.Context, tenant, subject string) platform.StaffInvitationAdmission {
	if s.roles == nil {
		return platform.StaffInvitationUnsettled
	}
	ctx, cancel := context.WithTimeout(ctx, invitationProjectionWait)
	defer cancel()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		bindings, err := s.roles.ListRoles(ctx, subject)
		if err == nil {
			for _, binding := range bindings {
				if binding.TenantID == tenant {
					return platform.StaffInvitationAdmitted
				}
			}
		}
		select {
		case <-ctx.Done():
			return platform.StaffInvitationUnsettled
		case <-tick.C:
		}
	}
}
