package iam

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/pkg/authn"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/onboarding-service/api/staffclient"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// followupRequest is the shared front of cancel and give access: the same
// authority as Invite (five-minute fresh authentication, a current
// tenant_admin, manager access to the Staff record's employer) before
// anything is read or stored.
func (s *staffLoginInvitations) followupRequest(ctx context.Context, p authn.Principal, scope platform.StaffMFARecoveryScope, id uuid.UUID, expectedVersion int64, action string) (platform.StaffInvitationTarget, error) {
	var target platform.StaffInvitationTarget
	if err := s.validate(p); err != nil {
		return target, notRetained(err)
	}
	if !uuidV7(id) || !validInvitationScope(scope) || expectedVersion < 1 || s.targets == nil {
		return target, staffclient.ErrInvalid
	}
	if err := s.authorizeStaffRecovery(ctx, p, "", id, action, invitationResource, nil); err != nil {
		return target, notRetained(err)
	}
	target, err := s.targets.InvitationTarget(ctx, p.TenantID, p.Subject, scope, "staff_login_invitation_target_read")
	if err != nil {
		return target, notRetained(mfaAuthorityError(err))
	}
	return target, nil
}

// Cancel stops an invitation that is sent, expired or waiting for an
// administrator (#1948 D5). Helivanta moves first: the status-guarded
// transition to cancelled blocks admission at once. Only then is the owner's
// revoke sent, with the revocation ID kept on the row, so a lost answer is
// retried with the same ID by an administrator's own later Cancel and never by
// the reconciler. The invitation shows cancelled either way. A repeated
// Cancel of an already cancelled invitation only retries an unconfirmed revoke.
func (s *staffLoginInvitations) Cancel(ctx context.Context, p authn.Principal, scope platform.StaffMFARecoveryScope, id uuid.UUID, expectedVersion int64) (platform.StaffLoginInvitation, error) {
	var empty platform.StaffLoginInvitation
	if err := s.validate(p); err != nil {
		return empty, notRetained(err)
	}
	ctx, cancel := staffMFAResetContext(ctx, p)
	defer cancel()
	if _, err := s.followupRequest(ctx, p, scope, id, expectedVersion, "staff_login_invitation_actor_authorized"); err != nil {
		return empty, err
	}
	revocation, err := uuid.NewV7()
	if err != nil {
		return empty, notRetained(staffclient.ErrUnavailable)
	}
	var row invitationRow
	var refused error
	retain := func(tx *gorm.DB) error {
		row, refused = retainCancel(tx, p, scope, id, expectedVersion, revocation)
		return refused
	}
	if err := s.authorizeStaffRecovery(ctx, p, "", id, "staff_login_invitation_cancel_authorized", invitationResource, retain); err != nil {
		if refused != nil {
			return empty, invitationError(refused)
		}
		return empty, notRetained(err)
	}
	if row.RevocationID != nil && row.RevokedAt == nil {
		s.revoke(ctx, row, p.Subject)
	}
	// Recheck authority and audit the disclosure before answering.
	if err := s.authorizeStaffRecovery(ctx, p, "", id, "staff_login_invitation_disclosed", invitationResource, nil); err != nil {
		return empty, committedError(err)
	}
	row, err = s.load(ctx, p.TenantID, id, &scope)
	if err != nil {
		return empty, committedError(err)
	}
	return row.view(time.Now()), nil
}

// retainCancel moves the invitation to cancelled in the authorizing
// transaction, from the state and version the administrator saw, and returns
// it with the revocation the owner is still owed.
func retainCancel(tx *gorm.DB, p authn.Principal, scope platform.StaffMFARecoveryScope, id uuid.UUID, expectedVersion int64, revocation uuid.UUID) (invitationRow, error) {
	var row invitationRow
	if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, p.Subject).Error; err != nil {
		return row, err
	}
	where := "tenant_id=? AND id=? AND employer_kind=? AND employer_id=? AND staff_id=?"
	args := []any{p.TenantID, id, scope.EmployerKind, scope.EmployerID, scope.StaffID}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where(where, args...).Take(&row).Error; err != nil {
		return row, err
	}
	if row.Version != expectedVersion {
		return row, staffclient.ErrConflict
	}
	switch row.State {
	case "cancelled":
		return row, nil
	case "sent", "needs_admin", "expired":
	default:
		// An invitation still being sent, joined, or ended is not cancelled here.
		return row, staffclient.ErrConflict
	}
	if err := tx.Model(&invitationRow{}).Where("tenant_id=? AND id=? AND state=? AND version=?", p.TenantID, id, row.State, row.Version).
		Updates(map[string]any{"state": "cancelled", "revocation_id": revocation, "revoked_at": nil, "resume_state": nil}).Error; err != nil {
		return row, err
	}
	if err := auditInvitation(tx, p.TenantID, p.Subject, "staff_login_invitation_cancelled", id); err != nil {
		return row, err
	}
	err := tx.Where(where, args...).Take(&row).Error
	return row, err
}

// revoke asks the owner to supersede the cancelled invitation's link, as the
// requesting administrator. The owner revokes every delivery of the command
// through its latest attempt and names that attempt, which after an invitee's
// own renewal is one Helivanta never stored. So any successful receipt for the
// stored revocation that names a delivery confirms it: Invite again waits for
// this confirmation, so no later product delivery can exist for it to miss
// (#1948 M2). An error, or a receipt naming no delivery, leaves the row
// cancelled and unconfirmed, for an administrator's own later request; an owner
// that refuses or cannot be understood is logged as an error (M4).
func (s *staffLoginInvitations) revoke(ctx context.Context, row invitationRow, requester string) {
	receipt, err := s.owner.RevokeInvitation(ctx, row.scopeFor(requester), *row.RevocationID)
	if err != nil {
		// Identifiers only; never the contact.
		hard := errors.Is(err, staffclient.ErrNotFound) || errors.Is(err, staffclient.ErrInvalid) || errors.Is(err, staffclient.ErrConflict) || errors.Is(err, staffclient.ErrProtocol)
		level := slog.LevelWarn
		if hard {
			level = slog.LevelError
		}
		slog.Log(ctx, level, "staff invitation revocation unconfirmed", "tenant_id", row.TenantID, "invitation_id", row.ID, "refused_by_owner", hard)
		return
	}
	// Fail closed: a receipt naming no delivery does not prove a link was revoked.
	if receipt.RevokedInvitationID == nil {
		slog.ErrorContext(ctx, "staff invitation revocation names no delivery", "tenant_id", row.TenantID, "invitation_id", row.ID)
		return
	}
	err = s.db.WithTenant(ctx, row.TenantID.String(), func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT set_config('app.actor_subject',?,true)`, requester).Error; err != nil {
			return err
		}
		result := tx.Exec(`UPDATE iam_staff_login_invitations SET revoked_at=clock_timestamp() WHERE tenant_id=? AND id=? AND state='cancelled' AND delivery_id=? AND revocation_id=? AND revoked_at IS NULL`, row.TenantID, row.ID, row.DeliveryID, *row.RevocationID)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		return auditInvitation(tx, row.TenantID.String(), requester, "staff_login_invitation_revoked", row.ID)
	})
	if err != nil {
		slog.WarnContext(ctx, "staff invitation revocation not recorded", "tenant_id", row.TenantID, "invitation_id", row.ID)
	}
}

// GiveAccess re-admits an accepted recipient the inviting administrator can no
// longer admit (#1948 D4), as role-free staff_member under the current
// administrator's own authority: fresh authentication, tenant administration
// and manager access to the Staff record, attributed to them. It rechecks, in
// one transaction, that the invitation still waits for an administrator at the
// version they saw, the account subject, the active Staff record, the owner's
// MembershipEligible and the release capability. Anything unknown fails closed.
func (s *staffLoginInvitations) GiveAccess(ctx context.Context, p authn.Principal, scope platform.StaffMFARecoveryScope, id uuid.UUID, expectedVersion int64) (platform.StaffLoginInvitation, error) {
	var empty platform.StaffLoginInvitation
	if err := s.validate(p); err != nil {
		return empty, notRetained(err)
	}
	if s.membership == nil || s.revocations == nil || s.revocations.bus == nil {
		return empty, notRetained(staffclient.ErrUnavailable)
	}
	ctx, cancel := staffMFAResetContext(ctx, p)
	defer cancel()
	target, err := s.followupRequest(ctx, p, scope, id, expectedVersion, "staff_login_invitation_actor_authorized")
	if err != nil {
		return empty, err
	}
	if !target.Active {
		return empty, staffclient.ErrNotFound
	}
	row, err := s.load(ctx, p.TenantID, id, &scope)
	if err != nil {
		return empty, notRetained(err)
	}
	subject := row.subject()
	switch {
	case row.State != "needs_admin" || row.Version != expectedVersion:
		return empty, staffclient.ErrConflict
	case subject == "" || subject == p.Subject:
		return empty, authz.ErrScopedCommandDenied
	}
	// Fail closed on an unknown release state or owner answer, as automatic
	// admission does (review M3).
	enabled, err := s.capabilityEnabled(ctx, row, p.Subject)
	if err != nil {
		return empty, notRetained(staffclient.ErrUnavailable)
	}
	if !enabled {
		return empty, authz.ErrScopedCommandDenied
	}
	eligible, err := s.membership.MembershipEligible(ctx, p.TenantID, subject)
	if err != nil {
		return empty, notRetained(staffclient.ErrUnavailable)
	}
	if !eligible {
		return empty, authz.ErrScopedCommandDenied
	}
	var refused error
	err = s.db.WithTenant(ctx, p.TenantID, func(tx *gorm.DB) error {
		refused = nil
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, "iam.staff-login-invitation-admission:"+p.TenantID+":"+id.String()).Error; err != nil {
			return err
		}
		var current invitationRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("tenant_id=? AND id=? AND employer_kind=? AND employer_id=? AND staff_id=?", p.TenantID, id, scope.EmployerKind, scope.EmployerID, scope.StaffID).Take(&current).Error; err != nil {
			return err
		}
		if current.State != "needs_admin" || current.Version != expectedVersion || current.subject() != subject {
			refused = staffclient.ErrConflict
			return nil
		}
		// Workforce owns the Staff record, so its activity was read just above;
		// the membership write is guarded by the state and version locked here.
		enrolled, err := s.enroll(tx, current, p.Subject)
		if err != nil {
			return err
		}
		switch enrolled {
		case enrollNotAdministrator, enrollEnded:
			refused = authz.ErrScopedCommandDenied
			return nil
		case enrollAlreadyMember:
			return s.settleAdmission(tx, current, p.Subject, "needs_admin", "joined", "staff_login_invitation_already_member")
		}
		return s.settleAdmission(tx, current, p.Subject, "needs_admin", "joined", "staff_login_invitation_admitted")
	})
	if refused != nil {
		return empty, refused
	}
	if err != nil {
		return empty, notRetained(mfaAuthorityError(err))
	}
	if err := s.authorizeStaffRecovery(ctx, p, "", id, "staff_login_invitation_disclosed", invitationResource, nil); err != nil {
		return empty, committedError(err)
	}
	row, err = s.load(ctx, p.TenantID, id, &scope)
	if err != nil {
		return empty, committedError(err)
	}
	return row.view(time.Now()), nil
}
